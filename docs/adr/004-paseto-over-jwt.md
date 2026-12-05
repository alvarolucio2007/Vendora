# 4. Use PASETO Instead of JWT for Token Authentication

## Status

Accepted

## Context

Authenticating sessions and API requests in Vendora requires a token format that is safe by default and straightforward to integrate without fragile configuration. JWT introduces security pitfalls from ambiguous header parameters, algorithm negotiation/confusion risks, and misconfigured signing options, while adding setup complexity that is unnecessary for our needs. Moreover, PASETO is already familiar and simpler to work with.

## Decision

We will use **PASETO** (Platform-Agnostic Security Tokens) instead of **JWT** (JSON Web Tokens) for authentication tokens across the backend.

- Token issuance and verification will rely on PASETO's versioned, opinionated cryptographic protocols rather than negotiating algorithms or manually hardening JWT headers.
- Token handling will stay encapsulated in authentication/security adapters or services behind clean application contracts so business logic and domain models remain decoupled from token mechanics.
- We will favor a simpler, plug-and-play setup aligned with existing familiarity rather than custom JWT configuration layers.

## Consequences

- **Positive:** Stronger security posture by avoiding common JWT footguns and known exploits, less configuration overhead, faster plug-and-play adoption, and immediate familiarity/simplicity for development and maintenance.
- **Negative:** Less third-party ecosystem/tooling ubiquity compared to JWT for external integrations, and any future external consumers expecting standard JWTs would require a dedicated translation or compatibility layer at the edge.
