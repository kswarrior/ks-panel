# PROMPT 2 — KS Edge / Node Agent Architecture

Target: 14/15

Perform a deep architectural audit of KS Edge.

The objective is to make KS Edge a highly reliable, independently deployable node agent comparable in engineering quality to mature game-server node agents.

Focus on:

1. Secure panel-to-Edge communication.
2. Node identity and registration.
3. Credential rotation and revocation.
4. Request authentication and replay protection.
5. Reliable remote operation execution.
6. Connection recovery and reconnection.
7. Heartbeats and node health reporting.
8. Process lifecycle management.
9. Node resource monitoring.
10. Cancellation and timeout handling.
11. Correct handling of concurrent operations.
12. Graceful shutdown and recovery after restart.

Replace the current shared-token-only trust model with a properly designed node authentication system.

Requirements:
- Each Edge installation must have its own identity.
- Credentials must be revocable and rotatable.
- Authentication must be verifiable by both sides.
- A compromised node must not automatically grant access to other nodes.
- Remote operations must be authorized for their specific node and operation.
- Expired and replayed requests must be rejected.
- Failed connections must recover without losing operation state.
- Sensitive credentials must never appear in logs.

Do not implement an insecure custom cryptographic protocol. Use established cryptographic libraries and protocols.

Keep the Edge independently deployable without requiring the panel process to run on the same machine.

Add comprehensive integration tests simulating network interruptions, invalid credentials, expired credentials, duplicate requests and Edge restarts.