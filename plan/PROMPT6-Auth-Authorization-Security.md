# PROMPT 6 — Authentication, Authorization and Security

Target: 14/15

Perform a comprehensive security audit of the entire KS Panel codebase.

This is a security-hardening task, not a feature-development task.

Audit:

1. Login and authentication.
2. Sessions and token management.
3. Password handling.
4. Admin permissions.
5. Subuser permissions.
6. Server ownership.
7. API authorization.
8. Edge authentication.
9. Panel-to-Edge communication.
10. WebSocket authorization.
11. File operations.
12. Backup operations.
13. URL download functionality.
14. SSRF protections.
15. CSRF and CORS.
16. Rate limiting.
17. Secret management.
18. Audit logging.

Critical requirements:

- Enforce authorization at the backend service level, not only in the frontend.
- Apply resource-level permissions to every server operation.
- Replace broad Edge trust with scoped, revocable node credentials and operation authorization.
- Ensure a user cannot access another user's server by changing IDs.
- Protect privileged administrative endpoints.
- Prevent session fixation and insecure session handling.
- Use secure password hashing.
- Avoid leaking secrets in logs and error responses.
- Restrict dangerous operations to properly authorized administrators.
- Ensure WebSocket authorization is checked independently.
- Ensure file and backup APIs cannot bypass permission checks.
- Apply safe CORS policies.
- Validate external download URLs and prevent SSRF.
- Add appropriate rate limits to authentication and sensitive endpoints.
- Record meaningful security-sensitive audit events.

Create a permission matrix covering every major API operation.

Test unauthorized access, privilege escalation, invalid sessions, cross-server access, revoked credentials and malicious input.

Do not claim zero vulnerabilities. Report confirmed findings and unresolved risks honestly.