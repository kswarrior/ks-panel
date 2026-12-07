-- 090_instance_permission_key_rename.sql: align instance permission keys with
-- the panel page names (Ports, Env, Automation, Manage, SFTP).
--
-- instance_users.permissions is a JSON array of catalog keys. Rewrite the old
-- prefixes in place so existing linked sub-users keep the grants they were
-- given. Keys that were dropped from the catalog are removed too.
--
-- The runner replays every migration on each launch, so every statement must
-- be idempotent: renaming an already-renamed key is a no-op, and the removal
-- patterns disappear after the first successful pass.

UPDATE instance_users SET permissions = REPLACE(permissions, '"allocation.read"', '"port.read"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"allocation.update"', '"port.update"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"startup.read"', '"env.read"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"startup.update"', '"env.update"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"file.sftp"', '"sftp.access"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"schedule.create"', '"automation.create"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"schedule.read"', '"automation.read"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"schedule.update"', '"automation.update"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"schedule.delete"', '"automation.delete"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"settings.rename"', '"manage.rename"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"settings.update"', '"manage.update"');

-- Removed keys. Drop the non-first element form first, then the first-element
-- form, so a middle/last entry leaves valid JSON behind.
UPDATE instance_users SET permissions = REPLACE(permissions, ',"allocation.create"', '');
UPDATE instance_users SET permissions = REPLACE(permissions, '"allocation.create",', '');
UPDATE instance_users SET permissions = REPLACE(permissions, ',"allocation.delete"', '');
UPDATE instance_users SET permissions = REPLACE(permissions, '"allocation.delete",', '');
UPDATE instance_users SET permissions = REPLACE(permissions, ',"startup.docker"', '');
UPDATE instance_users SET permissions = REPLACE(permissions, '"startup.docker",', '');
UPDATE instance_users SET permissions = REPLACE(permissions, ',"settings.reinstall"', '');
UPDATE instance_users SET permissions = REPLACE(permissions, '"settings.reinstall",', '');

-- Single-element arrays (no comma to key off).
UPDATE instance_users SET permissions = '[]' WHERE permissions = '["allocation.create"]';
UPDATE instance_users SET permissions = '[]' WHERE permissions = '["allocation.delete"]';
UPDATE instance_users SET permissions = '[]' WHERE permissions = '["startup.docker"]';
UPDATE instance_users SET permissions = '[]' WHERE permissions = '["settings.reinstall"]';
