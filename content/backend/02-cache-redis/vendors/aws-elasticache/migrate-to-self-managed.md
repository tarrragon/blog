---
title: "ElastiCache → 自管 Redis / Valkey：脫離 managed 的遷移路徑"
date: 2026-06-22
description: "從 AWS ElastiCache 遷移到自管 Redis 或 Valkey，處理 RDB export、DNS 切換、IAM 認證移除與監控重建的階段化流程"
weight: 12
tags: ["backend", "cache", "elasticache", "redis", "valkey", "migration"]
---

> 本文是跨 vendor migration playbook、cross-link 到 [AWS ElastiCache](/backend/02-cache-redis/vendors/aws-elasticache/)（source）跟 [Redis](/backend/02-cache-redis/vendors/redis/) / [Valkey](/backend/02-cache-redis/vendors/valkey/)（target）。跑 6 維 diff dimension audit 後判定為 **Type C operational redesign hybrid**：engine 層相容（Low）但 operational model 差異大（IAM auth → password/ACL、CloudWatch → 自管監控、auto failover → Sentinel/自建 HA）。

## 為什麼從 managed 遷出

ElastiCache 遷出的 driver 通常不是 engine 層問題 — 它跑的就是 Redis 或 Valkey。常見遷出原因：

- **成本**：managed premium 在大規模（數百 GB、多叢集）下比自管 + 維運人力更貴，尤其跨帳戶大量叢集時
- **跨雲或混合雲**：業務需要在 GCP、Azure 或 on-prem 同時運行 cache 層，ElastiCache 只在 AWS
- **功能限制**：ElastiCache 不支援所有 Redis module（RediSearch、RedisJSON 等），或 Valkey 8.x 新功能 ElastiCache 尚未上線
- **控制權**：自管可以自訂 redis.conf、自選 kernel 參數、自決 upgrade 時機

資料搬遷用 RDB export + import 就完成，真正的工程量在 operational model 重建 — ElastiCache 幫你管的 HA、monitoring、backup、security，遷出後全要自建。

## 6 維 diff dimension audit

| 維度                   | 評估                                                                            | 等級       |
| ---------------------- | ------------------------------------------------------------------------------- | ---------- |
| Schema / API           | 同 Redis/Valkey engine、RESP 相容                                               | Low        |
| Operational model      | IAM auth → ACL/password、CloudWatch → 自管監控、auto failover → Sentinel 或手動 | High       |
| Abstraction / paradigm | 相同（key-value cache）                                                         | Low        |
| Number of components   | ElastiCache 1 → Redis/Valkey + Sentinel/HA + 監控 + backup 多元件               | Medium     |
| Application change     | endpoint 換、認證方式換、少量 client config 修改                                | Low-Medium |
| Data topology          | RDB 相容、cluster mode 對應 Redis Cluster                                       | Low        |

Operational model 是 High — 這是 Type C 的判定依據。遷移重心在重建 ElastiCache 幫你做的那些事。

## 階段一：盤點 ElastiCache 依賴

在動手之前，先列出 ElastiCache 幫你管的所有東西，每一項都要在自管環境重建或決定不要。

### 認證與網路

- **IAM auth**：ElastiCache 支援 IAM auth token（短效 token），自管 Redis 改用 `requirepass` 或 Redis 6+ ACL
- **VPC / Security Group**：自管 Redis 仍需 VPC 隔離，但 security group 規則要自己維護
- **TLS**：ElastiCache 原生 in-transit encryption，自管要自己配 redis TLS 憑證

### 高可用

- **Auto failover**：ElastiCache 自動偵測 primary failure 並 promote replica。自管用 [Sentinel HA failover](/backend/02-cache-redis/vendors/redis/sentinel-ha-failover/) 或 Redis Cluster 內建 failover
- **Cross-AZ replication**：ElastiCache 自動跨 AZ。自管要自己在不同 AZ 部署 replica

### 監控與備份

- **CloudWatch metrics**：ElastiCache 自動發 `CurrConnections`、`CacheHitRate`、`ReplicationLag` 等。自管用 `INFO` 指令 + Prometheus redis_exporter
- **Snapshot**：ElastiCache 自動 daily snapshot + 手動 snapshot。自管用 `BGSAVE` + cron + 外部 storage

### 跨 region replication

- **Global Datastore**：ElastiCache 支援跨 region active-passive replication。自管 Redis 沒有原生跨 region replication — 若目前使用 Global Datastore，遷出前需要決定是用 application-level replication、第三方工具（Redis Enterprise Active-Active）還是放棄跨 region cache 同步

### 升級與維護

- **Engine 升級**：ElastiCache 在維護窗口自動或手動升級。自管要自己做 rolling upgrade
- **Patch**：安全 patch 由 AWS 負責。自管要自己追蹤 CVE

## 階段二：建立自管環境

### 部署架構

最小 production 架構：1 primary + 1 replica + 3 Sentinel（或 Redis Cluster 3 primary + 3 replica）。

```bash
# Docker Compose 驗證用（production 用 VM 或 K8s）
# Primary
docker run -d --name redis-primary -p 6379:6379 redis:7 \
  redis-server --requirepass "$REDIS_PASSWORD" --appendonly yes

# Replica
docker run -d --name redis-replica -p 6380:6379 redis:7 \
  redis-server --replicaof redis-primary 6379 \
  --masterauth "$REDIS_PASSWORD" --requirepass "$REDIS_PASSWORD"
```

Sentinel 或 Redis Cluster 配置見 [Sentinel HA Failover](/backend/02-cache-redis/vendors/redis/sentinel-ha-failover/)。

### 監控重建

ElastiCache CloudWatch metrics 對應的自管替代：

| ElastiCache metric            | 自管替代                                            | 來源               |
| ----------------------------- | --------------------------------------------------- | ------------------ |
| CurrConnections               | `connected_clients`                                 | `INFO clients`     |
| CacheHitRate                  | `keyspace_hits / (keyspace_hits + keyspace_misses)` | `INFO stats`       |
| ReplicationLag                | `master_repl_offset - slave_repl_offset`            | `INFO replication` |
| EngineCPUUtilization          | `used_cpu_sys + used_cpu_user`                      | `INFO cpu`         |
| DatabaseMemoryUsagePercentage | `used_memory / maxmemory`                           | `INFO memory`      |
| Evictions                     | `evicted_keys`                                      | `INFO stats`       |

用 [Prometheus redis_exporter](https://github.com/oliver006/redis_exporter) 自動採集，接 Grafana dashboard。

### Backup 重建

每日的備份由一支腳本做：觸發 BGSAVE、等它結束、確認這次存檔成功之後上傳 S3。

```bash
#!/usr/bin/env bash
# /usr/local/bin/redis-backup.sh：每日 BGSAVE、等它結束、確認成功之後上傳 S3
set -euo pipefail
: "${REDISCLI_AUTH:?}"   # redis-cli 從這個環境變數讀密碼，沒有值就結束
persistence() { redis-cli INFO persistence | tr -d '\r'; }
redis-cli BGSAVE
for i in $(seq 1 360); do   # 最多等 360 × 5 秒（30 分鐘）
  info=$(persistence)
  case "$info" in *rdb_bgsave_in_progress:0*) break ;; esac
  sleep 5
done
info=$(persistence)
case "$info" in
  *rdb_bgsave_in_progress:0*rdb_last_bgsave_status:ok*) ;;
  *) echo "redis-backup FAIL: BGSAVE did not finish with status ok"; exit 1 ;;
esac
aws s3 cp /data/dump.rdb "s3://backup-bucket/redis/$(date +%Y%m%d).rdb"
```

等 BGSAVE 結束的方式讀的是 `INFO persistence` 的兩個欄位：`rdb_bgsave_in_progress` 在背景存檔進行中是 1、結束後是 0，`rdb_last_bgsave_status` 是最近一次背景存檔的結果（`ok` 或 `err`）。只輪詢 `LASTSAVE`（最近一次成功存檔的時間）的寫法，在存檔失敗（fork 失敗、磁碟滿）時等不到它更新，迴圈不會結束，這個工作就一直卡著、不寄信；輪詢中途 redis-cli 連不上而拿到空字串時，迴圈反而提早結束，接著上傳的是舊的 dump。上面的寫法給等待設了上限，結束之後再確認狀態是 `ok`，不是的話印一行 `FAIL` 並以 1 結束；`info=$(…)` 單獨寫成一行賦值，redis-cli 連不上時 `set -e` 讓腳本在那一行結束（2026-12-11 以假的 `redis-cli` 與 `aws` 在 bash 3.2 跑過三種情形：存檔狀態 `ok` 時上傳，`err` 時印出 `FAIL` 那一行並以 1 結束，沒有 `REDISCLI_AUTH` 時印出 `REDISCLI_AUTH: parameter null or not set` 並以 1 結束；沒有接實際的 Redis 跑；欄位的意思見 [persistence fork latency](/backend/02-cache-redis/vendors/redis/persistence-fork-latency/)）。30 分鐘的上限取的是比這台資料量的存檔時間長、比排程間隔（一天）短的值，資料量大的換成量過的存檔時間再加餘裕。

腳本裡要換成自己的值的位置：`/data/dump.rdb` 是 Redis 存 RDB 檔的位置，由 Redis 設定的 `dir` 與 `dbfilename` 組成，用 `redis-cli CONFIG GET dir` 與 `redis-cli CONFIG GET dbfilename` 查自己的值（上面〈部署架構〉的 Docker 驗證環境要用 `-v` 把容器的 `/data` 掛到主機，主機上才有這個檔；Debian 套件裝的 redis-server 預設放在 `/var/lib/redis/dump.rdb`）；`backup-bucket` 換成自己的 S3 bucket。Redis 跑在容器裡、主機上沒有 `redis-cli` 時，主機要另外裝 redis-cli（Debian 的 `redis-tools` 套件），或把腳本裡的 `redis-cli` 換成 `docker exec <容器名稱> redis-cli`（這時 `REDISCLI_AUTH` 要用 `docker exec -e REDISCLI_AUTH` 交進容器；沒有實跑）。腳本存成 `/usr/local/bin/redis-backup.sh`（換成自己放腳本的路徑，crontab 那一行寫同一個），以 `chmod 755` 加上執行權限，cron 才執行得了它。

這個工作裝在 root 的 crontab（`sudo crontab -e`，[cron](/devops/infra/knowledge-cards/cron/) 卡）：`/var/lib/redis` 這類 RDB 目錄多半只有 redis 使用者與 root 讀得到，下面的密碼檔也由 root 建立、權限 600，`aws` 的憑證放在 root 的 `~/.aws`（從套件的預設權限推論，沒有實跑）。root 的 crontab 寫成兩行：

```text
PATH=/usr/local/bin:/usr/bin:/bin
0 3 * * * . /etc/redis-backup.env && /usr/local/bin/redis-backup.sh
```

這幾個步驟寫進腳本檔、不直接寫在 crontab 裡，是因為 crontab 的每一行是一個工作，cron 不把行尾的反斜線當成續行。把這串指令用反斜線拆成幾行寫進 crontab，2026-12-10 在 arm64 的 Debian 12（cron 3.0pl1）上實測：`crontab` 照樣安裝、不報錯，cron 只執行第一行，而且只執行到那一行行尾的反斜線為止，sh 把那個反斜線當成指令名稱而印出 `\: not found`，後面幾行不執行，journal 也沒有它們的紀錄。在 amd64 上，同一份 crontab 的後面幾行以指令名稱開頭、讀不成時間欄位，`crontab` 印出 `bad minute` 並拒絕安裝（從 Debian cron 原始碼 `entry.c` 推論：讀時間欄位的函式以 `char` 回傳結束標記，arm64 上 `char` 沒有正負號，這個錯誤因此沒有被查到；這次沒有在 amd64 上實跑）。兩種架構上這串指令都沒有照預期執行。寫在腳本裡的 `date +%Y%m%d` 也不必把 `%` 寫成 `\%`：cron 只處理 crontab 那一行裡的 `%`，不處理腳本的內容。

第一行的 `PATH` 是給 `aws` CLI 的：`aws` 裝在 `/usr/local/bin` 時，cron 交給工作的 `PATH`（Debian 上是 `/usr/bin:/bin`）不含這個目錄，這個工作在 cron 底下會以找不到指令結束；crontab 裡設的 `PATH`，cron 交給寫在它後面的每一個工作；root 的 crontab 在這兩行後面還有別的工作、而它們依賴 `/usr/bin` 裡同名的程式時，在這個工作的下一行設回 `PATH=/usr/bin:/bin`。`aws` 裝在別的目錄時，這個值要含那個目錄；目錄用 `sudo -i command -v aws` 在 root 的登入 shell 查。

第二行的 `. /etc/redis-backup.env &&` 是給密碼的：cron 不讀登入 shell 的設定檔，在那裡設定的變數在 cron 底下沒有值，腳本開頭的 `: "${REDISCLI_AUTH:?}"` 讓這支腳本這時印出 `REDISCLI_AUTH: parameter null or not set` 並結束，不會在沒有密碼的情形下往下執行（2026-12-11 以假的 `redis-cli` 跑過這種情形）。`/etc/redis-backup.env` 由 root 建立、權限設成 600，內容是 `export REDISCLI_AUTH='…'` 一行，密碼用單引號包起來，密碼裡有 `&`、`$` 或空白時 sh 才不會把它拆開；sh 先把檔裡的變數讀進環境，再執行腳本。redis-cli 從 6.0 起讀 `REDISCLI_AUTH` 這個環境變數（redis-cli 的原始碼 `redis-cli.c`），密碼不出現在指令列上；改用 `redis-cli -a <密碼>` 時，密碼是 redis-cli 的參數，執行期間同一台主機的其他使用者用 `ps` 看得到，redis-cli 也每次在標準錯誤印一行警告。密碼直接寫在 crontab 的變數設定裡也行，代價是 `crontab -l` 與 cron 寄出的信的 `X-Cron-Env` 標頭都看得到它（從機制推論，沒有實跑）。`PATH` 的另外兩種改法（在腳本開頭設 `PATH`、寫絕對路徑）與 cron 給工作的環境，在 [cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/)。

照 `0 3 * * * . /etc/redis-backup.env && …` 這一行執行時，腳本每次的輸出（`BGSAVE` 的回應、`aws s3 cp` 的 `upload:` 那一行）都交給 cron，成功時 cron 也寄信；只在備份失敗時寄一行通知，以及排程本身停掉時由主機以外的心跳發現，寫法見 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。

Production 建議搭配 [persistence fork latency](/backend/02-cache-redis/vendors/redis/persistence-fork-latency/) 的監控，確認 BGSAVE 的 fork 不會造成延遲 spike。

## 階段三：資料搬遷與切換

### 搬遷策略

ElastiCache 的資料搬遷有兩條路：

**RDB export + import（適合 downtime 可接受的場景）**：

1. ElastiCache 建立手動 snapshot
2. 把 snapshot export 到 S3（ElastiCache console → Export snapshot）
3. 下載 RDB 檔，放到自管 Redis 的資料目錄
4. 重啟自管 Redis 載入 RDB

**雙寫期間遷移（適合零停機需求）**：

1. Application 同時寫 ElastiCache 和自管 Redis（雙寫）
2. 讀取仍走 ElastiCache
3. 監控自管 Redis 的資料量與命中率追上後，切讀取到自管
4. 移除 ElastiCache 寫入
5. 下線 ElastiCache

雙寫的複雜度高於 RDB export。Cache 資料可重建的特性讓第一種策略在多數場景夠用 — 短暫 cache miss 的代價是回源到 DB，通常可接受。

### Endpoint 切換

Application 用 endpoint 連 ElastiCache。切換時：

1. 把 application config 的 Redis host 改為自管 Redis endpoint
2. 確認 TLS 與認證方式對齊（IAM token → password/ACL）
3. Rolling restart application
4. 監控 cache hit rate 與 latency 回到 baseline

如果用 DNS CNAME 間接指向 ElastiCache endpoint，可以直接改 CNAME 指向自管 Redis，application 不用改 config。

## 階段四：驗證與回退

### 驗證清單

| 驗證項目      | 通過條件                                                     | 工具                        |
| ------------- | ------------------------------------------------------------ | --------------------------- |
| 連線正常      | application 能 PING、無 auth error                           | redis-cli + application log |
| 資料完整      | key count 跟 ElastiCache 一致（容許 TTL 過期差異）           | `DBSIZE` 比對               |
| 效能 baseline | latency p99 與 hit rate 跟遷移前一致                         | Prometheus + Grafana        |
| HA 測試       | kill primary，Sentinel promote replica，application 自動重連 | 手動 failover drill         |
| Backup 測試   | BGSAVE 產生 RDB、上傳成功、可還原                            | 還原到測試 instance 驗證    |

### 回退路徑

Cache 遷移的回退比 DB 遷移簡單 — cache 資料可重建。回退步驟：

1. Application config 改回 ElastiCache endpoint（或 CNAME 指回）
2. Rolling restart
3. Cache miss 回源到 DB，自然 warm up

ElastiCache 在遷移期間不要下線，保留 7-14 天作為回退保險。確認自管 Redis 穩定運行後再刪除 ElastiCache cluster。

## 成本對照

| 項目    | ElastiCache                        | 自管 Redis                       |
| ------- | ---------------------------------- | -------------------------------- |
| Compute | managed node pricing（含 premium） | EC2 / K8s 原價                   |
| HA      | auto failover 內建                 | Sentinel 或 Cluster 自建         |
| 監控    | CloudWatch 內建                    | redis_exporter + Prometheus 自建 |
| Backup  | 自動 snapshot                      | cron + S3 自建                   |
| 人力    | 低（AWS 管）                       | 高（on-call + upgrade + patch）  |
| 靈活度  | 受限（engine version、module）     | 完全自控                         |

小規模（< 50 GB、< 5 cluster）通常 ElastiCache 的 managed premium 比自管人力便宜。Compute 跟 HA 的差額在小規模可忽略，但監控跟 backup 的自建成本是固定開銷 — 即使只管一個 cluster，redis_exporter + Prometheus + cron backup 的設定跟維護都要做。大規模（數百 GB、多叢集）或跨雲場景下，managed premium 累積到 cluster 數 × node 數的倍數，自管的邊際成本反而更低，遷出 ROI 才成立。

## 交接路由

- Source vendor overview：[AWS ElastiCache](/backend/02-cache-redis/vendors/aws-elasticache/)
- Target vendor 操作：[Redis Sentinel HA](/backend/02-cache-redis/vendors/redis/sentinel-ha-failover/)、[Redis Cluster Resharding](/backend/02-cache-redis/vendors/redis/cluster-resharding/)
- 監控重建：[Redis Memory Eviction Tuning](/backend/02-cache-redis/vendors/redis/memory-eviction-tuning/)、[Redis Persistence Fork Latency](/backend/02-cache-redis/vendors/redis/persistence-fork-latency/)
- 反向路徑：[Redis → ElastiCache](/backend/02-cache-redis/vendors/redis/migrate-to-elasticache/)
