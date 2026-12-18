CREATE TABLE `todos` (
    `id` char(36) NOT NULL,
    `created_at` timestamp NOT NULL,
    `updated_at` timestamp NOT NULL,
    `title` varchar(255) NOT NULL DEFAULT '',
    `content` varchar(255) NOT NULL DEFAULT '',
    `completed` bool NOT NULL DEFAULT 0,
    `status` int NOT NULL DEFAULT 1,
    PRIMARY KEY (`id`),
    INDEX `todo_status` (`status`),
    INDEX `todo_updated_at` (`updated_at`)
) CHARSET utf8mb4 COLLATE utf8mb4_bin;
