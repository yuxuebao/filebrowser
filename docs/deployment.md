## Docker Compose and the optional Redis cache

The repository ships a [`compose.yaml`](../compose.yaml) example that includes an optional Redis cache for user sessions. It requires a password supplied from the environment — there is deliberately no default:

```sh
cp .env.example .env
# edit .env and set FILEBROWSER_REDIS_PASSWORD to a long random value
docker compose up -d
```

Never commit your `.env` (it holds the cache credential). Both the File Browser cache URL and the Redis ACL are derived from `FILEBROWSER_REDIS_PASSWORD`, so a copied example can never start with a known password. If you don't need the cache, you can drop the `redis` service and the `FB_REDIS_CACHE_URL` line entirely.

## Reverse Proxy and TLS

Do not expose File Browser directly to the public internet. Terminate TLS at a reverse proxy and let the app listen on loopback only:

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
        # X-Forwarded-For for rate-limit / fail2ban logging. Appending would let
        # a client spoof its address via a crafted header.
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

## Local one-click deploy to the GCE VM

Deployment is driven from a local machine, not from GitHub Actions. Run
[`scripts/deploy-local.sh`](../scripts/deploy-local.sh) from anywhere:

```bash
bash scripts/deploy-local.sh            # deploy latest origin/develop
bash scripts/deploy-local.sh v2.63.24   # deploy a specific ref
```

Override the target with `GCP_PROJECT` / `GCP_ZONE` / `GCP_VM` environment
variables. The script uses `gcloud compute scp/ssh --tunnel-through-iap`, so
the VM needs no public SSH port and no long-lived GCP key on the machine.

**What it does, in order**

1. `git fetch`/`pull` the requested ref from `yuxuebao/filebrowser`.
2. Build the frontend (`pnpm install --frozen-lockfile` + `vite build`) and
   cross-compile a static `linux/amd64` binary with version/commit ldflags. It
   asserts `public/index.html` is embedded, so the SPA routes never 404.
3. Upload only the binary over IAP. The remote steps are piped to
   `sudo bash -s` over stdin, so **no deploy script is ever written to the VM**.
4. On the VM the piped script stops the old instances, migrates user files
   from the previous `files/` directory, installs the new binary into
   `/mnt/disks/data/filebrowser-app/{bin,files}`, creates a fresh bbolt
   database with a random admin password, installs a systemd unit bound to
   `127.0.0.1:8080`, points Caddy's `reverse_proxy` to `8080`, and performs
   health checks (`/health`, `/`, JS asset, login API). Any failed check
   restores the previous binary and Caddyfile. The login probe feeds the
   password through stdin and never writes a plaintext password/JWT file; the
   uploaded binary and legacy `/tmp` probe files are removed at the end.
5. Prints the public URL and the generated initial admin password.

**Data migration note**

The previous database was storm/v3 format; the new backend uses bbolt and
cannot read it. Per project policy the old database is left untouched as a
rollback point and a new one is created. User files are copied forward;
accounts and shares must be re-created. The generated password is stored in
`/mnt/disks/data/filebrowser-app/initial-password.txt` (mode 0600) and is
kept on subsequent runs so re-deploying does not lock you out.

**Rollback**

The remote script keeps `filebrowser.previous` next to the active binary and
a timestamped `Caddyfile.bak-localdeploy-*` backup. To roll back manually:
restore the previous binary, point `reverse_proxy` back to the old port, and
restart `filebrowser.service`.

**Removed configuration**

The former GitHub Actions auto-deploy (`.github/workflows/deploy-vm.yml`),
its `GCP_WIF_PROVIDER` / `GCP_DEPLOY_SA` repository variables, and the GCP
Workload Identity Pool / provider, deploy service account and IAM bindings
were removed. CI (`.github/workflows/ci.yaml`) and PR lint remain active.
