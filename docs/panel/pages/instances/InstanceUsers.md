# InstanceUsers

**Route:** `/instances/:id/users`  
**Source:** `panel/frontend/src/features/instances/pages/InstanceUsers.tsx`  
**Gate:** `InstPermUserRead|Create|Update|Delete`  
**API:** `GET/POST/PUT/DELETE /api/instances/{id}/users/{user_id}`

## Purpose
Native instance users: access roster + instance-scoped `page.action` permission picker (linked subusers).

## Features
- Table of linked users: username, email, permissions badges, added date; owner row marked "Full access".
- Add user modal: username/email of an existing panel account + permission checkboxes grouped by catalog group (`DEFAULT_INSTANCE_USER_PERMISSIONS` pre-selected).
- Edit user modal: adjust permissions.
- Remove user (confirm): user loses the permissions recorded for this instance.
- Permission catalog groups: terminal, details, files, sftp, ports, env, databases, automation, manage, activity.
- `can_manage` flag controls add/edit/remove buttons.
- Owner always has full access; linked users keep the permission set recorded here for instance-scoped actions.
