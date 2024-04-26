-- create storagesettemplates table
create table if not exists storagesettemplates (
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
    primary key (name,kind)
);

-- create jobtemplates table
create table if not exists jobtemplates (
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
    primary key (name,kind)
);
