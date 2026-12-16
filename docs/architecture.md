# Architecture

Go/Chi modular monolith serving React static assets and REST API in one container. PostgreSQL via pgx, Goose migrations, sqlc configuration (generation not integrated).

## Authentication

The internal `users.id` is the stable application identity. Each account has a unique normalized username and email, an Argon2id password hash and a role (admin/member). The first admin is created through token-protected, serialized setup, after which only administrators may create accounts. Local login is always available.

An optional Google identity links issuer + subject to exactly one internal user. Linking is explicit and authenticated; verified email and allowlist checks apply, but emails never automatically assign identities. OIDC state, nonce, PKCE verifier and optional session binding are short-lived in PostgreSQL. Both login methods issue the same opaque database session.

## Budgeting domain

The budgeting API resolves the same authenticated user; household membership is the separate authorization boundary. Reads use a consistent transaction snapshot and writes serialize per household, check active membership, then scope all queries by household ID. Composite foreign keys ensure that accounts, categories, allocations, budgets, bill links and users cannot be referenced across households. The household owner can add and revoke or restore member access, and all active members share financial editing access.

The schema records accounts with ownership/opening cents, transactions (income/expense/transfer), monthly net-income plans and category budgets, recurring monthly bills and recorded bill payments, per-expense allocation snapshots and interpersonal settlements. Integer cents and largest-remainder allocation preserve monetary precision; transfers and settlements are not income or expense. The React workspace reads an explicit month snapshot, historical account balances and net settlement balances.

See [budgeting guide](budgeting.md) for accounting semantics, API contracts and boundaries. USD only in this release. Joint and personal accounts share the same access policy; the account owner is attribution, not a private data boundary.
