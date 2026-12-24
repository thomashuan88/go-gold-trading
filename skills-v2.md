# 黃金交易與分析策略 v2.0

| 項目 | 內容 |
| --- | --- |
| 文件名稱 | 黃金交易與分析策略 v2.0 |
| 版本 | 2.0（校準草案） |
| 日期 | 2026-12-24 |
| 前版 | [skills.md](./skills.md) |
| 改進依據 | [skills-improvement-report.md](./skills-improvement-report.md) |
| 適用市場 | 黃金（XAU/USD 或 GC=F、GLD）及其相關驅動市場（美元、美債、原油、信用） |
| 分析頻率 | 每日收盤後一次 |
| 持有期 | 數日至數月；不含日內與高頻 |
| 狀態 | 研究框架；所有門檻與權重未經完整回測校準 |

> **免責聲明**：本文件為研究與交易流程框架，不構成投資建議。黃金、期貨、ETF 與選擇權交易可能造成重大虧損。文中所有數字均為 **v2.0 初始參數**，必須以歷史資料完成回測、樣本外驗證與參數敏感度分析後，才可考慮用於實盤。

## 0. 本版重點（v1 → v2）

本版保留 v1 的三層架構與三個策略，但針對以下項目重寫：

1. **核心邏輯**：把「抗放水／抗貶值」與「利率決定方向」拆成三條渠道（機會成本、貨幣／財政信譽、避險／事件）；由 regime（市場狀態）決定哪條渠道主導。
2. **策略一**：明確區分「升息末端／轉向」與「首次升息」；首次升息不再被視為獨立見底訊號，列為未驗證的研究分支。
3. **訊號定義**：為所有關鍵詞補上公式、觀察窗口、初始門檻、確認與失效條件。
4. **資料規格**：新增資料字典、as-of 對齊規則、代理指標（proxy）與資料品質限制。
5. **策略二**：由單一路徑改為情境分支（能源通膨衝擊、避險、制裁／去美元化、官方拋售）。
6. **策略三**：新增壓力儀表板、政策回應階段與「QE 不一定發生」的失效條件。
7. **風控**：新增部位規模、停損、時間停損、最大回撤、事件封鎖期、流動性與策略衝突決策樹。
8. **驗證**：新增回測、訊號記分卡、上線追蹤與變更管理。
9. **修正**：修正 v1 錯字，明確「Floor 不是價格地板」、「央行也會賣出」、「亞洲實體需求對價格敏感」、「黃金沒有信用風險需限定工具」等概念。

## 1. 使用方式與每日流程

### 1.1 每日流程

1. 更新資料，確認資料 as-of 與新鮮度；任何必要資料 stale 或缺失時，只允許減碼，不開新倉。
2. 依第 4 節計算 regime flags，決定主要 regime。
3. 依第 5–7 節檢查策略一、二、三的進場 gates。
4. 依第 8 節套用否決條件與策略衝突規則。
5. 依第 9 節計算部位規模與停損。
6. 輸出當日結論、理由與失效條件，寫入日誌或資料庫。
7. 依第 10 節定期檢討訊號與參數。

### 1.2 輸出格式（建議）

```yaml
date: 2026-12-31
as_of: 2026-12-31
data_status: ok            # ok | stale | insufficient
regime_flags: [POLICY_EASING]
primary_regime: EASING
vetoes: []
signals:
  FED_PIVOT: true
  REAL_YIELD_DOWN: true
  OIL_EASING_QUALITY: false
  USD_WEAK: true
  GOLD_TREND_1: true
  CROWDING_EXTREME: false
strategies:
  S1: {eligible: true, score: 5, action: LONG}
  S2: {branch: NONE, action: WAIT}
  S3: {phase: NONE, action: WAIT}
action: S1_LONG
position_risk_pct: 0.5
invalidation: "REAL_YIELD_UP 連續 3 日或收盤跌破 20 日低點"
```

### 1.3 基本原則

- **不交易也是決策**。大部分交易日可能沒有符合條件的訊號，不得為了交易而放寬條件。
- 所有訊號以**收盤後**資料計算，於下一交易日執行，避免前視偏差。
- 同一時間只允許**一個主要策略**產生新倉；不同策略的訊號不相加部位。
- 規則優先於敘事；若資料或條件不成立，即使宏觀故事很強也不進場。

## 2. 核心因果模型

### 2.1 三條渠道

| 渠道 | 主要機制 | 主要指標 | 主要策略 | 時間尺度 |
| --- | --- | --- | --- | --- |
| 機會成本 | 實質利率上升，持有無息黃金的機會成本上升，金價承壓；市場預期轉鴿則實質利率下降，支撐金價。 | 10Y TIPS 實質利率（DFII10）、2Y 殖利率（DGS2）、有效聯邦基金利率（DFF）、美元（DTWEXBGS） | 策略一 | 數日至數月 |
| 貨幣／財政信譽 | 財政赤字、QE、期限溢價、準備資產多元化與去美元化，影響黃金的長期貨幣信譽與央行需求。 | 10Y 期限溢價（THREEFYTP10）、TIC 外國持有、財政赤字與發行量、央行購金（WGC／IMF） | 策略三 | 數月至數年 |
| 避險／事件／流動性 | 戰爭、信用事件與流動性危機可引發避險買盤，也可引發美元與現金需求；油價衝擊則經由通膨與升息預期傳導。 | 油價（WTI）、10Y 損益兩平（T10YIE）、VIX、高收益債利差（HY OAS）、資金市場壓力 | 策略二、策略三 | 數日至數月 |

### 2.2 三層市場架構

| 層級 | 內容 | 訊號性質 | 常見指標 |
| --- | --- | --- | --- |
| Switch（開關） | 利率政策、實質利率、美元、財政與信用壓力。 | 方向性、領先或同步。 | DFII10、DGS2、DGS10、DFF、DTWEXBGS、THREEFYTP10、HY OAS |
| Drivers（推手） | ETF 資金流、期貨投機持倉、技術面與波動度。 | 放大器；極端時可能反向。 | WGC 全球黃金 ETF 持倉、CFTC COT、RSI、均線、ATR、成交量 |
| Floor（地板） | 央行購金、亞洲實體需求與長期配置需求。 | 結構性、緩慢、資料落後。 | WGC 央行統計、IMF IFS、上海金溢價、首飾／進口需求 |

### 2.3 必須遵守的模型限制

1. **Floor 不是價格地板。** 央行與實體買家提供的是長期結構性需求，不是即時支撐價；它可能在數月甚至數年內無法阻止下跌。
2. **央行也會賣出黃金。** 官方部門可能為了外匯干預、制裁或準備調整而賣金；必須同時追蹤官方淨買入與淨賣出。
3. **亞洲實體需求對價格敏感。** 金價高時首飾需求、進口與溢價往往下降，不能假設買盤在任何價位都無限承接。
4. **黃金沒有發行人信用風險，但不是無風險。** 實體黃金有價格、保管、運輸、制裁與流動性風險；ETF 有托管與對手方風險；期貨有槓桿、保證金與轉倉風險；礦股是股票，不是黃金現貨的替代品。
5. **事件可能利多也可能利空。** 戰爭可能帶來避險買盤，也可能透過油價、通膨與升息預期壓低金價；必須依傳導路徑分支判斷。
6. **流動性危機初期，黃金可能先被拋售。** 現金需求與保證金追繳會讓黃金與風險資產同步下跌；政策回應後才可能轉多。
7. **市場提前定價不是「永遠提前」。** 以 2Y 殖利率、OIS／聯邦基金期貨隱含路徑與實質利率作為可觀察的預期代理；提前量不固定，需價格與資料確認。

## 3. 資料字典與品質規則

### 3.1 計算慣例

- `t`：已完成的交易日收盤日；所有訊號使用 `t` 及之前已公布的資料。
- **殖利率變動（bp）**：`Δ20bp(X) = (X_t - X_{t-20}) × 100`。1bp＝0.01 個百分點。
- **利率變動（個百分點）**：`Δ60pp(X) = X_t - X_{t-60}`；主要用於 DFF。
- **百分比變動**：`Pct20(X) = (X_t / X_{t-20} - 1) × 100`；`Pct5(X)` 類推。
- **距高點回落**：`OffHigh20(X) = (X_t / max(X_{t-19}, …, X_t) - 1) × 100`。
- **趨勢**：`SMA20`、`SMA50`、`SMA200` 為黃金收盤價算術平均。
- **技術指標**：`RSI14` 用 Wilder 平滑；`ATR14` 用日線 OHLC 的 Wilder 平滑（若無法取得 OHLC，改用收盤對收盤的真實波幅並標記 proxy）。
- **持倉分位數**：`COT_net_percentile` 為 CFTC managed money 淨多占過去 156 週（3 年）的百分位。
- **執行**：以 `t` 日收盤計算訊號，於 `t+1` 日開盤或收盤執行；回測必須明確採用同一種方式。預設用 `t+1` 開盤，以貼近實務。
- **單位**：所有利率、殖利率、損益兩平與期限溢價均以百分比表示（例如 4.25＝4.25%）；變動以 bp 表示。

### 3.2 核心資料

| ID | 指標 | 來源／代碼 | 頻率／延遲 | 用途 | 優先 |
| --- | --- | --- | --- | --- | --- |
| GOLD | 黃金價格 | XAU/USD 現貨（優先）或 GC=F 連續期貨 | 日 | 價格、報酬、RSI、均線、ATR | P0 |
| DGS2 | 美國 2 年期公債殖利率 | FRED DGS2 | 日；公布延遲 ≤1 日 | 政策預期 | P0 |
| DGS10 | 美國 10 年期公債殖利率 | FRED DGS10 | 日；公布延遲 ≤1 日 | 長端利率 | P0 |
| DFII10 | 美國 10 年期 TIPS 實質利率 | FRED DFII10 | 日；公布延遲 ≤1 日 | 機會成本 | P0 |
| T10YIE | 美國 10 年期損益兩平通膨率 | FRED T10YIE | 日 | 通膨補償 | P0 |
| DFF | 有效聯邦基金利率 | FRED DFF | 日（含週末）；公布延遲 | 實際政策利率 | P0 |
| DTWEXBGS | 廣義美元指數 | FRED DTWEXBGS | 日；公布延遲 | 美元趨勢 | P0 |
| WTI | WTI 原油 | FRED DCOILWTICO 或 CL=F | 日 | 油價衝擊與通膨 | P0 |
| VIXCLS | VIX 指數 | FRED VIXCLS | 日 | 避險／波動 | P0 |
| BAMLH0A0HYM2 | 美國高收益債 OAS | FRED BAMLH0A0HYM2 | 日；歷史長度需先檢查 | 信用壓力 | P0 |
| THREEFYTP10 | 10Y 期限溢價（ACM 模型） | FRED THREEFYTP10 | 日 | 財政／期限溢價壓力 | P0 |
| GLD／ETF_HOLDINGS | 黃金 ETF 持倉與流量 | WGC Goldhub；GLD 價格作為備援 proxy | 日／週 | Driver 層資金流 | P1 |
| COT | CFTC 管理基金淨多與 OI | CFTC Commitments of Traders | 週（週二持倉，通常週五公布） | 擁擠度 | P1 |
| CB_GOLD | 央行購金與黃金儲備 | WGC 央行統計、IMF IFS | 月／季（延遲） | Floor 層結構性需求 | P1 |
| SGE_PREMIUM | 上海金溢價／亞洲實體需求 | 上海黃金交易所、海關資料 | 日（溢價）／月（進口） | Floor 層實體需求 | P1 |
| FISCAL | 財政赤字、發行量、外國持有 | 美國財政部、TIC | 月／季 | 策略三的財政壓力 | P1 |
| EVENTS | FOMC、CPI、PCE、非農、選舉、戰爭與制裁事件 | 官方日曆與新聞 | 事件驅動 | 事件封鎖與情境分析 | P1／手動 |
| GPR | 地緣政治風險指數 | 公開 GPR 指數（可選） | 日／月 | 事件偵測輔助 | P1 |

**美元指標選擇**：v2.0 主用廣義美元 `DTWEXBGS`；DXY 只可作為輔助觀察，不得與廣義美元混用。若改用 DXY，必須全篇一致並重新校準門檻。

### 3.3 資料品質與 as-of 規則

1. **截止時間**：每日美股收盤後計算；黃金期貨幾乎 24 小時交易，必須排除當日尚未完成的 K 棒。所有資料以「截至截止時間已公布」為準。
2. **as-of 對齊**：每個序列取 `t` 日或之前最後一個觀測值；不得使用 `t` 之後才公布的資料。不同市場假日不同，需保留原始觀測日期。
3. **新鮮度**：
   - 日頻序列：最後觀測值超過 3 個交易日即標記 `STALE`。
   - 週頻序列（COT）：超過 14 日即 `STALE`。
   - 月／季頻序列（央行、TIC、財政）：超過 2 個月即 `STALE`，且不得作為短線進場的唯一依據。
   - 任何 P0 必要序列 `STALE` 或缺失：不得開新倉；只能維持或降低既有部位。
4. **修訂**：GDP、CPI、就業等資料會修訂；回測使用首次公布值或記錄版本，不可用修訂後資料假裝當時已知。
5. **連續期貨**：使用連續合約計算訊號時，需說明轉倉方式（近月／主力、是否回溯調整）；回測與實盤的轉倉成本要一致。轉倉日的價格跳空不可被誤判為訊號。
6. **ETF 公司行動**：GLD 的股息、拆股與流通股數變化需使用一致口徑；價格報酬與總報酬要分開。
7. **資料授權**：Yahoo、FRED、WGC、CFTC、IMF 等各有使用條款與引用要求；需記錄資料來源與版本。
8. **資料缺失時不得用未來資料補值**；前值填充僅限於新鮮度容忍範圍內，超過即視為 stale。

### 3.4 代理指標與限制

| 缺少的資料 | 可接受的代理 | 必須標記 | 限制 |
| --- | --- | --- | --- |
| WGC 全球黃金 ETF 持倉／流量 | GLD 20 日價格動能 | `proxy=ETF_PRICE` | 價格上漲不等於資金淨流入 |
| CFTC COT 持倉 | RSI／20 日報酬的擁擠度 | `proxy=PRICE_CROWDING` | 無法區分投機與避險 |
| 央行購金／IMF 儲備 | 無（不可用價格代理） | `proxy=NONE` | 只能作為 P1 手動 overlay，不得假裝即時 |
| 期限溢價 | 10Y 名目殖利率與 10Y-2Y 曲線的組合 | `proxy=YIELD_CURVE` | 無法區分期限溢價與成長／通膨預期 |
| 上海金溢價 | 無（不可用美元金價代理） | `proxy=NONE` | 亞洲實體需求需獨立資料源 |

### 3.5 交易工具與風險

| 工具 | 主要風險 | 適合用途 |
| --- | --- | --- |
| 實體黃金（配置型） | 價格、保管、保險、運輸、買賣價差、制裁與流動性 | 長期配置與尾部風險 |
| 黃金 ETF | 追蹤誤差、托管／對手方、費用、折溢價、流動性 | 流動性較好的戰術或配置部位 |
| 黃金期貨 | 槓桿、保證金追繳、轉倉、交易所／對手方、跳空 | 戰術交易與對沖 |
| 黃金選擇權 | 時間價值衰減、隱含波動、流動性 | 定義最大損失的尾部對沖 |
| 金礦股 | 股票市場風險、營運、管理層、成本、槓桿 | 黃金的股票型 beta；不可視為現貨黃金 |
| 未分配黃金 | 銀行／交易對手信用風險 | 不應與配置型實體黃金混為一談 |

### 3.6 估值與結構性需求（估值錨）

黃金沒有現金流，估值模型比股票或債券更不穩定；以下指標只作為**風險背景與部位調整**，不作為單獨的進場訊號。

| 類別 | 指標 | 資料源 | 頻率 | 用途 |
| --- | --- | --- | --- | --- |
| 相對估值 | 金價 vs 實質利率模型殘差、金價／M2、金油比、金銀比、金價 vs 標普 500 | FRED M2SL、FRED／市場價格；模型由研究者自建 | 月／日 | 判斷「偏高／偏低」的風險背景 |
| 成本錨 | 礦商 all-in sustaining cost（AISC） | WGC、礦業公司報告 | 季 | 長期價格下限參考，不是短期支撐 |
| 供給 | 礦產量、回收金 | WGC、Metals Focus 等 | 季 | 供給彈性低，影響較長周期 |
| 需求 | 首飾、投資、央行、科技需求；季節性（印度婚季、中國春節） | WGC Gold Demand Trends、海關／交易所 | 月／季 | 結構性需求與季節性背景 |
| 區域溢價 | 上海金溢價、印度進口折溢價 | 上海黃金交易所、印度海關／WGC | 日／月 | 亞洲實體需求強弱 |

- 估值極端不代表短期反轉；不可只因「金價相對 M2 便宜」就進場。
- 供給與需求資料多為月／季且會修訂，僅作為 P1 背景，不作為每日訊號。
- 黃金長期實質報酬有限且無息；估值分析需同時考慮持有成本與機會成本。

## 4. Regime 與訊號定義

以下所有門檻均為 **v2.0 初始參數**。計算時以收盤後 as-of 資料為準；變動窗口除特別註明外均為 20 個交易日。

### 4.1 核心 flags

| Flag／訊號 | 定義與初始門檻 | 用途 |
| --- | --- | --- |
| `POLICY_EASING`（= `FED_PIVOT`） | `Δ20bp(DGS2) <= -10` 或 `Δ60pp(DFF) <= -0.25` | 政策轉向／鴿派；策略一必要條件 |
| `POLICY_TIGHTENING` | `Δ20bp(DGS2) >= +10` 且 `Δ20bp(DFII10) >= +5` | 緊縮 regime；禁止策略一新多 |
| `REAL_YIELD_DOWN` | `Δ20bp(DFII10) <= -10` | 策略一、策略三確認 |
| `REAL_YIELD_UP` | `Δ20bp(DFII10) >= +10` | 多頭失效條件 |
| `USD_WEAK` | `Pct20(DTWEXBGS) <= -0.5` | 策略一訊號 |
| `USD_STRONG` | `Pct20(DTWEXBGS) >= +0.5` | 風險警示／減少多頭 |
| `OIL_EASING` | `OffHigh20(WTI) <= -5` | 策略一訊號 |
| `OIL_EASING_QUALITY` | `OIL_EASING` 且非 `RISK_OFF_STRESS` | 排除需求破壞型油價下跌 |
| `RISK_OFF_STRESS` | `HY >= 5.0%` 或 `Δ20bp(HY) >= +50` 或 `VIX >= 30` | 風險減少 regime |
| `RISK_OFF_FLIGHT` | `(Pct5(VIX) >= +20% 或 Δ5bp(HY) >= +30)` 且 `Δ5bp(DGS2) <= -5` 且 `Δ5bp(DFII10) <= -5` | 策略二避險分支 |
| `ENERGY_EVENT_SHOCK` | `Pct5(WTI) >= +8%` 且 `Δ5bp(T10YIE) >= +8` 且 `Δ5bp(DGS2) >= +5` | 策略二能源通膨分支 |
| `INFLATION_SHOCK` | `Pct20(WTI) >= +10%` 且 `Δ20bp(T10YIE) >= +10` | regime 與策略一否決 |
| `FISCAL_STRESS` | `Δ20bp(THREEFYTP10) >= +15` 或 (`Δ20bp(DGS10) >= +15` 且 `Δ20bp(CURVE) >= +20`) | 策略三壓力偵測 |
| `STRESS_EASING` | `Δ20bp(HY) <= -30` 或 `Pct5(VIX) <= -20%` 或 `Δ20bp(THREEFYTP10) <= -10` | 策略三 phase 2 確認 |
| `POLICY_RESPONSE` | `POLICY_EASING` 或手動確認的 QE／YCC／資產負債表擴張 | 策略三政策回應 |
| `CROWDING_EXTREME` | `RSI14 >= 75` 或 `Pct20(GOLD) >= +12%` 或（有 COT 時）`COT_net_percentile >= 90` | 禁止加碼／降低擁擠風險 |
| `GOLD_TREND_1` | 黃金收盤價 > SMA20 | 價格確認 |
| `GOLD_TREND_2` | 黃金收盤價 > SMA50 | 加碼確認 |
| `ETF_FLOW_POSITIVE`／`ETF_FLOW_NEGATIVE` | WGC 全球黃金 ETF 5 日持倉變動 > 0／< 0；若只有 GLD 價格，則以 `Pct20(GLD) > 0` 作為 proxy 並標記 | Driver 層支持 | 
| `STRUCTURAL_BID` | WGC／IMF 官方部門淨購金連續 2 季為正 | Floor 層結構性 overlay；P1 |
| `OFFICIAL_SALE` | IMF IFS／WGC 黃金儲備連續 2 次報告下降，或黃金租賃利率明顯跳升 | 策略二官方拋售分支；P1／手動 |
| `SANCTIONS_DE_DOLLARIZATION` | 制裁、外匯儲備凍結或去美元化事件（手動）加上 `STRUCTURAL_BID` | 策略二結構性分支；P1／手動 |
| `FIRST_HIKE_CONTEXT` | 新一輪升息循環的首次升息（手動日曆） | 僅供 S1-B 研究；不得單獨作為進場 |

其中 `CURVE = DGS10 - DGS2`、`HY = BAMLH0A0HYM2`、`VIX = VIXCLS`、`TP = THREEFYTP10`、`BE = T10YIE`、`USD = DTWEXBGS`、`WTI = DCOILWTICO`（若改用 CL=F，須全篇一致）。

### 4.2 主要 regime（依優先順序判定）

| 優先 | Primary regime | 判定條件 | 主導渠道 | 允許策略 | 交易姿態 |
| --- | --- | --- | --- | --- | --- |
| 1 | `RISK_OFF_STRESS` | `RISK_OFF_STRESS = true` | 避險／流動性 | 策略三 phase 1／phase 2（符合 gates）；策略二 B 分支例外（小倉）；策略一禁止 | 保護資本、降低部位 |
| 2 | `FISCAL_STRESS` | `FISCAL_STRESS = true`，且非第 1 項 | 貨幣／財政信譽 | 策略三 phase 1／phase 2 | 先防守，等政策回應 |
| 3 | `ENERGY_EVENT_SHOCK` | `ENERGY_EVENT_SHOCK = true`，且非第 1–2 項 | 事件／通膨 | 策略二 A 分支 | 不追高、減碼 |
| 4 | `INFLATION_SHOCK` 或 `POLICY_TIGHTENING` | 對應 flag 為 true，且非第 1–3 項 | 機會成本 | 策略二 A 分支（若同時能源衝擊）；策略一禁止 | 等待 |
| 5 | `POLICY_EASING` | `POLICY_EASING = true`，且非第 1–4 項 | 機會成本 | 策略一 | 只做完整 gates 的多頭 |
| 6 | `NEUTRAL` | 以上皆非 | — | 無新倉 | 觀望 |

> 主要 regime 只是決策輔助，**第 8 節的否決條件與策略 gates 優先於本表**。

## 5. 策略一：升息末端／轉向的提前布局（S1-A）

### 5.1 定位

- 交易機會成本渠道：在升息循環末端、市場預期轉向時，捕捉實質利率與美元下行的多頭機會。
- 時間框架：數週至數月；以日線收盤訊號操作。
- 適用 regime：`POLICY_EASING`（主要 regime = EASING）。
- 不適用：`RISK_OFF_STRESS`、`FISCAL_STRESS`、`ENERGY_EVENT_SHOCK`、`INFLATION_SHOCK`、`POLICY_TIGHTENING`。

### 5.2 訊號與分數

```
macro_count = FED_PIVOT + OIL_EASING_QUALITY + USD_WEAK
S1_score = 2*FED_PIVOT + OIL_EASING_QUALITY + USD_WEAK + REAL_YIELD_DOWN + GOLD_TREND_1
```

- 原始 v1 的「3 個訊號取 2 個」保留為 `macro_count >= 2`，但新增兩項確認：
  - `FED_PIVOT` 為必要條件（不可只靠油價與美元）。
  - `REAL_YIELD_DOWN` 與 `GOLD_TREND_1` 必須成立。
- `S1_score` 範圍 0–6；用於報告與後續校準，不用來繞過 gates。
- `FED_PIVOT` 與 `USD_WEAK` 可能高度相關；v2.0 以權重 2:1 與獨立的 `REAL_YIELD_DOWN` 確認降低重複計分。回測時必須檢查兩者相關性；若相關性過高，v2.1 應將其合併為同一 cluster，或要求 `OIL_EASING_QUALITY` 才能滿足 `macro_count >= 2`。

### 5.3 進場（全部成立）

1. `primary_regime = EASING`。
2. `FED_PIVOT = true`、`REAL_YIELD_DOWN = true`、`GOLD_TREND_1 = true`。
3. `macro_count >= 2`（`FED_PIVOT` 已計入）。
4. 上述條件連續 `entry_confirmation_days = 2` 個收盤日成立。
5. 沒有否決條件（第 8 節）：`DATA_STALE`、`RISK_OFF_STRESS`、`CROWDING_EXTREME`、`EVENT_BLACKOUT`、`DRAWDOWN_LIMIT`。
6. 非 `INFLATION_SHOCK`、非 `POLICY_TIGHTENING`。

### 5.4 分批、停損與出場

- **分批**：初始進場 50% 計畫部位；出現 `GOLD_TREND_2` 且未失效時加 50%。
- **價格停損**：進場價下方 `2.0 × ATR14`（初始 `stop_atr_mult = 2.0`）。
- **結構停損**：收盤跌破 20 日低點。
- **基本面失效**（連續 `exit_confirmation_days = 3` 個收盤日）：`REAL_YIELD_UP`，或 `Δ20bp(DGS2) >= +15`，或 `Δ20bp(DFII10) >= +10`。
- **時間停損**：進場後 60 個交易日內未達 +1R，退出。
- **停利**：達 +2R 先減 50%，其餘以 20 日低點或 SMA50 移動停利。
- **事件**：FOMC／CPI／PCE／非農前 1 個交易日與當日不開新倉；事件後等待收盤確認。

### 5.5 部位規模

- 單筆風險預算：帳戶淨值 `0.5%`（初始；最大 `1.0%`）。
- 單筆名目上限：帳戶淨值 `5%`。
- 黃金總曝險上限：帳戶淨值 `10%`。
- 以第 9.1 節公式計算；`risk_per_trade`、停損距離與名目上限三者取最小。

### 5.6 S1-B：首次升息前後（研究分支，v2.0 預設停用）

- v1 將 2015 年 12 月與 2022 年秋季並列，容易被理解為「首次升息前後一定見底」；但 2022 年的底部是在市場預期升息放緩後才出現，首次升息時金價仍在高位。
- v2.0 **不啟用**「首次升息」作為獨立策略；`FIRST_HIKE_CONTEXT` 不是進場條件。
- 若要研究，必須另建 `S1-B`，提出可驗證的假設。例如：首次升息後，若 2Y 殖利率不再上修終點利率（`Δ20bp(DGS2) <= 0`）、實質利率不再上升（`Δ20bp(DFII10) <= 0`）、美元不強，且價格站上 SMA20，才可能見底。
- `S1-B` 需獨立回測 1994、2004、2015 等升息週期，與 S1-A 分開報告；未完成樣本外驗證前，不得使用，也不得與 S1-A 合併計算。

## 6. 策略二：地緣政治與能源事件（S2）

### 6.1 事件偵測與封鎖期

- 事件包括戰爭爆發、能源供給中斷、制裁、外匯儲備凍結、央行大量拋售黃金。
- 事件偵測以手動事件日誌或 GPR 指數輔助；系統只自動化「傳導指標」，不自動判定事件性質。
- **事件封鎖期**：事件後前 3 個交易日不開新倉；現有部位可依事前風控減碼。封鎖期結束後，依下列分支判定。

### 6.2 情境分支

| 分支 | 判定（初始門檻） | 對黃金的含義 | 行動 |
| --- | --- | --- | --- |
| A. 能源／通膨衝擊 | `ENERGY_EVENT_SHOCK = true` | 油價→損益兩平→2Y 上升，實質利率與升息預期打壓金價 | **禁止新多單**；既有長倉減 50%；不追高；不新增空頭（v2.0 不含空頭策略） |
| B. 避險／成長下修 | `RISK_OFF_FLIGHT = true` | 2Y 與實質利率下降、避險需求上升，中期偏多 | 封鎖期後，若 `GOLD_TREND_1` 且非 `CROWDING_EXTREME`，可以正常部位的 **0.5 倍**進場 |
| C. 制裁／去美元化 | `SANCTIONS_DE_DOLLARIZATION = true`（手動事件 + `STRUCTURAL_BID`） | 官方購金與準備資產多元化，結構性偏多 | **不單獨產生戰術進場**；作為長期配置 overlay，納入第 9.5 節的投資組合評估 |
| D. 官方拋售 | `OFFICIAL_SALE = true`（IMF／WGC 資料確認） | 官方供給增加，短期偏空 | 禁止新多單；既有長倉減碼；等連續報告顯示拋售停止 |
| E. 不清 | 無法歸類 | 方向不明 | 觀望；不得用敘事硬套 |

若同時符合 A 與 B，以 A 為優先（禁止新多）；不可因為看到避險買盤就忽略能源通膨衝擊。

### 6.3 分支 B 的交易規則

- 本版保守起見，S2-B **只在 `RISK_OFF_STRESS` 成立時啟用**（見第 8.2 節）；若只有溫和避險而無 stress，等待。
- 進場：事件封鎖期結束後，`RISK_OFF_FLIGHT` 仍成立，黃金收盤 > SMA20，且非 `CROWDING_EXTREME`；連續 2 個收盤日確認。
- 部位與風險預算均為正常 S1 的 0.5 倍（初始風險約 0.25% 淨值）；以正常部位 0.5 倍與風險預算 0.5 倍兩者中較小者為準。
- 停損：`2.5 × ATR14`；若為跳空開盤，依實際成交價重新計算風險。
- 時間停損：20 個交易日內未達 +1R 則退出。
- 失效：`REAL_YIELD_UP`、`Δ5bp(DGS2) > 0` 且實質利率轉升，或 `RISK_OFF_FLIGHT` 連續 3 日不成立。
- 事件交易不加大槓桿；優先使用現貨／ETF；若使用期貨，需降低部位以反映gap risk。

### 6.4 與 Floor 層的關係

- 策略二 D 分支（官方拋售）與 Floor 層的「央行支撐」並不矛盾：央行可能同時是長期買家與短期賣家，必須分開追蹤。
- 在 `OFFICIAL_SALE` 期間，不得因「Floor 支撐」而承接；必須等 IMF／WGC 資料顯示拋售停止，且價格出現確認。

## 7. 策略三：財政／信用壓力與政策回應（S3）

### 7.1 定位

- 交易貨幣／財政信譽與避險渠道：財政供給、期限溢價、信用壓力上升，迫使政策轉向，進而支撐黃金。
- 時間框架：數月至數季；波動大、事件驅動。
- 不以「美債規模大」單一條件判斷；需結合期限溢價、殖利率曲線、信用利差與政策回應。

### 7.2 壓力儀表板

| 類別 | 指標 | 初始門檻／判讀 | 用途 |
| --- | --- | --- | --- |
| 期限溢價 | `THREEFYTP10` 20 日變動 | `Δ20bp >= +15` | `FISCAL_STRESS` |
| 長端與曲線 | `DGS10`、`CURVE` 20 日變動 | `Δ20bp(DGS10) >= +15` 且 `Δ20bp(CURVE) >= +20` | `FISCAL_STRESS` |
| 信用壓力 | `HY OAS` 20 日變動、VIX | `Δ20bp(HY) >= +50` 或 `VIX >= 30` | `RISK_OFF_STRESS` |
| 外國需求 | TIC 外國持有、拍賣尾部 | 趨勢惡化、拍賣需求轉弱 | P1 手動確認 |
| 政策回應 | `POLICY_EASING`、QE／YCC／資產負債表擴張 | `POLICY_RESPONSE = true` | phase 2 必要條件 |
| 壓力緩解 | `HY OAS`、VIX、期限溢價回落 | `STRESS_EASING = true` | phase 2 確認 |

### 7.3 兩階段

- **Phase 1（壓力上升）**：`FISCAL_STRESS` 或 `RISK_OFF_STRESS` 成立，但尚未出現政策回應。
  - 禁止新多單；既有長倉減 50% 或依第 9 節降風險。
  - 黃金可能在流動性衝擊中被拋售，不要在此階段抄底。
- **Phase 2（政策回應）**：`POLICY_RESPONSE = true` 且 `STRESS_EASING = true`；在 `RISK_OFF_STRESS` 仍成立時也可進入 phase 2，但必須符合下列 gates。
  - 才允許進場；仍需 `REAL_YIELD_DOWN`、`GOLD_TREND_1`、無否決條件。
  - 若 60 個交易日內未出現 `POLICY_RESPONSE`，取消該次設定；若政策回應出現但壓力未緩解，等待。

### 7.4 進場、部位與出場

- 進場 gates（全部成立，且連續 2 個收盤日）：`(FISCAL_STRESS 或 RISK_OFF_STRESS)`、`POLICY_RESPONSE`、`STRESS_EASING`、`REAL_YIELD_DOWN`、`GOLD_TREND_1`、無否決條件。
- `S3_score = 2*(FISCAL_STRESS 或 RISK_OFF_STRESS) + 2*POLICY_RESPONSE + REAL_YIELD_DOWN + GOLD_TREND_1 + ETF_FLOW_POSITIVE`；分數只用於報告與校準。
- 分批：初始 25% 計畫部位；進場後 5 個交易日未失效且 `GOLD_TREND_2` 成立，加至 50%；其後每 10 個交易日，若仍未失效且 `GOLD_TREND_2` 成立，可再加 25%，最多 100% 正常部位。
- 停損：`2.5 × ATR14`。
- 失效：`POLICY_RESPONSE` 連續 10 日不成立；`REAL_YIELD_UP`；或期限溢價／信用利差正常化但實質利率沒有下降。
- 時間停損：進場後 120 個交易日內未達 +1R 則退出；若政策回應撤回，立即退出。
- 停利：+2R 減 50%；其餘以 20 日低點或 SMA50 移動停利。
- 風險：低勝率高賠率，部位應小於策略一；可使用選擇權定義最大損失。

### 7.5 重要限制

- QE 不是唯一或必然的政策回應；可能出現財政整頓、監管措施、殖利率曲線控制或容忍較高通膨。
- 若政策未回應，黃金多頭劇本不成立；`FISCAL_STRESS` 不等於買入訊號。
- 流動性危機初期，黃金可能因保證金追繳而下跌；phase 1 禁止抄底。

## 8. 策略衝突與決策樹

### 8.1 否決條件（Veto）

| 否決條件 | 定義 | 效果 |
| --- | --- | --- |
| `DATA_STALE` | 任何 P0 必要序列 stale／缺失 | 禁止新倉；僅允許減碼 |
| `RISK_OFF_STRESS` | 見第 4 節 | 禁止 S1；S3 phase 2 需符合策略三 gates；S2-B 例外（需 `RISK_OFF_FLIGHT`）；S3 phase 1 |
| `ENERGY_EVENT_SHOCK` | 見第 4 節 | 禁止新多；S2-A 減碼 |
| `OFFICIAL_SALE` | IMF／WGC 資料確認官方淨賣出 | 禁止新多；既有長倉減碼；等拋售停止 |
| `CROWDING_EXTREME` | 見第 4 節 | 禁止加碼；既有部位可移動停利 |
| `EVENT_BLACKOUT` | 事件封鎖期（S2 為 3 日；重大總經事件前 1 日至當日） | 禁止新倉 |
| `DRAWDOWN_LIMIT` | 觸及第 9.3 節每日／每月／峰值回撤限制 | 降低部位、禁止新倉 |
| `NO_POLICY_RESPONSE` | 策略三 phase 1 且 60 個交易日內無政策回應 | 取消 S3 設定 |

### 8.2 每日決策順序

1. **資料檢查**：`DATA_STALE` → `WAIT`，不開新倉。
2. **風控檢查**：`DRAWDOWN_LIMIT` → `REDUCE` / `NO_NEW`。
3. **事件封鎖**：`EVENT_BLACKOUT` → `NO_NEW`，僅風控。
4. **風險狀態**：
   - `RISK_OFF_STRESS`：禁止 S1；S3 phase 1，phase 2 需符合策略三 gates；S2-B 例外（需 `RISK_OFF_FLIGHT`、封鎖期結束、價格確認，0.5 倍部位）。
   - `ENERGY_EVENT_SHOCK`：S2-A；禁止 S1／S3 新多；既有長倉減 50%。
   - `OFFICIAL_SALE`：禁止新多；既有長倉減碼；等 IMF／WGC 連續報告顯示拋售停止。
5. **財政壓力**：
   - `FISCAL_STRESS`：S3 phase 1；若 `POLICY_RESPONSE` 且 `STRESS_EASING` 且 S3 gates → phase 2。
6. **通膨／緊縮**：
   - `POLICY_TIGHTENING` 或 `INFLATION_SHOCK`：禁止 S1；若同時 `ENERGY_EVENT_SHOCK`，依 S2-A；否則 `WAIT`。
7. **政策寬鬆**：
   - `POLICY_EASING`：若 S1 gates（含 macro_count >= 2、確認天數、無否決）→ S1；否則 `WAIT`。
8. **中性**：`WAIT`。
9. **其他情況**：`WAIT`。

> 上述順序是 **primary regime 的判定優先序**；任何成立的 veto（例如 `ENERGY_EVENT_SHOCK`、`EVENT_BLACKOUT`、`DATA_STALE`）仍各自套用，不能因為先匹配某個 regime 就忽略其他 veto。

### 8.3 衝突規則

- 同一時間只允許**一個主要策略**產生新倉；若多個策略同時符合，取第 8.2 節優先級高者，**部位不得相加**。
- 若一個策略偏多、另一個偏空（例如戰爭事件被判定為能源通膨衝擊，但策略一出現早期底部訊號），**不建立新多倉**；既有部位依風控減碼或維持。
- 若 `CROWDING_EXTREME`，禁止加碼；已有部位使用移動停利。
- 策略方向的改變需要新的收盤確認；不得用盤中新聞即時翻倉。
- 平倉（flat）是合法部位；沒有符合條件的策略就保持現金／低曝險。

## 9. 風險管理與部位規模

### 9.1 部位規模公式

以帳戶淨值 `E` 計算：

```
risk_budget     = E × risk_per_trade_pct
stop_distance   = entry_price - stop_price
planned_units   = risk_budget / stop_distance
planned_notional = planned_units × entry_price
position_notional = min(planned_notional, max_notional_per_trade_pct × E)
```

最後再套用黃金總曝險上限，且分批進場時所有批次合計不得超過上限。

期貨版本：

```
contracts = floor(risk_budget / (stop_ticks × tick_value))
```

並確認保證金、轉倉成本與名目曝險不超過上限。

### 9.2 初始參數

| 參數 | 初始值 | 備註 |
| --- | --- | --- |
| `risk_per_trade_pct` | 0.5% 淨值 | 上限 1.0%；需回測校準 |
| `max_notional_per_trade_pct` | 5% 淨值 | 單筆名目上限 |
| `max_total_gold_exposure_pct` | 10% 淨值 | 黃金（含 ETF／期貨／實體）合計 |
| `max_gross_leverage` | 1.0x 淨值 | 不以高槓桿放大 |
| `daily_loss_limit` | 2% 淨值 | 當日停止新倉 |
| `monthly_loss_limit` | 5% 淨值 | 降到總曝險上限的 50%，停止新倉至下月或重新檢討 |
| `peak_drawdown_limit` | 10% 淨值 | 降為 flat／重新檢討 |
| `entry_confirmation_days` | 2 | 連續收盤確認 |
| `exit_confirmation_days` | 3 | 失效確認 |
| `stop_atr_mult` | S1：2.0；S2／S3：2.5 | 依策略波動調整 |
| `time_stop` | S1：60；S2：20；S3：120 個交易日 | 未達 +1R 則退出或減碼 |
| `take_profit` | 所有策略：+2R 先減 50% | 其餘移動停利；S3 可於 +3R 再減 25% |
| `vol_no_new` | 20 日已實現波動率 > 35% | 暫停新倉（可選但建議） |
| `event_blackout` | 重大總經事件前 1 日至當日；地緣事件後 3 日 | 依第 6、9.4 節 |
| `max_adv_pct` | 20 日平均成交量的 5% | 流動性上限 |

### 9.3 回撤與停手規則

- 單日虧損達帳戶淨值 2%：當日不再開新倉；僅允許風控平倉。
- 單月虧損達 5%：總曝險降到上限的 50%，停止新倉至下月或完成檢討。
- 峰值回撤達 10%：全部降至 flat 或僅留尾部對沖，進行策略檢討；未完成檢討前不得恢復新倉。
- 任何規則失效、資料中斷或執行異常，先降低風險，再查原因。

### 9.4 事件風險、流動性與執行

- **重大總經事件**：FOMC、CPI、PCE、非農公布前 1 個交易日與當日不開新倉；既有部位必須有停損。事件後等待收盤確認。
- **地緣政治事件**：策略二封鎖期 3 個交易日；不追第一根；以收盤確認。
- **跳空風險**：停損可能滑價；事件期間降低部位，必要時使用選擇權定義最大損失。
- **流動性**：部位不超過 20 日平均成交量的 5%；避免在開盤前幾分鐘或流動性差的時段用市價單。
- **執行**：訊號於收盤後產生，次日執行；若開盤跳空超過 1 ATR，等待價格穩定再用限價單。
- **成本**：回測與實盤都需計入買賣價差、佣金、滑價、轉倉成本與融資成本；不同工具的成本假設要記錄。
- **轉倉**：期貨在成交量／未平倉量移轉至下一合約時轉倉；轉倉成本與價格跳空納入回測。
- **操作風險**：資料來源中斷、API 錯誤、券商連線異常、保證金不足時，停止新倉並人工檢查。

### 9.5 投資組合層級

- 黃金是**無息**資產，長期實質報酬有限；其角色是分散、尾部風險對沖與準備資產，不是穩定收益來源。
- 策略性配置與再平衡區間由投資政策決定；戰術部位不得超過第 9.2 節的總曝險上限。
- 黃金、白銀與金礦股高度相關；金礦股另含股票風險，不應與現貨黃金合併視為同一資產。貴金屬相關總曝險建議另行設定上限（初始 15% 淨值，需依投資政策調整）。
- 風險偏好（risk-on／risk-off）與科技股估值可能同時受實質利率影響；若投資組合已有高成長股曝險，應額外考慮實質利率上升的交叉風險。
- 不把黃金當成短期通膨的唯一對沖；需與現金、債券、實質資產一起評估。
- 跨市場觀察（背景，不單獨作為進場訊號）：HY OAS、VIX／MOVE、美元資金壓力（FRA-OIS／換匯基差）、銅金比、金銀比、金價 vs 實質利率模型殘差。

## 10. 回測、追蹤與評估

### 10.1 回測協定

1. **資料期間**：使用至少 20 年或可取得的最長期間；必含 2008 金融危機、2011 債務上限、2013 縮減購債、2015–16 升息循環、2020 疫情、2022 通膨／升息、2023 銀行壓力、2024–25 等壓力區間。
2. **時間對齊**：以 `t` 收盤後可得的資料計算，於 `t+1` 開盤執行；不得使用未來資料或當日未完成 K 棒。
3. **point-in-time**：使用首次公布值；若資料修訂，需記錄版本或使用 vintage 資料。
4. **成本**：期貨 1 tick＋佣金；現貨 5–10bp；ETF 2–5bp；另加滑價與轉倉成本。
5. **樣本外**：保留最後 30% 期間作為 out-of-sample；以 walk-forward 驗證；不得用樣本外結果調整參數。
6. **基準**：黃金買入持有、現金、以及「實質利率下降時做多黃金」的簡單規則；比較超額報酬與風險。
7. **指標**：年化報酬、年化波動、Sharpe、Sortino、最大回撤、Calmar、勝率、盈虧比、期望值、換手率、平均持有期、最差月份、CVaR。
8. **分段報告**：依 primary regime、依時期、依策略分支分開報告；不可只報整體平均。
9. **穩健性**：參數敏感度（鄰近參數是否仍有正期望）、子期間穩定度、不同資料源與不同成本假設下的結果。

### 10.2 訊號記分卡

每個訊號記錄：

- 觸發次數、勝率、平均 5／20／60 日 forward return、條件 Sharpe、最大不利變動。
- 假訊號率、訊號衰減、與其他訊號的相關性（避免重複計分）。
- 在不同 regime 的表現。
- 是否只在特定時期有效（例如 2008、2020、2022）。

### 10.3 上線追蹤與檢討

- **每日**：記錄輸出格式（第 1.2 節）、實際成交、滑價、部位與損益。
- **每月**：檢視訊號表現、資料品質、是否觸發停手規則。
- **每季**：檢視策略績效、regime 表現、參數穩定度。
- **每年**：檢視框架是否仍適用，更新結構性假設（央行行為、財政 regime、市場微結構）。
- **變更管理**：任何參數、門檻、資料源或規則變更都要有理由、回測支持與版本記錄；不可在虧損後臨時修改規則。
- **檢討觸發**：超過最大回撤、連續多次假訊號、資料源重大變更、總體結構性變化（例如準備貨幣體系或聯準會反應函數改變）。

## 11. 參數校準與待辦

以下項目在 v2.0 尚未完成，需在實盤前處理：

1. 校準第 4 節所有門檻：Fed pivot、實質利率、美元、油價、風險壓力、期限溢價、擁擠度。
2. 校準確認天數、ATR 倍數、時間停損、停利 R 倍數、部位與回撤限制。
3. 驗證 `S1-B`（首次升息）是否存在獨立的樣本外超額報酬；未驗證前維持停用。
4. 建立策略二空頭規則（若需要）；v2.0 只定義多頭與減碼，未定義新的空頭建倉。
5. 接入並驗證 P1 資料：WGC 央行購金、CFTC COT、上海金溢價、TIC、財政資料。
6. 取得事件日曆與 GPR 資料；驗證事件封鎖期與分支規則。
7. 檢查資料源歷史長度、授權與修訂政策，特別是 HY OAS、期限溢價與央行資料。
8. 回測不同執行方式（T+1 開盤 vs T+1 收盤）與不同成本假設。
9. 決定是否使用選擇權做尾部對沖，以及其成本與保證金規則。
10. 建立每日自動化輸出、資料庫欄位與告警（stale、回撤、資料中斷）。

## 12. 變更記錄

| 版本 | 日期 | 變更 |
| --- | --- | --- |
| v1（skills.md） | 未註明 | 三層架構、三個策略、風險提示 |
| v2.0（本文件） | 2026-12-24 | 三渠道模型、資料字典與 as-of、量化訊號、策略分支、風控與部位規模、regime、衝突決策樹、回測與治理 |

## 13. 參考資料與資料來源

**研究與歷史案例：**

1. [J.P. Morgan Asset Management — Is Gold's Old Playbook Broken?](https://am.jpmorgan.com/ie/en/asset-management/institutional/insights/portfolio-insights/fixed-income/fixed-income-perspectives/is-golds-old-playbook-broken/)
2. [Nasdaq — Why Do Central Banks Buy Gold?](https://www.nasdaq.com/articles/why-do-central-banks-buy-gold)
3. [Bloomberg — Gold Slips as First Fed Rate Increase Since '06 Bolsters Dollar](https://www.bloomberg.com/news/articles/2015-12-17/gold-drops-in-asia-after-fed-announces-liftoff-dollar-advances)
4. [中國網 — 2016 年聯準會持續加息，黃金熊市難言結束](http://finance.china.com.cn/money/nmetal/hjzx/20151228/3517657.shtml)
5. [中國商務部商品價格網 — 2022 年黃金價格走勢概況](https://price.mofcom.gov.cn/article/yjzx/yjbg/gjsczyspjgjcnb/202302/59093.html)

**建議資料源：**

- [FRED — DFII10](https://fred.stlouisfed.org/series/DFII10)／[DGS2](https://fred.stlouisfed.org/series/DGS2)／[DGS10](https://fred.stlouisfed.org/series/DGS10)／[T10YIE](https://fred.stlouisfed.org/series/T10YIE)／[DFF](https://fred.stlouisfed.org/series/DFF)
- [FRED — DTWEXBGS](https://fred.stlouisfed.org/series/DTWEXBGS)／[DCOILWTICO](https://fred.stlouisfed.org/series/DCOILWTICO)／[VIXCLS](https://fred.stlouisfed.org/series/VIXCLS)／[BAMLH0A0HYM2](https://fred.stlouisfed.org/series/BAMLH0A0HYM2)／[THREEFYTP10](https://fred.stlouisfed.org/series/THREEFYTP10)
- [World Gold Council — Goldhub](https://www.gold.org/goldhub)：央行購金、ETF 持倉與流量、供需統計
- [CFTC — Commitments of Traders](https://www.cftc.gov/MarketReports/CommitmentsofTraders/index.htm)
- [IMF — International Financial Statistics](https://data.imf.org/)
- [CME Group — FedWatch](https://www.cmegroup.com/markets/interest-rates/cme-fedwatch-tool.html)
- [Shanghai Gold Exchange](https://en.sge.com.cn/)

## 14. 名詞解釋

| 名詞 | 定義 |
| --- | --- |
| Switch／Drivers／Floor | 三層市場架構：開關（總體與政策）、推手（資金流與技術）、地板（結構性實體需求） |
| 實質利率 | 名目利率減去通膨預期；常用 10 年期 TIPS 殖利率（DFII10） |
| 損益兩平通膨率 | 名目殖利率與實質殖利率之差；常用 T10YIE |
| 期限溢價 | 長天期債券殖利率中超出預期短期利率路徑的部分；常用 ACM 模型 |
| HY OAS | 高收益債選擇權調整利差，衡量信用風險 |
| COT | CFTC 週度持倉報告；觀察 managed money 淨多與 OI |
| ATR | 平均真實波幅，用於停損距離與波動度 |
| R | 以每筆交易初始風險為單位的報酬；+2R 表示賺取兩倍初始風險 |
| Regime | 市場狀態，由一組 flags 定義；不同 regime 下策略適用性不同 |
| Veto | 風控否決條件；觸發時禁止新倉或要求減碼 |
| as-of | 截至某一時點已公布的資料；用於避免前視偏差 |
| proxy | 代理指標；當主要資料不可得時使用，必須明確標記限制 |
| 確認天數 | 訊號連續成立的收盤日數；用於避免反覆切換 |
| 事件封鎖期 | 重大事件前後禁止新倉的期間 |
| DTWEXBGS／DXY | 廣義美元指數／ICE 美元指數；v2.0 主用 DTWEXBGS，兩者不可混用 |
| SGE | 上海黃金交易所；其金價與倫敦金價的溢價可觀察亞洲實體需求 |
| AISC | All-in sustaining cost，礦商維持性總成本，可作長期成本錨 |
| FRA-OIS／換匯基差 | 美元資金市場壓力指標；用於觀察流動性 |
| MOVE | 美債選擇權隱含波動率指數；用於觀察利率波動與風險偏好 |

> 本文件僅為研究與流程框架；所有交易決策與損失風險由使用者自行承擔。
