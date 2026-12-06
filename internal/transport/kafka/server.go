// Package kafka hosts Kafka consumers as a Kratos transport.Server, so a
// consumer shares lifecycle, config, logging and Wire DI with the HTTP/gRPC
// servers. It is built on franz-go.
//
// Delivery is at-least-once:
//
//   - Records of one partition are handled sequentially, in offset order.
//     Different partitions are handled in parallel.
//   - Offsets are committed synchronously only after every record of a poll
//     has been handled (or sent to the dead-letter topic), and before the
//     group is allowed to rebalance (BlockRebalanceOnPoll). A crash therefore
//     re-delivers at most the in-flight poll; handlers must be idempotent.
//   - A failing record is retried in place with exponential backoff, then
//     copied to "<topic><dlq suffix>". Errors wrapped with Permanent skip the
//     retries. If the dead-letter write itself fails, Start returns the error
//     without committing, so the process exits and the poll is re-delivered.
package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/go-kratos/kratos-layout/internal/observability"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/plugin/kotel"
	"go.opentelemetry.io/otel/codes"
	"golang.org/x/sync/errgroup"
)

const (
	defaultMaxPollRecords = 500
	defaultMaxRetries     = 3
	defaultRetryBackoff   = 200 * time.Millisecond
	maxRetryBackoff       = 10 * time.Second
	defaultDLQSuffix      = ".dlq"
)

// Header keys added to records copied to a dead-letter topic.
const (
	HeaderDLQError     = "x-dlq-error"
	HeaderDLQTopic     = "x-dlq-topic"
	HeaderDLQPartition = "x-dlq-partition"
	HeaderDLQOffset    = "x-dlq-offset"
)

// Header is a record header.
type Header struct {
	Key   string
	Value []byte
}

// Message is the transport-neutral view of a consumed record handed to a
// Handler, so handlers do not depend on the Kafka client.
type Message struct {
	Topic     string
	Partition int32
	Offset    int64
	Key       []byte
	Value     []byte
	Headers   []Header
	Timestamp time.Time
}

// Header returns the value of the first header with the given key.
func (m *Message) Header(key string) ([]byte, bool) {
	for _, h := range m.Headers {
		if h.Key == key {
			return h.Value, true
		}
	}
	return nil, false
}

// Handler processes one message. Returning nil acknowledges it. Handlers must
// be idempotent: a message can be delivered more than once.
type Handler func(ctx context.Context, msg *Message) error

type permanentError struct{ err error }

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

// Permanent marks err as not worth retrying (malformed payload, failed
// validation). The message goes straight to the dead-letter topic.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

// IsPermanent reports whether err was wrapped with Permanent.
func IsPermanent(err error) bool {
	var p *permanentError
	return errors.As(err, &p)
}

// Option configures a Server.
type Option func(*Server)

// Brokers sets the seed brokers.
func Brokers(brokers ...string) Option {
	return func(s *Server) { s.brokers = brokers }
}

// Group sets the consumer group id.
func Group(group string) Option {
	return func(s *Server) { s.group = group }
}

// MaxPollRecords bounds how many records are handled per poll. Rebalances are
// blocked while a poll is in flight, so keep a poll well below the group's
// rebalance timeout.
func MaxPollRecords(n int) Option {
	return func(s *Server) { s.maxPollRecords = n }
}

// MaxRetries sets the in-place retries before a message is dead-lettered.
func MaxRetries(n int) Option {
	return func(s *Server) { s.maxRetries = n }
}

// RetryBackoff sets the base backoff between retries; it doubles per attempt.
func RetryBackoff(d time.Duration) Option {
	return func(s *Server) { s.retryBackoff = d }
}

// DLQSuffix sets the dead-letter topic suffix. An empty suffix disables the
// dead-letter topic: a message that exhausts its retries then fails the
// poll, and the process stops instead of skipping it.
func DLQSuffix(suffix string) Option {
	return func(s *Server) { s.dlqSuffix = suffix }
}

// Logger sets the logger.
func Logger(logger *slog.Logger) Option {
	return func(s *Server) { s.logger = logger }
}

// ClientOpts appends raw franz-go options (SASL, TLS, fetch tuning…). They
// are applied last and can override the defaults set by the Server.
func ClientOpts(opts ...kgo.Opt) Option {
	return func(s *Server) { s.clientOpts = append(s.clientOpts, opts...) }
}

// Server consumes topics with a consumer group and dispatches records to the
// registered handlers. It implements Kratos transport.Server.
type Server struct {
	brokers        []string
	group          string
	maxPollRecords int
	maxRetries     int
	retryBackoff   time.Duration
	dlqSuffix      string
	logger         *slog.Logger
	clientOpts     []kgo.Opt
	handlers       map[string]Handler

	tracer *kotel.Tracer

	mu     sync.Mutex
	client *kgo.Client
	cancel context.CancelFunc
	done   chan struct{}
}

// NewServer creates a Server. Register handlers with Handle before Start.
func NewServer(opts ...Option) *Server {
	s := &Server{
		maxPollRecords: defaultMaxPollRecords,
		maxRetries:     defaultMaxRetries,
		retryBackoff:   defaultRetryBackoff,
		dlqSuffix:      defaultDLQSuffix,
		logger:         slog.Default(),
		handlers:       make(map[string]Handler),
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Handle registers the handler for a topic. It must be called before Start.
func (s *Server) Handle(topic string, h Handler) {
	s.handlers[topic] = h
}

// Start joins the group and runs the poll / handle / commit loop until Stop.
func (s *Server) Start(ctx context.Context) error {
	if len(s.handlers) == 0 {
		return errors.New("kafka: no handler registered")
	}
	if len(s.brokers) == 0 || s.group == "" {
		return errors.New("kafka: brokers and group are required")
	}
	topics := make([]string, 0, len(s.handlers))
	for t := range s.handlers {
		topics = append(topics, t)
	}

	s.tracer = kotel.NewTracer(kotel.ConsumerGroup(s.group))
	hooks := kotel.NewKotel(kotel.WithTracer(s.tracer)).Hooks()
	opts := []kgo.Opt{
		kgo.SeedBrokers(s.brokers...),
		kgo.ConsumerGroup(s.group),
		kgo.ConsumeTopics(topics...),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.OnPartitionsAssigned(s.logPartitions("kafka: partitions assigned")),
		kgo.OnPartitionsRevoked(s.logPartitions("kafka: partitions revoked")),
		kgo.OnPartitionsLost(s.logPartitions("kafka: partitions lost")),
		kgo.WithHooks(hooks...),
	}
	opts = append(opts, s.clientOpts...)
	client, err := kgo.NewClient(opts...)
	if err != nil {
		return fmt.Errorf("kafka: new client: %w", err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s.mu.Lock()
	s.client, s.cancel, s.done = client, cancel, done
	s.mu.Unlock()
	defer close(done)

	s.logger.Info("kafka: consumer started", "group", s.group, "topics", topics)
	return s.run(runCtx, client)
}

// Stop finishes the in-flight poll (bounded by ctx), then leaves the group.
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	client, cancel, done := s.client, s.cancel, s.done
	s.mu.Unlock()
	if client == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
	case <-ctx.Done():
		// The in-flight poll is abandoned uncommitted and will be re-delivered
		// to whichever member takes the partitions over.
		s.logger.Warn("kafka: stop timed out before the in-flight poll finished")
	}
	client.CloseAllowingRebalance()
	s.logger.Info("kafka: consumer stopped", "group", s.group)
	return nil
}

func (s *Server) run(ctx context.Context, client *kgo.Client) error {
	// Handlers keep running on a context that Stop does not cancel, so the
	// in-flight poll can finish and be committed during graceful shutdown.
	handleCtx := context.WithoutCancel(ctx)
	for {
		fetches := client.PollRecords(ctx, s.maxPollRecords)
		if fetches.IsClientClosed() || ctx.Err() != nil {
			return nil
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			s.logger.Warn("kafka: fetch error", "topic", topic, "partition", partition, "err", err)
		})
		if !fetches.Empty() {
			if err := s.handleFetches(handleCtx, fetches); err != nil {
				return err
			}
			if err := client.CommitUncommittedOffsets(handleCtx); err != nil {
				return fmt.Errorf("kafka: commit offsets: %w", err)
			}
		}
		client.AllowRebalance()
	}
}

// handleFetches handles each partition on its own goroutine, records of one
// partition in order. Any error leaves the whole poll uncommitted.
func (s *Server) handleFetches(ctx context.Context, fetches kgo.Fetches) error {
	var g errgroup.Group
	fetches.EachPartition(func(p kgo.FetchTopicPartition) {
		if len(p.Records) == 0 {
			return
		}
		h, ok := s.handlers[p.Topic]
		if !ok {
			return
		}
		records := p.Records
		g.Go(func() error {
			for _, rec := range records {
				if err := s.handleRecord(ctx, h, rec); err != nil {
					return err
				}
			}
			return nil
		})
	})
	return g.Wait()
}

func (s *Server) handleRecord(ctx context.Context, h Handler, rec *kgo.Record) error {
	if rec.Context == nil {
		rec.Context = ctx
	}
	// The process span is parented on the producer's trace, propagated
	// through the record headers by the kotel fetch hook.
	spanCtx, span := s.tracer.WithProcessSpan(rec)
	defer span.End()

	msg := newMessage(rec)
	var err error
	finish := observability.StartOperation(spanCtx, s.logger, "kafka")
	defer func() { finish(err == nil) }()
	for attempt := 0; ; attempt++ {
		if err = safeHandle(spanCtx, h, msg); err == nil {
			return nil
		}
		if IsPermanent(err) || attempt >= s.maxRetries {
			break
		}
		backoff := min(s.retryBackoff<<attempt, maxRetryBackoff)
		s.logger.WarnContext(spanCtx, "kafka: handler failed, retrying",
			"topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset,
			"attempt", attempt+1, "backoff", backoff, "err", err)
		time.Sleep(backoff)
	}
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	return s.deadLetter(spanCtx, rec, err)
}

// safeHandle turns a handler panic into an error so one bad record cannot
// crash the consumer without going through retry / dead-letter.
func safeHandle(ctx context.Context, h Handler, msg *Message) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("kafka: handler panic: %v", r)
		}
	}()
	return h(ctx, msg)
}

func (s *Server) deadLetter(ctx context.Context, rec *kgo.Record, cause error) error {
	if s.dlqSuffix == "" {
		return fmt.Errorf("kafka: handle %s/%d@%d: %w", rec.Topic, rec.Partition, rec.Offset, cause)
	}
	headers := make([]kgo.RecordHeader, 0, len(rec.Headers)+4)
	for _, h := range rec.Headers {
		switch h.Key {
		case "traceparent", "tracestate", "baggage":
			// Re-injected by the producer hook for the dead-letter write.
			continue
		}
		headers = append(headers, h)
	}
	headers = append(headers,
		kgo.RecordHeader{Key: HeaderDLQError, Value: []byte(cause.Error())},
		kgo.RecordHeader{Key: HeaderDLQTopic, Value: []byte(rec.Topic)},
		kgo.RecordHeader{Key: HeaderDLQPartition, Value: []byte(strconv.FormatInt(int64(rec.Partition), 10))},
		kgo.RecordHeader{Key: HeaderDLQOffset, Value: []byte(strconv.FormatInt(rec.Offset, 10))},
	)
	dlq := &kgo.Record{
		Topic:   rec.Topic + s.dlqSuffix,
		Key:     rec.Key,
		Value:   rec.Value,
		Headers: headers,
	}
	s.mu.Lock()
	client := s.client
	s.mu.Unlock()
	if err := client.ProduceSync(ctx, dlq).FirstErr(); err != nil {
		return fmt.Errorf("kafka: dead-letter %s/%d@%d: %w (cause: %v)", rec.Topic, rec.Partition, rec.Offset, err, cause)
	}
	s.logger.ErrorContext(ctx, "kafka: message sent to dead-letter topic",
		"topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset,
		"dlq_topic", dlq.Topic, "err", cause)
	return nil
}

func (s *Server) logPartitions(msg string) func(context.Context, *kgo.Client, map[string][]int32) {
	return func(_ context.Context, _ *kgo.Client, partitions map[string][]int32) {
		s.logger.Info(msg, "group", s.group, "partitions", partitions)
	}
}

func newMessage(rec *kgo.Record) *Message {
	headers := make([]Header, len(rec.Headers))
	for i, h := range rec.Headers {
		headers[i] = Header{Key: h.Key, Value: h.Value}
	}
	return &Message{
		Topic:     rec.Topic,
		Partition: rec.Partition,
		Offset:    rec.Offset,
		Key:       rec.Key,
		Value:     rec.Value,
		Headers:   headers,
		Timestamp: rec.Timestamp,
	}
}
