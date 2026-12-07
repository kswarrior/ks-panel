-- 091_instance_permission_page_names.sql: final rename of instance permission
-- keys so every prefix is exactly a panel page name (Terminal, Details,
-- Users, Files, Ports, Databases).
--
-- See sqlite/091 for the full rationale. Postgres REPLACE() is text-only and
-- dialect-identical across engines, so the statements are the same.

UPDATE instance_users SET permissions = REPLACE(permissions, '"control.console"', '"terminal.access"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"control.start"', '"details.start"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"control.stop"', '"details.stop"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"control.restart"', '"details.restart"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"control.kill"', '"details.kill"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"control.reinstall"', '"details.reinstall"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"control.suspend"', '"details.suspend"');

UPDATE instance_users SET permissions = REPLACE(permissions, '"user.create"', '"users.create"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"user.read"', '"users.read"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"user.update"', '"users.update"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"user.delete"', '"users.delete"');

UPDATE instance_users SET permissions = REPLACE(permissions, '"file.create"', '"files.create"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"file.read"', '"files.read"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"file.update"', '"files.update"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"file.delete"', '"files.delete"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"file.archive"', '"files.archive"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"file.sftp"', '"sftp.access"');

UPDATE instance_users SET permissions = REPLACE(permissions, '"port.read"', '"ports.read"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"port.update"', '"ports.update"');

UPDATE instance_users SET permissions = REPLACE(permissions, '"database.create"', '"databases.create"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"database.read"', '"databases.read"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"database.update"', '"databases.update"');
UPDATE instance_users SET permissions = REPLACE(permissions, '"database.delete"', '"databases.delete"');
