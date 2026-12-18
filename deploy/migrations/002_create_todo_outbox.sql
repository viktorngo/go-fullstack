CREATE TABLE `todo_outbox` (
    `id` bigint NOT NULL AUTO_INCREMENT,
    `event_id` char(36) NOT NULL,
    `todo_id` char(36) NOT NULL,
    `event_type` varchar(255) NOT NULL,
    `payload` blob NOT NULL,
    `trace_headers` json NOT NULL,
    `available_at` datetime(6) NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE INDEX `event_id` (`event_id`),
    INDEX `todo_outbox_available_idx` (`available_at`, `id`),
    INDEX `todo_outbox_todo_idx` (`todo_id`, `id`)
) CHARSET utf8mb4 COLLATE utf8mb4_bin;
