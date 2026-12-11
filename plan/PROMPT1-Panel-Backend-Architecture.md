# PROMPT 1 — Panel Backend Architecture

Target: 14/15

Audit and improve the KS Panel Go backend architecture.

Focus on:

1. Clean separation between handlers, services, repositories, models and infrastructure.
2. Remove unnecessary coupling between unrelated backend modules.
3. Consistent error handling and API response structures.
4. Proper context cancellation and timeout handling.
5. Correct transaction handling and rollback behavior.
6. Resource lifecycle management and prevention of goroutine leaks.
7. Concurrent request safety.
8. Input validation at API and service boundaries.
9. Consistent configuration management.
10. Eliminate duplicated business logic.

Inspect the existing code and identify architectural weaknesses before modifying it.

Ensure that:
- Handlers do not contain unnecessary business logic.
- Database access is not duplicated across unrelated handlers.
- Services enforce the actual business rules.
- Errors are propagated instead of silently ignored.
- All important operations have proper tests.
- Existing frontend API contracts remain compatible.

Do not introduce a complicated architecture simply for abstraction.

The result should be a maintainable, modular and reliable production-quality Go backend.