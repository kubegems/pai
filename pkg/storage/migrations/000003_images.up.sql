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
--
-- create images table
create table
    if not exists images (
        name varchar(64) not null,
        `display_name` varchar(128) null,
        labels json, -- json labels
        annotations json, -- json annotations
        tenant varchar(64) not null,
        public tinyint (1) not null default 0,
        image varchar(255) not null,
        config json, -- json config
        description varchar(255),
        creator varchar(64) not null,
        created_at timestamp,
        updated_at timestamp,
        deleted_at timestamp,
        primary key (name, tenant)
    );

create index images_public on images (public);

INSERT INTO
    `images` (
        `name`,
        `labels`,
        `annotations`,
        `tenant`,
        `public`,
        `image`,
        `config`,
        `description`,
        `creator`,
        `created_at`,
        `updated_at`
    )
VALUES
    (
        'scipy-notebook',
        '{"os": "ubuntu", "for": "modeling", "python": "3.11", "framework": "notebook", "processor": "gpu"}',
        '{}',
        '',
        1,
        'registry.cn-beijing.aliyuncs.com/kubegems/scipy-notebook:python-3.11',
        '{"auth": {}, "ports": [{"name": "http", "port": 8888}]}',
        'Scientific Jupyter Notebook Python Stack from https://github.com/jupyter/docker-stacks',
        '',
        '2023-08-13 07:18:54',
        '2023-08-13 07:18:54'
    ),
    (
        'pyspark-notebook',
        '{"os": "ubuntu", "for": "modeling", "python": "3.11", "framework": "notebook", "processor": "gpu"}',
        '{}',
        '',
        1,
        'registry.cn-beijing.aliyuncs.com/kubegems/pyspark-notebook:python-3.11',
        '{"auth": {}, "ports": [{"name": "http", "port": 8888}]}',
        'Python and Spark Jupyter Notebook Stack from https://github.com/jupyter/docker-stacks',
        '',
        '2023-08-13 07:18:54',
        '2023-08-13 07:18:54'
    ),
    (
        'ray-2.3.0-cu113',
        '{"os": "ubuntu", "for": "training", "python": "3.8", "framework": "ray", "cuda": "11.3", "processor": "gpu"}',
        '{}',
        '',
        1,
        'registry.cn-beijing.aliyuncs.com/kubegems/ray:2.3.0-py38-cu113',
        '{"auth": {}}',
        'Official Docker Images for Ray, the distributed computing APl',
        '',
        '2023-08-13 07:18:54',
        '2023-08-13 07:18:54'
    ),
    (
        'oneflow-0.8.1',
        '{"os": "ubuntu", "for": "training", "python": "3.8", "framework": "oneflow", "cuda": "11.2", "processor": "gpu"}',
        '{}',
        '',
        1,
        'registry.cn-beijing.aliyuncs.com/kubegems/oneflow-training:0.8.1-gpu-py38-cu112-ubuntu18.04',
        '{"auth": {}}',
        '用于训练任务,oneflow 0.8.1',
        '',
        '2023-08-13 07:18:54',
        '2023-08-13 07:18:54'
    ),
    (
        'xgboost-1.6.0',
        '{"os": "ubuntu", "for": "training", "python": "3.6", "framework": "xgboost", "cuda": "11.2", "processor": "gpu"}',
        '{}',
        '',
        1,
        'registry.cn-beijing.aliyuncs.com/kubegems/xgboost-training:1.6.0-cpu-py36-ubuntu18.04',
        '{"auth": {}}',
        '用于训练任务,xgboost 1.6.0',
        '',
        '2023-08-13 07:18:54',
        '2023-08-13 07:18:54'
    )