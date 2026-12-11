# Token revocation

## Status

Implemented since `2.63.24`; hardening continued on `develop` and shipped in `2.64.1`. Sessions are still
self-contained JWTs, but each user now carries a server-managed `TokenEpoch`.
Every issued token includes the epoch at signing time; authentication rejects a
token whose epoch no longer matches the user record.

This provides **all-sessions revocation for a user**, not per-token revocation.
A leaked token stays valid until its epoch is bumped (password change, explicit
revoke, or user deletion), so combining it with a short
`--tokenExpirationTime` is still recommended.

## What happens

1. **Issuance** — `printToken` puts `epoch: <user.TokenEpoch>` in the JWT claims.
   Tokens signed before this feature have no epoch and are treated as epoch 0,
   so existing users and tokens keep working across the upgrade.
2. **Validation** — `withUser` loads the user on every authenticated request
   (as before) and returns `401` when `tk.Epoch != user.TokenEpoch`. A token for
   a deleted user is also rejected with `401` instead of `500`.
3. **Automatic bumps** — changing a user's password (single field or full
   update) increments `TokenEpoch`. Full updates from the settings UI preserve
   the current epoch when the password is unchanged. Clients cannot set
   `TokenEpoch` themselves; an update request naming that field is rejected.
4. **Explicit revocation** — `POST /api/users/{id}/revoke` increments the
   epoch. The caller must be the target user or an admin; under JSON auth the
   request body must include `{"current_password": "..."}`. A successful
   response is `200` and all previously issued tokens for that user immediately
   stop working.

## What is still not covered

- Individual token revocation (JTI deny-list) is not implemented; revoking is
  per user and affects every device/session at once.
- The refresh flow (`/api/renew`) re-signs the current user's epoch. A token
  with a stale epoch is rejected before it can be renewed.
- Proxy-auth sessions may still outlive the JWT expiration by design when a
  non-default `LogoutPage` is configured; the proxy must continue to assert
  the same identity. The epoch check still applies.

## Migration

The epoch itself needs no data rewrite: a user record with no `tokenEpoch`
decodes as `0`, and tokens minted without an epoch claim are treated as epoch
`0`, so they stay valid until their `exp`. After a password change or a revoke
call, older tokens stop working.

Databases created by upstream `v2.63.23` or by the `2.63.24` fork release use
the old `storm/v3` object layout and **cannot be opened** by `2.63.25` and later,
which use native bbolt buckets. See [Upgrading](upgrading.md) for the
fresh-database procedure; user records and their tokens are re-created from
scratch as part of that process.

## Alternatives considered

A global `revokedTokens` set keyed by JTI would allow per-token revocation, but
it grows without bound and needs TTL cleanup — disproportionate for a
single-instance file server. The per-user epoch covers the practical cases
(password change, logout-all, user removal) with one extra integer in the
database and no extra store read on the hot path.
