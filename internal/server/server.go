package server

import (
	"github.com/google/wire"
)

// ProviderSet is server providers. Each mode of cmd/server picks the servers it
// runs: api the HTTP/gRPC ones, worker the Kafka and Temporal ones.
var ProviderSet = wire.NewSet(NewGRPCServer, NewHTTPServer, NewKafkaServer, NewTemporalServer)
