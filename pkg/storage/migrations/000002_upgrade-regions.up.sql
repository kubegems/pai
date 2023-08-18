ALTER TABLE `kubegems-pai`.`regions` ADD COLUMN (
    `rdma_network_attachment_name` VARCHAR(128) NULL DEFAULT NULL,
    `rdma_network_c_id_r` VARCHAR(128) NULL DEFAULT NULL,
    `rdma_network_device_name` VARCHAR(128) NULL DEFAULT NULL
);