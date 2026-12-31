// This test runs inside a generated project so it uses the shipped MSK signer
// integration. The root staging smoke test copies it into internal/security.
package security

import (
	"context"
	"maps"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/viktorngo/go-fullstack/internal/conf"
)

func TestMSKStagingReconnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	brokers := strings.Fields(strings.ReplaceAll(os.Getenv("MSK_STAGING_BROKERS"), ",", " "))
	if len(brokers) == 0 {
		t.Fatal("MSK_STAGING_BROKERS must contain an IAM bootstrap broker")
	}
	topic := strings.TrimSpace(os.Getenv("MSK_STAGING_TOPIC"))
	roleARN := strings.TrimSpace(os.Getenv("MSK_STAGING_ROLE_ARN"))
	if topic == "" || roleARN == "" {
		t.Fatal("MSK_STAGING_TOPIC and MSK_STAGING_ROLE_ARN are required")
	}

	cfg, err := config.LoadDefaultConfig(ctx)
	mskSmokeOK(t, err, "load AWS configuration")
	if cfg.Region == "" {
		t.Fatal("set AWS_REGION to the MSK cluster Region")
	}
	group := "go-fullstack-msk-smoke-" + uuid.NewString()
	provider := stscreds.NewAssumeRoleProvider(sts.NewFromConfig(cfg), roleARN, func(o *stscreds.AssumeRoleOptions) {
		o.RoleSessionName = group
	})
	credentials := aws.NewCredentialsCache(provider)
	initial, err := credentials.Retrieve(ctx)
	mskSmokeOK(t, err, "assume the staging role")

	tlsConfig, err := TLSConfig(&conf.TLS{Enabled: "true"})
	mskSmokeOK(t, err, "configure TLS")
	opts := []kgo.Opt{kgo.WithContext(ctx), kgo.SeedBrokers(brokers...), kgo.DialTLSConfig(tlsConfig)}
	producer := newMSKSmokeClient(t, cfg.Region, credentials, opts)
	consumer := newMSKSmokeClient(t, cfg.Region, credentials, append(slices.Clone(opts),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
	))

	mskSmokeRoundTrip(t, ctx, producer.Client, consumer.Client, topic, group, "before")
	producer.requireAuthentication(t, "producer", initial.AccessKeyID, 0)
	consumer.requireAuthentication(t, "consumer", initial.AccessKeyID, 0)

	credentials.Invalidate()
	refreshed, err := credentials.Retrieve(ctx)
	mskSmokeOK(t, err, "refresh the staging role credentials")
	if refreshed.AccessKeyID == initial.AccessKeyID {
		t.Fatal("STS returned the same access key after invalidating the cache")
	}
	producerBaseline := producer.disconnect(t, "producer")
	consumerBaseline := consumer.disconnect(t, "consumer")

	mskSmokeRoundTrip(t, ctx, producer.Client, consumer.Client, topic, group, "after")
	producer.requireAuthentication(t, "producer", refreshed.AccessKeyID, producerBaseline)
	consumer.requireAuthentication(t, "consumer", refreshed.AccessKeyID, consumerBaseline)
	t.Log("Producer and consumer reconnected with refreshed STS credentials")
}

func mskSmokeRoundTrip(t *testing.T, ctx context.Context, producer, consumer *kgo.Client, topic, key, phase string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	sent := &kgo.Record{Topic: topic, Key: []byte(key), Value: []byte(phase)}
	mskSmokeOK(t, producer.ProduceSync(ctx, sent).FirstErr(), "produce "+phase+" reconnect")
	for ctx.Err() == nil {
		fetches := consumer.PollRecords(ctx, 100)
		mskSmokeOK(t, fetches.Err(), "consume "+phase+" reconnect")
		for _, record := range fetches.Records() {
			if record.Partition != sent.Partition || record.Offset != sent.Offset || string(record.Key) != key || string(record.Value) != phase {
				continue
			}
			mskSmokeOK(t, consumer.CommitRecords(ctx, record), "commit "+phase+" reconnect")
			t.Logf("Delivered the %s-reconnect record at partition %d offset %d", phase, record.Partition, record.Offset)
			return
		}
	}
	t.Fatalf("record was not received %s reconnect: %v", phase, ctx.Err())
}

type mskSmokeClient struct {
	*kgo.Client
	mu          sync.Mutex
	connections map[net.Conn]struct{}
	opened      int
	accessKeyID string
}

func newMSKSmokeClient(t *testing.T, region string, credentials aws.CredentialsProvider, opts []kgo.Opt) *mskSmokeClient {
	t.Helper()
	probe := &mskSmokeClient{connections: make(map[net.Conn]struct{})}
	observed := aws.CredentialsProviderFunc(func(ctx context.Context) (aws.Credentials, error) {
		creds, err := credentials.Retrieve(ctx)
		if err == nil {
			probe.mu.Lock()
			probe.accessKeyID = creds.AccessKeyID
			probe.mu.Unlock()
		}
		return creds, err
	})
	client, err := kgo.NewClient(append(slices.Clone(opts), kgo.SASL(awsMSKMechanism(region, observed)), kgo.WithHooks(probe))...)
	mskSmokeOK(t, err, "create the Kafka client")
	t.Cleanup(client.Close)
	probe.Client = client
	return probe
}

func (c *mskSmokeClient) OnBrokerConnect(_ kgo.BrokerMetadata, _ time.Duration, conn net.Conn, err error) {
	if err == nil {
		c.mu.Lock()
		c.connections[conn] = struct{}{}
		c.opened++
		c.mu.Unlock()
	}
}

func (c *mskSmokeClient) OnBrokerDisconnect(_ kgo.BrokerMetadata, conn net.Conn) {
	c.mu.Lock()
	delete(c.connections, conn)
	c.mu.Unlock()
}

func (c *mskSmokeClient) disconnect(t *testing.T, name string) int {
	t.Helper()
	c.mu.Lock()
	connections := slices.Collect(maps.Keys(c.connections))
	opened := c.opened
	c.mu.Unlock()
	if len(connections) == 0 {
		t.Fatalf("%s has no broker connection to close", name)
	}
	for _, conn := range connections {
		_ = conn.SetDeadline(time.Now())
		_ = conn.Close()
	}
	return opened
}

func (c *mskSmokeClient) requireAuthentication(t *testing.T, name, accessKeyID string, baseline int) {
	t.Helper()
	c.mu.Lock()
	opened, observed := c.opened, c.accessKeyID
	c.mu.Unlock()
	if opened <= baseline || observed != accessKeyID {
		t.Fatalf("%s did not authenticate a new connection with the expected STS credentials", name)
	}
}

func mskSmokeOK(t *testing.T, err error, operation string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", operation, err)
	}
}
