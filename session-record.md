# 本次 Session 操作紀錄與正確路徑

| 項目 | 內容 |
| --- | --- |
| 記錄日期 | 2026-12-24 |
| 記錄時間 | 2026-12-24 20:26（Asia/Kuala_Lumpur） |
| 專案根目錄 | `/home/thomas/projects/golang/go-gold-trading` |
| 目前狀態 | v2 collector 與 dashboard 兩個容器都在運行 |
| 最新分析日 | 2026-12-23 |
| Dashboard | `http://127.0.0.1:8011/` |
| 資料庫 | PostgreSQL `127.0.0.1:5432` / database `gold_trading` |
| 每日排程 | `30 8 * * *`（Asia/Kuala_Lumpur），下次 2026-12-25 08:30 |

> 本文件記錄本次 session 的操作、正確路徑、目前設定與驗證結果。  
> **密碼不寫入本文件**；資料庫密碼保存在 `.env` 的 `DB_PASSWORD`，請勿把 `.env` 提交到版本控制。

## 1. 最終正確狀態

- 專案根目錄：`/home/thomas/projects/golang/go-gold-trading`
- Collector 容器：`gold-trading-bot`
- Dashboard 容器：`gold-trading-dashboard`
- 映像：`go-gold-trading-v2:latest`
- Collector 進入點：`/app/goldbot`
- Dashboard 進入點：`/app/dashboard`
- Dashboard host port：`8011`
- Dashboard URL：`http://127.0.0.1:8011/`（或 `http://localhost:8011/`）
- Health check：`http://127.0.0.1:8011/healthz`
- 資料庫：database `gold_trading`，table 前綴無 schema，全部在 `public`
- 目前最新分析：
  - `analysis_date = 2026-12-23`
  - `data_status = ok`
  - `primary_regime = ENERGY_EVENT_SHOCK`
  - `action = S2_A_REDUCE`
  - `s1_score = 0`
  - `s2_branch = A`
  - `s3_phase = NONE`
- 目前資料庫統計：
  - `market_series`：21,017 筆
  - `daily_analysis`：697 筆（2024-03-19 至 2026-12-23）
  - 序列數：19
  - `manual_flags`：0 筆
  - `series_metadata`：19 筆
  - 最新 `job_runs`：id 8，狀態 `success`

## 2. 正確路徑總表

### 2.1 專案根目錄與完整檔案樹

專案根目錄：

```text
/home/thomas/projects/golang/go-gold-trading
```

目前專案檔案（排除 `.git`、`.cache`）：

```text
/home/thomas/projects/golang/go-gold-trading
├── cmd/
│   ├── dashboard/main.go
│   └── goldbot/main.go
├── internal/
│   ├── analyze/analyze.go
│   ├── collector/collector.go
│   ├── config/config.go
│   ├── model/model.go
│   ├── provider/
│   │   ├── cftc.go
│   │   ├── fetch.go
│   │   ├── fred.go
│   │   ├── http.go
│   │   ├── specs.go
│   │   └── yahoo.go
│   ├── store/store.go
│   └── web/
│       ├── chart.go
│       ├── server.go
│       ├── view.go
│       ├── static/style.css
│       └── templates/dashboard.html
├── .dockerignore
├── .env
├── .env.example
├── .gitignore
├── Dockerfile
├── docker-compose.yml
├── go.mod
├── go.sum
├── hints.md
├── README.md
├── skills.md
├── skills-v2.md
├── skills-improvement-report.md
└── session-record.md
```

> 上面樹狀圖第一行請以實際根目錄為準：`/home/thomas/projects/golang/go-gold-trading`。  
> 以下路徑均為完整絕對路徑。

### 2.2 主要檔案絕對路徑

| 用途 | 正確絕對路徑 |
| --- | --- |
| 專案根目錄 | `/home/thomas/projects/golang/go-gold-trading` |
| Collector 入口 | `/home/thomas/projects/golang/go-gold-trading/cmd/goldbot/main.go` |
| Dashboard 入口 | `/home/thomas/projects/golang/go-gold-trading/cmd/dashboard/main.go` |
| v2 分析邏輯 | `/home/thomas/projects/golang/go-gold-trading/internal/analyze/analyze.go` |
| 每日收集流程 | `/home/thomas/projects/golang/go-gold-trading/internal/collector/collector.go` |
| 設定讀取 | `/home/thomas/projects/golang/go-gold-trading/internal/config/config.go` |
| 資料模型 | `/home/thomas/projects/golang/go-gold-trading/internal/model/model.go` |
| 資料庫存取 | `/home/thomas/projects/golang/go-gold-trading/internal/store/store.go` |
| 資料來源規格 | `/home/thomas/projects/golang/go-gold-trading/internal/provider/specs.go` |
| Yahoo 抓取 | `/home/thomas/projects/golang/go-gold-trading/internal/provider/yahoo.go` |
| FRED 抓取 | `/home/thomas/projects/golang/go-gold-trading/internal/provider/fred.go` |
| CFTC COT 抓取 | `/home/thomas/projects/golang/go-gold-trading/internal/provider/cftc.go` |
| HTTP 重試工具 | `/home/thomas/projects/golang/go-gold-trading/internal/provider/http.go` |
| 全部資料抓取協調 | `/home/thomas/projects/golang/go-gold-trading/internal/provider/fetch.go` |
| Dashboard HTTP server | `/home/thomas/projects/golang/go-gold-trading/internal/web/server.go` |
| Dashboard 資料準備 | `/home/thomas/projects/golang/go-gold-trading/internal/web/view.go` |
| Dashboard SVG 圖表 | `/home/thomas/projects/golang/go-gold-trading/internal/web/chart.go` |
| Dashboard HTML 模板 | `/home/thomas/projects/golang/go-gold-trading/internal/web/templates/dashboard.html` |
| Dashboard CSS | `/home/thomas/projects/golang/go-gold-trading/internal/web/static/style.css` |
| Dockerfile | `/home/thomas/projects/golang/go-gold-trading/Dockerfile` |
| Docker Compose | `/home/thomas/projects/golang/go-gold-trading/docker-compose.yml` |
| 環境變數檔 | `/home/thomas/projects/golang/go-gold-trading/.env` |
| 環境變數範例 | `/home/thomas/projects/golang/go-gold-trading/.env.example` |
| Go module | `/home/thomas/projects/golang/go-gold-trading/go.mod` |
| Go sum | `/home/thomas/projects/golang/go-gold-trading/go.sum` |
| 專案說明 | `/home/thomas/projects/golang/go-gold-trading/README.md` |
| v1 技能文件 | `/home/thomas/projects/golang/go-gold-trading/skills.md` |
| v2 技能文件 | `/home/thomas/projects/golang/go-gold-trading/skills-v2.md` |
| v2 改進報告 | `/home/thomas/projects/golang/go-gold-trading/skills-improvement-report.md` |
| 中文儀表板說明 | `/home/thomas/projects/golang/go-gold-trading/hints.md` |
| 本操作紀錄 | `/home/thomas/projects/golang/go-gold-trading/session-record.md` |
| 儀表板驗證截圖 | `/home/thomas/projects/golang/go-gold-trading/.cache/dashboard-final.png` |

### 2.3 容器內路徑

| 用途 | 容器內路徑 |
| --- | --- |
| Collector binary | `/app/goldbot` |
| Dashboard binary | `/app/dashboard` |
| 容器內 working directory | `/app` |

### 2.4 PostgreSQL 相關路徑

| 項目 | 路徑／值 |
| --- | --- |
| PostgreSQL container 名稱 | `postgres` |
| Host port | `5432` |
| 容器 network | `postgresql_default` |
| 資料庫 name | `gold_trading` |
| PostgreSQL data bind mount（host） | `/home/thomas/projects/servers/postgresql/data` |
| PostgreSQL data path（container） | `/var/lib/postgresql` |
| App container 的 DB host | `host.docker.internal` |
| 本機執行時的 DB host | `127.0.0.1` |
| DB user | `postgres` |
| DB password | 見 `.env` 的 `DB_PASSWORD`（本文件不重複） |

### 2.5 已清除／不再使用的路徑

| 項目 | 說明 |
| --- | --- |
| 舊 v1 Go 程式 | 已在本次 session 清除，現在不是獨立保留的舊目錄；可從 git commit `ba55c91` 找回舊版本 |
| 舊 v1 image | `go-gold-trading:latest` 已移除 |
| 舊 v1 資料庫內容 | `gold_trading` 已 DROP 並重新 CREATE；舊 v1 資料表與資料已清除 |
| 暫存 Go build cache | `.cache/go-mod`、`.cache/go-build`、`.cache/gopath` 已清除 |
| 暫存 Docker CLI config | `.cache/docker` 已清除；正常環境不需要 |
| 本地 binary | `bin/` 已清除 |
| 驗證截圖 | `.cache/dashboard-final.png` 保留作本次驗證紀錄 |

> 舊 v1 的初版 commits：`ba55c91 first commit`。  
> v2 collector + dashboard 的 commit：`c3b3036 v2 skills`。  
> 中文儀表板說明的 commit：`96d481c update hints`。

## 3. 服務與容器

| 項目 | Collector | Dashboard |
| --- | --- | --- |
| Container | `gold-trading-bot` | `gold-trading-dashboard` |
| Image | `go-gold-trading-v2:latest` | `go-gold-trading-v2:latest` |
| Entrypoint | `/app/goldbot` | `/app/dashboard` |
| Host port | 無 | `0.0.0.0:8011->8011/tcp` |
| 用途 | 每日抓取、計算 v2 flags、寫入資料庫 | 唯讀顯示 `daily_analysis` |
| 排程 | 每天 08:30 KL，啟動時也會跑一次 | 常駐 HTTP server |

Dashboard routes：

| Route | 用途 |
| --- | --- |
| `/` | 首頁，預設近 180 天 |
| `/?days=90` | 近 90 天（日曆日） |
| `/?days=180` | 近 180 天（日曆日） |
| `/?days=365` | 近 365 天（日曆日） |
| `/?days=730` | 近 2 年（日曆日） |
| `/healthz` | Health check，JSON |
| `/static/style.css` | 內嵌 CSS |

Dashboard 讀取 `daily_analysis` 的 `metrics` 來畫圖表，只讀取、不寫入、不執行交易。收集器完成每日 job 後，重新整理 Dashboard 即可看到新資料，Dashboard 不需要重啟。

## 4. 資料庫

### 4.1 Tables

| Table | 用途 |
| --- | --- |
| `market_series` | 原始資料：`series_code`, `trade_date`, `value`, `source`, `ingested_at` |
| `series_metadata` | 19 個序列的來源、單位、層級、優先級（P0/P1） |
| `manual_flags` | 人工旗標（日期 + flag + value + note） |
| `daily_analysis` | 每日 v2 分析：regime、action、S1/S2/S3、flags、vetoes、metrics、plan 等 |
| `job_runs` | 每次 collector 執行紀錄：status、點數、分析筆數、錯誤訊息 |

### 4.2 目前資料狀態（2026-12-24 20:26 查詢）

```text
market_series : 21,017 points
daily_analysis: 697 rows（2024-03-19 ~ 2026-12-23）
series        : 19
manual_flags  : 0
job_runs      : 8 runs，最新 status=success
```

最新分析：

```text
analysis_date  = 2026-12-23
primary_regime = ENERGY_EVENT_SHOCK
action         = S2_A_REDUCE
data_status    = ok
s1_score       = 0
s2_branch      = A
s3_phase       = NONE
```

## 5. 每日排程與設定

`.env` 中本次設定的關鍵值：

| Key | 值 | 說明 |
| --- | --- | --- |
| `DB_HOST` | `host.docker.internal` | 容器連到 host PostgreSQL |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_USER` | `postgres` | DB user |
| `DB_PASSWORD` | 見 `.env`（不在此重複） | DB password |
| `DB_NAME` | `gold_trading` | database 名稱 |
| `DB_SSLMODE` | `disable` | libpq sslmode |
| `SCHEDULE` | `30 8 * * *` | 每天 08:30 |
| `TIMEZONE` | `Asia/Kuala_Lumpur` | 排程時區 |
| `RUN_ON_START` | `true` | 容器啟動時先跑一次 |
| `WEB_PORT` | `8011` | Dashboard port |

下次 collector 執行時間（記錄當下）：

```text
2026-12-25 08:30:00 +08:00
```

## 6. 本次 Session 操作時間線

1. 讀取 `/home/thomas/projects/golang/go-gold-trading/skills.md`。
2. 建立 v1 Go collector、PostgreSQL database `gold_trading` 與 Docker container；後續已被 v2 取代。
3. 依 `skills.md` 撰寫改進報告：
   `/home/thomas/projects/golang/go-gold-trading/skills-improvement-report.md`。
4. 建立 v2 技能文件：
   `/home/thomas/projects/golang/go-gold-trading/skills-v2.md`。
5. 清除舊 v1 Go 程式、舊 image、舊 DB 資料，重建 `gold_trading` database。
6. 依 `skills-v2.md` 重寫 Go collector：
   - 19 個序列（P0/P1）
   - v2 regime flags 與策略 S1/S2/S3
   - `daily_analysis`、`manual_flags`、`job_runs`
   - Docker collector container
7. 建立 Go Dashboard：
   - `cmd/dashboard`
   - `internal/web`（HTML template、CSS、SVG charts）
   - Docker service `dashboard`，host port `8011`
8. 驗證：
   - Go build / vet
   - Collector 抓取與寫入
   - PostgreSQL queries
   - 每分鐘 cron 測試
   - manual flag `DRAWDOWN_LIMIT` 測試（插入後 action 變成 `REDUCE`，之後已刪除）
   - Dashboard HTTP 200、4 個圖表、3 張策略卡、20 筆最近分析
   - Headless Chrome 截圖：`.cache/dashboard-final.png`
9. Dashboard 中文說明文件已存在於：
   `/home/thomas/projects/golang/go-gold-trading/hints.md`（本 session 的解讀內容以該檔為準）。
10. 建立本操作紀錄：
    `/home/thomas/projects/golang/go-gold-trading/session-record.md`。

## 7. 常用正確指令

### 7.1 專案操作

```bash
cd /home/thomas/projects/golang/go-gold-trading

# 建置並啟動 collector + dashboard
docker compose up -d --build

# 查看容器
docker compose ps

# 查看 logs
docker compose logs -f --tail=100 goldbot
docker compose logs -f --tail=100 dashboard

# 手動跑一次 collector
docker compose run --rm goldbot -once

# 只重啟 dashboard
docker compose restart dashboard
```

### 7.2 Dashboard

```bash
# 健康檢查
curl -s http://127.0.0.1:8011/healthz

# 首頁
curl -s -o /dev/null -w 'http=%{http_code}\n' http://127.0.0.1:8011/

# 開啟（本機瀏覽器）
http://127.0.0.1:8011/
```

### 7.3 資料庫查詢

```bash
docker exec -i postgres psql -U postgres -d gold_trading -P pager=off -c "
SELECT analysis_date, data_status, primary_regime, action,
       s1_eligible, s1_score, s2_branch, s3_phase
FROM daily_analysis ORDER BY analysis_date DESC LIMIT 10;"

docker exec -i postgres psql -U postgres -d gold_trading -P pager=off -c "
SELECT id, status, series_points, analysis_rows, latest_analysis_date, message
FROM job_runs ORDER BY id DESC LIMIT 5;"
```

### 7.4 本機開發執行（不使用 Docker 時）

```bash
cd /home/thomas/projects/golang/go-gold-trading

export DB_HOST=127.0.0.1
export DB_PASSWORD=<請填入 .env 的 DB_PASSWORD>
export WEB_PORT=8011

go run ./cmd/goldbot -once      # 只跑一次 collector
go run ./cmd/goldbot            # collector scheduler loop
go run ./cmd/dashboard          # dashboard on :8011
```

> 若 Docker dashboard 已佔用 8011，本機執行 dashboard 時請改用不同 `WEB_PORT`，或先停掉容器。

## 8. 資料來源與序列

目前共 19 個序列：

- Yahoo Finance：`GOLD`（GC=F 收盤）、`GOLD_HIGH`、`GOLD_LOW`、`GLD`、`SILVER`（SI=F）、`SPX`（^GSPC）
- FRED：`DGS2`、`DGS10`、`DFII10`、`T10YIE`、`DFF`、`DTWEXBGS`、`WTI`（DCOILWTICO）、`VIXCLS`、`BAMLH0A0HYM2`、`THREEFYTP10`、`M2SL`
- CFTC：`COT_NET`、`COT_OI`（Gold disaggregated futures-only COT）

詳細資料定義、P0/P1 分類與 v2 規則請見：

- `/home/thomas/projects/golang/go-gold-trading/README.md`
- `/home/thomas/projects/golang/go-gold-trading/skills-v2.md`

## 9. 已知限制與待辦

- v2 門檻與參數是初始值，**尚未完成歷史回測校準**；Dashboard 顯示的是規則推導結果，不是投資建議。
- Dashboard 只讀取 `daily_analysis`；不執行交易，也不在頁面重新整理時重新計算。新分析需等每日 collector 或手動 `-once` 執行後更新。
- 尚未接上完整 P1 資料：
  - WGC 全球黃金 ETF 持倉／流量（目前以 GLD 價格代理）
  - WGC／IMF 央行購金
  - 上海金溢價
  - TIC／財政與拍賣資料
  - AISC、礦產供給、季節性
  - 事件日曆／GPR
- `manual_flags` 可手動設定 `DRAWDOWN_LIMIT`、`EVENT_BLACKOUT`、`POLICY_RESPONSE`、`OFFICIAL_SALE`、`STRUCTURAL_BID`、`SANCTIONS_EVENT`、`ENERGY_EVENT_SHOCK`、`RISK_OFF_FLIGHT` 等；寫法請看 README。
- `BAMLH0A0HYM2` 的 FRED 歷史較短，目前可分析歷史從 2024-03-19 開始。
- `COT` 使用 CFTC disaggregated futures-only report；effective date 以 report date + 3 days 處理，回測時需確認此口徑。
- 黃金價格使用 COMEX `GC=F`；若 `GOLD_HIGH`／`GOLD_LOW` 缺失，ATR 會退回收盤對收盤波幅並標記 `atr_proxy`。
- 本次 session 的 sandbox 曾需要 `DOCKER_CONFIG=/home/thomas/projects/golang/go-gold-trading/.cache/docker` 來執行 Docker build；正常環境不需要，該暫存路徑也已清除。
- 服務目前有兩個獨立容器（collector 與 dashboard），但共用同一個 image；`docker compose up -d --build` 會重建它們。

## 10. 文件索引

| 文件 | 用途 |
| --- | --- |
| `/home/thomas/projects/golang/go-gold-trading/README.md` | 專案操作說明、資料來源、manual flags、Docker 指令 |
| `/home/thomas/projects/golang/go-gold-trading/skills.md` | v1 原始技能文件 |
| `/home/thomas/projects/golang/go-gold-trading/skills-improvement-report.md` | v1 改進評估報告 |
| `/home/thomas/projects/golang/go-gold-trading/skills-v2.md` | v2 策略規格 |
| `/home/thomas/projects/golang/go-gold-trading/hints.md` | 儀表板中文解讀說明 |
| `/home/thomas/projects/golang/go-gold-trading/session-record.md` | 本文件：本次 session 正確路徑與操作紀錄 |

---

**路徑檢查結論**：目前的專案檔案與文件相對連結均正確；`README.md` 的 `skills-v2.md` 連結可正常解析，`skills-v2.md` 的 `skills.md` 與 `skills-improvement-report.md` 連結也正確。正式執行路徑以 `/home/thomas/projects/golang/go-gold-trading` 為準；容器內路徑以 `/app/goldbot`、`/app/dashboard` 為準。
