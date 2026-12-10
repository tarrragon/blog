---
title: "4.30 log 平台的保留期限與儲存用量：Loki 的預設保留、依時間刪除的設定、依 stream 分開的保留期限、磁碟用量的推算、磁碟將滿時的寫入限制，以及降低用量的手段與選擇的條件"
date: 2026-12-08
description: "單台主機自架 Loki 時，log 佔用的磁碟怎麼隨時間累積與設上限：同一行 log 在 Docker 與 Loki 各一份的清理機制、Loki 存 log 的單位、Loki 預設的保留期限、依時間刪除要開的 compactor 設定、確認保留有在執行的訊號、從過期到釋放磁碟的延遲與查詢端的快取、開啟之前已經收下的 log、收下的量與壓縮倍數的量法、從要回頭查多久推算保留期限與磁碟大小、依服務或依 log 等級分開保留期限與 stream 數的代價、ingester 在 WAL 所在的磁碟用量超過門檻時拒收寫入的行為、送 log 的一方在拒收期間的處理與告警門檻，以及縮短保留期限、減少每天寫出的量與加大或換掉儲存各自降低與帶進的成本和選擇的條件；以 Loki 3.7 實測"
weight: 30
tags: ["backend", "observability", "loki", "logs", "logging", "data-retention", "cost"]
---

這篇整理在一台主機上自架 Grafana Loki 收集服務的 log 時，log 佔用的磁碟怎麼隨時間累積、怎麼設上限：

- 同一行 log 在主機上的 Docker 那一份與 Loki 那一份各由什麼機制清理，以及 Loki 存 log 的單位（stream、chunk、索引、compactor 與 WAL）。
- 保留期限與磁碟大小這兩個量各由什麼決定。
- Loki 預設的保留期限；依時間刪除要開的 compactor 設定、怎麼確認保留有在執行、從標記過期到釋放磁碟之間的延遲、刪除之後查詢端仍查得到的情形，以及開啟刪除之前已經收下的 log 是否會被刪。
- 每天收下多少、壓縮之後落到磁碟多少的量法，以及從「出事時要回頭查多久」推算保留期限與磁碟大小。
- 依服務或依 log 等級分開保留期限的設定與它對 stream 數的影響。
- ingester 在 WAL 所在的磁碟用量超過門檻時拒收寫入的行為、送 log 的一方在拒收期間怎麼處理那些 log，以及要接的告警與門檻的推算。
- 縮短保留期限、減少每天寫出的量與加大或換掉儲存各自降低與帶進的成本，在這幾種手段之間選擇的條件，以及自架 Loki 的 log 保留在各個成本面向上的情形。

Loki 與收集 log 的 Grafana Alloy 怎麼安裝不在本篇；Loki 的 label 設計與查詢寫法在 [Grafana Loki 設計與操作限制](/backend/04-observability/vendors/grafana-stack/loki-design-operational-limits/)；改用 Elasticsearch 時保留期限由 ILM（Index Lifecycle Management，索引的生命週期管理）管理，見 [Index Lifecycle Management 與 Log Pipeline](/backend/04-observability/vendors/elastic-stack/ilm-log-pipeline/)；稽核 log 依法規要保留的期間見 [4.12 Audit Log 邊界與 PII 治理](/backend/04-observability/audit-log-governance/)；主機上 Docker 那一份 log 的輪替設定見 [長期上線主機的維護項目：會累積的資料、定期讀的 log、對外入口的盤點、安全更新、會到期的設定與檢查間隔的推算](/devops/operations/09-host-lifecycle/long-running-host-maintenance/#會累積的資料寫入者清理機制與磁碟寫滿的後果) 的〈會累積的資料：寫入者、清理機制與磁碟寫滿的後果〉；託管 log 服務各家的計費方式不在本篇比較。

文中的實測在 macOS 的 OrbStack（Docker 29.8.2）上進行，Loki 是 3.7.11，以單一執行檔（monolithic mode）的形態執行（`grafana/loki` 映像檔，所有元件跑在同一個行程裡），資料存在本機的檔案系統；為了造出容量固定的磁碟，資料目錄掛載在容器的 tmpfs 上。測試資料是一支腳本產生的 JSON access log：三個服務（checkout、catalog、auth）、平均每行約 214 bytes、每行帶一個 32 字元的隨機 trace id，經由 Loki 的 push API 送進去。每一次實驗送兩批，各 20 萬行、涵蓋兩小時，一批的時間戳在五天前，另一批在一天前；每一批另外帶一個標出批次的 label，所以每一批是 3 條 stream、兩批共 6 條（label、stream 與 compactor 的定義在〈一行 log 在主機上的兩份〉）。為了在幾分鐘內看到刪除，實驗把 compactor 合併索引的間隔（`compaction_interval`）設成 1 分鐘、刪除等待（`retention_delete_delay`，標記過期之後隔多久才刪 chunk 檔）設成 2 分鐘；正文寫到這兩個值時另外寫出預設值。

## 一行 log 在主機上的兩份：Docker 的 json-file 與 Loki 的 chunk

在以 Docker 跑服務的主機上接上 Loki 之後，同一行 log 在磁碟上有兩份。Docker 的 daemon（dockerd）把每個容器的標準輸出寫進那個容器的 json-file，執行 `docker logs` 時 dockerd 讀出的是這一份；收集 log 的程式（例如 Grafana Alloy）經由 Docker 的 API 或直接讀檔案取得同一份內容，再送給 Loki，Loki 收下之後壓縮存成自己的檔案（chunk，定義在下一段）。兩份的清理機制互不相干：dockerd 依大小輪替 json-file（`/etc/docker/daemon.json` 的 `log-opts` 裡的 `max-size` 與 `max-file`，Docker 預設不輪替），刪除或重建容器時也把那個容器的 json-file 整份刪掉；Loki 那一份依時間刪除。所以兩份的上限分開算：json-file 的上限是 `max-size` 乘 `max-file` 再乘容器數，跟時間無關；Loki 那一份的上限是每天收下的量除以壓縮倍數、再乘保留的天數（兩個量的量法在〈儲存用量的量法〉），沒有設保留期限時沒有上限。在 Docker 預設不輪替的主機上設好 Loki 的保留期限之後，常重新部署的服務因為容器一再重建，json-file 跟著被刪掉；不常重建的長駐容器（資料庫、反向代理）的 json-file 則一直變大，這一份的輪替照上面連到的那一篇設定。

本篇的分析假設收集端讀的是 json-file。改用 Loki 的 Docker logging driver 送 log 時，driver 把還沒送出的 log 留在記憶體裡；主機上只剩 Docker 替 `docker logs` 寫的一份 dual logging 快取（預設每個容器最多 5 個 20 MB 的檔案），driver 不會從那裡補送。Loki 在磁碟將滿時拒收寫入（〈磁碟將滿時的寫入限制〉），這段期間 driver 怎麼處理那些 log 見 Loki 文件的 [Docker driver](https://grafana.com/docs/loki/latest/send-data/docker-driver/) 頁。

Loki 那一份由幾種單位組成，刪除也以這些單位進行。**stream** 是 label（附在每一行 log 上的鍵值標籤，例如 `service="auth"`）的值完全相同的一組 log，例如只帶 `service` 一個 label 時，`{service="auth"}` 的全部 log 是一條 stream。**chunk** 是一條 stream 在一段時間內的 log 壓縮之後寫成的一個檔案；一行 log 先收在 ingester（接收寫入的元件）的記憶體裡，chunk 寫滿、閒置太久或涵蓋的時間太長時，ingester 才把它寫到磁碟。**索引**（index）記錄每一條 stream 在哪段時間有哪些 chunk，每天一張表（每日索引表）。**compactor** 定期把同一天的索引合併成一份，開啟保留之後也由它找出過期的 chunk 並刪除。**保留**（retention）在本篇指 compactor 依保留期限找出過期的 chunk 並刪除的這項處理，也就是「依時間刪除」；**保留期限**是 log 要留多久的那個值。**WAL**（Write-Ahead Log，預寫日誌）是 ingester 收下、但還沒寫成 chunk 的資料的副本，行程重啟時 ingester 用它補回記憶體裡的內容。

## 保留期限與磁碟大小：兩個分開決定的量

Loki 那一份隨時間累積的磁碟用量，在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的分法裡屬於資源成本的變動部分：它跟工作量與時間一起增加，不設上限與清理時一直長到磁碟用滿。設上限時要分開兩個量。保留期限是出事時要回頭查多久的決定，取決於異常在發生之後多久被發現、查一次要往前讀多遠；磁碟大小只決定以每天收下的量能存幾天。兩者對不上時能調整的有三類：**縮短保留期限**（全部服務一起縮，或依服務只縮短其中幾個）、**減少每天寫出的量**（在收集端少收，或換 chunk 的壓縮方式）、**加大或換掉儲存**（換更大的磁碟、把同一顆磁碟上的其他寫入者搬走、把 chunk 改放到 S3 相容的 Object Storage 這類物件儲存，或改用託管的 log 服務）。各自的代價與選擇的條件寫在〈降低 log 磁碟用量的手段、帶進的成本與選擇的條件〉。

## Loki 的預設保留：retention_period 的預設值與 compactor 的預設行為

在 Loki 3.7 的預設設定下，Loki 不刪任何 log。`limits_config` 的 `retention_period` 預設是 `0s`，Loki 文件的[設定參考頁](https://grafana.com/docs/loki/latest/configure/)寫明 0 代表停用保留（"As of version 2.8.0, a zero value of 0 or 0s disables retention."）；同一份文件的[保留期限頁](https://grafana.com/docs/loki/latest/operations/storage/retention/)寫的是 compactor 的 `retention_enabled` 預設沒有開，"so the logs sent to Loki live forever"。`grafana/loki` 映像檔附的設定檔 `/etc/loki/local-config.yaml` 沒有 `compactor` 段，也沒有 `limits_config` 段，兩個值都是預設值。用這份設定送進五天前與一天前各 20 萬行，compactor 在啟動之後 10 分鐘（`compaction_interval` 的預設值）第一次合併索引，在 log 裡記下它逐一合併了五張每日索引表（從五天前到一天前，連續五天各一張），而兩批 log 都還查得到；compactor 的指標 `loki_compactor_apply_retention_last_successful_run_timestamp_seconds` 是 0，代表 compactor 從來沒有執行過保留（保留的執行間隔跟合併索引的間隔分開算，見〈依時間刪除〉的設定表）。

這個預設值服務的情境，Loki 文件的保留期限頁與設定參考頁都沒有說明。從機制推得的效果是：在有人決定保留多久之前，收下的 log 不會因為過期而消失，任何時間範圍都查得到；這個效果對應的情境是儲存空間遠大於收下的量。這是推論。保留期限頁另外寫明，物件儲存依生命週期規則刪除物件時不讀 Loki 的索引（"An object store lifecycle policy is index-unaware."），只依物件的年齡刪除，會刪掉索引還指得到的 chunk，所以生命週期規則取代不了 compactor 的保留。主機的磁碟比累積下來的 log 小時，上面那個情境不成立，保留期限要在導入時就決定。

## 依時間刪除：compactor 的 retention_enabled 與 limits_config 的 retention_period

依時間刪除要改兩段設定：在 `limits_config` 段設定要保留多久，在 `compactor` 段開啟由 compactor 執行刪除。只寫 `limits_config` 段時刪除不會發生。單一執行檔、本機檔案系統的寫法如下，`retention_period` 的值依要回頭查多久決定，這裡的 `168h`（7 天）是佔位的例子：

```yaml
compactor:
  working_directory: /loki/compactor # 記錄待刪 chunk 的標記檔放在這裡
  retention_enabled: true # 預設 false：只合併索引、不刪資料
  delete_request_store: filesystem # 開啟保留時必填；本機檔案系統填 filesystem，chunk 放物件儲存時填那個儲存的種類（見保留期限頁）
  # compaction_interval: 10m          # 預設值；合併索引的間隔，保留的執行間隔預設由它算出（15 分鐘）
  # retention_delete_delay: 2h        # 預設值；標記過期之後隔多久才刪 chunk

limits_config:
  retention_period: 168h # 預設 0s：不刪；以 h 為單位，30 天寫成 720h
```

每個設定控制的事、預設值與它服務的情境，以及這裡的取值：

| 設定                               | 控制什麼                                                                               | 預設值與它服務的情境                                                                                                                                                                                                             | 這裡的值與理由                                                             |
| ---------------------------------- | -------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------- |
| `compactor.retention_enabled`      | compactor 是否找出過期的 chunk 並刪除                                                  | `false`；保留期限頁寫明沒開時 compactor 只合併索引（"Without this, the Compactor will only compact tables."），服務的情境見〈Loki 的預設保留〉的推論                                                                             | `true`：要刪除就要開                                                       |
| `compactor.delete_request_store`   | 刪除請求存在哪一種儲存（Loki 另有依查詢條件刪除 log 的 API，它收到的刪除請求存在這裡） | 空字串；保留期限頁寫明開啟保留時必填（"This is required when retention is enabled."），文件沒有說明空字串服務的情境                                                                                                              | `filesystem`：資料放在本機檔案系統                                         |
| `compactor.working_directory`      | 標記檔與暫時的索引表放在哪個目錄                                                       | 映像檔的 `common.path_prefix` 是 `/loki`，所以預設是 `/loki/compactor`；保留期限頁建議把標記檔放在持久的磁碟上，compactor 重啟之後才繼續處理待刪的 chunk（同一頁另有把標記檔放進物件儲存的做法）                                 | 等於預設值，寫出來讓標記檔的位置看得見；它跟其他資料在同一個持久的目錄底下 |
| `compactor.compaction_interval`    | 合併索引的間隔；保留的執行間隔沒有另外設時由它算出                                     | `10m`；保留的執行間隔另有 `apply_retention_interval`，保留期限頁寫的是它維持預設 `0s` 時，執行間隔是 `compaction_interval` 加上 min(10 分鐘, `compaction_interval` ÷ 2)，預設是 10 + 5 = 15 分鐘；文件沒有說明 10 分鐘服務的情境 | 維持預設；實驗改成 `1m` 只為了在幾分鐘內看到結果                           |
| `compactor.retention_delete_delay` | 標記過期之後隔多久才刪 chunk 檔（刪除等待）                                            | `2h`；保留期限頁寫的理由是讓 index gateway（替查詢端提供索引副本的元件）有時間更新它下載的索引副本，以及設定寫錯時留一段可以取消刪除的時間                                                                                       | 維持預設；實驗改成 `2m` 只為了在幾分鐘內看到結果                           |
| `limits_config.retention_period`   | 所有 stream 共用的保留期限                                                             | `0s`，代表不刪，服務的情境見〈Loki 的預設保留〉                                                                                                                                                                                  | 依要回頭查多久決定，推算見〈從要回頭查多久推算保留期限與磁碟大小〉         |

保留期限要成立，前提是 Loki 的資料目錄 `/loki` 掛在持久的 volume 上：`grafana/loki` 映像檔沒有宣告 volume，沒掛載時資料留在容器的可寫層，`docker compose pull` 之後重建容器就整個清空，跟設了多長的保留期限無關。

### 確認保留有在執行：設定沒有生效時的現象與指標

只寫 `retention_period` 而沒開 `retention_enabled` 時，Loki 照常啟動，log 裡沒有任何一行提到保留。實測把 `retention_period` 設成 48 小時、compaction 的間隔設成 1 分鐘，Loki 啟動 11 分鐘之後五天前的 20 萬行仍然全部查得到，五張每日索引表都在，`loki_compactor_apply_retention_last_successful_run_timestamp_seconds` 仍然是 0。設定寫了、而保留沒有執行，從 log 與查詢結果都看不出來。這種情形有兩個常見的成因：照 Prometheus 的寫法只設一個保留旗標（Prometheus 的保留只有 `--storage.tsdb.retention.time` 一個啟動旗標），在 Loki 上就是只寫 `retention_period`；部署時掛載的設定檔遺失，Loki 退回映像檔的預設設定，同樣不刪也不報錯。

下面兩個訊號用來判斷保留是否在執行。第一個是**保留時間戳**，也就是 `loki_compactor_apply_retention_last_successful_run_timestamp_seconds`：開了保留的實驗裡，它在保留執行過之後是那一次執行的時間戳，所以 Loki 已經連續執行超過兩個保留的執行間隔（預設約 30 分鐘）之後，它仍然是 0、或它的值離現在超過兩個保留的執行間隔時，代表保留沒有在跑。判斷的門檻是預期的執行週期再加一段寬限，取兩個間隔就是容許一次執行延誤：只取一個間隔時，單次執行晚了幾秒就被判成沒在跑；取得更長時，保留停掉之後要更久才看得出來。這是心跳監看的判斷方式，見 [Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/) 卡。第二個是 chunk 目錄的大小：保留在執行時，Loki 開始收 log、過了保留的天數之後，chunk 目錄約等於每天寫出的 chunk 量 ×（保留的天數 ＋ 約 0.18 天），之後大致持平；0.18 天是最長刪除延遲（〈從過期到釋放磁碟的延遲（最長刪除延遲）與刪除之後查詢端的快取〉）換算成天數。收滿保留的天數之後，chunk 目錄超過這個量、而且每天仍以約一天份的 chunk 增加，代表保留沒在跑。

把保留時間戳寫成告警規則時，要一起處理 Loki 剛啟動、Loki 反覆重啟、Prometheus 抓不到 Loki 這三種情形；這個指標由 Loki 在 HTTP 的 `/metrics` 公開，所以要讓 Prometheus 抓取 Loki。剛啟動的 Loki 這個指標還是 0，所以排除 Loki 啟動之後的頭兩個保留的執行間隔；排除時用 `time() - process_start_time_seconds` 這類「已經連續執行多久」的值判斷，不用規則的 `for:`（條件要持續多久才觸發），因為 `for:` 只延後告警，Loki 剛啟動、指標是 0 的那段時間照樣算進持續時間。Loki 反覆重啟、間隔比 `compaction_interval` 短時（例如記憶體不足被核心的 OOM killer 殺掉，再由 Docker 的 restart policy 拉起來，見 [OOM Killer and Exit Code 137（OOM killer 與退出碼 137）](/linux/dotfile/knowledge-cards/oom-exit-code-137/) 卡），compactor 每次重啟都要先等一個 `compaction_interval` 才第一次合併與執行保留，保留一次也不會執行，而每次重啟都落在排除的區間裡，所以另外對重啟次數告警，例如 `changes(process_start_time_seconds[1h])` 大於 0。Prometheus 抓不到 Loki 時這個指標整條消失，比較大小的告警不會響，所以另外用 `absent(...)` 或 `up` 對抓取失敗告警。

### 實測的時間線：從索引上傳到 chunk 檔被刪除

兩段都寫上之後，實測的時間線如下（保留 48 小時，compaction 的間隔 1 分鐘、刪除等待 2 分鐘，時間從 Loki 啟動起算）：兩批 log 在約 1 分鐘內送完並寫成 chunk；第 6 分鐘 ingester 把這兩批 log 的索引從自己的目錄上傳到共用的索引目錄（本篇是本機檔案系統上的目錄），成為兩張每日索引表（五天前與一天前各一張）；再過 5 秒 compactor 合併這兩張表；第 7 分鐘 compactor 第一次執行保留，把五天前那張表裡的 20 個 chunk 標記為過期；刪除等待過了之後，sweeper（compactor 裡負責刪檔的背景程序）刪除 chunk 檔，第 13 分鐘量到的 chunk 目錄從 17,556 KB 降到 8,760 KB，五天前的 20 個 chunk（8,972,086 bytes）全部刪除，一天前的 14 個 chunk 留著。compactor 標記過期 chunk 時讀的是已經上傳到共用索引目錄的每日索引表，索引還留在 ingester 那裡時，那段時間的 chunk 不在 compactor 處理的範圍內；另一次實驗（依服務分開保留那一次）的索引在啟動之後約 9 分鐘才上傳，所以從送進資料到保留第一次處理到這批資料，中間要多等一段索引上傳的時間。

### 從過期到釋放磁碟的延遲（最長刪除延遲）與刪除之後查詢端的快取

compactor 執行保留時刪掉的是索引裡指向過期 chunk 的紀錄，chunk 檔在刪除等待（`retention_delete_delay`）過了之後才由 sweeper 刪除，所以磁碟空間在標記之後才釋放，預設是標記之後 2 小時。開啟或縮短保留之後，已經過期的 chunk 要等下一次保留執行標記、再等刪除等待才刪除，預設合計最長約 2 小時 15 分（執行間隔 15 分鐘加上刪除等待 2 小時），下文稱**騰出空間的時間**。compactor 以整個 chunk 為單位標記，依據是 chunk 裡最新一行的時間：chunk 裡最新的一行還在保留期限內，整個 chunk 都留著，連同裡面比保留期限還舊的行。實驗裡有一次沒有帶批次的 label，把五天前與一天前兩批 log 接連送進同一條 stream，ingester 把兩批寫進同一批 chunk，那幾個 chunk 的時間範圍從 118 小時前跨到 23 小時前；在保留 48 小時的設定下，這幾個 chunk 整個留著，裡面五天前的行因此沒有刪。

一個 chunk 涵蓋多長的時間由 ingester 的 `max_chunk_age`（預設 2 小時）決定：ingester 每 30 秒檢查一次各 chunk 裡第一行與最後一行的時間戳相差多久，超過 `max_chunk_age` 就把 chunk 寫出去、開新的 chunk。即時送進來的 log 每 30 秒增加的時間範圍只有 30 秒，一個 chunk 裡最舊的一行因此最多比最新的一行早約 2 小時，要等最新的一行也過期，整個 chunk 才被標記。**最長刪除延遲**是即時送進來的一行 log 從過了保留期限到從磁碟上消失的最長時間，預設約 4 小時 15 分，由三段相加：chunk 最多再晚 2 小時才整個過期（`max_chunk_age`）；保留每 15 分鐘才執行一次（預設的執行間隔）；標記到刪除之間隔 2 小時（刪除等待）。比對只在每 30 秒的檢查時做，兩次檢查之間送進來的行都寫進同一個 chunk；收集端中斷之後補送積壓的 log 時，30 秒內就能送進時間戳跨好幾小時的行，這種 chunk 的時間範圍可以跨過補送涵蓋的整段時間，最長刪除延遲裡的那 2 小時要換成補送涵蓋的時間。換成自己的設定時，把這三個值代進去重算。

刪除之後再查同一段時間，查詢回傳什麼取決於查詢端（處理查詢的 querier 等元件）的快取。實驗裡 chunk 檔已經從磁碟上刪掉，查五天前那兩小時仍然回傳 20 萬行；重啟 Loki 之後再查，回傳 0 行。磁碟上已經沒有那些檔案、而重啟就查不到，由此推得重啟前回傳的是行程記憶體裡的副本（這是推論，實驗沒有分開量是哪一個快取）。

Loki 在記憶體裡留著兩種可能讓查詢回傳已刪資料的副本。一種是嵌入式快取（embedded cache）：沒有設定 memcached 或 redis 這類外部快取時，Loki 在啟動時自動打開 chunk 與查詢結果的嵌入式快取。設定參考頁列的 `chunk_store_config.chunk_cache_config.embedded_cache.enabled` 預設是 `false`，而這個欄位只管設定檔裡有沒有明寫要開；明寫或自動打開，chunk 快取的上限都是 100 MB、項目保留 1 小時。另一種是查詢端下載的索引副本，它每 5 分鐘才重新同步一次（`storage_config.tsdb_shipper.resync_interval` 的預設值）。照 chunk 快取的 1 小時與索引副本的 5 分鐘推得，刪除之後最久約 1 小時內，查詢仍可能回傳已經刪掉的資料。所以 chunk 目錄的大小與 compactor 的兩個指標才反映刪除是否發生：`loki_boltdb_shipper_retention_marker_count_total` 是標記為過期的 chunk 數，`loki_boltdb_shipper_retention_sweeper_chunk_deleted_duration_seconds_count{status="success"}` 是實際刪除的 chunk 數；兩個指標的名字沿用舊的 boltdb_shipper 前綴，用 TSDB 索引時也是這兩個名字。開啟保留之後馬上用查詢確認，看到的可能是快取裡的副本。

### 開啟保留之前已經收下的 log

開啟保留之前已經收下的 log 是否會被刪，決定了磁碟快滿時才回頭開啟保留能不能騰出空間。實測先用映像檔的預設設定收下五天前與一天前兩批 log，等索引上傳之後，換成保留 48 小時的設定、以同一個資料目錄重新啟動：重新啟動之後約 1 分鐘 compactor 第一次執行保留，標記五天前的 chunk，8 分鐘之後 chunk 目錄從 17,552 KB 降到 8,756 KB，五天前那一批查不到了，一天前那一批還在。保留期限頁有一句寫保留期限的變更不追溯已經收下的 log（"Changes to your retention period are not retroactive, that is, they are not applied to logs that have already been ingested."），而在 3.7.11 的單一執行檔與本機檔案系統上，開啟之前收下的 log 照新的期限刪除了。各元件分開部署（microservices mode）、chunk 放在物件儲存時，開啟之前收下的 log 是否被刪，以開啟之後 compactor 的標記數有沒有增加、chunk 的用量有沒有下降為準。空間同樣要過了騰出空間的時間（〈從過期到釋放磁碟的延遲（最長刪除延遲）與刪除之後查詢端的快取〉）才釋放，所以磁碟已經寫到 90% 時開啟保留，預設設定下約 2 小時 15 分之內騰不出空間；這段時間 ingester 持續拒收寫入，送 log 的一方怎麼處理被拒收的 log、哪些情形下會遺失，見〈送 log 的一方在拒收期間：重試、反壓與遺失的條件〉。

## 儲存用量的量法：收下的量、壓縮倍數、索引與 WAL

磁碟用量由收下的量與壓縮倍數決定，兩個都要在自己的服務上量，因為壓縮倍數取決於 log 的內容。收下的量用 Loki 自己的指標算：`loki_distributor_bytes_received_total` 是送進來的 log 行的位元組數（未壓縮），它也算進被拒收的批次；被拒收的部分記在 `loki_discarded_bytes_total`，依 `reason` 分開。實驗的推送速度超過 Loki 預設的每秒 4 MB 上限（`limits_config.ingestion_rate_mb`），Loki 對其中 56 批（各 2,000 行）回 HTTP 429（`ingestion rate limit exceeded for user fake (limit: 4194304 bytes/sec)`；`fake` 是 Loki 沒開多租戶時使用的租戶 ID，租戶是 Loki 隔離資料與套用限制的單位），腳本等 0.25 秒再重送：`loki_distributor_bytes_received_total` 是 109,477,633，`loki_discarded_bytes_total{reason="rate_limited"}` 是 23,945,842，相減的 85,531,791 正好是兩批 log 行的位元組數。收集端中斷一段時間之後補送積壓的 log、或平常寫入的尖峰超過這個上限時，Loki 同樣回 429，所以收下的量的尖峰速率要拿去跟 `ingestion_rate_mb` 比。

每天實際收下的量，是 `loki_distributor_bytes_received_total` 在一天裡的增量減去 `loki_discarded_bytes_total` 在同一天的增量；兩個指標都依租戶、`reason` 這類 label 分成好幾條，相減之前先各自加總。只看收到的那一個指標，被拒收而重送的部分會算兩次。這個相減只扣得掉記在 `loki_discarded_bytes_total` 的拒收：ingester 因為磁碟用量超過門檻而拒收的批次（〈磁碟將滿時的寫入限制〉）不記在那裡，所以有這種拒收的那幾天差值偏高，那幾天改用 `loki_ingester_chunk_stored_bytes_total` 乘上壓縮倍數推回收下的量，或排除那幾天。

導入 Loki 之前還沒有這些指標可讀。要先決定磁碟大小時，收下的量用 Docker 那一份估：沒有設輪替時，看一天之內各容器的 json-file 增加了多少（在 `/var/lib/docker/containers/` 底下；json-file 每行多包一層 JSON，估出來比 Loki 計的 log 行位元組數大）；設了輪替時檔案長到上限就被輪替，大小不再增加，改用 `docker logs --since 24h` 取出每個容器最近一天的輸出，再算它的位元組數。壓縮倍數先用本篇量到的 4.8 倍，上線之後再照本節的方法重量。

依服務分開看收下的量，用 Loki 的 volume API：`/loki/api/v1/index/volume` 以 LogQL 的 stream selector（選出 stream 的 label 比對式，例如 `{service=~".+"}`，`service` 換成自己環境裡標出服務的 label）與時間範圍為參數，依 label 回傳那段時間的位元組數（`limits_config.volume_enabled` 預設開著）。實驗資料五天前那一批，catalog 約 14.9 MiB、auth 約 14.4 MiB、checkout 約 11.4 MiB（API 回傳的是位元組數，這裡換算成 MiB），三者相加約 40.7 MiB，等於這一批的 42,763,183 bytes。三個服務的行數相同（各約 6.7 萬行），大小的差距來自各服務每行的平均長度：從大小與行數推算，checkout 每行約 179 bytes，catalog 約 234 bytes。要決定少收哪一個服務的 log 時，從這個 API 的回傳看得出哪個服務佔得最多。volume API 只依 label 分；健康檢查這類只能從 log 內容認出來的行，以及等級沒有做成 label 的 debug 行，佔多少要用 LogQL 的 `bytes_over_time` 加上行過濾在一段時間內量。

壓縮之後的量看 chunk 目錄的大小，或 `loki_ingester_chunk_stored_bytes_total`（ingester 寫出的 chunk 的位元組數）。實驗的 85,531,791 bytes 寫成 17,907,089 bytes 的 chunk，約 4.8 倍；這組測試資料每行有一個 32 字元的隨機 trace id，隨機的部分幾乎無法壓縮，內容重複性更高的 log 倍數會更高。這個倍數用 chunk 的預設壓縮方式（`ingester.chunk_encoding`，Loki 3.7 預設 gzip）量得，換一台主機或另一種 log 格式要重量：拿同一段時間收下的量除以那段時間寫出的 chunk 位元組數。

索引的大小隨 chunk 數與保留的天數增加。實驗的 6 條 stream、34 個 chunk、兩張每日索引表，索引目錄是 8 到 12 KB，compactor 的工作目錄 40 KB，跟 17 MB 的 chunk 差了三個數量級以上。

WAL 的大小隨 ingester 記憶體裡還沒寫成 chunk 的資料量變動，它由兩部分組成：檢查點（checkpoint）存的是記憶體裡各 chunk 的內容，已經壓縮的部分照壓縮之後的大小存，每條 stream 正在寫的那一段（head block，最多約 256 KB）未壓縮；segment 存的是上一次檢查點之後收到的寫入，未壓縮。ingester 預設每 5 分鐘寫一次檢查點，寫完就把檢查點之前的 segment 截掉（Loki 3.7.11 原始碼的 `pkg/ingester/checkpoint.go`）。實驗兩批共 85.5 MB 在一個檢查點間隔內送完，呼叫 ingester 的 `/flush` 端點強制寫出 chunk 之後，WAL 目錄是 94,816 KB，比收下的 log 還大，因為這些資料全部還在 segment 裡，以未壓縮的資料加上紀錄的格式存；10 分鐘之後再量，目錄回到 0：chunk 已經寫出，下一次檢查點之後 ingester 清掉了對應的 segment。

**WAL 上限**是從設定與原始碼推得的、持續寫入時 WAL 的最大值，前提是一條 stream 的資料最長在記憶體裡停留約 `max_chunk_age`（預設 2 小時），由這三樣相加：最近兩小時收下的量 ÷ 壓縮倍數；每條 stream 最多約 256 KB 的未壓縮 head block × stream 數（量少的 stream 兩小時的量可能整段都還在 head block 裡）；segment 裡最近 5 到 10 分鐘收下的未壓縮量。收集端中斷或被拒收之後補送積壓時，segment 那一項改成兩個檢查點間隔內最多以 `ingestion_rate_mb`（預設每秒 4 MB）收下的量，約 2.4 GB（推論，以預設值相乘）。chunk 寫不到磁碟時（〈磁碟將滿時的寫入限制〉實測裡 `failed to flush chunks` 那一種），chunk 一直留在記憶體與檢查點裡，WAL 沒有這個上限。這是推得的上限，持續寫入時的實際大小以 WAL 目錄量到的為準。

## 從要回頭查多久推算保留期限與磁碟大小

保留期限從出事時要讀多久以前的 log 推算。要讀的範圍由兩段時間組成，起點都是異常發生（症狀第一次出現）的時間點：**發現延遲**（time to detect）是異常發生到有人開始查 log 之間的時間，**追查回溯期間**是查證時要讀到的最早那一行比異常發生早多久。

發現延遲依發現的管道而不同。常見的管道有三種。異常由告警發現時，告警本身以分鐘計，發現延遲還要加上告警響起到有人打開 log 的時間：沒有夜間值班的團隊，週五晚上響的告警到下一個工作日才有人查，這一段以天計。由每週營運會議讀趨勢發現時可能是一週，會議讀哪些趨勢、多久讀一次見 [4.29 值班的例行檢查](/backend/04-observability/on-call-routine-checks/)。由使用者回報、客服轉給工程查證時，發現延遲是使用者遇到錯誤到工程查 log 的時間，由使用者多久之後回報、客服單在佇列裡放多久、工程多久排到這張單幾段相加，各段的拆法與一組加起來約 27 天的算例在 [11.16 面向終端使用者的錯誤碼與請求編號](/backend/11-api-design/end-user-error-code-and-reference-id/#log-保留期從使用者遇到錯誤到工程查-log-的時間) 的〈log 保留期：從使用者遇到錯誤到工程查 log 的時間〉，客服轉單的流程見 [8.24 客服回報的處理](/backend/08-incident-response/support-escalation-and-engineering-reply/)。這三種以外還有發現延遲更長的管道，例如月結對帳才發現的資料不一致，以月計。

追查回溯期間從自己過去的事件檢討紀錄取：每一次事件裡，查證時實際讀到的最早那一行 log 比異常發生早多久，取最長的那一次。成因記在 log 以外的地方（部署紀錄、版本控制）時，要讀的 log 只有症狀那一段，這個值接近 0。還沒有事件檢討紀錄時，以最近幾次部署之間最長的間隔估：成因是症狀出現之前最近一次部署時，成因到症狀的間隔不會超過兩次部署之間的間隔；累積紀錄之後再換掉。

讀者依賴的各個發現管道裡最長的發現延遲，加上追查回溯期間，是**保留期限的下限**；發現延遲與追查回溯期間各取歷來最長的那一次，兩者未必來自同一個事件，所以相加的結果是保守的估計。保留期限短於下限時，從那個管道晚發現的異常，到了要查的時候成因那段時間的 log 已經刪了，查證只剩指標與使用者的描述。依法規要保留的稽核紀錄另外算，保留期間與存放方式見 [4.12 Audit Log 邊界與 PII 治理](/backend/04-observability/audit-log-governance/)，不放在這份依時間刪除的 log 裡；受法規保留要求的 log 本身就是 access log 這類營運 log 時，它的保留期限取法規要求的期間與保留期限的下限之中較長的那一個，法規另訂了保留上限時以法規為準，判斷哪些 log 受約束同樣見 4.12。

磁碟大小從保留期限往回算，各項的量法在〈儲存用量的量法〉：

- **chunk**：每天收下的量 ÷ 壓縮倍數 × 保留的天數，再加上最長刪除延遲期間多佔的量（約 4 小時 15 分，4.25 ÷ 24 約 0.18 天份的 chunk，見〈從過期到釋放磁碟的延遲（最長刪除延遲）與刪除之後查詢端的快取〉）。以本篇的 4.8 倍為例，每天收下 1 GB 時每天寫出約 210 MB，保留 30 天約 6.3 GB，最長刪除延遲再多佔約 40 MB。
- **WAL**：〈儲存用量的量法〉推得的 WAL 上限；收下的量用寫入高峰那兩小時的值，因為 WAL 跟著最近兩小時的寫入量變動，高峰決定它的最大值，那兩小時的量用收下的量那兩個指標在那兩小時內的增量算。
- **索引與 compactor 的工作目錄**：隨 chunk 數與天數增加；實驗的 34 個 chunk 對應約 12 KB 的索引，跟 chunk 差三個數量級以上。
- **同一個檔案系統上的其他寫入者**：dockerd 寫的 json-file（上限的算法在〈一行 log 在主機上的兩份〉）、Docker 的映像檔與 build cache、journald、Prometheus（[單機 Compose 的最小監控堆疊：各 exporter 的掛載、讀取設定與 Grafana 佈建](/backend/04-observability/vendors/prometheus/single-host-compose-stack/) 設了 `--storage.tsdb.retention.time=15d`，大小的估法見 [Prometheus 容量規劃與故障模式](/backend/04-observability/vendors/prometheus/capacity-failure-modes/#disk由-retention-期與-ingestion-rate-決定) 的〈Disk：由 retention 期與 ingestion rate 決定〉）、資料庫，各取規劃期末的大小。規劃期是從現在到下一次檢討磁碟大小為止；這些寫入者會隨時間變大，規劃期內最大的那個值才是要預留的空間。〈磁碟將滿時的寫入限制〉寫的 WAL 門檻檢查量的是 WAL 所在的整個檔案系統，不只 Loki 自己的目錄；WAL 放在獨立的 volume 時，這一項不算進 WAL 所在的檔案系統。

這幾項相加之後，總量要落在告警門檻以下，而告警門檻要比 WAL 的拒收門檻（檔案系統容量的 90%）低，兩個門檻之間留出告警響起之後處理的時間（門檻怎麼定在〈WAL 所在檔案系統的告警門檻：拒收之前留出處理時間〉）。磁碟已經固定時反過來算：可用的天數約等於（容量 × 告警門檻 − WAL 上限 − 其他寫入者）÷ 每天寫出的 chunk 量，再減去最長刪除延遲的約 0.18 天。算出來是 0 天以下時，代表這顆磁碟扣掉其他寫入者與告警餘裕之後放不下 Loki，縮短保留期限與減少每天寫出的量都補不了，只剩〈保留期限與磁碟大小：兩個分開決定的量〉列的加大或換掉儲存那一類。算出來是正的、但比要回頭查的天數短時，三類手段都可以考慮，選擇的條件在〈降低 log 磁碟用量的手段、帶進的成本與選擇的條件〉。

## 依 stream 分開保留期限：retention_stream

同一台主機上不同服務要回頭查的天數不同時，可以用 `limits_config.retention_stream` 替符合條件的 stream（stream 與 label 的定義在〈一行 log 在主機上的兩份〉）設另一個保留期限，Loki 對其餘的 stream 套用 `retention_period`。天數不同的成因是各服務的異常經由不同的管道被發現：錯誤主要由使用者回報、經客服轉單才到工程的服務（登入、付款），發現延遲以週計；錯誤由告警抓到的內部服務，發現延遲以分鐘到天計（〈從要回頭查多久推算保留期限與磁碟大小〉）。`retention_stream` 預設是空的清單，所有 stream 共用 `retention_period`，服務的是各服務要回頭查的天數相同的主機（從機制推論，保留期限頁沒有說明預設值服務的情境）。每一條規則有三個欄位：`selector` 選 stream；`priority` 是優先序，多條規則同時符合時，Loki 依它選用哪一條；`period` 是保留期限。保留期限頁寫明 `selector` 只能填 label 的比對（"You can only use label matchers in the `selector` field"），log 的內容與其他 LogQL 運算式都不能用；每條規則的 `period` 至少 24 小時；多條規則符合時，Loki 取 `priority` 較大的那條，`priority` 相同時取較短的期限。

依服務分開保留時用的是已經存在的 label，stream 數不變。實測把 auth 設成 144 小時、其他服務維持 48 小時，兩批的 auth stream 都符合這個 selector：

```yaml
limits_config:
  retention_period: 48h # 實驗用的值；實際的期限照〈從要回頭查多久推算保留期限與磁碟大小〉推算
  retention_stream:
    - selector: '{service="auth"}' # 換成自己環境裡標出服務的 label 與值
      priority: 1
      period: 144h # 實驗用的值；使用者回報的服務要照發現延遲（以週計）推算，通常比這個長
```

保留執行完、重啟 Loki 清掉快取之後，五天前那一批只剩 auth 的 66,791 行（7 個 chunk，2,872,074 bytes），checkout 與 catalog 那天的 log 都刪了，一天前的三個服務都還在。

依 log 等級分開保留（error 留久一點、info 與 warn 照 `retention_period`）是這個做法的變體，前提是等級要做成 stream 的 label：`selector` 只比對 label，而等級原本寫在 log 的內容裡（JSON 的 `level` 欄位），要由收集端從內容取出來、設成 label 再送給 Loki。代價是 stream 數乘上等級數：每個服務的 stream 從一條變成每個等級一條。實測同一份資料加上 `level` label 之後，每一批的 stream 從 3 條變成 9 條；chunk 的總位元組數差不多（17,308 KB 與 17,556 KB），而 chunk 檔變多（五天前那一批從 20 個變成 33 個，一天前從 14 個變成 20 個），因為 ingester 替量少的 error 與 warn stream 各自寫出小的 chunk。保留 error 144 小時、其餘 48 小時之後，五天前那一批只剩 error 的 6,018 行，留在 5 個共 283,618 bytes 的 chunk 裡。

依服務與依等級的規則同時存在時，一條 stream 可能同時符合兩條（`{service="auth", level="error"}` 符合 `{service="auth"}` 也符合 `{level="error"}`）。兩條的 `priority` 都寫 1 時，Loki 取較短的期限；要讓這條 stream 拿到較長的期限，期限長的那條給較大的 `priority`；要讓某一類 log 一律短留（例如 debug 一律 24 小時），那一條給最大的 `priority`。stream 數再往上增加時，ingester 記憶體裡同時開著的 chunk 也跟著增加，Loki 也對每個租戶的 stream 數設了上限；label 的取值範圍怎麼控制、stream 數的上限在哪裡，見 [Grafana Loki 設計與操作限制](/backend/04-observability/vendors/grafana-stack/loki-design-operational-limits/#label-cardinality-爆炸) 的〈Label cardinality 爆炸〉。

不把等級做成 label 時，可以由 cron 這類排程定期送帶行過濾的刪除請求，例如每天刪掉三天前的 debug 行。Loki 的 [log 刪除](https://grafana.com/docs/loki/latest/operations/storage/logs-deletion/) API 接受一段時間範圍，還可以另外加上行過濾（`deletion_mode` 預設 filter-and-delete）。stream 數不變，代價是 compactor 要改寫 chunk，刪除頁寫明帶行過濾的刪除是 compactor 最吃資源的處理之一，排程也要另外維護。依訊號類型分開保留期限的原則（error log 與 debug log 各留多久）見 [4.7 Cardinality 治理與成本邊界](/backend/04-observability/cardinality-cost-governance/#tier-邊界依訊號類型差異化) 的〈Tier 邊界依訊號類型差異化〉；4.7 的分層還包括降精度與歸檔，單機的 Loki 自動刪除時只依時間。

## 磁碟將滿時的寫入限制：WAL 的 disk_full_threshold

Loki 的自動刪除只依時間：保留期限頁寫的刪除條件都是保留期限，沒有依磁碟用量刪除的設定，這一點跟 Prometheus 不同（Prometheus 設了 `--storage.tsdb.retention.size` 時，資料超過指定大小就先刪最舊的資料，見 Prometheus 文件的 [Storage](https://prometheus.io/docs/prometheus/latest/storage/)）。磁碟將滿時 Loki 有的是另一種保護：ingester（接收寫入、把 log 寫成 chunk 的元件，定義在〈一行 log 在主機上的兩份〉）的 `wal.disk_full_threshold`（命令列旗標 `-ingester.wal-disk-full-threshold`），預設 `0.9`。設定參考頁的說明是 "Threshold for disk usage (0.0 to 1.0) at which the WAL will throttle incoming writes. Set to 0 to disable throttling."；同一份文件的 [WAL 操作頁](https://grafana.com/docs/loki/latest/operations/storage/wal/)寫出它服務的情境：WAL 所在的磁碟用到 90% 時，ingester 拒收新的寫入，"instead of accepting data it cannot persist"，也就是不收寫不進 WAL、重啟之後會遺失的資料。同一頁寫明 ingester 每 10 秒做一次這項檢查，量的是 WAL 目錄所在的整個檔案系統，不只 WAL 檔的大小，所以建議 WAL 的 volume 不跟其他資料共用（"you should not share the WAL volume with other data."）；用量降回門檻以下時，ingester 自動恢復寫入；Windows 上沒有這項限制。Docker 跑在虛擬機裡時（macOS 上的 OrbStack 與 Docker Desktop），這個檔案系統是虛擬機裡的磁碟，它的用量跟主機本機的磁碟要分開看，兩者的關係見 [4.26 單機容器服務的流量與資源監控](/backend/04-observability/host-traffic-resource-monitoring/#磁碟docker-資料的映像檔與主機本機的磁碟) 的〈磁碟：Docker 資料的映像檔與主機本機的磁碟〉。

這項檢查只量 WAL 目錄所在的那一個檔案系統。照 WAL 操作頁的建議把 WAL 放到獨立的 volume、chunk 留在另一顆磁碟時，chunk 那一顆寫滿不會觸發拒收：ingester 寫不出 chunk，chunk 留在記憶體與檢查點裡（下面實測裡 `failed to flush chunks` 那一種）。這時替 chunk 所在的磁碟另外設 node_exporter 的剩餘比例告警，並對 `loki_ingester_chunks_flush_failures_total` 的增加告警；那一顆的告警門檻照〈WAL 所在檔案系統的告警門檻：拒收之前留出處理時間〉的算式算，基準從 0.9 換成寫滿（1.0）。

實測用一個 96 MB 的 tmpfs 當 Loki 的資料目錄，在 Loki 執行中寫一個佔位檔把用量推到 94%，再每秒送 2,000 行：

- **超過門檻到下一次檢查之間**：寫入照樣成功，用量繼續漲到 97%。
- **檢查發現超過門檻之後**：Loki 記下 `disk usage exceeded threshold, throttling writes`（`usage_percent=96.59%`），之後對每一次推送都回 HTTP 500，回應的訊息是 `rpc error: code = Unknown desc = Ingester is shutting down`。這則訊息的文字跟 ingester 的實際狀態不符：拒收期間 ingester 仍在執行，`/ready` 回 200，查詢照常回傳結果，ring（Loki 記錄各元件狀態的成員清單）裡的狀態是 ACTIVE。收集端只記得到這則訊息，排查容易往 ingester 重啟或部署的方向走；拒收是否出自磁碟，要看 Loki 自己 log 裡 `throttling writes` 那一行，或 `loki_ingester_wal_disk_usage_percent`。
- **刪掉佔位檔、用量降到 38% 之後**：ingester 在下一次檢查時記下 `disk usage below threshold, resuming writes`，推送恢復成功；刪掉之後到那次檢查之間，Loki 對 4 次推送仍然回 500。
- **把磁碟寫到 100% 再呼叫 `/flush` 強制寫出 chunk**：ingester 記下 `failed to flush chunks: store put chunk: ... no space left on device`，chunk 留在記憶體裡，`loki_ingester_chunks_flush_failures_total` 加一，查詢照常。WAL 操作頁寫明這種情形下（門檻關掉，或寫入在下一次檢查之前寫滿磁碟）送進來的寫入不會失敗，但也不會寫進 WAL，行程在這時重啟就遺失那些 log。

### 送 log 的一方在拒收期間：重試、反壓與遺失的條件

拒收期間送不進來的 log 是否遺失，取決於送 log 的一方怎麼處理被拒收的批次。Grafana Alloy 的 [`loki.write` 文件](https://grafana.com/docs/alloy/latest/reference/components/loki/loki.write/)寫的是：`loki.write` 遇到可以重試的錯誤時，以 500 毫秒到 5 分鐘的退避間隔（backoff）重試，預設最多 10 次，用完之後丟掉那一批，丟掉的行數記在 `loki_write_dropped_entries_total`（在 Alloy 自己的 `/metrics`）；同一頁也寫明 HTTP 429 預設會重試、其他 4xx 不重試。原始碼裡寫了文件沒寫的部分：Alloy v1.22.1 把 5xx 與連線錯誤也當成可以重試的錯誤（`internal/component/common/loki/client/shards.go`），所以 Loki 拒收時回的 500 會重試。退避的間隔每次加倍並帶隨機抖動（見 [Jitter](/backend/knowledge-cards/jitter/) 卡），上限 5 分鐘（Alloy 用的 dskit 的 `backoff/backoff.go`，見 [Exponential Backoff](/backend/knowledge-cards/exponential-backoff/) 卡）。「最多 10 次」在原始碼裡是總共送出 10 次，送與送之間等 9 次，等待合計約 4 分 15 秒到 8 分半。

重試用完之後，其餘的 log 不一定跟著遺失。`loki.write` 的 `block_on_overflow` 預設開著：送出的佇列滿了之後，Alloy 停止從來源讀新的 log，而不是丟掉它們（下游處理不了時讓上游停下來，稱為反壓，backpressure），所以這些 log 留在來源，也就是還在 Docker 的 json-file 裡，寫入恢復之後補送（來源端停止讀取之後檔案的位置不前進，這一點是從 `block_on_overflow` 的說明推論，沒有實測）。所以預設設定下，拒收期間丟掉的是重試用完的那幾批；整段遺失的情形是這段時間 json-file 被 `max-size` 與 `max-file` 輪替掉、容器被重建，或補送的 log 比 `limits_config.reject_old_samples_max_age`（預設一週）還舊而被拒收。`loki_write_dropped_entries_total` 以 `reason` label 分開丟掉的原因；維持預設設定時，拒收期間增加的是重試用完而丟掉的批次。

### WAL 所在檔案系統的告警門檻：拒收之前留出處理時間

ingester 的這項檢查量的是整個檔案系統，所以同一顆磁碟上的其他寫入者（dockerd 寫的 json-file、Docker 的映像檔、Prometheus、資料庫）寫進的資料讓用量超過 90% 時，log 一樣送不進來，而 Loki 的保留只刪得掉 Loki 自己的 chunk，騰不出其他寫入者佔的空間。所以告警的門檻設在 90% 之前，在拒收開始之前就響；這種門檻怎麼跟檢查間隔一起推算，另見 [長期上線主機的維護項目](/devops/operations/09-host-lifecycle/long-running-host-maintenance/) 的警戒值。要讀的指標是 `loki_ingester_wal_disk_usage_percent`，它是 WAL 所在檔案系統的用量（0 到 1）。

告警門檻比 0.9 低的幅度由這條算式決定：

> 幅度 ＝（這個檔案系統每天增加的量 × 處理一次需要的天數 ＋ 單次突增的最大量）÷ 檔案系統的容量

每天增加的量分兩種情形。Loki 開始收 log 之後、還沒收滿保留的天數時，Loki 每天多一天份的 chunk。收滿保留的天數之後，Loki 的用量大致持平，每天增加的是其他寫入者佔用的空間，以及收下的量本身變多時多寫出的 chunk；這一項可能接近 0，這時幅度主要由單次突增決定。單次突增是一次就寫進來的量：收集端補送積壓時 WAL 的 segment 暫時變大（〈儲存用量的量法〉推得預設約 2.4 GB），或一次拉下新的 Docker 映像檔、資料庫做一次維護。

處理一次需要的天數（小時換算成天）由兩段相加。第一段是告警送達到有人開始處置的最長時間，沒有夜間值班時算到下一個工作日。第二段是處置本身生效的時間，取實際會採用、而且不讓保留期限低於下限（〈從要回頭查多久推算保留期限與磁碟大小〉）的那一種處置：縮短保留期限要等騰出空間的時間（預設約 2 小時 15 分）；加大磁碟要多久，取決於自己的環境多久換得了容量。在收集端少收的效果分兩種情形：用量平穩增加時，少收只讓用量長得慢，不騰出已經佔用的空間，不算在這裡；某個服務突然灌出大量 log 時，在收集端丟掉那一類行是止住增加最快的處置。舉例：容量 100 GB、收滿保留之後每天增加 0.5 GB、沒有夜間值班（第一段取 3 天，涵蓋週末）、處置是加大磁碟而雲端加一顆磁碟約 1 小時、單次突增取 2.4 GB，處理天數是 3 天加 1 小時，約 3.04 天，幅度約（0.5 × 3.04 + 2.4）÷ 100 ≈ 3.9%，告警門檻約 86%。

拒收已經開始、或 chunk 寫不到磁碟時，下面兩個指標會增加，負責主機的人對它們的增加寫告警規則。`loki_ingester_wal_disk_full_failures_total` 在用量跨過門檻、或 WAL 寫入因磁碟全滿失敗時加一，它增加代表 ingester 已經開始拒收寫入；它不計算每一次被拒收的寫入。`loki_ingester_chunks_flush_failures_total` 增加代表 chunk 寫不到磁碟。

同一顆磁碟上用 node_exporter 設剩餘比例告警時，門檻要換成 Loki 的口徑。主機層的這種告警見 [4.26 單機容器服務的流量與資源監控](/backend/04-observability/host-traffic-resource-monitoring/#磁碟docker-資料的映像檔與主機本機的磁碟) 的〈磁碟：Docker 資料的映像檔與主機本機的磁碟〉，那裡的範例門檻是剩餘 10%。Loki 算用量時用的是檔案系統的空閒區塊（`statfs` 的 `f_bfree`），node_exporter 的剩餘量與 `df` 用的是一般程序可用的區塊（`f_bavail`）。兩者在 xfs、tmpfs 這類沒有保留區塊的檔案系統上相同，剩餘 10% 正好是 Loki 開始拒收的用量；ext4 預設保留 5% 的區塊給 root，剩餘 10% 對到的 Loki 用量約 85%，Loki 開始拒收時 `df` 顯示的用量約 95%。同一顆磁碟上有 Loki 時，node_exporter 的門檻依這個口徑換算，再照上面的算式留出幅度；告警與可用天數的「容量」以 `loki_ingester_wal_disk_usage_percent` 的口徑為準。

## 降低 log 磁碟用量的手段、帶進的成本與選擇的條件

降低 log 磁碟用量的手段分屬〈保留期限與磁碟大小：兩個分開決定的量〉列的三類，各自降低不同的面向，也各自帶進不同的成本。縮短保留期限這一類：

- **全部服務一起縮短保留期限**：磁碟用量跟天數成正比，改一個值就降得下來。帶進的成本落在出事的時點：比新的保留期限更晚發現的異常，查證時讀不到成因那段時間的 log，這是可見性成本（出事時看不到成因）在事後才付。改完之後要過了騰出空間的時間，磁碟才降下來。
- **依服務分開保留**：只替需要回頭查得久的服務留長的期限，其餘服務的期限縮短。帶進的成本是設定裡多了一份要隨服務增減維護的清單；新服務沒有加進清單時，Loki 對它套用 `retention_period`，不會報錯。服務改名、label 的值跟著改時也一樣，原本的 selector 比對不到，那個服務改用 `retention_period`，到第一次要回頭查超過 `retention_period` 的事件時才發現 log 已經刪了。依等級分開時另外帶進 stream 數增加的成本。

減少每天寫出的量這一類：

- **在收集端少收**：在收集 log 的程式（例如 Alloy）送出之前丟掉健康檢查、debug 這類查證時用不到的行，或拿掉每一行裡用不到的欄位，收下的量、磁碟用量與每秒寫入量一起降低，離 `ingestion_rate_mb` 的上限也更遠。帶進的成本是丟掉的行與欄位從來沒有進到 Loki，之後發現需要時找不回來，這同樣是出事時才付的可見性成本；丟哪些要逐類決定，決定的依據是那類 log 在過去的查證裡有沒有被讀過，從過去的事件檢討紀錄引用過哪些 log 查得到。受法規保留要求的 log 先排除，判斷哪些受約束見 [4.12 Audit Log 邊界與 PII 治理](/backend/04-observability/audit-log-governance/)。volume API（〈儲存用量的量法〉）列出的各服務用量，是決定先看哪個服務的依據。少收從收下的那一刻起生效，不騰出已經佔用的空間，它在磁碟將滿時的效果見〈WAL 所在檔案系統的告警門檻：拒收之前留出處理時間〉。
- **換 chunk 的壓縮方式**：`ingester.chunk_encoding` 在 Loki 3.7 的原始碼裡除了預設的 gzip，還支援 none、lz4（四種區塊大小）、snappy、flate 與 zstd，不丟任何一行。設定參考頁沒有說明 gzip 這個預設值服務的情境。帶進的成本是 ingester 壓縮與查詢時解壓縮的 CPU 用量跟著改變，壓縮倍數也跟著改變；兩者往哪個方向變，要照〈儲存用量的量法〉在自己的 log 上重量。

加大或換掉儲存這一類：

- **換更大的磁碟或搬走其他寫入者**：Loki 的設定不動，帶進的成本是磁碟的費用，或另一顆磁碟的維運。
- **改放物件儲存**：chunk 存到 S3 相容的物件儲存，本機磁碟只留 WAL、索引的本機副本與 compactor 的工作目錄，保留期限不再受本機磁碟限制。帶進的成本是多一個要付費或要維運的服務；物件儲存自己的生命週期規則要設得比保留期限加最長刪除延遲更晚到期，保留期限頁寫明生命週期規則要晚於保留期限加刪除等待，否則物件儲存先刪了索引還指得到的 chunk，查詢會失敗。
- **改用託管的 log 服務**：磁碟這一項不再由自己承擔，換成依收下的量與保留天數計費的帳單，資源成本換成財務成本；磁碟將滿而拒收寫入這種失效方式也一起交給供應商。

磁碟放不下要回頭查的天數時，選擇依序看哪些服務需要長的期限、缺口有多大、查證用不到的 log 佔多少。保留期限的下限（〈從要回頭查多久推算保留期限與磁碟大小〉）是拿全部服務裡發現延遲最長的管道算的；縮到它以下時的後果寫在同一節，那個管道發現的異常每發生一次就付一次。

各服務的發現管道不同時，下限要依服務各算一次。依服務分開保留不改變每天寫出的量，改變的是要放的 chunk 總量：用 volume API 的各服務用量，把每個服務每天寫出的 chunk 乘上它自己的保留天數再相加，加上最長刪除延遲期間多佔的量，拿這個總量去比「容量 × 告警門檻 − WAL 上限 − 其他寫入者」。需要長期限的服務只佔每天寫出量的一小部分時，分開保留之後的總量可能就放得下，不必加磁碟，也不讓任何一個服務低於它自己的下限。

依服務分開之後仍然放不下時，缺口換算成比例是（要放的 chunk 總量 − 放得下的量）÷ 要放的 chunk 總量，也就是每天寫出的量要少掉的比例；保留期限只有一個時，這個比例等於（要回頭查的天數 − 可用的天數）÷ 要回頭查的天數。少收能省下的比例是健康檢查與 debug 這兩類查證時用不到的 log、加上拿掉欄位能省下的量，佔每天收下的量的比例。這個比例大於缺口時，少收補得上缺口，保留期限不必動，代價只落在被丟掉的那些 log 上。這個比例小於缺口時，少收補不滿；同一類的換壓縮方式先在自己的 log 上量出新的壓縮倍數，倍數提高的比例補得上剩下的缺口時，不必動儲存；兩者加起來仍補不滿時，剩下的是加大或換掉儲存那一類，或接受保留期限低於下限的後果。這兩類 log 的佔比用〈儲存用量的量法〉的 `bytes_over_time` 量，量到的是未壓縮的位元組。下面這一點是從壓縮的機制推論：健康檢查這類重複性高的行壓縮倍數比平均高，這些行佔磁碟的比例比佔收下的量的比例小，所以用未壓縮的佔比去比缺口，會高估少收能騰出的空間，佔比只比缺口大一點時，少收不一定補得上。

對照[技術的成本面向與降低手段](/devops/cost-dimensions/cost-dimensions-framework/)列的成本面向，自架 Loki 的 log 保留在每個面向的情形如下，各格依時點分開寫，機制在本篇展開過的，格內寫出段名：

| 面向         | 在自架 Loki 的 log 保留上                                                                                                                                                                                                                                                                                          |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 知識         | 導入時：保留要改 compactor 與 limits_config 兩段，只改一段不會報錯；確認刪除時：刪除的單位是整個 chunk、刪除有延遲、查詢端有快取（〈從過期到釋放磁碟的延遲（最長刪除延遲）與刪除之後查詢端的快取〉）                                                                                                               |
| 重複與遺忘   | 日常運作時：負責主機的人要定期確認保留還在執行（〈確認保留有在執行〉）；每加一個服務，判斷它是否要加進 `retention_stream`                                                                                                                                                                                          |
| 可見性       | 日常運作時：各服務佔多少從 volume API 與收下的量的指標看得出來；設定沒生效時 log 與查詢結果看不出來，要讀的訊號見〈確認保留有在執行〉；出事時：比保留期限更晚發現的異常、在收集端丟掉的行，都查不到                                                                                                                |
| 等待         | 日常運作時不出現；磁碟將滿才開啟或縮短保留時出現：磁碟空間在騰出空間的時間（預設約 2 小時 15 分，〈從過期到釋放磁碟的延遲（最長刪除延遲）與刪除之後查詢端的快取〉）之後才釋放，這段時間 ingester 持續拒收寫入（〈WAL 所在檔案系統的告警門檻：拒收之前留出處理時間〉）                                              |
| 資源         | Loki 開始收 log 到收滿保留天數：磁碟每天多一天份的 chunk；收滿之後：大致持平；WAL 另佔一份，上限見〈儲存用量的量法〉；Loki 行程的記憶體隨 stream 數增加（ingester 替每條 stream 開著 chunk，〈依 stream 分開保留期限〉）                                                                                           |
| 財務         | 本機磁碟時，磁碟的費用含在主機的費用裡；改放物件儲存或託管之後變成依量計費                                                                                                                                                                                                                                         |
| 協作         | 單人維護時不出現；多個團隊共用一個 Loki 時，誰的服務留多久要協調，保留的成本歸到資料保留政策的 owner，見 [4.15 Cost Attribution / Chargeback](/backend/04-observability/cost-attribution/#按-cost-driver-type) 的〈按 cost driver type〉                                                                           |
| 故障面與責任 | 導入時：要發現 `retention_period` 預設 `0s` 不刪（〈Loki 的預設保留〉）、Docker 的 json-file 預設不輪替（〈一行 log 在主機上的兩份〉）這兩個預設值；日常運作時：磁碟用到 90% 時所有服務的 log 一起送不進來，而 Loki 的保留騰不出其他寫入者佔的空間（〈磁碟將滿時的寫入限制〉）；告警與磁碟的規劃由負責主機的人承擔 |

框架列的降低手段對到這幾個面向：知識可以交給 AI 產生設定，前提是交給 AI 的人看得懂兩段設定各管什麼，只改一段不會報錯正是產生的設定容易錯的地方；重複與遺忘、可見性對到腳本與告警（保留時間戳的告警）；財務對到計費方式（託管）。本篇的三類手段降低的是資源；其中縮短保留期限另外帶進等待（等待那一格）。協作與故障面沒有對到框架列的降低手段：協作靠 4.15 的成本歸屬，故障面靠本篇的告警門檻（〈WAL 所在檔案系統的告警門檻：拒收之前留出處理時間〉）。

## 延伸閱讀：儲存的位置、要回頭查的期間、stream 的切法、磁碟的共用與規模

本篇的推算依賴下面這幾件事，換掉其中一件，結論跟著改：

- **儲存的位置**：本篇是本機檔案系統，`/loki` 掛在持久的 volume 上。需要對 log 的內容做全文檢索、改用 Elasticsearch 時，保留由 ILM 管理：依大小與年齡切出新的索引（這裡的索引是 Elasticsearch 存放文件的 index，不是本篇 Loki 的每日索引表），依年齡切換階段與刪除，見 [Index Lifecycle Management 與 Log Pipeline](/backend/04-observability/vendors/elastic-stack/ilm-log-pipeline/)。
- **要回頭查的期間**：本篇是營運排查。要依法規保留的稽核紀錄，保留期間、不可竄改與存取控制的要求見 [4.12 Audit Log 邊界與 PII 治理](/backend/04-observability/audit-log-governance/)；不同訊號用不同期限的原則見 [4.7 Cardinality 治理與成本邊界](/backend/04-observability/cardinality-cost-governance/#tier-邊界依訊號類型差異化) 的〈Tier 邊界依訊號類型差異化〉。
- **stream 的切法**：本篇的 stream 依服務切。label 加得更細時 stream 數怎麼增加、ingester 的限制在哪裡，見 [Grafana Loki 設計與操作限制](/backend/04-observability/vendors/grafana-stack/loki-design-operational-limits/#label-cardinality-爆炸) 的〈Label cardinality 爆炸〉與〈Chunk target size 與 ingestion rate 的關係〉。
- **磁碟的共用**：本篇的 Loki 跟其他服務共用一顆磁碟。把 Loki 的資料整個放進獨立的 volume，就解掉其他寫入者讓 Loki 拒收的耦合，代價是容量固定，單機可能要多一顆磁碟。同一顆磁碟上 Docker 的 json-file、journald 與資料庫各自的清理機制，見 [長期上線主機的維護項目：會累積的資料、定期讀的 log、對外入口的盤點、安全更新、會到期的設定與檢查間隔的推算](/devops/operations/09-host-lifecycle/long-running-host-maintenance/#會累積的資料寫入者清理機制與磁碟寫滿的後果) 的〈會累積的資料：寫入者、清理機制與磁碟寫滿的後果〉；同一顆磁碟上的 Prometheus 依保留期與寫入速率估算的磁碟用量，見 [Prometheus 容量規劃與故障模式](/backend/04-observability/vendors/prometheus/capacity-failure-modes/#disk由-retention-期與-ingestion-rate-決定) 的〈Disk：由 retention 期與 ingestion rate 決定〉；磁碟剩餘空間的告警見 [4.26 單機容器服務的流量與資源監控](/backend/04-observability/host-traffic-resource-monitoring/#磁碟docker-資料的映像檔與主機本機的磁碟) 的〈磁碟：Docker 資料的映像檔與主機本機的磁碟〉。
- **規模**：本篇是單一執行檔。Loki 文件的 [deployment modes](https://grafana.com/docs/loki/latest/get-started/deployment-modes/) 頁寫單一執行檔適用每天約 20 GB 以內的量，超過時部署形態與它的保留設定照那一頁另外選。

成本面向的完整框架，以及其他技術在各面向上的專篇，見 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/)。
