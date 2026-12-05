# 6. Use oapi-codegen with Chi for OpenAPI-Driven HTTP Transport

## Status

Accepted

## Context

In Vendora's inbound HTTP adapter layer, writing repetitive request/response structs, parameter parsing, and binding boilerplate by hand slows development and increases drift between API contracts and implementation, much like manual SQL scanning before `sqlc`. At the same time, we want an explicit, version-controlled contract in OpenAPI YAML compiled into Go code while keeping `chi` for actual HTTP routing and middleware composition, and keeping domain and application layers decoupled from HTTP transport details.

## Decision

We will use **oapi-codegen** to generate Go server/transport types and interfaces from an OpenAPI YAML specification, paired with **chi** as the HTTP router in the inbound HTTP adapter.

- The OpenAPI YAML specification serves as the versioned contract and is compiled into Go code via `oapi-codegen`, hiding repetitive HTTP binding/serialization boilerplate behind generated transport contracts.
- `chi` remains the router handling route registration, URL parameters, and HTTP middleware, wired to handlers that translate HTTP requests/responses to and from application/domain models and ports.
- Generated OpenAPI code and `chi` stay isolated inside the inbound HTTP adapter so domain entities, value objects, and use cases remain completely free of transport or framework dependencies.

## Consequences

- **Positive:** Speeds up HTTP endpoint development by eliminating manual request/response boilerplate, keeps API contracts explicit and version-controlled in YAML, catches contract mismatches earlier in Go compilation, and preserves `chi`'s lightweight routing and middleware ergonomics.
- **Negative:** Adds a code-generation step whenever the OpenAPI spec changes, introduces generated types that must be mapped to/from application/domain types in the inbound adapter, and requires keeping the YAML spec in sync with actual handler behavior.
