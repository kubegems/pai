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

-- fit both mysql and postgresql

-- create region table
create table if not exists regions (
    name varchar(64) not null,
    labels json, -- json labels
    annotations json, -- json annotations
    cluster_name varchar(64) not null,
    description varchar(255),
    creator varchar(64) not null,
    created_at timestamp,
    updated_at timestamp,
    deleted_at timestamp,
    primary key (name)
);

-- create tenant table
create table if not exists tenants (
    name varchar(64) not null,
    labels json, -- json labels
    annotations json, -- json annotations
    description varchar(255),
    creator varchar(64) not null,
    created_at timestamp,
    updated_at timestamp,
    deleted_at timestamp,
    primary key (name)
);

-- create images table
create table if not exists images (
    name varchar(64) not null,
    labels json, -- json labels
    annotations json, -- json annotations
    tenant varchar(64) not null,
    public tinyint(1) not null default 0,
    image varchar(255) not null,
    config json, -- json config
    description varchar(255),
    creator varchar(64) not null,
    created_at timestamp,
    updated_at timestamp,
    deleted_at timestamp,
    primary key (name,tenant)
);

create index images_public on images (public);

-- create audit_logs table
create table if not exists audit_logs (
    username varchar(64),
    action varchar(64),
    region varchar(64),
    tenant varchar(64),
    resource varchar(255) not null,
    resource_name varchar(255) not null,
    operation_time timestamp not null,
    latency bigint,
    metadata json, -- json metadata
    request json, -- json request
    response json, -- json response
    status_code int, -- http status code
    created_at timestamp
);

-- create index for audit_logs table
create index audit_logs_operation_time on audit_logs (operation_time);
create index audit_logs_resource on audit_logs (resource, resource_name);
