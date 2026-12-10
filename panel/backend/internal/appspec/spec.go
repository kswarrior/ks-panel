// Package appspec is the single server-side source of truth for application
// manifest validation, execution limits, the capability registry and the
// installation state machine. Handlers, the repository, the run worker and
// the scheduler all validate through this package so create/update/run/enqueue
// cannot drift apart.
//
// The package is deliberately dependency-free (stdlib only) so both the HTTP
// layer and background workers can import it without cycles.
package appspec

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// Wire limits. The edge re-enforces the file bounds in execstage; the panel
// uses the same constants so the two trust boundaries can never disagree.
const (
	MaxFiles        = 64
	MaxFileBytes    = 1 << 20 // 1 MiB per staged file
	MaxTotalBytes   = 4 << 20 // 4 MiB combined staged payload
	MaxEnvKeys      = 64
	MaxConfigFields = 64
	MaxManifestSize = 8 << 20 // JSON / .ksapp upload
	// MaxWireBodyBytes bounds the JSON envelope the panel sends to the edge.
	// The staged payload is capped at MaxTotalBytes; JSON string escaping can
	// inflate content by up to 6x (every byte as \u00XX), so 8x plus envelope
	// headroom is the consistent request cap on BOTH sides of the wire.
	// Previously the panel allowed 4 MiB of files while exec-rpc decoded only
	// 1 MiB, making every large container run fail.
	MaxWireBodyBytes = 8*MaxTotalBytes + (1 << 20)
	// MaxCommandBytes caps custom-runtime commands / free-form entrypoints.
	MaxCommandBytes = 64 << 10
	MaxNameLen      = 200
	MaxSlugLen      = 64
	MaxIconBytes    = 16 << 10
	MaxDescLen      = 16 << 10
	MaxEntrypoint   = 1024
	// MaxRunOutputBytes is the per-stream cap persisted for one-shot runs.
	MaxRunOutputBytes = 200 << 10
	// MaxLogTailBytes is the maximum installation log chunk returned by the
	// panel log endpoint.
	MaxLogTailBytes = 256 << 10
)

// Runtime identifiers. Stored verbatim in applications.runtime.
const (
	RuntimeNodeJS = "nodejs"
	RuntimePython = "python"
	RuntimeBash   = "bash"
	RuntimeCustom = "custom"
)

// Runtimes is the canonical ordered runtime list.
var Runtimes = []string{RuntimeNodeJS, RuntimePython, RuntimeBash, RuntimeCustom}

// Source identifiers. Stored verbatim in applications.source.
const (
	SourceFile   = "file"
	SourceURL    = "url"
	SourceStudio = "studio"
	SourceJSON   = "json"
)

// Sources is the canonical ordered source list.
var Sources = []string{SourceFile, SourceURL, SourceStudio, SourceJSON}

// NormalizeRuntime lowercases/trims a runtime and rejects anything outside the
// supported set. Empty means "nodejs" for backwards compatibility with rows
// created before the column existed.
func NormalizeRuntime(raw string) (string, error) {
	rt := strings.ToLower(strings.TrimSpace(raw))
	if rt == "" {
		return RuntimeNodeJS, nil
	}
	for _, r := range Runtimes {
		if rt == r {
			return rt, nil
		}
	}
	return "", fmt.Errorf("unsupported runtime %q (want %s)", raw, strings.Join(Runtimes, ", "))
}

// NormalizeSource lowercases/trims a source and rejects unknown provenance
// codes so the column can never carry an unvalidated client string.
func NormalizeSource(raw string) (string, error) {
	src := strings.ToLower(strings.TrimSpace(raw))
	if src == "" {
		return SourceFile, nil
	}
	for _, s := range Sources {
		if src == s {
			return src, nil
		}
	}
	return "", fmt.Errorf("unsupported source %q (want %s)", raw, strings.Join(Sources, ", "))
}

// IsEnvName reports whether s is a POSIX env-var identifier (leading
// underscore-or-letter, then letters/digits/underscores). Mirrors the edge's
// execstage.IsEnvName so both sides reject the same keys.
func IsEnvName(s string) bool {
	if s == "" || len(s) > 256 {
		return false
	}
	for i, r := range s {
		if r == '_' {
			continue
		}
		if r < 'A' || (r > 'Z' && r < 'a') || r > 'z' {
			if r < '0' || r > '9' || i == 0 {
				return false
			}
		}
	}
	return true
}

// ValidateEnv validates an env map (count, key shape, value size) and returns
// a normalized copy with blank keys/values dropped (matching the run engine's
// historical behaviour).
func ValidateEnv(env map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(env))
	if len(env) > MaxEnvKeys {
		return nil, fmt.Errorf("too many env keys (%d, max %d)", len(env), MaxEnvKeys)
	}
	for k, v := range env {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if !IsEnvName(k) {
			return nil, fmt.Errorf("env key %q is not a valid POSIX identifier", k)
		}
		if len(v) > 32<<10 {
			return nil, fmt.Errorf("env value for %q exceeds 32 KiB", k)
		}
		if strings.TrimSpace(v) == "" {
			continue
		}
		out[k] = v
	}
	return out, nil
}

// File is one staged {path, content} entry.
type File struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// ParseFiles decodes and validates the applications.files JSON blob.
func ParseFiles(raw json.RawMessage) ([]File, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var files []File
	if err := json.Unmarshal(raw, &files); err != nil {
		return nil, fmt.Errorf("application files blob is invalid")
	}
	if err := ValidateFiles(files); err != nil {
		return nil, err
	}
	return files, nil
}

// ValidateFiles enforces the same file bounds the edge's execstage applies.
func ValidateFiles(files []File) error {
	if len(files) > MaxFiles {
		return fmt.Errorf("too many script files (%d, max %d)", len(files), MaxFiles)
	}
	total := 0
	for _, f := range files {
		p := strings.TrimSpace(f.Path)
		if p == "" {
			return fmt.Errorf("script file path is required")
		}
		clean := filepath.ToSlash(filepath.Clean(p))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") ||
			strings.Contains(clean, "/../") || strings.ContainsRune(clean, 0) {
			return fmt.Errorf("script file path %q must be relative", p)
		}
		if _, err := NormalizeSourceForPath(clean); err != nil {
			return err
		}
		if len(f.Content) > MaxFileBytes {
			return fmt.Errorf("script file %q exceeds 1 MiB", p)
		}
		total += len(f.Content)
		if total > MaxTotalBytes {
			return fmt.Errorf("combined script payload exceeds 4 MiB")
		}
	}
	return nil
}

// NormalizeSourceForPath is a tiny guard shared by paths embedded in shell
// commands. It rejects shell metacharacters; paths are still shell-quoted by
// the executor, but refusing control characters keeps logs and errors sane.
func NormalizeSourceForPath(clean string) (string, error) {
	for _, r := range clean {
		if r == '\x00' || r == '\n' || r == '\r' {
			return "", fmt.Errorf("script file path %q contains control characters", clean)
		}
	}
	return clean, nil
}

// CleanRelativePath normalises a relative path and rejects escapes.
func CleanRelativePath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("path is required")
	}
	clean := filepath.ToSlash(filepath.Clean(p))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") ||
		strings.Contains(clean, "/../") || strings.ContainsRune(clean, 0) {
		return "", fmt.Errorf("path %q must stay relative", p)
	}
	return clean, nil
}

// ConfigField is one entry of the config_schema array. Only the fields the
// run/installation engines need are typed; unknown JSON keys are ignored.
type ConfigField struct {
	Key      string          `json:"key"`
	Label    string          `json:"label"`
	Type     string          `json:"type"`
	Required bool            `json:"required"`
	Default  json.RawMessage `json:"default"`
	Options  []struct {
		Value string `json:"value"`
		Label string `json:"label"`
	} `json:"options"`
}

// ParseConfigSchema validates that raw is a JSON array of field definitions
// with unique POSIX-ish keys and a supported type. The legacy empty-object
// value "{}" is tolerated as "no fields" for pre-045 rows.
func ParseConfigSchema(raw json.RawMessage) ([]ConfigField, error) {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return nil, nil
	}
	var fields []ConfigField
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("config_schema must be a JSON array of field definitions")
	}
	if len(fields) > MaxConfigFields {
		return nil, fmt.Errorf("too many config fields (%d, max %d)", len(fields), MaxConfigFields)
	}
	seen := map[string]bool{}
	for i := range fields {
		f := &fields[i]
		f.Key = strings.TrimSpace(f.Key)
		if f.Key == "" {
			return nil, fmt.Errorf("config_schema field %d: key is required", i+1)
		}
		if !IsEnvName(f.Key) {
			return nil, fmt.Errorf("config_schema field %q: key must be a POSIX identifier", f.Key)
		}
		if len(f.Key) > 128 {
			return nil, fmt.Errorf("config_schema field %q: key too long", f.Key)
		}
		if seen[f.Key] {
			return nil, fmt.Errorf("config_schema field %q is duplicated", f.Key)
		}
		seen[f.Key] = true
		switch f.Type {
		case "", "text", "secret", "number", "select", "textarea":
		default:
			return nil, fmt.Errorf("config_schema field %q: unsupported type %q", f.Key, f.Type)
		}
		if f.Type == "select" && len(f.Options) == 0 {
			return nil, fmt.Errorf("config_schema field %q: select fields need options", f.Key)
		}
		if len(f.Options) > 128 {
			return nil, fmt.Errorf("config_schema field %q: too many options", f.Key)
		}
	}
	return fields, nil
}

// Definition is the validated manifest shape shared by create/update/URL
// import. Handlers fill it from their DTO; repository writes normalized values.
type Definition struct {
	Name           string
	Slug           string
	Category       string
	Version        string
	Description    string
	Icon           string
	Color          string
	Runtime        string
	Entrypoint     string
	ConfigSchema   json.RawMessage
	Files          json.RawMessage
	PermissionsReq []PermissionReq
	Source         string
	SourceURL      string
}

// PermissionReq is one requested capability row.
type PermissionReq struct {
	Capability  string `json:"capability"`
	AccessLevel string `json:"access_level"`
}

// ValidateDefinition applies every manifest rule. forCreate additionally
// requires name/slug (updates keep the immutable slug and may omit it).
func ValidateDefinition(in Definition, forCreate bool) (Definition, error) {
	out := in
	out.Name = strings.TrimSpace(out.Name)
	if out.Name == "" {
		return out, fmt.Errorf("name is required")
	}
	if len(out.Name) > MaxNameLen {
		return out, fmt.Errorf("name too long (max %d)", MaxNameLen)
	}
	if forCreate {
		out.Slug = strings.ToLower(strings.TrimSpace(out.Slug))
		if out.Slug == "" {
			return out, fmt.Errorf("slug is required")
		}
		if !ValidSlug(out.Slug) {
			return out, fmt.Errorf("invalid slug: use lowercase letters, digits and hyphens (max %d chars)", MaxSlugLen)
		}
	}
	out.Category = strings.TrimSpace(out.Category)
	if out.Category == "" {
		out.Category = "custom"
	}
	if len(out.Category) > 64 {
		return out, fmt.Errorf("category too long (max 64)")
	}
	out.Version = strings.TrimSpace(out.Version)
	if out.Version == "" {
		out.Version = "1.0.0"
	}
	if len(out.Version) > 64 {
		return out, fmt.Errorf("version too long (max 64)")
	}
	if len(out.Description) > MaxDescLen {
		return out, fmt.Errorf("description too long (max %d bytes)", MaxDescLen)
	}
	if len(out.Icon) > MaxIconBytes {
		return out, fmt.Errorf("icon too large (max 16 KiB)")
	}
	out.Color = strings.ToUpper(strings.TrimSpace(out.Color))
	if out.Color != "" && !ValidHexColor(out.Color) {
		return out, fmt.Errorf("color must be a #rrggbb hex value")
	}
	runtime, err := NormalizeRuntime(out.Runtime)
	if err != nil {
		return out, err
	}
	out.Runtime = runtime
	out.Entrypoint = strings.TrimSpace(out.Entrypoint)
	if out.Entrypoint == "" {
		return out, fmt.Errorf("entrypoint is required")
	}
	if len(out.Entrypoint) > MaxEntrypoint {
		return out, fmt.Errorf("entrypoint too long (max %d)", MaxEntrypoint)
	}
	if out.Runtime == RuntimeCustom {
		if len(out.Entrypoint) > MaxCommandBytes {
			return out, fmt.Errorf("custom entrypoint exceeds 64 KiB")
		}
	} else {
		clean, cerr := CleanRelativePath(out.Entrypoint)
		if cerr != nil {
			return out, fmt.Errorf("entrypoint: %w", cerr)
		}
		out.Entrypoint = clean
	}
	if _, err := ParseConfigSchema(out.ConfigSchema); err != nil {
		return out, err
	}
	if len(out.Files) > 0 && string(out.Files) != "null" {
		files, ferr := ParseFiles(out.Files)
		if ferr != nil {
			return out, ferr
		}
		// nodejs/python/bash need the entrypoint among the staged files.
		if out.Runtime != RuntimeCustom {
			found := false
			for _, f := range files {
				clean, _ := CleanRelativePath(f.Path)
				if clean == out.Entrypoint {
					found = true
					break
				}
			}
			if !found {
				return out, fmt.Errorf("entrypoint %q is not among the application's script files", out.Entrypoint)
			}
		}
	}
	if len(out.PermissionsReq) > 32 {
		return out, fmt.Errorf("too many requested permissions (max 32)")
	}
	seen := map[string]bool{}
	for i := range out.PermissionsReq {
		p := &out.PermissionsReq[i]
		p.Capability = strings.ToLower(strings.TrimSpace(p.Capability))
		p.AccessLevel = strings.ToLower(strings.TrimSpace(p.AccessLevel))
		if p.Capability == "" {
			return out, fmt.Errorf("permission %d: capability is required", i+1)
		}
		if err := ValidateCapability(p.Capability, p.AccessLevel); err != nil {
			return out, err
		}
		if seen[p.Capability] {
			return out, fmt.Errorf("capability %q requested more than once", p.Capability)
		}
		seen[p.Capability] = true
	}
	if err := ValidateCapabilityDependencies(out.PermissionsReq); err != nil {
		return out, err
	}
	if out.Source != "" {
		src, serr := NormalizeSource(out.Source)
		if serr != nil {
			return out, serr
		}
		out.Source = src
	}
	if len(out.SourceURL) > 4096 {
		return out, fmt.Errorf("source_url too long")
	}
	return out, nil
}

// ValidSlug mirrors models.ValidModSlug: lowercase letters/digits/hyphens.
func ValidSlug(slug string) bool {
	if slug == "" || len(slug) > MaxSlugLen {
		return false
	}
	for _, r := range slug {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			continue
		}
		return false
	}
	return true
}

// ValidHexColor reports whether s is a #rrggbb hex colour.
func ValidHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// RuntimeCommand builds the one-shot command line for a validated runtime.
// The entrypoint is single-quote escaped for shell execution.
func RuntimeCommand(runtime, entrypoint string, files []File) (string, error) {
	rt, err := NormalizeRuntime(runtime)
	if err != nil {
		return "", err
	}
	entry, err := CleanRelativePath(entrypoint)
	if rt == RuntimeCustom {
		entry = strings.TrimSpace(entrypoint)
		if entry == "" {
			return "", fmt.Errorf("custom runtime applications need their entrypoint set to the full command line")
		}
		if len(entry) > MaxCommandBytes {
			return "", fmt.Errorf("custom command exceeds 64 KiB")
		}
		return entry, nil
	}
	if err != nil {
		return "", fmt.Errorf("entrypoint: %w", err)
	}
	found := false
	for _, f := range files {
		clean, _ := CleanRelativePath(f.Path)
		if clean == entry {
			found = true
			break
		}
	}
	if !found {
		return "", fmt.Errorf("entrypoint %q is not among the application's script files", entrypoint)
	}
	switch rt {
	case RuntimeNodeJS:
		return "node " + ShellQuotePath(entry), nil
	case RuntimePython:
		return "python3 " + ShellQuotePath(entry), nil
	case RuntimeBash:
		return "sh " + ShellQuotePath(entry), nil
	}
	return "", fmt.Errorf("unsupported runtime %q", runtime)
}

// ShellQuotePath single-quotes a path for /bin/sh.
func ShellQuotePath(p string) string {
	return "'" + strings.ReplaceAll(p, "'", "'\\''") + "'"
}
