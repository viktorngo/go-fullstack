package kafka

import (
	"errors"
	"testing"

	"github.com/twmb/franz-go/pkg/kadm"
)

func TestLagByTopicMeasuresRetainedBacklog(t *testing.T) {
	topics := []string{"events", "empty"}
	starts := kadm.ListedOffsets{
		"events": {0: {Offset: 10}, 1: {Offset: 0}, 2: {Offset: 20}, 3: {Offset: 30}},
		"empty":  {0: {Offset: 2}},
	}
	ends := kadm.ListedOffsets{
		"events": {0: {Offset: 14}, 1: {Offset: 17}, 2: {Offset: 23}, 3: {Offset: 31}},
		"empty":  {0: {Offset: 2}},
	}
	commits := kadm.OffsetResponses{
		"events": {1: {Offset: kadm.Offset{At: 15}}, 2: {Offset: kadm.Offset{At: 15}}, 3: {Offset: kadm.Offset{At: 32}}},
	}
	lag, err := lagByTopic(topics, commits, starts, ends)
	if err != nil {
		t.Fatal(err)
	}
	if empty, ok := lag["empty"]; lag["events"] != 9 || !ok || empty != 0 {
		t.Fatalf("lag = %v, want events=9 and empty=0", lag)
	}

	brokerErr := errors.New("offset unavailable")
	ends["events"][0] = kadm.ListedOffset{Err: brokerErr}
	if lag, err := lagByTopic(topics, commits, starts, ends); !errors.Is(err, brokerErr) || lag != nil {
		t.Fatalf("lag = %v, error = %v, want no sample and %v", lag, err, brokerErr)
	}
}
