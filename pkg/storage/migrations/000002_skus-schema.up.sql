-- create sku table
create table if not exists skus (
    name varchar(255) not null,
    region varchar(255) not null,
    description varchar(255),
    creator varchar(255) not null,
    created_at timestamp,
    updated_at timestamp,
    resources json,
    accelerator varchar(64),
    price double(16,2),
    flops varchar(255),
    primary key (region, name),
    foreign key (region) references regions (name) on delete cascade
);