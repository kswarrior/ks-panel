// Package themeval validates KS Panel theme specs (the JSON document stored
// in themes.spec) before they are persisted, installed or served for
// rollback. It is shared by every ingest path (JSON create, multipart
// upload, ZIP package, URL install, marketplace install, update, rollback)
// so a theme can never reach the database through a weaker door.
//
// The validator is deliberately strict on structural/security invariants
// (size caps, JSON object shape, charset allowlists, safe URLs, CSS
// breakout tokens, inheritance cycles) and lenient on forward/backward
// compatibility: missing optional sections and unknown top-level keys
// produce warnings, not errors, so themes authored for a newer or older
// schema still load. The frontend always backfills missing token sections
// from DEFAULT_THEME before rendering.
package themeval

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"path"
	"regexp"
	"strings"
)

const (
	// MaxIDLen bounds theme ids. Matches the frontend's 128-char ceiling and
	// stays comfortable for MySQL/Postgres/SQLite PRIMARY KEY columns.
	MaxIDLen          = 128
	MaxNameLen        = 120
	MaxDescriptionLen = 2000
	// MaxSpecBytes caps the serialized spec. Real specs are ~8 KiB; 1 MiB is
	// generous headroom for settings/scheme extensions without letting a
	// hostile upload bloat the DB or every page-load payload.
	MaxSpecBytes      = 1 << 20
	MaxCustomCSSBytes = 200_000
	MaxSettings       = 64
	MaxExtendsDepth   = 8
	MaxPackageBytes   = 8 << 20
	MaxPackageFiles   = 64
	MaxPackageExpand  = 16 << 20

	// schemaContractVersion is the theme contract this panel understands.
	// Compatibility metadata may pin min/max panel versions; the contract
	// marker is advisory and stored for future migrations.
	SchemaContractVersion = "1"
)

var idRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
var scopeRe = regexp.MustCompile(`^(area|page):[A-Za-z0-9._-]{1,120}$`)
var settingKeyRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var settingCSSVarRe = regexp.MustCompile(`^--[A-Za-z0-9-]{1,64}$`)
var dataAttrRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`)
var versionRe = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,3}([-+][0-9A-Za-z.-]+)?$`)

// ValidID reports whether s is a safe theme id.
func ValidID(s string) bool { return idRe.MatchString(s) }

// ValidScope reports whether s is a legal assignment scope ("area:x" or
// "page:x.y"). Anything else would be persisted verbatim and re-broadcast to
// every client on every page load, so reject it outright.
func ValidScope(s string) bool { return scopeRe.MatchString(s) }

// ValidSettingKey reports whether s is a legal theme-settings key.
func ValidSettingKey(s string) bool { return settingKeyRe.MatchString(s) }

// ValidSettingCSSVar reports whether v is a safe custom property name.
func ValidSettingCSSVar(s string) bool { return settingCSSVarRe.MatchString(s) }

// knownSections is the set of top-level spec sections this panel understands.
// Unknown keys are warnings (forward compat), never errors.
var knownSections = map[string]bool{
	"id": true, "name": true, "description": true, "builtin": true,
	"icon": true, "color": true, "author": true, "version": true,
	"created_at": true, "updated_at": true,
	"parent_id": true, "extends": true, "default_scheme": true,
	"schemes": true, "settings_schema": true, "settings_defaults": true,
	"component_overrides": true, "compatibility": true,
	"background": true, "card": true, "sidebar": true, "button": true,
	"header": true, "typography": true, "accent": true, "shape": true,
	"loading": true, "tabs": true, "dropdowns": true, "pill": true,
	"menu": true, "forms": true, "components": true, "utilities": true,
	"cards": true, "count": true, "scroll": true, "customCSS": true,
}

// objectSections must decode to JSON objects when present.
var objectSections = []string{
	"background", "card", "sidebar", "button", "header", "typography",
	"accent", "shape", "loading", "tabs", "dropdowns", "pill", "menu",
	"forms", "components", "utilities", "cards", "count", "scroll",
	"customCSS", "schemes", "settings", "extensions",
}

// urlKeys are leaf keys whose string values must be safe web URLs (or absent).
var urlKeys = map[string]bool{
	"image_url": true, "video_url": true, "bg_image": true, "bg_video": true,
	"url": true, "poster": true, "preview_image": true,
}

var componentVariants = map[string]map[string]bool{
	"button":     {"default": true, "pill": true, "sharp": true},
	"card":       {"default": true, "flat": true, "solid": true},
	"header":     {"default": true, "minimal": true, "bordered": true},
	"sidebar":    {"default": true, "compact": true, "rail": true},
	"background": {"theme": true, "solid": true, "aurora": true},
}

var settingTypes = map[string]bool{
	"text": true, "color": true, "number": true, "boolean": true,
	"select": true, "range": true,
}

// Validation collects the outcome of checking a spec.
type Validation struct {
	// Errors are fatal: the theme must not be installed/saved.
	Errors []string
	// Warnings are advisory: install may proceed, but the author is told.
	Warnings []string
	// Spec is the parsed top-level object (nil when JSON decoding failed).
	Spec map[string]any
}

// Valid reports whether the validation found no fatal errors.
func (v *Validation) Valid() bool { return v != nil && len(v.Errors) == 0 }

func (v *Validation) addErr(format string, args ...any) {
	v.Errors = append(v.Errors, fmt.Sprintf(format, args...))
}
func (v *Validation) addWarn(format string, args ...any) {
	v.Warnings = append(v.Warnings, fmt.Sprintf(format, args...))
}

// ValidateSpec decodes and validates a standalone theme spec. It does not
// resolve parent ids (see ValidateInheritance for that) and does not check
// panel compatibility.
func ValidateSpec(raw json.RawMessage) *Validation {
	v := &Validation{}
	if len(raw) == 0 {
		v.addErr("spec is required")
		return v
	}
	if len(raw) > MaxSpecBytes {
		v.addErr("spec exceeds %d bytes", MaxSpecBytes)
		return v
	}
	var spec map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&spec); err != nil {
		v.addErr("spec must be a JSON object: %v", err)
		return v
	}
	if dec.More() {
		v.addErr("spec must contain exactly one JSON object")
	}
	v.Spec = spec
	v.validateObject(spec, "")
	return v
}

// ValidateTheme validates a manifest-level (id/name/spec) theme, including
// parent compatibility and known theme inheritance cycles. known maps theme
// id -> raw spec of every theme already stored (parent candidates). A
// missing parent is a warning (the runtime falls back to DEFAULT); a cycle
// or excessive depth is an error.
func ValidateTheme(id, name string, raw json.RawMessage, panelVersion string, known map[string]json.RawMessage) *Validation {
	v := ValidateSpec(raw)
	if id == "" {
		v.addErr("id is required")
	} else if !ValidID(id) {
		v.addErr("id must be 1-%d chars: letters, digits, dot, dash or underscore", MaxIDLen)
	}
	if strings.TrimSpace(name) == "" {
		v.addErr("name is required")
	} else if len(name) > MaxNameLen {
		v.addErr("name must be %d characters or fewer", MaxNameLen)
	}
	if v.Spec == nil {
		return v
	}
	if id != "" && v.Spec["id"] != nil {
		if sid, ok := v.Spec["id"].(string); ok && sid != "" && sid != id {
			v.addErr("spec.id %q does not match manifest id %q", sid, id)
		}
	}
	v.validateInheritance(id, known)
	v.validateCompatibility(panelVersion)
	return v
}

func (v *Validation) validateObject(spec map[string]any, prefix string) {
	for key, val := range spec {
		if prefix == "" && !knownSections[key] {
			v.addWarn("unknown top-level section %q (kept for forward compatibility)", key)
		}
		switch key {
		case "customCSS":
			t, ok := val.(map[string]any)
			if !ok {
				v.addErr("%scoreCSS must be an object", prefix)
				continue
			}
			v.validateCustomCSS(t)
		case "schemes":
			v.validateSchemes(val)
		case "settings_schema":
			v.validateSettingsSchema(val)
		case "settings_defaults":
			if _, ok := val.(map[string]any); !ok {
				v.addErr("settings_defaults must be an object")
			}
		case "component_overrides":
			v.validateComponentOverrides(val)
		case "compatibility":
			if _, ok := val.(map[string]any); !ok {
				v.addErr("compatibility must be an object")
			}
		case "parent_id", "extends":
			if s, ok := val.(string); !ok {
				v.addErr("%s must be a string", key)
			} else if s != "" && !ValidID(s) {
				v.addErr("%s is not a valid theme id", key)
			}
		case "default_scheme":
			if s, ok := val.(string); !ok || (s != "light" && s != "dark" && s != "system") {
				v.addErr("default_scheme must be light, dark or system")
			}
		case "icon", "color", "author", "version", "description", "name":
			if _, ok := val.(string); !ok {
				v.addErr("%s must be a string", key)
			}
		case "builtin":
			if _, ok := val.(bool); !ok {
				v.addErr("builtin must be a boolean")
			}
		}
	}
	for _, sec := range objectSections {
		if sec == "customCSS" {
			continue
		}
		val, ok := spec[sec]
		if !ok || val == nil {
			continue
		}
		obj, ok := val.(map[string]any)
		if !ok {
			v.addErr("%s must be an object", sec)
			continue
		}
		walkValues(obj, sec, v)
	}
}

func (v *Validation) validateCustomCSS(obj map[string]any) {
	if global, ok := obj["global"]; ok {
		if s, ok := global.(string); ok {
			checkCSS(s, "customCSS.global", v)
		} else {
			v.addErr("customCSS.global must be a string")
		}
	}
	if scopesAny, ok := obj["scopes"]; ok {
		scopes, ok := scopesAny.(map[string]any)
		if !ok {
			v.addErr("customCSS.scopes must be an object")
			return
		}
		for scope, css := range scopes {
			if !ValidScope(scope) {
				v.addErr("customCSS.scopes.%s: invalid scope", scope)
				continue
			}
			s, ok := css.(string)
			if !ok {
				v.addErr("customCSS.scopes.%s must be a string", scope)
				continue
			}
			checkCSS(s, "customCSS.scopes."+scope, v)
		}
	}
}

func (v *Validation) validateSchemes(raw any) {
	obj, ok := raw.(map[string]any)
	if !ok {
		v.addErr("schemes must be an object")
		return
	}
	for mode, overridesAny := range obj {
		if mode != "light" && mode != "dark" {
			v.addErr("schemes.%s: only light/dark are supported", mode)
			continue
		}
		overrides, ok := overridesAny.(map[string]any)
		if !ok {
			v.addErr("schemes.%s must be an object", mode)
			continue
		}
		for section, secAny := range overrides {
			if !knownSections[section] || !isTokenSection(section) {
				v.addErr("schemes.%s.%s: unknown token section", mode, section)
				continue
			}
			sec, ok := secAny.(map[string]any)
			if !ok {
				v.addErr("schemes.%s.%s must be an object", mode, section)
				continue
			}
			walkValues(sec, "schemes."+mode+"."+section, v)
		}
	}
}

func (v *Validation) validateSettingsSchema(raw any) {
	arr, ok := raw.([]any)
	if !ok {
		v.addErr("settings_schema must be an array")
		return
	}
	if len(arr) > MaxSettings {
		v.addErr("settings_schema has %d entries, max is %d", len(arr), MaxSettings)
	}
	seen := map[string]bool{}
	for i, entryAny := range arr {
		path := fmt.Sprintf("settings_schema[%d]", i)
		entry, ok := entryAny.(map[string]any)
		if !ok {
			v.addErr("%s must be an object", path)
			continue
		}
		key, _ := entry["key"].(string)
		if !ValidSettingKey(key) {
			v.addErr("%s.key must be 1-64 chars: letters, digits, dot, dash or underscore", path)
		} else if seen[key] {
			v.addErr("%s: duplicate setting key %q", path, key)
		}
		seen[key] = true
		typ, _ := entry["type"].(string)
		if !settingTypes[typ] {
			v.addErr("%s.type %q is not supported", path, typ)
		}
		if label, ok := entry["label"]; ok {
			if s, ok := label.(string); !ok || len(s) > 120 {
				v.addErr("%s.label must be a string up to 120 chars", path)
			}
		}
		if desc, ok := entry["description"]; ok {
			if s, ok := desc.(string); !ok || len(s) > 1000 {
				v.addErr("%s.description must be a string up to 1000 chars", path)
			}
		}
		def := entry["default"]
		if typ == "number" || typ == "range" {
			n, ok := num(def)
			if !ok {
				v.addErr("%s.default must be a finite number", path)
			}
			minV, hasMin := num(entry["min"])
			maxV, hasMax := num(entry["max"])
			if hasMin && hasMax && minV > maxV {
				v.addErr("%s.min must be <= max", path)
			}
			if ok && hasMin && n < minV {
				v.addErr("%s.default is below min", path)
			}
			if ok && hasMax && n > maxV {
				v.addErr("%s.default is above max", path)
			}
		} else if typ == "boolean" {
			if _, ok := def.(bool); !ok {
				v.addErr("%s.default must be a boolean", path)
			}
		} else if typ != "" {
			if _, ok := def.(string); !ok {
				v.addErr("%s.default must be a string", path)
			}
		}
		if typ == "select" {
			opts, ok := entry["options"].([]any)
			if !ok || len(opts) == 0 {
				v.addErr("%s.options must be a non-empty array", path)
			} else {
				found := false
				for _, optAny := range opts {
					opt, ok := optAny.(map[string]any)
					if !ok {
						v.addErr("%s.options entries must be objects", path)
						continue
					}
					val, ok := opt["value"].(string)
					if !ok || val == "" || len(val) > 256 {
						v.addErr("%s.options values must be non-empty strings up to 256 chars", path)
						continue
					}
					if ds, _ := def.(string); ds == val {
						found = true
					}
				}
				if defStr, ok := def.(string); ok && defStr != "" && !found {
					v.addWarn("%s.default is not one of the options", path)
				}
			}
		}
		if cv, ok := entry["css_var"].(string); ok && cv != "" && !ValidSettingCSSVar(cv) {
			v.addErr("%s.css_var must look like --my-token", path)
		}
		if da, ok := entry["data_attr"].(string); ok && da != "" && !dataAttrRe.MatchString(da) {
			v.addErr("%s.data_attr must contain only letters, digits and dashes", path)
		}
	}
}

func (v *Validation) validateComponentOverrides(raw any) {
	obj, ok := raw.(map[string]any)
	if !ok {
		v.addErr("component_overrides must be an object")
		return
	}
	for slot, valAny := range obj {
		allowed := componentVariants[slot]
		if allowed == nil {
			v.addErr("component_overrides.%s: unsupported component slot", slot)
			continue
		}
		val, ok := valAny.(string)
		if !ok || !allowed[val] {
			v.addErr("component_overrides.%s: unsupported variant %q", slot, valAny)
		}
	}
}

func (v *Validation) validateInheritance(id string, known map[string]json.RawMessage) {
	parent := v.parentID()
	if parent == "" {
		return
	}
	if parent == id {
		v.addErr("parent_id: a theme cannot inherit from itself")
		return
	}
	seen := map[string]bool{id: true}
	cur := parent
	depth := 0
	for cur != "" {
		if seen[cur] {
			v.addErr("parent_id: inheritance cycle detected at %q", cur)
			return
		}
		seen[cur] = true
		depth++
		if depth > MaxExtendsDepth {
			v.addErr("parent_id: inheritance depth exceeds %d", MaxExtendsDepth)
			return
		}
		raw, ok := known[cur]
		if !ok || len(raw) == 0 {
			v.addWarn("parent_id: parent theme %q not found; missing tokens fall back to the built-in defaults", cur)
			return
		}
		var spec map[string]any
		if err := json.Unmarshal(raw, &spec); err != nil {
			v.addWarn("parent_id: parent theme %q has an unreadable spec", cur)
			return
		}
		cur = parentIDOf(spec)
	}
}

func (v *Validation) parentID() string {
	if v.Spec == nil {
		return ""
	}
	if s, ok := v.Spec["parent_id"].(string); ok && s != "" {
		return s
	}
	if s, ok := v.Spec["extends"].(string); ok {
		return s
	}
	return ""
}

func parentIDOf(spec map[string]any) string {
	if s, ok := spec["parent_id"].(string); ok && s != "" {
		return s
	}
	if s, ok := spec["extends"].(string); ok {
		return s
	}
	return ""
}

func (v *Validation) validateCompatibility(panelVersion string) {
	if v.Spec == nil || panelVersion == "" {
		return
	}
	compat, ok := v.Spec["compatibility"].(map[string]any)
	if !ok {
		return
	}
	minV, _ := compat["min_panel_version"].(string)
	maxV, _ := compat["max_panel_version"].(string)
	if minV != "" && !versionRe.MatchString(minV) {
		v.addErr("compatibility.min_panel_version must be a semantic version")
	}
	if maxV != "" && !versionRe.MatchString(maxV) {
		v.addErr("compatibility.max_panel_version must be a semantic version")
	}
	if minV != "" && CompareVersions(panelVersion, minV) < 0 {
		v.addErr("theme requires panel %s or newer (running %s)", minV, panelVersion)
	}
	if maxV != "" && CompareVersions(panelVersion, maxV) > 0 {
		v.addWarn("theme was tested up to panel %s (running %s)", maxV, panelVersion)
	}
}

// CompareVersions compares dotted numeric versions ("1.0.408").
func CompareVersions(a, b string) int {
	pa := versionParts(a)
	pb := versionParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(pa) {
			av = pa[i]
		}
		if i < len(pb) {
			bv = pb[i]
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	return 0
}

func versionParts(s string) []int {
	base := s
	if i := strings.IndexAny(base, "-+"); i >= 0 {
		base = base[:i]
	}
	parts := strings.Split(base, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n := 0
		for _, r := range p {
			if r < '0' || r > '9' {
				break
			}
			n = n*10 + int(r-'0')
		}
		out = append(out, n)
	}
	return out
}

// ValidateSettings type-checks and clamps per-user setting values against
// the theme's settings_schema. Unknown keys are dropped with a warning so a
// theme schema change never bricks a user with stale values.
func ValidateSettings(specRaw json.RawMessage, valuesRaw map[string]any) (map[string]any, []string, []string) {
	out := map[string]any{}
	var errs, warns []string
	v := ValidateSpec(specRaw)
	if v.Spec == nil {
		return out, []string{"theme spec is invalid"}, nil
	}
	defs, _ := v.Spec["settings_schema"].([]any)
	byKey := map[string]map[string]any{}
	for _, defAny := range defs {
		if def, ok := defAny.(map[string]any); ok {
			if key, ok := def["key"].(string); ok {
				byKey[key] = def
			}
		}
	}
	for key, val := range valuesRaw {
		def := byKey[key]
		if def == nil {
			warns = append(warns, fmt.Sprintf("unknown setting %q ignored", key))
			continue
		}
		typ, _ := def["type"].(string)
		switch typ {
		case "boolean":
			b, ok := val.(bool)
			if !ok {
				errs = append(errs, fmt.Sprintf("%s must be a boolean", key))
				continue
			}
			out[key] = b
		case "number", "range":
			n, ok := num(val)
			if !ok {
				errs = append(errs, fmt.Sprintf("%s must be a finite number", key))
				continue
			}
			if minV, ok := num(def["min"]); ok && n < minV {
				n = minV
			}
			if maxV, ok := num(def["max"]); ok && n > maxV {
				n = maxV
			}
			out[key] = n
		default:
			s, ok := val.(string)
			if !ok {
				errs = append(errs, fmt.Sprintf("%s must be a string", key))
				continue
			}
			if len(s) > 512 {
				errs = append(errs, fmt.Sprintf("%s exceeds 512 characters", key))
				continue
			}
			if typ == "select" {
				opts, _ := def["options"].([]any)
				found := false
				for _, optAny := range opts {
					if opt, ok := optAny.(map[string]any); ok {
						if ov, _ := opt["value"].(string); ov == s {
							found = true
							break
						}
					}
				}
				if !found {
					errs = append(errs, fmt.Sprintf("%s is not one of the allowed options", key))
					continue
				}
			}
			out[key] = s
		}
	}
	return out, errs, warns
}

func isTokenSection(s string) bool {
	for _, known := range objectSections {
		if known == s && s != "customCSS" && s != "schemes" && s != "settings" && s != "extensions" {
			return true
		}
	}
	return false
}

func num(v any) (float64, bool) {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64()
		return f, err == nil && !math.IsInf(f, 0) && !math.IsNaN(f)
	case float64:
		return t, !math.IsInf(t, 0) && !math.IsNaN(t)
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case float32:
		f := float64(t)
		return f, !math.IsInf(f, 0) && !math.IsNaN(f)
	}
	return 0, false
}

func walkValues(node map[string]any, path string, v *Validation) {
	for k, val := range node {
		p := path + "." + k
		switch t := val.(type) {
		case nil:
		case bool:
		case json.Number:
			f, err := t.Float64()
			if err != nil || math.IsInf(f, 0) || math.IsNaN(f) || math.Abs(f) > 1_000_000 {
				v.addErr("%s: number is out of range", p)
			}
		case float64:
			if math.IsInf(t, 0) || math.IsNaN(t) || math.Abs(t) > 1_000_000 {
				v.addErr("%s: number is out of range", p)
			}
		case string:
			if len(t) > 20_000 {
				v.addErr("%s: string is too long", p)
			}
			key := p[strings.LastIndex(p, ".")+1:]
			if urlKeys[key] || strings.HasSuffix(key, "_url") {
				if !validURL(t) {
					v.addErr("%s: unsafe or unsupported URL %q", p, truncate(t, 120))
				} else if len(t) > 4096 && !strings.HasPrefix(t, "data:") {
					v.addErr("%s: URL exceeds 4096 bytes", p)
				}
			}
		case map[string]any:
			walkValues(t, p, v)
		case []any:
			for i, item := range t {
				if m, ok := item.(map[string]any); ok {
					walkValues(m, fmt.Sprintf("%s[%d]", p, i), v)
				}
			}
		default:
			v.addErr("%s: unsupported value type", p)
		}
	}
}

// checkCSS enforces the same forbid-list the frontend runtime sanitizes for.
func checkCSS(css string, where string, v *Validation) {
	if len(css) > MaxCustomCSSBytes {
		v.addErr("%s: custom CSS exceeds %d bytes", where, MaxCustomCSSBytes)
	}
	lower := strings.ToLower(css)
	if strings.Contains(lower, "</style") {
		v.addErr("%s: custom CSS contains </style, which breaks out of the style element", where)
	}
	for _, bad := range []string{"javascript:", "vbscript:", "expression(", "-moz-binding", "behavior:"} {
		if strings.Contains(lower, bad) {
			v.addErr("%s: custom CSS contains forbidden token %q", where, bad)
		}
	}
	if strings.Contains(lower, "@charset") {
		v.addErr("%s: @charset is not allowed in theme CSS", where)
	}
	if n := strings.Count(css, "{") - strings.Count(css, "}"); n != 0 {
		v.addErr("%s: unbalanced braces in custom CSS (%+d)", where, n)
	}
	if n := strings.Count(css, "(") - strings.Count(css, ")"); n != 0 {
		v.addErr("%s: unbalanced parentheses in custom CSS (%+d)", where, n)
	}
	if strings.Contains(lower, "@import") {
		for _, line := range strings.Split(css, "\n") {
			trim := strings.TrimSpace(strings.ToLower(line))
			if strings.HasPrefix(trim, "@import") && !strings.Contains(trim, "https://") {
				v.addWarn("%s: @import without an https:// URL may be blocked by the panel", where)
			}
		}
	}
	if strings.Contains(lower, "url(") && strings.Contains(lower, "http://") {
		v.addWarn("%s: custom CSS loads an insecure http:// asset", where)
	}
}

func validURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return true
	}
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
		return true
	}
	if strings.HasPrefix(s, "blob:") {
		return true
	}
	if strings.HasPrefix(s, "data:image/") || strings.HasPrefix(s, "data:video/") {
		return len(s) <= 11<<20
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// IsZip reports whether raw looks like a ZIP archive (PK signature).
func IsZip(raw []byte) bool {
	return len(raw) >= 4 && raw[0] == 'P' && raw[1] == 'K' &&
		(raw[2] == 3 || raw[2] == 5 || raw[2] == 7) && (raw[3] == 4 || raw[3] == 6 || raw[3] == 8)
}

// ParsePackage extracts the theme manifest from a ZIP package. A package
// must contain exactly one manifest file named theme.json, theme.toml,
// manifest.json or manifest.toml (optionally inside a single top-level
// directory). Preview images and other assets may accompany it; only the
// manifest is consumed by the panel. Path traversal, symlinks, encrypted
// entries and oversized archives are rejected before any bytes are returned.
func ParsePackage(raw []byte) ([]byte, error) {
	if len(raw) > MaxPackageBytes {
		return nil, fmt.Errorf("package exceeds %d bytes", MaxPackageBytes)
	}
	if !IsZip(raw) {
		return nil, fmt.Errorf("package is not a ZIP archive")
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("invalid ZIP archive: %w", err)
	}
	if len(zr.File) > MaxPackageFiles {
		return nil, fmt.Errorf("package has %d files, max is %d", len(zr.File), MaxPackageFiles)
	}
	type candidate struct {
		name string
		data []byte
	}
	var candidates []candidate
	var total uint64
	for _, f := range zr.File {
		clean := path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		if clean == "." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") || path.IsAbs(clean) {
			return nil, fmt.Errorf("package entry %q has an unsafe path", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		mode := f.Mode()
		if mode&0o170000 == 0o120000 {
			return nil, fmt.Errorf("package entry %q is a symlink", f.Name)
		}
		if f.Flags&0x1 != 0 {
			return nil, fmt.Errorf("package entry %q is encrypted", f.Name)
		}
		total += f.UncompressedSize64
		if total > MaxPackageExpand {
			return nil, fmt.Errorf("package expands to more than %d bytes", MaxPackageExpand)
		}
		base := strings.ToLower(path.Base(clean))
		isManifest := base == "theme.json" || base == "theme.toml" || base == "manifest.json" || base == "manifest.toml"
		if !isManifest {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("read package entry %q: %w", f.Name, err)
		}
		data, err := io.ReadAll(io.LimitReader(rc, MaxSpecBytes+1))
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("read package entry %q: %w", f.Name, err)
		}
		if len(data) > MaxSpecBytes {
			return nil, fmt.Errorf("package manifest exceeds %d bytes", MaxSpecBytes)
		}
		candidates = append(candidates, candidate{name: clean, data: data})
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("package contains no theme.json/theme.toml/manifest.json/manifest.toml")
	}
	// Prefer a manifest at the package root, then the conventional nested
	// theme.json, then any single candidate. More than one root-level
	// candidate is ambiguous and rejected.
	var preferred *candidate
	for i := range candidates {
		dir := path.Dir(candidates[i].name)
		base := strings.ToLower(path.Base(candidates[i].name))
		if dir == "." && (base == "theme.json" || base == "theme.toml") {
			if preferred != nil {
				return nil, fmt.Errorf("package contains multiple top-level theme manifests")
			}
			preferred = &candidates[i]
		}
	}
	if preferred == nil {
		for i := range candidates {
			base := strings.ToLower(path.Base(candidates[i].name))
			if base == "theme.json" || base == "theme.toml" {
				if preferred != nil {
					return nil, fmt.Errorf("package contains multiple theme manifests")
				}
				preferred = &candidates[i]
			}
		}
	}
	if preferred == nil {
		if len(candidates) != 1 {
			return nil, fmt.Errorf("package contains multiple manifests; name the one to install theme.json/theme.toml")
		}
		preferred = &candidates[0]
	}
	return preferred.data, nil
}
