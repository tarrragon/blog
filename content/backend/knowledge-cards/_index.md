---
title: "Knowledge Cards"
tags: ["前置知識卡片", "Knowledge Cards"]
date: 2026-04-23
description: "用原子化卡片整理後端服務選型前需要理解的 domain knowhow"
weight: -1
---

前置知識卡片的核心目標是把後端服務中的高密度術語拆成可獨立閱讀的 domain knowhow。服務選型文章會使用 broker、consumer lag、dead-letter、replay、降級、停機、readiness 等詞彙；這些詞彙背後都包含產品後果、操作責任與排障方式。

這個模組先建立共同語言。每張卡片只處理一個知識節點，並用「跟其他概念的關係、可觀察訊號、接近真實網路服務的例子、判斷條件與後果」說明它在後端系統中的角色。

## 術語建卡標準

知識卡片的建卡標準是術語是否承擔理解成本與判斷成本，核心重點在它如何影響服務理解，而非只看它是否已經在多篇文章重複出現。讀者如果缺少某個名詞的服務語意，就會難以理解服務路徑、風險邊界、artifact 欄位或下一步決策，這個名詞就值得建卡。

適合建卡的術語通常有三個特徵：第一，它超過單純字面翻譯，並包含服務責任、操作條件或失敗代價；第二，讀者若缺少它就難以理解服務路徑、風險邊界或下一步決策，例如 validation query、rollback window、fallback read；第三，它可以被獨立說明成「跟其他概念的關係、可觀察訊號、例子、判斷條件與後果」。出現頻率與是否影響實作判斷都可以當補充訊號，但不參與「是否要建卡」的必要判斷標準。

不適合建卡的是過度寬泛、沒有明確服務責任的詞。若名詞只是文章中的普通形容詞、單一欄位值、或只能在該句子內成立，優先在正文補清楚，不硬拆成卡片。

## 資料與一致性

| 卡片                                                                                                 | 核心問題                                                   | 常見出現位置                               |
| ---------------------------------------------------------------------------------------------------- | ---------------------------------------------------------- | ------------------------------------------ |
| [Database](/backend/knowledge-cards/database/)                                                       | 正式狀態如何保存、查詢與保護                               | source of truth、transaction、backup       |
| [Data Repair](/backend/knowledge-cards/data-repair/)                                                 | 已確認的資料差異如何安全修復                               | reconciliation、dry-run、audit             |
| [Source of Truth](/backend/knowledge-cards/source-of-truth/)                                         | 哪個位置承擔正式資料判斷                                   | database、cache、search index              |
| [Search Index](/backend/knowledge-cards/search-index/)                                               | 搜尋體驗如何有獨立讀取模型                                 | full-text、filter、ranking                 |
| [Full-Text Search](/backend/knowledge-cards/full-text-search/)                                       | 文本檢索如何支援關鍵字與相關性排序                         | search、documents、catalog                 |
| [Facet Query](/backend/knowledge-cards/facet-query/)                                                 | 搜尋結果如何提供可篩選聚合維度                             | filter、aggregation、UX                    |
| [Object Storage](/backend/knowledge-cards/object-storage/)                                           | 大型檔案如何保存與控管生命週期                             | upload、export、backup                     |
| [Event Log](/backend/knowledge-cards/event-log/)                                                     | 歷史事件如何保存與重播                                     | replay、audit、projection                  |
| [Read Model](/backend/knowledge-cards/read-model/)                                                   | 查詢需求如何有獨立讀取資料形狀                             | projection、query model                    |
| [Projection](/backend/knowledge-cards/projection/)                                                   | 來源資料如何轉換成查詢視圖                                 | events、materialized view                  |
| [資料生命週期](/backend/knowledge-cards/data-lifecycle/)                                             | 資料如何建立、保留、封存與刪除                             | retention、audit、export                   |
| [資料不一致](/backend/knowledge-cards/data-inconsistency/)                                           | 多份資料暫時不同步時如何辨識與修復                         | cache、replica、eventual consistency       |
| [ORM（Object-Relational Mapping）](/backend/knowledge-cards/orm/)                                    | 把表對映成類別、把方法串接翻成 SQL 的產生器                | database、persistence、n+1                 |
| [SQL Injection（SQL 注入）](/backend/knowledge-cards/sql-injection/)                                 | 值拼進 SQL 字串時輸入如何被當成 SQL 執行                   | placeholder、security                      |
| [Prepared Statement（預先解析的查詢）](/backend/knowledge-cards/prepared-statement/)                 | 預先解析的查詢綁在哪條連線、和連線池代理怎麼衝突           | pgx、PgBouncer、plan cache                 |
| [Soft Delete（軟刪除）](/backend/knowledge-cards/soft-delete/)                                       | 刪除改成加標記之後哪些路徑看得到已刪除的資料               | deleted_at、ORM、unique                    |
| [Connection Leak（連線洩漏）](/backend/knowledge-cards/connection-leak/)                             | 借了連線沒有還時池怎麼被佔滿                               | connection pool、rows、idle in transaction |
| [Transaction Propagation（交易傳遞）](/backend/knowledge-cards/transaction-propagation/)             | 交易物件怎麼傳到每個資料存取呼叫                           | repository、savepoint、unit of work        |
| [Query Log（SQL 語句記錄）](/backend/knowledge-cards/query-log/)                                     | 應用程式端與資料庫端的語句記錄各記到什麼                   | ORM、log_statement、N+1                    |
| [Transaction（交易）](/backend/knowledge-cards/transaction/)                                         | 一組資料變更如何一起成功或一起撤銷（交易回滾）             | database、commit、rollback                 |
| [Transaction Boundary](/backend/knowledge-cards/transaction-boundary/)                               | 哪些變更要一起成功或回復                                   | database、unit of work                     |
| [Migration](/backend/knowledge-cards/migration/)                                                     | 系統如何從舊狀態受控移到新狀態                             | release、cutover、backfill                 |
| [Schema Migration](/backend/knowledge-cards/schema-migration/)                                       | 資料庫結構如何隨版本安全演進                               | release、rollback、migration               |
| [Expand / Contract](/backend/knowledge-cards/expand-contract/)                                       | 先擴充相容面再收斂舊路徑的遷移做法                         | schema migration、online migration         |
| [Schema Drift](/backend/knowledge-cards/schema-drift/)                                               | 資料庫實際 schema 跟 migration 歷史不一致                  | hotfix、alembic check、migrate dev         |
| [Transactional DDL](/backend/knowledge-cards/transactional-ddl/)                                     | DDL 能不能在交易裡跟寫入一起退回                           | migration 失敗、PostgreSQL、MySQL          |
| [Migration Gate](/backend/knowledge-cards/migration-gate/)                                           | 遷移流程如何決定能否進入下一階段                           | backfill、correctness check                |
| [Mapping Table](/backend/knowledge-cards/mapping-table/)                                             | 舊資料語意如何明確對應到新語意                             | migration、backfill、validation            |
| [Validation Query](/backend/knowledge-cards/validation-query/)                                       | 查詢如何證明資料語意是否一致                               | migration、evidence package                |
| [Read Compatibility](/backend/knowledge-cards/read-compatibility/)                                   | 讀取路徑如何同時支援新舊語意                               | expand、cutover、fallback read             |
| [Fallback Read](/backend/knowledge-cards/fallback-read/)                                             | 切換失敗時如何暫時回到舊讀取語意                           | cutover、rollback window                   |
| [Cutover Window](/backend/knowledge-cards/cutover-window/)                                           | 正式切換如何被時間窗與訊號框住                             | cutover、release gate                      |
| [Release Gate](/backend/knowledge-cards/release-gate/)                                               | 變更如何在正式釋出前通過或阻擋                             | error budget、migration、review            |
| [Gate Decision](/backend/knowledge-cards/gate-decision/)                                             | gate 如何把證據轉成下一步決策                              | release gate、rollout                      |
| [Go/No-Go](/backend/knowledge-cards/go-no-go/)                                                       | 不可逆變更前的固定時點如何分票放行                         | gate decision、cutover                     |
| [Rollback Rehearsal](/backend/knowledge-cards/rollback-rehearsal/)                                   | 回滾流程如何在正式事故前演練                               | rollback strategy、migration               |
| [Rollback Window](/backend/knowledge-cards/rollback-window/)                                         | 變更後還能用哪種方式回退或改路線                           | cutover、rollback strategy                 |
| [Rollback Condition](/backend/knowledge-cards/rollback-condition/)                                   | 決策後何時要撤回、回退或改路線                             | incident decision、rollback                |
| [Fail-forward](/backend/knowledge-cards/fail-forward/)                                               | 舊狀態已失效時如何受控前進修復                             | rollback window、incident decision         |
| [Stop Condition](/backend/knowledge-cards/stop-condition/)                                           | 何時必須暫停、回退或改路線                                 | release gate、incident decision            |
| [Isolation Level](/backend/knowledge-cards/isolation-level/)                                         | 並發交易彼此看見哪些資料                                   | transaction、lock、retry                   |
| [Connection Pool](/backend/knowledge-cards/connection-pool/)                                         | application 如何限制下游連線壓力                           | database、Redis、broker                    |
| [Database Sharding](/backend/knowledge-cards/database-sharding/)                                     | 資料庫如何依 shard key 分散與路由                          | Vitess、Citus、tenant key                  |
| [Write-Ahead Log](/backend/knowledge-cards/write-ahead-log/)                                         | 寫入如何先記 log 再合併以支援復原                          | WAL、checkpoint、recovery                  |
| [Single Writer Model](/backend/knowledge-cards/single-writer-model/)                                 | 寫入如何被序列化成單一路徑                                 | SQLite、primary lease、容量上限            |
| [Embedded Database](/backend/knowledge-cards/embedded-database/)                                     | 資料庫如何隨 application process 運作                      | SQLite、檔案生命週期、本地儲存             |
| [Metadata Lock](/backend/knowledge-cards/metadata-lock/)                                             | DDL 與既有交易如何在 schema 層互相阻塞                     | ALTER、長交易、DDL window                  |
| [Lock Queue](/backend/knowledge-cards/lock-queue/)                                                   | 等鎖的請求怎麼排隊、DDL 後面的查詢為什麼也要等             | ALTER、lock_timeout、pg_stat_activity      |
| [Table Partitioning](/backend/knowledge-cards/table-partitioning/)                                   | 大表如何在單庫內拆成多個分區                               | range/list/hash、pruning、retention        |
| [Partial Index（部分索引）](/backend/knowledge-cards/partial-index/)                                 | 索引如何只收表裡的一小類列                                 | 排除大宗資料、列表查詢、條件推導           |
| [Table Bloat（表膨脹與 VACUUM）](/backend/knowledge-cards/table-bloat/)                              | 舊版本的列如何累積、清理與縮回                             | autovacuum、VACUUM FULL、大批改寫          |
| [Read-Write Split](/backend/knowledge-cards/read-write-split/)                                       | 讀寫流量如何分流到 primary 與 replica                      | proxy、replica lag、read-after-write       |
| [Transaction Pooling](/backend/knowledge-cards/transaction-pooling/)                                 | 連線如何只綁定單一 transaction                             | pooler、session state、SET LOCAL           |
| [Document Store](/backend/knowledge-cards/document-store/)                                           | 資料如何以 JSON 文件與彈性 schema 存取                     | JSON、巢狀結構、index                      |
| [Local-First](/backend/knowledge-cards/local-first/)                                                 | 資料如何本機優先並離線可用                                 | 離線、多端同步、行動 app                   |
| [Read-After-Write Consistency](/backend/knowledge-cards/read-after-write/)                           | 寫入後能否立即讀到該筆寫入                                 | primary、lag guard、session                |
| [Type Affinity](/backend/knowledge-cards/type-affinity/)                                             | SQLite 欄位型別如何是傾向而非硬約束                        | SQLite、storage class、STRICT              |
| [Delimited String Round-Trip（分隔字串往返）](/backend/knowledge-cards/delimited-string-round-trip/) | 多值欄位接成字串再切回清單時，含分隔字元的值怎麼被切成兩個 | 多值欄位、CSV、chip                        |
| [Consistency Level](/backend/knowledge-cards/consistency-level/)                                     | 讀寫一致性語意有哪些可選層級                               | strong、bounded、eventual                  |
| [Linearizability](/backend/knowledge-cards/linearizability/)                                         | 操作如何看起來在單一全域順序即時生效                       | 強一致、共識、read-after-write             |
| [External Consistency](/backend/knowledge-cards/external-consistency/)                               | 交易可見順序如何對齊外部真實時間                           | Spanner、commit timestamp                  |
| [Eventual Consistency](/backend/knowledge-cards/eventual-consistency/)                               | 短暫不一致如何最終收斂到同一狀態                           | replica、cache、跨區複製                   |
| [Bounded Staleness](/backend/knowledge-cards/bounded-staleness/)                                     | 資料落後的上限如何被量化                                   | replica lag、一致性 SLA                    |
| [Session Consistency](/backend/knowledge-cards/session-consistency/)                                 | 同一工作階段內如何維持讀寫一致                             | session、sticky read                       |
| [Stale Read](/backend/knowledge-cards/stale-read/)                                                   | 讀到舊版本資料的條件是什麼                                 | replica lag、cache                         |
| [Freshness Token](/backend/knowledge-cards/freshness-token/)                                         | 寫入之後如何保證下一次讀看得到                             | DB + cache、版本 token                     |
| [Follower Read](/backend/knowledge-cards/follower-read/)                                             | 從不參與提交的副本讀取的代價是什麼                         | closed timestamp、低延遲讀                 |
| [CAP Theorem](/backend/knowledge-cards/cap/)                                                         | 網路分區時一致性與可用性如何取捨                           | 分散式、分區容忍                           |
| [PACELC](/backend/knowledge-cards/pacelc/)                                                           | 正常時段的延遲與一致性如何取捨                             | CAP 之外、latency                          |
| [Quorum](/backend/knowledge-cards/quorum/)                                                           | 多數同意如何成為提交與讀取的門檻                           | Raft、replica set                          |
| [Cross-Region Quorum](/backend/knowledge-cards/cross-region-quorum/)                                 | 跨區投票副本如何決定提交延遲的下限                         | multi-region、RTT                          |
| [Consensus Protocol](/backend/knowledge-cards/consensus-protocol/)                                   | 節點如何在不可靠網路下對單一決策達成一致                   | Raft、Paxos                                |
| [Leader Election](/backend/knowledge-cards/leader-election/)                                         | 獨佔工作如何選出單一主節點                                 | Raft、lease、failover                      |
| [Leaseholder](/backend/knowledge-cards/leaseholder/)                                                 | 每個 range 的讀寫入口由誰承擔                              | 分散式 SQL、Raft leader                    |
| [Commit Wait](/backend/knowledge-cards/commit-wait/)                                                 | 提交順序如何用等待換取真實時間對齊                         | Spanner、TrueTime                          |
| [TrueTime](/backend/knowledge-cards/truetime/)                                                       | 時間的不確定性如何被界定                                   | Spanner、時鐘上界                          |
| [Hybrid Logical Clock](/backend/knowledge-cards/hybrid-logical-clock/)                               | 事件時間戳如何兼顧物理與邏輯順序                           | HLC、max offset                            |
| [Serialization Failure](/backend/knowledge-cards/serialization-failure/)                             | 序列化衝突如何被回報與重試                                 | SERIALIZABLE、40001                        |
| [Distributed Lock](/backend/knowledge-cards/distributed-lock/)                                       | 跨機器互斥如何在持有者失效時收回                           | lease、Redis、etcd                         |
| [Advisory Lock（建議鎖）](/backend/knowledge-cards/advisory-lock/)                                   | 資料庫裡由應用程式定義意義的鎖、和連線池的交互             | 排程互斥、PostgreSQL、連線池               |
| [Row Lock（列鎖）](/backend/knowledge-cards/row-lock/)                                               | 交易替讀到或改到的列上的鎖、等待與跳過                     | 工作佇列認領、等待、死結                   |
| [MVCC（多版本並行控制）](/backend/knowledge-cards/mvcc/)                                             | 每一列保留多個版本、讀取依快照挑版本                       | 讀不擋寫、快照、vacuum                     |
| [Check-then-act（先讀後寫）](/backend/knowledge-cards/check-then-act/)                               | 先讀資料再依結果寫入的交易形狀與它的保護方式               | 單一寫入者、約束、列鎖                     |
| [Lost Update（遺失更新）](/backend/knowledge-cards/lost-update/)                                     | 兩個交易寫同一筆資料、後寫的蓋掉先寫的                     | 先讀後寫、帶條件的單句更新                 |
| [Write Skew（寫入偏斜）](/backend/knowledge-cards/write-skew/)                                       | 兩筆寫入各自合法、合起來違反條件                           | SERIALIZABLE、排除約束                     |
| [Snapshot Isolation（快照隔離）](/backend/knowledge-cards/snapshot-isolation/)                       | 整個交易讀同一份快照、同列寫入先提交者勝                   | REPEATABLE READ、SSI、40001                |
| [Fencing Token](/backend/knowledge-cards/fencing-token/)                                             | 過期持鎖者的寫入如何被下游拒絕                             | 單調遞增 token、資料層                     |
| [Distributed SQL](/backend/knowledge-cards/distributed-sql/)                                         | SQL 與交易語意如何延伸到多節點                             | CockroachDB、Spanner                       |
| [Global OLTP](/backend/knowledge-cards/global-oltp/)                                                 | 跨地理區域維持交易一致性的代價是什麼                       | multi-region、延遲預算                     |
| [Range Sharding](/backend/knowledge-cards/range-sharding/)                                           | key space 如何自動切分與合併                               | range、split、merge                        |
| [Composite Partition Key](/backend/knowledge-cards/composite-partition-key/)                         | 單一熱點 key 如何拆到多個物理分片                          | 熱點、fan-out 讀取                         |
| [Interleaved Table](/backend/knowledge-cards/interleaved-table/)                                     | 父子資料如何物理交錯以避免跨分片 JOIN                      | Spanner、locality                          |
| [Request Unit](/backend/knowledge-cards/request-unit/)                                               | 容量如何被抽象成單一計價單位                               | Cosmos DB、RU                              |
| [Data Residency](/backend/knowledge-cards/data-residency/)                                           | 資料留在哪個地理邊界由誰決定                               | 合規、跨境複製                             |
| [Materialized View](/backend/knowledge-cards/materialized-view/)                                     | 查詢結果如何預先計算並儲存                                 | projection、read model                     |
| [CQRS](/backend/knowledge-cards/cqrs/)                                                               | 讀寫責任在什麼條件下該分離                                 | read model、projection                     |
| [Event Sourcing](/backend/knowledge-cards/event-sourcing/)                                           | 事件流如何取代可變狀態成為正式紀錄                         | append-only、replay                        |
| [Lambda Architecture（批次層與即時層）](/backend/knowledge-cards/lambda-architecture/)               | 即時累加與依原始事件重算的兩份統計如何分工                 | speed layer、batch layer、Redis 即時計數   |
| [Saga](/backend/knowledge-cards/saga/)                                                               | 跨服務事務如何用補償序列取代 atomic                        | 補償交易、最終一致                         |
| [Connection Pooler](/backend/knowledge-cards/connection-pooler/)                                     | 連線數放大如何在應用與資料庫之間收斂                       | pgbouncer、水平擴展                        |
| [GUC（PostgreSQL 的設定參數）](/backend/knowledge-cards/guc/)                                        | 一條連線看到的參數值取自設定檔、資料庫、角色還是連線       | TimeZone、pg_settings、ALTER DATABASE SET  |

## 快取與流量

| 卡片                                                                                           | 核心問題                                          | 常見出現位置                   |
| ---------------------------------------------------------------------------------------------- | ------------------------------------------------- | ------------------------------ |
| [Timeout](/backend/knowledge-cards/timeout/)                                                   | 單一步驟最久可以等待多久                          | API、database、broker          |
| [Freshness Window](/backend/knowledge-cards/freshness-window/)                                 | 各資料類型可容忍多久的不新鮮                      | cache-aside、TTL、rollback     |
| [Origin Protection](/backend/knowledge-cards/origin-protection/)                               | 快取失效時後端如何不被打垮                        | stampede、singleflight、TTL    |
| [Cache Key Versioning](/backend/knowledge-cards/cache-key-versioning/)                         | key schema 演進如何不互踩                         | migration、相容窗口            |
| [Cache Serialization Migration](/backend/knowledge-cards/cache-serialization-migration/)       | 快取序列化格式如何安全換版                        | dual-format、rollback          |
| [Deadline](/backend/knowledge-cards/deadline/)                                                 | 整體操作何時必須完成                              | request、job、workflow         |
| [Exponential Backoff](/backend/knowledge-cards/exponential-backoff/)                           | 重試間隔如何逐步拉長                              | retry、API、worker             |
| [Jitter](/backend/knowledge-cards/jitter/)                                                     | 如何分散同步重試與排程尖峰                        | retry、TTL、reconnect          |
| [Retry Storm](/backend/knowledge-cards/retry-storm/)                                           | 大量重試如何放大下游壓力                          | timeout、dependency failure    |
| [Thundering Herd](/backend/knowledge-cards/thundering-herd/)                                   | 大量工作同時醒來如何形成尖峰                      | reconnect、cache、lock         |
| [Transient Failure](/backend/knowledge-cards/transient-failure/)                               | 暫時性故障如何影響重試與告警                      | network、failover、timeout     |
| [Partial Failure](/backend/knowledge-cards/partial-failure/)                                   | 局部失效時如何保留整體可用性                      | distributed system、fallback   |
| [Cascading Failure](/backend/knowledge-cards/cascading-failure/)                               | 局部故障如何擴散成整體故障                        | dependency、retry、pool        |
| [Metastable Failure（負載退去後仍停在失效狀態）](/backend/knowledge-cards/metastable-failure/) | 尖峰過去之後服務為什麼仍不恢復                    | retry、cache 冷啟動、負載卸除  |
| [Correlated Failure](/backend/knowledge-cards/correlated-failure/)                             | 以為獨立的元件共享隱藏觸發器一起壞                | 冗餘、失效域、shared trigger   |
| [Load Shedding](/backend/knowledge-cards/load-shedding/)                                       | 過載時如何主動拒絕低優先工作                      | overload、priority             |
| [Admission Control](/backend/knowledge-cards/admission-control/)                               | 開賣或湧入時如何決定誰能進入、何時進入            | waiting room、waitlist         |
| [Token Bucket](/backend/knowledge-cards/token-bucket/)                                         | 如何用配額與補充速率控制流量                      | rate limit、retry budget       |
| [Dependency Isolation](/backend/knowledge-cards/dependency-isolation/)                         | 如何避免單一下游耗盡共享資源                      | pool、queue、dependency        |
| [Bulkhead](/backend/knowledge-cards/bulkhead/)                                                 | 如何用資源分艙限制故障擴散                        | worker、tenant、pool           |
| [In-Process Channel](/backend/knowledge-cards/in-process-channel/)                             | 單一 process 內如何傳遞工作或訊號                 | channel、local queue           |
| [Local Worker](/backend/knowledge-cards/local-worker/)                                         | 同 process 背景工作的責任與邊界                   | background task、shutdown      |
| [Worker Pool](/backend/knowledge-cards/worker-pool/)                                           | 如何限制同時處理量                                | worker、background job         |
| [HTTP Client](/backend/knowledge-cards/http-client/)                                           | 呼叫外部 HTTP 依賴時如何管理資源                  | API、dependency                |
| [Webhook](/backend/knowledge-cards/webhook/)                                                   | 外部系統回呼事件如何驗證與處理                    | callback、signature、retry     |
| [WebSocket](/backend/knowledge-cards/websocket/)                                               | 長連線雙向即時通訊如何運作                        | chat、presence、push           |
| [Server-Sent Events (SSE)](/backend/knowledge-cards/sse/)                                      | HTTP 單向事件串流如何推送更新                     | notification、progress         |
| [Stream Pipeline](/backend/knowledge-cards/stream-pipeline/)                                   | 連續資料流如何管理吞吐與 backpressure             | stream、CDC、ETL               |
| [Throughput](/backend/knowledge-cards/throughput/)                                             | 單位時間內可處理多少工作                          | load test、queue、broker       |
| [Buffer](/backend/knowledge-cards/buffer/)                                                     | 暫存空間如何吸收短暫速度差                        | queue、socket、cache           |
| [Queue](/backend/knowledge-cards/queue/)                                                       | 等待處理的工作如何形成容量邊界                    | producer、consumer、backlog    |
| [Socket](/backend/knowledge-cards/socket/)                                                     | 網路連線如何成為資料讀寫與資源邊界                | network、connection、timeout   |
| [Fallback](/backend/knowledge-cards/fallback/)                                                 | 主要路徑失敗時使用什麼替代結果                    | degradation、circuit breaker   |
| [Fail Fast](/backend/knowledge-cards/fail-fast/)                                               | 已知會失敗時如何快速回應                          | circuit breaker、validation    |
| [Retry Budget](/backend/knowledge-cards/retry-budget/)                                         | 重試量如何受整體容量限制                          | retry、SLO、token bucket       |
| [Cache Aside](/backend/knowledge-cards/cache-aside/)                                           | application 如何讀快取與正式來源                  | Redis、read path               |
| [Cache Hit / Miss](/backend/knowledge-cards/cache-hit-miss/)                                   | 讀取是否命中快取                                  | cache、database pressure       |
| [Cache Hit Rate](/backend/knowledge-cards/cache-hit-rate/)                                     | 命中比例如何衡量快取效益                          | dashboard、capacity            |
| [Cache Warmup](/backend/knowledge-cards/cache-warmup/)                                         | 正式流量前如何預先載入快取                        | deployment、event              |
| [Cache Prefetching](/backend/knowledge-cards/cache-prefetching/)                               | 如何在資料被需要前預先載入                        | user flow、hot data            |
| [Cold Start](/backend/knowledge-cards/cold-start/)                                             | 新 instance 或空快取如何造成延遲                  | autoscaling、readiness         |
| [Write-Through Cache](/backend/knowledge-cards/write-through-cache/)                           | 寫入時如何同步更新快取                            | write path、freshness          |
| [Write-Behind Cache](/backend/knowledge-cards/write-behind-cache/)                             | 先寫緩衝層再非同步持久化的風險                    | analytics、buffer              |
| [Stale Data](/backend/knowledge-cards/stale-data/)                                             | 過期資料如何影響產品結果                          | cache、replica                 |
| [Soft TTL](/backend/knowledge-cards/soft-ttl/)                                                 | 進入刷新期後如何短暫使用舊資料                    | stampede、refresh              |
| [Singleflight](/backend/knowledge-cards/singleflight/)                                         | 相同工作如何合併成一次下游請求                    | cache miss、hot key            |
| [TTL](/backend/knowledge-cards/ttl/)                                                           | 資料何時自動過期                                  | cache、session、presence       |
| [Eviction](/backend/knowledge-cards/eviction/)                                                 | 容量不足時哪些資料會被淘汰                        | Redis、local cache、CDN        |
| [快取失效策略](/backend/knowledge-cards/cache-invalidation/)                                   | 快取資料何時更新、刪除或重建                      | Redis、CDN、多層快取           |
| [Hot Key](/backend/knowledge-cards/hot-key/)                                                   | 少數 key 如何形成容量瓶頸                         | Redis、partition、counter      |
| [Cache Stampede](/backend/knowledge-cards/cache-stampede/)                                     | 快取同時 miss 如何壓垮正式來源                    | hot key、TTL、database         |
| [Rate Limit](/backend/knowledge-cards/rate-limit/)                                             | 如何限制主體在一段時間內的資源使用量              | API、tenant、worker            |
| [Backpressure](/backend/knowledge-cards/backpressure/)                                         | 下游變慢時如何讓上游放慢                          | queue、worker、stream          |
| [Buffer Pool](/backend/knowledge-cards/buffer-pool/)                                           | 資料庫如何用記憶體快取磁碟頁                      | InnoDB、shared buffers、命中率 |
| [Cache Penetration](/backend/knowledge-cards/cache-penetration/)                               | 必定不存在的 key 如何繞過快取打到源站             | 穿透、origin 負載              |
| [Negative Cache](/backend/knowledge-cards/negative-cache/)                                     | 查無此 key 的結果如何也被快取一小段時間           | 穿透防護、短 TTL               |
| [Cache Tag Purge](/backend/knowledge-cards/cache-tag-purge/)                                   | 多個關聯資源如何被一次批量失效                    | CDN、surrogate key             |
| [Stale-While-Revalidate](/backend/knowledge-cards/stale-while-revalidate/)                     | 過期後如何先回舊版再背景更新                      | HTTP cache-control             |
| [Stale-If-Error](/backend/knowledge-cards/stale-if-error/)                                     | 源站出錯時如何用舊版頂著                          | HTTP cache-control、降級       |
| [Cache-Control](/backend/knowledge-cards/cache-control/)                                       | 回應能被誰保存、保存多久、使用前要不要先問 origin | HTTP 快取、CDN、瀏覽器         |
| [Vary](/backend/knowledge-cards/vary/)                                                         | 同一個網址的回應如何依請求標頭分開保存            | 快取鍵、壓縮、命中率           |
| [Heuristic Freshness](/backend/knowledge-cards/heuristic-freshness/)                           | 沒寫期限的回應快取如何自己估保存時間              | 301、改版沒生效、Last-Modified |

## 入口與部署

| 卡片                                                                                       | 核心問題                                 | 常見出現位置                            |
| ------------------------------------------------------------------------------------------ | ---------------------------------------- | --------------------------------------- |
| [Service Endpoint](/backend/knowledge-cards/endpoint/)                                     | 服務入口如何被路由與存取                 | API、service discovery、internal        |
| [Public API Endpoint](/backend/knowledge-cards/public-api-endpoint/)                       | 面向 client 的穩定對外入口               | product API、SDK、client                |
| [API Gateway](/backend/knowledge-cards/api-gateway/)                                       | 外部流量如何集中路由、驗證與轉發         | auth、rate limit、routing、request id   |
| [Request Routing](/backend/knowledge-cards/request-routing/)                               | 入口流量如何分派到不同服務或版本         | host、path、tenant、version             |
| [Admin Endpoint](/backend/knowledge-cards/admin-endpoint/)                                 | 高權限管理入口如何被隔離與稽核           | admin、backoffice、control plane        |
| [Diagnostic Endpoint](/backend/knowledge-cards/diagnostic-endpoint/)                       | health、readiness 與 debug 入口          | liveness、probe、metrics snapshot       |
| [Internal Endpoint](/backend/knowledge-cards/internal-endpoint/)                           | 服務內部通訊入口如何受控                 | service-to-service、control plane       |
| [Container](/backend/knowledge-cards/container/)                                           | 服務如何被包裝成可交付單位               | image、runtime、CI、Kubernetes          |
| [Container-per-Service（一容器一職責）](/backend/knowledge-cards/container-per-service/)   | 一個系統為何拆成多個 container 而非全塞  | web / app / db、PID 1、編排前提         |
| [QEMU binfmt Emulation（跨架構模擬）](/backend/knowledge-cards/qemu-binfmt-emulation/)     | 非原生架構的 image 怎麼被模擬跑起來      | arm64、amd64、buildx、exec format error |
| [Immutable Image（不可變映像）](/backend/knowledge-cards/immutable-image/)                 | image 改不了、升級是 build 新的          | digest、tag、rollback、可重現           |
| [Load Balancer](/backend/knowledge-cards/load-balancer/)                                   | 流量如何分散、排空與導向健康節點         | ingress、draining、rolling update       |
| [Draining](/backend/knowledge-cards/draining/)                                             | 服務如何先停新流量再完成既有工作         | rolling update、shutdown、cutover       |
| [Sticky Session](/backend/knowledge-cards/sticky-session/)                                 | 同一 client 如何維持命中同一實例         | session affinity、load balancer         |
| [Idle Timeout](/backend/knowledge-cards/idle-timeout/)                                     | 連線或會話多久沒活動後要回收             | socket、load balancer、proxy            |
| [Health Check](/backend/knowledge-cards/health-check/)                                     | 平台如何快速判斷服務狀態                 | load balancer、probe、diagnostic        |
| [Resource Limit](/backend/knowledge-cards/resource-limit/)                                 | 服務可用的 CPU / memory 上限如何影響行為 | container、scheduler、runtime           |
| [Probe](/backend/knowledge-cards/probe/)                                                   | 平台如何判斷存活與接流量條件             | readiness、liveness、startup            |
| [Config Rollout](/backend/knowledge-cards/config-rollout/)                                 | 設定如何安全下發到運作中的服務實例       | feature flag、secret、runtime config    |
| [Runtime Config](/backend/knowledge-cards/runtime-config/)                                 | 執行時設定如何被讀取、組合與覆寫         | env var、secret、feature flag           |
| [Canary Release](/backend/knowledge-cards/canary-release/)                                 | 新版本流量如何分批放行                   | 部署策略、stop condition                |
| [Serverless](/backend/knowledge-cards/serverless/)                                         | 執行環境與擴縮交給平台的邊界在哪         | 按用量計費、冷啟動                      |
| [BaaS（Backend as a Service）](/backend/knowledge-cards/baas/)                             | 認證與資料存取如何由前端 SDK 直連        | 現成模組、前端直連                      |
| [Startup Probe](/backend/knowledge-cards/startup-probe/)                                   | 慢啟動服務如何避免被過早重啟             | Kubernetes、liveness                    |
| [Pod](/backend/knowledge-cards/pod/)                                                       | Kubernetes 排程與執行的最小單位是什麼    | 容器、ReplicaSet、Deployment            |
| [Kubernetes Service](/backend/knowledge-cards/kubernetes-service/)                         | 一組會換 IP 的 Pod 如何有固定入口        | ClusterIP、EndpointSlice、DNS           |
| [Ingress](/backend/knowledge-cards/ingress/)                                               | 叢集外 HTTP 流量如何依網域與路徑分流     | Ingress controller、Gateway API         |
| [Control Loop（控制迴圈）](/backend/knowledge-cards/control-loop/)                         | 期望狀態如何被持續比對與修正             | 宣告式、reconcile、Kubernetes           |
| [Namespace（命名空間）](/backend/knowledge-cards/namespace/)                               | 叢集裡的物件名稱如何劃分範圍             | kube-system、default、-n                |
| [Taint 與 Toleration](/backend/knowledge-cards/taint-and-toleration/)                      | 節點如何擋下或趕走 Pod、Pod 如何容忍     | NotReady、驅逐、300 秒                  |
| [Kubernetes RBAC（角色型存取控制）](/backend/knowledge-cards/kubernetes-rbac/)             | 誰能對叢集裡的哪些物件做什麼             | Role、binding、動詞與資源               |
| [Pod Security Admission（Pod 安全准入）](/backend/knowledge-cards/pod-security-admission/) | 建出來的 Pod 能帶哪些安全設定            | privileged / baseline / restricted      |
| [Privileged Container（特權容器）](/backend/knowledge-cards/privileged-container/)         | 拿掉容器隔離之後能對節點做什麼           | 節點 root、kubectl debug、Autopilot     |
| [Static Stability](/backend/knowledge-cards/static-stability/)                             | 控制面失效時資料面如何繼續服務           | 已知好配置、降級                        |
| [Cell-Based Architecture](/backend/knowledge-cards/cell-based-architecture/)               | 系統如何切成互相隔離的 cell              | blast radius、隔離                      |
| [Outbound Tunnel](/backend/knowledge-cards/outbound-tunnel/)                               | 出站連線如何轉成可達入口                 | 反向隧道、NAT 後方                      |
| [Modular Monolith](/backend/knowledge-cards/modular-monolith/)                             | 單一部署單位如何維持模組邊界             | 架構折衷、拆分前                        |
| [Strangler Fig Pattern](/backend/knowledge-cards/strangler-fig/)                           | 舊系統如何在共存中逐步下架               | 漸進替換、系統遷移                      |

## 通訊協定

| 卡片                                                                             | 核心問題                              | 常見出現位置                       |
| -------------------------------------------------------------------------------- | ------------------------------------- | ---------------------------------- |
| [Communication Protocol](/backend/knowledge-cards/protocol/)                     | 不同系統如何對齊資料交換與錯誤語意    | request/response、message、webhook |
| [Request/Response Protocol](/backend/knowledge-cards/request-response-protocol/) | 同步呼叫如何對齊互動規則              | HTTP API、gRPC、RPC                |
| [Message Protocol](/backend/knowledge-cards/message-protocol/)                   | queue / stream 訊息如何對齊格式與語意 | event、job、delivery               |
| [Webhook Protocol](/backend/knowledge-cards/webhook-protocol/)                   | 外部回呼如何對齊簽章與 payload        | callback、signature、retry         |

## API 對外契約

對外 API 的承諾邊界——對外契約的語意：版本與退場、重試與冪等、翻頁、限流、錯誤格式、以及消費者本身的形態與可協調度。

| 卡片                                                                             | 核心問題                                              | 常見出現位置                 |
| -------------------------------------------------------------------------------- | ----------------------------------------------------- | ---------------------------- |
| [Idempotency Key](/backend/knowledge-cards/idempotency-key/)                     | 重試安全用什麼機制對外承諾                            | Stripe、retry、409           |
| [Pagination Cursor](/backend/knowledge-cards/pagination-cursor/)                 | 接續標記的不透明性算承諾還是逃生門                    | keyset、collection API       |
| [Cursor](/backend/knowledge-cards/cursor/)                                       | cursor 指的是畫面游標、查詢結果的讀取物件還是接續標記 | 譯名、資料庫用戶端、分頁 API |
| [Deprecation Lifecycle](/backend/knowledge-cards/deprecation-lifecycle/)         | API 退場如何分階段承諾                                | sunset header、brownout      |
| [Rate Limit Contract](/backend/knowledge-cards/rate-limit-contract/)             | 被限流後消費者能依賴什麼邊界                          | 429、Retry-After             |
| [No-Versioning](/backend/knowledge-cards/no-versioning/)                         | 拿掉版本識別碼要換來什麼前提                          | hypermedia、versionless      |
| [Problem Details](/backend/knowledge-cards/problem-details/)                     | 採現成錯誤格式附帶哪兩項設計條款                      | RFC 9457、problem+json       |
| [API Consumer Shape](/backend/knowledge-cards/api-consumer-shape/)               | 「消費者」指的是哪一種對象                            | 版本退場、中介層失明         |
| [Consumer Coordinability](/backend/knowledge-cards/consumer-coordinability/)     | 「可協調」的四項成立條件                              | 遷移計畫、支援窗口           |
| [Minimum Supported Version](/backend/knowledge-cards/minimum-supported-version/) | 如何讓舊版行動 App 停止使用                           | 強制更新、版本回報           |
| [Remote Config](/backend/knowledge-cards/remote-config/)                         | 已安裝的 App 如何不經更新改變行為                     | 讀取間隔、內建預設值、多版本 |
| [BFF](/backend/knowledge-cards/bff/)                                             | 特定客戶端的聚合責任放在哪一層                        | 聚合、客戶端專屬後端         |

## 邊界與治理

| 卡片                                                                                   | 核心問題                                       | 常見出現位置                                                              |
| -------------------------------------------------------------------------------------- | ---------------------------------------------- | ------------------------------------------------------------------------- |
| [Boundary Contract](/backend/knowledge-cards/contract/)                                | 邊界兩端如何維持一致約定                       | API contract、deployment contract、queue contract、load balancer contract |
| [API Contract](/backend/knowledge-cards/api-contract/)                                 | request / response 如何維持相容                | client、SDK、public API                                                   |
| [Hyrum's Law](/backend/knowledge-cards/hyrums-law/)                                    | 一切可觀察行為終將被依賴、實際契約大於承諾     | message 被 parse、欄位順序、timing                                        |
| [Deployment Contract](/backend/knowledge-cards/deployment-contract/)                   | application 與 platform 如何對齊生命週期       | readiness、shutdown、rollout                                              |
| [Queue Contract](/backend/knowledge-cards/queue-contract/)                             | producer / broker / consumer 如何對齊交付語意  | ack、retry、DLQ、redelivery                                               |
| [Load Balancer Contract](/backend/knowledge-cards/load-balancer-contract/)             | 服務與流量入口如何對齊健康與切流               | health check、draining、idle timeout                                      |
| [Integration Adapter](/backend/knowledge-cards/adapter/)                               | 外部系統如何轉成內部需要的形狀                 | repository、payment、notification                                         |
| [Repository Adapter](/backend/knowledge-cards/repository-adapter/)                     | 持久化存取如何對齊應用模型                     | SQL、transaction、row mapping                                             |
| [Provider Adapter](/backend/knowledge-cards/provider-adapter/)                         | 第三方服務如何被包裝成穩定介面                 | payment、email、SMS、storage                                              |
| [Notification Adapter](/backend/knowledge-cards/notification-adapter/)                 | 通知通道如何轉成外部發送格式                   | email、push、webhook                                                      |
| [Request Middleware](/backend/knowledge-cards/middleware/)                             | 共通請求處理如何放在邊界上                     | auth、logging、tracing、validation                                        |
| [Authentication Middleware](/backend/knowledge-cards/authentication-middleware/)       | 請求進入前如何驗證身份                         | token、session、signature                                                 |
| [Authorization Middleware](/backend/knowledge-cards/authorization-middleware/)         | 請求進入前如何判斷權限                         | role、tenant、resource owner                                              |
| [Observability Middleware](/backend/knowledge-cards/observability-middleware/)         | 請求如何補上觀測欄位                           | request id、trace context                                                 |
| [Security Middleware](/backend/knowledge-cards/security-middleware/)                   | 請求如何套用共通安全控制                       | rate limit、redaction                                                     |
| [Validation Middleware](/backend/knowledge-cards/validation-middleware/)               | 請求如何先做共通驗證                           | schema、header、payload shape                                             |
| [Vendor Lock-In](/backend/knowledge-cards/vendor-lock-in/)                             | 供應商 API 滲入程式碼如何造成退出成本          | adapter、exit route、選型                                                 |
| [Capability Outsourcing Depth](/backend/knowledge-cards/capability-outsourcing-depth/) | 外包一塊能力的三種深度如何決定控制權與遷出代價 | managed 基礎設施、feature SaaS、BaaS bundle                               |
| [Control Plane](/backend/knowledge-cards/control-plane/)                               | 策略、配置與路由決策由哪一層下發               | 控制面、資料面分離                                                        |
| [Security Control Domain](/backend/knowledge-cards/security-control-domain/)           | 一條資安風險的防守責任歸給哪一類控制           | 控制面、主責歸屬、與 control plane 同名不同義                             |
| [Management Plane](/backend/knowledge-cards/management-plane/)                         | 管理入口如何與業務流量分離                     | 高權限、管理端點                                                          |
| [Federation](/backend/knowledge-cards/federation/)                                     | 跨系統的信任與授權如何交換                     | OIDC、跨組織身分                                                          |
| [Ownership](/backend/knowledge-cards/ownership/)                                       | 問題與決策責任如何固定到角色                   | owner、交接                                                               |

## 訊息與事件

| 卡片                                                                               | 核心問題                                    | 常見出現位置                       |
| ---------------------------------------------------------------------------------- | ------------------------------------------- | ---------------------------------- |
| [Broker](/backend/knowledge-cards/broker/)                                         | 訊息離開單一 process 後由誰保存、路由與交付 | queue、event、worker、stream       |
| [Topic](/backend/knowledge-cards/topic/)                                           | 事件如何依主題分流給不同訂閱者              | broker、event、stream              |
| [Pub/Sub](/backend/knowledge-cards/pub-sub/)                                       | 訊息如何即時分發給多個訂閱者                | realtime、notification、broadcast  |
| [Fan-out](/backend/knowledge-cards/fan-out/)                                       | 單一事件如何同時送到多個下游                | topic、subscription、event flow    |
| [Durable Queue](/backend/knowledge-cards/durable-queue/)                           | 工作如何在故障後仍可被處理                  | persistence、ack/nack、retry       |
| [Reliability Boundary](/backend/knowledge-cards/reliability-boundary/)             | 系統在哪些邊界內承諾可恢復傳遞              | request、process、service boundary |
| [Offline Catch-up](/backend/knowledge-cards/offline-catchup/)                      | 離線期間漏失事件如何補齊                    | websocket、sync、reconnect         |
| [Strong Reliability](/backend/knowledge-cards/strong-reliability/)                 | 關鍵事件如何達到高可靠路徑                  | payment、inventory、audit          |
| [Routing Rule](/backend/knowledge-cards/routing-rule/)                             | 訊息如何依規則進入不同處理路徑              | broker、queue、priority            |
| [Producer](/backend/knowledge-cards/producer/)                                     | 誰把工作、事件或資料送入處理路徑            | queue、broker、stream              |
| [Consumer](/backend/knowledge-cards/consumer/)                                     | 誰取得等待處理的工作並產生結果              | queue、worker、side effect         |
| [Prefetch](/backend/knowledge-cards/prefetch/)                                     | consumer 一次可持有多少未確認訊息           | broker、consumer tuning            |
| [In-Flight Message](/backend/knowledge-cards/in-flight-message/)                   | 訊息已交給 consumer 但尚未完成              | consumer、shutdown                 |
| [Unacked Message](/backend/knowledge-cards/unacked-message/)                       | broker 尚未收到 consumer 確認的訊息         | queue health、prefetch             |
| [Ack / Nack](/backend/knowledge-cards/ack-nack/)                                   | consumer 如何回報處理結果                   | broker、retry、DLQ                 |
| [Redelivery](/backend/knowledge-cards/redelivery/)                                 | broker 重新投遞訊息時如何保持安全           | at-least-once、idempotency         |
| [Requeue](/backend/knowledge-cards/requeue/)                                       | 處理失敗訊息如何重新排回 queue              | retry、nack                        |
| [Redelivery Loop](/backend/knowledge-cards/redelivery-loop/)                       | 同一訊息反覆投遞失敗如何消耗容量            | poison message、DLQ                |
| [Poison Message](/backend/knowledge-cards/poison-message/)                         | 特定訊息內容如何穩定造成失敗                | DLQ、schema                        |
| [Queue Depth](/backend/knowledge-cards/queue-depth/)                               | queue 中等待處理的訊息數                    | backlog、capacity                  |
| [Publisher Confirm](/backend/knowledge-cards/publisher-confirm/)                   | producer 如何確認 broker 已接收訊息         | publish、outbox                    |
| [Message Persistence](/backend/knowledge-cards/message-persistence/)               | 訊息是否落盤保存                            | durability、cost                   |
| [Delivery Mode](/backend/knowledge-cards/delivery-mode/)                           | 投遞模式如何影響可靠性與延遲                | broker、event semantics            |
| [Delivery Semantics](/backend/knowledge-cards/delivery-semantics/)                 | 事件投遞承諾如何決定補償策略                | retry、idempotency、replay         |
| [Consumer Capacity](/backend/knowledge-cards/consumer-capacity/)                   | consumer 群組每秒能處理多少工作             | lag、scaling                       |
| [Competing Consumers](/backend/knowledge-cards/competing-consumers/)               | 多個 consumer 如何共同處理同一 queue        | worker、throughput                 |
| [Consumer Group](/backend/knowledge-cards/consumer-group/)                         | 多個 consumer 如何共同分攤 stream           | Kafka、Redis Streams               |
| [Partition](/backend/knowledge-cards/partition/)                                   | 事件流如何切成可並行處理片段                | ordering、hot key                  |
| [Offset](/backend/knowledge-cards/offset/)                                         | consumer 在事件流中的讀取位置               | replay、checkpoint                 |
| [Retention](/backend/knowledge-cards/retention/)                                   | 資料或事件保留多久                          | stream、log、audit                 |
| [Retry Policy](/backend/knowledge-cards/retry-policy/)                             | 失敗後何時再試、何時停止                    | timeout、broker、API               |
| [Consumer Lag](/backend/knowledge-cards/consumer-lag/)                             | consumer 處理速度落後多少                   | queue health、capacity、alert      |
| [Dead-Letter Queue](/backend/knowledge-cards/dead-letter-queue/)                   | 多次處理失敗的訊息如何隔離與診斷            | retry、poison message、incident    |
| [Replay Runbook](/backend/knowledge-cards/replay-runbook/)                         | 事件重放時如何控制範圍、順序與副作用        | migration、事故復原、補資料        |
| [重複投遞](/backend/knowledge-cards/duplicate-delivery/)                           | 同一個工作被處理多次時如何保持結果穩定      | at-least-once、idempotency         |
| [Idempotency](/backend/knowledge-cards/idempotency/)                               | 同一操作多次執行時如何保持結果穩定          | retry、payment、worker             |
| [Outbox Pattern](/backend/knowledge-cards/outbox-pattern/)                         | 資料變更與事件發布如何維持一致              | transaction、broker                |
| [Exactly-Once](/backend/knowledge-cards/exactly-once/)                             | 剛好處理一次的承諾代價是什麼                | 去重、冪等處理                     |
| [Processing Semantics](/backend/knowledge-cards/processing-semantics/)             | 投遞成功與業務結果正確如何分開              | consumer、副作用                   |
| [Recovery Semantics](/backend/knowledge-cards/recovery-semantics/)                 | 處理失敗後如何 replay 與補償重建狀態        | checkpoint、replay                 |
| [Replay Window](/backend/knowledge-cards/replay-window/)                           | 事件可重播的範圍由什麼決定                  | retention、offset                  |
| [Visibility Timeout](/backend/knowledge-cards/visibility-timeout/)                 | 訊息被取走後多久對其他 consumer 不可見      | SQS、重新投遞                      |
| [Consumer Pause](/backend/knowledge-cards/consumer-pause/)                         | 暫停消費如何當成止血手段                    | 事故控制、副作用                   |
| [DLQ Drain](/backend/knowledge-cards/dlq-drain/)                                   | 累積的死信如何受控排空                      | dead-letter、重處理                |
| [Poison-Message Quarantine](/backend/knowledge-cards/poison-message-quarantine/)   | 毒訊息如何從主處理路徑隔離                  | 隔離、正常訊息前進                 |
| [Event Schema Compatibility](/backend/knowledge-cards/event-schema-compatibility/) | schema 演進時新舊兩端如何互通               | 相容性等級、registry               |
| [In-Flight Work](/backend/knowledge-cards/in-flight/)                              | 已接收未完成的工作量如何被量化              | 背壓、佇列深度                     |

## 遷移與資料同步

| 卡片                                                                                 | 核心問題                                    | 常見出現位置                   |
| ------------------------------------------------------------------------------------ | ------------------------------------------- | ------------------------------ |
| [Online Migration](/backend/knowledge-cards/online-migration/)                       | 服務持續接流量時如何遷移資料                | database、release              |
| [Cutover / Switchover](/backend/knowledge-cards/cutover-switchover/)                 | 正式流量如何切到新路徑                      | migration、feature flag        |
| [Fallback Plan](/backend/knowledge-cards/fallback-plan/)                             | 變更失敗時如何回到可接受狀態                | release、migration             |
| [Change Data Capture](/backend/knowledge-cards/change-data-capture/)                 | 資料變更如何被捕捉並傳送                    | CDC、event stream              |
| [Replication Lag](/backend/knowledge-cards/replication-lag/)                         | 副本落後正式來源多久                        | replica、read model            |
| [Checkpoint](/backend/knowledge-cards/checkpoint/)                                   | 長流程如何記錄可恢復進度                    | backfill、consumer             |
| [Backfill](/backend/knowledge-cards/backfill/)                                       | 既有資料如何補上新欄位或新狀態              | migration、repair              |
| [Dual Write](/backend/knowledge-cards/dual-write/)                                   | 同一變更同時寫兩個系統的風險                | migration、split service       |
| [Shadow Read](/backend/knowledge-cards/shadow-read/)                                 | 正式讀舊路徑時如何暗中比對新路徑            | cutover、validation            |
| [Correctness Check](/backend/knowledge-cards/correctness-check/)                     | 新舊結果如何依規則比對                      | migration、refactor            |
| [Coverage vs Completion Rate](/backend/knowledge-cards/coverage-vs-completion-rate/) | 同一個百分比的分母由誰列舉                  | 完成率、覆蓋率、獨立來源       |
| [Data Completeness](/backend/knowledge-cards/data-completeness/)                     | 資料是否完整到足以支持目標用途              | migration、audit               |
| [Data Reconciliation](/backend/knowledge-cards/data-reconciliation/)                 | 多來源差異如何比對與修復                    | payment、eventual consistency  |
| [Replication Slot](/backend/knowledge-cards/replication-slot/)                       | 邏輯複製如何追蹤進度並保留 WAL              | CDC、slot lag、磁碟壓力        |
| [Conflict Resolution](/backend/knowledge-cards/conflict-resolution/)                 | 並發或離線寫入衝突如何合併                  | LWW、欄位合併、CRDT            |
| [Logical Replication](/backend/knowledge-cards/logical-replication/)                 | row-level 變更如何以表為粒度複製            | physical、CDC、跨版本          |
| [Replica Identity](/backend/knowledge-cards/replica-identity/)                       | 變更事件如何帶穩定 key 以套用 update/delete | CDC、primary key、row image    |
| [GTID](/backend/knowledge-cards/gtid/)                                               | 複製進度如何用全域交易識別碼表示            | replication、failover、binlog  |
| [Replication Channel](/backend/knowledge-cards/replication-channel/)                 | 多來源複製如何用獨立通道隔離                | multi-source、per-channel lag  |
| [Tombstone](/backend/knowledge-cards/tombstone/)                                     | 刪除如何用標記跨副本與裝置傳播              | delete propagation、sync、CRDT |
| [Parallel Run（並行期）](/backend/knowledge-cards/parallel-run/)                     | 舊系統仍是正式紀錄時新系統如何運轉          | 單向同步、唯讀驗證             |

## 可觀測性與可靠性

| 卡片                                                                                                             | 核心問題                                     | 常見出現位置                                      |
| ---------------------------------------------------------------------------------------------------------------- | -------------------------------------------- | ------------------------------------------------- |
| [Log](/backend/knowledge-cards/log/)                                                                             | 單一事件如何留下可搜尋的上下文               | incident、debug、audit                            |
| [Out-of-Band Signal](/backend/knowledge-cards/out-of-band-signal/)                                               | 生產棧全掛時還有什麼訊號活著                 | watchdog、status page、shared fate                |
| [Failure Domain（失效域）](/backend/knowledge-cards/failure-domain/)                                             | 哪些元件會因為同一個原因一起停掉             | 冗餘、監控位置、correlated failure                |
| [Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/)                                      | 系統停掉發不出告警時由誰發現                 | Watchdog、healthchecks、排程工作                  |
| [Synthetic Monitoring（合成監控）](/backend/knowledge-cards/synthetic-monitoring/)                               | 使用者從外面連不連得到服務                   | 外部探測、blackbox_exporter、RUM                  |
| [White-box and Black-box Monitoring（白箱與黑箱監控）](/backend/knowledge-cards/white-box-black-box-monitoring/) | 監控讀內部狀態還是看外部行為                 | blackbox_exporter、症狀與原因                     |
| [Shared Responsibility Model（責任分擔模型）](/backend/knowledge-cards/shared-responsibility-model/)             | 雲端業者與使用者各自處理哪些故障與攻擊       | IaaS、DDoS、WAF、自動擴充                         |
| [Log Schema](/backend/knowledge-cards/log-schema/)                                                               | log 欄位如何支援搜尋與關聯                   | structured log、incident                          |
| [Metrics](/backend/knowledge-cards/metrics/)                                                                     | 指標如何描述趨勢、容量與健康                 | Prometheus、dashboard                             |
| [Histogram](/backend/knowledge-cards/histogram/)                                                                 | 如何用分桶統計延遲與分布                     | latency、SLO                                      |
| [Bucket](/backend/knowledge-cards/bucket/)                                                                       | histogram 分桶如何影響解析度                 | metrics、cost                                     |
| [Percentile](/backend/knowledge-cards/percentile/)                                                               | p95 / p99 如何描述長尾延遲                   | latency、UX                                       |
| [Metric Cardinality](/backend/knowledge-cards/metric-cardinality/)                                               | label 組合數如何影響成本                     | metrics、storage、query                           |
| [Trace](/backend/knowledge-cards/trace/)                                                                         | 跨服務流程如何重建路徑與耗時                 | tracing、dependency                               |
| [Trace Context](/backend/knowledge-cards/trace-context/)                                                         | 跨服務 request 如何串起路徑                  | tracing、OpenTelemetry                            |
| [Trace ID](/backend/knowledge-cards/trace-id/)                                                                   | 同一條 trace 的識別碼                        | tracing、log correlation                          |
| [Span](/backend/knowledge-cards/span/)                                                                           | trace 中一段工作如何記錄耗時                 | tracing、dependency                               |
| [Correlation ID](/backend/knowledge-cards/correlation-id/)                                                       | 跨事件與跨服務如何關聯業務流程               | order、payment、queue                             |
| [Request ID](/backend/knowledge-cards/request-id/)                                                               | 單次 request 如何被追蹤                      | API、support                                      |
| [Dashboard](/backend/knowledge-cards/dashboard/)                                                                 | 多個觀測訊號如何組成服務狀態畫面             | incident、capacity、SLO                           |
| [SLI / SLO](/backend/knowledge-cards/sli-slo/)                                                                   | 服務品質如何連到產品承諾                     | alert、incident、error budget                     |
| [Error Budget](/backend/knowledge-cards/error-budget/)                                                           | SLO 允許的失敗額度如何決策                   | release、reliability                              |
| [Burn Rate](/backend/knowledge-cards/burn-rate/)                                                                 | error budget 消耗速度如何告警                | SLO alert                                         |
| [Sampling](/backend/knowledge-cards/sampling/)                                                                   | 如何抽樣觀測資料以控制成本                   | trace、log                                        |
| [Alert](/backend/knowledge-cards/alert/)                                                                         | 服務症狀如何轉成可行動通知                   | on-call、SLO、incident                            |
| [Runbook](/backend/knowledge-cards/runbook/)                                                                     | 事故判斷與操作步驟如何標準化                 | on-call、incident、replay                         |
| [Alert Runbook](/backend/knowledge-cards/alert-runbook/)                                                         | 告警如何連到可執行排障流程                   | on-call、dashboard                                |
| [Symptom-Based Alert](/backend/knowledge-cards/symptom-based-alert/)                                             | 告警如何優先偵測產品症狀                     | SLO、on-call                                      |
| [Runbook Link](/backend/knowledge-cards/runbook-link/)                                                           | 告警如何直接連到處理流程                     | alert、dashboard                                  |
| [Alert Fatigue](/backend/knowledge-cards/alert-fatigue/)                                                         | 低品質告警如何降低反應品質                   | on-call、alert policy                             |
| [Alert Inhibition（告警抑制）](/backend/knowledge-cards/alert-inhibition/)                                       | 原因成立時如何壓下它造成的症狀告警           | Alertmanager、inhibit_rules、分組                 |
| [Alert Silence（告警靜音）](/backend/knowledge-cards/alert-silence/)                                             | 維護期間如何暫停告警通知、靜音過期前藏住什麼 | Alertmanager、amtool、開班檢查                    |
| [降級](/backend/knowledge-cards/degradation/)                                                                    | 服務部分能力失效時如何保留核心功能           | failover、fallback、capacity                      |
| [Circuit Breaker](/backend/knowledge-cards/circuit-breaker/)                                                     | 下游持續失敗時如何暫停呼叫                   | timeout、fallback、degradation                    |
| [Failover](/backend/knowledge-cards/failover/)                                                                   | 主要路徑失效時如何切到備援                   | HA、region、provider                              |
| [Autoscaling](/backend/knowledge-cards/autoscaling/)                                                             | 容量如何依指標自動擴縮                       | HPA、capacity、traffic burst                      |
| [Rolling Update](/backend/knowledge-cards/rolling-update/)                                                       | 版本如何逐批替換並維持可用                   | deployment、release                               |
| [Service Registry](/backend/knowledge-cards/service-registry/)                                                   | 服務實例如何被註冊、維護與摘除               | heartbeat、TTL、metadata                          |
| [Service Discovery](/backend/knowledge-cards/service-discovery/)                                                 | 服務實例如何被查找與路由                     | registry、DNS、load balancing                     |
| [停機](/backend/knowledge-cards/downtime/)                                                                       | 服務中斷時要先保護哪些產品結果               | incident、SLO、deployment                         |
| [Readiness](/backend/knowledge-cards/readiness/)                                                                 | instance 何時可以安全接收流量                | Kubernetes、load balancer、rollout                |
| [Liveness](/backend/knowledge-cards/health-check-liveness/)                                                      | 平台如何判斷 process 是否仍然存活            | Kubernetes、systemd                               |
| [Graceful Shutdown](/backend/knowledge-cards/graceful-shutdown/)                                                 | instance 停止前如何排空流量與保存狀態        | deployment、worker、long connection               |
| [Recording Rule](/backend/knowledge-cards/recording-rule/)                                                       | 聚合計算如何從查詢時推到寫入時               | Prometheus、預聚合                                |
| [Rollup / Downsampling](/backend/knowledge-cards/rollup/)                                                        | 時序資料如何隨時間降低精度                   | 保留期、儲存成本                                  |
| [Storage Tiering](/backend/knowledge-cards/storage-tiering/)                                                     | 資料如何按熱度分層儲存                       | 查詢速度、成本                                    |
| [Resiliency Matrix](/backend/knowledge-cards/resiliency-matrix/)                                                 | 每個失敗模式的防護狀態如何被盤點             | 交叉矩陣、驗證覆蓋                                |
| [Fuzz Test](/backend/knowledge-cards/fuzz-test/)                                                                 | 解析器與邊界處理如何用隨機輸入驗證           | 變異輸入、健壯性                                  |
| [Toil](/backend/knowledge-cards/toil/)                                                                           | 重複且無永久價值的工作如何成為治理對象       | 自動化、值班負荷                                  |
| [Relabeling（標籤改寫）](/backend/knowledge-cards/relabeling/)                                                   | 讀取對象與指標的標籤在哪個時間點被改寫或丟掉 | relabel_configs、__meta_*、metric_relabel_configs |

## 效能工程與容量規劃

| 卡片                                                                                    | 核心問題                                       | 常見出現位置                               |
| --------------------------------------------------------------------------------------- | ---------------------------------------------- | ------------------------------------------ |
| [Little's Law](/backend/knowledge-cards/little-law/)                                    | 並發、到達率、逗留時間如何相互推導             | capacity、saturation、SLO                  |
| [Flame Graph](/backend/knowledge-cards/flame-graph/)                                    | profile 結果如何視覺化定位熱點                 | profiling、bottleneck、CPU                 |
| [Universal Scalability Law](/backend/knowledge-cards/universal-scalability-law/)        | 擴容到某點後吞吐反而下降的數學原因             | scalability、coordinator、consensus        |
| [Saturation Point](/backend/knowledge-cards/saturation-point/)                          | latency 進入指數成長的臨界流量                 | knee、capacity、headroom                   |
| [Step Change（步階變化）](/backend/knowledge-cards/step-change/)                        | 一次跳到新值的改變與逐步累積的改變各用什麼偵測 | 趨勢外推、基準比對、變更事件               |
| [USE Method](/backend/knowledge-cards/use-method/)                                      | 資源層 Utilization / Saturation / Errors       | bottleneck、resource、capacity             |
| [RED Method](/backend/knowledge-cards/red-method/)                                      | 請求層 Rate / Errors / Duration                | SLO、latency、request                      |
| [Prometheus Exporter（指標轉接程式）](/backend/knowledge-cards/prometheus-exporter/)    | 不會自己輸出指標的系統如何被 Prometheus 讀到   | node_exporter、cAdvisor、scrape            |
| [Load Average（負載平均）](/backend/knowledge-cards/load-average/)                      | 主機有沒有在排隊、除以核心數怎麼讀             | uptime、node_load1、虛擬機                 |
| [CPU Steal Time（被虛擬化層拿走的 CPU 時間）](/backend/knowledge-cards/cpu-steal-time/) | 雲端虛擬機被其他租戶搶走的 CPU 時間            | hypervisor、noisy neighbor、可突發機型     |
| [cgroup（控制群組）](/backend/knowledge-cards/cgroup/)                                  | 容器的用量統計與資源限制建立在哪裡             | cpu.max、memory.max、cAdvisor              |
| [Workload Model](/backend/knowledge-cards/workload-model/)                              | production traffic shape 如何量化重播          | load test、capacity、forecast              |
| [Open / Closed Workload Model](/backend/knowledge-cards/open-closed-workload-model/)    | 壓測依到達率還是同時線上人數送出請求           | injection、coordinated omission、knee      |
| [Load Generator Saturation](/backend/knowledge-cards/load-generator-saturation/)        | 瓶頸在受測服務還是在施壓端                     | injector、GC、ulimit                       |
| [TLS Handshake 的成本](/backend/knowledge-cards/tls-handshake-cost/)                    | 建一條新連線的延遲與 CPU 成本、重用攤平多少    | Connect Time、keep-alive、TLS 終結層       |
| [Gevent Monkey Patching](/backend/knowledge-cards/gevent-monkey-patching/)              | Locust 的 worker 為何被 C 擴充的 I/O 卡住      | greenlet、psycopg2、--processes            |
| [Tail Latency](/backend/knowledge-cards/tail-latency/)                                  | p99 / p999 為何比平均更能反映 saturation       | SLO、GC、cross-zone                        |
| [Hot Partition](/backend/knowledge-cards/hot-partition/)                                | 單一 partition 流量過熱、名義容量達不到        | DynamoDB、partition key、saturation        |
| [Peak Forecast](/backend/knowledge-cards/peak-forecast/)                                | 預期峰值如何預測 — 容量公式輸入                | capacity、event、growth                    |
| [Headroom Budget](/backend/knowledge-cards/headroom-budget/)                            | 容量規劃的安全餘量                             | capacity、AZ failover、forecast 誤差       |
| [Growth Curve](/backend/knowledge-cards/growth-curve/)                                  | 用戶 / 流量成長的五種形狀                      | linear、step、exponential、cyclical        |
| [Predictive Scaling](/backend/knowledge-cards/predictive-scaling/)                      | 根據預測提前擴容                               | autoscaler、ML、daily pattern              |
| [Scheduled Scaling](/backend/knowledge-cards/scheduled-scaling/)                        | 按已知時間表預先擴容                           | event、pre-scaling、Black Friday           |
| [Shadow Traffic](/backend/knowledge-cards/shadow-traffic/)                              | production traffic 複製到新版本驗證            | production validation、traffic mirror      |
| [Dark Launch](/backend/knowledge-cards/dark-launch/)                                    | 程式碼上線但 UI 入口暫不開放                   | feature flag、production validation        |
| [Canary Perf Check](/backend/knowledge-cards/canary-perf-check/)                        | canary release 中的 latency 退化檢查           | canary、release gate、rollback             |
| [Profile Diff](/backend/knowledge-cards/profile-diff/)                                  | 比較兩次 profile 找退化原因                    | release、CPU、memory、lock                 |
| [Continuous Profiling](/backend/knowledge-cards/continuous-profiling/)                  | production 持續取低 overhead profile           | flame graph、observability、tracing        |
| [Cost Per Request](/backend/knowledge-cards/cost-per-request/)                          | 雲端成本拆到單一請求的 unit economics          | FinOps、capacity、TCO                      |
| [Break-even Point（損益兩平點）](/backend/knowledge-cards/break-even-point/)            | 固定成本與隨用量成本在多少用量時相等           | 按時間與按用量計費、自架與託管、serverless |
| [Performance Budget](/backend/knowledge-cards/performance-budget/)                      | 跟 error budget 並列的效能退化額度             | SLO、release freeze、burn rate             |
| [Latency Budget](/backend/knowledge-cards/latency-budget/)                              | end-to-end latency 拆到每 stage 的配額         | Little's Law、stage、reverse calculation   |
| [SLO Baseline Drift](/backend/knowledge-cards/slo-baseline-drift/)                      | SLO baseline 因業務變化要重新校準              | review、surge、product change              |
| [OLAP Offload](/backend/knowledge-cards/olap-offload/)                                  | 分析查詢如何從 OLTP 主庫卸載                   | replica、資料倉儲、CDC                     |
| [Per-Connection Memory](/backend/knowledge-cards/per-connection-memory/)                | 每連線記憶體如何隨並發數放大                   | sort/join buffer、OOM、連線數              |
| [Query Cardinality Explosion](/backend/knowledge-cards/cardinality-explosion/)          | 查詢行數如何因 join 缺條件而爆炸放大           | join、cross product                        |
| [Keyset Pagination](/backend/knowledge-cards/keyset-pagination/)                        | 深分頁如何避開 OFFSET 的線性退化               | 大表、接續標記分頁                         |

## 事故處理與復盤

| 卡片                                                                                       | 核心問題                                       | 常見出現位置                         |
| ------------------------------------------------------------------------------------------ | ---------------------------------------------- | ------------------------------------ |
| [On-Call](/backend/knowledge-cards/on-call/)                                               | 值班制度如何承接告警與事故流程                 | paging、handover、incident           |
| [Tiered Support（分層支援）](/backend/knowledge-cards/tiered-support/)                     | 使用者回報由哪一層處理、何時往上轉             | 客服、技術支援、轉單                 |
| [Internal Admin Tool（客服後台）](/backend/knowledge-cards/internal-admin-tool/)           | 客服查使用者資料的內部頁面能看什麼、留什麼紀錄 | support tooling、back office、遮罩   |
| [Known Error（已知錯誤）](/backend/knowledge-cards/known-error/)                           | 已確認未修好的問題怎麼讓客服與值班照著處理     | ITIL、KEDB、替代做法                 |
| [Knowledge-Centered Service（KCS）](/backend/knowledge-cards/knowledge-centered-service/)  | 處理回報的當下怎麼留下下一次可用的答案         | 知識文章、Solve Loop、客服           |
| [Cohort](/backend/knowledge-cards/cohort/)                                                 | 實驗與發布的影響範圍用什麼單位縮限             | blast radius、feature flag、canary   |
| [FIT (Failure Injection Testing)](/backend/knowledge-cards/fit-failure-injection-testing/) | 請求路徑注入如何驗證失敗處理                   | chaos、Netflix、blast radius         |
| [Handover Protocol](/backend/knowledge-cards/handover-protocol/)                           | 值班或事故責任如何安全交接                     | on-call、escalation、incident        |
| [Playbook](/backend/knowledge-cards/playbook/)                                             | 場景化處置如何快速啟動與執行                   | incident workflow、recovery          |
| [CI Pipeline](/backend/knowledge-cards/ci-pipeline/)                                       | 合併前如何自動驗證品質與相容性                 | tests、checks、merge gate            |
| [Load Test](/backend/knowledge-cards/load-test/)                                           | 預期流量下如何驗證容量與延遲                   | performance、SLO、capacity           |
| [Chaos Test](/backend/knowledge-cards/chaos-test/)                                         | 受控故障注入如何驗證韌性                       | resilience、failover、runbook        |
| [Game Day](/backend/knowledge-cards/game-day/)                                             | 事故演練如何驗證流程與協作                     | drill、readiness、training           |
| [Incident Severity](/backend/knowledge-cards/incident-severity/)                           | 事故如何依產品影響分級                         | on-call、incident、SLO               |
| [Incident Command System](/backend/knowledge-cards/incident-command-system/)               | 事故期間如何分配指揮與執行角色                 | commander、scribe、owner             |
| [Incident Communication Channel](/backend/knowledge-cards/incident-communication-channel/) | 事故期間如何同步對內對外資訊                   | internal chat、status update、bridge |
| [Escalation Policy](/backend/knowledge-cards/escalation-policy/)                           | 事故無回應或無進展時如何升級                   | on-call、paging、handover            |
| [Incident Timeline](/backend/knowledge-cards/incident-timeline/)                           | 事故事件如何形成一致時間軸                     | incident log、communication          |
| [Evidence Package](/backend/knowledge-cards/evidence-package/)                             | 觀測與事故證據如何交接與回放                   | observability、verification、PIR     |
| [Time Range](/backend/knowledge-cards/time-range/)                                         | 證據如何保留明確時間窗                         | evidence、incident timeline          |
| [Query Link](/backend/knowledge-cards/query-link/)                                         | 證據如何保留可重跑查詢入口                     | evidence、handoff                    |
| [Data Quality](/backend/knowledge-cards/data-quality/)                                     | 證據如何標示完整度與限制                       | evidence、sampling、freshness        |
| [Confidence](/backend/knowledge-cards/confidence/)                                         | 證據如何標示判讀信心等級                       | evidence、gate decision              |
| [Known Gap](/backend/knowledge-cards/known-gap/)                                           | 證據如何保存已知缺口                           | evidence、PIR、readiness             |
| [Incident Decision Log](/backend/knowledge-cards/incident-decision-log/)                   | 事故決策如何保存證據與回退條件                 | IC handoff、PIR、status update       |
| [Steady State](/backend/knowledge-cards/steady-state/)                                     | 實驗與事故恢復如何定義成功狀態                 | chaos、DR、recovery                  |
| [Blast Radius](/backend/knowledge-cards/blast-radius/)                                     | 故障影響面如何估算與隔離                       | dependency、shared resource          |
| [Noisy Neighbor（共用資源的鄰居干擾）](/backend/knowledge-cards/noisy-neighbor/)           | 共用同一份硬體的工作負載如何互相拖慢           | 共用主機、虛擬機、steal              |
| [Rollback Strategy（回滾策略）](/backend/knowledge-cards/rollback-strategy/)               | 事故期間何時部署回滾與回切                     | deployment、release gate             |
| [Post-Incident Review](/backend/knowledge-cards/post-incident-review/)                     | 事故後如何形成改進閉環                         | retrospective、action items          |
| [RCA](/backend/knowledge-cards/rca/)                                                       | 根因分析如何從證據推導改進                     | timeline、control gap                |
| [RTO](/backend/knowledge-cards/rto/)                                                       | 服務回復時間目標如何定義                       | SLA/SLO、DR                          |
| [RPO](/backend/knowledge-cards/rpo/)                                                       | 可接受資料損失窗口如何定義                     | backup、replication                  |
| [MTTR](/backend/knowledge-cards/mttr/)                                                     | 平均修復時間如何反映處置能力                   | incident metrics、review             |
| [Point-in-Time Recovery](/backend/knowledge-cards/point-in-time-recovery/)                 | 資料如何還原到過去任意時間點                   | base backup、WAL、RPO                |
| [Corruption Recovery](/backend/knowledge-cards/corruption-recovery/)                       | 資料損毀事故如何辨識來源並處置                 | checksum、evidence、restore          |
| [Containment](/backend/knowledge-cards/containment/)                                       | 擴散面如何被限制以爭取回復時間                 | 止血、隔離                           |
| [Impact Scope](/backend/knowledge-cards/impact-scope/)                                     | 受影響範圍如何被盤點                           | 通報、責任判讀                       |
| [Stakeholder Mapping](/backend/knowledge-cards/stakeholder-mapping/)                       | 通報對象如何分層並對應 owner                   | 分層通報、對外溝通                   |
| [Status Page](/backend/knowledge-cards/status-page/)                                       | 對外狀態頁如何承接可用性承諾                   | 通報、可用性承諾                     |
| [Action Item Closure](/backend/knowledge-cards/action-item-closure/)                       | 復盤的行動項如何被驗證完成                     | 復盤、驗收證據                       |
| [Session Invalidation](/backend/knowledge-cards/session-invalidation/)                     | 事件之後既有會話如何失效                       | 重放、撤銷                           |
| [Dwell Time（攻擊者駐留時間）](/backend/knowledge-cards/dwell-time/)                       | 攻擊者被發現前待了多久、清查要追溯到哪一天     | 根除、清查範圍、入侵報告             |
| [Digital Forensics（數位鑑識）](/backend/knowledge-cards/digital-forensics/)               | 證據怎麼在處置前保全、結論怎麼經得起複驗       | 保管鏈、外部鑑識、擷取次序           |
| [Comprehension Debt（理解債）](/backend/knowledge-cards/comprehension-debt/)               | 沒讀懂的 AI 產出在出事時以排查時間付回來       | AI 產出的設定、MTTR、導入時點        |
| [Technical Debt（技術債）](/backend/knowledge-cards/technical-debt/)                       | 現有結構讓之後每次修改多花多少工時             | 重構、相依套件升級、修改熱點         |

## 資安與資料保護

| 卡片                                                                                                            | 核心問題                                     | 常見出現位置                            |
| --------------------------------------------------------------------------------------------------------------- | -------------------------------------------- | --------------------------------------- |
| [Authorization](/backend/knowledge-cards/authorization/)                                                        | 誰能對哪些資源執行哪些操作                   | RBAC、ABAC、tenant                      |
| [Authorization Scope](/backend/knowledge-cards/authorization-scope/)                                            | 一次授權的顆粒由誰決定                       | OAuth scope、API key 權限               |
| [HSM (Hardware Security Module)](/backend/knowledge-cards/hsm/)                                                 | 簽章金鑰如何在硬體邊界內受保護               | KMS、key ceremony、quorum               |
| [Step-Up Authentication](/backend/knowledge-cards/step-up-authentication/)                                      | 高風險操作如何動態升級認證強度               | MFA fatigue、session、passkey           |
| [Authentication](/backend/knowledge-cards/authentication/)                                                      | 系統如何確認呼叫者身份                       | login、API key、mTLS                    |
| [Credential（存取憑證）](/backend/knowledge-cards/credential/)                                                  | 身分與系統存取用秘密如何保存與輪替           | API key、password、private key          |
| [Certificate（數位憑證）](/backend/knowledge-cards/certificate/)                                                | 公鑰綁定身分的公開資料與要保密的私鑰怎麼分   | TLS、mTLS、X.509                        |
| [Workload Identity](/backend/knowledge-cards/workload-identity/)                                                | 機器身分如何與人類身分分開治理               | Kubernetes、CI/CD、跨雲整合             |
| [Token Revocation](/backend/knowledge-cards/token-revocation/)                                                  | 既有 token 如何在事件節奏內失效              | 事件收斂、短期 token、introspect        |
| [IAM](/backend/knowledge-cards/iam/)                                                                            | 身分與權限如何集中治理                       | SSO、roles、policy                      |
| [BOLA / IDOR](/backend/knowledge-cards/bola-idor/)                                                              | 使用者如何被限制只能存取授權物件             | API、resource ID                        |
| [BOPLA](/backend/knowledge-cards/bopla/)                                                                        | 欄位層級如何授權讀寫                         | DTO、field policy                       |
| [Mass Assignment](/backend/knowledge-cards/mass-assignment/)                                                    | 自動綁定欄位如何造成未授權修改               | API、ORM                                |
| [Excessive Data Exposure](/backend/knowledge-cards/excessive-data-exposure/)                                    | API 回傳過多資料如何增加外洩風險             | response、DTO                           |
| [Unrestricted Resource Consumption](/backend/knowledge-cards/unrestricted-resource-consumption/)                | API 如何限制昂貴資源使用                     | upload、export、query                   |
| [Function-Level Authorization](/backend/knowledge-cards/function-level-authorization/)                          | 功能操作本身如何授權                         | refund、export、admin                   |
| [Tenant Boundary](/backend/knowledge-cards/tenant-boundary/)                                                    | 多租戶資料與資源如何隔離                     | SaaS、RBAC                              |
| [Least Privilege](/backend/knowledge-cards/least-privilege/)                                                    | 身份如何只取得必要權限                       | IAM、database user                      |
| [Security Misconfiguration](/backend/knowledge-cards/security-misconfiguration/)                                | 設定錯誤如何暴露內部能力                     | CORS、debug、cloud                      |
| [Attack Surface](/backend/knowledge-cards/attack-surface/)                                                      | 系統哪些對外暴露面最先被探測                 | public API、admin route、webhook        |
| [Trust Boundary](/backend/knowledge-cards/trust-boundary/)                                                      | 哪些位置要重建信任假設                       | auth boundary、tenant、network          |
| [Lateral Movement（橫向移動）](/backend/knowledge-cards/lateral-movement/)                                      | 一台被入侵之後攻擊者還連得到哪些機器         | VPN、被拿下的機器、主機上的存取憑證     |
| [Eradication（根除）](/backend/knowledge-cards/eradication/)                                                    | 止血之後攻擊者留下的立足點要移除到什麼程度   | 重建、存取憑證撤銷、foothold            |
| [Indicator of Compromise（入侵指標）](/backend/knowledge-cards/indicator-of-compromise/)                        | 怎麼認出同一個攻擊者是否活動過或回來         | IOC、告警、來源位址                     |
| [Pseudonymization（假名化）](/backend/knowledge-cards/pseudonymization/)                                        | 換成代碼的資料還算不算個人資料、會不會被回推 | HMAC、去識別化、匿名化                  |
| [Data Controller and Data Processor（控制者與處理者）](/backend/knowledge-cards/data-controller-and-processor/) | 外洩之後誰通報主管機關、誰通知誰             | GDPR、DPA、委託機關                     |
| [Sub-processor（子處理者）](/backend/knowledge-cards/sub-processor/)                                            | 再委託的供應商外洩時算誰的責任               | 子處理者清單、GDPR 第 28 條             |
| [Zero Trust（零信任）](/backend/knowledge-cards/zero-trust/)                                                    | 連線能不能因為來自內網就被信任               | VPN、邊界模型、應用層認證               |
| [WORM Storage（不可變儲存）](/backend/knowledge-cards/worm-storage/)                                            | 寫入憑證外洩之後備份還刪不刪得掉             | 物件鎖定、版本保留、append-only         |
| [Abuse Case](/backend/knowledge-cards/abuse-case/)                                                              | 合法功能如何被惡意轉用                       | export、invite、reset                   |
| [Threat Model](/backend/knowledge-cards/threat-model/)                                                          | 風險的位置如何被逐項列舉                     | 資產、邊界、攻擊者能力假設              |
| [Bot Management（機器人流量管理）](/backend/knowledge-cards/bot-management/)                                    | 請求是真人操作的瀏覽器還是程式送出           | 搶票、登入、挑戰驗證                    |
| [WAF](/backend/knowledge-cards/waf/)                                                                            | 入口層如何過濾常見攻擊與濫用                 | edge、bot、attack                       |
| [Feature Flag](/backend/knowledge-cards/feature-flag/)                                                          | 功能開關如何分離部署與啟用                   | rollout、experiment、rollback           |
| [Security Exception](/backend/knowledge-cards/security-exception/)                                              | 風險例外如何以期限與關閉條件治理             | risk acceptance、governance             |
| [Release Freeze](/backend/knowledge-cards/release-freeze/)                                                      | 高風險期間如何暫停特定變更                   | incident、vulnerability window          |
| [Tripwire](/backend/knowledge-cards/tripwire/)                                                                  | 風險決策何時自動回到重評估流程               | threshold、escalation                   |
| [Allowlist](/backend/knowledge-cards/allowlist/)                                                                | 例外放行如何維持可控範圍                     | freeze exception、policy control        |
| [Input Validation](/backend/knowledge-cards/input-validation/)                                                  | 入口資料如何檢查格式與語意                   | API、webhook                            |
| [SSRF](/backend/knowledge-cards/ssrf/)                                                                          | 伺服器端請求如何被濫用                       | URL fetch、webhook                      |
| [PII](/backend/knowledge-cards/pii/)                                                                            | 可識別個人的資料如何保護                     | masking、retention                      |
| [Data Classification](/backend/knowledge-cards/data-classification/)                                            | 資料分級如何決定保護規則                     | security、compliance                    |
| [Data Masking](/backend/knowledge-cards/data-masking/)                                                          | 敏感資料如何降低暴露                         | export、log、support tool               |
| [Secret Management](/backend/knowledge-cards/secret-management/)                                                | token、key、password 如何保存與輪替          | credential、deployment                  |
| [TLS / mTLS](/backend/knowledge-cards/tls-mtls/)                                                                | 傳輸加密與雙向身份驗證如何保護資料流         | service-to-service、API                 |
| [Website Certificate Lifecycle](/backend/knowledge-cards/website-certificate-lifecycle/)                        | 網站憑證從簽發到續期與撤銷如何治理           | HTTPS、edge、ingress                    |
| [ACME Automation](/backend/knowledge-cards/acme-automation/)                                                    | 網站憑證如何自動簽發與續期                   | Let's Encrypt、DNS-01、HTTP-01          |
| [Certificate Chain and Trust Root](/backend/knowledge-cards/certificate-chain-trust/)                           | 憑證鏈與信任根如何影響握手                   | intermediate CA、trust store            |
| [Certificate Rotation and Renewal](/backend/knowledge-cards/certificate-rotation-renewal/)                      | 數位憑證與私鑰如何不中斷更新                 | expiry、zero-downtime                   |
| [Certificate Revocation](/backend/knowledge-cards/certificate-revocation/)                                      | 數位憑證失效時如何撤銷與替換                 | key compromise、incident                |
| [Artifact Provenance](/backend/knowledge-cards/artifact-provenance/)                                            | 交付物來源與完整性如何建立可驗證信任         | CI、supply chain、release gate          |
| [Audit Log](/backend/knowledge-cards/audit-log/)                                                                | 高風險操作如何留下責任證據                   | admin、export、permission               |
| [Row-Level Security](/backend/knowledge-cards/row-level-security/)                                              | 資料庫如何用 policy 過濾可見的 row           | RLS、多租戶、policy                     |
| [Message Authentication](/backend/knowledge-cards/message-authentication/)                                      | 共享密鑰如何同時證明來源與完整性             | HMAC、webhook、簽章素材                 |
| [Replay Attack](/backend/knowledge-cards/replay-attack/)                                                        | 合法請求被原封不動重送時如何收斂             | 新鮮度、去重、webhook                   |
| [Clock Skew](/backend/knowledge-cards/clock-skew/)                                                              | 跨機器的時間落差如何影響時效判斷             | 時效窗口、存取憑證與數位憑證有效期、NTP |
| [Non-repudiation](/backend/knowledge-cards/non-repudiation/)                                                    | 產生者能否否認如何決定簽章選型               | 非對稱簽章、追責、稽核                  |
| [Obfuscation](/backend/knowledge-cards/obfuscation/)                                                            | 內容不以明文出現能擋住誰                     | 混淆、客戶端金鑰、載體                  |
| [Defense in Depth](/backend/knowledge-cards/defense-in-depth/)                                                  | 多層控制何時真的獨立生效                     | 分層、弱環節辯護、blast radius          |
| [Timing Attack](/backend/knowledge-cards/timing-attack/)                                                        | 執行時間差異如何洩漏秘密                     | 等時比較、token 驗證、側通道            |
| [At-Rest Encryption](/backend/knowledge-cards/at-rest-encryption/)                                              | 落地資料如何在儲存層加密                     | tablespace、backup、金鑰                |
| [Salt](/backend/knowledge-cards/salt/)                                                                          | 相同密碼如何產生不同的雜湊值                 | 密碼儲存、預算表反查、唯一性            |
| [Credential Stuffing](/backend/knowledge-cards/credential-stuffing/)                                            | 別處外洩的帳密拿來登入自己的服務             | 登入端點、外洩清單、第二因子            |
| [Multi-Factor Authentication（多重要素驗證）](/backend/knowledge-cards/multi-factor-authentication/)            | 各種第二因素擋得住哪些攻擊                   | 簡訊、TOTP、推播、passkey、回復路徑     |
| [Account Takeover（帳號接管）](/backend/knowledge-cards/account-takeover/)                                      | 帳號被別人控制之後影響範圍到哪裡             | session、設定變更、persistence          |
| [Certificate Transparency（憑證透明度）](/backend/knowledge-cards/certificate-transparency/)                    | 憑證簽發紀錄公開之後誰看得到什麼             | crt.sh、子網域、CAA、簽錯的憑證         |
| [Key Management](/backend/knowledge-cards/key-management/)                                                      | 加密金鑰如何產生、保存與輪替                 | KMS、keyring、rotation                  |
| [Break-Glass Access](/backend/knowledge-cards/break-glass-access/)                                              | 緊急高權限存取如何用工單與時限治理           | emergency、ticket、audit                |
| [Same-Origin Policy](/backend/knowledge-cards/same-origin-policy/)                                              | 瀏覽器隔離的是讀取而非送出                   | CORS、跨來源、前端整合                  |
| [Secure Context（安全來源）](/backend/knowledge-cards/secure-context/)                                          | 哪些瀏覽器功能只對 HTTPS 與本機頁面開放      | passkey、Service Worker、內網 HTTPS     |
| [Cross-Site Request Forgery](/backend/knowledge-cards/cross-site-request-forgery/)                              | 攻擊者不必讀到存取憑證就能發動什麼           | cookie、SameSite、狀態變更端點          |
| [Cross-Site Scripting](/backend/knowledge-cards/cross-site-scripting/)                                          | 程式碼跑進來源之後取得哪些能力               | 輸出編碼、CSP、第三方腳本               |
| [Passkey](/backend/knowledge-cards/passkey/)                                                                    | 金鑰對取代共享秘密之後上限在哪               | 註冊起點、回復路徑、平台同步            |
| [Registrable Domain](/backend/knowledge-cards/registrable-domain/)                                              | 「站」的切點落在哪一層                       | SameSite、子網域、信任邊界              |
| [Identity Provider](/backend/knowledge-cards/identity-provider/)                                                | 登入交出去之後這邊還剩什麼責任               | SSO、SAML、OIDC、委派登入               |
| [Pepper](/backend/knowledge-cards/pepper/)                                                                      | 資料庫之外那把金鑰擋得住哪一種外洩           | 密碼儲存、金鑰住址、輪替                |
| [Memory-Hard Function](/backend/knowledge-cards/memory-hard-function/)                                          | 密碼雜湊向攻擊者收的是哪一種費               | Argon2、scrypt、平行度                  |
| [Content Security Policy](/backend/knowledge-cards/content-security-policy/)                                    | 注入成立之後那段程式碼還能做什麼             | CSP、第三方腳本、違規回報               |

## 使用方式

知識卡片是章節引用單位。選型文章遇到術語時，應連到對應卡片；服務實體章節需要更深入時，再從卡片延伸到具體工具操作。

卡片先回答概念本質，再放例子與提醒。這個順序讓讀者先知道該概念在系統裡承擔什麼責任，再理解 RabbitMQ、Redis、Kubernetes 或 observability 平台中的具體名稱。

## Backlog

格式見 [Backlog 段格式規範](/posts/backlog-format-spec/)。

| 項目                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | 類型   | 前置條件                                                      | 規模                                |
| --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ | ------------------------------------------------------------- | ----------------------------------- |
| transaction-pooling 卡的〈判斷條件與後果〉補條件：pooler 在連線歸還時是否重設 session 狀態，決定 `SET` 是留給下一個 client（PgBouncer transaction 模式預設不重設）還是在下一個交易消失（Cloudflare Hyperdrive 會重設）；postgresql 的 connection-pooler-comparison〈Cloudflare Hyperdrive〉已寫 Hyperdrive 那一邊                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | 知識卡 | 查證 PgBouncer `server_reset_query` 在 transaction 模式的行為 | 小                                  |
| single-writer-model 卡的〈判斷條件與後果〉補條件：等待時間接近 0 的 busy 錯誤，成因是先讀後寫的交易，不是吞吐到頂；「收斂到單一序列化點」那一句連到 sqlite 的 wal-concurrency-locking〈寫入連線池上限一條〉與〈先讀後寫的交易〉                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | 知識卡 | 無                                                            | 小                                  |
| serialization-failure 卡的 vendor 清單補 SQLite 的 `SQLITE_BUSY_SNAPSHOT`（同一種協議，錯誤碼不是 40001）                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | 知識卡 | 無                                                            | 小                                  |
| connection-pooler 卡的實作清單補 Cloudflare Hyperdrive，可觀察訊號補「執行環境隨請求出現與消失、留不住應用層連線池」；serverless 卡的邊界段連過來                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | 知識卡 | 無                                                            | 小                                  |
| 候選：「狀態屬於單一連線」（SQLite 的連線範圍 PRAGMA、PostgreSQL 的 `SET`、prepared statement、session 層級 advisory lock）在多篇出現而沒有名字；先用術語探針確認標準名稱，再決定建卡或併進 connection-pool 卡                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | 知識卡 | 術語探針                                                      | 小                                  |
| connection-pool 卡補嵌入式資料庫的情形：每條連線各自帶 PRAGMA 設定，池上限設成 1 時寫入在池裡排隊；目前判斷段只寫伺服器的 `max_connections`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | 知識卡 | 無                                                            | 小                                  |
| 全站知識卡標題與連結文字對齊 `docs/rules/sentences.md`〈知識卡的名稱是英文術語與中文名稱這一對〉：2026-11-21 量到 1161 張卡裡約 750 張標題沒有全形括號（只寫一邊；backend 510 張裡約 417 張，判法不同時另一種量法是 782 與 422）、指向知識卡的 13447 條連結裡約 95% 的連結文字沒有全形括號；拆開標題之後同一個英文或中文名稱對到兩張卡的有 15 組，其中 retention、burn rate、rpo、fallback 是不同的意思（要加限定詞），其餘多半是同一個概念在兩個模組各建一張（cqrs、read model、iam、backpressure、ci pipeline、backfill、checkpoint、sampling、migration，要合卡或改連結；rollback strategy 已在 2026-11-21 分工並改名：backend 的 Rollback Strategy（回滾策略）寫要不要回滾的判斷，devops/ci 那張改名 Release Rollback（發布物回滾），寫各種發布物撤回前一版的做法，兩張互連）。自動連結的詞典從標題產生，標題只有一邊的卡，另一邊的名字不會被自動連結 | 跨模組 | 無                                                            | 約 750 張卡、約 12,700 條連結（大） |
| 自動連結的排除清單人工判斷一次：`bin/autolink-dict --report` 列出的跨模組同名、只有一個英文單字的名字、收進詞典的衍生縮寫逐個判斷要不要加進 `names.exclude`；目前的排除清單只放了實測或已知會誤配的名字，每個的理由寫在 `data/autolink.toml`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | 跨模組 | 無                                                            | 中                                  |
| 自動連結的比對範圍要不要擴大：`./bin/mdtools autolink-gaps -summary content` 在 2026-11-21 量到 `out-of-scope` 集中在 backend 的文章用到 devops 的卡（985 處，MySQL、DNS、Prometheus 這類）、llm 用到 backend（356）、backend 用到 business、llm、software-design（各約 250 到 290）、linux 用到 backend 與 devops；逐對看列出的名字在那個資料夾的文章裡是不是指那張卡，是的話把卡片資料夾加進 `data/autolink.toml` 那個鍵的值（判斷照 `docs/rules/markdown.md` 資料夾登記那一列），之後那些頁面原本要手寫的連結改由自動連結                                                                                                                                                                                                                                                                                                                              | 跨模組 | 無                                                            | 大                                  |
| 一兩個字中文名的卡（交易、索引、約束、耦合這類）不做自動連結，只能靠英文名或手寫連結：補卡片 frontmatter 的 `autolink_terms` 較長說法，或照命名規則加限定詞                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | 跨模組 | 無                                                            | 中                                  |
| 自動連結的比對規則有三份實作：部署時寫進 HTML 與 RSS 的 `scripts/mdtools/internal/autolinkhtml`（有測試）、本機 `hugo server` 預覽用的 `assets/js/autolink.js`（跟 autolinkhtml 的一致由 `tests/autolink-parity.spec.ts` 與 `jsparity_test.go` 檢查）、markdown 上的近似版 `scripts/mdtools/internal/mdcards/autolink.go`（L2 孤兒卡檢查與 `autolink-gaps` 用它）。mdcards 跟另外兩份沒有比對，分歧時 `autolink-gaps` 會漏列或多列手寫連結的候選。要做：mdcards 與 autolinkhtml 的測試共用一張比對案例表                                                                                                                                                                                                                                                                                                                                                  | 跨模組 | 無                                                            | 中                                  |
| 從標題拆名字時不收的一般英文單字（Ack、Nack、Cutover、Switchover、Expand、Contract、Rollup、Downsampling 這類，`bin/autolink-dict --report`〈從標題拆名字〉的第三欄列出），正文裡單獨寫出這幾個字時不會被自動連結；逐張判斷要不要補 `autolink_terms`（補之前照工具檔頭的別名判斷）                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | 跨模組 | 無                                                            | 小                                  |
| 建 `Kubernetes ServiceAccount` 卡（Pod 裡的程式呼叫 API server 時用的身分），devops 的 `Service Account（服務帳號）` 卡講雲端 IAM 的服務帳號，照 `docs/rules/sentences.md`〈知識卡的名稱是英文術語與中文名稱這一對〉加限定詞並在定義段寫出 Kubernetes 的另一個意思；站上寫到 Kubernetes ServiceAccount 的頁有十幾頁                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       | 知識卡 | 無                                                            | 中                                  |
| `Draining` 卡（服務排空）的定義段寫出 `kubectl drain`（把節點標成不可排程、驅逐上面的 Pod）是另一個意思，或加限定詞改名                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | 知識卡 | 無                                                            | 小                                  |
| `Eviction` 卡（快取淘汰）與 `Admission Control（准入控制）` 卡（流量准入）照 `docs/rules/sentences.md`〈知識卡的名稱是英文術語與中文名稱這一對〉加限定詞：Kubernetes 的節點壓力驅逐與 admission controller 是另一個意思，backend 的 Kubernetes 文章與 `pod-security-admission` 卡首段的「准入控制器」寫到時會被自動連到這兩張卡（`vendors/kubernetes/verify-ai-written-manifests.md` 把〈Node-pressure Eviction〉寫成外部連結、把准入控制寫成 admission controller 繞過）                                                                                                                                                                                                                                                                                                                                                                                 | 知識卡 | 無                                                            | 小                                  |
| 建 `Backup Retention（備份保留）` 卡：備份副本保留幾份、保留多久，保留的時間要長過從資料出錯到發現出錯的時間，依份數與依修改時間保留的差別；既有的 `Retention` 卡講資料或事件在系統裡保留多久，是另一個意思，照 `docs/rules/sentences.md`〈知識卡的名稱是英文術語與中文名稱這一對〉加限定詞並在定義段寫出那一張。sqlite 的 hands-on/scheduled-backup-and-restore-check〈NAS 上的輪替：依份數保留與依修改時間刪除的差別〉建好之後連過來                                                                                                                                                                                                                                                                                                                                                                                                                    | 知識卡 | 無                                                            | 小                                  |
| Loki 相關的卡（04-observability 4.30 的審查登記）：`Checkpoint` 卡的定義是長時間處理流程記錄完成位置，WAL 與資料庫的 checkpoint（把記憶體狀態寫成快照、截掉舊的 log 段）是另一個意思，卻被自動連結連到這張卡，`Write-Ahead Log` 卡也連它，照 `docs/rules/sentences.md`〈知識卡的名稱是英文術語與中文名稱這一對〉在定義段寫出另一個意思或另建限定名稱的卡；`Write-Ahead Log` 卡把範圍寫成資料庫（背景程序合併回主要資料檔），Loki 與 Prometheus 的 WAL 在行程重啟時補回記憶體，〈跟其他概念的關係〉補一句並連 4.30；ingester、compactor、LogQL 在 4.30、loki-design-operational-limits、lgtm-stack-operations、remote-write-long-term-storage 各自定義或沒定義，先建 LogQL 卡，再判斷 Ingester、Compactor 要不要建                                                                                                                                         | 知識卡 | 無                                                            | 中                                  |
| 建 `Backup Age（備份年齡）` 卡，或在 `RPO` 卡補一句：最新一份成功的備份距今多久，超過排程間隔加寬限代表產生備份的排程停了；sqlite 的 hands-on/scheduled-backup-and-restore-check〈每週的還原檢查〉的 `MAX_AGE_HOURS` 與 04-observability 的 monitoring-outside-the-chain〈備份〉的「最近一次備份的時間在一天以內」連過來；建卡或併進 `RPO` 卡，看備份年齡在 `RPO` 卡的定義段裡是不是它的可觀察訊號                                                                                                                                                                                                                                                                                                                                                                                                                                                        | 知識卡 | 無                                                            | 小                                  |
