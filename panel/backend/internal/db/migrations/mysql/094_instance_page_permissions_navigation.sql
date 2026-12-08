-- 094_instance_page_permissions_navigation.sql: per-page access control.
-- See sqlite/094 for the rationale. JSON text columns; empty string == no
-- page-level restriction beyond instance membership.

ALTER TABLE instance_pages ADD COLUMN permissions TEXT NOT NULL DEFAULT '';
ALTER TABLE instance_pages ADD COLUMN navigation TEXT NOT NULL DEFAULT '';
