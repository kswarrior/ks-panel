# InstancePorts

**Route:** `/instances/:id/ports`  
**Source:** `panel/frontend/src/features/instances/pages/InstancePorts.tsx`  
**Gate:** `InstPermPortRead` (read) / `InstPermPortUpdate` (write)  
**API:** `GET /api/instances/{id}/ports`, `PUT /api/instances/{id}/ports`

## Purpose
Port allocation editor: host → container port bindings, plus live listening sockets view.

## Features
- Two view modes: "Host → container mappings" and "Listening sockets".
- Mappings table: host port, container port, protocol (tcp/udp), IP (optional), remove button (edit-gated).
- Add port modal with validation: ports 1–65535, valid IPv4/IPv6 IP, duplicate host+IP+protocol rejection.
- Live sockets table: proto, local address, remote address, state (from edge inspect).
- Supported/not-supported hints: non-docker instances report live sockets but only docker mappings are reconciled.
- `canManage = instanceAllows(access, 'ports.update')`; `canEdit = canManage && supported`.
- Optimistic add then `PUT /api/instances/{id}/ports`.
