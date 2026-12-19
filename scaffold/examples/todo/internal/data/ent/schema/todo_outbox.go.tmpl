package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// TodoOutbox stores the Kafka record until the broker acknowledges delivery.
type TodoOutbox struct{ ent.Schema }

func (TodoOutbox) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "todo_outbox"}}
}

func (TodoOutbox) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id"),
		field.UUID("event_id", uuid.Nil).Default(newUUID).Unique().Immutable(),
		field.UUID("todo_id", uuid.Nil).Immutable(),
		field.String("event_type").Immutable(),
		field.Bytes("payload").Immutable(),
		field.JSON("trace_headers", map[string]string{}).Immutable(),
		field.Time("available_at").Default(time.Now).
			SchemaType(map[string]string{dialect.MySQL: "datetime(6)"}),
	}
}

func (TodoOutbox) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("available_at", "id").StorageKey("todo_outbox_available_idx"),
		index.Fields("todo_id", "id").StorageKey("todo_outbox_todo_idx"),
	}
}
