-- 090_instance_permission_key_rename.sql: align instance permission keys with
-- the panel page names (Ports, Env, Automation, Manage, SFTP).
--
-- See sqlite/090 for the full rationale. MySQL's REPLACE() is text-only and
-- dialect-identical to SQLite/Postgres here, so the statements are the same.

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
