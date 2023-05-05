ALTER TABLE `datasets`
    ADD COLUMN `capacity` varchar(255) not null,
    ADD COLUMN `labels` json,
    Add COLUMN `extra` json;

ALTER TABLE `modelsets`
    ADD COLUMN `capacity` varchar(255) not null,
    ADD COLUMN `labels` json,
    Add COLUMN `extra` json;


ALTER TABLE `codesets`
    ADD COLUMN `capacity` varchar(255) not null,
    ADD COLUMN `labels` json,
    Add COLUMN `extra` json;

ALTER TABLE `codesets`
    DROP COLUMN `repo`,
    DROP COLUMN `revision`,
    DROP COLUMN `username`,
    DROP COLUMN `password`;