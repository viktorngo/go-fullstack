-- Modify "todos" table
ALTER TABLE `todos` ADD COLUMN `priority` bigint NULL AFTER `title`;
