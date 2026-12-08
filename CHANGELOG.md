# Changelog

## Unreleased

### Added
- Next.js control-plane shell with fixed navigation, global context bar, cluster empty state and honest disconnected module states.
- Initial M1 Go API and Temporal durable task workflow scaffold.
- Task create, query and cancellation endpoints.
- Safe blocked state when no approved infrastructure connector is configured.
- Docker Compose development topology.
- Go CI workflow and unit tests.
- Initial project status, architecture and roadmap documents.

### Security
- No infrastructure commands are executed by the M1 activity.
- Arbitrary shell execution and credential submission are not exposed.
