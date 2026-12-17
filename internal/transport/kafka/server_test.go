package kafka

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

func TestStopBeforeStartPreventsPolling(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	dialed := make(chan struct{}, 1)
	srv := NewServer(Brokers("unused:9092"), Group("test"),
		ClientOpts(kgo.Dialer(func(context.Context, string, string) (net.Conn, error) {
			select {
			case dialed <- struct{}{}:
			default:
			}
			return nil, io.ErrClosedPipe
		})))
	srv.Handle("events", func(context.Context, *Message) error { return nil })
	if err := srv.Stop(ctx); err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan struct{})
	var startErr error
	go func() {
		defer close(done)
		startErr = srv.Start(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("Start did not exit after cancellation")
			return
		}
		stopCtx, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		_ = srv.Stop(stopCtx)
	})
	select {
	case <-done:
		if startErr != nil {
			t.Fatal(startErr)
		}
	case <-dialed:
		t.Fatal("Start tried to connect after Stop returned")
	case <-time.After(time.Second):
		t.Fatal("Start did not return after Stop")
	}
}

type produceBufferedHook chan struct{}

func (h produceBufferedHook) OnProduceRecordBuffered(*kgo.Record) { close(h) }

type singlePollClient struct {
	*kgo.Client
	fetches        kgo.Fetches
	commits        int
	committed      []*kgo.Record
	commitDeadline time.Time
}

func (c *singlePollClient) PollRecords(ctx context.Context, _ int) kgo.Fetches {
	if c.fetches != nil {
		fetches := c.fetches
		c.fetches = nil
		return fetches
	}
	<-ctx.Done()
	return nil
}

func (c *singlePollClient) CommitRecords(ctx context.Context, records ...*kgo.Record) error {
	c.commits++
	c.committed = records
	c.commitDeadline, _ = ctx.Deadline()
	return ctx.Err()
}

func (c *singlePollClient) AllowRebalance() {}

func startSinglePoll(t *testing.T, srv *Server, client *kgo.Client) (*singlePollClient, context.Context, <-chan error) {
	t.Helper()
	workCtx, cancelWork := context.WithCancel(t.Context())
	pollCtx, cancelPoll := context.WithCancel(workCtx)
	t.Cleanup(cancelWork)
	t.Cleanup(cancelPoll)
	srv.cancelWork, srv.cancelPoll, srv.done = cancelWork, cancelPoll, make(chan struct{})
	record := &kgo.Record{Topic: "events", Context: context.Background()}
	poll := &singlePollClient{Client: client, fetches: kgo.Fetches{{Topics: []kgo.FetchTopic{{
		Topic: "events", Partitions: []kgo.FetchPartition{{Records: []*kgo.Record{record}}},
	}}}}}
	result := make(chan error, 1)
	go func() {
		defer close(srv.done)
		result <- srv.run(pollCtx, workCtx, poll, time.Minute)
	}()
	return poll, pollCtx, result
}

func TestStopCancelsStalledDeadLetterWithoutCommit(t *testing.T) {
	buffered := make(produceBufferedHook)
	client, err := kgo.NewClient(
		kgo.SeedBrokers("unused:9092"),
		kgo.Dialer(func(context.Context, string, string) (net.Conn, error) {
			return nil, io.ErrClosedPipe
		}),
		kgo.WithHooks(buffered),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	srv := NewServer(Logger(slog.New(slog.DiscardHandler)))
	srv.Handle("events", func(context.Context, *Message) error {
		return Permanent(errors.New("invalid event"))
	})
	poll, _, result := startSinglePoll(t, srv, client)
	select {
	case <-buffered:
	case <-time.After(time.Second):
		t.Fatal("DLQ publish did not start")
	}
	stopCtx, cancel := context.WithDeadline(t.Context(), time.Now())
	defer cancel()
	if err := srv.Stop(stopCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Stop returned %v, want context.DeadlineExceeded", err)
	}
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("DLQ publish returned %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("DLQ publish kept waiting for the unavailable broker after cancellation")
	}
	if poll.commits != 0 {
		t.Fatalf("committed %d polls without receiving the DLQ acknowledgement", poll.commits)
	}
}

func TestStopDrainsAndCommitsInFlightPoll(t *testing.T) {
	srv := NewServer(Logger(slog.New(slog.DiscardHandler)))
	started, release := make(chan struct{}), make(chan struct{})
	srv.Handle("events", func(ctx context.Context, _ *Message) error {
		close(started)
		select {
		case <-release:
			return ctx.Err()
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	poll, pollCtx, result := startSinglePoll(t, srv, nil)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("handler did not start")
	}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Stop(ctx) }()
	select {
	case <-pollCtx.Done():
	case <-ctx.Done():
		t.Fatal("Stop did not cancel polling")
	}
	close(release)
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if poll.commits != 1 {
		t.Fatalf("commits = %d, want 1 after successful drain", poll.commits)
	}
}

type retryPollClient struct {
	singlePollClient
	next        kgo.Fetches
	cancel      context.CancelFunc
	commitLog   [][]*kgo.Record
	firstCommit time.Time
	rewound     map[string]map[int32]kgo.EpochOffset
	operations  []string
}

func (c *retryPollClient) CommitRecords(ctx context.Context, records ...*kgo.Record) error {
	c.operations = append(c.operations, "commit")
	c.commitLog = append(c.commitLog, records)
	if len(c.commitLog) == 1 {
		c.firstCommit, _ = ctx.Deadline()
	}
	return ctx.Err()
}

func (c *retryPollClient) SetOffsets(offsets map[string]map[int32]kgo.EpochOffset) {
	c.operations = append(c.operations, "rewind")
	c.rewound = offsets
	c.fetches, c.next = c.next, nil
}

func (c *retryPollClient) AllowRebalance() {
	c.operations = append(c.operations, "allow")
	if len(c.commitLog) == 2 {
		c.cancel()
	}
}

func TestPollDeadlineCommitsPrefixAndRetriesWithoutStopping(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := NewServer(Logger(slog.New(slog.DiscardHandler)))
		var offsets []int64
		srv.Handle("events", func(ctx context.Context, msg *Message) error {
			if msg.Partition != 0 {
				return nil
			}
			offsets = append(offsets, msg.Offset)
			if msg.Offset == 11 && len(offsets) == 2 {
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		})
		fetches := func(partitions ...kgo.FetchPartition) kgo.Fetches {
			return kgo.Fetches{{Topics: []kgo.FetchTopic{{Topic: "events", Partitions: partitions}}}}
		}
		first := kgo.FetchPartition{Records: []*kgo.Record{
			{Topic: "events", Offset: 10},
			{Topic: "events", Offset: 11, LeaderEpoch: 3},
			{Topic: "events", Offset: 12},
		}}
		second := kgo.FetchPartition{Partition: 1, Records: []*kgo.Record{{Topic: "events", Partition: 1, Offset: 20}}}
		resumed := kgo.FetchPartition{Records: []*kgo.Record{
			{Topic: "events", Offset: 11, LeaderEpoch: 3},
			{Topic: "events", Offset: 12},
		}}
		pollCtx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		poll := &retryPollClient{
			singlePollClient: singlePollClient{fetches: fetches(first, second)},
			next:             fetches(resumed), cancel: cancel,
		}
		started := time.Now()
		if err := srv.run(pollCtx, t.Context(), poll, time.Minute); err != nil || time.Since(started) != 45*time.Second {
			t.Fatalf("poll returned %v after %s, want successful recovery after the first 45s budget", err, time.Since(started))
		}
		if want := []int64{10, 11, 11, 12}; !reflect.DeepEqual(offsets, want) {
			t.Fatalf("processed %v, want %v", offsets, want)
		}
		if want := []string{"commit", "rewind", "allow", "commit", "allow"}; !reflect.DeepEqual(poll.operations, want) {
			t.Fatalf("operations %v, want %v", poll.operations, want)
		}
		wantRewind := map[string]map[int32]kgo.EpochOffset{"events": {0: {Epoch: 3, Offset: 11}}}
		if !reflect.DeepEqual(poll.rewound, wantRewind) {
			t.Fatalf("rewound %v, want %v", poll.rewound, wantRewind)
		}
		if len(poll.commitLog[0]) != 2 || poll.firstCommit.Sub(started) != 54*time.Second {
			t.Fatalf("first commit = %v, deadline = %s, want two records and 54s", poll.commitLog[0], poll.firstCommit.Sub(started))
		}
		wantOffsets := map[int32]int64{0: 10, 1: 20}
		for _, record := range poll.commitLog[0] {
			if want, ok := wantOffsets[record.Partition]; !ok || record.Offset != want {
				t.Errorf("committed unexpected record at %d:%d", record.Partition, record.Offset)
			}
			delete(wantOffsets, record.Partition)
		}
		if last := poll.commitLog[1]; len(last) != 1 || last[0].Partition != 0 || last[0].Offset != 12 {
			t.Fatalf("second commit = %v, want partition 0 at offset 12", last)
		}
	})
}

func TestHandleRecordHonorsConfiguredRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := NewServer(MaxRetries(4), RetryBackoff(10*time.Second), DLQSuffix(""),
			Logger(slog.New(slog.DiscardHandler)))
		cause := errors.New("temporarily unavailable")
		attempts := 0
		err := srv.handleRecord(t.Context(), nil, func(context.Context, *Message) error {
			attempts++
			return cause
		}, &kgo.Record{Topic: "events"})
		if !errors.Is(err, cause) || attempts != 5 {
			t.Fatalf("handler attempted %d times, returned %v, want 5 attempts and %v", attempts, err, cause)
		}
	})
}
