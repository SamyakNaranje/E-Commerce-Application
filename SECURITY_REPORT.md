# Beauty Hub security review — 17 December 2026

This review covers the Go application, MySQL configuration, authentication, authorization, checkout, guest tracking, handover, payment verification and dependencies. It combines source inspection, an isolated MySQL test database and a source-based Go vulnerability scan. Internet-facing penetration testing, infrastructure assessment and production certification remain outside this review.

## Findings and corrections

| Finding | Risk | Current protection |
|---|---|---|
| Application used the MySQL root account | High | A dedicated local account has privileges scoped to the shop schema. System-account access was verified to be denied. |
| Unverified UPI references could reserve another customer's reference | High | Only verified payment settlement can reserve a reference. Old unverified reservations can be replaced. |
| Distributed guessing of login credentials | High | Database-backed 15-attempt, 15-minute limits per identifier supplement existing IP limits. |
| Guest checkout and tracking SMS abuse | High | Database-backed limits of 5 new orders per mobile per hour and 5 tracking SMS requests per mobile per 15 minutes. Existing order-specific limits and idempotency remain in use. |
| Repeated attempts to guess a four-digit delivery OTP | High | Failed attempts are cumulative, with increasing cooldowns after each five failures, capped at one hour. |
| Old password-reset codes survived password or login-phone changes | Medium | Outstanding reset records are invalidated transactionally on either change. |
| Vulnerable indirect Go dependency (GO-2026-4503) | Medium | Updated filippo.io/edwards25519 to v1.1.1. The subsequent govulncheck scan reported no vulnerabilities. |

## Existing controls checked

- Password hashing with bcrypt, revocable login sessions, role-specific endpoints and order ownership checks.
- Signed payment events, verified settlement records and guarded order and payment state transitions.
- Parameter-bound database queries and allowlisted sorting.
- Secure production configuration, trusted proxy handling, origin checks, request limits and browser security headers.

## Verification results

- Go build and go vet passed.
- All Go test packages passed on a dedicated MySQL 8.0 test server, including guest tracking, delivery handover, role restrictions, payment reference reuse and shared throttles.
- govulncheck found no known vulnerabilities in the final Go dependency set.
- The shared-database SMS test was scoped to its own orders to avoid counting unrelated test messages.

## Before public deployment

- Direct HTTPS is running on the LAN address at port 4200 with the updated binary and restricted database configuration. TLS 1.3 and certificate-chain validation passed, and plaintext HTTP on the LAN address was rejected. A previous loopback HTTP process remains to be stopped.
- Local HTTPS uses a dedicated development CA, TLS 1.2 or newer and secure cookies. Windows denied automated installation of the CA into the current user trust store. Trust the public CA on each development device before use. Configure a publicly trusted production HTTPS origin and a private backend listener before public launch.
- Rotate the SMS gateway credentials that were previously shared and audit production secrets.
- Admin login remains password-only and the requested 6–15-character password format remains in effect. Use unique 15-character admin passwords. MFA and a higher password minimum would reduce account-takeover risk.
- Registration and login-phone changes do not prove phone ownership. Add a verified identity workflow if required before public launch.
- Configure a trusted UPI provider and webhook secret if automatic payment verification is required.
- Perform an independent penetration test and deployment configuration review before public release.
