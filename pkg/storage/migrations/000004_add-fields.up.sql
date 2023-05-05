ALTER TABLE `datasets`
    Add COLUMN `status` varchar(255);

ALTER TABLE `modelsets`
    Add COLUMN `status` varchar(255);


ALTER TABLE `codesets`
    Add COLUMN `status` varchar(255);