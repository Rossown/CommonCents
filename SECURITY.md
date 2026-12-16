# Security

This is an early development project, not ready for real financial data. Report vulnerabilities privately using GitHub private vulnerability reporting if enabled; otherwise contact the maintainer privately. Never post credentials or financial records in issues.

## Authentication boundaries

- Local passwords are salted and hashed with Argon2id (19 MiB, 2 iterations, 1 lane), following the OWASP Password Storage Cheat Sheet: https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html. Passwords are never logged or returned by the API.
- A one-time first-run token and transaction-level locking protect admin setup. Keep the token and application logs private. There is no default administrator password or public registration.
- Local and Google sign-in use opaque 256-bit session tokens; only their SHA-256 hashes are stored in PostgreSQL. Sessions expire after 24 hours and are revoked on logout/password reset or change. Cookies are HttpOnly, SameSite=Lax, and Secure with the __Host- prefix in production.
- All browser POST endpoints require a custom CSRF header; cross-site Fetch Metadata is rejected and CORS is not enabled. Do not configure a proxy to grant arbitrary cross-origin access. Google callbacks use one-time database-backed state, PKCE, nonce, issuer/audience checks and verified allowlisted email. Linking requires a live matching local session and does not occur automatically.
- A bounded, process-local limiter applies to authentication and password work, with global, TCP-peer and identifier buckets plus a two-worker cap on password hashing. It resets on restart, is not distributed, and uses the connection peer rather than trusting forwarded addresses. Behind a reverse proxy clients share a peer limit. Deploy a single replica and add appropriate edge throttling before wider exposure.
- Offline password reset requires host/operator access, and invalidates previous sessions. Google links are preserved. User creation is admin-only; household-level authorization, account disable/delete, MFA and automated security review are not yet implemented.

Production requires HTTPS, secure cookies, an explicit OIDC email allowlist if enabled, dedicated database credentials, and protected backups. The local example uses insecure cookies only for loopback HTTP development.
