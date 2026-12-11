# PROMPT 3 — Runtime Isolation and Resource Controls

Target: 14/15

Perform a deep audit of every KS Panel runtime driver:

- Docker
- LXD
- KVM/libvirt
- Multipass
- Host

The objective is to make runtime isolation and resource enforcement reliable and explicit.

Focus on:

1. CPU limits and enforcement.
2. Memory limits and enforcement.
3. Storage quotas.
4. Network isolation.
5. Process isolation.
6. Runtime lifecycle operations.
7. Resource accounting.
8. Container and VM cleanup.
9. Startup and shutdown reliability.
10. Failure recovery.

Create a consistent runtime-driver capability model.

Every driver must explicitly declare which features it truly supports.

Requirements:

- Never report an unsupported resource limit as successfully enforced.
- Never claim that Host mode provides container-level isolation.
- Make Host mode explicitly trusted-only, with strong administrative warnings and appropriate restrictions.
- Ensure Docker containers use safe isolation settings.
- Verify LXD isolation and resource restrictions.
- Verify KVM/libvirt VM resource enforcement.
- Verify Multipass behavior rather than assuming it behaves identically to other drivers.
- Prevent one server from accessing another server's resources.
- Prevent resource cleanup from deleting unrelated workloads.
- Handle failed provisioning and partial cleanup safely.

Where a runtime cannot provide a security guarantee, expose that limitation honestly.

Add driver-specific tests and a consistent set of runtime integration tests.

Do not remove existing drivers to simplify implementation.