-- Create "inventory_items" table
CREATE TABLE `inventory_items` (
  `sku` varchar(255) NOT NULL,
  `created_at` timestamp NOT NULL,
  `updated_at` timestamp NOT NULL,
  `unit_price` bigint NOT NULL,
  `on_hand` int NOT NULL,
  `reserved` int NOT NULL DEFAULT 0,
  `version` bigint NOT NULL DEFAULT 1,
  PRIMARY KEY (`sku`),
  INDEX `inventoryitem_updated_at` (`updated_at`),
  CONSTRAINT `inventory_items_stock_check` CHECK ((`unit_price` >= 0) and (`reserved` >= 0) and (`reserved` <= `on_hand`))
) CHARSET utf8mb4 COLLATE utf8mb4_bin;
-- Create "orders" table
CREATE TABLE `orders` (
  `id` char(36) NOT NULL,
  `created_at` timestamp NOT NULL,
  `updated_at` timestamp NOT NULL,
  `customer_id` varchar(255) NOT NULL,
  `status` int NOT NULL,
  `cancel_reason` int NOT NULL DEFAULT 0,
  `total` bigint NOT NULL,
  `version` bigint NOT NULL DEFAULT 1,
  PRIMARY KEY (`id`),
  INDEX `order_customer_id_created_at` (`customer_id`, `created_at`),
  INDEX `order_status_created_at` (`status`, `created_at`),
  INDEX `order_updated_at` (`updated_at`)
) CHARSET utf8mb4 COLLATE utf8mb4_bin;
-- Create "outbox" table
CREATE TABLE `outbox` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `event_id` char(36) NOT NULL,
  `aggregate_id` char(36) NOT NULL,
  `event_type` varchar(255) NOT NULL,
  `payload` blob NOT NULL,
  `trace_headers` json NOT NULL,
  `available_at` datetime(6) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE INDEX `event_id` (`event_id`),
  INDEX `outbox_aggregate_idx` (`aggregate_id`, `id`),
  INDEX `outbox_available_idx` (`available_at`, `id`)
) CHARSET utf8mb4 COLLATE utf8mb4_bin;
-- Create "stock_reservations" table
CREATE TABLE `stock_reservations` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `order_id` char(36) NOT NULL,
  `sku` varchar(255) NOT NULL,
  `quantity` int NOT NULL,
  `created_at` timestamp NOT NULL,
  `released_at` timestamp NULL,
  PRIMARY KEY (`id`),
  UNIQUE INDEX `stockreservation_order_id_sku` (`order_id`, `sku`)
) CHARSET utf8mb4 COLLATE utf8mb4_bin;
-- Create "order_lines" table
CREATE TABLE `order_lines` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `sku` varchar(255) NOT NULL,
  `quantity` int NOT NULL,
  `unit_price` bigint NOT NULL,
  `order_id` char(36) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE INDEX `orderline_order_id_sku` (`order_id`, `sku`),
  CONSTRAINT `order_lines_orders_lines` FOREIGN KEY (`order_id`) REFERENCES `orders` (`id`) ON UPDATE NO ACTION ON DELETE NO ACTION
) CHARSET utf8mb4 COLLATE utf8mb4_bin;
