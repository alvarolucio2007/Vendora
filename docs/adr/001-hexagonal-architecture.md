# 1. Use Hexagonal Architecture

## Status

Accepted

## Context

The Vendora e-commerce system requires business rules and domain models (`User`, `CPF`, `Email`, and core use cases) to remain independent of external delivery and persistence mechanisms such as HTTP handlers, PostgreSQL (`pgx/v5`, `sqlc`), and Dockerized infrastructure. Tightly coupling business logic to database drivers or query code makes code harder to maintain and test in isolation.

## Decision

We will adopt **Hexagonal Architecture (Ports and Adapters)** combined with clean code practices across the codebase.

- Domain entities, value objects, and business rules stay at the core without importing infrastructure packages (`pgx`, `sqlc`, or web frameworks).
- Driven/outbound contracts (such as `UserRepository`) are defined as focused interfaces in the ports layer and implemented by adapters (such as `UserRepo` in the PostgreSQL adapter).
- Adapters handle infrastructure concerns—mapping types, translating driver/database errors into domain errors, and managing connection pools—while keeping business rules out of the database and adapters.
- Application use cases depend on domain/port abstractions rather than concrete implementations, enabling straightforward unit testing with mocks (`gomock`).

## Consequences

- **Positive:** Strong decoupling between business logic and infrastructure. High testability for use cases through mocked ports. Clearer boundaries, easier refactoring, and better maintainability alongside clean code practices.
- **Negative:** Extra code to maintain interfaces, mappers, and error translations between layers. Slightly more upfront structure than a direct CRUD implementation.
