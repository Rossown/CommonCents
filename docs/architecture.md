# Architecture

Go/Chi modular monolith serving React static assets and REST API in one container. PostgreSQL via pgx, Goose migrations, sqlc configuration (generation not integrated).

## Authentication

The internal `users.id` is the stable application identity. Each account has a unique normalized username and email, an Argon2id password hash and a role (admin/member). The first admin is created through token-protected, serialized setup, after which only administrators may create accounts. Local login is always available.

An optional Google identity links issuer + subject to exactly one internal user. Linking is explicit and authenticated; verified email and allowlist checks apply, but emails never automatically assign identities. OIDC state, nonce, PKCE verifier and optional session binding are short-lived in PostgreSQL. Both login methods issue the same opaque database session.

Future financial endpoints should use the internal user ID and explicit household membership checks. Household roles and authorization must be implemented and tested before financial endpoints are introduced. Single ISO currency per household initially; joint funding and expenses must not be double counted.
