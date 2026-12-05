# 2. Use sqlc for Type-Safe PostgreSQL Data Access

## Status

Accepted

## Context

In the Vendora PostgreSQL adapter (`pgx/v5` and `*pgxpool.Pool`), writing database queries, row scans, and parameter bindings by hand introduces repetitive boilerplate and risk of column/type mismatches. At the same time, we want to keep SQL queries explicit, version-controlled, and aligned with a thin ("dumb") database approach where business logic stays outside SQL and the adapter handles type mapping and error translation.

## Decision

We will use **sqlc** (`sql_package: "pgx/v5"`) to generate Go query and scan code from versioned SQL files and schema migrations instead of writing row-scanning and query boilerplate manually.

- SQL schemas and queries remain explicit and versioned in SQL files, checked against the schema during code generation and verified as typed Go code at compile time.
- Generated code (`postgresdb`) stays encapsulated inside the PostgreSQL adapter (`UserRepo`), rather than leaking raw query interfaces or driver types into the domain or use cases.
- The repository adapter remains responsible for mapping between generated/driver types (`pgtype`, `time.Time`, `uuid.UUID`) and domain types (`domain.User`, `domain.CPF`, `domain.Email`), as well as translating database errors into domain errors.

## Consequences

- **Positive:** Eliminates manual scan/query boilerplate, catches SQL/type mismatches early at compile time, keeps SQL explicit and reviewable, and pairs cleanly with focused repository interfaces and mock-based unit tests on use cases.
- **Negative:** Requires running code generation whenever SQL queries or schemas change, and still requires manual error translation and integration tests against PostgreSQL to validate constraints and query execution end to end.
