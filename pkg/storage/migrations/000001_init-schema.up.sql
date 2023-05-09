-- fit both mysql and postgresql

-- create region table
create table if not exists regions (
    name varchar(255) not null,
    cluster_name varchar(255) not null,
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    primary key (name)
);

-- create tenant table
create table if not exists tenants (
    name varchar(255) not null,
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    primary key (name)
);
 
-- create region_tenant table
create table if not exists regiontenants (
    name varchar(255) not null,
    region varchar(255) not null,
    tenant varchar(255) not null,
    config json, -- json config
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    primary key (region, tenant),
    foreign key (region) references regions (name) on delete cascade,
    foreign key (tenant) references tenants (name) on delete cascade
);

-- create images table
create table if not exists images (
    name varchar(255) not null,
    tenant varchar(255) not null,
    public tinyint(1) not null default 0,
    image varchar(255) not null,
    framework varchar(255),
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    primary key (name,tenant),
    foreign key (tenant) references tenants (name) on delete cascade
);

-- create codeset table
create table if not exists codesets (
    name varchar(255) not null,
    region varchar(255) not null,
    tenant varchar(255) not null,
    capacity varchar(255) not null,
    labels json,
    extra json,
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    primary key (name,region,tenant),
    foreign key (region) references regions (name) on delete cascade,
    foreign key (tenant) references tenants (name) on delete cascade
);

-- create dataset table
create table if not exists datasets (
    name varchar(255) not null,
    region varchar(255) not null,
    tenant varchar(255) not null,
    capacity varchar(255) not null,
    labels json,
    extra json,
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    primary key (name,region,tenant),
    foreign key (region) references regions (name) on delete cascade,
    foreign key (tenant) references tenants (name) on delete cascade
);

-- create modelset table
create table if not exists modelsets (
    name varchar(255) not null,
    region varchar(255) not null,
    tenant varchar(255) not null,
    capacity varchar(255) not null,
    labels json,
    extra json,
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    primary key (name,region,tenant),
    foreign key (region) references regions (name) on delete cascade,
    foreign key (tenant) references tenants (name) on delete cascade
);

-- create job table
create table if not exists jobs (
    name varchar(255) not null,
    region varchar(255) not null,
    tenant varchar(255) not null,
    type varchar(64) not null,
    config json, -- json config
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    primary key (name,region,tenant),
    foreign key (region) references regions (name) on delete cascade,
    foreign key (tenant) references tenants (name) on delete cascade
);

-- create audit_logs table
create table if not exists audit_logs (
    username varchar(255),
    action varchar(64),
    region varchar(255),
    tenant varchar(255),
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

-- create sku table
create table if not exists skus (
    name varchar(255) not null,
    region varchar(255) not null,
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    resources json,
    config json, -- json config
    enabled tinyint(1) not null default 0,
    primary key (region, name),
    foreign key (region) references regions (name) on delete cascade
);

-- create workspace table
create table if not exists workspaces (
    name varchar(255) not null,
    region varchar(255) not null,
    tenant varchar(255) not null,
    config json, -- json config
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    primary key (name,region,tenant),
    foreign key (region) references regions (name) on delete cascade,
    foreign key (tenant) references tenants (name) on delete cascade
);