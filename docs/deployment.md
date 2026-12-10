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

## GitHub Actions auto-deploy

`[deploy-vm.yml](../.github/workflows/deploy-vm.yml)` deploys a static `linux/amd64` build to a GCE VM through the Identity-Aware Proxy (IAP) tunnel. The VM needs no public SSH port, no Go toolchain and no long-lived GCP credential in GitHub: Actions authenticates with GitHub OIDC through GCP Workload Identity Federation (WIF).

**Triggers**

| Event | Effect |
| ----- | ------ |
| `release: published` (`v*`) | deploys the released tag |
| `workflow_dispatch` with `ref` | deploys any branch / tag / SHA, no release needed |

GitHub only registers workflows from the default branch (`master` here), and a `release` event resolves the workflow at the tag's commit. The workflow, `scripts/vm-deploy.sh` and `deploy/filebrowser-dev.service` are therefore mirrored on both `develop` and `master`; keep the three files byte-identical when changing them. Documentation updates land on `develop` and reach `master` with the next release.

The deploy job is skipped until the repository variables below are configured. `concurrency` prevents two deployments from overlapping; `id-token: write` is required for OIDC.

### One-time GCP setup

Run once with a user that can administer IAM on the project:

```bash
export PROJECT_ID=project-bd4896c9-df4f-4f16-bcd
export PROJECT_NUM=309750886884
export REPO=yuxuebao/filebrowser
export POOL=github-actions
export SA=fb-deploy

gcloud services enable iamcredentials.googleapis.com --project="$PROJECT_ID"

gcloud iam service-accounts create "$SA" \
  --display-name="FileBrowser GitHub deploy" --project="$PROJECT_ID"

gcloud iam workload-identity-pools create "$POOL" \
  --location=global --project="$PROJECT_ID" --display-name="GitHub Actions"

gcloud iam workload-identity-pools providers create-oidc github \
  --location=global --project="$PROJECT_ID" \
  --workload-identity-pool="$POOL" \
  --issuer-uri="https://token.actions.githubusercontent.com" \
  --attribute-mapping="google.subject=assertion.sub,attribute.repository=assertion.repository" \
  --attribute-condition="assertion.repository=='$REPO'"

gcloud iam service-accounts add-iam-policy-binding \
  "$SA@$PROJECT_ID.iam.gserviceaccount.com" \
  --role=roles/iam.workloadIdentityUser \
  --member="principalSet://iam.googleapis.com/projects/$PROJECT_NUM/locations/global/workloadIdentityPools/$POOL/attribute.repository/$REPO" \
  --project="$PROJECT_ID"

# IAP tunnel access, plus metadata update so gcloud can inject a short-lived SSH key.
gcloud projects add-iam-policy-binding "$PROJECT_ID" \
  --member="serviceAccount:$SA@$PROJECT_ID.iam.gserviceaccount.com" \
  --role=roles/iap.tunnelResourceAccessor
gcloud projects add-iam-policy-binding "$PROJECT_ID" \
  --member="serviceAccount:$SA@$PROJECT_ID.iam.gserviceaccount.com" \
  --role=roles/compute.instanceAdmin.v1

# gcloud compute scp/ssh injects an ephemeral SSH key into instance/project
# metadata through the default compute SA, which also needs act-as permission.
gcloud iam service-accounts add-iam-policy-binding \
  "$PROJECT_NUM-compute@developer.gserviceaccount.com" \
  --member="serviceAccount:$SA@$PROJECT_ID.iam.gserviceaccount.com" \
  --role=roles/iam.serviceAccountUser \
  --project="$PROJECT_ID"
```

`attribute-condition` scopes the pool to this repository only. Do not use `roles/owner` or a service-account JSON key — WIF already limits the credential to this repo and this SA. Without `roles/iam.serviceAccountUser` on the default compute SA, `gcloud compute scp` fails with *"The user does not have access to service account"* while updating SSH metadata.

### One-time VM setup

On the VM, create the deploy identity and give it passwordless sudo for the deployment steps. The old instance is left untouched as a rollback point:

```bash
sudo useradd -m -s /bin/bash fbdeploy
sudo usermod -aG google-sudoers fbdeploy
sudo install -d -o filebrowser -g filebrowser -m 0750 \
  /mnt/disks/data/fb-develop/bin /mnt/disks/data/fb-develop/files
sudo cp -a /mnt/disks/data/filebrowser/files/. /mnt/disks/data/fb-develop/files/
```

If the `filebrowser` user does not exist yet, create it first with `sudo useradd -r -s /usr/sbin/nologin filebrowser` and chown the two directories.

### Repository variables

```bash
gh variable set GCP_WIF_PROVIDER -R yuxuebao/filebrowser \
  --body "projects/309750886884/locations/global/workloadIdentityPools/github-actions/providers/github"
gh variable set GCP_DEPLOY_SA -R yuxuebao/filebrowser \
  --body "fb-deploy@project-bd4896c9-df4f-4f16-bcd.iam.gserviceaccount.com"
```

No new secret is needed — the OIDC token is short-lived and issued by Actions. Adjust `GCP_PROJECT`, `GCP_ZONE`, `VM_NAME`, `VM_USER` and `REMOTE_DIR` in the workflow if your VM differs.

### Deploy flow and rollback

1. Resolve the ref, build the frontend (`pnpm install --frozen-lockfile && pnpm run build` in `frontend/`), then cross-compile `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build`, verify the ELF artifact and assert that `public/index.html` is embedded (`grep -aq`). The frontend step is mandatory: `frontend/assets.go` embeds `dist/*`, so building only the backend produces a binary whose non-API routes all return 404.
2. Authenticate to GCP via WIF; `gcloud compute scp` uploads the binary, `scripts/vm-deploy.sh` and `deploy/filebrowser-dev.service` over IAP.
3. The remote script keeps the running binary as `filebrowser.previous`, atomically moves the new one into place, installs the systemd unit if absent, restarts the service and polls `http://127.0.0.1:8081/health` for up to 30 s.
4. On any failure (including a failed health check) the previous binary is restored and the service restarted. On success the deployed version is printed to the job log.

The unit binds to `127.0.0.1:8081`, so the new instance runs side by side with the old one on `8080`. Switch the reverse proxy from `8080` to `8081` only after you have verified the new instance; to roll back, point the proxy back to `8080` and start the original `filebrowser.service`. The old database (storm format) and files are never touched by this workflow.
