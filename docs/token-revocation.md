# Token revocation design notes

## Problem

Sessions are self-contained JWTs signed with the server key (`settings.Key`). There is no server-side session record, so a token cannot be invalidated on logout, password change, or user deletion. A leaked token remains valid until its `exp` claim. The same refresh flow can be replayed while the token is still valid.

The current partial mitigation in `http/auth.go` (`withUser`) compares `tk.IssuedAt` with `d.store.Users.LastUpdate(userID)` and asks the client to renew via the `X-Renew-Token` header when stale. This narrows the window after a password change but is not revocation: the old token still authenticates until expiry.

## Proposed design: per-user token epoch

Add a `TokenEpoch` integer to the user record (`users.User`), persisted by the existing bolt store.

1. **Token issuance** (`auth` token signing path): include the user's current epoch in the JWT claims:

   ```json
   { "sub": "<userID>", "iat": ..., "exp": ..., "epoch": 7 }
   ```

2. **Validation** (`http/auth.go` `withUser`, after parsing claims):

   ```go
   u, err := d.store.Users.Get(d, tk.User.ID)
   if err != nil || tk.Epoch != u.TokenEpoch {
       return http.StatusUnauthorized, nil
   }
   ```

3. **Bump on revocation events** — increment `TokenEpoch` whenever all existing tokens for a user must stop working:
   - password change / reset (`users.Update` password path)
   - user disable or deletion
   - explicit "log out all sessions" action (new API endpoint)

4. **Backward compatibility** — tokens without an `epoch` claim get epoch 0; existing users default to `TokenEpoch = 0`. Old tokens keep working until they expire, which is the same behavior as today and allows a rolling upgrade.

5. **Refresh flow** — the renewal path must re-read the user epoch before issuing a new token; a token with a stale epoch is rejected rather than renewed.

## Trade-offs

- Requires a schema addition to the bolt user store and a migration step on startup.
- One extra user-store read per authenticated request (the request already loads the user in `withUser`, so in practice this is free).
- Does not invalidate tokens already leaked to a third party until the epoch bump happens; combine with a short `--token-expiration-time` to limit the exposure window.

## Alternative considered

A global `revokedTokens` set keyed by JTI would allow per-token revocation, but it grows without bound and needs TTL cleanup — disproportionate for a single-instance file server. The per-user epoch is simpler and covers the practical cases (password change, logout-all, user removal).
