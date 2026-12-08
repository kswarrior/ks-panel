-- 094_instance_page_permissions_navigation.sql: per-page access control.
--
-- Custom instance pages can declare which instance-scoped permission keys may
-- view them (permissions) and how they appear in the sidebar (navigation).
-- Both columns hold JSON text: permissions is an array of {key,label?,
-- description?} objects (or plain key strings), navigation is
-- {"visible_if": ["..."], "hidden": false}. Empty string == no restriction
-- beyond instance membership. The backend validates every key against the
-- instance permission catalog and enforces it on page reads, KV and actions.

ALTER TABLE instance_pages ADD COLUMN permissions TEXT NOT NULL DEFAULT '';
ALTER TABLE instance_pages ADD COLUMN navigation TEXT NOT NULL DEFAULT '';
