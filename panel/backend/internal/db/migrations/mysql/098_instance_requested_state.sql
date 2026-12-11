-- 098_instance_requested_state.sql: Add requested_state and lock_version to instances
-- to distinguish requested state from actual runtime state and prevent race conditions.

ALTER TABLE `instances` ADD COLUMN `requested_state` VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE `instances` ADD COLUMN `lock_version` INT NOT NULL DEFAULT 0;

CREATE INDEX `instances_requested_state_idx` ON `instances`(`requested_state`);