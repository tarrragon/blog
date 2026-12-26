---
title: "SQLite"
date: 2026-05-13
description: "embedded、單檔案、test / CLI / edge 場景的標準選擇、近年因 Cloudflare D1 / Turso 等服務復興"
weight: 6
tags: ["backend", "database", "vendor", "sqlite", "embedded"]
aliases: ["/backend/01-database/vendors/sqlite/teaching-structure/"]
---

SQLite 是世界上部署最多的 DB（手機、瀏覽器、car、IoT 都有）。傳統定位是 embedded、單檔案與低操作成本資料庫；multi-tenant 網路服務通常會先看 PostgreSQL、MySQL 或 managed SQL。但近年因 Cloudflare D1（serverless SQLite）、Turso（distributed SQLite）、Litestream（SQLite replication）等服務興起，出現「SQLite as production DB」的新場景。

## 教學路線：單檔正式狀態與 local-first

SQLite 服務頁的教學目標是把單機、單檔案、edge、desktop、test fixture 的正式狀態責任說清楚。讀者讀完後要能判斷 SQLite 何時是 production state，何時要轉向 server database、edge KV 或分散式 SQLite 變體。

| 學習段               | 核心問題                                                                          | 對應段落                         |
| -------------------- | --------------------------------------------------------------------------------- | -------------------------------- |
| Embedded state       | 單檔案資料庫如何成為 [source of truth](/backend/knowledge-cards/source-of-truth/) | 定位、適用場景                   |
| Local-first          | device、edge、desktop、test fixture 的責任形狀                                    | 適用場景、案例對照               |
| Writer boundary      | single writer、file lock、WAL 如何決定服務上限                                    | 容量特性、容量規劃要點           |
| Distributed variants | Turso、LiteFS、rqlite、D1 解決哪類同步或 edge 問題                                | 跟其他 vendor 的取捨、章節群結構 |
| 替代路由             | 何時升級 PostgreSQL、MySQL、DynamoDB 或 edge KV                                   | 不適用場景、下一步路由           |

## 定位：單檔案 embedded + 新興分散式 SQLite 生態

SQLite 跟 PostgreSQL / MySQL 承擔不同層級的資料責任：

- 以 function-call API 使用，省掉 server process
- 單一檔案（含 schema、data、index、metadata）
- 無 user / role / connection 概念
- 同 process 同時 read / write 受 file lock 限制

傳統定位：test fixture、CLI tool data store、mobile app（iOS / Android 內建）、edge device。

新興定位：edge serverless（Cloudflare D1）、distributed SQLite（Turso、rqlite）、replicated SQLite（Litestream）。

## 容量特性

**單檔案上限**：

- DB 最大 281 TB（理論）
- 實務上單表 > 100 GB 開始有 vacuum / index 問題

**並發寫**：

- WAL mode：可同時多 reader + 1 writer
- 寫入仍由 single writer boundary 控制
- 寫吞吐受 disk fsync 限制（通常 < 1K WPS）

**並發讀**：

- WAL mode 多 reader 可同時跑
- read-only workload 可以撐高吞吐

**Cross-process / cross-instance**：

- 多個 process / instance 同時寫同一檔案會破壞 single writer boundary
- 需要分散時用 Litestream（replication）或 Turso（distributed）

## 適用場景

**1. Test fixture / CI 用 DB**：

- 整合測試需要的 fixed DB
- 比 spin up PostgreSQL container 快
- 對應 [1.4 Repository Adapter](/backend/01-database/repository-adapter/) 的 contract test 模式

**2. CLI tool / desktop app 內建 store**：

- Chrome / Firefox（cookies、history、bookmark）、Fossil SCM、iOS app
- 省掉 server、單檔案攜帶

**3. Mobile app（iOS / Android）**：

- iOS Core Data 底層用 SQLite
- Android 自帶 SQLite API
- offline-first app 的標準

**4. Single-instance backend（特殊場景）**：

- 流量小 + HA 由備份 / restore / redeploy 流程承擔
- 例：Sidekick / 個人 SaaS / family-scale app
- 配合 Litestream 做 backup / DR

**5. Edge / serverless（新興）**：

- Cloudflare D1：edge SQLite、跟 Workers 整合
- Turso：distributed SQLite、跨 region replication
- 跟傳統 SQLite 不同等級、是 *新的 product*

**6. Embedded device / IoT**：

- 沒網路或要降低 server 依賴
- SQLite 內建、無 external dependency

## 不適用場景

**1. 多 instance / 多 region web service**：

- SQLite 的單檔模型以單 instance writer 為主要邊界
- 替代：PostgreSQL、Aurora、Spanner、CockroachDB

**2. 高寫入吞吐（> 1K WPS）**：

- fsync 限制
- 替代：任何 server-based RDBMS

**3. Multi-user 權限管理**：

- 無 user / role 概念
- 替代：PostgreSQL / MySQL

**4. 跨機器 transaction**：

- SQLite 是 single-machine
- 替代：分散式 SQL

**5. 大規模 production OLTP**：

- 大規模 production OLTP 需要 server database 的 HA、replica、權限與操作邊界
- 替代：MySQL / PostgreSQL / Aurora

## 跟其他 vendor 的取捨

**vs PostgreSQL（作為 test DB）**：

- SQLite：快 spin up、SQL dialect 接近但有差異
- PostgreSQL：跟 production 一致、發現的 bug 真實
- 選 SQLite：speed of iteration、簡單 query
- 選 PostgreSQL：catch production-like bug、PostgreSQL-specific 特性測試

**vs Cloudflare D1**：

- SQLite（local）：單機、自管
- D1：edge serverless、跟 Workers 整合
- 選 SQLite：embedded / CLI / app 場景
- 選 D1：edge web service、跟 Cloudflare 生態整合

**vs Turso（distributed SQLite）**：

- SQLite：單機、單檔案
- Turso：distributed、跨 region replication、SQLite-compatible
- 選 SQLite：simple use case
- 選 Turso：需要 SQLite simplicity + 全球分散

**vs Litestream（replicated SQLite）**：

- SQLite：單檔案
- Litestream：把 SQLite 變成 streaming replicated 到 S3
- 選 Litestream：想要 SQLite simplicity + DR

**vs Firebase / Firestore（mobile app）**：

- SQLite：embedded、offline-first、無 sync
- Firestore：realtime、自動 sync、雲端 store
- 選 SQLite：offline-first、單機
- 選 Firestore：multi-device sync、realtime

## 容量規劃要點

**1. WAL mode 是 production baseline**：

- default journal mode 是 rollback journal（每寫都 lock）
- WAL（Write-Ahead Log）讓多 reader 可同時跑
- `PRAGMA journal_mode = WAL`

**2. fsync 配置**：

- `PRAGMA synchronous = FULL`（durable、慢）
- `PRAGMA synchronous = NORMAL`（faster、少數情況可能掉資料）
- `PRAGMA synchronous = OFF`（最快、不安全）

**3. mmap 加速 read**：

- `PRAGMA mmap_size = 268435456`（256 MB）
- 把 DB 部分內容 mmap 進 RAM、加速 read

**4. Cache size**：

- `PRAGMA cache_size = -64000`（64 MB cache）
- 大 cache 對 read-heavy workload 有幫助

**5. Auto-vacuum**：

- 預設 off、delete 後檔案不縮小
- `PRAGMA auto_vacuum = INCREMENTAL` + 定期 `PRAGMA incremental_vacuum`

## 章節群結構

SQLite 章節群的責任是把單檔正式狀態、embedded process、writer boundary、backup / restore、test fixture、local-first 與 edge SQLite 變體拆成可教學路線。下表列出目前已建立的 deep article、hands-on 與 migration route。

| 層級              | 文件                                                                           | 狀態     | 教學責任                                                                              |
| ----------------- | ------------------------------------------------------------------------------ | -------- | ------------------------------------------------------------------------------------- |
| Core deep         | [File lifecycle / backup boundary](file-lifecycle-backup-boundary/)            | 已有正文 | WAL sidecar、backup API、restore drill、corruption route                              |
| Hands-on          | [Hands-on 操作路線](hands-on/)                                                 | 已有正文 | local file、backup restore、排程備份與還原檢查、WAL busy、migration fixture、換機搬遷 |
| Concurrency       | [WAL concurrency / locking](wal-concurrency-locking/)                          | 已有正文 | single writer、file lock、`SQLITE_BUSY`、checkpoint                                   |
| Performance       | [PRAGMA tuning / performance](pragma-tuning-performance/)                      | 已有正文 | journal、sync、cache、mmap、vacuum 的取捨                                             |
| Migration         | [Schema migration / versioning](schema-migration-versioning/)                  | 已有正文 | app release、schema version、rollback、migration evidence                             |
| Testing           | [Test fixture best practice](test-fixture-best-practice/)                      | 已有正文 | SQLite 測試便利性與 production dialect gap                                            |
| Embedded app      | [Mobile / desktop embedded store](mobile-desktop-embedded-store/)              | 已有正文 | device local state、privacy、backup、app version                                      |
| Sync              | [Local-first sync boundary](local-first-sync-boundary/)                        | 已有正文 | 多裝置同步、conflict、server authority                                                |
| Edge variant      | [D1 / Turso / libSQL comparison](d1-turso-libsql-comparison/)                  | 已有正文 | edge SQLite 產品與 local SQLite 的責任差異                                            |
| Replication       | [Litestream / LiteFS replication](litestream-litefs-replication/)              | 已有正文 | continuous backup、read replica、failover boundary                                    |
| SQL compatibility | [SQL dialect and index limits](sql-dialect-index-limits/)                      | 已有正文 | type affinity、index、constraint、PostgreSQL / MySQL gap                              |
| Operations        | [Observability / runbook](observability-runbook/)                              | 已有正文 | busy errors、WAL growth、backup evidence、incident route                              |
| Migration route   | [SQLite to PostgreSQL](migrate-to-postgresql/)                                 | 已有正文 | 多 tenant、權限、HA、audit 出現時的升級路線                                           |
| Migration route   | [SQLite to D1 / Turso](migrate-to-d1-turso/)                                   | 已有正文 | edge / serverless 化路線                                                              |
| Migration route   | [PostgreSQL to SQLite simplification](migrate-from-postgresql-simplification/) | 已有正文 | single-user / embedded 工具的反向簡化路線                                             |

章節群的讀法是先讀 file lifecycle，再按壓力選 deep article。若問題是 write contention，讀 WAL locking；若問題是測試，讀 test fixture；若問題是 edge / serverless，讀 D1 / Turso comparison；若問題是服務長大，讀 SQLite to PostgreSQL migration。

## 撰寫底稿：章節群的完成標準、撰寫順序與命名

SQLite teaching structure 的核心責任是把 SQLite 從單篇 vendor overview 擴成可教學的服務章節群。PostgreSQL / MySQL 的完整度來自 overview、deep article、migration playbook 與案例路由；SQLite 的完整度也要保留同樣層級，但正文重點要貼合它自己的服務語言：single file、embedded process、writer boundary、backup / restore、test fixture、local-first 與 edge SQLite 變體。

### 完成標準

SQLite 章節群的完成標準是讀者能回答這些問題：SQLite 何時是正式狀態而非臨時檔案、SQLite production 化後要如何處理 WAL、backup、restore、migration、測試與觀測，以及 SQLite 成長後該升到 PostgreSQL / MySQL、Cloudflare D1、Turso / libSQL、Litestream / LiteFS 或 mobile sync。

這份結構的重點是避免把 SQLite 寫成小型 PostgreSQL。SQLite deep article 要先處理檔案、process、filesystem、device、test 與 edge runtime；SQL dialect、index 與 migration 工具只有在這些責任成立後才展開。

### 推薦撰寫順序

撰寫順序要從正式狀態的最低操作責任開始，再逐步擴到應用形狀、edge 變體與 migration。

| 順序 | 文件                                                                                                               | 狀態     | 為什麼排在這裡                                                                           |
| ---- | ------------------------------------------------------------------------------------------------------------------ | -------- | ---------------------------------------------------------------------------------------- |
| 1    | [File lifecycle / backup boundary](/backend/01-database/vendors/sqlite/file-lifecycle-backup-boundary/)            | 已有正文 | 先回答 SQLite 如何成為可恢復的正式狀態                                                   |
| 2    | [WAL concurrency / locking](/backend/01-database/vendors/sqlite/wal-concurrency-locking/)                          | 已有正文 | writer boundary 是 SQLite production 判斷的核心                                          |
| 3    | [PRAGMA tuning / performance](/backend/01-database/vendors/sqlite/pragma-tuning-performance/)                      | 已有正文 | 把 journal、sync、cache、mmap 轉成可驗證的設定                                           |
| 4    | [Schema migration / versioning](/backend/01-database/vendors/sqlite/schema-migration-versioning/)                  | 已有正文 | 單檔案 DB 仍需要版本、rollback 與 app release 配合                                       |
| 5    | [Test fixture best practice](/backend/01-database/vendors/sqlite/test-fixture-best-practice/)                      | 已有正文 | SQLite 最常被語言教材引用，需要明確 production gap                                       |
| 6    | [Mobile / desktop embedded store](/backend/01-database/vendors/sqlite/mobile-desktop-embedded-store/)              | 已有正文 | 說明 device local state、backup、sync 與 privacy 責任                                    |
| 7    | [Local-first sync boundary](/backend/01-database/vendors/sqlite/local-first-sync-boundary/)                        | 已有正文 | 把 single-device SQLite 與 multi-device sync 分開                                        |
| 8    | [D1 / Turso / libSQL comparison](/backend/01-database/vendors/sqlite/d1-turso-libsql-comparison/)                  | 已有正文 | edge SQLite 變體需要獨立比較，和本地 SQLite 分開                                         |
| 9    | [Litestream / LiteFS replication](/backend/01-database/vendors/sqlite/litestream-litefs-replication/)              | 已有正文 | backup / read replica / failover 的語意要跟 multi-write 分開                             |
| 10   | [SQL dialect and index limits](/backend/01-database/vendors/sqlite/sql-dialect-index-limits/)                      | 已有正文 | 對照 PostgreSQL / MySQL 測試與 migration gap                                             |
| 11   | [Observability / runbook](/backend/01-database/vendors/sqlite/observability-runbook/)                              | 已有正文 | 把 SQLite 的低操作成本補成可交接 evidence                                                |
| 12   | [Hands-on 操作路線](/backend/01-database/vendors/sqlite/hands-on/)                                                 | 已有正文 | 把 local file、backup、排程備份與還原檢查、WAL busy、migration fixture、換機搬遷變成演練 |
| 13   | [SQLite to PostgreSQL migration](/backend/01-database/vendors/sqlite/migrate-to-postgresql/)                       | 已有正文 | 多 tenant、權限、HA、schema governance 出現時的主要升級路徑                              |
| 14   | [SQLite to D1 / Turso route](/backend/01-database/vendors/sqlite/migrate-to-d1-turso/)                             | 已有正文 | edge / serverless 化時的 migration route                                                 |
| 15   | [PostgreSQL to SQLite simplification](/backend/01-database/vendors/sqlite/migrate-from-postgresql-simplification/) | 已有正文 | 小型工具、single-user app 或 embedded 需求的反向路徑                                     |

這個順序讓 SQLite 先完成自己的核心語言，再處理相鄰產品。D1、Turso、LiteFS、Litestream 都帶有 SQLite 相容性，但教學上要先問它們承擔的是 backup、replication、edge locality、read replica 還是 distributed write。

### 文件命名規則

SQLite 章節群的檔名用服務責任命名，product-first 命名只留給 D1 / Turso / libSQL 這類 product boundary 本身就是教學主題的文件。

| 類型        | 命名方式                        | 範例                               |
| ----------- | ------------------------------- | ---------------------------------- |
| Core deep   | `{mechanism}-{responsibility}`  | `wal-concurrency-locking.md`       |
| Operation   | `{operation}-{decision-signal}` | `pragma-tuning-performance.md`     |
| Application | `{context}-{state-role}`        | `mobile-desktop-embedded-store.md` |
| Variant     | `{products}-comparison`         | `d1-turso-libsql-comparison.md`    |
| Migration   | `migrate-to-{target}`           | `migrate-to-postgresql.md`         |

### Cross-module 路由

SQLite 章節群要固定連到相鄰的 backend 模組與語言教材。Backup / restore 連到可觀測性平台的 evidence package 與事故處理與復盤的 decision log；test fixture 連到語言教材與 repository adapter；edge / local-first 連到部署平台與網路入口、資安與資料保護；performance tuning 連到效能工程與容量規劃。

| SQLite 議題        | 主要跨模組路由                                                                                                                                                                                                                                             |
| ------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Backup / restore   | [Observability Evidence Package](/backend/04-observability/observability-evidence-package/)、[Incident Decision Log](/backend/08-incident-response/incident-decision-log/)                                                                                 |
| Test fixture       | [Repository Adapter](/backend/01-database/repository-adapter/)、語言教材的 contract test                                                                                                                                                                   |
| Local-first / sync | [Data Protection](/backend/07-security-data-protection/data-protection-and-masking-governance/)、offline / device privacy                                                                                                                                  |
| Edge SQLite        | [Global Distributed OLTP](/backend/01-database/global-distributed-oltp/)、deployment platform、Workers 保留 PostgreSQL 時的 [PostgreSQL Connection Pooler Comparison](/backend/01-database/vendors/postgresql/connection-pooler-comparison/)（Hyperdrive） |
| Performance        | [Bottleneck Localization](/backend/09-performance-capacity/bottleneck-localization/)                                                                                                                                                                       |

### 後續審查點

SQLite 章節群完稿後要特別審查這些偏誤：把 SQLite 過度美化成 production SQL 替代品、把 edge SQLite 產品跟本地 SQLite 混成同一種能力，以及把 test fixture 的便利性誤寫成 production equivalence。

## Anti-recommendation 與升級路由

SQLite 的低操作成本容易讓團隊忽略它的 writer boundary。這一段先說何時維持 SQLite，再說何時升級到 server SQL、edge SQLite 變體或 managed KV。

| 機制 / 路線           | 維持簡單設計的條件                                      | 升級訊號                                               | 主要引用路徑                                                                                                       |
| --------------------- | ------------------------------------------------------- | ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------ |
| Local SQLite          | 單 process、單 writer、資料可用檔案備份保護             | 多 instance 寫入、需要 HA、需要資料層權限              | [Database](/backend/knowledge-cards/database/)、[Source of Truth](/backend/knowledge-cards/source-of-truth/)       |
| WAL + file backup     | read-heavy、寫入量低、RPO 可接受定期 snapshot           | restore 演練失敗、WAL growth 失控、RPO / RTO 變嚴格    | [RPO](/backend/knowledge-cards/rpo/)、[RTO](/backend/knowledge-cards/rto/)                                         |
| Litestream / LiteFS   | 單 primary 寫入清楚、主要需求是 backup 或 read replica  | 需要多地 active write、跨 region transaction           | [Replication Lag](/backend/knowledge-cards/replication-lag/)、[Stale Read](/backend/knowledge-cards/stale-read/)   |
| Cloudflare D1 / Turso | edge / serverless 生態已是主平台                        | SQL 特性、migration、observability 或 vendor 限制卡住  | [1.11 全球分散式 OLTP](/backend/01-database/global-distributed-oltp/)                                              |
| PostgreSQL / MySQL    | application 已進入多服務、多 tenant、權限與備份治理需求 | schema migration、connection、audit 與 failover 成主題 | [PostgreSQL vendor](/backend/01-database/vendors/postgresql/)、[MySQL vendor](/backend/01-database/vendors/mysql/) |

SQLite 的簡單路徑是讓檔案生命週期成為正式操作流程。只要單一 writer、備份、restore、migration 與 file ownership 都能被 runbook 控制，SQLite 可以是正式狀態，而非臨時 cache。

升級到 server SQL 的訊號是操作責任超過檔案邊界。當團隊需要資料庫帳號、權限分層、read replica、線上 schema migration、集中 audit 或跨 instance failover 時，PostgreSQL / MySQL / Aurora 會比繼續包裝 SQLite 更清楚。

## 已知 limitation 與後續路由

SQLite overview 目前已完成服務判斷與章節群正文路由。File lifecycle、WAL locking、PRAGMA tuning、schema migration、test fixture、local-first sync、edge product 差異、observability、hands-on 與 migration route 都已有對應正文；下一輪審查可集中在案例補強、引用精度與跨章重複整理。

## Backlog

格式見 [Backlog 段格式規範](/posts/backlog-format-spec/)。

| 項目                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  | 類型   | 前置條件                 | 規模         |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ | ------------------------ | ------------ |
| FTS5 全文搜尋處理中文：trigram 分詞只對三個字元以上的查詢生效，兩字詞的 `MATCH` 查不到、`LIKE` 退回全表掃描；bigram 自訂分詞與短查詢退回 `LIKE` 的取捨，要實測                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | vendor | 無                       | 中           |
| Go 的 SQLite driver 寫成 vendor deep article：modernc（純 Go、不用 CGO）與 mattn（CGO）的取捨；每條連線各自生效的 PRAGMA 與連線池初始化的通用機制已寫在 pragma-tuning-performance〈連線池新開的連線沒有執行 baseline PRAGMA〉，mattn 與 modernc 的 DSN 寫法與預設 busy timeout 的例子也已寫在那一篇，Go 那一篇連過去，補 driver 預設值的版本查證、設定交易模式的參數（mattn 的 `_txlock` 這類，要查證），以及取擴充錯誤碼的欄位。Go 模組的 `content/programming/go/basic/10-database-access/` 沒有 SQLite driver 頁；modernc 與 mattn 的比較已出現在 `content/devops/monitoring/04-collector/sqlite-performance-baseline.md` 與 `content/llm/04-applications/vector-storage-engineering.md`，照〈同一個工具在兩個模組各有一頁時〉分段 | vendor | 無                       | 中           |
| 附件存成檔案、資料庫只記路徑時的備份與搬遷，寫成 file lifecycle 的延伸段：Litestream 不涵蓋附件資料夾，還原後比對路徑與檔案；小檔直接存 BLOB 時 WAL 與 replica 的增長                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | vendor | 無                       | 中           |
| 換機搬遷改用物件儲存的 replica（S3 相容）實跑一次，補上憑證權限與版本保留的設定，併記大型資料庫的還原時間                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | vendor | 一個可拋棄的 bucket      | 小           |
| litestream-litefs-replication 的 Continuous backup 段仍寫 0.3 的 generation，改成 0.5 的 LTX 與 txid 模型，並在〈Litestream Boundary〉的 runbook 那一句連到換機搬遷演練                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | vendor | 無                       | 小           |
| local-first 的同步範圍：多使用者與分享時拉取查詢的使用者範圍、權限變動讓一列變得看得到或看不到而版本號不變；採用 PowerSync、ElectricSQL 這類同步引擎與自建的取捨                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | vendor | 無                       | 中           |
| 拉取方向那一節（同步 API 的接續標記，server 不限 SQLite）是否拆成 01-database 或 11-api-design 的獨立文章，並在 11-api-design 的 pagination-debate 補反向連結                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | vendor | 無                       | 小           |
| WAL busy reproduction 補先讀後寫的重現步驟：兩條連線、`BEGIN` 先讀再寫拿到 `SQLITE_BUSY_SNAPSHOT` 且等待 0 ms，改成 `BEGIN IMMEDIATE` 之後照 busy timeout 等待；〈Mitigation note〉補交易模式；hands-on 用 sqlite3 CLI 3.51.0、概念文章的量測用 Python 3.14 的 `sqlite3` 模組與 SQLite 3.53.0，兩邊註明版本與介面，做完在 wal-concurrency-locking 的量測表上方連過來                                                                                                                                                                                                                                                                                                                                                                  | vendor | 無                       | 小           |
| 先讀後寫的交易不經過 busy timeout 這件事，同步到同資料夾把 busy timeout 當成 `SQLITE_BUSY` 通用處置的位置：observability-runbook〈Signal inventory〉的成因與訊號（加「先讀後寫的交易用 `BEGIN` 開始」與 BUSY 等待時間分布）、file-lifecycle-backup-boundary〈WAL mode 同時保留 single writer boundary〉表的 `SQLITE_BUSY` 列；local-first-sync-boundary 用 `BEGIN IMMEDIATE` 的理由句改寫（那個交易第一句就是寫入，普通 `BEGIN` 也會序列化）                                                                                                                                                                                                                                                                                          | vendor | 無                       | 小           |
| pragma-tuning-performance〈連線池新開的連線沒有執行 baseline PRAGMA〉的驗證方法（同時持有多條連線、逐條查 PRAGMA）實跑一次，寫成 hands-on 的步驟，概念文章只留機制並連過去                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | vendor | 一個用連線池的範例程式   | 小           |
| 連線範圍的 PRAGMA 在連線池下會漏設，同步到 test-fixture-best-practice 與 sql-dialect-index-limits 寫「每個 test DB open 後跑 `PRAGMA foreign_keys`」的位置；hands-on/local-file-quickstart 第一次用 `BEGIN IMMEDIATE` 的那一段連到 wal-concurrency-locking〈先讀後寫的交易〉                                                                                                                                                                                                                                                                                                                                                                                                                                                          | vendor | 無                       | 小           |
| wal-concurrency-locking〈先讀後寫的交易〉與 01-database 的 transaction-boundary〈Isolation 跟 Retry 的關係〉互連：同一段先讀後寫的程式換成 PostgreSQL 的 Read Committed 是重複寫入、Serializable 是 40001                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | 跨模組 | 無                       | 小           |
| wal-concurrency-locking〈寫入連線池上限一條〉補應用層單一寫入者（goroutine、channel、actor）跟寫入池的關係：交易邊界由寫入者決定、可以把多個請求併成一個交易；`BEGIN CONCURRENT` 只在官方分支與 libSQL / Turso 的新引擎裡，主線沒有（寫之前查證現況）                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | vendor | 查證 libSQL / Turso 現況 | 小           |
| d1-turso-libsql-comparison 的 D1 與 Hyperdrive 分界段補 D1 開啟 read replication（Sessions API）時同樣要處理讀取新鮮度；Decision Route 補 Workers 直連 PostgreSQL（TCP socket、Neon / Supabase 的 HTTP driver）與 Durable Objects（SQLite storage）兩個選項                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | vendor | 查證 Cloudflare 官方文件 | 小           |
| wal-concurrency-locking〈`SQLITE_BUSY` 的第一輪排查〉表的「第一輪處理」欄是祈使清單，改成成因與後果（`docs/rules/writing.md`〈文章被寫成手冊的裝置〉）                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | vendor | 無                       | 小           |
| 本頁〈常見陷阱〉的「多 process / instance 同時寫同檔：corruption」與 wal-concurrency-locking 部署表的「多 process / 同機 local disk 可行」對不上，限定成 network filesystem 或跨機器                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  | vendor | 無                       | 小           |
| 知識卡：Sidecar（旁掛容器），卡內註明與 SQLite 的 sidecar file（`-wal`、`-shm`）是兩個所指                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | 知識卡 | 無                       | 1 張卡（小） |
| migrate-to-postgresql〈Diff Audit〉的 Transaction 列補先讀後寫的審查項：讀與寫在同一個 `BEGIN IMMEDIATE` 交易裡、在 SQLite 上正確的段落，搬到 PostgreSQL 的 `READ COMMITTED` 之後要改寫成約束、列鎖或 `SERIALIZABLE` 加重試，並用兩條連線交錯的測試驗；連到 SQL 分類 SQL.20〈多個交易同時先讀後寫〉                                                                                                                                                                                                                                                                                                                                                                                                                                   | 主章   | 無                       | 小           |
| SQL.20 與 sql-dialect-index-limits 新增節的反向連結與規則同步：migrate-to-postgresql〈Diff Audit〉的 Type、Primary key 列連到 dialect 頁〈同一組值在 SQLite 一般表與 PostgreSQL 上的結果〉與〈寫法對照〉；test-fixture-best-practice〈測試層級〉把先讀後寫的並行不變式從 Repository contract 的「高」拆出來，升級清單加「並行的先讀後寫」並要求在目標引擎上用兩條連線交錯驗；wal-concurrency-locking〈何時維持 SQLite，何時升級〉的升級列與〈SQLite runtime version〉各連到 SQL.20 與 dialect 頁的版本表；本頁第 311 列改成讓 transaction-boundary 連到 SQL.20 當比較的住址，不再另寫一份                                                                                                                                             | 主章   | 無                       | 小           |
| scheduled-backup-and-restore-check 的 NAS 權限限制實跑一次：記帳主機只送出、改由 NAS 拉取（`command=` 加 `rrsync` 唯讀），或 append-only 伺服器接收推送，對照 7.43〈雲端對雲端與異地備份：沒有共用私網時的接法〉，結果寫回那一篇〈未涵蓋的範圍〉的 NAS 權限那一項                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | vendor | 兩台可拋棄的 VM          | 小           |
| litestream-litefs-replication〈Failure Modes〉表加一列「Litestream 程序停止」：`litestream status` 仍印 `ok`、從 replica 還原出的最大 id 落後於正式資料庫，判讀方式是還原比對，連回 scheduled-backup-and-restore-check〈已經用 Litestream 複製的資料庫〉的實測                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | 主章   | 無                       | 小           |

## 案例對照

SQLite 不在 09 case 庫的「規模化 vendor」類別、但作為 *embedded 跟 test* 廣泛使用：

- iOS Core Data：所有 iOS app 的 default DB
- Chrome / Firefox：cookie、history、bookmark
- Fossil SCM：repository metadata 與 application-file use case
- Cloudflare D1：edge serverless（新興 production 場景）
- Turso：distributed SQLite（新興 production 場景）

## 常見陷阱

- **default journal mode 不改 WAL**：read 跟 write 互相 block、performance 差
- **多 process / instance 同時寫同檔**：corruption
- **delete 後檔案沒縮小**：忘了 vacuum
- **synchronous=OFF 給 production**：power loss 可能掉資料
- **把 busy timeout 當成所有 `SQLITE_BUSY` 的處置**：先讀後寫的交易不經過 busy timeout，0 ms 就回傳 `database is locked`（[先讀後寫的交易](/backend/01-database/vendors/sqlite/wal-concurrency-locking/)）
- **只對連線池的第一條連線執行 PRAGMA**：之後新開的連線外鍵檢查關閉、busy timeout 回到 driver 預設值（[PRAGMA tuning 的連線池踩雷](/backend/01-database/vendors/sqlite/pragma-tuning-performance/)）
- **SQLite 跟 PostgreSQL 行為差異測試不足**：SQLite test 過、PostgreSQL production 出 bug（特別是 date / time、NULL 處理、type coercion）

## 下一步路由

- 完整 T1 對照：[01-database vendors index](/backend/01-database/vendors/)
- 平行：[PostgreSQL vendor](/backend/01-database/vendors/postgresql/) / [MySQL vendor](/backend/01-database/vendors/mysql/)（production server-based RDBMS）
- 上游：[1.4 Repository Adapter](/backend/01-database/repository-adapter/)（test fixture 模式）
- 操作：[SQLite Hands-on](/backend/01-database/vendors/sqlite/hands-on/)（local file、backup restore、每日備份與每週還原檢查的排程腳本、WAL busy reproduction、migration fixture、D1 / Turso preview、以 Litestream 換機搬遷、Litestream 還原內容的驗證）
- 深入：[SQLite file lifecycle 與 backup boundary](/backend/01-database/vendors/sqlite/file-lifecycle-backup-boundary/)（WAL、backup、restore、file ownership）
- 官方：[SQLite Documentation](https://sqlite.org/docs.html)、[Litestream](https://litestream.io/)、[Turso](https://turso.tech/)、[Cloudflare D1](https://developers.cloudflare.com/d1/)
