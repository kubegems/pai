ALTER TABLE `datasets`
    DROP COLUMN `capacity`,
    DROP COLUMN `labels`,
    DROP COLUMN `extra`;

ALTER TABLE `modelsets`
    DROP COLUMN `capacity`,
    DROP COLUMN `labels`,
    DROP COLUMN `extra`;


ALTER TABLE `codesets`
    DROP COLUMN `capacity`,
    DROP COLUMN `labels`,
    DROP COLUMN `extra`;

ALTER TABLE `codesets`
    ADD COLUMN repo varchar(255) not null,
    ADD COLUMN revision varchar(255) not null,
    ADD COLUMN username varchar(255) not null,
    ADD COLUMN password varchar(255) not null;