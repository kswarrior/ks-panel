# PROMPT 9 — Scalability, High Availability and Operations

Target: 5/5

Audit KS Panel's deployment and operational architecture.

The objective is to remove avoidable single-process assumptions and make the system reliably operable at larger installations.

Focus on:

1. Panel process lifecycle.
2. Multiple panel instances.
3. Shared persistent state.
4. Background jobs.
5. Distributed operation coordination.
6. Node communication.
7. Database concurrency.
8. Caching.
9. Health checks.
10. Graceful shutdown.
11. Recovery after restart.
12. Observability.

Requirements:

- Identify every component that currently assumes only one panel process.
- Remove in-process-only state where it prevents safe horizontal scaling.
- Ensure background jobs cannot execute concurrently in conflicting ways.
- Use appropriate distributed coordination where multiple panel instances require it.
- Make scheduled jobs safe against duplicate execution.
- Ensure node operations remain consistent across panel restarts.
- Add proper readiness and liveness checks.
- Ensure readiness does not report healthy when critical dependencies are unavailable.
- Support graceful shutdown without losing critical operations.
- Provide structured logging and useful operational metrics.
- Prevent unbounded queues, memory growth and goroutine leaks.
- Document actual scaling requirements and limitations.

Do not introduce Redis, message brokers or additional infrastructure unless there is a demonstrated requirement. When additional infrastructure is needed, make the dependency explicit and provide a reliable configuration and migration path.

Test concurrent operation handling, panel restarts, multiple panel instances where supported and dependency failures.

Do not claim high availability until shared state and distributed coordination have actually been implemented and tested.