# 10. Separate Unit and Integration Tests Using gomock and testcontainers

## Status

Accepted

## Context

Testing a hexagonal modular monolith with PostgreSQL (`pgx/v5`, `sqlc`), MongoDB, and domain/application use cases requires clear boundaries between fast logic verification and real infrastructure behavior. Writing and maintaining mock implementations by hand quickly becomes tedious and error-prone, while relying only on mocks misses real database queries, constraints, and driver behavior. At the same time, test environments should stay reproducible without manual setup, even if container startup adds overhead.

## Decision

We will structure automated tests around **gomock** for isolated unit/use-case testing and **testcontainers** for real-infrastructure integration testing.

- Use **gomock** to generate mocks for port interfaces so use cases and application logic can be tested in isolation without writing manual mocks by hand.
- Use **testcontainers** to spin up real backing services (such as PostgreSQL and MongoDB) during integration tests so repository adapters, SQL queries, and persistence behavior are verified against realistic infrastructure.
- Keep unit tests fast and focused on domain rules and use-case orchestration, while reserving container-backed integration tests for adapter and persistence boundaries.

## Consequences

- **Positive:** Eliminates writing and verifying manual mocks by hand via `gomock`, and gives high fidelity to real infrastructure behavior via `testcontainers`.
- **Negative:** Requires learning and maintaining `gomock` setup/generation, and introduces slower startup times, higher resource usage, and extra test setup/boilerplate for `testcontainers` (acceptable trade-off in test suites).
