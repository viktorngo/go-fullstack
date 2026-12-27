-- Modify "orders" table
ALTER TABLE `orders` ADD COLUMN `request_id` char(36) NULL, ADD INDEX `order_created_at` (`created_at`), ADD UNIQUE INDEX `order_customer_id_request_id` (`customer_id`, `request_id`);
