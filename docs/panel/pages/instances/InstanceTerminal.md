# InstanceTerminal

**Route:** `/instances/:id/terminal`  
**Source:** `panel/frontend/src/features/instances/pages/InstanceTerminal.tsx`  
**Gate:** `InstPermControlConsole`  
**API:** WS terminal bridge `GET /api/instances/{id}/terminal` → ksedge `/api/edge/exec`

## Purpose
Native built-in terminal page with xterm.js, full ANSI colours, multi-tab shells, PTY resize, reconnect, find, copy/paste, download output.

## Features
- xterm.js terminal with 20,000-line scrollback, cursor blink, block cursor, WebLinks addon.
- Multi-tab shells (new tab Ctrl+Shift+T, close Ctrl+Shift+W, next/prev tab Ctrl+Shift+Tab).
- WebSocket bridge to `GET /api/instances/{id}/terminal` → ksedge `/api/edge/exec` (panel authenticates session cookie, proxies frames).
- Reconnect with exponential backoff (500ms → 8s cap).
- Font size 9–28, maximize/restore (Ctrl+Shift+Enter).
- Find in terminal (Ctrl+Shift+F) with next/prev match.
- Copy selection (Ctrl+Shift+C), paste (Ctrl+Shift+V), select all (Ctrl+Shift+A), clear scrollback (Ctrl+Shift+K).
- Download output to `.txt`.
- Special keys: Esc, Tab, Ctrl+C (interrupt), Ctrl+D (EOF), Ctrl+Z (suspend), Ctrl+L (clear), arrows, Home/End, PgUp/PgDn.
- Quick keys row at the bottom.
- Context menu: copy selection/all, paste, select all, find, clear, download, new shell, close shell, reset, reconnect, maximize.
- Linux-style prompt init (`stty -echo`, `PS1='\w\$ '`, `stty echo`).
- `escTab` toggle: Esc sends Tab.
- Per-pane status: connecting/connected/reconnecting/closed/error with status dots.
