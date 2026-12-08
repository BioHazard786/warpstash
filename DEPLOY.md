# Deploying Warpstash

One container does everything: the web app, the upload API, the Telegram bot and SQLite. You bring a reverse proxy (Caddy or Nginx) for HTTPS.

## The stack

| Service     | Bound to         | What it is                                             |
| ----------- | ---------------- | ------------------------------------------------------ |
| `warpstash` | `127.0.0.1:8080` | The app: web UI, uploads, downloads and the bot        |

Nothing binds a public port: a same-host proxy is the only way in. The container runs read-only with every capability dropped; all it writes goes to the `warpstash_data` volume. It has a healthcheck, so `docker ps` shows `healthy`.

## Prerequisites

1. A server with Docker and Docker Compose.
2. A domain pointing at it.
3. Caddy or Nginx on the host, serving 443.

## 1. Run it

```bash
mkdir warpstash && cd warpstash
curl -fsSL https://raw.githubusercontent.com/BioHazard786/warpstash/main/docker-compose.yml -o docker-compose.yml
curl -fsSL https://raw.githubusercontent.com/BioHazard786/warpstash/main/.env.example -o .env
# edit .env: WARPSTASH_BASE_URL=https://your.domain and WARPSTASH_TRUST_PROXY=true
docker compose up -d
docker compose ps          # "healthy"
```

Port 8080 taken? Set `WARPSTASH_PORT=8081` in `.env`: Compose publishes that host port and the container keeps listening on 8080 inside. Point your proxy at the host port.

To pin a release instead of `latest`, set `WARPSTASH_VERSION=v2.1.0` in `.env`.

To run your own changes, clone the repository and build the image under a local tag: `docker build -t ghcr.io/biohazard786/warpstash:dev . && WARPSTASH_VERSION=dev docker compose up -d`.

## 2. Hook up your proxy

### Caddy

```caddy
stash.example.com {
	request_body {
		max_size 1GB
	}
	reverse_proxy 127.0.0.1:8080 {
		header_up X-Real-IP {remote_host}
		flush_interval -1
	}
}
```

Two parts matter and must stay:

- `header_up X-Real-IP {remote_host}` overwrites whatever the client sent, so nobody can pick their own IP for the rate limiter.
- `max_size` must be at least `WARPSTASH_MAX_FILE_SIZE_MB`.

### Nginx

```nginx
server {
    listen 80;
    server_name stash.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl http2;
    server_name stash.example.com;

    ssl_certificate     /etc/letsencrypt/live/stash.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/stash.example.com/privkey.pem;

    client_max_body_size 1024M;    # or uploads fail with 413

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_request_buffering off;   # stream uploads instead of writing temp files
        proxy_buffering off;
    }
}
```

## 3. Settings

Set them in `.env`. The full list with comments is in [.env.example](.env.example).

| Variable                          | Default                | What it does                                                                                            |
| --------------------------------- | ---------------------- | ------------------------------------------------------------------------------------------------------- |
| `WARPSTASH_BASE_URL`              | `http://localhost:8080`| The public address, used in share links. **Set this.**                                                   |
| `WARPSTASH_TRUST_PROXY`           | `false`                | Trust `X-Real-IP` / `X-Forwarded-For`. `true` behind a proxy, and only then.                             |
| `WARPSTASH_PORT`                  | `8080`                 | Host port with Compose; listening port without Docker.                                                   |
| `WARPSTASH_AUTH_TOKEN`            | empty                  | If set, uploading needs this token. For your private clubhouse.                                          |
| `WARPSTASH_MAX_FILE_SIZE_MB`      | `1024`                 | The largest file. Raise the proxy's body limit with it.                                                  |
| `WARPSTASH_MAX_FILES`             | `10`                   | Files per upload.                                                                                        |
| `WARPSTASH_MAX_TOTAL_STORAGE_GB`  | `0`                    | Cap on everything stored. `0` = no cap.                                                                  |
| `WARPSTASH_DEFAULT_EXPIRY`        | `24h`                  | Used when the uploader doesn't pick.                                                                     |
| `WARPSTASH_ALLOWED_EXPIRIES`      | `1h,24h,7d,30d,burn`   | Preset buttons in the web UI and the bot. Other durations are accepted too, up to the maximum.           |
| `WARPSTASH_MAX_EXPIRY`            | `30d`                  | Longest lifetime (`90m`, `7d`, `2w`). `0` = unlimited.                                                   |
| `WARPSTASH_GC_INTERVAL`           | `60s`                  | How often expired files are swept.                                                                       |
| `WARPSTASH_RATE_LIMIT_RPS`, `_BURST` | `10`, `30`          | Per-IP request rate. Raise them when many people share one address.                                      |
| `WARPSTASH_LOG_LEVEL`, `_FORMAT`  | `info`, `text`         | `debug`/`info`/`warn`/`error`, and `text`/`json`.                                                        |

Limits are read at runtime (the web UI gets them from `/api/info`), so one image works with any limits. Run `docker compose up -d` again after editing `.env`.

## 4. Telegram bot (optional)

An MTProto bot built into the binary, so files up to 2 GB work (still capped by `WARPSTASH_MAX_FILE_SIZE_MB`).

1. Create a bot with [@BotFather](https://t.me/botfather) to get the bot token.
2. Get an app ID and hash at [my.telegram.org/apps](https://my.telegram.org/apps).
3. Add to `.env`, then `docker compose up -d`:
   ```
   WARPSTASH_TELEGRAM_BOT_TOKEN=123456:ABC-DEF...
   WARPSTASH_TELEGRAM_APP_ID=12345678
   WARPSTASH_TELEGRAM_APP_HASH=abcdef0123456789...
   WARPSTASH_TELEGRAM_ALLOWED_USERS=          # comma-separated user IDs; empty lets anyone upload
   ```

Send it a file and pick a lifetime from the buttons, or put one in the caption (`3d`, `90m`, `burn`) to skip them. `WARPSTASH_TELEGRAM_RATE_LIMIT_RPS` and `_BURST` limit each user.

## 5. Updating

```bash
docker compose pull && docker compose up -d
```

## Where the data is

The `warpstash_data` volume, mounted at `/data`: `warpstash.db` (SQLite) and `storage/`. Files are stored unencrypted, so treat backups accordingly.

## Without Docker

```bash
make build        # needs Bun and Go; the web app is embedded in the binary
./warpstash --port 8080 --base-url https://stash.example.com
```

## Troubleshooting

- **Links say `http://localhost:8080`**: `WARPSTASH_BASE_URL` isn't set.
- **`429` for everyone**: `WARPSTASH_TRUST_PROXY` is off behind a proxy, so every user looks like the proxy.
- **Big uploads fail with `413`**: the proxy's body limit is below `WARPSTASH_MAX_FILE_SIZE_MB`.
- **`connection refused` from a proxy on another host**: the port binds to `127.0.0.1` only. Change the `ports:` line in `docker-compose.yml` and firewall it so only the proxy can reach it.
- **Logs**: `docker compose logs warpstash`.
