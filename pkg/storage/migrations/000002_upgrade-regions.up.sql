ALTER TABLE `kubegems-pai`.`regions` ADD COLUMN (
    `rdma_network_attachment_name` VARCHAR(128) NULL DEFAULT NULL,
    `rdma_network_cidr` VARCHAR(128) NULL DEFAULT NULL,
    `rdma_networ_device_name` VARCHAR(128) NULL DEFAULT NULL
);