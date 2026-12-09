package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInstanceFilesRoot(t *testing.T) {
	cfg := "instance_controls:\n  shortcuts:\n    files:\n      root: mc/./world/..\n      root_lock: true\n"
	root, locked := instanceFilesRoot(cfg)
	if root != "/mc" || !locked {
		t.Fatalf("root=%q locked=%v, want /mc true", root, locked)
	}

	if root, locked := instanceFilesRoot(""); root != "" || locked {
		t.Fatalf("empty config: root=%q locked=%v, want empty false", root, locked)
	}
	if root, locked := instanceFilesRoot("instance_controls:\n  shortcuts:\n    files:\n      root: /mc\n      root_lock: false\n"); root != "/mc" || locked {
		t.Fatalf("unlocked: root=%q locked=%v, want /mc false", root, locked)
	}
	if root, locked := instanceFilesRoot("instance_controls:\n  shortcuts:\n    files:\n      root: '  '\n      root_lock: true\n"); root != "" || locked {
		t.Fatalf("blank root: root=%q locked=%v, want empty false", root, locked)
	}
}

func TestFilePathUnderRoot(t *testing.T) {
	cases := []struct {
		path string
		root string
		want bool
	}{
		{"/mc", "/mc", true},
		{"/mc/", "/mc", true},
		{"/mc/world/level.dat", "/mc", true},
		{"/mc2", "/mc", false},
		{"/mc/../etc/passwd", "/mc", false},
		{"/", "/mc", false},
		{"", "/mc", false},
		{"world/file", "/mc", false},
		{"/anything", "/", true},
	}
	for _, tc := range cases {
		if got := filePathUnderRoot(tc.path, tc.root); got != tc.want {
			t.Errorf("filePathUnderRoot(%q, %q) = %v, want %v", tc.path, tc.root, got, tc.want)
		}
	}
}

func TestRejectOutsideFilesRoot(t *testing.T) {
	cfg := "instance_controls:\n  shortcuts:\n    files:\n      root: /mc\n      root_lock: true\n"

	req := httptest.NewRequest(http.MethodGet, "/api/instances/1/files?op=list&path=/etc", nil)
	rec := httptest.NewRecorder()
	if !rejectOutsideFilesRoot(rec, req, cfg, "list") || rec.Code != http.StatusForbidden {
		t.Fatalf("outside path: code=%d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/instances/1/files?op=list&path=/mc/world", nil)
	rec = httptest.NewRecorder()
	if rejectOutsideFilesRoot(rec, req, cfg, "list") {
		t.Fatal("inside path was rejected")
	}

	req = httptest.NewRequest(http.MethodPost, "/api/instances/1/files?op=rename&path=/mc/a&to=/etc/b", nil)
	rec = httptest.NewRecorder()
	if !rejectOutsideFilesRoot(rec, req, cfg, "rename") || rec.Code != http.StatusForbidden {
		t.Fatalf("outside destination: code=%d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/instances/1/files?op=job&job=abc", nil)
	rec = httptest.NewRecorder()
	if rejectOutsideFilesRoot(rec, req, cfg, "job") {
		t.Fatal("job poll should not be path-gated")
	}
}
