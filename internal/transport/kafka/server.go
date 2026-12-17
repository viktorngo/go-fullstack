// Package kafka hosts Kafka consumers as a Kratos transport.Server, so a
// consumer shares lifecycle, config, logging and Wire DI with the HTTP/gRPC
// servers. It is built on franz-go.
//
// Delivery is at-least-once:
//
//   - Records of one partition are handled sequentially, in offset order.
//     Different partitions are handled in parallel.
//   - Offsets are committed synchronously after handling a poll and before the
//     group is allowed to rebalance (BlockRebalanceOnPoll). If the processing
//     budget expires, only completed prefixes are committed and affected
//     partitions are rewound to their first unacknowledged records.
//     Handlers must be idempotent.
//   - A failing record is retried in place with exponential backoff, then
//     copied to "<topic><dlq suffix>". Errors wrapped with Permanent skip the
//     retries. A failed dead-letter write leaves that record uncommitted.
package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-kratos/kratos-layout/internal/observability"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/plugin/kotel"
	"go.opentelemetry.io/otel/baggage"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"
)

const (
	defaultMaxPollRecords  = 100
	defaultMaxRetries      = 3
	defaultRetryBackoff    = 200 * time.Millisecond
	maxRetryBackoff        = 10 * time.Second
	defaultDLQSuffix       = ".dlq"
	brokerOperationTimeout = 30 * time.Second
	shutdownTimeout        = 10 * time.Second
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
// honor context cancellation and tolerate repeat delivery.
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

// MaxPollRecords bounds how many records are handled per poll.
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

// ClientOpts appends raw franz-go options (SASL, TLS, fetch tuning…). They can
// override the defaults set by the Server. Server manages the client context.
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

	joined     atomic.Bool
	client     atomic.Pointer[kgo.Client]
	mu         sync.Mutex
	stopping   bool
	cancelPoll context.CancelFunc
	cancelWork context.CancelFunc
	done       chan struct{}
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
	s.tracer = kotel.NewTracer(kotel.ConsumerGroup(s.group))
	return s
}

// Handle registers the handler for a topic. It must be called before Start.
func (s *Server) Handle(topic string, h Handler) {
	s.handlers[topic] = h
}

// Start joins the group and runs the poll / handle / commit loop until Stop.
func (s *Server) Start(ctx context.Context) error {
	workCtx, cancelWork := context.WithCancel(ctx)
	defer cancelWork()
	pollCtx, cancelPoll := context.WithCancel(workCtx)
	defer cancelPoll()
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return nil
	}
	if s.done != nil {
		s.mu.Unlock()
		return errors.New("kafka: server already started")
	}
	done := make(chan struct{})
	s.cancelPoll, s.cancelWork, s.done = cancelPoll, cancelWork, done
	s.mu.Unlock()
	defer close(done)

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

	hooks := kotel.NewKotel(kotel.WithTracer(s.tracer)).Hooks()
	opts := []kgo.Opt{
		kgo.SeedBrokers(s.brokers...),
		kgo.ConsumerGroup(s.group),
		kgo.ConsumeTopics(topics...),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.OnPartitionsAssigned(s.trackPartitions(true, "kafka: partitions assigned")),
		kgo.OnPartitionsRevoked(s.trackPartitions(false, "kafka: partitions revoked")),
		kgo.OnPartitionsLost(s.trackPartitions(false, "kafka: partitions lost")),
		kgo.WithHooks(hooks...),
	}
	opts = append(opts, s.clientOpts...)
	opts = append(opts, kgo.WithContext(workCtx))
	client, err := kgo.NewClient(opts...)
	if err != nil {
		return fmt.Errorf("kafka: new client: %w", err)
	}
	s.client.Store(client)
	stopMetrics := s.registerMetrics(workCtx, client, topics)

	defer func() {
		stopMetrics()
		s.client.Store(nil)
		client.AllowRebalance()
		leaveCtx, cancel := context.WithTimeout(workCtx, shutdownTimeout)
		defer cancel()
		if err := client.LeaveGroupContext(leaveCtx); err != nil && workCtx.Err() == nil {
			s.logger.Warn("kafka: could not leave consumer group", "group", s.group, "err", err)
		}
		cancelWork()
		client.Close()
		s.logger.Info("kafka: consumer stopped", "group", s.group)
	}()

	s.logger.Info("kafka: consumer started", "group", s.group, "topics", topics)
	rebalanceTimeout := client.OptValue(kgo.RebalanceTimeout).(time.Duration)
	return s.run(pollCtx, workCtx, client, rebalanceTimeout)
}

// Ready requires a successful group assignment, even for a member with no
// partitions, and current connectivity to a broker.
func (s *Server) Ready(ctx context.Context) error {
	s.mu.Lock()
	stopping := s.stopping
	s.mu.Unlock()
	cl := s.client.Load()
	if stopping || cl == nil || !s.joined.Load() {
		return errors.New("kafka: consumer group not ready")
	}
	return cl.Ping(ctx)
}

// Stop stops polling and gives the in-flight batch time to finish and commit.
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	s.stopping = true
	cancelPoll, cancelWork, done := s.cancelPoll, s.cancelWork, s.done
	s.mu.Unlock()
	if done == nil {
		return nil
	}
	cancelPoll()
	ctx, cancel := context.WithTimeout(ctx, shutdownTimeout)
	defer cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		// Kafka can redeliver uncommitted records after the worker leaves.
		cancelWork()
		s.logger.Warn("kafka: stop timed out")
		return ctx.Err()
	}
}

type pollClient interface {
	PollRecords(context.Context, int) kgo.Fetches
	CommitRecords(context.Context, ...*kgo.Record) error
	SetOffsets(map[string]map[int32]kgo.EpochOffset)
	AllowRebalance()
	Produce(context.Context, *kgo.Record, func(*kgo.Record, error))
}

func (s *Server) run(pollCtx, workCtx context.Context, client pollClient, rebalanceTimeout time.Duration) error {
	for {
		fetches := client.PollRecords(pollCtx, s.maxPollRecords)
		if fetches.IsClientClosed() || pollCtx.Err() != nil {
			return nil
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			s.logger.Warn("kafka: fetch error", "topic", topic, "partition", partition, "err", err)
		})
		var err error
		if !fetches.Empty() {
			err = s.processPoll(workCtx, client, fetches, rebalanceTimeout)
		}
		client.AllowRebalance()
		if err != nil {
			return err
		}
	}
}

func (s *Server) processPoll(ctx context.Context, client pollClient, fetches kgo.Fetches, rebalanceTimeout time.Duration) error {
	// Leave time for the commit and for the group to finish rebalancing.
	batchCtx, cancelBatch := context.WithTimeout(ctx, rebalanceTimeout*9/10)
	defer cancelBatch()
	workCtx, cancelWork := context.WithTimeout(batchCtx, rebalanceTimeout*3/4)
	defer cancelWork()
	completed, retry, err := s.handleFetches(workCtx, client, fetches)
	if err != nil {
		return err
	}
	if batchErr := batchCtx.Err(); batchErr != nil {
		return batchErr
	}
	if len(completed) > 0 {
		commitCtx, cancelCommit := context.WithTimeout(batchCtx, brokerOperationTimeout)
		commitErr := client.CommitRecords(commitCtx, completed...)
		cancelCommit()
		if commitErr != nil {
			return fmt.Errorf("kafka: commit offsets: %w", commitErr)
		}
	}
	if len(retry) > 0 {
		offsets := make(map[string]map[int32]kgo.EpochOffset)
		for _, record := range retry {
			if offsets[record.Topic] == nil {
				offsets[record.Topic] = make(map[int32]kgo.EpochOffset)
			}
			offsets[record.Topic][record.Partition] = kgo.EpochOffset{Epoch: record.LeaderEpoch, Offset: record.Offset}
		}
		// Discard prefetched records for those partitions while the
		// assignment is still protected by BlockRebalanceOnPoll.
		client.SetOffsets(offsets)
		s.logger.Warn("kafka: poll processing budget expired; retrying unacknowledged records", "partitions", len(retry))
	}
	return nil
}

// handleFetches returns acknowledged prefixes and the records to resume from
// when a partition runs out of processing time.
func (s *Server) handleFetches(ctx context.Context, client pollClient, fetches kgo.Fetches) ([]*kgo.Record, []*kgo.Record, error) {
	type topicPartition struct {
		topic     string
		partition int32
	}
	partitions := make(map[topicPartition][]*kgo.Record)
	for record := range fetches.RecordsAll() {
		key := topicPartition{record.Topic, record.Partition}
		partitions[key] = append(partitions[key], record)
	}

	completed := make([]*kgo.Record, 0, len(partitions))
	var retry []*kgo.Record
	var mu sync.Mutex
	var g errgroup.Group
	for partition, records := range partitions {
		g.Go(func() error {
			h, ok := s.handlers[partition.topic]
			if !ok {
				return fmt.Errorf("kafka: no handler for topic %q", partition.topic)
			}
			var last, unacknowledged *kgo.Record
			var err error
			for _, rec := range records {
				if err = s.handleRecord(ctx, client, h, rec); err != nil {
					if ctx.Err() == context.DeadlineExceeded && errors.Is(err, context.DeadlineExceeded) {
						unacknowledged, err = rec, nil
					}
					break
				}
				last = rec
			}
			mu.Lock()
			if last != nil {
				completed = append(completed, last)
			}
			if unacknowledged != nil {
				retry = append(retry, unacknowledged)
			}
			mu.Unlock()
			return err
		})
	}
	err := g.Wait()
	return completed, retry, err
}

func (s *Server) handleRecord(ctx context.Context, client pollClient, h Handler, rec *kgo.Record) error {
	// Keep the receive span and baggage, with the lifetime of processing.
	if rec.Context != nil {
		ctx = trace.ContextWithSpan(ctx, trace.SpanFromContext(rec.Context))
		ctx = baggage.ContextWithBaggage(ctx, baggage.FromContext(rec.Context))
	}
	rec.Context = ctx
	// The process span is parented on the producer's trace, propagated
	// through the record headers by the kotel fetch hook.
	spanCtx, span := s.tracer.WithProcessSpan(rec)
	defer span.End()

	msg := newMessage(rec)
	var err error
	handled := false
	finish := observability.StartOperation(spanCtx, s.logger, "kafka")
	defer func() { finish(handled) }()
	backoff := min(s.retryBackoff, maxRetryBackoff)
	for attempt := 0; ; attempt++ {
		if err := spanCtx.Err(); err != nil {
			return err
		}
		if err = safeHandle(spanCtx, h, msg); err == nil {
			err = spanCtx.Err()
			handled = err == nil
			return err
		}
		if IsPermanent(err) || attempt >= s.maxRetries {
			break
		}
		s.logger.WarnContext(spanCtx, "kafka: handler failed, retrying",
			"topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset,
			"attempt", attempt+1, "backoff", backoff, "err", err)
		timer := time.NewTimer(backoff)
		select {
		case <-timer.C:
		case <-spanCtx.Done():
			timer.Stop()
			return spanCtx.Err()
		}
		backoff = min(backoff*2, maxRetryBackoff)
	}
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	return s.deadLetter(spanCtx, client, rec, err)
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

func (s *Server) deadLetter(ctx context.Context, client pollClient, rec *kgo.Record, cause error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.dlqSuffix == "" {
		return fmt.Errorf("kafka: handle %s/%d@%d: %w", rec.Topic, rec.Partition, rec.Offset, cause)
	}
	ctx, cancel := context.WithTimeout(ctx, brokerOperationTimeout)
	defer cancel()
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
	// An in-flight idempotent produce can outlive its context. Only an
	// acknowledgement received before cancellation lets the poll commit.
	result := make(chan error, 1)
	client.Produce(ctx, dlq, func(_ *kgo.Record, err error) {
		if err == nil {
			s.recordDLQ(ctx, rec.Topic)
		}
		result <- err
	})
	var err error
	select {
	case err = <-result:
		if err == nil {
			err = ctx.Err()
		}
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("kafka: dead-letter %s/%d@%d: %w (cause: %v)", rec.Topic, rec.Partition, rec.Offset, err, cause)
	}
	s.logger.ErrorContext(ctx, "kafka: message sent to dead-letter topic",
		"topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset,
		"dlq_topic", dlq.Topic, "err", cause)
	return nil
}

func (s *Server) trackPartitions(assigned bool, msg string) func(context.Context, *kgo.Client, map[string][]int32) {
	return func(_ context.Context, _ *kgo.Client, partitions map[string][]int32) {
		s.joined.Store(assigned)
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
