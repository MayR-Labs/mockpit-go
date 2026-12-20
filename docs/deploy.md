# Deploying mockpit

mockpit runs on your machine by default. To give a team, a QA environment or
a demo a shared mock, run it on a server. It is one Go binary with no
runtime, so it fits best on a **VPS or in a container** (any Linux host,
Docker, Kubernetes, Fly.io, Railway, Render…). Shared hosting that only runs
PHP or Node apps usually can't keep a long-running binary alive or open a
port, so it isn't a good fit.

## Checklist

1. **Team sign-in.** Set `server.console.auth: password` so the console uses
   accounts and answers other machines. The first run prints a setup link.
2. **Lock the config.** Run with `--read-only`, so nobody edits the mock
   from the console in production. Change it in git and redeploy.
3. **Database.** SQLite in `.mockpit/` is fine for one instance. For
   several, or to keep data elsewhere, use `--db` with MySQL, PostgreSQL or
   MongoDB (`mockpit-full` builds).
4. **History size.** `--auto-prune 14` deletes entries older than 14 days.
5. **HTTPS.** `--tls-domain mock.example.com` (below), or a reverse proxy.
6. **Docs.** `server.docs.access`: `public`, `team`, `password` or `off`.
7. **Monitoring.** `/__health` for health checks, `/__metrics` for
   Prometheus (protect it with `server.metrics.token`).

```yaml
# mockpit.yaml
server:
  host: 0.0.0.0
  port: 8080
  console: { auth: password }
  docs: { access: team, title: Shop API }
  history: { pruneDays: 14 }
```

## One file: `mockpit compile`

```bash
mockpit compile --target linux/amd64 --port 8080 --host 0.0.0.0 -o shop-mock
scp shop-mock server:/opt/shop-mock/
```

The executable serves the bundled mock read-only. See
[commands.md](commands.md#mockpit-compile-file).

## systemd

```ini
# /etc/systemd/system/mockpit.service
[Unit]
Description=mockpit
After=network-online.target

[Service]
WorkingDirectory=/opt/shop-mock
ExecStart=/opt/shop-mock/shop-mock --auto-prune 14
Environment=MOCKPIT_DATABASE_URL=postgres://mockpit:secret@localhost/mockpit
Restart=on-failure
User=mockpit
AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
```

`CAP_NET_BIND_SERVICE` is only needed to listen on ports 80 and 443
without root (for `--tls-domain`).

## Docker

```dockerfile
FROM alpine:3
ADD https://github.com/MayR-Labs/mockpit-go/releases/latest/download/mockpit-linux-amd64 /usr/local/bin/mockpit
RUN chmod +x /usr/local/bin/mockpit
WORKDIR /mock
COPY mockpit.yaml .
COPY .mockpit/data .mockpit/data
EXPOSE 8080
HEALTHCHECK CMD wget -qO- http://127.0.0.1:8080/__health || exit 1
CMD ["mockpit", "run", "--read-only", "--host", "0.0.0.0", "--port", "8080", "--auto-prune", "14"]
```

Mount a volume on `/mock/.mockpit` to keep history and accounts across
restarts, or set `MOCKPIT_DATABASE_URL`.

## HTTPS

With a domain pointing at the server, mockpit gets and renews certificates
from Let's Encrypt itself (you accept Let's Encrypt's terms by turning it on):

```bash
mockpit run --tls-domain mock.example.com --tls-email you@example.com
```

or in the config:

```yaml
server:
  tls:
    domains: [mock.example.com]
    email: you@example.com
```

It listens on 443 (unless `server.port` is set) on every interface, and on
port 80 to redirect to HTTPS and answer HTTP challenges. Certificates are
cached in `.mockpit/certs`. With your own certificate, use `--tls-cert` and
`--tls-key` (or `tls.cert` and `tls.key`).

Behind nginx, Caddy or a cloud load balancer, leave TLS to them and proxy
to mockpit's port.

## Databases

| Database | `--db` / `MOCKPIT_DATABASE_URL` |
| :-- | :-- |
| SQLite (default) | `.mockpit/db.sqlite`, or any path (`sqlite:/var/lib/mockpit/db.sqlite`) |
| MySQL 8 / MariaDB | `mysql://user:pass@host:3306/mockpit` |
| PostgreSQL | `postgres://user:pass@host:5432/mockpit?sslmode=disable` |
| MongoDB | `mongodb://user:pass@host:27017/mockpit` (needs a `mockpit-full` release, or `go build -tags mongo`) |

mockpit creates its tables (`requests`, `users`, `sessions`, `settings`) on
first use. The database holds the request history, console accounts and
sessions, and the docs password; the mock itself always comes from the
config file.
