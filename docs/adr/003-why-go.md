# 3. Use Go for Backend Services

## Status

Accepted

## Context

Building the Vendora backend requires a language that is fast, straightforward to read and write, and easy for the team to learn and maintain without heavy ceremony. At the same time, we want strong runtime performance, predictable resource control, and smooth fit with Hexagonal Architecture, focused interfaces, and clean business rules rather than heavy object-oriented patterns.

## Decision

We will use **Go** as the primary language for the backend services and domain/application layers.

- We will leverage Go's simplicity, explicit error handling, and structural interfaces to keep ports small, clear, and closely aligned with business rules without heavy OOP hierarchies.
- We will take advantage of Go's compilation speed, goroutines, and mix of low-level control (such as explicit memory layout and pointers/slices) with high-level abstractions like garbage collection (GC) and strong tooling.
- We will pair Go's core strengths with explicit architectural boundaries so domain logic stays focused and testable while infrastructure details (`pgx/v5`, `sqlc`, Docker) remain isolated in adapters.

## Consequences

- **Positive:** Fast compilation and execution, clean and readable code, low learning curve, interfaces that fit Hexagonal Architecture and mocking (`gomock`) naturally, and a practical balance between low-level efficiency and GC/concurrency ergonomics.
- **Negative:** Explicit error handling and interface/mapper wiring require discipline across layers, and Go lacks complex generics/OOP abstractions that some developers miss in certain patterns.
