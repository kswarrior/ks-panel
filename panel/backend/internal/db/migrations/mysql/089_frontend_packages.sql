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

CREATE TABLE IF NOT EXISTS `frontend_packages` (
    `id`            VARCHAR(64)  PRIMARY KEY,
    `name`          VARCHAR(255) NOT NULL,
    `description`   TEXT         NOT NULL DEFAULT '',
    `version`       VARCHAR(64)  NOT NULL DEFAULT '',
    `path`          VARCHAR(1024) NOT NULL,
    `index_html`    VARCHAR(512) NOT NULL,
    `size_bytes`    BIGINT       NOT NULL DEFAULT 0,
    `file_count`    INT          NOT NULL DEFAULT 0,
    `installed_by`  BIGINT       NULL,
    `installed_at`  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT `fk_frontend_packages_installed_by` FOREIGN KEY (`installed_by`) REFERENCES `users`(`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE INDEX `idx_frontend_packages_installed_by` ON `frontend_packages`(`installed_by`);

-- Settings key for the currently active frontend package id.
-- Empty string means "embedded default frontend".
-- This is stored in the existing settings table (no new table needed).
-- Key: "active_frontend_package"