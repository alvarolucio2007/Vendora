# Vendora

> A distributed-ready e-commerce backend in Go with asynchronous checkout, SAGA compensation, and distributed tracing.

## Overview

Vendora is a fullstack e-commerce platform built around a modular hexagonal monolith in Go. Instead of processing payments inside the HTTP request lifecycle, checkout reserves stock, creates a pending order, and publishes an event to NATS JetStream. Independent worker processes consume those events to charge payments, advance the order state machine, and compensate inventory when a payment fails.

The project is a direct evolution of an earlier synchronous e-commerce backend. The goal here is engineering reliability: explicit state transitions, idempotent consumers, transactional consistency where possible, and eventual consistency with compensation where it is not.

A Vue 3 frontend consumes the API contract to demonstrate the complete customer flow: catalog, cart, checkout, and live order status updates.

Vendora is a portfolio and educational project. Payments are simulated locally through a fake idempotent gateway.

## Features

- **Asynchronous checkout:** `POST /orders` reserves stock, persists a `pending` order in PostgreSQL, publishes `order.created` to NATS JetStream, and responds immediately with `202 Accepted`.
- **Idempotent payment worker:** consumes `order.created`, transitions `pending` to `processing` with a compare-and-swap update, creates a `payment_attempts` record keyed by the order ID, charges the gateway with an idempotency key, and publishes `payment.succeeded` or `payment.failed`.
- **Coreographed SAGA:** `order-saga` consumes payment outcomes and transitions orders from `processing` to `paid` or `failed`. `stock-compensator` consumes `order.failed` and releases reserved inventory.
- **Crash-window handling:** if a worker restarts between marking an attempt as terminal and publishing the outcome, redelivery detects the terminal attempt and republishes the event with a deterministic message ID.
- **Inventory reservation and compensation:** MongoDB `stock` updates use atomic conditional increments (`stock >= qty`) instead of document versioning. Compensations are tracked per `(order_id, product_id)` in `stock_releases` with `ON CONFLICT DO NOTHING`.
- **Reaper process:** periodically scans stale `pending` orders (to republish missing checkout events) and stale `processing` orders (to reconcile with `payment_attempts`).
- **Dead Letter Queue:** terminal processing errors and exhausted `MaxDeliver` attempts publish a structured envelope to `dlq.<subject>` with original payload, reason, delivery count, and propagated headers.
- **Polyglot persistence and locking:** PostgreSQL with SQLC for users, orders, order items, payment attempts, and stock releases; MongoDB for flexible product documents with optimistic versioning on administrative updates.
- **Authentication and security:** PASETO v4 tokens, Argon2id password hashing, and HTTP middleware on protected routes.
- **Spec-first API and frontend:** OpenAPI contract with generated Go server bindings and a Vue 3 frontend using a generated TypeScript client.
- **Distributed tracing:** OpenTelemetry with OTLP export to Jaeger. `traceparent` headers propagate across NATS publishes and consumes so a checkout produces a single waterfall spanning API, payment worker, and order saga.

## Getting Started

Install these prerequisites:

- Docker with Docker Compose and a running Docker daemon.
- Git.
- Go 1.25+ (only if running tests or tooling outside containers).
- `sqlc`, `oapi-codegen`, and `migrate` (only for local code generation and migrations).

From a terminal:

```bash
git clone https://github.com/alvarolucio2007/Vendora.git
cd Vendora
cp .env.example .env
docker compose up -d --build
```

The compose stack starts PostgreSQL, runs migrations, starts MongoDB, NATS JetStream, and Jaeger, then brings up the API, payment worker, reaper, and frontend container.

With the default configuration, ports `80`, `8000`, `4222`, `8222`, `16686`, `4317`, `4318`, `5432`, and `27017` must be available.

| Application | URL |
| --- | --- |
| Web frontend | http://localhost |
| REST API | http://localhost:8000 |
| Jaeger UI | http://localhost:16686 |
| NATS monitoring | http://localhost:8222 |

Create or seed at least one product before testing checkout. You can do this through the API or by calling the products endpoint with an admin token.

## Architecture and Event Flow

Vendora runs as separate processes sharing the same repository and bounded contexts:

```text
POST /orders
  -> decrement stock in MongoDB via conditional update
  -> insert order + items in PostgreSQL (PENDING)
  -> publish order.created to NATS JetStream
  -> return 202 Accepted

payment-worker
  -> consume order.created
  -> CAS order: PENDING -> PROCESSING
  -> upsert payment_attempt (idempotency_key = order_id)
  -> call PaymentGateway.Charge
  -> success: mark attempt succeeded, publish payment.succeeded
  -> failure: mark attempt failed, publish payment.failed

order-saga
  -> consume payment.succeeded / payment.failed
  -> CAS order: PROCESSING -> PAID / FAILED
  -> publish order.paid / order.failed

stock-compensator
  -> consume order.failed
  -> insert stock_releases(order_id, product_id) ON CONFLICT DO NOTHING
  -> increment stock in MongoDB for newly claimed items

reaper
  -> scan stale PENDING orders and republish order.created
  -> scan stale PROCESSING orders and reconcile with payment_attempts
```

## Tech Stack

| Responsibility | Technologies |
| --- | --- |
| Backend language | Go |
| API contract and codegen | OpenAPI 3, `oapi-codegen` |
| Architecture | Hexagonal (Ports and Adapters), modular monolith |
| Relational persistence | PostgreSQL 19, SQLC, transactions, migrations |
| Document persistence | MongoDB 9, `mongox`, optimistic locking (`_v`) |
| Messaging | NATS JetStream, durable consumers, Ack/Nak/Term, DLQ |
| Authentication | PASETO v4, Argon2id |
| Observability | OpenTelemetry, OTLP, Jaeger 2 |
| Frontend | Vue 3, Vite, Pinia, Vue Router, Tailwind CSS, PrimeVue |
| Infrastructure | Docker, Docker Compose, multi-stage builds |
| Testing | Go `testing`, Testcontainers (PostgreSQL, MongoDB, NATS) |


## Testing and Development

The repository includes unit tests, HTTP handler tests, domain validation tests, and integration tests backed by Testcontainers. Integration tests spin up real PostgreSQL, MongoDB, and NATS instances and verify repository behavior, state transitions, idempotency, and event flows.

Common local commands:

```bash
make test
make lint
make sqlc
make oapi
make migrateup
make migratedown
```

## Design Trade-offs

- **SAGA coreography over orchestration:** services react to events independently. This keeps boundaries decoupled but shifts debugging to distributed tracing and structured logs.
- **At-least-once delivery with idempotent consumers:** JetStream guarantees delivery, so idempotency lives in the database (`payment_attempts`, `stock_releases`, CAS status transitions, gateway idempotency keys) rather than in the broker.
- **Mark-before-increment compensation:** `stock_releases` is claimed before incrementing MongoDB stock to prevent double release on redelivery. The trade-off is a small crash window where stock may remain reserved until reconciliation.
- **Dual-write mitigation:** checkout inserts the order in PostgreSQL and publishes to NATS. The reaper scans stale `pending` orders and republishes `order.created`; deterministic `MsgID` values and worker idempotency make republishing safe.
- **Monorepo, separate binaries:** `api`, `worker`, and `reaper` are built and deployed independently while sharing domain and port packages.

## Disclaimer

Vendora is intended for development, testing, and educational purposes. It does not process real payments or transfer real money. All payment gateway interactions use a local fake implementation.

Do not use real customer data, payment credentials, or sensitive financial information.

## License

[MIT License](./LICENSE) - Copyright (c) 2026 Álvaro Lúcio
