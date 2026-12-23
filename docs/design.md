# Addis Eats Backend Capstone Design

## 1. Scope

Addis Eats is a food-delivery API for Addis Ababa serving customers, couriers,
restaurants, and operators. It supports catalogue browsing, authenticated
ordering, order lifecycle changes, order complaints, dish-image metadata, and
live order status updates.

**In scope:** public dish catalogue and filtering; customer, courier,
restaurant, and operator roles; login and refresh-token rotation; order
creation and role-scoped order lists; order status transitions; dish ownership;
complaint submission and classification; structured request logs; a live status
stream; and an in-memory store.

**Deliberately out of scope:**
- A payment gateway: fees are calculated and recorded, but TeleBirr is never called.
- A real database: PostgreSQL would replace the in-memory store in Module 5.
- Multi-instance delivery: rate limits and streaming hubs are process-local.
- A support assistant: complaint text is only classified by a rule-based job.
- A real image service: this capstone accepts image metadata and storage keys,
  with no external object-storage integration.

## 2. Users and State

| Role | Needs |
|---|---|
| Customer | Browse dishes, place an order, view own orders, cancel pending orders |
| Courier | View assigned/available orders and advance permitted states |
| Restaurant | Manage owned dishes and accept or reject pending orders |
| Operator | Check health and observe request logs |

### Order status transitions

| From / Role | Customer | Restaurant | Courier |
|---|---|---|---|
| pending | cancelled | accepted or cancelled | none |
| accepted | none | preparing | accepted -> on_the_way only when assigned |
| preparing | none | none | on_the_way |
| on_the_way | none | none | delivered |
| delivered | none | none | none |
| cancelled | none | none | none |

A refused illegal transition is `422` with `fields.status`; an operation against
another user's order is `404`.

## 3. Endpoint Contract

| Method | Endpoint | Role | Purpose |
|---|---|---|---|
| GET | `/v1/healthcheck` | public | Readiness |
| POST | `/v1/auth/login` | public | Exchange credentials for token pair |
| POST | `/v1/auth/refresh` | public | Rotate refresh token |
| GET | `/v1/dishes` | public | Filtered, paged catalogue |
| GET | `/v1/dishes/{id}` | public | One available dish |
| POST | `/v1/dishes` | restaurant | Create owned dish |
| PATCH | `/v1/dishes/{id}` | restaurant | Edit owned dish |
| POST | `/v1/dishes/{id}/image` | restaurant | Register dish image metadata |
| POST | `/v1/orders` | customer | Place order |
| GET | `/v1/orders` | authenticated | Role-scoped order list |
| GET | `/v1/orders/{id}` | authenticated | Owned order |
| PATCH | `/v1/orders/{id}` | authenticated | Role-permitted status transition |
| POST | `/v1/complaints` | customer | Submit complaint |
| GET | `/v1/orders/{id}/stream` | authenticated | Server-sent status stream |

### POST `/v1/orders`

- Auth: customer only.
- Request: `{ "area": "Bole", "items": [{"dish_id":"d2","quantity":2}] }`
- Identity comes from the token; prices and totals come from dishes and the
  server fee table.
- Success: `201`, `{ "data": <order> }`, and `Location`.
- Failures: `401` missing/invalid token; `403` wrong role; `422` with
  `fields.area`, `fields.items`, or `fields.quantity` for invalid input;
  `429` with `Retry-After`; `500` for store failure.

### PATCH `/v1/orders/{id}`

- Auth: authenticated.
- Request: `{ "status": "cancelled" }`
- Success: `200`, `{ "data": <order> }`.
- Failures: `400` malformed JSON; `401` no valid token; `403` wrong role;
  `404` missing or not owned; `422` illegal role/status transition;
  `429`; `500`.

## 4. Data Model

Core types:

- `User`: id, phone, role, password hash
- `Dish`: id, restaurant ID, name, price in santim, fasting flag, availability,
  image key, image type
- `Order`: id, customer ID, optional courier ID, restaurant ID, area, status,
  subtotal/delivery/service/total in santim, timestamps
- `OrderItem`: order ID, dish ID, quantity, unit santim
- `Complaint`: id, order ID, customer ID, text, category, created time
- `RefreshToken`: hash, user ID, expiry

Relationships:

- A user places many orders; a customer sees only own orders.
- A courier carries many orders; a courier ID is nullable until assignment.
- A restaurant owns many dishes and sees/replies to orders for its dishes.
- An order owns many order items.
- Dish history is preserved through availability flags rather than hard delete.

### Invariants

| Invariant | Enforcing layer | Failure |
|---|---|---|
| Order has at least one item | Validator | `422 fields.items` |
| Total equals subtotal + delivery + service | Domain construction | Impossible; computed |
| Money is a non-negative integer | Type and validator | Compile error or `422` |
| Status follows transition table | Domain | `422 fields.status` |
| Only owner/assigned role reads an order | Policy | `404` |
| Phone is valid Ethiopian mobile | Validator | `422 fields.phone` |
| Referenced dish cannot be deleted | Store/domain | Hidden by soft delete |
| Image key belongs to exactly one dish | Upload handler | Existing key removed |

The store will expose context-aware methods for create, lookup, paging, and
status updates. Today these are implemented by locked maps. Module 5 will replace
them with PostgreSQL without changing handlers or policy code.

## 5. Architecture

| Layer | Location | Responsibility |
|---|---|---|
| Transport | `cmd/api`, `internal/httpapi` | HTTP, JSON, middleware, status codes |
| Policy | `internal/httpapi/policy.go` | Claims and object ownership |
| Domain | `internal/domain` | Entities, transitions, and invariants |
| Store | `internal/store` | Persistence and domain errors |
| Services | `internal/stream` | Process-local outside-world behaviours |

`PATCH /v1/orders/{id}` trace:

1. Recover panic, add request ID, log request, set security headers.
2. Apply rate limit; return `429` if exhausted.
3. Require auth; return `401` if invalid.
4. Decode and validate; return `400` or `422`.
5. Load order; return `404` if missing.
6. Apply role ownership policy; return `404` if not yours.
7. Ask domain transition logic; return `422` if illegal.
8. Store status; return `500` on failure.
9. Publish status to the live hub.
10. Return `200 { "data": order }`.
11. Log status and duration.

## 6. Non-Functional Requirements

| Property | Target | Verification |
|---|---|---|
| Read latency | Under 50 ms locally | Go benchmark/request timing |
| Throughput | 200 requests, 20 concurrent, no 500s | `make load` |
| Recovery | Panic never kills process | `make test` panic test |
| Shutdown | Clean exit within 20 seconds | Server shutdown probe |
| Security | Nine-check audit | `make audit` |
| Observability | JSON log line with request ID | Log review in demo |

## 7. Three-Day Plan

| Day | Build | Done when |
|---|---|---|
| 72 | Core resources, in-memory store, endpoint table, transitions | `make verify` green and Must endpoints work |
| 73 | Auth, refresh rotation, ownership, security, complaint and stream | Audit passes and Postman matrix is covered |
| 74 | Swagger, README, decisions, polish, and one remaining advanced feature | Fresh clone runs from README and demo rehearsed |

Day 75 is assessment only: no code changes.
