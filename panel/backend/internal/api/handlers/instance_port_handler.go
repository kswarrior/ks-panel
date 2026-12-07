package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/example/kspanel/internal/edge"
	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
	"github.com/go-chi/chi/v5"
)

// ListPortsHandler returns merged DB allocations + live inspect ports.
// Ports is a self-sufficient builtin: no spec.pages whitelist gate (auth +
// VIEW permission already ran in middleware; Own-scope is checked below).
// The response is an object for the new editor but remains
// backward compatible with the legacy array consumers: legacy callers that
// expect a bare array will now receive an object with a `ports` key (the live
// array) — the frontend helper normalizes both shapes.
func ListPortsHandler(w http.ResponseWriter, r *http.Request) {
	inst, ec, _, ok := loadInstNode(w, r)
	if !ok {
		return
	}
	// OWN scope: if caller is Own-restricted, they may only read own instances.
	// We check here so a user with INSTANCES_OWN can't peek at another user's ports.
	// Fail closed on checker/DB errors so a DB blip never opens another owner's ports.
	if uid, uerr := UserIDFromContext(r); uerr == nil && uid != 0 {
		conTmp, cerr := repository.OpenDB()
		if cerr != nil {
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		checker := permissions.NewChecker(conTmp)
		hasOwn, hasAll, serr := checker.HasScope(uid, permissions.InstancesOwnKey, permissions.InstancesAllKey, permissions.ManageInstancesKey)
		_ = conTmp.Close()
		if serr != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !hasAll && hasOwn && inst.OwnerID != uid {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}
	// Docker reconciles host→container mappings; host persists allocations
	// for display/collision checks (its service binds the ports directly,
	// UpdatePorts is a no-op); KVM/LXD/Multipass have no equivalent
	// primitive. Tell the editor so it doesn't offer a control that
	// silently does nothing.
	supportsPortEditing := inst.Kind == "docker" || inst.Kind == "host"
	reconcilesPorts := inst.Kind == "docker"
	// Live ports from edge (cached).
	ls := refreshLiveState(inst, ec)
	liveRaw := "[]"
	if ls != nil && ls.Ports != "" {
		liveRaw = ls.Ports
	}
	var livePorts any
	if err := json.Unmarshal([]byte(liveRaw), &livePorts); err != nil {
		livePorts = []any{}
	}
	// DB allocations.
	con, err := repository.OpenDB()
	if err != nil {
		// DB failure: serve live only.
		writeJSON(w, map[string]any{
			"ports":       livePorts,
			"live":        livePorts,
			"allocations": []any{},
			"kind":        inst.Kind,
			"supported":   supportsPortEditing,
			"reconciles":  reconcilesPorts,
		})
		return
	}
	defer con.Close()
	allocs, _ := repository.NewInstancePortRepository(con).List(inst.ID)
	if allocs == nil {
		allocs = []repository.InstancePort{}
	}
	// Legacy rows deployed before allocations were seeded at deploy time have
	// no instance_ports rows even though the container publishes the
	// template's ports. Fall back to the stored spec so the editor shows (and
	// preserves on save) the bindings the workload actually has. Post-fix
	// deploys always seed the table, and a deliberate "clear all ports" also
	// clears the spec copy (see UpdatePortsHandler), so this fallback cannot
	// resurrect removed bindings.
	if len(allocs) == 0 && inst.Kind == "docker" {
		if cfgMap, cerr := parseInstanceConfig(inst.Config); cerr == nil {
			for _, in := range extractPortInputs(cfgMap) {
				allocs = append(allocs, repository.InstancePort{
					InstanceID:    inst.ID,
					HostPort:      in.Host,
					ContainerPort: in.Container,
					Protocol:      in.Protocol,
					IP:            in.IP,
				})
			}
		}
	}
	// For legacy array clients, `ports` historically was live. Keep it as live
	// so existing LIB_PORTS_HTML continues to show listening sockets.
	// The editor consumes `allocations`.
	writeJSON(w, map[string]any{
		"ports":       livePorts,
		"live":        livePorts,
		"allocations": allocs,
		"kind":        inst.Kind,
		"supported":   supportsPortEditing,
		"reconciles":  reconcilesPorts,
	})
}

// UpdatePortsHandler replaces the whole allocation set for an instance.
// PUT /api/instances/{id}/ports  body {ports: [{host,container,protocol,ip}]}
// Validates 1-65535, protocol tcp/udp, ip optional net.ParseIP, rejects
// duplicates host+ip+protocol. Persists to DB, then calls edge UpdatePorts
// when the instance is live (status running). Audited through the canonical
// activity_logs row written by RecordActivity.
func UpdatePortsHandler(w http.ResponseWriter, r *http.Request) {
	// Self-sufficient builtin like ListPortsHandler: no spec.pages gate.
	// Write permission already ran in middleware (ActionEdit umbrella).
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid instance id", http.StatusBadRequest)
		return
	}
	var req struct {
		Ports []struct {
			Host      *int   `json:"host"`
			Container *int   `json:"container"`
			Protocol  string `json:"protocol"`
			IP        string `json:"ip"`
		} `json:"ports"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if req.Ports == nil {
		req.Ports = []struct {
			Host      *int   `json:"host"`
			Container *int   `json:"container"`
			Protocol  string `json:"protocol"`
			IP        string `json:"ip"`
		}{}
	}
	// Validate.
	inputs := make([]repository.InstancePortInput, 0, len(req.Ports))
	seen := make(map[string]bool, len(req.Ports))
	for i, p := range req.Ports {
		if p.Host == nil || p.Container == nil {
			http.Error(w, fmt.Sprintf("ports[%d]: host and container are required", i), http.StatusBadRequest)
			return
		}
		host := *p.Host
		ctr := *p.Container
		if host < 1 || host > 65535 {
			http.Error(w, fmt.Sprintf("ports[%d]: host must be 1-65535", i), http.StatusBadRequest)
			return
		}
		if ctr < 1 || ctr > 65535 {
			http.Error(w, fmt.Sprintf("ports[%d]: container must be 1-65535", i), http.StatusBadRequest)
			return
		}
		proto := strings.ToLower(strings.TrimSpace(p.Protocol))
		if proto == "" {
			proto = "tcp"
		}
		if proto != "tcp" && proto != "udp" {
			http.Error(w, fmt.Sprintf("ports[%d]: protocol must be tcp or udp", i), http.StatusBadRequest)
			return
		}
		ip := strings.TrimSpace(p.IP)
		if ip != "" {
			if net.ParseIP(ip) == nil {
				http.Error(w, fmt.Sprintf("ports[%d]: ip is not a valid IP", i), http.StatusBadRequest)
				return
			}
		}
		key := fmt.Sprintf("%s:%d/%s", ip, host, proto)
		if seen[key] {
			http.Error(w, fmt.Sprintf("ports[%d]: duplicate host+ip+protocol %q", i, key), http.StatusBadRequest)
			return
		}
		seen[key] = true
		inputs = append(inputs, repository.InstancePortInput{
			Host:      host,
			Container: ctr,
			Protocol:  proto,
			IP:        ip,
		})
	}

	con, err := repository.OpenDB()
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer con.Close()
	instRepo := repository.NewInstanceRepository(con)
	inst, err := instRepo.Get(id)
	if err != nil || inst == nil {
		http.Error(w, "instance not found", http.StatusNotFound)
		return
	}
	// Ownership scope check for edit: Own may only edit own. Fail closed on checker error.
	if uid, uerr := UserIDFromContext(r); uerr == nil && uid != 0 {
		checker := permissions.NewChecker(con)
		hasOwn, hasAll, serr := checker.HasScope(uid, permissions.InstancesOwnKey, permissions.InstancesAllKey, permissions.ManageInstancesKey)
		if serr != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !hasAll && hasOwn && inst.OwnerID != uid {
			http.Error(w, "forbidden: own-scope may only edit own instances", http.StatusForbidden)
			return
		}
	}

	// Cross-instance collision check: another instance on the same node must
	// not already own any wanted host binding, otherwise the edge's docker
	// recreate would die with exit 125 `port is already allocated`.
	// Host services bind host ports directly, so they get the same guard.
	if len(inputs) > 0 && (inst.Kind == "docker" || inst.Kind == "host") {
		want := make([]requestedPort, 0, len(inputs))
		for _, p := range inputs {
			want = append(want, requestedPort{host: p.Host, proto: p.Protocol, ip: p.IP})
		}
		if bad, owner, found := findPortCollision(con, inst.NodeID, id, want); found {
			writeJSONStatus(w, http.StatusConflict, map[string]any{
				"error":  fmt.Sprintf("host port %d is already allocated to instance %q on this node — pick a different host port", bad.host, owner),
				"detail": fmt.Sprintf("docker would fail with exit 125: Bind for 0.0.0.0:%d failed: port is already allocated", bad.host),
				"port":   bad.host,
				"owner":  owner,
			})
			return
		}
	}

	portRepo := repository.NewInstancePortRepository(con)
	saved, err := portRepo.Replace(id, inputs)
	if err != nil {
		http.Error(w, "failed to save ports: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Keep instances.config.ports in sync with the allocation set (docker
	// only): the stored spec feeds deploy/reinstall recreates and the
	// collision checker, so the two sources must never diverge — otherwise a
	// later reinstall would silently re-publish ports removed here and the
	// Ports page would show bindings the container no longer has.
	if inst.Kind == "docker" {
		if cfgMap, cerr := parseInstanceConfig(inst.Config); cerr == nil {
			cfgMap["ports"] = portInputsToAny(inputs)
			if b, merr := json.Marshal(cfgMap); merr == nil {
				if uerr := instRepo.UpdateConfig(id, string(b)); uerr != nil {
					log.Printf("ports update: config sync failed for instance %d: %v", id, uerr)
				}
			}
		}
	}

	// Audit.
	auditInst(r, id, "ports.update", fmt.Sprintf("updated %d port allocation(s)", len(inputs)))
	RecordActivity(r, repository.ActivityInput{
		Category: models.ActivityCategoryInstance,
		Action:   "ports.update",
		TargetID: &id,
		Message:  fmt.Sprintf("updated ports for instance %q (%d allocations)", inst.Name, len(inputs)),
	})

	// Live reconcile: only docker applies host→container mappings. Host
	// persists allocations for collision checks (its service binds the
	// ports directly); KVM/LXD/Multipass have no mapping primitive, so
	// calling the edge would only produce a misleading success round-trip.
	reconcilesPorts := inst.Kind == "docker"
	supportsPortEditing := inst.Kind == "docker" || inst.Kind == "host"
	needsEdge := reconcilesPorts && (inst.Status == "running" || inst.Status == "installing")
	var edgeErr string
	if needsEdge {
		nodeRepo := repository.NewNodeRepository(con)
		node, nerr := nodeRepo.GetNode(inst.NodeID)
		if nerr == nil {
			token, terr := nodeRepo.PlainToken(inst.NodeID)
			if terr == nil && token != "" {
				ec := edge.NewWithTimeout(*node, token, 30*time.Second)
				// Convert to edge PortAllocation slice.
				allocs := make([]edge.PortAllocation, 0, len(inputs))
				for _, p := range inputs {
					allocs = append(allocs, edge.PortAllocation{
						Host:      p.Host,
						Container: p.Container,
						Protocol:  p.Protocol,
						IP:        p.IP,
					})
				}
				// Use workloadName helper (external_id fallback).
				name := inst.ExternalID
				if name == "" {
					name = inst.Name
				}
				edgeResp, err := ec.UpdatePorts(edge.UpdatePortsRequest{
					Kind:  inst.Kind,
					Name:  name,
					Ports: allocs,
				})
				if err != nil {
					edgeErr = err.Error()
				} else if edgeResp.ExternalID != "" && edgeResp.ExternalID != inst.ExternalID {
					// Docker re-creates the container to apply -p flags, so
					// the old id is gone. Persist the new one or every later
					// Exec/Inspect/Files/Terminal/metrics call targets a
					// removed container.
					if uerr := instRepo.SetExternalID(id, edgeResp.ExternalID); uerr != nil {
						edgeErr = "ports saved but external id refresh failed: " + uerr.Error()
					} else {
						inst.ExternalID = edgeResp.ExternalID
					}
				}
			}
		}
	}

	resp := map[string]any{
		"ok":          true,
		"allocations": saved,
		"kind":        inst.Kind,
		"supported":   supportsPortEditing,
		"reconciles":  reconcilesPorts,
		"external_id": inst.ExternalID,
	}
	switch {
	case !supportsPortEditing:
		resp["warning"] = "port mappings are not supported for " + inst.Kind + " instances"
	case !reconcilesPorts:
		resp["warning"] = "host services bind ports directly; allocations are recorded for collision checks but not pushed to the node"
	}
	if edgeErr != "" {
		resp["edge_error"] = edgeErr
		resp["edge_warning"] = "ports saved to DB but edge reconcile failed; reconcile on next restart"
	}
	writeJSON(w, resp)
}

// parseInstanceConfig decodes an instance's stored config JSON blob. An empty
// blob yields an empty map (not an error) so callers can treat "no config"
// and "{}" identically.
func parseInstanceConfig(raw string) (map[string]any, error) {
	cfg := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// extractPortInputs parses a cfg's opaque `ports` key into validated
// allocation inputs (host + container required, protocol tcp/udp defaulting
// to tcp, optional IP). Numbers and numeric strings are both accepted —
// template forms serialise ports as strings.
func extractPortInputs(cfg map[string]any) []repository.InstancePortInput {
	raw, ok := cfg["ports"].([]any)
	if !ok {
		return nil
	}
	out := make([]repository.InstancePortInput, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, it := range raw {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		host := portNumberFrom(m["host"])
		if host == 0 {
			host = portNumberFrom(m["host_port"])
		}
		container := portNumberFrom(m["container"])
		if container == 0 {
			container = portNumberFrom(m["container_port"])
		}
		if host < 1 || host > 65535 || container < 1 || container > 65535 {
			continue
		}
		proto, _ := m["protocol"].(string)
		proto = strings.ToLower(strings.TrimSpace(proto))
		if proto == "" {
			proto = "tcp"
		}
		if proto != "tcp" && proto != "udp" {
			continue
		}
		ip, _ := m["ip"].(string)
		ip = strings.TrimSpace(ip)
		if ip != "" && net.ParseIP(ip) == nil {
			continue
		}
		key := portBindingKey(ip, host, proto)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, repository.InstancePortInput{Host: host, Container: container, Protocol: proto, IP: ip})
	}
	return out
}

// portInputsToAny serialises allocation inputs back into a cfg `ports` array
// using the template form (string ports) so stored specs stay comparable.
func portInputsToAny(inputs []repository.InstancePortInput) []any {
	out := make([]any, 0, len(inputs))
	for _, p := range inputs {
		out = append(out, map[string]any{
			"host":      strconv.Itoa(p.Host),
			"container": strconv.Itoa(p.Container),
			"protocol":  p.Protocol,
			"ip":        p.IP,
		})
	}
	return out
}

// seedInstancePorts records a freshly deployed/recreated instance's config
// ports into instance_ports, so the Ports page editor, the collision checker
// and later PUT /ports saves all see the template's bindings. Docker only —
// the other drivers have no host→container mapping primitive.
func seedInstancePorts(con *sql.DB, instanceID int64, kind string, cfg map[string]any) {
	if kind != "docker" {
		return
	}
	inputs := extractPortInputs(cfg)
	if len(inputs) == 0 {
		return
	}
	if _, err := repository.NewInstancePortRepository(con).Replace(instanceID, inputs); err != nil {
		log.Printf("seed instance_ports for #%d failed: %v", instanceID, err)
	}
}
