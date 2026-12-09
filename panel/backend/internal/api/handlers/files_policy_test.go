package handlers

import (
	"testing"
)

const filesPolicyConfig = `instance_controls:
  shortcuts:
    files:
      read_only: false
      allow_upload: false
      allow_url_upload: true
      allow_download: true
      allow_mkdir: true
      allow_write: true
      allow_rename: false
      allow_copy: true
      allow_delete: false
      allow_chmod: true
      allow_archive: true
      allow_extract: true
      allow_search: false
      blocked_ext: ".PHP, exe"
      blocked_names: "authorized_keys"
      blocked_scope: "/mc"
`

func TestFilesPolicyToggles(t *testing.T) {
	if reason := filesPolicyRejection(filesPolicyConfig, "upload", "/mc/a.txt", ""); reason == "" {
		t.Fatal("upload should be disabled")
	}
	if reason := filesPolicyRejection(filesPolicyConfig, "rename", "/mc/a.txt", "/mc/b.txt"); reason == "" {
		t.Fatal("rename should be disabled")
	}
	if reason := filesPolicyRejection(filesPolicyConfig, "delete", "/mc/a.txt", ""); reason == "" {
		t.Fatal("delete should be disabled")
	}
	if reason := filesPolicyRejection(filesPolicyConfig, "search", "/mc", ""); reason == "" {
		t.Fatal("search should be disabled")
	}
	for _, op := range []string{"list", "stat", "read", "usage", "job"} {
		if reason := filesPolicyRejection(filesPolicyConfig, op, "/mc/a.txt", ""); reason != "" {
			t.Fatalf("%s should be allowed, got %q", op, reason)
		}
	}
	if reason := filesPolicyRejection(filesPolicyConfig, "write", "/mc/a.txt", ""); reason != "" {
		t.Fatalf("write should be allowed, got %q", reason)
	}
	if reason := filesPolicyRejection(filesPolicyConfig, "download", "/mc/a.txt", ""); reason != "" {
		t.Fatalf("download should be allowed, got %q", reason)
	}
}

func TestFilesPolicyReadOnly(t *testing.T) {
	cfg := "instance_controls:\n  shortcuts:\n    files:\n      read_only: true\n"
	for _, op := range []string{"upload", "urlupload", "write", "mkdir", "rename", "copy", "delete", "chmod", "archive", "extract"} {
		if reason := filesPolicyRejection(cfg, op, "/a.txt", "/b.txt"); reason == "" {
			t.Fatalf("%s should be rejected in read-only mode", op)
		}
	}
	for _, op := range []string{"list", "read", "download", "search"} {
		if reason := filesPolicyRejection(cfg, op, "/a.txt", ""); reason != "" {
			t.Fatalf("%s should stay allowed in read-only mode, got %q", op, reason)
		}
	}
}

func TestFilesPolicyBlockedFormatsAndNames(t *testing.T) {
	cases := []struct {
		op   string
		src  string
		dst  string
		want bool
	}{
		{"write", "/mc/shell.php", "", true},
		{"write", "/mc/shell.PHP", "", true},
		{"write", "/mc/tool.exe", "", true},
		{"write", "/mc/authorized_keys", "", true},
		{"write", "/mc/notes.txt", "", false},
		{"write", "/var/outside.php", "", false}, // outside blocked scope
		{"rename", "/mc/a.txt", "/mc/b.php", true},
		{"copy", "/mc/a.txt", "/mc/b.exe", true},
		{"archive", "/mc", "/mc/backup.tar.gz", false},
	}
	for _, tc := range cases {
		reason := filesPolicyRejection(filesPolicyConfig, tc.op, tc.src, tc.dst)
		if got := reason != ""; got != tc.want {
			t.Errorf("%s %s -> %s = %q, want blocked=%v", tc.op, tc.src, tc.dst, reason, tc.want)
		}
	}
}

func TestFilesPolicyDefaultsAllowAll(t *testing.T) {
	for _, op := range []string{"upload", "urlupload", "write", "mkdir", "rename", "copy", "delete", "chmod", "archive", "extract", "download", "search"} {
		if reason := filesPolicyRejection("", op, "/evil.php", "/evil.php"); reason != "" {
			t.Fatalf("default policy blocked %s: %q", op, reason)
		}
	}
}
