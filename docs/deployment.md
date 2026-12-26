## Docker Compose and the optional Redis cache

The repository ships a [`compose.yaml`](../compose.yaml) example that includes an optional Redis cache for user sessions. It requires a password supplied from the environment — there is deliberately no default:

Pin the image tag to the release you actually run (for example `yuxuebao/filebrowser:v2.64.4`); `latest` moves and cannot be verified. Only tagged `2.64.x` releases are supported.

```sh
cp .env.example .env
# edit .env and set FILEBROWSER_REDIS_PASSWORD to a long random value
docker compose up -d
```

Never commit your `.env` (it holds the cache credential). Both the File Browser cache URL and the Redis ACL are derived from `FILEBROWSER_REDIS_PASSWORD`, so a copied example can never start with a known password. If you don't need the cache, you can drop the `redis` service and the `FB_REDIS_CACHE_URL` line entirely.

The same URL backs the resumable upload tracker (`--redisCacheUrl`), so several replicas can share one upload. Cleanup of an abandoned upload is per replica and best effort: the replica that started the upload reclaims its partial file once the three-minute cache entry expires and Redis confirms no other replica is still writing, but a replica restarted in between leaves its staged file behind. Point uploads at a persistent directory only if you accept that residue, and give the replicas a shared clock.

### Online database snapshots

A running bbolt database cannot be copied safely with `cp`/`rsync`. Enable the
built-in online snapshotter to export consistent snapshots while the server is
running:

```sh
filebrowser --snapshotDir /srv/filebrowser/snapshots \
  --snapshotInterval 2m --snapshotKeep 30
```

Each snapshot is written through a bbolt read-only transaction to a temporary
file, `fsync`ed, atomically renamed to `filebrowser-<UTC timestamp>.db`, and
accompanied by a `.sha256` checksum. Old snapshots are pruned to the newest
`--snapshotKeep` files. In an active-passive pair, only the active node needs
to generate snapshots; the standby node can pull and verify them and restore
the latest snapshot into `filebrowser.db` while the service is stopped.

## Reverse Proxy and TLS

### Active-passive readiness gate (`/ready`)

For an active-passive pair behind a load balancer, point the load-balancer
health check at `GET /ready` instead of `GET /health`. `/health` stays an
unconditional liveness check; `/ready` returns `200` only when the node-local
role marker says `active`:

```sh
filebrowser --address 0.0.0.0 --port 8443 --roleFile /etc/filebrowser/role \
  --healthAddress 0.0.0.0 --healthPort 8081
```

If the main listener terminates TLS but the load balancer's health checker only
supports plain HTTP, enable the separate internal health listener with
`--healthAddress` / `--healthPort`. It exposes only `GET /health` and
`GET /ready` over HTTP and should be reachable only from the load balancer
network (for example via host firewall rules).

- Marker content `active` -> `200 {"status":"ready","role":"active"}`.
- Marker content `standby`, a missing/unreadable file, or any other value ->
  `503 {"status":"not_ready","role":"standby"}` (or `"role":"unknown"`).
- With `--roleFile` unset (default), `/ready` returns `200 {"status":"ready"}`.
- The marker is read per request, so changing it atomically (`write temp file +
  rename`) switches traffic without restarting filebrowser. Keep the marker
  node-local: it is runtime configuration and is not persisted in the database.
- Register both nodes in the load-balancer backend set and use an HTTPS/HTTP
  health check on `/ready`; the standby node is isolated automatically.



Do not expose File Browser directly to the public internet. For single-instance deployments, terminate TLS at a reverse proxy and let the app listen on loopback only. (The active-passive pattern in [active-passive-ha.md](active-passive-ha.md) is a controlled exception: filebrowser terminates TLS itself behind a load balancer, and host firewall rules restrict the listener to the load-balancer network.)

```sh
filebrowser config set --address 127.0.0.1 --port 8080
```

Pass both HTTP and WebSocket traffic through the proxy. WebSocket upgrades are only needed for the interactive shell / command runner (disabled by default); forwarding them unconditionally is harmless.

### nginx

```nginx
server {
    listen 443 ssl http2;
    server_name files.example.com;

    ssl_certificate     /etc/letsencrypt/live/files.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/files.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;

        proxy_http_version 1.1;
        proxy_set_header Host              $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        # Override, do not append: File Browser trusts the first public IP in
        # X-Forwarded-For for access logging / fail2ban matching. Appending would
        # let a client spoof its address via a crafted header.
        proxy_set_header X-Forwarded-For   $remote_addr;
        proxy_set_header X-Real-IP         $remote_addr;

        proxy_set_header Upgrade    $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
    }
}
```

### Caddy

Caddy obtains and renews certificates automatically:

```caddyfile
files.example.com {
    reverse_proxy 127.0.0.1:8080 {
        header_up X-Forwarded-For {remote_host}
        header_up X-Real-IP {remote_host}
    }
}
```

When the site is reachable by IP as well as by name during certificate issuance, set a `default_sni` in the global block so clients that send no SNI still complete the TLS handshake:

```caddyfile
{
    default_sni files.example.com
}
```

### Sub-path deployment (`baseURL`)

To serve the app under a sub-path instead of the domain root, set `baseURL` and proxy the raw prefix through:

```sh
filebrowser config set --baseURL /files
```

With nginx, use `proxy_pass http://127.0.0.1:8080;` **without** a trailing path — File Browser strips the configured prefix itself. Requests to `/files/...` then reach the app correctly.

### Header trust boundary

- **Proxy authentication** (`--auth.method=proxy`): File Browser blindly trusts the configured `--auth.header`. The proxy must strip any client-supplied copy of that header before setting its own, or an attacker can send it directly and gain the impersonated user's access. In nginx: `proxy_set_header X-My-Header "";` in a location that only your auth layer can repopulate.
- **`X-Forwarded-For` / `X-Real-IP`**: only trust values written by your own proxy. Override them as shown above rather than forwarding client-provided values; these headers feed brute-force detection and access logs.
- Keep the proxy on the same host or a trusted network so the loopback/upstream connection cannot be reached by other clients.

## Self-Registration (Signup)

File Browser allows you to enable user self-registration (signup). This can be enabled via **Settings → Global Settings**, or with `filebrowser config set --signup`. Self-registered users inherit the configured **user defaults**, including the scope.

> [!WARNING]
>
> By default, the user scope is the server's root, so a self-registered user could read,
> modify, and delete every file File Browser serves. To prevent this, either:
>
> a. Enable `createUserDir` so each user gets their own directory; or
> b. If users are meant to share files, set the default scope to something other than the root.

## Fail2ban

File Browser does not natively support protection against brute force attacks. Therefore, we suggest using something like [fail2ban](https://github.com/fail2ban/fail2ban), which takes care of that by tracking the logs of your File Browser instance. For more information on how fail2ban works, please refer to their [wiki](https://github.com/fail2ban/fail2ban/wiki).

### Filter Configuration

An example filter configuration targeted at matching File Browser's logs.

```ini
[INCLUDES]
before = common.conf

[Definition]
datepattern = `^%%Y\/%%m\/%%d %%H:%%M:%%S`
failregex   = `\/api\/login: 403 <HOST> *`
```

### Jail Configuration

An example jail configuration. You should fill it with the path of the logs of File Browser, as well as the port where it is running at.

```ini
[filebrowser]

enabled = true
port = [your_port]
filter = filebrowser
logpath = [your_log_path]
maxretry = 10
bantime = 10m
findtime = 10m
banaction = iptables-allports
banaction_allports = iptables-allports
```

