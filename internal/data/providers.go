package data

import "github.com/google/wire"

// ProviderSet is data providers for the API and worker demo.
var ProviderSet = wire.NewSet(
	NewData,
	NewTodoRepo,
	NewTodoOutboxRelay,
	NewTemporalClient,
	NewTodoReminderScheduler,
)
