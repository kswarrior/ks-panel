-- 095_theme_user_settings.sql: per-user values for theme-defined settings.
--
-- The theme spec (themes.spec) may declare a settings_schema (see the Theme
-- Studio Advanced tab). Each user picks their own values without forking the
-- shared theme: this table stores one JSON object per (user, theme). LOCAL
-- themes keep their values in localStorage only; GLOBAL themes persist here
-- so a user's choices follow them across browsers/devices.
--
-- Values are validated against the theme's current settings_schema on every
-- write. Unknown keys are dropped, numbers are clamped to min/max, and select
-- values must match a declared option, so a stale or hostile client cannot
-- push arbitrary CSS values into another user's rendering path.
-- Rows cascade-delete with the user and with the theme.

CREATE TABLE IF NOT EXISTS theme_user_settings (
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    theme_id   VARCHAR(128) NOT NULL REFERENCES themes(id) ON DELETE CASCADE,
    settings   TEXT NOT NULL DEFAULT '{}',
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, theme_id)
);

CREATE INDEX IF NOT EXISTS idx_theme_user_settings_theme ON theme_user_settings(theme_id);
