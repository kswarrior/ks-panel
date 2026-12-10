// Package builtin holds the code-owned catalog of ready-made deployment
// templates. The catalog is shared by the `import:template` CLI (explicit
// import / refresh) and db.SeedCore (entries flagged Seeded land in a fresh
// database automatically, so a new install already has the default blueprint).
package builtin

import (
	_ "embed"
	"strings"
)

// minecraftSpec lives in specs/minecraft.yaml so the YAML stays authored as
// YAML (indentation-sensitive, readable in review) instead of being buried in
// a Go raw string.
//
//go:embed specs/minecraft.yaml
var minecraftSpec string

// Template is one canned blueprint. Key doubles as the import key the operator
// types (`kspanel import:template minecraft`), so it must stay lowercase /
// hyphenated and stable — renaming a key would orphan every previously-imported
// row.
type Template struct {
	Key         string
	Name        string
	Description string
	Kind        string
	Image       string
	Spec        string
	// Seeded marks templates db.SeedCore inserts into a fresh database.
	// Seeding is insert-only (a same-named row is left untouched so operator
	// edits survive restarts); use `kspanel import:template <key>` to refresh
	// an existing row from the catalog.
	Seeded bool
}

// Templates is the canonical, code-owned catalog of ready-made blueprints.
// Specs mirror the shape ksedge's drivers consume (see ksedge/internal/drivers):
//
//	docker  -> { ports, env, limits, command, restart, mounts }
//	lxd     -> { profile, config, … }
//	kvm     -> { image, disks, … }
//	multipass -> { image, cpus, memory, disk, … }
//	host    -> { advanced.startup_command, advanced.working_dir, env }
var Templates = []Template{
	{
		Key:         "minecraft",
		Name:        "Minecraft",
		Description: "Paper Minecraft 1.21.10 on Eclipse Temurin 21 JRE with autostart. Install downloads server.jar into the /mc bind-mount and writes eula.txt; the container command waits for install to complete then runs `java -Xmx1500M -jar server.jar --nogui` directly (no manual action button). The /mc world directory is bind-mounted to a host path so the File Manager can browse it and server.jar + the world survive container restarts. The Java runtime is picked with the java_version env var (21 default; set 17 for older plugins).",
		Kind:        "docker",
		Image:       "eclipse-temurin:${java_version}-jre",
		Spec:        minecraftSpec,
		Seeded:      true,
	},
	{
		Key:         "nginx",
		Name:        "Nginx",
		Description: "Nginx web server on port 80 (mapped to host 8080).",
		Kind:        "docker",
		Image:       "nginx:alpine",
		Spec: `category: web
type: nginx
ports:
- host: 8080
  container: 80
  protocol: tcp
limits:
  cpus: '1'
  memory: 256m
restart: unless-stopped
`,
	},
	{
		Key:         "ubuntu-vm",
		Name:        "Ubuntu VM",
		Description: "Ubuntu 22.04 KVM virtual machine.",
		Kind:        "kvm",
		Image:       "ubuntu-22.04",
		Spec: `category: vm
type: ubuntu
cpus: 2
memory: 2G
disk: 20G
`,
	},
	{
		Key:         "ubuntu-multipass",
		Name:        "Ubuntu Multipass",
		Description: "Ubuntu 22.04 VM driven by Multipass.",
		Kind:        "multipass",
		Image:       "22.04",
		Spec: `category: vm
type: ubuntu
cpus: 2
memory: 2G
disk: 20G
`,
	},
	{
		Key:         "alpine-lxd",
		Name:        "Alpine LXD",
		Description: "Alpine 3.19 system container via LXD. The image references the public linuxcontainers.org 'images:' remote so `lxc launch` auto-pulls without the operator having to add a remote or pre-stage the image locally. Built profile 'default' is what `lxc profile` ships by default.",
		Kind:        "lxd",
		Image:       "images:alpine/3.19",
		Spec: `category: container
type: alpine
profile: default
`,
	},
	{
		Key:         "host-service",
		Name:        "Host Service",
		Description: "A plain shell service running directly on the edge host with no container/VM isolation. Each instance gets its own host-<name> directory inside the edge instances dir; the startup command runs there as the ksedge user. File Manager, Terminal and Exec target that directory.",
		Kind:        "host",
		Image:       "",
		Spec: `category: service
type: host
advanced:
  startup_command: ./start.sh
  stop_command: ''
  working_dir: ''
  user: ''
`,
	},
}

// Find looks up a canned template by key (case-insensitive, trimmed).
// Returns nil when no canned template matches, so the CLI can print the
// available keys instead of a confusing "not found" on a typo.
func Find(key string) *Template {
	key = strings.TrimSpace(strings.ToLower(key))
	for i := range Templates {
		if strings.EqualFold(Templates[i].Key, key) {
			return &Templates[i]
		}
	}
	return nil
}
