# CommonCents

Self-hosted household budgeting and income-based expense splitting.

**Development scaffold only. Do not enter real financial information yet.**

## Quick start

Requires Docker with Compose. Copy `.env.example` to `.env` and replace the example password with a random URL-safe password.

```sh
cp .env.example .env
docker compose up --build
```

Open http://localhost:8080. Health: /api/health; database readiness: /api/ready.

## Google login

Create a Google OAuth web client with callback http://localhost:8080/api/auth/callback. Set OIDC_CLIENT_ID, OIDC_CLIENT_SECRET, OIDC_REDIRECT_URL and comma-separated OIDC_ALLOWED_EMAILS in .env. Restart the app. No emails are allowed by default. For production use HTTPS and COOKIE_SECURE=true (default when unset). Never commit .env.

## Native development

Requires Go 1.25, Node 22 (22.12+), npm and Make. Start postgres with docker compose up -d postgres. Export the variables from .env into your shell (use shell-safe values). Run make migrate, then make dev-backend and make dev-frontend in separate terminals with the same environment. Open http://localhost:5173; Vite proxies API requests. For native Google login use http://localhost:5173/api/auth/callback as the registered redirect.

## Validation

Run make test and make docker-build. CI runs Go vet/tests, frontend tests/build and Docker build. Dependency lockfiles must be generated and reviewed before release. The initial scaffold has not been runtime validated.

## Roadmap

Household membership and authorization, income, accounts, categories, monthly budgets, expenses, recurring bills, deterministic income-based allocations and settlements. No bank integrations or telemetry by default.

See docs/architecture.md and SECURITY.md. MIT license.
