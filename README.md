# CommonCents

Self-hosted household budgeting and income-based expense splitting.

**Working budgeting MVP. Early development: keep backups and review the security and accounting limitations before using real financial records.**

## Quick start

Requires Docker with Compose. Copy `.env.example` to `.env` and replace the example database password with a random URL-safe password.

```sh
cp .env.example .env
docker compose up --build -d
docker compose logs app
```

Open http://localhost:8080. On the first run, enter the private setup token from the application logs (or set a random `SETUP_TOKEN` of at least 32 characters in `.env` before starting), choose a username, email and password, and create the first administrator. Setup closes automatically after this account is created. Local sign-in works with username or email, and Google is not required. An unconfigured setup token is regenerated on restart until setup completes; keep logs private. Remove any configured setup token after setup and restart.

After setup, administrators can create accounts in the Users section. There is no public registration. Members can sign in and change their own password; use a unique initial password and ask the member to change it. The first administrator can create other administrators if necessary.

Health: /api/health; database readiness: /api/ready. The example publishes the app only to loopback. For a reverse proxy, place the app on the proxy's private Docker network and use HTTPS with `COOKIE_SECURE=true` (the default when unset); don't publish the database publicly. No external services are needed to run local authentication after the images/dependencies are available.

## Using CommonCents

After signing in, create a household. Add your partner’s local account from **Settings → Users**, then add their exact username under **Household settings**. Add accounts, planned monthly income, budgets, and transactions. Dashboard, recurring bills, expense splitting, settlement tracking and reports use the saved PostgreSQL data.

See [the budgeting guide](docs/budgeting.md) for accounting conventions, CSV import format, income-based splitting, membership, settlement logic and MVP limitations. All active members of a household can see and edit its financial records; add only trusted members. Personal account ownership indicates who pays a split expense, not private visibility.

## Optional Google sign-in

Create a Google OAuth web client with callback `http://localhost:8080/api/auth/callback` for local development or the HTTPS callback for production. Set `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `OIDC_REDIRECT_URL` and comma-separated `OIDC_ALLOWED_EMAILS` in `.env`. Restart the app. Google sign-in is disabled when the three client configuration variables are blank; no Google emails are allowed unless explicitly listed.

1. Create a local account first.
2. Sign in locally and choose **Link Google account** in account security.
3. Select the Google account whose verified email matches the local user's email and is on the allowlist.
4. Future sign-ins may use Google or the local password.

The verified Google subject is linked to the internal user ID. An email match alone never creates or links an account. Google login and linking require internet access; local sign-in does not. Keep `.env` out of Git.

## Offline password reset

Run this from a trusted administrator shell on the Docker host (Bash):

```bash
read -r -s -p 'New password: ' password; echo
printf '%s\n' "$password" | docker compose exec -T app commoncents reset-password nate
unset password
```

Replace `nate` with the username or email. Use at least 12 characters. Passwords are provided via stdin rather than command arguments. The command updates the local password and revokes all existing sessions for that user, without changing their role or Google link. Hosting administrators with database access are trusted operators. For native development run `go run ./cmd/commoncents reset-password nate` from `backend/` with `DATABASE_URL` exported and pipe the password into stdin as above.

## Upgrading from the foundation

Back up PostgreSQL before upgrading. Goose automatically applies additive migration `00002_local_auth.sql`. The original sessions schema is retained and a nullable internal user ID is added; old Google-only session records cannot be used to authenticate. Create the first local admin and explicitly re-enroll previous Google users as local accounts and link them. This avoids granting an old identity an administrative role or silently matching by email. No existing application data is deleted by the migration. Expired sessions are subsequently pruned as part of normal operation. Do not roll back the migration without a backup; its down migration removes new local accounts and links.

For the budgeting MVP, migration `00003_budgeting.sql` adds household and financial tables without modifying existing accounts or sessions. Before upgrading an existing Compose deployment, back up PostgreSQL, pull the merged branch and run `docker compose up --build -d`. Do not run the down migration unless intentionally removing budgeting data.

## Native development

Requires Go 1.25, Node 22 (22.12+), npm and Make. Start PostgreSQL with `docker compose up -d postgres`. Export variables from `.env` into your shell (use shell-safe values). Run `make migrate`, then `make dev-backend` and `make dev-frontend` in separate terminals with the same environment. Open http://localhost:5173; Vite proxies API requests. For native Google login register `http://localhost:5173/api/auth/callback` as the redirect. The backend terminal prints the generated setup token.

## Validation

Run `make test` and `make docker-build`. CI runs Go vet, race-enabled tests (including an isolated PostgreSQL integration suite), frontend tests/build and Docker build. To run database-backed tests locally, point `TEST_DATABASE_URL` at a disposable PostgreSQL database with permission to create and drop test schemas and run `cd backend && go test -race ./...`.

## Roadmap

Future work: audit history, statement reconciliation and additional import formats, recurring-budget and income templates, private-account visibility, data export, refunds, external transfers, multi-currency support, improved mobile workflows, and optional bank integrations. No telemetry by default.

See docs/architecture.md and SECURITY.md. MIT license.
