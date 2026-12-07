-- 089_frontend_packages.sql: custom frontend packages storage.
--
-- This table stores metadata about custom frontend packages installed by
-- administrators. Each package is a ZIP file containing a complete React SPA
-- (index.html + assets/) that can replace the embedded default frontend at
-- runtime without rebuilding or restarting the panel.
--
-- The actual frontend files are stored on disk under
-- <DataDir>/frontends/<package-id>/ and are served by the dynamic filesystem
-- selector in internal/ui/embed.go. The database only tracks metadata.
--
-- active_package_id in the settings table tracks which frontend is currently
-- active (empty = embedded default). This is a separate key so the frontend
-- selection persists across restarts without requiring a dedicated table row.

CREATE TABLE IF NOT EXISTS frontend_packages (
    id          TEXT    PRIMARY KEY,          -- stable id, e.g. "fp-<timestamp>"
    name        TEXT    NOT NULL,             -- human-readable name
    description TEXT    NOT NULL DEFAULT '',  -- optional description
    version     TEXT    NOT NULL DEFAULT '',  -- package version (from manifest if present)
    path        TEXT    NOT NULL,             -- absolute path to extracted package on disk
    index_html  TEXT    NOT NULL,             -- path to index.html within package (validated at install)
    size_bytes  INTEGER NOT NULL DEFAULT 0,   -- total extracted size in bytes
    file_count  INTEGER NOT NULL DEFAULT 0,   -- number of files in package
    installed_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    installed_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS frontend_packages_installed_by_idx ON frontend_packages(installed_by);

-- Settings key for the currently active frontend package id.
-- Empty string means "embedded default frontend".
-- This is stored in the existing settings table (no new table needed).
-- Key: "active_frontend_package"