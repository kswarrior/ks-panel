# Tickets — all pages

**Domain folder:** `tickets/`  
**Routes:** `/tickets`, `/tickets/new`, `/tickets/:id/edit`, `/tickets/:id`, `/tickets/:id/chat`, `/tickets/stats`, `/tickets/schedules`  
**Gate:** `MANAGE_TICKETS` (umbrella implies all; `TICKETS_*` narrow each route). Handler narrows to own tickets for non-staff.

---

## Tickets (list) — `/tickets`

**Source:** `panel/frontend/src/features/tickets/pages/Tickets.tsx`  
**API:** `GET/POST /api/tickets`, `GET /api/tickets/stats`, `GET|PUT /api/tickets/sla-config`, `GET /api/tickets/users`

**Features:**
- List tickets (owner sees own, staff sees all) — `TICKETS_VIEW`.
- Create ticket (`POST /api/tickets`) — `TICKETS_CREATE`.
- SLA config read/update (`GET|PUT /api/tickets/sla-config`).
- Assign dropdown (`GET /api/tickets/users`) — staff-only (`TICKETS_EDIT`).
- Stats (`GET /api/tickets/stats`).

---

## TicketForm — `/tickets/new` and `/tickets/:id/edit`

**Source:** `panel/frontend/src/features/tickets/pages/TicketForm.tsx`  
**API:** `POST /api/tickets`, `PUT /api/tickets/{id}`

**Features:**
- New ticket → `POST /api/tickets` (`TICKETS_CREATE`).
- Edit ticket → `PUT /api/tickets/{id}` (`TICKETS_EDIT`).
- Umbrella-or-action gate.

---

## TicketDetail — `/tickets/:id`

**Source:** `panel/frontend/src/features/tickets/pages/TicketDetail.tsx`  
**API:** `GET/PUT/DELETE /api/tickets/{id}`, `GET|POST /api/tickets/{id}/comments`, `GET|POST|DELETE /api/tickets/{id}/attachments/{attId}`

**Features:**
- View single ticket with comments + attachments.
- Update/Delete/Assign/Comment allowed by any ticket holder; handler enforces owner-vs-staff.
- Attachments: multipart upload 25 MiB, MIME allowlist, SHA256 dedupe; download streams inline (owner-vs-staff gate + IDOR guard).
- Delete is uploader-or-staff inside the handler.

---

## TicketChatPage — `/tickets/:id/chat`

**Source:** `panel/frontend/src/features/tickets/pages/TicketChatPage.tsx`  
**API:** Ticket comments/attachments

**Features:**
- Real-time chat interface for ticket discussion.
- Gated by `MANAGE_TICKETS`.

---

## TicketStats — `/tickets/stats`

**Source:** `panel/frontend/src/features/tickets/pages/TicketStats.tsx`  
**API:** `GET /api/tickets/stats`

**Features:**
- Ticket statistics dashboard.
- Gated by `MANAGE_TICKETS`.

---

## TicketSchedules — `/tickets/schedules`

**Source:** `panel/frontend/src/features/tickets/pages/TicketSchedules.tsx`  
**API:** Ticket schedule endpoints

**Features:**
- List/create/edit/delete ticket schedules.
- Gated by `MANAGE_TICKETS`.
