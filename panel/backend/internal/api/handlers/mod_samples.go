package handlers

// mod_samples.go — the panel's built-in sample mods ("test mods").
//
// The catalog is code, not DB: each sample is a small manifest (+ backend /
// frontend source where useful) that the panel packages into a real .kspm and
// installs through POST /api/mods/samples/{key}. Installing goes through the
// EXACT same validated pipeline as a file upload (ParseManifest -> install
// package -> CreateMod -> mod_permissions seeded pending), so samples arrive
// INACTIVE and only run after the admin approves their capabilities.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/modengine"
	"github.com/example/kspanel/internal/repository"
	"github.com/go-chi/chi/v5"
)

// sampleMod is one built-in test mod definition.
type sampleMod struct {
	// Key is the stable URL identifier (POST /api/mods/samples/{key}).
	Key string `json:"key"`
	// Name / Description / Icon are display fields for the picker UI.
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"` // emoji
	// Permissions is the requested-capability preview so the admin sees what
	// approval flow to expect BEFORE installing.
	Permissions []repository.PermissionReq `json:"permissions"`
	// HasScript advertises that the sample ships backend code.
	HasScript bool `json:"has_script"`

	// manifest is serialised into the package's manifest.json. Inline code
	// sources are converted to real package files with matching entrypoints by
	// buildSamplePackage and never appear in the manifest. Not serialized in
	// the list response.
	manifest map[string]any
}

// sampleMods is the catalog. Keep keys lowercase-alphanumeric+dash: they ride
// in a URL path segment and are looked up verbatim.
var sampleMods = []sampleMod{
	{
		Key:         "event-logger",
		Name:        "Event Logger",
		Description: "demo: subscribes to instance start/stop events, logs them via ks.log and keeps counters in the mod's private storage. Requests db.read_only so you can exercise the approval checklist.",
		Icon:        "🛰️",
		Permissions: []repository.PermissionReq{
			{Capability: models.CapDatabaseRead, AccessLevel: "read_only"},
		},
		HasScript: true,
		manifest: map[string]any{
			"name":        "Event Logger",
			"slug":        "event-logger",
			"version":     "1.0.0",
			"description": "Built-in sample: logs instance lifecycle events and counts them in namespaced storage.",
			"backendScriptSource": `// Event Logger — built-in KS Panel sample.
// Runs inside the panel's sandboxed VM. No host OS access; only ks.log /
// ks.storage / ks.events are reachable from here.
function bump(key) {
  var n = Number(ks.storage.get(key) || 0) + 1;
  ks.storage.set(key, n);
  return n;
}

ks.events.on('post:instance.start', function (payload) {
  var id = payload && payload.id;
  ks.log('info', 'instance started (id=' + id + '), total starts: ' + bump('starts'));
});

ks.events.on('post:instance.stop', function (payload) {
  var id = payload && payload.id;
  ks.log('info', 'instance stopped (id=' + id + '), total stops: ' + bump('stops'));
});

ks.log('info', 'Event Logger loaded');`,
		},
	},
	{
		Key:         "guardian",
		Name:        "Destroy Guard",
		Description: "demo: registers a cancellable pre-hook on instance destroy that logs a veto point. Shows how pre-hooks can gate destructive host actions (this sample never cancels). Zero capabilities.",
		Icon:        "🛡️",
		Permissions: []repository.PermissionReq{},
		HasScript:   true,
		manifest: map[string]any{
			"name":        "Destroy Guard",
			"slug":        "destroy-guard",
			"version":     "1.0.0",
			"description": "Built-in sample: demonstrates a pre-destroy hook observing (not blocking) destructive actions.",
			"backendScriptSource": `// Destroy Guard — built-in KS Panel sample.
// A "pre:" subscription runs synchronously BEFORE the host action and may
// cancel it by returning {cancel:true, message:"..."}. This sample always
// passes through — flip the flag below to see cancellation in action.
var WOULD_CANCEL = false;

ks.events.on('pre:instance.destroy', function (payload) {
  var id = payload && payload.id;
  if (WOULD_CANCEL) {
    ks.log('warn', 'vetoing destroy of instance ' + id);
    return { cancel: true, message: 'Destroy blocked by Destroy Guard sample' };
  }
  ks.log('info', 'instance.destroy observed (id=' + id + ')');
});

ks.log('info', 'Destroy Guard loaded');`,
		},
	},
	{
		Key:         "permission-probe",
		Name:        "Permission Probe",
		Description: "demo: no code at all — just a wide capability request set. Perfect for testing the per-capability approval modal and the pending-grants activation gate.",
		Icon:        "🧪",
		Permissions: []repository.PermissionReq{
			{Capability: models.CapDatabaseRead, AccessLevel: "read_only"},
			{Capability: models.CapTerminal, AccessLevel: "read_only"},
			{Capability: models.CapContainerControl, AccessLevel: "read_only"},
			{Capability: models.CapFilesystem, AccessLevel: "read_only"},
		},
		HasScript: false,
		manifest: map[string]any{
			"name":        "Permission Probe",
			"slug":        "permission-probe",
			"version":     "1.0.0",
			"description": "Built-in sample: requests four read-only capabilities with no code — exercise the grant/activate pipeline.",
			"permissionsRequested": []map[string]string{
				{"capability": models.CapDatabaseRead, "access_level": "read_only"},
				{"capability": models.CapTerminal, "access_level": "read_only"},
				{"capability": models.CapContainerControl, "access_level": "read_only"},
				{"capability": models.CapFilesystem, "access_level": "read_only"},
			},
		},
	},
	{
		Key:         "hello-slot",
		Name:        "Hello Slot",
		Description: "demo: registers UI slots (instance.detail.tabs + a mod.screen admin page with a sidebar entry) and ships an inline frontend bundle — verifies the slot loader, the /mods/view screen route and the sidebar nav end to end.",
		Icon:        "🎨",
		Permissions: []repository.PermissionReq{},
		HasScript:   false,
		manifest: map[string]any{
			"name":        "Hello Slot",
			"slug":        "hello-slot",
			"version":     "1.0.0",
			"description": "Built-in sample: declares two slots (a banner + a full-screen page with nav), a typed setting pair (text + secret) and an inline frontend bundle (no backend script, zero capabilities).",
			"settings": []map[string]any{
				{"key": "greeting", "type": "text", "label": "Greeting", "default": "Hello from the Hello Slot sample"},
				{"key": "api_key", "type": "password", "label": "API key", "description": "Stored encrypted; the panel only shows whether it is set."},
			},
			"slots": []map[string]any{
				{
					"name":      "instance.detail.tabs",
					"component": "Banner",
					"props":     map[string]any{"text": "Hello from the Hello Slot sample", "tone": "info"},
				},
				{
					"name":      "mod.screen",
					"component": "Screen",
					"props": map[string]any{
						"title": "Hello Screen",
						"icon":  "Mods",
						"nav":   true,
						"order": 50,
					},
				},
			},
			"uiBundleSource": `// Hello Slot — inline frontend bundle for the built-in sample.
// The panel injects this ES module when the mod activates; components publish
// into window.KS and render wherever the host mounts the declared slot.
(function () {
  var h = window.React.createElement;
  function Banner(props) {
    var text = (props && props.text) || 'Hello from the Hello Slot sample';
    var tone = (props && props.tone) || 'info';
    var cls = tone === 'warn'
      ? 'border-amber-700/50 bg-amber-900/20 text-amber-200'
      : 'border-sky-700/50 bg-sky-900/20 text-sky-200';
    return h('div', { className: 'rounded-lg border px-3 py-2 text-sm ' + cls }, text);
  }
  function Screen(props) {
    var title = (props && props.title) || 'Hello Screen';
    var path = (props && props.path) || '';
    return h('div', { className: 'ks-card rounded-xl p-6 space-y-2' },
      h('h1', { className: 'text-lg font-semibold text-gray-100' }, title),
      h('p', { className: 'text-sm text-gray-400' }, 'Full-screen mod page served at /mods/view/hello-slot' + (path ? '/' + path : '') + ' — no host component mounted it; the slot loader did.'),
      h('p', { className: 'text-xs text-gray-500' }, 'Deep links work too: the sidebar entry and this route render the same component.')
    );
  }
  window.KS.registerComponent('instance.detail.tabs', 'Banner', Banner);
  window.KS.registerComponent('mod.screen', 'Screen', Screen);
})();`,
		},
	},
}

// errSampleNotFound is returned when the URL key matches nothing.
var errSampleNotFound = errors.New("sample not found")

// findSample looks a catalog entry up by key (exact match).
func findSample(key string) (*sampleMod, error) {
	for i := range sampleMods {
		if sampleMods[i].Key == key {
			return &sampleMods[i], nil
		}
	}
	return nil, errSampleNotFound
}

// buildSamplePackage serialises the sample's manifest and converts inline
// source fields into real package files with matching entrypoints. Every sample
// therefore installs through the same .kspm pipeline as an upload.
func buildSamplePackage(s *sampleMod) ([]byte, map[string][]byte, error) {
	m := make(map[string]any, len(s.manifest)+2)
	for k, v := range s.manifest {
		m[k] = v
	}
	if _, ok := m["permissionsRequested"]; !ok {
		pr := s.Permissions
		if pr == nil {
			pr = []repository.PermissionReq{}
		}
		m["permissionsRequested"] = pr
	}
	files := map[string][]byte{}
	entrypoints := map[string]string{}
	if src, ok := m["backendScriptSource"].(string); ok && strings.TrimSpace(src) != "" {
		delete(m, "backendScriptSource")
		const rel = "backend/main.js"
		files[rel] = []byte(src)
		entrypoints["backend"] = rel
	}
	if src, ok := m["uiBundleSource"].(string); ok && strings.TrimSpace(src) != "" {
		delete(m, "uiBundleSource")
		const rel = "frontend/bundle.js"
		files[rel] = []byte(src)
		entrypoints["frontend"] = rel
	}
	delete(m, "engineVersion")
	delete(m, "apiVersion")
	if len(entrypoints) > 0 {
		m["entrypoints"] = entrypoints
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, nil, fmt.Errorf("serialise sample manifest: %w", err)
	}
	return b, files, nil
}

// ListSampleModsHandler serves the built-in sample catalog (GET
// /api/mods/samples). Read-only metadata; installing is a separate POST so
// the create permission gates the write.
func ListSampleModsHandler(w http.ResponseWriter, r *http.Request) {
	out := make([]sampleMod, 0, len(sampleMods))
	for i := range sampleMods {
		out = append(out, sampleMods[i])
	}
	writeJSON(w, out)
}

// InstallSampleModHandler installs a built-in sample as a REAL mod row
// (POST /api/mods/samples/{key}). The catalog manifest is packaged into a .kspm,
// extracted like any upload, then persisted with source="sample". Samples
// arrive inactive with pending permissions.
func InstallSampleModHandler(w http.ResponseWriter, r *http.Request) {
	uid, err := UserIDFromContext(r)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	key := chi.URLParam(r, "key")
	sample, serr := findSample(strings.TrimSpace(key))
	if serr != nil {
		http.Error(w, "unknown sample: "+key, http.StatusNotFound)
		return
	}
	rawManifest, files, err := buildSamplePackage(sample)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	in, err := repository.ParseManifest(rawManifest)
	if err != nil {
		log.Printf("InstallSample: built-in sample %q failed validation: %v", key, err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	packageBytes, berr := modengine.BuildPackageZip(rawManifest, files)
	if berr != nil {
		http.Error(w, "build package: "+berr.Error(), http.StatusInternalServerError)
		return
	}
	repo, closeFn := openModRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	exists, err := repo.ModSlugExists(in.Slug)
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if exists {
		http.Error(w, "a mod with this slug already exists", http.StatusConflict)
		return
	}
	installed, err := modengine.InstallPackage(in.Slug, packageBytes, false)
	if err != nil {
		log.Printf("InstallSample: install %q: %v", in.Slug, err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	mod, err := repo.CreateMod(repository.CreateModInput{
		Name:                 in.Name,
		Slug:                 in.Slug,
		Version:              in.Version,
		Description:          in.Description,
		Manifest:             rawManifest,
		Spec:                 in.Spec,
		PermissionsRequested: in.PermissionsRequested,
		UploadedBy:           uid,
		Source:               models.ModSourceSample,
		PackageSize:          installed.Size,
	})
	if err != nil {
		if rerr := modengine.RemoveModDir(in.Slug); rerr != nil {
			log.Printf("InstallSample: clean up %q after DB error: %v", in.Slug, rerr)
		}
		log.Println("InstallSample CreateMod error:", err)
		var incompat *models.IncompatibilityError
		if errors.As(err, &incompat) {
			http.Error(w, incompat.Error(), http.StatusConflict)
			return
		}
		if strings.Contains(err.Error(), "UNIQUE") || strings.Contains(err.Error(), "unique") ||
			strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "Duplicate") {
			http.Error(w, "a mod with this slug already exists", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	recordModInstallHistory(repo, mod, installed.SHA256, uid, "installed", "installed built-in sample")
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "create",
		TargetLabel: in.Name,
		Message:     fmt.Sprintf("installed built-in sample %q (slug=%s, %d permission requests)", in.Name, in.Slug, len(in.PermissionsRequested)),
	})
	writeJSONStatus(w, http.StatusCreated, toModResponse(repo, mod))
}
