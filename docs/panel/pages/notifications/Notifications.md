# Notifications — all pages

**Domain folder:** `notifications/`  
**Routes:** `/notifications`, `/notifications/stats`, `/notifications/schedules`, `/notifications/broadcast`, `/notification/:id`  
**Gate:** `MANAGE_NOTIFICATIONS` (umbrella implies all; granular `NOTIFICATIONS_*` narrow each route). No inbox is public.

---

## Notifications (inbox) — `/notifications`

**Source:** `panel/frontend/src/features/notifications/pages/Notifications.tsx`  
**API:** `GET /api/notifications`, `GET /api/notifications/unread-count`, `GET /api/notifications/stats`, `GET /api/notifications/stream` (WS), `GET|PUT /api/notifications/prefs`, `PUT /api/notifications/read-all`, `DELETE /api/notifications`, `GET/PUT/DELETE /api/notifications/{id}`, `POST /api/notifications`

**Features:**
- Inbox list, unread count, stats.
- Realtime bell: WebSocket push (`/api/notifications/stream`) replaces 20s poll; falls back to polling when socket drops.
- Delivery prefs: mode realtime|digest|off + email opt-out.
- Broadcast / single-user creation (gated by `NOTIFICATIONS_CREATE`).
- Read-all, clear, mark read, delete individual.
- Owner-vs-staff visibility: single GET endpoint covers both "my notifications" and "all notifications".

---

## NotificationDetail — `/notification/:id`

**Source:** `panel/frontend/src/features/notifications/pages/NotificationDetail.tsx`  
**API:** `GET/PUT/DELETE /api/notifications/{id}`

**Features:**
- Read/view a single notification.
- Gated by `MANAGE_NOTIFICATIONS`.

---

## NotificationStats — `/notifications/stats`

**Source:** `panel/frontend/src/features/notifications/pages/NotificationStats.tsx`  
**API:** Notifications aggregated

**Features:**
- Notification statistics dashboard.
- Gated by `MANAGE_NOTIFICATIONS`.

---

## NotificationBroadcast — `/notifications/broadcast`

**Source:** `panel/frontend/src/features/notifications/pages/NotificationBroadcast.tsx`  
**API:** `POST /api/notifications` (broadcast)

**Features:**
- Create broadcast notification.
- Gated by `MANAGE_NOTIFICATIONS`.

---

## NotificationSchedules — `/notifications/schedules`

**Source:** `panel/frontend/src/features/notifications/pages/NotificationSchedules.tsx`  
**API:** Notification schedule endpoints

**Features:**
- List/create/edit/delete notification schedules.
- Gated by `MANAGE_NOTIFICATIONS`.
