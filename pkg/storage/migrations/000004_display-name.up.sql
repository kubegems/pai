ALTER TABLE `regions` ADD COLUMN `display_name` varchar(128) null;
ALTER TABLE `tenants` ADD COLUMN `display_name` varchar(128) null;
ALTER TABLE `images` ADD COLUMN `display_name` varchar(128) null;