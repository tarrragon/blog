---
title: "容器化資源設計"
date: 2026-07-03
description: "把容量規劃落到容器上時，怎麼定 memory 與 CPU 限制不觸發 OOMKill 或 throttle、docker stats 與行程常駐記憶體的數字為什麼不同，以及 overlay filesystem 對高頻寫入的 I/O 影響"
weight: 7
tags: ["devops", "capacity-planning", "container", "docker", "resource-limit", "oomkill"]
aliases: ["/operations/05-capacity-planning/container-resource-design/"]
---

容器的資源限制是容量規劃在容器化環境的落地：把「這個服務需要多少資源」這個規劃結果，轉成每個容器的 memory limit、CPU limit 與磁碟 I/O 控制，確保單一容器不會吃光 host 資源、拖垮同一台上的其他服務。這條限制設太緊會觸發 OOMKill 或 CPU throttle、設太鬆等於沒設，所以限制值要從服務的真實用量推出來，而不是拍板決定一個數字。本篇說明 memory limit 的計算、各種記憶體數字包含的項目、CPU 限制的兩種語意、overlay 的寫入成本，以及健康檢查與資源限制的關係。

## Memory 限制：從 baseline 推，不從猜

Memory limit 要從觀察到的真實用量推，不是憑感覺配。做法是先讓服務在沒有硬限制的情況下跑至少 24 小時、涵蓋日常操作與定期 job（降採樣、清理），用 `docker stats` 看容器的 `MEM USAGE` 抓出 baseline。這個 baseline 不只是應用程式本身的 heap 與 stack，還要含 runtime 的開銷（Go 的 GC metadata、JVM 的 metaspace、Python 的 interpreter）、內嵌資料庫的 page cache、以及 HTTP server 的連線 buffer——這些加起來才是服務佔用的記憶體，其中可能含有可以回收的檔案快取。

### 各種記憶體數字包含的項目與 memory.stat 的判讀

不同工具的記憶體數字包含的項目不同，比較或設定限制之前要先確認。一個還在試作的伺服器在同類的寫入負載下，`docker stats` 顯示約 30 MiB，行程的常駐記憶體（`/proc/<pid>/status` 的 `VmRSS`）只有約 7 MiB。各種數字的範圍如下：

| 數字                          | 包含                                                                                  | 不包含                                                |
| ----------------------------- | ------------------------------------------------------------------------------------- | ----------------------------------------------------- |
| `VmRSS`                       | 這個行程目前放在實體記憶體的內容，含對映到記憶體的檔案                                | 核心替它保留的檔案快取、容器裡的其他行程              |
| `docker stats` 的 `MEM USAGE` | 整個容器的用量，含其他行程、核心使用的記憶體，以及反覆使用的檔案快取（`active_file`） | 只用過一次或較久沒有再用的檔案快取（`inactive_file`） |
| cgroup v2 的 `memory.current` | 整個容器的用量，含全部的檔案快取；memory limit 比對的是這個數字                       | 無                                                    |

[cgroup（控制群組）](/backend/knowledge-cards/cgroup/) 是核心替每個容器記帳與設限的機制。檔案快取是核心把讀寫過的檔案內容留在記憶體，記憶體不夠時大多可以回收，所以 `memory.current` 接近 limit 不代表即將 OOMKill。依 Docker 的文件，在 cgroup v2 的主機上，`docker stats` 用 `memory.current` 減去 `inactive_file`，`active_file` 仍然算在內，因此反覆讀寫檔案的服務數字會偏高。依上表的範圍，試作的伺服器差的約 23 MiB 可能是反覆使用的檔案快取、核心使用的記憶體，或容器裡的其他行程，只看這兩個數字分不出來。

要確認是哪一種，讀取 cgroup v2 的 `memory.stat`，例如 `docker exec <container> cat /sys/fs/cgroup/memory.stat`。映像檔裡沒有 `cat` 時從主機讀取：用 `docker inspect -f '{{.State.Pid}}' <container>` 取得主行程的 PID，`/proc/<PID>/cgroup` 裡 `0::` 之後的路徑接在 `/sys/fs/cgroup` 後面，就是這個容器的目錄。這兩個路徑要在執行容器的 Linux 主機上讀取；使用 Docker Desktop 時，那台主機是它的虛擬機，不是 macOS 或 Windows。

以下的欄位裡，`workingset_refault_file` 是累計次數，要比較兩次讀取的差；其餘的單位是位元組：

- **`anon`**：程式自己配置的記憶體。它持續增加是 memory leak 的線索。
- **`shmem`**：tmpfs 與共享記憶體，數字也包含在 `file` 裡。它不能像檔案快取那樣直接丟棄，持續增加一樣會 OOMKill。
- **`file` 扣掉 `shmem`**：檔案快取，大多可以回收，增加本身不需要提高 limit 或重新啟動。
- **`kernel`**：核心替這個容器使用的記憶體，例如執行緒的核心堆疊與檔案系統的中繼資料；Linux 5.18 以前沒有這個欄位，改看 `slab` 與 `kernel_stack`。它持續增加而 `anon` 不變時，先看 `slab_reclaimable`：增加的是這一項時，多半是檔案系統的中繼資料，可以回收；不是時，要找的是大量的執行緒或連線，不是程式的 heap。網路傳輸的緩衝另外記在 `sock`。
- **`workingset_refault_file`**：檔案快取的頁被回收之後又重新讀取的次數。平常的負載下持續增加，表示 limit（沒有設定時是主機的記憶體）放不下正在使用的檔案內容，這時提高它才能減少讀取磁碟。備份這類定期讀過全部檔案的工作也會讓它增加，要避開那段時間比較。

### 用峰值計算 memory limit

定 limit 的 baseline 使用 `docker stats` 的峰值，雖然核心比對的是 `memory.current`。兩者差的是 `inactive_file`，用量碰到 limit 時核心會先回收它，回收之後仍然不夠才 OOMKill，所以不必替它預留。

`active_file` 仍然算在峰值裡，而它大多也能回收。沒有設限制時，反覆讀取大檔案的服務可以讓它一直增加到主機的空閒記憶體用完，這時峰值反映的是主機的大小，不是服務的需求。所以 `active_file` 佔峰值的大部分時，改用同一時刻的 `anon`、`shmem` 與 `kernel` 相加當成下限，再替常用的檔案內容加上空間；設定之後 `workingset_refault_file` 持續增加而且讀取磁碟變慢，表示加得不夠。

只用 `VmRSS` 則會漏掉核心使用的記憶體與容器裡的其他行程。

有了 baseline，limit 常用的起點是峰值乘上一個安全係數：

```text
Memory limit = baseline peak × 1.5
```

1.5 是經驗值，預留 burst 時的記憶體波動（大 batch 的 JSON 反序列化、查詢結果集暫存）。係數太大浪費資源、太小在 burst 時 OOMKill。OOMKill 的症狀很好認也很難查——容器突然消失、沒有 application log，因為它是被 kernel 的 OOM killer 直接砍掉、應用來不及寫任何東西。確認是不是 OOMKill 靠兩條指令：

```bash
docker inspect <container> | jq '.[0].State.OOMKilled'   # true = 被 OOM killer 終止
dmesg | grep -i oom                                       # kernel log 裡被殺的 process 與當時記憶體
```

確認之後的處理是提高 limit、或找出記憶體異常的根因（memory leak、unbounded cache、大結果集查詢）——單純調高 limit 只在 baseline 估太低時對，遇到 leak 只是把 OOMKill 延後。

不同 runtime 的記憶體特性也要納入 limit 設計。Go 的 GC 自動管理、但預設不感知容器的 limit，要設 `GOMEMLIMIT` 讓它在逼近上限時積極回收；JVM 的 `-Xmx` 要設得小於容器 limit、留空間給 heap 之外的 native memory；Python 沒有 GC 上限、大 DataFrame 或大 dict 可能瞬間超限；Node.js 的 V8 heap 預設約 1.5GB、要用 `--max-old-space-size` 配合容器 limit。共通的原則是 runtime 若不感知容器 limit，就會在 host 還有記憶體、但容器已達上限時被 OOMKill。

## CPU 限制：hard limit 還是相對權重

CPU 限制有兩種語意，對應不同的隔離需求。`--cpus=0.5` 是 hard limit，最多用 0.5 個核心、超過就被 throttle，適合多容器共用一台主機、要嚴格隔離的場景；`--cpu-shares=512` 是相對權重，跟其他容器按比例分 CPU、host 閒置時可以用更多，適合彈性分配。選哪種取決於「這個容器的 CPU 用量需不需要一個硬上限」。

CPU throttle 跟 OOMKill 的差別是它不會 crash——症狀是延遲上升，請求處理時間從 10ms 變 100ms，因為容器的 CPU time 被 cgroup 暫停了（兩者在過載時的結果與監控訊號見 [9.16 負載超過容量時服務的表現](/backend/09-performance-capacity/overload-outcomes/)）。要確認有沒有被 throttle，看 cgroup 的統計：

```bash
cat /sys/fs/cgroup/cpu.stat       # cgroup v2：nr_throttled 被限制次數、throttled_usec 累計暫停微秒
cat /sys/fs/cgroup/cpu/cpu.stat   # cgroup v1：nr_throttled 被限制次數、throttled_time 累計暫停奈秒
```

I/O bound 的服務（例如主要時間花在磁碟寫入與 HTTP 收發的收集器）通常不需要嚴格的 CPU 限制，CPU 只在查詢處理（JSON 反序列化、聚合計算）時短暫用到。對這類服務設太緊的 hard limit，反而會在偶爾的計算尖峰上製造不必要的延遲。

## 磁碟 I/O：overlay 的寫入放大

容器的磁碟 I/O 有一個容易被忽略的成本：overlay filesystem 的寫入放大。Docker 的 overlay2 storage driver 把容器的寫入分層管理，每次寫入或修改檔案，overlay 在上層建立副本再改（copy-on-write）。對 SQLite 這類頻繁 fsync 的嵌入式資料庫，這層 copy-on-write 會增加 20% 到 40% 的寫入延遲——一個看起來只是「換個存放位置」的決定，實際上改變了資料庫的寫入效能。

需要高 I/O 效能的目錄，用 host volume 掛載繞過 overlay：`-v /host/path:/container/path` 讓寫入直接落到 host 檔案系統。適合走 volume 的是嵌入式資料庫的資料目錄（SQLite、BoltDB）、要持久化的 log、大量小檔案的 cache 目錄；不需要的是暫存檔（處理完就刪）與唯讀設定檔（overlay 讀取開銷小）。若連磁碟都不需要碰、只要記憶體中的暫存，用 tmpfs：

```bash
docker run --tmpfs /tmp:size=64m ...
```

tmpfs 適合不需持久化的高頻寫入（SDK 的離線 buffer、session 暫存）——寫在記憶體、完全不碰磁碟、也不吃 overlay 的放大。

## 容器的健康檢查掛在探活模組

容器層的 health check（Dockerfile 的 `HEALTHCHECK`、Compose 的 `healthcheck`）告訴 orchestrator 這個容器是否正常運作，並用一段啟動寬限期（`start_period`）避免服務還在初始化就被判死。health check 要探到多深在 [Health check endpoint 設計](/devops/operations/04-service-health/health-check-endpoint/)；`HEALTHCHECK` 在 Compose、`docker run` 與 Swarm 下各自對應什麼行為、為什麼它沒有分開的 readiness 與 startup，在 [容器的健康檢查](/devops/operations/04-service-health/container-healthcheck/)。容器資源設計只需知道健康檢查是容器生命週期的一部分、跟資源限制一起構成「容器跑得穩」的條件。要注意的是 Compose 與 `docker run` 下，容器變成 unhealthy 不會被重啟，restart policy 只在程序結束時動作；liveness 與 readiness 的語意分界見 [模組四 Liveness 與 Readiness](/devops/operations/04-service-health/liveness-vs-readiness/)。

## 下一步路由

- 資源限制值的上游——容量怎麼算出來 → [規模拐點判斷](/devops/operations/05-capacity-planning/scaling-inflection-point/)
- 容器的健康檢查、probe 語意與自動重啟 → [模組四 服務探活](/devops/operations/04-service-health/)
- 單一容器的限制之外，整台主機上多個服務的資源競爭、故障範圍與隔離層級 → [共用主機的資源競爭](/devops/operations/05-capacity-planning/shared-host-contention/)
- 監控 collector 的容器部署實例 → [Container 部署設計](/devops/monitoring/04-collector/container-deployment/)
