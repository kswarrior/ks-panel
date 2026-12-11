# PROMPT 4 — Server Lifecycle, Console and Telemetry

Target: 10/10

Audit and improve the entire KS Panel server lifecycle and monitoring architecture.

Cover:
- Create
- Provision
- Install
- Start
- Stop
- Restart
- Kill
- Suspend
- Resume
- Delete
- Reinstall

Focus on:

1. Correct server state transitions.
2. Idempotent lifecycle operations.
3. Race-condition prevention.
4. Operation cancellation.
5. Timeouts.
6. Failure recovery.
7. Accurate runtime status.
8. Console streaming.
9. WebSocket connection management.
10. Log collection.
11. Resource monitoring.
12. Historical metrics where supported.

Requirements:

- Never report a server as running simply because a start request was accepted.
- Distinguish requested state from actual runtime state.
- Prevent conflicting lifecycle operations.
- Handle simultaneous panel requests safely.
- Ensure cancelled operations do not continue modifying resources unexpectedly.
- Recover correctly after Edge or panel restarts.
- Authenticate and authorize console connections.
- Prevent WebSocket subscriptions from accessing another server's console.
- Clean up disconnected sessions and unnecessary goroutines.
- Provide accurate CPU, RAM, disk and network measurements.

Test lifecycle transitions, repeated requests, failures, timeouts, disconnects and concurrent operations.