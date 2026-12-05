# 9. Split Persistence Across PostgreSQL and MongoDB by Data Shape

## Status

Accepted

## Context

In Vendora, different parts of the domain have naturally different data shapes and consistency needs. Relational entities such as users, orders, and order items fit structured tables, foreign keys, and transactional integrity in PostgreSQL, whereas catalog items have flexible, document-like attributes. Forcing document-heavy item data into PostgreSQL would require workarounds at best and awkward schema modeling at worst, while keeping everything in one database couples unrelated failure domains. At the same time, introducing multiple databases adds setup, configuration, and resource overhead, and an in-memory cache like Valkey is planned for later rather than right now.

## Decision

We will split persistence across **PostgreSQL** and **MongoDB** based on each domain area's data model, rather than forcing a single database everywhere.

- **PostgreSQL** will store relational data—specifically `users`, `orders`, and `order_items`—accessed through hexagonal repository adapters and `sqlc`.
- **MongoDB** will store catalog `items` (document-like data), isolated behind its own repository port and adapter so item modeling does not distort relational schemas.
- Each repository adapter will remain encapsulated behind ports so business logic stays independent of database drivers, and an in-memory store such as Valkey remains deferred until a concrete caching/ephemeral need arises later.

## Consequences

- **Positive:** Matches each data structure to the right storage model ("right tool for the job"), avoids awkward relational hacks for document-shaped items, and improves infrastructure fault isolation so flows depending only on PostgreSQL are unaffected if MongoDB goes down (and vice versa).
- **Negative:** Higher operational and configuration complexity, extra containers/resources in local development, no single cross-database transaction between PostgreSQL and MongoDB, and more adapter code to maintain.
