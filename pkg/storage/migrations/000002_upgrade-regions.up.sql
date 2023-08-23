-- Copyright (C) 2023 The Kubegems Authors
--
-- This program is free software: you can redistribute it and/or modify
-- it under the terms of the GNU Affero General Public License as published
-- by the Free Software Foundation, either version 3 of the License, or
-- (at your option) any later version.
--
-- This program is distributed in the hope that it will be useful,
-- but WITHOUT ANY WARRANTY; without even the implied warranty of
-- MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
-- GNU Affero General Public License for more details.
--
-- You should have received a copy of the GNU Affero General Public License
-- along with this program.  If not, see <https://www.gnu.org/licenses/>.

ALTER TABLE `kubegems-pai`.`regions` ADD COLUMN (
    `rdma_network_attachment_name` VARCHAR(128) NULL DEFAULT NULL,
    `rdma_network_c_id_r` VARCHAR(128) NULL DEFAULT NULL,
    `rdma_network_device_name` VARCHAR(128) NULL DEFAULT NULL
);