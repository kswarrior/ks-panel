package handlers

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/example/kspanel/internal/specyaml"
)

const (
	maxPagePermissionEntries = 32
	maxPageNavigationKeys    = 16
	maxPageRuleJSONLen       = 8192
)

type pageAccessRule struct {
	Permissions []string
	Navigation  instancePageNavigation
}

func unwrapJSONText(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if raw[0] == '"' {
		var inner string
		if err := json.Unmarshal([]byte(raw), &inner); err == nil {
			return strings.TrimSpace(inner)
		}
	}
	return raw
}

func decodePageAccessRule(permissions, navigation string) (pageAccessRule, error) {
	rule := pageAccessRule{Navigation: instancePageNavigation{VisibleIf: []string{}}}
	permRaw := unwrapJSONText(permissions)
	if permRaw != "" {
		var entries []instancePagePermission
		if err := json.Unmarshal([]byte(permRaw), &entries); err != nil {
			return rule, fmt.Errorf("permissions: invalid stored JSON")
		}
		for _, e := range entries {
			if !isInstancePermissionKey(e.Key) {
				return rule, fmt.Errorf("permissions: unknown key %q", e.Key)
			}
			rule.Permissions = append(rule.Permissions, e.Key)
		}
		sort.Strings(rule.Permissions)
	}
	navRaw := unwrapJSONText(navigation)
	if navRaw != "" {
		if err := json.Unmarshal([]byte(navRaw), &rule.Navigation); err != nil {
			return pageAccessRule{}, fmt.Errorf("navigation: invalid stored JSON")
		}
		for _, key := range rule.Navigation.VisibleIf {
			if !isInstancePermissionKey(key) {
				return pageAccessRule{}, fmt.Errorf("navigation.visible_if: unknown key %q", key)
			}
		}
	}
	return rule, nil
}

func specPageAllowed(access instanceAccess, row *specPageRow, sub *specSubPage) bool {
	if row == nil || !access.Allowed {
		return false
	}
	permRaw, navRaw := row.permissions, row.navigation
	if sub != nil {
		if sub.Permissions != "" {
			permRaw = sub.Permissions
		}
		if sub.Navigation != "" {
			navRaw = sub.Navigation
		}
	}
	rule, err := decodePageAccessRule(permRaw, navRaw)
	if err != nil {
		return false
	}
	if len(rule.Permissions) > 0 && !access.allowsAny(rule.Permissions...) {
		return false
	}
	return true
}

func specPageNavVisible(access instanceAccess, row *specPageRow, sub *specSubPage) bool {
	if !specPageAllowed(access, row, sub) {
		return false
	}
	permRaw, navRaw := row.permissions, row.navigation
	if sub != nil {
		if sub.Navigation != "" {
			navRaw = sub.Navigation
		}
	}
	rule, err := decodePageAccessRule(permRaw, navRaw)
	if err != nil {
		return false
	}
	if rule.Navigation.Hidden {
		return false
	}
	for _, key := range rule.Navigation.VisibleIf {
		if !access.allows(key) {
			return false
		}
	}
	return true
}

func specActionAllowed(access instanceAccess, row *specPageRow, sub *specSubPage, def map[string]any) bool {
	if !specPageAllowed(access, row, sub) {
		return false
	}
	typ, _ := def["type"].(string)
	perm := instancePermissionForActionType(typ)
	if p, ok := def["permission"].(string); ok && strings.TrimSpace(p) != "" {
		perm = strings.TrimSpace(p)
	}
	return access.allows(perm)
}

func findSpecPageAccess(rows []specPageRow, pageSlug string) (*specPageRow, *specSubPage) {
	pageSlug = strings.TrimSpace(pageSlug)
	for i := range rows {
		if rows[i].slug == pageSlug || (rows[i].originalSlug != "" && rows[i].originalSlug == pageSlug) {
			return &rows[i], nil
		}
	}
	idx := strings.Index(pageSlug, "/")
	if idx <= 0 || idx == len(pageSlug)-1 {
		return nil, nil
	}
	parent, path := pageSlug[:idx], pageSlug[idx+1:]
	for i := range rows {
		if rows[i].slug != parent && rows[i].originalSlug != parent {
			continue
		}
		for j := range rows[i].subPages {
			if rows[i].subPages[j].Path == path {
				return &rows[i], &rows[i].subPages[j]
			}
		}
	}
	return nil, nil
}

func filterInstanceConfigForAccess(config string, access instanceAccess) string {
	if access.Unrestricted {
		return config
	}
	trimmed := strings.TrimSpace(config)
	if trimmed == "" {
		return config
	}
	spec, err := specyaml.Parse(trimmed)
	if err != nil || spec == nil {
		return "{}"
	}
	pagesAny, _ := spec["pages"].([]any)
	if pagesAny == nil {
		return config
	}
	rows := parseSpecRows(trimmed)
	out := make([]any, 0, len(pagesAny))
	for _, p := range pagesAny {
		pm, ok := p.(map[string]any)
		if !ok {
			out = append(out, p)
			continue
		}
		slug, _ := pm["slug"].(string)
		row, sub := findSpecPageAccess(rows, strings.TrimSpace(slug))
		if sub != nil {
			continue
		}
		if !specPageAllowed(access, row, nil) {
			continue
		}
		if rawSubs, ok := pm["sub_pages"].([]any); ok {
			keptSubs := make([]any, 0, len(rawSubs))
			for _, sp := range rawSubs {
				sm, ok := sp.(map[string]any)
				if !ok {
					continue
				}
				path, _ := sm["path"].(string)
				srow, ssub := findSpecPageAccess(rows, strings.TrimSpace(slug)+"/"+strings.TrimSpace(path))
				if srow == nil || !specPageAllowed(access, srow, ssub) {
					continue
				}
				keptSubs = append(keptSubs, sp)
			}
			if len(keptSubs) > 0 {
				pm["sub_pages"] = keptSubs
			} else {
				delete(pm, "sub_pages")
			}
		}
		if rawActions, ok := pm["actions"].([]any); ok {
			keptActions := make([]any, 0, len(rawActions))
			for _, a := range rawActions {
				am, ok := a.(map[string]any)
				if !ok {
					continue
				}
				if specActionAllowed(access, row, nil, am) {
					keptActions = append(keptActions, a)
				}
			}
			if len(keptActions) > 0 {
				pm["actions"] = keptActions
			} else {
				delete(pm, "actions")
			}
		}
		out = append(out, pm)
	}
	spec["pages"] = out
	filtered, merr := specyaml.Marshal(spec)
	if merr != nil {
		return "{}"
	}
	return string(filtered)
}

func decodeSpecJSONField(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	if raw[0] == '"' {
		var encoded string
		if err := json.Unmarshal(raw, &encoded); err == nil {
			return encoded
		}
	}
	return string(raw)
}
