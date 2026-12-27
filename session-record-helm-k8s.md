# Session Record: Docker → Helm / Kubernetes (minikube)

| Item | Value |
| --- | --- |
| Date | 2026-12-27 |
| Project root | `/home/thomas/projects/golang/go-gold-trading` |
| Goal | Remove goldbot/dashboard from Docker, create Helm chart, deploy to minikube |
| Helm release | `gold-trading` |
| Namespace | `gold-trading` |
| Chart path | `charts/gold-trading` |
| Chart version | `0.1.0` (appVersion `2.0.0`) |
| Image | `go-gold-trading-v2:latest` |
| Dashboard URL | `http://192.168.49.2:30811` |
| Database | Host PostgreSQL `host.minikube.internal:5432`, database `gold_trading` |

> DB password is not recorded here. It remains in `.env` (`DB_PASSWORD`) and in the Kubernetes Secret `gold-trading-db` (managed by Helm).

## 1. Initial inspection

Checked project files, Docker config, app config, and cluster tooling:

```bash
ls -la
find . -maxdepth 3 -not -path './.git/*' -not -path './.git' | sort
cat docker-compose.yml Dockerfile .dockerignore .env.example go.mod .gitignore
cat cmd/dashboard/main.go cmd/goldbot/main.go internal/config/config.go
grep -n -i -E 'docker|helm|k8s|kubernetes|minikube|port|env' README.md
cat hints.md
```

Findings:

- `goldbot` and `dashboard` shared image `go-gold-trading-v2:latest`.
- `goldbot` uses `ENTRYPOINT ["/app/goldbot"]`; `dashboard` overrides entrypoint with `/app/dashboard`.
- `dashboard` listens on `WEB_PORT` (default `8011`) and exposes `/healthz`.
- Config is environment-driven: `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE`, `SCHEDULE`, `TIMEZONE`, `RUN_ON_START`, `WEB_PORT`.
- Running Docker containers at start:
  - `gold-trading-bot` (image `go-gold-trading-v2:latest`)
  - `gold-trading-dashboard` (image `go-gold-trading-v2:latest`, host port `8011`)
- Tooling available: `docker`, `kubectl`, `helm`, `minikube`.
- minikube cluster already running with 2 nodes: `minikube` (control-plane, `192.168.49.2`) and `minikube-m02` (`192.168.49.3`).
- No existing Helm releases.
- Host PostgreSQL container `postgres` running with database `gold_trading` and tables: `daily_analysis`, `job_runs`, `manual_flags`, `market_series`, `series_metadata`.

## 2. Network and connectivity check

Verified how pods in minikube reach the host PostgreSQL:

```bash
minikube ip
minikube kubectl -- get nodes -o wide
minikube ssh -- ip route
minikube ssh -- getent hosts host.minikube.internal
docker network inspect minikube --format '{{range .IPAM.Config}}{{.Gateway}} {{.Subnet}}{{end}}'
```

Result:

- `host.minikube.internal` resolves to `192.168.49.1` (docker bridge gateway).
- Host PostgreSQL listens on `0.0.0.0:5432`.
- Therefore pods use `DB_HOST=host.minikube.internal` instead of `host.docker.internal`.

## 3. Remove goldbot and dashboard from Docker

Removed the two running containers:

```bash
docker rm -f gold-trading-bot gold-trading-dashboard
```

Verified no containers named `gold-trading-*` remain. `docker-compose.yml` and `Dockerfile` were kept in the repository; only the running Docker containers were removed.

## 4. Build and load image into minikube

Rebuilt the application image from the Dockerfile and loaded it into minikube (both nodes use containerd):

```bash
docker build -t go-gold-trading-v2:latest .
minikube image load go-gold-trading-v2:latest
minikube image ls | grep go-gold-trading
```

Result:

```text
docker.io/library/go-gold-trading-v2:latest
```

## 5. Create Helm chart

Created chart directory:

```bash
mkdir -p charts/gold-trading/templates
```

Files created:

```text
charts/gold-trading/
├── Chart.yaml
├── values.yaml
└── templates/
    ├── _helpers.tpl
    ├── NOTES.txt
    ├── configmap.yaml
    ├── dashboard-deployment.yaml
    ├── dashboard-service.yaml
    ├── goldbot-deployment.yaml
    └── secret.yaml
```

### Chart components

- `Chart.yaml`: chart name `gold-trading`, version `0.1.0`, appVersion `2.0.0`.
- `values.yaml`:
  - image repository `go-gold-trading-v2`, tag `latest`, pullPolicy `IfNotPresent`
  - database host `host.minikube.internal`, port `5432`, user `postgres`, name `gold_trading`, sslmode `disable`
  - `database.password` or `database.existingSecret`
  - goldbot schedule `30 8 * * *`, timezone `Asia/Kuala_Lumpur`, runOnStart `true`
  - dashboard webPort `8011`, Service type `NodePort`, port `8011`, nodePort `30811`
- `configmap.yaml`: `gold-trading-config` with DB settings, schedule/timezone, and `WEB_PORT`.
- `secret.yaml`: creates `gold-trading-db` with `DB_PASSWORD` when `database.existingSecret` is not set.
- `goldbot-deployment.yaml`: single-replica Deployment, `Recreate` strategy, runs `/app/goldbot` via image entrypoint, loads ConfigMap and Secret via `envFrom`.
- `dashboard-deployment.yaml`: single-replica Deployment, `command: ["/app/dashboard"]`, container port `8011`, `/healthz` readiness and liveness probes, loads ConfigMap and Secret.
- `dashboard-service.yaml`: NodePort Service `gold-trading-dashboard`, port `8011` → targetPort `8011`, nodePort `30811`.
- `_helpers.tpl`: naming, labels, selector labels, DB secret name helper.
- `NOTES.txt`: post-install access instructions.

### Lint

```bash
helm lint charts/gold-trading --set database.password=test
```

Result: `1 chart(s) linted, 0 chart(s) failed`.

## 6. Deploy to minikube

Installed/upgraded the release using the password from `.env`:

```bash
set -a; source .env; set +a
helm upgrade --install gold-trading charts/gold-trading \
  --namespace gold-trading --create-namespace \
  --set-string database.password="$DB_PASSWORD"
```

Note: sourcing `.env` directly emits a harmless shell warning for the unquoted cron line (`SCHEDULE=30 8 * * *`). For future runs, extract only the password:

```bash
export DB_PASSWORD="$(grep '^DB_PASSWORD=' .env | cut -d= -f2-)"
helm upgrade --install gold-trading charts/gold-trading \
  --namespace gold-trading --create-namespace \
  --set-string database.password="$DB_PASSWORD"
```

Result:

```text
NAME: gold-trading
NAMESPACE: gold-trading
STATUS: deployed
REVISION: 1
CHART: gold-trading-0.1.0
APP VERSION: 2.0.0
```

## 7. Verification

### Pods

```bash
kubectl -n gold-trading get pods
```

Result:

```text
gold-trading-dashboard-69df894776-pxsjk   1/1   Running
gold-trading-goldbot-99f5b69c-vrmr9       1/1   Running
```

### Service

```bash
kubectl -n gold-trading get svc
```

Result:

```text
gold-trading-dashboard   NodePort   10.99.76.182   <none>   8011:30811/TCP
```

### Dashboard health and page

```bash
curl http://192.168.49.2:30811/healthz
curl -o /tmp/dash.html -w '%{http_code} %{size_download}\n' http://192.168.49.2:30811/
minikube service gold-trading-dashboard -n gold-trading --url
```

Results:

- `/healthz` → HTTP 200: `{"status":"ok","service":"gold-dashboard",...}`
- `/` → HTTP 200, page rendered successfully (contains 主要狀態 / 能源事件衝擊 / 策略二 A)
- `minikube service ... --url` → `http://192.168.49.2:30811`

### goldbot logs

```bash
kubectl -n gold-trading logs deploy/gold-trading-goldbot --tail=30
```

Results:

- Startup collection ran and fetched all series from Yahoo, FRED, and CFTC.
- Collection job completed in ~16s.
- Scheduler started with `schedule="30 8 * * *"`, `timezone="Asia/Kuala_Lumpur"`, next run `2026-12-28T08:30:00+08:00`.
- Latest analysis from the run: `latest_date=2026-12-24`, `data_status=stale`, `action=WAIT`, `primary_regime=POLICY_TIGHTENING`.

## 8. Final state

- Docker containers `gold-trading-bot` and `gold-trading-dashboard` are removed.
- Helm chart exists at `charts/gold-trading/`.
- Release `gold-trading` is deployed in namespace `gold-trading`.
- Both goldbot and dashboard pods are Running and Ready.
- Dashboard is reachable at `http://192.168.49.2:30811`.
- PostgreSQL data is sourced from the existing host server via `host.minikube.internal:5432`.

## 9. Ongoing operations

```bash
# Status
helm -n gold-trading list
kubectl -n gold-trading get all
kubectl -n gold-trading get pods

# Logs
kubectl -n gold-trading logs -f deploy/gold-trading-goldbot
kubectl -n gold-trading logs -f deploy/gold-trading-dashboard

# Dashboard URL
minikube service gold-trading-dashboard -n gold-trading --url

# Upgrade after changing values/chart
helm upgrade gold-trading charts/gold-trading -n gold-trading \
  --set-string database.password="$DB_PASSWORD"

# Uninstall
helm uninstall gold-trading -n gold-trading
```
