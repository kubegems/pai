-- Copyright 2025 The Kubegems Authors
--
-- Licensed under the Apache License, Version 2.0 (the "License");
-- you may not use this file except in compliance with the License.
-- You may obtain a copy of the License at
--
--     http://www.apache.org/licenses/LICENSE-2.0
--
-- Unless required by applicable law or agreed to in writing, software
-- distributed under the License is distributed on an "AS IS" BASIS,
-- WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
-- See the License for the specific language governing permissions and
-- limitations under the License.

-- create storagesettemplates table
create table
    if not exists storagesettemplates (
        name varchar(64) not null,
        display_name varchar(128) null,
        labels json, -- json labels
        annotations json, -- json annotations
        description varchar(255),
        creator varchar(64) not null,
        created_at timestamp,
        updated_at timestamp,
        deleted_at timestamp,
        kind varchar(64) not null,
        config json, -- json config
        downloaders json,
        is_system boolean default true,
        public boolean default true,
        source varchar(64),
        primary key (name, kind)
    );