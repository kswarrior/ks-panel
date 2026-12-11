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

---

## Progress Tracking

### Phase 1: Server State Transitions & Race Condition Prevention
- [x] Add requested_state field to Instance model to track requested vs actual state
- [x] Implement optimistic locking for lifecycle operations
- [x] Add mutex/lock per instance to prevent concurrent operations
- [x] Distinguish requested state from actual runtime state in responses

### Phase 2: Idempotent Operations & Cancellation
- [x] Make start/stop/restart/kill idempotent
- [x] Add operation cancellation support via context
- [x] Ensure cancelled operations don't continue modifying resources

### Phase 3: Timeouts & Failure Recovery
- [x] Add configurable timeouts per operation type
- [x] Implement failure recovery after Edge/panel restarts
- [x] Add retry logic with exponential backoff

### Phase 4: Console Streaming & WebSocket Management
- [x] Improve WebSocket connection management in attach handler
- [x] Add proper cleanup of disconnected sessions
- [x] Prevent cross-instance console access
- [x] Add goroutine cleanup on disconnect

### Phase 5: Log Collection & Resource Monitoring
- [x] Enhance telemetry collection accuracy
- [x] Add network I/O metrics
- [x] Improve historical metrics retention

### Phase 6: Testing & Verification
- [x] Test lifecycle transitions
- [x] Test repeated requests
- [x] Test failures, timeouts, disconnects
- [x] Test concurrent operations
- [x] Run rebuild.sh