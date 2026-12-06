package handlers

import "testing"

func TestAutomationPageControlEnabled(t *testing.T) {
	cases := []struct {
		name string
		cfg  string
		want bool
	}{
		{"empty config defaults allow", "", true},
		{"no instance controls defaults allow", "image: nginx", true},
		{"missing key defaults allow", "instance_controls:\n  show_files_page: false\n", true},
		{"explicit true allows", "instance_controls:\n  show_automation_page: true\n", true},
		{"explicit false denies", "instance_controls:\n  show_automation_page: false\n", false},
		{"garbled config defaults allow", "{{not yaml", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := automationPageControlEnabled(tc.cfg); got != tc.want {
				t.Fatalf("automationPageControlEnabled(%q) = %v, want %v", tc.cfg, got, tc.want)
			}
		})
	}
}

func TestAutomationPageAllowed(t *testing.T) {
	cases := []struct {
		name string
		cfg  string
		want bool
	}{
		{
			name: "native page enabled by default without a pages row",
			cfg:  "pages: []",
			want: true,
		},
		{
			name: "explicit true without a pages row",
			cfg:  "instance_controls:\n  show_automation_page: true\npages: []",
			want: true,
		},
		{
			name: "explicit false denies native page even with canonical row",
			cfg:  "instance_controls:\n  show_automation_page: false\npages:\n  - slug: automation\n    content_type: html\n",
			want: false,
		},
		{
			name: "explicit false keeps renamed custom page working",
			cfg:  "instance_controls:\n  show_automation_page: false\n  shortcuts:\n    automation:\n      slug: jobs\npages:\n  - slug: jobs\n    content_type: html\n",
			want: true,
		},
		{
			name: "renamed page row must be enabled",
			cfg:  "instance_controls:\n  show_automation_page: false\n  shortcuts:\n    automation:\n      slug: jobs\npages:\n  - slug: jobs\n    enabled: false\n    content_type: html\n",
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := automationPageAllowed(tc.cfg); got != tc.want {
				t.Fatalf("automationPageAllowed(%q) = %v, want %v", tc.cfg, got, tc.want)
			}
		})
	}
}

func TestActivityPageControlEnabled(t *testing.T) {
	cases := []struct {
		name string
		cfg  string
		want bool
	}{
		{"empty config defaults allow", "", true},
		{"no instance controls defaults allow", "image: nginx", true},
		{"missing key defaults allow", "instance_controls:\n  show_files_page: false\n", true},
		{"explicit true allows", "instance_controls:\n  show_activity_tab: true\n", true},
		{"explicit false denies", "instance_controls:\n  show_activity_tab: false\n", false},
		{"garbled config defaults allow", "{{not yaml", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := activityPageControlEnabled(tc.cfg); got != tc.want {
				t.Fatalf("activityPageControlEnabled(%q) = %v, want %v", tc.cfg, got, tc.want)
			}
		})
	}
}

func TestActivityPageAllowed(t *testing.T) {
	cases := []struct {
		name string
		cfg  string
		want bool
	}{
		{
			name: "native tab enabled by default without a pages row",
			cfg:  "pages: []",
			want: true,
		},
		{
			name: "explicit false denies native tab even with activity row",
			cfg:  "instance_controls:\n  show_activity_tab: false\npages:\n  - slug: activity\n    content_type: html\n",
			want: false,
		},
		{
			name: "explicit false keeps custom audit page working",
			cfg:  "instance_controls:\n  show_activity_tab: false\npages:\n  - slug: audit\n    content_type: html\n",
			want: true,
		},
		{
			name: "explicit false keeps custom home page working",
			cfg:  "instance_controls:\n  show_activity_tab: false\npages:\n  - slug: home\n    content_type: html\n",
			want: true,
		},
		{
			name: "disabled custom row grants nothing",
			cfg:  "instance_controls:\n  show_activity_tab: false\npages:\n  - slug: audit\n    enabled: false\n    content_type: html\n",
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := activityPageAllowed(tc.cfg); got != tc.want {
				t.Fatalf("activityPageAllowed(%q) = %v, want %v", tc.cfg, got, tc.want)
			}
		})
	}
}
