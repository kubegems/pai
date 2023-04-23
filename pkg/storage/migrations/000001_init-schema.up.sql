-- create region table
create table if not exists `regions` (
    `name` varchar(255) not null,
    `description` varchar(255),
    `creator` varchar(255) not null,
    `created_at` datetime default current_timestamp,
    `updated_at` datetime default current_timestamp on update current_timestamp,
    primary key (`name`)
);

-- create tenant table
create table if not exists `tenants` (
    `name` varchar(255) not null,
    `description` varchar(255),
    `creator` varchar(255) not null,
    `created_at` datetime default current_timestamp,
    `updated_at` datetime default current_timestamp on update current_timestamp,
    primary key (`name`)
);
 
-- create region_tenant table
create table if not exists `regiontenants` (
    `name` varchar(255) not null,
    `region` varchar(255) not null,
    `tenant` varchar(255) not null,
    `description` varchar(255),
    `creator` varchar(255) not null,
    `created_at` datetime default current_timestamp,
    `updated_at` datetime default current_timestamp on update current_timestamp,
    primary key (`region`, `tenant`),
    foreign key (`region`) references `regions` (`name`) on delete cascade,
    foreign key (`tenant`) references `tenants` (`name`) on delete cascade
);

-- create framework table
create table if not exists `frameworks` (
    `name` varchar(255) not null,
    `tenant` varchar(255) not null,
    `public` tinyint(1) default 0,
    `image` varchar(255) not null,
    `framework` varchar(255),
    `description` varchar(255),
    `creator` varchar(255) not null,
    `created_at` datetime default current_timestamp,
    `updated_at` datetime default current_timestamp on update current_timestamp,
    primary key (`name`,`tenant`),
    foreign key (`tenant`) references `tenants` (`name`) on delete cascade
);

-- create codeset table
create table if not exists `codesets` (
    `name` varchar(255) not null,
    `region` varchar(255) not null,
    `tenant` varchar(255) not null,
    `repo` varchar(255) not null,
    `revision` varchar(255) not null,
    `username` varchar(255) not null,
    `password` varchar(255) not null,
    `description` varchar(255),
    `creator` varchar(255) not null,
    `created_at` datetime default current_timestamp,
    `updated_at` datetime default current_timestamp on update current_timestamp,
    primary key (`name`,`region`,`tenant`),
    foreign key (`region`) references `regions` (`name`) on delete cascade,
    foreign key (`tenant`) references `tenants` (`name`) on delete cascade
);

-- create dataset table
create table if not exists `datasets` (
    `name` varchar(255) not null,
    `region` varchar(255) not null,
    `tenant` varchar(255) not null,
    `description` varchar(255),
    `creator` varchar(255) not null,
    `created_at` datetime default current_timestamp,
    `updated_at` datetime default current_timestamp on update current_timestamp,
    primary key (`name`,`region`,`tenant`),
    foreign key (`region`) references `regions` (`name`) on delete cascade,
    foreign key (`tenant`) references `tenants` (`name`) on delete cascade
);

-- create modelset table
create table if not exists `modelsets` (
    `name` varchar(255) not null,
    `region` varchar(255) not null,
    `tenant` varchar(255) not null,
    `description` varchar(255),
    `creator` varchar(255) not null,
    `created_at` datetime default current_timestamp,
    `updated_at` datetime default current_timestamp on update current_timestamp,
    primary key (`name`,`region`,`tenant`),
    foreign key (`region`) references `regions` (`name`) on delete cascade,
    foreign key (`tenant`) references `tenants` (`name`) on delete cascade
);

-- create job table
create table if not exists `jobs` (
    `name` varchar(255) not null,
    `region` varchar(255) not null,
    `tenant` varchar(255) not null,
    `type` varchar(64) not null,
    `config` json, -- json config
    `description` varchar(255),
    `creator` varchar(255) not null,
    `created_at` datetime default current_timestamp,
    `updated_at` datetime default current_timestamp on update current_timestamp,
    primary key (`name`,`region`,`tenant`),
    foreign key (`region`) references `regions` (`name`) on delete cascade,
    foreign key (`tenant`) references `tenants` (`name`) on delete cascade
);
