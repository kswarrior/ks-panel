package models

import (
	"time"
)

// FrontendPackage represents a custom frontend package installed by an administrator.
// Each package is a ZIP file containing a complete React SPA (index.html + assets/)
// that can replace the embedded default frontend at runtime without rebuilding or
// restarting the panel.
type FrontendPackage struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Version      string    `json:"version"`
	Path         string    `json:"path"`          // absolute path to extracted package on disk
	IndexHTML    string    `json:"index_html"`    // path to index.html within package
	SizeBytes    int64     `json:"size_bytes"`
	FileCount    int       `json:"file_count"`
	InstalledBy  *int64    `json:"installed_by,omitempty"`
	InstalledAt  time.Time `json:"installed_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// FrontendPackageWithInstaller extends FrontendPackage with the username of
// the admin who installed it, used by the admin management view.
type FrontendPackageWithInstaller struct {
	FrontendPackage
	InstallerName string `json:"installer_name,omitempty"`
}