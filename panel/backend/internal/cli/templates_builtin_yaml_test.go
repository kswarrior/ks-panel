package cli

import (
	"strings"
	"testing"

	"github.com/example/kspanel/internal/specyaml"
)

// TestBuiltinSpecsAreYAMLParseable pins the canned catalog to the new
// contract: every builtin Spec is YAML (legacy JSON would still parse, but
// the catalog itself must be authored as YAML), parses to the same shape
// the drivers consume, and carries the fields import:template needs.
func TestBuiltinSpecsAreYAMLParseable(t *testing.T) {
	if len(builtinTemplates) == 0 {
		t.Fatal("builtin catalog is empty")
	}
	seen := map[string]bool{}
	for _, b := range builtinTemplates {
		if b.Key == "" || b.Name == "" || b.Kind == "" {
			t.Fatalf("builtin missing key/name/kind: %#v", b)
		}
		if seen[b.Key] {
			t.Fatalf("duplicate builtin key %q", b.Key)
		}
		seen[b.Key] = true
		m, err := specyaml.Parse(b.Spec)
		if err != nil {
			t.Fatalf("builtin %q spec does not parse as YAML: %v", b.Key, err)
		}
		if specyaml.IsJSON(b.Spec) {
			t.Fatalf("builtin %q spec is still JSON — author it as YAML", b.Key)
		}
		if _, err := specyaml.NormalizeToYAML(b.Spec); err != nil {
			t.Fatalf("builtin %q spec does not normalize: %v", b.Key, err)
		}
		_ = m
	}
}

// TestBuiltinMinecraftSpecShape pins the canned minecraft template shape:
// the image is resolved from the java_version env var (default 21 — Temurin
// 25 JRE is not usable for installs because that image drops curl/wget), and
// the env/install/terminal wiring the deploy depends on is present.
func TestBuiltinMinecraftSpecShape(t *testing.T) {
	b := findBuiltinTemplate("minecraft")
	if b == nil {
		t.Fatal("minecraft builtin missing")
	}
	if b.Image != "eclipse-temurin:${java_version}-jre" {
		t.Fatalf("minecraft image must resolve from java_version, got %q", b.Image)
	}
	m, err := specyaml.Parse(b.Spec)
	if err != nil {
		t.Fatalf("minecraft spec does not parse: %v", err)
	}
	if _, hasImages := m["images"]; hasImages {
		t.Fatalf("minecraft must not ship a fixed images list: %#v", m["images"])
	}
	env, ok := m["env"].([]any)
	if !ok || len(env) < 3 {
		t.Fatalf("want java_version/mc_port/server_jar_url env rows, got %#v", m["env"])
	}
	java, _ := env[0].(map[string]any)
	if java["name"] != "java_version" || java["default"] != "21" {
		t.Fatalf("java_version must default to 21: %#v", env[0])
	}
	port, _ := env[1].(map[string]any)
	if port["name"] != "mc_port" {
		t.Fatalf("mc_port env row missing: %#v", env[1])
	}
	jar, _ := env[2].(map[string]any)
	if jar["name"] != "server_jar_url" {
		t.Fatalf("server_jar_url env row missing: %#v", env[2])
	}
	if !strings.Contains(b.Spec, "mc-console") {
		t.Fatalf("minecraft spec lost its terminal binding")
	}
}
