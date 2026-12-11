# PROMPT 5 — Files, SFTP and Backup Architecture

Target: 9/10

Perform a complete audit of KS Panel file management, SFTP and backup systems.

Focus on:

1. File CRUD operations.
2. Directory navigation.
3. Upload and download.
4. Rename and move.
5. Archive creation and extraction.
6. File search.
7. SFTP.
8. Permissions.
9. Backup creation.
10. Backup restoration.
11. Backup integrity.
12. Large-file handling.

Security requirements:

- Prevent path traversal.
- Prevent symlink-based directory escapes.
- Enforce server-level file boundaries.
- Prevent archive extraction from escaping the target directory.
- Validate archive entries and impose safe resource limits.
- Protect against malicious URL downloads and SSRF.
- Enforce upload and download size limits.
- Prevent unauthorized cross-server file operations.
- Handle interrupted transfers safely.

Backup requirements:

- Support reliable backup creation and restoration.
- Verify backup integrity.
- Prevent corrupted partial backups from being reported as successful.
- Handle interrupted backup operations.
- Avoid unnecessary memory usage for large files.
- Ensure backup deletion cannot accidentally affect unrelated files.

SFTP must be a real working subsystem, not a UI-only implementation or placeholder.

Test normal operations, edge cases, permissions, large files, failed transfers and malicious path inputs.

Do not remove existing file functionality.