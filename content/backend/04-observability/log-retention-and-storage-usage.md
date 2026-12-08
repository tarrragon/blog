---
title: "4.30 log 平台的保留期限與儲存用量：Loki 的預設保留、依時間刪除的設定、依 stream 分開的保留期限、磁碟用量的推算與磁碟將滿時的寫入限制"
date: 2026-12-08
description: "單台主機自架 Loki 時，log 佔用的磁碟怎麼隨時間累積與設上限：同一行 log 在 Docker 與 Loki 各一份的清理機制、Loki 預設的保留期限、依時間刪除要開的 compactor 設定、從標記到釋放磁碟的延遲與查詢端的快取、開啟之前已經收下的 log、收下的量與壓縮倍數的量法、從要回頭查多久推算保留期限與磁碟大小、依服務或依 log 等級分開保留期限與 stream 數的代價、WAL 在磁碟用量超過門檻時拒收寫入的行為與告警，以及縮短保留期限、在收集端少收與改放物件儲存各自降低與帶進的成本；以 Loki 3.7 實測"
draft: true
weight: 30
tags: ["backend", "observability", "loki", "logs", "retention", "cost"]
---

這篇整理在一台主機上自架 Grafana Loki 收集服務的 log 時，log 佔用的磁碟怎麼隨時間累積、怎麼設上限：同一行 log 在主機上的 Docker 那一份與 Loki 那一份各由什麼機制清理；Loki 預設的保留期限；依時間刪除要開的 compactor 設定、從標記過期到釋放磁碟之間的延遲、刪除之後查詢端仍查得到的情形，以及開啟刪除之前已經收下的 log 會不會被刪；每天收下多少、壓縮之後落到磁碟多少的量法，以及從「出事時要回頭查多久」推算保留期限與磁碟大小；依服務或依 log 等級分開保留期限的設定與它對 stream 數的影響；WAL 在磁碟用量超過門檻時拒收寫入的行為與要接的告警；最後是縮短保留期限、在收集端少收與改放物件儲存各自降低與帶進的成本。Loki 的 label 設計與查詢寫法在 [Grafana Loki 設計與操作限制](/backend/04-observability/vendors/grafana-stack/loki-design-operational-limits/)；改用 Elasticsearch 時保留期限由 ILM 管理，見 [Index Lifecycle Management 與 Log Pipeline](/backend/04-observability/vendors/elastic-stack/ilm-log-pipeline/)；稽核 log 依法規要保留的期間見 [4.12 Audit Log 邊界與 PII 治理](/backend/04-observability/audit-log-governance/)；主機上 Docker 那一份 log 的輪替設定見 [長期上線主機的維護項目：會累積的資料、定期讀的 log、對外入口的盤點、安全更新、會到期的設定與檢查間隔的推算](/devops/operations/09-host-lifecycle/long-running-host-maintenance/)。

文中的實測在 macOS 的 OrbStack（Docker 29.8.2）上進行，Loki 是 3.7.11，以單一執行檔的形態執行（`grafana/loki` 映像檔，所有元件跑在同一個行程裡），資料存在本機的檔案系統；為了造出容量固定的磁碟，資料目錄掛載在容器的 tmpfs 上。測試資料是一支腳本產生的 JSON access log：三個服務（checkout、catalog、auth）、每行約 214 bytes、每行帶一個 32 字元的隨機 trace id，經由 Loki 的 push API 送進去。每一次實驗送兩批，各 20 萬行、涵蓋兩小時，一批的時間戳在五天前，另一批在一天前。為了在幾分鐘內看到刪除，實驗把 compactor 的執行間隔設成 1 分鐘、刪除前的等待設成 2 分鐘；正文寫到這兩個值時另外寫出預設值。

## 一行 log 在主機上的兩份：Docker 的 json-file 與 Loki 的 chunk

在以 Docker 跑服務的主機上接上 Loki 之後，同一行 log 在磁碟上有兩份。Docker 的 daemon（dockerd）把每個容器的標準輸出寫進那個容器的 json-file，`docker logs` 讀的是這一份；收集 log 的程式（例如 Grafana Alloy）經由 Docker 的 API 或直接讀檔案取得同一份內容，再送給 Loki，Loki 收下之後壓縮存成自己的檔案。兩份的清理機制互不相干：json-file 依大小輪替（`/etc/docker/daemon.json` 的 `log-opts` 裡的 `max-size` 與 `max-file`，Docker 預設不輪替），Loki 那一份依時間刪除。所以兩份的上限分開算：json-file 的上限是 `max-size` 乘 `max-file` 再乘容器數，跟時間無關；Loki 那一份的上限是每天收下的量乘保留的天數，沒有設保留期限時沒有上限。

這份隨時間累積的磁碟用量，在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的分法裡屬於資源成本的變動部分：它跟工作量與時間一起增加，不設上限與清理時一直長到磁碟用滿。設上限時要分開兩個量。保留期限是出事時要回頭查多久的決定，取決於異常在發生之後多久被發現、查一次要往前讀多遠；磁碟大小只決定以每天收下的量能存幾天。兩者對不上時能調整的有三樣：加大儲存空間（換更大的磁碟，或把 chunk 改放到 S3 相容的 Object Storage 這類物件儲存）、在收集端少收、縮短保留期限，各自的代價寫在〈降低 log 磁碟用量的手段與帶進的成本〉。

## Loki 的預設保留：retention_period 的預設值與 compactor 的預設行為

Loki 刪除 log 的單位由它存 log 的方式決定，下面用到的幾個名詞先在這裡界定。**stream** 是 label 的值完全相同的一組 log，例如 `{service="auth"}` 的全部 log 是一條 stream。**chunk** 是一條 stream 在一段時間內的 log 壓縮之後寫成的一個檔案；一行 log 先收在 ingester（接收寫入的元件）的記憶體裡，chunk 寫滿、閒置太久或存在太久時才寫到磁碟。**索引**（index）記錄每一條 stream 在哪段時間有哪些 chunk，每天一張表。**compactor** 定期把同一天的索引合併成一份，開啟保留之後也由它找出過期的 chunk 並刪除。**WAL**（Write-Ahead Log，預寫日誌）是 ingester 收下、但還沒寫成 chunk 的資料的副本，行程重啟時用它補回記憶體裡的內容。

Loki 3.7 的預設不刪任何 log。`limits_config` 的 `retention_period` 預設是 `0s`，Loki 文件的[設定參考頁](https://grafana.com/docs/loki/latest/configure/)寫明 0 代表停用保留（"As of version 2.8.0, a zero value of 0 or 0s disables retention."）；同一份文件的[保留期限頁](https://grafana.com/docs/loki/latest/operations/storage/retention/)寫的是 compactor 的 `retention_enabled` 預設沒有開，"so the logs sent to Loki live forever"。`grafana/loki` 映像檔附的設定檔 `/etc/loki/local-config.yaml` 沒有 `compactor` 段，也沒有 `limits_config` 段，兩個值都是預設值。用這份設定送進五天前與一天前各 20 萬行，compactor 在啟動之後 10 分鐘（`compaction_interval` 的預設值）跑了第一次，log 裡記下逐一合併五張每日索引表，而兩批 log 都還查得到；compactor 的指標 `loki_compactor_apply_retention_last_successful_run_timestamp_seconds` 是 0，代表保留從來沒有執行過。

這個預設值服務的情境，Loki 文件的保留期限頁與設定參考頁都沒有說明。從機制推得的效果是：在有人決定保留多久之前，收下的 log 不會因為過期而消失，任何時間範圍都查得到；這個效果對應的情境是儲存空間遠大於收下的量，或刪除交給 Loki 以外的機制處理（例如物件儲存自己的生命週期規則）。這是推論。主機的磁碟比累積下來的 log 小、刪除也沒有交給別的機制時，這兩個條件都不成立，保留期限要在導入時就決定。

## 依時間刪除：compactor 的 retention_enabled 與 limits_config 的 retention_period

依時間刪除要改兩段設定：`limits_config` 寫要保留多久，`compactor` 寫由它執行刪除。只寫前一段時刪除不會發生。單一執行檔、本機檔案系統的寫法如下，`retention_period` 的值依要回頭查多久決定，這裡的 `168h`（7 天）是佔位的例子：

```yaml
compactor:
  working_directory: /loki/compactor # 記錄待刪 chunk 的標記檔放在這裡
  retention_enabled: true # 預設 false：只合併索引、不刪資料
  delete_request_store: filesystem # 開啟保留時必填；本機檔案系統填 filesystem
  # compaction_interval: 10m          # 預設值；合併索引的間隔，保留每 15 分鐘執行一次
  # retention_delete_delay: 2h        # 預設值；標記過期之後等多久才刪 chunk

limits_config:
  retention_period: 168h # 預設 0s：不刪
```

每個設定控制的事、預設值與它服務的情境，以及這裡的取值：

| 設定                               | 控制什麼                                 | 預設值與它服務的情境                                                                                                                                 | 這裡的值與理由                                                     |
| ---------------------------------- | ---------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| `compactor.retention_enabled`      | compactor 是否找出過期的 chunk 並刪除    | `false`；保留期限頁寫明沒開時 compactor 只合併索引（"Without this, the Compactor will only compact tables."），服務的情境見〈Loki 的預設保留〉的推論 | `true`：要刪除就要開                                               |
| `compactor.delete_request_store`   | 刪除請求存在哪一種儲存                   | 空字串；保留期限頁寫明開啟保留時必填（"This is required when retention is enabled."），文件沒有說明空字串服務的情境                                  | `filesystem`：資料放在本機檔案系統                                 |
| `compactor.working_directory`      | 標記檔與暫時的索引表放在哪個目錄         | 映像檔的 `common.path_prefix` 是 `/loki`，所以是 `/loki/compactor`；保留期限頁要求標記檔放在持久的磁碟上，compactor 重啟之後才繼續處理待刪的 chunk   | 放在跟其他資料同一個持久的目錄底下                                 |
| `compactor.compaction_interval`    | 合併索引的間隔，保留的執行間隔預設跟著它 | `10m`；保留期限頁寫的是預設值下保留每 15 分鐘執行一次，文件沒有說明 10 分鐘服務的情境                                                                | 維持預設；實驗改成 `1m` 只為了在幾分鐘內看到結果                   |
| `compactor.retention_delete_delay` | 標記過期之後等多久才刪 chunk 檔          | `2h`；保留期限頁寫的理由是讓 index gateway（替查詢端提供索引副本的元件）有時間更新手上的索引，以及設定寫錯時留一段可以取消刪除的時間                 | 維持預設；實驗改成 `2m` 只為了在幾分鐘內看到結果                   |
| `limits_config.retention_period`   | 所有 stream 共用的保留期限               | `0s`，代表不刪，服務的情境見〈Loki 的預設保留〉                                                                                                      | 依要回頭查多久決定，推算見〈從要回頭查多久推算保留期限與磁碟大小〉 |

只寫 `retention_period` 而沒開 `retention_enabled` 時，Loki 照常啟動，log 裡沒有任何一行提到保留。實測把 `retention_period` 設成 48 小時、compactor 每分鐘執行一次，11 分鐘之後五天前的 20 萬行仍然全部查得到，五張每日索引表都在，`loki_compactor_apply_retention_last_successful_run_timestamp_seconds` 仍然是 0。設定寫了、而保留沒有執行，從 log 與查詢結果都看不出來；開了保留的實驗裡，這個指標在保留執行過之後是那一次執行的時間戳，所以 Loki 啟動超過一個保留的執行間隔之後，它仍然是 0、或它的值離現在超過執行間隔很多時，代表保留沒有在跑。

兩段都寫上之後，實測的時間線如下（保留 48 小時，compactor 每分鐘、刪除等待 2 分鐘）：Loki 在 23:10:58 啟動，兩批 log 在 23:12 送完並寫成 chunk；23:16:58 ingester 把這段時間的索引上傳成兩張每日索引表（五天前與一天前各一張）；23:17:03 compactor 合併這兩張表，23:18:03 保留第一次執行，把五天前那張表裡的 20 個 chunk 標記為過期；等待時間過了之後 chunk 檔被刪除，23:23:55 量到的 chunk 目錄從 17,556 KB 降到 8,760 KB，五天前的 20 個 chunk（8,972,086 bytes）全部刪除，一天前的 14 個 chunk 留著。另一次實驗（依服務分開保留那一次）的索引在啟動之後約 9 分鐘才上傳，所以從送進資料到保留第一次處理到這批資料，中間要多等一段索引上傳的時間。

### 從標記到釋放磁碟的延遲與刪除之後查詢端的快取

保留執行時刪掉的是索引裡的紀錄，chunk 檔要等 `retention_delete_delay` 過了才由另一個背景程序刪除，所以磁碟空間在標記之後才釋放，預設要再等 2 小時。標記以整個 chunk 為單位，依據是 chunk 裡最新一行的時間：chunk 裡最新的一行還在保留期限內，整個 chunk 都留著，連同裡面比保留期限還舊的行。實驗裡有一次把五天前與一天前兩批 log 接連送進同一條 stream，ingester 把兩批寫進同一批 chunk，那幾個 chunk 的時間範圍從 118 小時前跨到 23 小時前；在保留 48 小時的設定下，這幾個 chunk 整個留著，裡面五天前的行因此沒有刪。即時送進來的 log，一個 chunk 涵蓋的時間短得多：ingester 的 `max_chunk_age`（預設 2 小時）限制一個 chunk 在記憶體裡最多累積多久，時間到了就寫出去、開新的 chunk。把幾段延遲加起來，一行 log 最晚在保留期限之後約 4 小時 15 分才從磁碟上消失：chunk 最多再晚 2 小時才整個過期、保留每 15 分鐘才執行一次、標記之後再等 2 小時。

刪除之後再查同一段時間，查詢回傳什麼取決於查詢端的快取。實驗裡 chunk 檔已經從磁碟上刪掉，查五天前那兩小時仍然回傳 20 萬行；重啟 Loki 之後再查，回傳 0 行。磁碟上已經沒有那些檔案、而重啟就查不到，代表重啟前回傳的是行程記憶體裡的副本：Loki 3.7 的預設設定開著 chunk 的嵌入式快取（`chunk_store_config.chunk_cache_config.embedded_cache`，上限 100 MB、項目保留 1 小時），查詢端下載的索引副本也每 5 分鐘才重新同步一次（`storage_config.tsdb_shipper.resync_interval` 的預設值）。所以 chunk 目錄的大小與 compactor 的兩個指標才反映刪除有沒有發生：`loki_boltdb_shipper_retention_marker_count_total` 是標記為過期的 chunk 數，`loki_boltdb_shipper_retention_sweeper_chunk_deleted_duration_seconds_count{status="success"}` 是實際刪除的 chunk 數。開啟保留之後馬上用查詢確認，看到的可能是快取裡的副本。

### 開啟保留之前已經收下的 log

開啟保留之前已經收下的 log 會不會被刪，決定了磁碟快滿時才回頭開啟保留能不能騰出空間。實測先用映像檔的預設設定收下五天前與一天前兩批 log，等索引上傳之後，換成保留 48 小時的設定、以同一個資料目錄重新啟動：重新啟動之後約 1 分鐘保留第一次執行，標記五天前的 chunk，8 分鐘之後 chunk 目錄從 17,552 KB 降到 8,756 KB，五天前那一批查不到了，一天前那一批還在。保留期限頁有一句寫保留期限的變更不追溯已經收下的 log（"Changes to your retention period are not retroactive, that is, they are not applied to logs that have already been ingested."），而在 3.7.11 的單一執行檔與本機檔案系統上，開啟之前收下的 log 照新的期限刪除了。各元件分開部署、chunk 放在物件儲存時，開啟之前收下的 log 刪不刪，以開啟之後 compactor 的標記數有沒有增加、chunk 的用量有沒有下降為準。釋放的空間同樣要等刪除等待過了才出現，所以磁碟已經寫到 90% 時開啟保留，預設設定下要再等 2 小時以上才騰出空間。

## 儲存用量的量法：收下的量、壓縮倍數、索引與 WAL

磁碟用量由收下的量與壓縮倍數決定，兩個都要在自己的服務上量，因為壓縮倍數取決於 log 的內容。收下的量用 Loki 自己的指標算：`loki_distributor_bytes_received_total` 是送進來的 log 行的位元組數（未壓縮），它也算進被拒收的批次；被拒收的部分記在 `loki_discarded_bytes_total`，依 `reason` 分開。實驗的推送速度超過 Loki 預設的每秒 4 MB 上限（`limits_config.ingestion_rate_mb`），其中 56 批各 2,000 行收到 HTTP 429（`ingestion rate limit exceeded for user fake (limit: 4194304 bytes/sec)`），腳本等 0.25 秒再重送：`loki_distributor_bytes_received_total` 是 109,477,633，`loki_discarded_bytes_total{reason="rate_limited"}` 是 23,945,842，相減的 85,531,791 正好是兩批 log 行的位元組數。所以每天實際收下的量，是 `loki_distributor_bytes_received_total` 在一天裡的增量減去 `loki_discarded_bytes_total` 在同一天的增量；只看收到的那一個指標，被拒收而重送的部分會算兩次。

依服務分開看收下的量，用 Loki 的 volume API：`/loki/api/v1/index/volume` 以 LogQL 的 stream selector 與時間範圍為參數，依 label 回傳那段時間的位元組數（`limits_config.volume_enabled` 預設開著）。實驗資料五天前那一批，catalog 約 14.9 MB、auth 約 14.4 MB、checkout 約 11.4 MB；這組數字由索引裡的統計算出，三個服務的行數接近（各約 6.7 萬行），數字之間的差距要當成近似值讀。要決定少收哪一個服務的 log 時，這個 API 列得出哪個服務佔得最多。

壓縮之後的量看 chunk 目錄的大小，或 `loki_ingester_chunk_stored_bytes_total`（ingester 寫出的 chunk 的位元組數）。實驗的 85,531,791 bytes 寫成 17,907,089 bytes 的 chunk，約 4.8 倍；這組測試資料每行有一個 32 字元的隨機 trace id，隨機的部分幾乎無法壓縮，內容重複性更高的 log 倍數會更高。這個倍數用 chunk 的預設壓縮方式（`ingester.chunk_encoding`，Loki 3.7 預設 gzip）量得，換一台主機或另一種 log 格式要重量：拿同一段時間收下的量除以那段時間寫出的 chunk 位元組數。

索引的大小隨 stream 數與 chunk 數增加。實驗只有 6 條 stream，索引目錄是 8 到 12 KB，compactor 的工作目錄 40 KB，跟 chunk 比可以忽略。

WAL 的大小隨還沒寫成 chunk 的資料量變動。兩批共 85.5 MB 送完、強制寫出 chunk 之後，WAL 目錄是 94,816 KB，比收下的 log 還大，因為它存的是未壓縮的資料加上紀錄的格式；10 分鐘之後再量，目錄回到 0：ingester 每寫一次 WAL 的檢查點（預設每 5 分鐘一次），就清掉已經寫成 chunk 的部分。持續寫入時，WAL 存的是還沒寫成 chunk 的資料，一條 stream 的資料最長在記憶體裡停留 `max_chunk_age`（預設 2 小時），所以 WAL 的上限大約是最近兩小時收下的未壓縮量；這是從設定推得的上限，持續寫入時的實際大小以 WAL 目錄量到的為準。

## 從要回頭查多久推算保留期限與磁碟大小

保留期限從出事時要讀多久以前的 log 推算。要讀的範圍由兩段時間組成：異常發生到被發現之間的時間，以及從發現往前追查成因要讀的時間。異常由告警發現時第一段以分鐘計；由每週營運會議讀趨勢發現（[4.29 值班的例行檢查](/backend/04-observability/on-call-routine-checks/)）時第一段可能是一週；由使用者回報、客服轉給工程查證時（[8.24 客服回報的處理](/backend/08-incident-response/support-escalation-and-engineering-reply/)），第一段取決於使用者多久之後才回報。保留期限短於這兩段相加時，晚發現的那一類異常到了要查的時候，成因那段時間的 log 已經刪了，查證只剩指標與使用者的描述。依法規要保留的稽核紀錄另外算，保留期間與存放方式見 [4.12 Audit Log 邊界與 PII 治理](/backend/04-observability/audit-log-governance/)，不放在這份依時間刪除的 log 裡。

磁碟大小從保留期限往回算，各項的量法在〈儲存用量的量法〉：

- **chunk**：每天收下的量 ÷ 壓縮倍數 × 保留的天數，再加上刪除的延遲（約 4 小時 15 分，見〈從標記到釋放磁碟的延遲與刪除之後查詢端的快取〉）。以本篇的 4.8 倍為例，每天收下 1 GB 時每天寫出約 210 MB，保留 30 天約 6.3 GB。
- **WAL**：寫入高峰時約為最近兩小時收下的未壓縮量。
- **索引與 compactor 的工作目錄**：stream 數少時可以忽略。
- **同一個檔案系統上的其他寫入者**：Docker 的 json-file、Prometheus 的資料、資料庫。〈磁碟將滿時的寫入限制〉那一節的 WAL 門檻量的是整個檔案系統的用量，不只 Loki 自己的目錄。

這幾項相加之後，總量要落在檔案系統容量的 90% 以下（WAL 的門檻），而且留出告警響起之後處理的時間。磁碟已經固定時反過來算：可用的天數約等於（容量的 90% − WAL 高峰 − 其他寫入者）÷ 每天寫出的 chunk 量，再扣掉刪除延遲（約 4 小時 15 分）期間多佔的量；算出來比要回頭查的天數短時，就要調整〈一行 log 在主機上的兩份〉列的三樣：儲存空間、收集端收下的量或保留期限。

## 依 stream 分開保留期限：retention_stream

同一台主機上不同服務要回頭查的天數不同時，可以用 `limits_config.retention_stream` 替符合條件的 stream 設另一個保留期限，其餘的 stream 用 `retention_period`。每一條規則有三個欄位：`selector` 選 stream，`priority` 決定多條規則同時符合時用哪一條，`period` 是保留期限。保留期限頁寫明 `selector` 只能寫 label 的比對（"You can only use label matchers in the `selector` field"），不能用 log 的內容或其他 LogQL 運算式；每條規則的 `period` 至少 24 小時；多條規則符合時取 `priority` 較大的那條，`priority` 相同時取較短的期限。

依服務分開保留時用的是已經存在的 label，stream 數不變。實測把 auth 設成 144 小時、其他服務維持 48 小時：

```yaml
limits_config:
  retention_period: 48h
  retention_stream:
    - selector: '{service="auth"}'
      priority: 1
      period: 144h
```

保留執行完、重啟 Loki 清掉快取之後，五天前那一批只剩 auth 的 66,791 行（7 個 chunk，2,872,074 bytes），checkout 與 catalog 那天的 log 都刪了，一天前的三個服務都還在。

依 log 等級分開保留（error 留久一點、info 與 warn 照預設）是這個做法的變體，前提是等級要做成 stream 的 label：`selector` 只比對 label，而等級原本寫在 log 的內容裡（JSON 的 `level` 欄位），要由收集端從內容取出來、設成 label 再送給 Loki。代價是 stream 數變多，每個服務的 stream 從一條變成每個等級一條。實測同一份資料加上 `level` label 之後，每一批的 stream 從 3 條變成 9 條；chunk 的總位元組數差不多（17,308 KB 與 17,556 KB），而 chunk 檔變多（五天前那一批從 20 個變成 33 個，一天前從 14 個變成 20 個），因為 ingester 替量少的 error 與 warn stream 各自寫出小的 chunk。保留 error 144 小時、其餘 48 小時之後，五天前那一批只剩 error 的 6,018 行，留在 5 個共 283,618 bytes 的 chunk 裡。stream 數再往上增加時，ingester 記憶體裡同時開著的 chunk 也跟著增加，label 的取值範圍怎麼控制見 [Grafana Loki 設計與操作限制](/backend/04-observability/vendors/grafana-stack/loki-design-operational-limits/) 的 label 設計，不同訊號用不同保留期限的整體規劃見 [4.7 Cardinality 治理與成本邊界](/backend/04-observability/cardinality-cost-governance/) 的保留階梯。

## 磁碟將滿時的寫入限制：WAL 的 disk_full_threshold

Loki 刪除舊資料只依時間：保留期限頁寫的刪除條件都是保留期限，沒有依磁碟用量刪除的設定，這一點跟 Prometheus 不同（Prometheus 的 `--storage.tsdb.retention.size` 在資料超過指定大小時先刪最舊的資料，見 Prometheus 文件的 [Storage](https://prometheus.io/docs/prometheus/latest/storage/)）。磁碟將滿時 Loki 有的是另一種保護：ingester 的 `wal.disk_full_threshold`（命令列旗標 `-ingester.wal-disk-full-threshold`），預設 `0.9`。設定參考頁的說明是 "Threshold for disk usage (0.0 to 1.0) at which the WAL will throttle incoming writes. Set to 0 to disable throttling."；同一份文件的 [WAL 操作頁](https://grafana.com/docs/loki/latest/operations/storage/wal/)寫出它服務的情境：WAL 所在的磁碟用到 90% 時，ingester 拒收新的寫入，"instead of accepting data it cannot persist"，也就是不收寫不進 WAL、重啟之後會遺失的資料。同一頁寫明這項檢查每 10 秒執行一次，量的是 WAL 目錄所在的整個檔案系統，不只 WAL 檔的大小；用量降回門檻以下時自動恢復寫入；Windows 上沒有這項限制。

實測用一個 96 MB 的 tmpfs 當 Loki 的資料目錄，在 Loki 執行中寫一個佔位檔把用量推到 94%，再每秒送 2,000 行：

- **超過門檻到下一次檢查之間**：寫入照樣成功，用量繼續漲到 97%。
- **檢查發現超過門檻之後**：Loki 記下 `disk usage exceeded threshold, throttling writes`（`usage_percent=96.59%`），之後每一次推送都回 HTTP 500，回應的訊息是 `rpc error: code = Unknown desc = Ingester is shutting down`。這段時間 ingester 仍在執行：`/ready` 回 200，查詢照常回傳結果，ring（Loki 記錄各元件狀態的成員清單）裡的狀態是 ACTIVE。只看這則錯誤訊息的人會以為 Loki 正在關機。
- **刪掉佔位檔、用量降到 38% 之後**：下一次檢查記下 `disk usage below threshold, resuming writes`，推送恢復成功；刪掉之後到那次檢查之間的 4 次推送仍然回 500。
- **把磁碟寫到 100% 再強制寫出 chunk**：ingester 記下 `failed to flush chunks: store put chunk: ... no space left on device`，chunk 留在記憶體裡，`loki_ingester_chunks_flush_failures_total` 加一，查詢照常。WAL 操作頁寫明這種情形下（門檻關掉，或寫入在下一次檢查之前寫滿磁碟）送進來的寫入不會失敗，但也不會寫進 WAL，行程在這時重啟就遺失那些 log。

拒收期間送不進來的 log 會不會遺失，取決於送 log 的一方怎麼重試。Grafana Alloy 的 `loki.write` 文件寫的是：可以重試的錯誤以 500 毫秒到 5 分鐘的退避間隔重試，預設最多 10 次，用完之後丟掉那一批，丟掉的行數記在 `loki_write_dropped_entries_total`；重試持續的時間比拒收的時間短時，那段時間的 log 就遺失了。Loki 拒收時回的是 HTTP 500，這個狀態碼在自己用的 Alloy 版本上會不會丟掉 log，看拒收期間 `loki_write_dropped_entries_total` 有沒有增加。

這項檢查量的是整個檔案系統，所以同一顆磁碟上的其他寫入者（Docker 的 json-file、Prometheus、資料庫）把用量推過 90% 時，log 一樣送不進來，而 Loki 的保留只刪得掉 Loki 自己的 chunk，騰不出其他寫入者佔的空間。所以告警的門檻設在 90% 之前：Loki 的 `loki_ingester_wal_disk_usage_percent` 是 WAL 所在檔案系統的用量（0 到 1），告警的門檻比 0.9 低多少，取決於這個檔案系統每天增加的量與處理一次需要的天數，兩者相乘的空間要在 90% 之前留出來；`loki_ingester_wal_disk_full_failures_total` 在超過門檻或 WAL 寫入因磁碟全滿失敗時加一，它增加代表已經有 log 被拒收；`loki_ingester_chunks_flush_failures_total` 增加代表 chunk 寫不到磁碟。主機層的磁碟剩餘比例告警（node_exporter）見 [4.26 單機容器服務的流量與資源監控](/backend/04-observability/host-traffic-resource-monitoring/) 的磁碟那一節。

## 降低 log 磁碟用量的手段與帶進的成本

降低 log 磁碟用量的手段各自降低不同的面向，也各自帶進不同的成本：

- **縮短保留期限**：磁碟用量跟天數成正比，改一個值就降得下來。帶進的成本落在出事的時點：比新的保留期限更晚發現的異常，查證時讀不到成因那段時間的 log，這是可見性成本在事後才付。
- **依服務分開保留**：只延長需要回頭查得久的服務，其餘的照短期限。帶進的成本是設定裡多了一份要隨服務增減維護的清單；新服務沒有加進清單時用預設期限，不會報錯。依等級分開時另外帶進 stream 數增加的成本。
- **在收集端少收**：在收集 log 的程式（例如 Alloy）送出之前丟掉健康檢查、debug 這類查證時用不到的行，收下的量、磁碟與每秒寫入的上限一起降低。帶進的成本是丟掉的行從來沒有進到 Loki，之後發現需要時找不回來；丟哪些行要逐類決定，決定的依據是那類 log 在過去的查證裡有沒有被讀過。volume API 列出的各服務用量，是決定先看哪個服務的依據。
- **改放物件儲存**：chunk 存到 S3 相容的物件儲存，本機磁碟只留 WAL、索引的本機副本與 compactor 的工作目錄，保留期限不再受本機磁碟限制。帶進的成本是多一個要付費或要維運的服務；物件儲存自己的生命週期規則要設得比保留期限加刪除等待更晚到期，保留期限頁寫明這一點，否則物件儲存先刪了索引還指得到的 chunk，查詢會失敗。
- **改用託管的 log 服務**：磁碟這一項不再由自己承擔，換成依收下的量與保留天數計費的帳單，資源成本換成財務成本；計費方式各家不同，本篇不比較。

逐一對照綜論的面向，自架 Loki 的 log 保留在每個面向的情形如下：

| 面向         | 在自架 Loki 的 log 保留上                                                                                                                                                |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 知識         | 保留要改 compactor 與 limits_config 兩段，只改一段不會報錯；刪除的單位是整個 chunk、刪除有延遲、查詢端有快取                                                             |
| 重複與遺忘   | 保留的指標要定期讀，確認它還在執行；新服務要不要加進 `retention_stream`，每加一個服務判斷一次                                                                            |
| 可見性       | volume API 與收下的量的指標看得出各服務佔多少；設定沒生效時只有 `loki_compactor_apply_retention_last_successful_run_timestamp_seconds` 看得出來                          |
| 等待         | 不出現：設定保留與查詢 log 都不需要人等系統完成一件工作                                                                                                                  |
| 資源         | 磁碟隨天數累積，WAL 在寫入高峰時另佔一份未壓縮的量；Loki 行程本身的記憶體與 CPU 是固定的部分                                                                             |
| 財務         | 本機磁碟時跟著主機；改放物件儲存或託管時變成依量計費                                                                                                                     |
| 協作         | 單人維護時不出現；多個團隊共用一個 Loki 時，誰的服務留多久要協調，見 [4.7 Cardinality 治理與成本邊界](/backend/04-observability/cardinality-cost-governance/) 的保留階梯 |
| 故障面與責任 | 磁碟用到 90% 時所有服務的 log 一起送不進來，而 Loki 的保留騰不出其他寫入者佔的空間；告警與磁碟的規劃由負責主機的人承擔                                                   |

## 延伸閱讀：儲存的位置、要回頭查的期間、stream 的切法與磁碟的共用

本篇的推算依賴下面這幾件事，換掉其中一件，結論跟著改：

- **儲存的位置**：本篇是本機檔案系統。需要對 log 的內容做全文檢索、改用 Elasticsearch 時，保留由索引的生命週期管理（ILM）依年齡與大小切換階段，見 [Index Lifecycle Management 與 Log Pipeline](/backend/04-observability/vendors/elastic-stack/ilm-log-pipeline/)；指標存在 Prometheus 時可以依大小刪除，保留期與磁碟用量的估法見 [Prometheus 容量規劃與故障模式](/backend/04-observability/vendors/prometheus/capacity-failure-modes/)。
- **要回頭查的期間**：本篇是營運排查。要依法規保留的稽核紀錄，保留期間、不可竄改與存取控制的要求見 [4.12 Audit Log 邊界與 PII 治理](/backend/04-observability/audit-log-governance/)；不同訊號用不同期限的階梯見 [4.7 Cardinality 治理與成本邊界](/backend/04-observability/cardinality-cost-governance/)。
- **stream 的切法**：本篇的 stream 依服務切。label 加得更細時 stream 數怎麼增加、ingester 的限制在哪裡，見 [Grafana Loki 設計與操作限制](/backend/04-observability/vendors/grafana-stack/loki-design-operational-limits/)。
- **磁碟的共用**：本篇的 Loki 跟其他服務共用一顆磁碟。同一顆磁碟上 Docker 的 json-file、journald 與資料庫各自的清理機制，見 [長期上線主機的維護項目：會累積的資料、定期讀的 log、對外入口的盤點、安全更新、會到期的設定與檢查間隔的推算](/devops/operations/09-host-lifecycle/long-running-host-maintenance/) 的〈會累積的資料：寫入者、清理機制與磁碟寫滿的後果〉；磁碟剩餘空間的告警見 [4.26 單機容器服務的流量與資源監控](/backend/04-observability/host-traffic-resource-monitoring/)。

成本面向的完整框架，以及其他技術在各面向上的專篇，見 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/)。
