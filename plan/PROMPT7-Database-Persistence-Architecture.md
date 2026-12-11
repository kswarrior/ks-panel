# PROMPT 7 — Database and Persistence Architecture

Target: 10/10

Audit and improve KS Panel's database architecture.

Supported databases:
- SQLite
- PostgreSQL
- MySQL

Focus on:

1. Schema design.
2. Migration reliability.
3. Foreign keys and constraints.
4. Indexing.
5. Transactions.
6. Concurrent writes.
7. Connection pool management.
8. Query efficiency.
9. Data consistency.
10. Backup and recovery.
11. Database compatibility.
12. Migration rollback and failure handling.

Requirements:

- Maintain consistent behavior across all three databases.
- Eliminate database-specific assumptions where they cause compatibility problems.
- Use proper transactions for multi-step operations.
- Prevent duplicate or inconsistent records during concurrent requests.
- Add appropriate unique constraints and indexes.
- Ensure migrations work on existing installations.
- Never silently discard user data during migrations.
- Make migration failures recoverable.
- Ensure activity logs and audit metadata remain consistent.
- Avoid unnecessary database queries and N+1 patterns.

Test clean installations, existing database upgrades, interrupted migrations, concurrent operations and rollback scenarios for all supported database engines.

Do not replace working persistence with temporary JSON storage or in-memory state.