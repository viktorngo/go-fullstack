CREATE TABLE IF NOT EXISTS todo_outbox (
    id BIGINT NOT NULL AUTO_INCREMENT,
    event_id CHAR(36) NOT NULL,
    todo_id CHAR(36) NOT NULL,
    event_type VARCHAR(255) NOT NULL,
    payload BLOB NOT NULL,
    trace_headers JSON NOT NULL,
    available_at DATETIME(6) NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY event_id (event_id),
    KEY todo_outbox_available_idx (available_at, id),
    KEY todo_outbox_todo_idx (todo_id, id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;
