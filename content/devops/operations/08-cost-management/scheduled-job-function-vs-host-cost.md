---
title: "排程工作放在 AWS Lambda 與常駐主機上的費用：放不進函式的工作、每次執行的 GB-秒、交叉點、冷啟動與重新取得資料、運算費以外的費用，以及已經有主機時的邊際成本"
slug: "scheduled-job-function-vs-host-cost"
date: 2026-12-09
description: "一支排程工作放在 AWS Lambda 加 EventBridge Scheduler 與放在常駐主機的 cron 上，兩邊的月費怎麼算：放不進函式的工作，每次執行的 GB-秒與記憶體設定怎麼從主機上量到的執行時間、CPU 時間與最高記憶體推出來，損益兩平的使用率隨工作耗 CPU 或等待回應、記憶體下限與主機的 CPU 基準使用率而不同、有免費額度時的位置，冷啟動與重新取得資料的時間怎麼折進交叉點、計費的最小單位，日誌、NAT gateway、流出流量、失敗重試與逾時、排程寫錯帶進的費用，以及已經有主機時財務成本接近零、要付的是資源成本與故障面的風險"
weight: 7
tags: ["devops", "cost-management", "serverless", "Lambda", "cron", "crossover"]
---

這篇比較一支排程工作（每天的彙總、每小時的同步、每幾分鐘向外部服務取一次資料）放在無伺服器函式與放在常駐主機的 cron 上的費用，函式以 AWS Lambda 加 EventBridge Scheduler 為例。內容依序是：兩邊各自按什麼計費，包括兩邊排程的最短間隔、可突發 CPU 的基準使用率與額度用完的後果；哪些工作放不進函式（執行頻率、單次執行時間、暫存空間、容器與工作讀寫的資料所在的位置）；從主機上量到的執行時間、CPU 時間與最高記憶體推算每次執行的 GB-秒，以及記憶體設定怎麼選；交叉點，也就是損益兩平的使用率怎麼算，以及它隨工作把時間花在 CPU 上還是等待上、記憶體設定的下限與主機的 CPU 基準使用率怎麼變，有免費額度時又在哪裡；冷啟動與每次重新取得資料的時間怎麼折進交叉點，以及計費的最小單位；運算費以外另外計費的日誌、NAT gateway（讓私有子網路連外網的網路位址轉譯閘道）、流出流量、失敗重試與逾時，以及排程運算式寫錯時的費用；已經有常駐主機時，放在主機上的財務邊際成本，以及要付的資源成本與故障面的風險；最後逐面向整理排程工作換到函式上降低與帶進的成本。

這篇沿用 [CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈財務成本：按時間計費、按用量計費、依 job 開關的自架機器與共用既有叢集〉裡的交叉點算法，套在排程工作上。帳單由哪些計費維度組成（運算時間、請求數、流出流量）在 [計費模式理解](/devops/operations/08-cost-management/billing-models/) 的〈帳單的維度：付的是用量，不是機器〉；按用量計費的費用失控防護（預算門檻、配額與停損）在 [租用雲端主機之前的費用規劃：費用訊號的延遲、停止之前的最大超支、扣款的信用卡額度、配額與預算門檻的計算，以及停損停到哪一層](/devops/operations/08-cost-management/spend-planning-before-renting/)；函式的打包、版本與回退在 [Serverless function 版本、事件來源與回復流程](/devops/ci/serverless-deploy/function-version-event-flow/)；cron 工作失敗時的通知與排程停掉時的偵測在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。文中的單價是 2026-12-09 從 AWS Price List API 取得的 US East (N. Virginia) 價格，換成別的區域或日後調價時數字會變，讀者把自己區域與當時的單價代進這篇的算式。函式的程式寫法、長工作拆成多段的編排、Kubernetes 的 CronJob 與 GitHub Actions 的排程觸發不在這篇；以容器執行的排程服務（例如 ECS 的排程任務跑在 Fargate 上）按 vCPU 與記憶體的時數計費，算法在 [ECS Fargate 成本分析與改善](/devops/infra/05-core-services/ecs-fargate-cost-optimization/) 的〈Fargate 計價模型〉。

## 兩種放法各自的計費項目：Lambda 的 GB-秒與請求數、EventBridge Scheduler 的呼叫費與排程的最短間隔、常駐主機的計費時數與 CPU 基準使用率

Lambda 函式的費用由兩項組成：每次呼叫的請求費，以及執行時間乘上記憶體設定的運算費。運算費的單位是 GB-秒：記憶體設定 1 GB 的函式執行 1 秒算 1 GB-秒，設定 128 MB（0.125 GB）的函式執行 8 秒也算 1 GB-秒。計費的執行時間以毫秒為單位、不足 1 毫秒進位（[AWS Lambda standardizes billing for INIT Phase](https://aws.amazon.com/blogs/compute/aws-lambda-standardizes-billing-for-init-phase/)）。記憶體設定可以在 128 MB 到 10,240 MB 之間以 1 MB 為單位調整，Lambda 依記憶體設定按比例配給 CPU，設定 1,769 MB 時相當於一顆虛擬 CPU（vCPU）（[Configure Lambda function memory](https://docs.aws.amazon.com/lambda/latest/dg/configuration-memory.html)）。所以記憶體設定同時決定每毫秒的單價與工作分到的 CPU；這篇推算每次執行的 GB-秒、記憶體設定的選法與損益兩平的使用率時，都從這一點出發。EventBridge Scheduler 依排程運算式（schedule expression：固定間隔的 rate 運算式或 cron 運算式）呼叫函式，按呼叫次數另外計費。排程的最短間隔是 1 分鐘：rate 運算式的單位只有分鐘、小時與天，所有排程都以 60 秒的精度呼叫目標（[Schedule types in EventBridge Scheduler](https://docs.aws.amazon.com/scheduler/latest/UserGuide/schedule-types.html)）；主機的 cron 同樣每分鐘檢查一次排程。所以兩邊都排不出比每分鐘一次更密的執行，一支排程工作在主機上的使用率最高是「每次在主機上的秒數 ÷ 60 秒」。

常駐主機按時間計費，計費的時數跟主機上有沒有工作在跑無關。這篇拿來比較的主機是 Amazon Lightsail 含公開 IPv4 位址的 0.5 GB 方案（2 vCPU、20 GB SSD），每小時 0.00672 美元，每月最多 5 美元，30 天約 4.84 美元。只為一支排程工作租主機時，拿來比較的方案要放得下這支工作的最高記憶體，CPU 的基準使用率（下一段）也要夠；換成別的方案或業者時，把那個方案的每小時單價代進〈排程工作的交叉點〉的算式，交叉點跟主機的每小時單價成正比。

**可突發的 CPU**：這個方案的 CPU 是可突發（burstable）的：兩顆 vCPU 各有 5% 的基準使用率（baseline），CPU 用量低於基準時累積突發額度（burst capacity），高於基準時消耗額度；主控台的 CPU 使用率圖表畫的是各顆 vCPU 的平均（[Understand baseline CPU performance and burst capacity accrual for Lightsail instances](https://docs.aws.amazon.com/lightsail/latest/userguide/baseline-cpu-performance.html)）。那一頁寫的是額度的累積與消耗；額度用完之後，CPU 能用的量回到基準，這是從額度的機制推論。排程工作消耗額度的量看它的 CPU 時間：一支工作平均佔用每顆 vCPU 的部分是「每次的 CPU 秒數 ÷ 排程間隔 ÷ vCPU 的顆數」，單執行緒與多執行緒都這樣算；主機上其他程序的用量照同樣的方式換成每顆 vCPU 的平均，兩者相加長時間超過每顆 5% 的基準時，額度逐漸用完。時間幾乎都花在 CPU 上的工作（下文稱耗 CPU 的工作），每次的 CPU 秒數約等於在主機上的秒數，所以單執行緒、耗 CPU 的工作在這個 2 vCPU 方案上，〈排程工作的交叉點〉定義的使用率加上其他程序的用量超過約 10% 時，兩顆的平均就超過 5% 的基準；時間大多花在等對方回應的工作（下文稱等待回應的工作）CPU 秒數很少（範例的取資料工作每次 0.05 秒），使用率再高也幾乎不消耗額度。平均的期間沒有固定的長度：同一頁寫突發額度以百分比與分鐘數累積，加上這支工作之後額度持續下降，就代表平均超過了基準。2023-06-29 以前建立的 5 美元方案只有一顆 vCPU（同一頁的〈Previous generation CPU performance〉），單執行緒、耗 CPU 的工作使用率超過 5% 就開始消耗額度。基準使用率較高的方案較貴：1 GB 的 7 美元方案每顆 vCPU 10%。EC2 的 T 系列（T3、T3a、T4g 這類）也是可突發的機型，但預設以 Unlimited 模式啟動，超過基準時不限制 CPU，改為按超用的 vCPU 時數另外計費（[Unlimited mode concepts](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/burstable-performance-instances-unlimited-mode-concepts.html)），用這類主機時，超過基準的後果是帳單增加，而不是變慢。

| 計費項目                                  | 單價（US East (N. Virginia)，2026-12-09 查詢）                                | 每月的免費額度                            |
| ----------------------------------------- | ----------------------------------------------------------------------------- | ----------------------------------------- |
| Lambda 運算（x86）                        | 每 GB-秒 0.0000166667 美元（每月前 60 億 GB-秒）                              | 400,000 GB-秒                             |
| Lambda 請求                               | 每百萬次 0.20 美元                                                            | 100 萬次                                  |
| EventBridge Scheduler 呼叫                | 超過免費額度之後每百萬次 1.00 美元                                            | 1,400 萬次                                |
| CloudWatch Logs，Lambda 的日誌寫入        | 每 GB 0.50 美元（每月前 10 TB）                                               | 5 GB（寫入、封存與 Logs Insights 的掃描） |
| NAT gateway                               | 每小時 0.045 美元，經過的資料每 GB 0.045 美元（定價頁以 US East (Ohio) 為例） | 無                                        |
| Lightsail 0.5 GB 方案（含公開 IPv4 位址） | 每小時 0.00672 美元，每月最多 5 美元                                          | 無                                        |

表中 Lambda、CloudWatch Logs 與 Lightsail 的單價取自 AWS Price List API 的價格檔（`https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/<服務代碼>/current/<區域代碼>/index.json`，服務代碼依序是 `AWSLambda`、`AmazonCloudWatch`、`AmazonLightsail`，區域代碼換成 `ap-northeast-1` 這類代碼就是那個區域的價格）。免費額度取自 [AWS Lambda pricing](https://aws.amazon.com/lambda/pricing/)、[Amazon EventBridge pricing](https://aws.amazon.com/eventbridge/pricing/) 與 [Amazon CloudWatch pricing](https://aws.amazon.com/cloudwatch/pricing/)，NAT gateway 的單價取自 [Amazon VPC pricing](https://aws.amazon.com/vpc/pricing/) 以 US East (Ohio) 計算的例子；N. Virginia 與其他區域的 NAT gateway 單價，在同一個 Price List API 的 `AmazonEC2` 價格檔裡查得到。Lambda 的日誌從 2025-05-01 起改成依每月寫入量分級計價（[Amazon CloudWatch launches tiered pricing and additional destinations for AWS Lambda logs](https://aws.amazon.com/about-aws/whats-new/2025/05/amazon-cloudwatch-tiered-pricing-additional-destinations-aws-lambda-logs/)），表中是用量最少的那一級。函式的架構預設是 x86_64；改成 Arm（Graviton）架構的函式每 GB-秒 0.0000133334 美元，約是 x86 的八成，工作用到只有 x86 版本的原生套件時要先確認有 Arm 版本；兩種架構的 CPU 不同，時間花在 CPU 上的工作，換到 Arm 時要在 Arm 的機器上另外量執行時間。AWS 以每月、跨所有區域合計的用量扣抵免費額度（Amazon EventBridge pricing 的附註；Lambda 的定價頁沒有寫範圍），帳號裡已經有其他函式在用時，留給這支排程工作的額度就少了那些函式用掉的部分。

## 放不進函式的排程工作：執行頻率、單次執行時間、暫存空間、容器與工作讀寫的資料位置

排程工作能否放進 Lambda，由排程與函式執行環境（execution environment）的幾項上限與工作讀寫的資料在哪裡決定；工作超過其中任一項上限，或讀寫的資料只在主機本機時，兩邊沒有費用可以比較。

- **執行頻率**：EventBridge Scheduler 的排程最短每分鐘一次（〈兩種放法各自的計費項目〉）。要比每分鐘更密地執行的工作，排程放不進去；主機的 cron 也排不出來，函式又有單次執行時間的上限，這類工作只能寫成在主機上常駐、自己計時的程式，不在這篇的費用比較範圍裡。
- **單次執行時間**：Lambda 的逾時設定預設 3 秒，最長 1,800 秒（30 分鐘）（[Configure Lambda function timeout](https://docs.aws.amazon.com/lambda/latest/dg/configuration-timeout.html)，2026-12-09 查詢）。一次要跑超過 30 分鐘的工作，在 Lambda 上會在 30 分鐘時被中止。
- **暫存空間**（ephemeral storage）：函式能寫的本機空間是 `/tmp`，可以設在 512 MB 到 10,240 MB 之間（[Lambda quotas](https://docs.aws.amazon.com/lambda/latest/dg/gettingstarted-limits.html)），預設 512 MB，超過 512 MB 的部分按 GB-秒另外計費。工作要在本機展開比 10,240 MB 更大的檔案時放不進去；介於 512 MB 與 10,240 MB 之間時，要調高 `/tmp` 的設定並多付這一項。
- **容器**：函式的執行環境是唯讀的檔案系統、只有 `/tmp` 可寫，函式裡起不了 Docker daemon，執行中要 `docker build` 或 `docker run` 的工作放不進去；這項限制與它的出處寫在 [CI pipeline 的成本面向](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈財務成本：按時間計費、按用量計費、依 job 開關的自架機器與共用既有叢集〉。
- **工作讀寫的資料位置**：工作讀的是主機本機的檔案時（應用程式寫在本機的存取紀錄、SQLite 的資料庫檔），函式讀不到那個檔案。要放進函式，寫檔的服務得先把資料送到物件儲存或資料庫，函式每次執行再取回來，取回的時間算進計費的執行時間。SQLite 的備份腳本讀主機上的資料庫檔，屬於留在主機上的工作；那支備份與還原檢查的排程腳本怎麼寫在 [SQLite 的每日備份與每週還原檢查寫成排程腳本：備份的驗證、送到另一台機器與輪替，以及從 Litestream replica 還原](/backend/01-database/vendors/sqlite/hands-on/scheduled-backup-and-restore-check/)。

碰到單次執行時間、暫存空間或容器上限的工作留在主機上，或改用以容器執行、上限較寬的排程服務（例如 ECS 的排程任務跑在 Fargate 上）；那類服務按 vCPU 與記憶體的時數計費，算法在 [ECS Fargate 成本分析與改善](/devops/infra/05-core-services/ecs-fargate-cost-optimization/) 的〈Fargate 計價模型〉。

## 每次執行的 GB-秒：從主機上量到的執行時間、CPU 時間與最高記憶體推算

一支工作在 Lambda 上每次執行的 GB-秒，等於記憶體設定乘上計費的執行時間，而執行時間又隨記憶體設定配到的 CPU 改變。推算要用到這支工作在主機上實際經過的時間、CPU 時間與最高記憶體：從實際時間與 CPU 時間的比例看得出工作的時間花在 CPU 上還是花在等待上；設定記憶體時，最高記憶體是記憶體設定的下限的依據。

兩支範例工作的這三個量，在 2026-12-09 以 Debian 12（arm64，OrbStack 的虛擬機）、Python 3.11.2 與 GNU time 1.9 量得。**彙總工作**讀一份 300 萬筆、212 MB 的存取紀錄（一行一筆 JSON），算出每個路徑的請求數與 p95 回應時間，寫成一個 JSON 檔：

```python
#!/usr/bin/env python3
# 範例排程工作：讀存取紀錄，算出每個路徑的請求數與 p95 回應時間，寫成一個 JSON 檔
import json, sys
from collections import defaultdict

latency = defaultdict(list)
with open(sys.argv[1]) as f:
    for line in f:
        r = json.loads(line)
        latency[r["path"]].append(r["ms"])

summary = {p: {"count": len(v), "p95_ms": sorted(v)[int(len(v) * 0.95) - 1]}
           for p, v in latency.items()}
with open(sys.argv[2], "w") as f:
    json.dump(summary, f)
```

**取資料工作**依序向外部 API 取三頁資料；實驗裡的 API 是同一台虛擬機上的一支模擬程式，它對每個請求等 2 秒才回應。兩支工作各用 `/usr/bin/time` 執行三次：

```bash
# /usr/bin/time 是 GNU time（Debian 的套件名稱是 time），shell 內建的 time 不支援 -f 與 %M
/usr/bin/time -f "wall=%e user=%U sys=%S maxrss_kb=%M" python3 aggregate.py access.jsonl summary.json
/usr/bin/time -f "wall=%e user=%U sys=%S maxrss_kb=%M" python3 fetch.py
# crontab 那一行含 cd、&&、>> 這類 shell 語法時，整行交給 sh -c（這一行本篇沒有實跑）
/usr/bin/time -f "wall=%e user=%U sys=%S maxrss_kb=%M" sh -c 'cd /srv/app && python3 job.py >> /var/log/job.log 2>&1'
```

`-f` 後面的格式字串裡，`%e` 是實際經過的秒數，`%U` 與 `%S` 是工作在使用者模式（user mode）與核心模式（kernel mode）用掉的 CPU 秒數，`%M` 是工作執行期間最高的常駐記憶體（maxrss，單位 KB）。`aggregate.py` 的兩個引數是輸入的存取紀錄與輸出的彙總檔。量到的實際時間、CPU 時間（`%U` 加 `%S`）與最高記憶體，只有在指令與資料量跟 crontab 裡那一次執行相同時，才對應得上排程時的執行：`/usr/bin/time` 只啟動一支程式，crontab 那一行只是單一程式加引數時直接接在後面；那一行含 `cd`、`&&`、`>>` 這類 shell 語法時，照第三行把整行放進 `sh -c '…'`（第三行的路徑與 `job.py` 是佔位，換成 crontab 裡那一行；crontab 裡寫成 `\%` 的百分號改回 `%`）。這時量到的 CPU 時間與最高記憶體是 `sh` 與它啟動的程式合計：Linux 回報給 `/usr/bin/time` 的資源用量包含已經結束的子程序（getrusage(2) 的 `RUSAGE_CHILDREN` 一項；這是從文件推論，本篇沒有實跑）。兩支範例工作的輸出各取一行：

```text
wall=2.72 user=2.68 sys=0.04 maxrss_kb=135872
wall=6.06 user=0.04 sys=0.01 maxrss_kb=18984
```

彙總工作三次的實際時間是 2.71、2.72 與 3.30 秒，每一次的實際時間都約等於使用者模式加核心模式的 CPU 時間，時間都花在 CPU 上，屬於**耗 CPU 的工作**（CPU-bound）；最高記憶體約 133 MiB。下面推算時取兩次一致的 2.7 秒，換成 3.3 秒時，彙總工作的各個數字同比例增加約兩成。取資料工作三次都是 6.06 秒，CPU 只用了 0.05 秒，其餘 6 秒是等 API 回應的時間，屬於**等待回應的工作**（I/O-bound 的一種，時間花在等對方處理）；最高記憶體約 19 MiB。

兩種工作在 Lambda 上的 GB-秒，從同一個推算得出。推算用的兩個量都從 `/usr/bin/time` 的輸出取：CPU 秒數是 `%U` 加 `%S`，等待秒數是實際時間 `%e` 減去 CPU 秒數。記憶體設定在 1,769 MB 以下時，Lambda 配給的 CPU 跟記憶體設定成正比；單執行緒的工作在記憶體設定 M（GB）下，花在 CPU 上的那一段要「CPU 秒數 × 1.73 ÷ M」秒（1.73 是 1,769 ÷ 1,024，也就是一顆 vCPU 對應的 GB 數），等待的那一段不隨配到的 CPU 改變。計費時間乘上 M 就是：

```text
每次的 GB-秒 ≈ 1.73 × CPU 秒數 ＋ M × 等待秒數      （M 不超過 1.73 GB、工作是單執行緒）
```

CPU 那一項不隨記憶體設定改變，等待那一項跟記憶體設定成正比。CPU 秒數大於實際時間的工作同時用了不只一顆 CPU（多執行緒），這條推算不適用，要部署之後以實際的計費時間為準；部署之前可以先算下限：每用一顆 vCPU 一秒，至少要付 1.73 GB-秒，所以不論記憶體設定多少，每次的 GB-秒至少是 1.73 × CPU 秒數，拿這個下限算出來 Lambda 已經比主機貴時，就不必部署去量。這條推算的依據是 Lambda 文件的「CPU 與記憶體設定成比例、1,769 MB 相當於一顆 vCPU」；下面兩支範例工作、混合的例子、月費表與交叉點的數字都用它，都沒有在 Lambda 上實跑。

- **耗 CPU 的工作**：等待秒數接近 0，GB-秒約是 CPU 秒數的 1.73 倍，不隨記憶體設定改變。彙總工作約 2.7 × 1.73 ≈ 4.7 GB-秒：記憶體設 256 MB 時執行約 19 秒，設 1,769 MB 時約 2.7 秒，費用相同。設定超過 1,769 MB 之後，配到的第二顆 vCPU 單執行緒的工作用不到，執行時間不再縮短，每次的 GB-秒變成 M × CPU 秒數，隨設定增加；最高記憶體加上 runtime 的餘裕超過 1,769 MB 的耗 CPU 工作（例如把幾 GB 的資料載進記憶體再運算）落在這一種。
- **等待回應的工作**：CPU 那一項很小，GB-秒跟記憶體設定成正比。取資料工作設 128 MB 時，那 0.05 秒的 CPU 工作在約 1/14 顆 vCPU 上要約 0.7 秒，執行時間約 6.7 秒，約 0.84 GB-秒；設 1,769 MB 時約 1.73 × 6.06 ≈ 10.5 GB-秒，費用是 128 MB 的 12 倍多，多配的 CPU 在等待時閒置。這裡的等待是等對方處理；時間花在傳輸大量資料、受網路傳輸量限制的工作，Lambda 文件寫加大記憶體設定可以改善網路的瓶頸（Configure Lambda function memory 那一頁），這種等待的長度可能隨設定改變，要部署之後以實際的時間為準。
- **兩種都有的工作**：例如每次 CPU 3 秒、等待 5 秒、最高記憶體 300 MB 的工作，設 384 MB 時約 1.73 × 3 ＋ 0.375 × 5 ≈ 7.1 GB-秒；照耗 CPU 的工作設到 1,769 MB 時約 13.8 GB-秒，費用約是兩倍，多出的是等待時閒置的那一份。

記憶體設定控制配給函式的記憶體，以及按比例配給的 CPU；預設 128 MB，也是最低的設定。[Configure Lambda function memory](https://docs.aws.amazon.com/lambda/latest/dg/configuration-memory.html) 建議 128 MB 只用在轉換事件、把事件轉送給其他 AWS 服務這類簡單的函式。從上面的推算看，記憶體設定的選法是：工作有等待時，取放得下工作的最低值，等待那一項最小；工作幾乎不等待時，在放得下工作的前提下，1,769 MB 以內任一個值的費用相同，取 1,769 MB 時執行時間最短。取資料工作的最高記憶體約 19 MiB，照下一段的算法加上 56 MB 約 75 MB，放得進 128 MB，用預設值的費用最低；這是從費用推論的選法，跟文件建議 128 MB 的用途（簡單的轉送）不同。彙總工作的最高記憶體超過 128 MB，記憶體設定要調高，設到 1,769 MB。

判斷記憶體設定放得下工作時，比的是 Lambda 上的最高記憶體。主機上量到的最高記憶體已經包含 Python 直譯器與工作本身；Lambda 上的最高記憶體，另外加上 runtime（執行階段：Lambda 提供的語言執行環境，Python 的 runtime 包含直譯器，以及負責接收呼叫、把事件交給函式的程式）裡直譯器以外的部分。[Log and monitor Python Lambda functions](https://docs.aws.amazon.com/lambda/latest/dg/python-logging.html) 的範例裡，Lambda 為一支只印出日誌的 Python 函式回報的最高記憶體是 56 MB；這 56 MB 本身就包含直譯器，所以 Lambda 上的最高記憶體比主機上量到的多出不到 56 MB。記憶體設定取主機上量到的最高記憶體再加 56 MB，就放得下這支工作；部署之後，以 `REPORT` 那一行（每次執行結束時 Lambda 寫進日誌的一行，下一段有範例）的 `Max Memory Used` 為準。

這組推算的輸入是主機上量到的 CPU 秒數，而主機的 CPU 跟 Lambda 配給的 vCPU 速度不同（範例在 arm64 的虛擬機上量，推算用 x86 的單價），所以推算出的 GB-秒只到量級。部署之後，每次執行結束時 Lambda 寫進日誌的 `REPORT` 那一行有實際的數字，Log and monitor Python Lambda functions 那一頁的範例（範例 log 記於 2025-08-31）是：

```text
REPORT RequestId: 1c8df7d3-xmpl-46da-9778-518e6eca8125 Duration: 2.75 ms Billed Duration: 117 ms Memory Size: 128 MB Max Memory Used: 56 MB Init Duration: 113.51 ms
```

`Billed Duration` 是計費的執行時間，乘上 `Memory Size` 就是這一次的 GB-秒；`Max Memory Used` 是這一次最高的記憶體用量，用來確認記憶體設定還留有餘裕。這一行的 `Billed Duration` 比 `Duration` 多出的部分是冷啟動的初始化時間，計費方式寫在〈按用量計費省得下錢的條件：冷啟動與重新取得資料的計費、計費的最小單位〉。

## 排程工作的交叉點：損益兩平的使用率隨工作類型、記憶體下限與主機的 CPU 基準使用率的變化，以及免費額度

排程工作的交叉點是兩邊月費相等時的使用率，稱為損益兩平的使用率：它等於按時間計費的每小時單價，除以按用量計費時同一段工作量的價格（交叉點怎麼從兩條成本線推出，見 Break-even Point（損益兩平點）卡；算法沿用 [CI pipeline 的成本面向](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈財務成本：按時間計費、按用量計費、依 job 開關的自架機器與共用既有叢集〉）。這篇的使用率以主機上的時間計：這支工作每月在主機上執行的時數，除以主機計費的時數。分子用的是主機上的時間，所以按用量計費那一側也換算成同一個單位：工作在主機上每執行一小時，同樣的工作量放到 Lambda 上要付的價格（下面稱為 Lambda 每主機小時的價格）。工作在 Lambda 上的執行時間跟主機上不同（128 MB 下較慢、1,769 MB 下差不多），這個差別已經算在每次的 GB-秒裡：

```text
Lambda 每主機小時的價格 ＝（每次的 GB-秒 × 每 GB-秒單價 ＋ 每次的請求費）× 3,600 ÷ 每次在主機上的秒數
損益兩平的使用率       ＝ 主機的每小時單價 ÷ Lambda 每主機小時的價格
```

主機的每小時單價是月費除以那個月計費的時數，Lightsail 0.5 GB 方案是 0.00672 美元；換成別的方案時代進那個方案的單價。每次的 GB-秒照〈每次執行的 GB-秒〉的推算，讀者照那一節的選法取記憶體設定。損益兩平的使用率算出來超過 100% 時，代表工作即使在主機上一刻不停地跑（使用率 100%），放在 Lambda 上仍然比較便宜。兩支範例工作代進去：

- **耗 CPU 的工作**：記憶體設定不超過 1,769 MB 時，每次的 GB-秒約是 CPU 秒數的 1.73 倍，而主機上的秒數約等於 CPU 秒數，所以 Lambda 每主機小時約 1.73 × 0.0000166667 × 3,600 ≈ 0.104 美元，不計 Init 時不隨工作的長短改變，損益兩平的使用率約 0.00672 ÷ 0.104 ≈ 6.5%。這個值的前提是 x86 的單價、Lambda 的一顆 vCPU 跟量測主機的一顆 CPU 速度相當、單執行緒；換成 Arm 的單價而速度相當時約 8.1%；記憶體設定 M 超過 1,769 MB 時，每次的 GB-秒是 M × CPU 秒數，交叉點約 6.5% × 1.73 ÷ M（4 GB 時約 2.8%）；每次只跑零點幾秒、Init 佔比大的工作，交叉點再往下，折算寫在〈按用量計費省得下錢的條件：冷啟動與重新取得資料的計費、計費的最小單位〉。
- **等待回應的工作**：取資料工作在 128 MB 下每次約 0.84 GB-秒，主機上 6.06 秒，Lambda 每主機小時約 0.0084 美元，損益兩平的使用率約 0.00672 ÷ 0.0084 ≈ 80%。128 MB 每小時的單價是 0.0075 美元，直接拿它算會得到約 90%；實際的值比較低，因為那 0.05 秒的 CPU 工作在 128 MB 下拉長到約 0.7 秒，請求費也算在內。

記憶體設定的下限也會讓交叉點改變：一支主要在等待回應、而要把一份大型對照表放進記憶體、需要 1 GB 記憶體設定的工作，CPU 秒數很少時，每次的 GB-秒約是 1 × 等待秒數（每次等 6 秒就是約 6 GB-秒），Lambda 每主機小時約 0.06 美元，不隨等待的長短改變，損益兩平的使用率約 11%，跟耗 CPU 的工作在同一個量級。

兩支範例工作在幾種執行頻率下的月費如下，另加一列每次 CPU 5 秒的耗 CPU 工作。一個月以 30 天計，主機那一側 30 天是 720 × 0.00672 ≈ 4.84 美元（方案的 5 美元是 31 天的上限）；Lambda 用 x86 的單價、含請求費，不含每次約 0.11 秒的 Init（折算寫在〈按用量計費省得下錢的條件：冷啟動與重新取得資料的計費、計費的最小單位〉），EventBridge Scheduler 的呼叫次數都在免費額度內；Lambda 月費那一欄的金額不扣 Lambda 的免費額度，也就是帳號的免費額度已經被其他函式用完時的月費。彙總工作的數字沒有算放進函式之後每次從物件儲存取回存取紀錄的時間，那段時間怎麼折進來寫在〈按用量計費省得下錢的條件〉的重新取得資料那一段：

| 工作與執行頻率                         | 每月執行次數 | 每月 GB-秒 | Lambda 月費（不計免費額度） | 在主機上的使用率 |
| -------------------------------------- | ------------ | ---------- | --------------------------- | ---------------- |
| 彙總工作，每小時一次                   | 720          | 約 3,400   | 約 0.06 美元                | 約 0.08%         |
| 彙總工作，每 5 分鐘一次                | 8,640        | 約 40,300  | 約 0.67 美元                | 約 0.9%          |
| 彙總工作，每分鐘一次                   | 43,200       | 約 201,500 | 約 3.37 美元                | 約 4.5%          |
| 每次 CPU 5 秒的耗 CPU 工作，每分鐘一次 | 43,200       | 約 373,100 | 約 6.23 美元                | 約 8.3%          |
| 取資料工作，每 5 分鐘一次              | 8,640        | 約 7,200   | 約 0.12 美元                | 約 2%            |
| 取資料工作，每分鐘一次                 | 43,200       | 約 36,200  | 約 0.61 美元                | 約 10%           |

兩支範例工作在每分鐘一次（兩邊排程器的最短間隔）時使用率最高：彙總工作約 4.5%、取資料工作約 10%，都低於各自的損益兩平使用率，所以只為它們租主機時，放在 Lambda 上比較便宜，不論執行頻率。每分鐘一次的工作要跨過交叉點，每次在主機上的秒數要超過「交叉點 × 60 秒」：耗 CPU 的工作約 3.9 秒，像取資料工作這樣在 128 MB 下等待回應的工作約 48 秒。每次 CPU 5 秒的那一列使用率約 8.3%，Lambda 的月費約 6.23 美元，超過主機 30 天的 4.84 美元。交叉點兩側的條件、後果與理由如下：

- **主機只為這支排程工作而租，而工作的使用率低於損益兩平的值時**，放在 Lambda 上比較便宜。理由是主機計費的時數裡，工作沒在跑的時間都是閒置；每 5 分鐘跑一次的彙總工作，主機有 99% 以上的時間閒置，Lambda 一個月約 0.67 美元，主機 30 天約 4.84 美元。
- **工作的使用率高於損益兩平的值、而主機在這個使用率下 CPU 不被限制時**，常駐主機比較便宜。理由是 Lambda 每主機小時的價格比主機的每小時單價高：耗 CPU 的工作高約 15 倍（0.104 對 0.00672 美元），使用率超過約 6.5% 之後，Lambda 的月費就超過主機整個月的月費。主機的 CPU 被限制的條件，照〈兩種放法各自的計費項目〉的可突發 CPU 那一段換算：單執行緒、耗 CPU 的工作在 Lightsail 0.5 GB 方案上，使用率加上其他程序的用量長時間平均超過約 10% 時，突發額度逐漸用完。用完之後主機的處理能力低於工作的需求，每次的執行時間拉長到超過排程的間隔，cron 照樣啟動下一次（機制寫在〈放在 Lambda 時運算費以外的費用〉的失敗重試那一段），程序一支支累積。所以單執行緒、耗 CPU 的工作使用率在 6.5% 到約 10% 之間時這台主機比較便宜（每次 CPU 5 秒、每分鐘一次的那一列落在這裡）；超過之後，讀者要把主機換成基準使用率較高的方案（7 美元的 1 GB 方案每顆 vCPU 10%），每小時單價換成那個方案的約 0.0094 美元，交叉點移到約 9%。2023-06-29 以前建立的單顆 vCPU 方案，基準 5% 低於交叉點，沒有這個主機比較便宜的區間。

工作把時間花在 CPU 上還是等待上，以及記憶體設定的下限，讓交叉點改變的幅度比執行頻率大：耗 CPU 的工作約 6.5%、放得進 128 MB 的等待回應工作約 80%，相差十幾倍；要 1 GB 記憶體的等待回應工作，交叉點回到約 11%。這篇的「交叉點」與「損益兩平的使用率」指同一個值。同樣每 5 分鐘跑一次，每次佔滿 CPU 20 秒的工作使用率約 6.7%，已經超過交叉點；每次在 128 MB 下等 20 秒回應的工作離交叉點還很遠。每次處理的資料量隨流量長大時，每次的秒數與使用率跟著增加，原本在交叉點以下的工作會跨過去，單次執行也可能碰到〈放不進函式的排程工作〉的時間或暫存空間上限；所以流量成長幾倍之後，用新量到的 `/usr/bin/time` 數字重算一次交叉點。

有免費額度時，交叉點落在較高的使用率。月費到達主機月費時的執行次數這樣算：

```text
月費到達主機月費時的每月 GB-秒 ＝ 免費額度 ＋ 主機月費 ÷ 每 GB-秒單價
每月的執行次數               ＝ 上一行的 GB-秒 ÷ 每次的 GB-秒
```

彙總工作每次約 4.66 GB-秒（〈每次執行的 GB-秒〉寫的約 4.7），代進去是 (400,000 ＋ 4.84 ÷ 0.0000166667) ÷ 4.66 ≈ 148,000 次，相當於每 17 秒左右一次，比兩邊排程器的最短間隔還密；所以帳號裡沒有其他函式用掉額度時，彙總工作每分鐘跑一次（每月約 201,500 GB-秒）運算費也在免費額度內。換成執行時間，400,000 GB-秒是 1,769 MB 的函式約 64 小時（400,000 ÷ 1.73 ÷ 3,600）。取資料工作每分鐘一次，在 128 MB 下每月只用掉約 36,200 GB-秒。這兩個結果都假設免費額度只被這一支工作用掉，帳號裡的其他函式用掉多少，這支工作就少多少。

## 按用量計費省得下錢的條件：冷啟動與重新取得資料的計費、計費的最小單位

按用量計費要省得下錢，有兩個條件：每件工作的啟動與準備時間比工作本身短很多，計費的最小單位也比工作本身短很多。這兩個條件寫在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈套用框架時的判斷依據〉，推導在同一篇的〈計費方式：把固定的財務成本換成隨用量變化的成本〉。排程工作在這兩個條件上的位置如下。

**啟動與準備時間**：Lambda 收到呼叫而沒有可以重用的執行環境時，先建立執行環境、下載程式碼，再啟動 runtime 與擴充功能（extension），並執行函式程式碼裡位在處理函式（handler：每次呼叫時 Lambda 執行的那個函式）之外的初始化程式碼；這一段是 Init 階段（[Understanding the Lambda execution environment lifecycle](https://docs.aws.amazon.com/lambda/latest/dg/lambda-runtime-environment.html)），整個過程稱為冷啟動（Cold Start）。

Init 的計費從 2025-08-01 起改變：以 ZIP 打包、使用 Lambda 提供的語言 runtime（Python、Node.js 這類）的函式，在沒有預先保留執行環境的一般呼叫時，Init 的時間也算進 `Billed Duration`；容器映像檔、自訂 runtime 與預先保留執行環境的 Provisioned Concurrency 原本就算（[AWS Lambda standardizes billing for INIT Phase](https://aws.amazon.com/blogs/compute/aws-lambda-standardizes-billing-for-init-phase/)）。

排程工作多半每一次都遇到冷啟動。呼叫結束之後，Lambda 會保留執行環境一段時間給下一次呼叫重用，保留多久文件沒有寫明；Lambda 另外每隔幾小時終止執行環境（[Understanding the Lambda execution environment lifecycle](https://docs.aws.amazon.com/lambda/latest/dg/lambda-runtime-environment.html)）。所以讀者估算每小時或每天執行一次的排程工作的費用時，把每一次都當成冷啟動。

Init 的長度隨函式程式碼在處理函式之外載入的模組、套件與建立的連線增加。〈每次執行的 GB-秒：從主機上量到的執行時間、CPU 時間與最高記憶體推算〉那一節的 `REPORT` 範例裡，Init 約 114 毫秒，跟彙總工作的 2.7 到 19 秒相比不到 5%；一支每次只執行 200 毫秒的工作，Init 會讓計費的時間多出一半以上。那個範例是一支只印出日誌的 Python 函式，函式程式碼載入的套件多時 Init 更長，讀者自己的函式以 `REPORT` 的 `Init Duration` 為準；部署之前，Python 的工作可以在主機上用 `python3 -X importtime -c 'import <工作的主模組>'` 量載入各個模組花的時間（輸出印在 stderr），再加上建立資料庫連線的時間來估。工作的輸出沒有人在固定的時間等著讀時，冷啟動多出的時間對排程工作的影響只在費用上，多等的一百多毫秒不構成等待成本；下游在固定時間讀它的輸出時（上班前要產出的報表），多出的時間要算進排程的提前量。

排程工作的準備時間還包括重新取得資料與狀態的時間：主機上一直留著、函式每次執行都要重新取得的本機資料檔、建立好的資料庫連線、下載過的快取。彙總工作在主機上直接讀本機的 212 MB 存取紀錄；放進函式時，每次執行要先從物件儲存取回這份檔案，取回的時間屬於等待，照〈每次執行的 GB-秒〉的推算按「記憶體設定 × 等待秒數」算進 GB-秒。這種等待受網路傳輸量限制，Lambda 在低記憶體設定下分到的頻寬可能比主機少，所以部署之前在主機上從同一個物件儲存下載這份檔案一次量到的時間是下限，部署之後以 `REPORT` 的 `Duration` 為準；傳輸時間隨記憶體設定縮短時，「記憶體設定 × 等待秒數」大致不變，取最低值不會比較貴。彙總工作因此變成兩種都有的工作，記憶體設定改取放得下工作的最低值，不再設到 1,769 MB。放得下的值要重量：函式版本多了取回檔案的程式（Python 的 AWS SDK 這類套件）與下載的緩衝，主機上量到的 133 MiB 不含這一段，把下載那一段連同工作一起用 `/usr/bin/time` 量 `%M`，再加 56 MB；檔案以串流寫進 `/tmp` 時，212 MB 的檔案放得進預設 512 MB 的 `/tmp`，整份讀進記憶體時，記憶體設定要再多 212 MB。這篇其餘各處算彙總工作時（月費表、交叉點、下面的 Init 折算、逾時），用的是不含取回時間的 1,769 MB 與 2.7 秒，取回的時間要照這一段另外加。

**計費的最小單位**：Lambda 的執行時間以 1 毫秒為單位進位，對幾秒到幾分鐘的排程工作，進位多出的費用可以忽略。這一點跟 [CI pipeline 的成本面向](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 那一篇的 CI runner（執行 CI 工作的機器）不同：那裡每個 CI 工作（job）的計費時間進位到整分鐘，一個 job 跑 10 秒也按 1 分鐘計費。

啟動與準備時間對交叉點的影響可以折算：每次的準備時間（Init 加上重新取得資料的時間）p 秒也按記憶體設定計費，每次的 GB-秒多出「記憶體設定 × p」，損益兩平的使用率跟著乘上「每次的 GB-秒 ÷（每次的 GB-秒 ＋ 記憶體設定 × p）」。彙總工作在 1,769 MB 下、不計取回存取紀錄的時間，只加上約 0.11 秒的 Init，這個比值約 0.96，交叉點從 6.5% 降到約 6.2%；一支每次只跑 200 毫秒的耗 CPU 工作，加上同樣的 Init，比值約 0.64，交叉點降到約 4.1%。所以啟動與準備時間不比工作本身短很多時，後果是交叉點落在更低的使用率，使用率比交叉點低的工作放在 Lambda 上仍然比較便宜：每小時一次、每次 200 毫秒的工作加上 Init，一個月的運算費不到 1 美分。每次執行幾秒以上、不必每次重新取得大量資料的排程工作，啟動與準備時間與計費的最小單位都比工作本身短很多，交叉點幾乎不動。

## 放在 Lambda 時運算費以外的費用：日誌、連外網的 NAT gateway、流出流量、失敗重試與逾時，以及排程寫錯

排程工作放在 Lambda 時，除了運算費與請求費，日誌、NAT gateway、流出流量、失敗重試與逾時的費用也跟著工作的寫法與網路配置變化，大小可能超過運算費本身；排程運算式寫錯時，所有按次數計的費用一起成倍增加。

**日誌**：Lambda 預設把函式每次執行的輸出寫進 CloudWatch Logs 的 `/aws/lambda/<函式名稱>` 日誌群組（[Sending Lambda function logs to CloudWatch Logs](https://docs.aws.amazon.com/lambda/latest/dg/monitoring-cloudwatchlogs.html)），寫入量每 GB 0.50 美元。在主機上逐筆印出進度或除錯訊息不花錢，同樣的輸出搬到函式之後按 GB 計費：一支每 5 分鐘執行一次、每次印出 1 MB 的工作，一個月寫入約 8.4 GB（1 GB 以 1,024 MB 計），約 4.2 美元（帳號每月 5 GB 的免費額度沒被用掉時約 1.7 美元），跟 Lightsail 方案的月費相當。工作每次印出多少，在主機上用 `<工作的指令> 2>&1 | wc -c` 量得到（Lambda 的日誌同時收標準輸出與標準錯誤，所以 `2>&1` 把兩者一起算）；Lambda 每次呼叫另外寫 `START`、`END` 與 `REPORT` 幾行。同一支工作放在主機上時，輸出寫進本機的 log 檔或由 cron 寄信，佔用的是主機的磁碟空間，不按 GB 計費。

**連外網的 NAT gateway**：Lambda 函式預設在 Lambda 管理的網路裡執行，連得到網際網路。函式要存取帳號自己 VPC 裡的資源（私有子網路裡的資料庫）時要接上那個 VPC，接上之後函式的對外連線要經過私有子網路的 NAT gateway 才連得到網際網路，接在公有子網路也連不到（[Enable internet access for VPC-connected Lambda functions](https://docs.aws.amazon.com/lambda/latest/dg/configuration-vpc-internet.html)）。NAT gateway 每小時 0.045 美元，一個月照定價頁的算法以 730 小時計約 33 美元，另外每 GB 經過的資料 0.045 美元；Enable internet access for VPC-connected Lambda functions 那一頁建議每個可用區域各建一個以提高可用性，兩個可用區域就是約 66 美元。一支要讀私有資料庫、又要呼叫外部 API 的排程工作，為它新建 NAT gateway 時，函式那一側多了一筆比 Lightsail 方案貴好幾倍的固定費用，NAT gateway 用的公開 IPv4 位址另外按小時計費。只連 S3 的流量不必經過 NAT gateway：VPC 裡建一個 S3 的 gateway endpoint，連 S3 不經過 NAT，gateway endpoint 本身不另外收費（[Gateway endpoints](https://docs.aws.amazon.com/vpc/latest/privatelink/gateway-endpoints.html)），所以函式只為了從 S3 取回資料而接上 VPC 時，這一筆固定費用不會出現。主機那一側也要連得到那個資料庫：Lightsail 在帳號的 VPC 之外，只能跟那個區域的預設 VPC 建 VPC peering（[Set up Amazon VPC peering to work with AWS resources outside of Lightsail](https://docs.aws.amazon.com/lightsail/latest/userguide/lightsail-how-to-set-up-vpc-peering-with-aws-resources.html)），資料庫在其他 VPC 時，改用那個 VPC 公有子網路裡的小型 EC2；有公開 IP、放在公有子網路的主機，連外網的流量不經過 NAT gateway，所以這時常駐主機那一側比較便宜。VPC 裡已經有其他服務在用的 NAT gateway 時，這支工作增加的只有每 GB 的處理費。NAT gateway 這類帳單上容易漏看的費用，另見 [計費模式理解](/devops/operations/08-cost-management/billing-models/) 的〈隱藏成本：帳單上的意外〉。

**流出流量**：函式跟區域外（網際網路或其他區域）之間傳輸的資料，按 EC2 的資料傳輸單價計費；同一個區域裡跟 S3、DynamoDB 這類服務之間的傳輸不收費（[AWS Lambda pricing](https://aws.amazon.com/lambda/pricing/) 的資料傳輸說明）。範例的兩支工作只送出幾 KB 的結果、從同區域的 S3 取回檔案，這一項接近零；每次把大檔案送到區域外的工作，用「每次送出的量 × 每月次數 × 單價」估。從 S3 取回檔案另外有按請求次數計的 GET 請求費，每月執行幾萬次時才看得出來，單價在 S3 的定價頁。

**失敗重試與逾時**：EventBridge Scheduler 以非同步方式呼叫 Lambda（[Invoke a Lambda function on a schedule](https://docs.aws.amazon.com/lambda/latest/dg/with-eventbridge-scheduler.html)），呼叫的一方把事件交給 Lambda 排進佇列就返回，不等函式執行完。非同步呼叫的函式回傳錯誤時（逾時也算），Lambda 預設再執行兩次，第一次重試前等 1 分鐘，第二次前等 2 分鐘（[Configuring error handling for asynchronous invocation](https://docs.aws.amazon.com/lambda/latest/dg/invocation-async-error-handling.html)），每一次都計費；重試次數與間隔的一般設計見 Retry Policy 卡。一支掛住、每次都跑到逾時的工作，一次排程就計費三次逾時的長度：記憶體設 1,769 MB、逾時設到最長的 1,800 秒時，一次排程約 9,300 GB-秒、約 0.16 美元，每 5 分鐘一次、一天 288 次就是約 45 美元。工作掛住的常見形態是外部 API 停止回應，而工作的 HTTP 客戶端沒有設逾時，每一次都等到 Lambda 的逾時才被中止。這筆費用不會在排程那一側留下錯誤：EventBridge Scheduler 把事件交給 Lambda 排進佇列就返回，對它來說每一次呼叫都成功；費用要等帳單的費用資料更新之後才看得到，延遲多久寫在 [租用雲端主機之前的費用規劃](/devops/operations/08-cost-management/spend-planning-before-renting/) 的〈費用訊號的延遲：從資源建立到扣款〉，已經計費的部分收不回來。同一支工作在主機的 cron 上掛住時，cron 不重試，帳單上沒有多出的費用。cron 每分鐘檢查一次各個排程、時間到了就啟動，不看上一次啟動的程序還在不在（Debian 的 cron(8) man page；這裡沒有實跑），所以下一次的排程時間到了，cron 照樣再啟動一次，掛住的程序一個個累積，佔著主機的記憶體，卡在迴圈裡的也佔著 CPU；cron 那一篇在 [cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/) 的〈排程本身停掉時的心跳：curl 的 -f、-m 10 與 -sS〉寫了同一個機制下每個週期多一支程序的情形。EventBridge Scheduler 同樣不等上一次執行結束：上一次的執行跑過排程間隔時，下一次照樣呼叫，兩次在 Lambda 上並行，每一次都計費，也各佔一個並行執行數。

逾時設定控制一次執行最長能跑多久，跑到這個長度時 Lambda 中止這一次執行並當成錯誤；預設 3 秒（[Configure Lambda function timeout](https://docs.aws.amazon.com/lambda/latest/dg/configuration-timeout.html)）。那一頁沒有說明 3 秒這個預設值服務的情境；從機制推論，3 秒內就結束的函式維持預設值時，一次掛住的執行最多計費 3 秒，逾時越短，掛住時計費的時間就越短。逾時設成 T 秒時，一次掛住的排程最多計費三次 T 秒；平常的執行時間超過 T 時，正常的那一次也會被當成錯誤中止，再被重試。取資料工作在 128 MB 下約 6.7 秒，每一次都超過預設的 3 秒，維持預設值時每一次排程都會逾時、重試三次後失敗。彙總工作在 1,769 MB 下約 2.7 秒、慢的那一次約 3.3 秒（不計取回存取紀錄的時間），維持 3 秒時，像 3.3 秒那一次的執行會逾時，重試時跑回 2.7 秒而成功，不會留下失敗事件，只有那一次的計費變成兩倍、輸出晚 1 分鐘以上。所以這兩支工作的逾時都要高於平常的執行時間，至少高過 `REPORT` 裡量到的最長 `Duration`；部署之前還沒有 `REPORT` 可讀，用〈每次執行的 GB-秒〉推算的 Lambda 執行時間估（取資料工作約 6.7 秒、彙總工作約 2.7 到 3.3 秒，加上取回存取紀錄的時間）。取多少餘裕是掛住時的費用上限與偶爾變慢就被重試之間的取捨：這篇的範例取推算時間的兩倍左右，取資料工作 15 秒、彙總工作（不含取回）10 秒，掛住時一次排程最多計費三次這個長度；逾時越接近 1,800 秒，掛住時的費用越接近上面一天約 45 美元的情形。

重試的次數也可以調低（Configuring error handling for asynchronous invocation 那一頁）；那一頁同樣沒有說明預設兩次重試服務的情境，從機制推論，外部 API 短暫回錯誤時，重試的那一次可能成功。重試設成 0 次時，失敗的那一次只計費一次，也不會因為重試而把同一批資料寫入兩次；工作本身已經有自己的重試，或失敗後重跑會重複寫入時，這個設定比較合適。同一頁也寫了，非同步佇列本身可能把同一個事件交給函式不只一次（重複投遞，見 Duplicate Delivery 卡），所以重試設成 0 次之後，同一個事件執行兩次時工作寫入的結果仍要正確（見 Idempotency 卡）：覆寫同一個檔或同一列的工作（範例的彙總工作覆寫同一個 JSON 檔）執行兩次結果相同；附加資料列、寄出通知、呼叫外部建單的工作會重複一次。重試用完仍然失敗的事件，Lambda 預設會丟棄，要保留下來得另外設定存放失敗事件的 dead-letter queue，或失敗時的送達目的地（on-failure destination，同一頁）。那一頁沒有說明預設丟棄服務的情境；從機制推論，每次執行都覆寫成最新狀態的工作（範例的兩支工作），漏掉的一次會被下一次補上，丟棄不造成資料缺漏；每次處理一段不重複資料的工作（某一天的帳），漏掉的那一次不會自己補回，這類工作要設存放失敗事件的地方。

排程運算式寫錯時，費用跟著執行次數成倍增加：本來要每小時一次的工作寫成每分鐘一次，執行次數變成 60 倍。按用量計費的帳單沒有固定的上限，排程寫錯、重試與掛住這幾種用量突增，在帳單上的防護（預算門檻、配額與停損）寫在 [租用雲端主機之前的費用規劃：費用訊號的延遲、停止之前的最大超支、扣款的信用卡額度、配額與預算門檻的計算，以及停損停到哪一層](/devops/operations/08-cost-management/spend-planning-before-renting/)。

## 已經有常駐主機時的成本：財務面向的邊際成本，以及資源成本與故障面

已經有一台常駐主機在跑服務時，排程工作放在那台主機的 cron 上，帳單不會多出任何一筆費用：主機的月費已經算在服務的帳上，這支工作在財務面向的邊際成本接近零，〈排程工作的交叉點：損益兩平的使用率隨工作類型、記憶體下限與主機的 CPU 基準使用率的變化，以及免費額度〉那一節的損益兩平值在這個情形不適用。條件是主機在工作執行的那段時間有足夠的空閒記憶體與 CPU：彙總工作執行時佔一顆 CPU 約 2.7 秒、記憶體約 133 MiB，在 Lightsail 0.5 GB 的方案上約是全部記憶體的四分之一。判斷空閒容量足夠的材料有兩項。記憶體：服務在尖峰時的可用記憶體（`free` 輸出的 `available` 欄）是否大於工作的最高記憶體再留一些餘裕；cron 在同一分鐘啟動所有排在這一分鐘的工作（cron(8)），`crontab -l` 與 `/etc/cron.d` 裡時間欄相同的各行同時執行時，最高記憶體要加總起來比，錯開到不同分鐘就各算各的。CPU：主機是 Lightsail 這類可突發的方案時，照〈兩種放法各自的計費項目〉的可突發 CPU 那一段換算，主控台 CPU 使用率圖表上服務原本的平均使用率，加上這支工作平均佔用每顆 vCPU 的部分之後，是否仍低於方案每顆 vCPU 的基準使用率（0.5 GB 方案是 5%），以及突發額度是否持續下降。主機是 EC2 T 系列的 Unlimited 模式時，超過基準的部分按超用的 vCPU 時數計費，這時這支工作的財務邊際成本不是零。

這時財務成本接近零，要付的是資源成本與故障面的風險（資源成本是機器的記憶體、CPU 這類容量被佔用，故障面是一個元件失效時受影響的範圍；兩個面向的定義在 [技術的成本面向與降低手段](/devops/cost-dimensions/cost-dimensions-framework/) 的〈成本的面向：每一種成本是哪一種活動的消耗、由誰承擔、用什麼單位量〉與〈故障面與責任：大小的來源與管理後果的方式〉）。工作執行的那幾秒，同一台主機上的服務能用的 CPU 與記憶體變少，回應可能變慢。在 Lightsail 這類額度用完就回到基準的方案上，平均使用率超過基準的後果比這更大，而且延後出現：先前累積的突發額度用完之前看不出差別，用完之後整台主機能用的 CPU 回到基準，服務在排程工作沒在跑的時段也一樣變慢，要等平均使用率降回基準以下、額度重新累積才恢復。這種變慢不產生錯誤輸出，排程工作也照常結束，cron 只在工作有輸出時寄信（[cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/) 的〈cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO〉），所以 cron 的信不會提醒這件事；恢復的做法是換成基準使用率較高的方案，多出的月費就是下面的升級差額。空閒的記憶體不夠時，核心的 OOM killer 會挑一個程序結束，被挑中的可能是服務本身（見 [OOM Killer and Exit Code 137（OOM killer 與退出碼 137）](/linux/dotfile/knowledge-cards/oom-exit-code-137/) 卡）。主機停機時，排程工作跟著停，這支工作的執行紀錄不再出現，主機上也沒有程式發出通知，偵測要靠主機以外的心跳服務（heartbeat monitoring：工作每次成功時送出一個請求，超過預期的間隔沒收到就通知的外部服務；概念見 Dead Man's Switch（心跳監看）卡），心跳的接法寫在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。同一種情形也出現在 [CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈財務成本：按時間計費、按用量計費、依 job 開關的自架機器與共用既有叢集〉：已經有 Kubernetes 叢集時，Actions Runner Controller 在財務面向的邊際成本接近零，建置尖峰佔用的是正式服務的容量。

讀者要為這支工作把主機加大規格時（記憶體不夠、CPU 基準使用率不夠，要換成大一級的方案），兩個方案的月費差額（下面稱為升級差額）算在這支工作的帳上，交叉點的比較改成升級差額對 Lambda 的月費。

## 排程工作從主機的 cron 換到 Lambda 加 EventBridge Scheduler 降低與帶進的成本

排程工作從主機的 cron 換到 Lambda 加 EventBridge Scheduler，在每一個成本面向上降低或帶進的項目如下；面向的劃分與每個面向消耗的是什麼，照 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈成本的面向：每一種成本是哪一種活動的消耗、由誰承擔、用什麼單位量〉。財務成本、知識成本與重複與遺忘成本三列的「降低」，以主機只為這支工作而租、換過去之後退租為前提（主機留著跑其他排程時，cron 的環境與寄信設定照樣要維護）；資源成本那一列的「降低」，以主機上還有其他服務、只把這支工作搬走為前提：

| 成本面向       | 從主機的 cron 換到 Lambda 加 EventBridge Scheduler 帶來的變化                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 財務成本       | 降低與帶進都有。降低：只為這支工作租的主機月費換成按 GB-秒與請求數計費，使用率低於損益兩平的值時費用較低；帳號裡沒有其他函式用掉免費額度時，範例的兩支工作每分鐘執行一次，運算費仍在免費額度內。帶進：費用隨執行次數、記憶體設定、日誌量與重試增加，沒有固定的上限；函式要接上 VPC 又要連外網時，新建的 NAT gateway 是一筆按小時計費的固定費用。已經有主機而有空閒容量時，換過去不降低財務成本                                                                                                                                                                                                                                                                           |
| 資源成本       | 降低：工作執行時不再佔用主機的 CPU 與記憶體，主機上的其他服務不再跟它搶資源，可突發方案的 CPU 額度也不再被它消耗。函式那一側的記憶體與 CPU 由記憶體設定決定，用量直接換算成財務成本                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| 知識成本       | 降低與帶進都有。降低：不必再處理 cron 交給工作的環境（`PATH`、`SHELL`，以及 crontab 指令行裡的 `%` 被換成換行）與主機的寄信設定。帶進：要懂函式的執行角色要給哪些 IAM 權限、EventBridge Scheduler 的排程運算式、記憶體設定與 CPU 的比例、非同步呼叫的重試與逾時、部署套件怎麼打包                                                                                                                                                                                                                                                                                                                                                                                        |
| 重複與遺忘成本 | 降低與帶進都有。降低：不必再為這支工作維護主機的作業系統更新與 cron 的設定。帶進：Lambda 的語言 runtime 有預定的停止支援日期，那個日期之後一段時間先不能建立、再不能更新使用它的函式（[Lambda runtimes](https://docs.aws.amazon.com/lambda/latest/dg/lambda-runtimes.html)），函式要定期改用新的 runtime 重新部署；已經部署的函式在停止支援之後仍照常執行，卡住的是下一次修改，要先換 runtime 才部署得了修正                                                                                                                                                                                                                                                             |
| 可見性成本     | 降低與帶進都有。降低：每次執行的計費時間、記憶體用量與冷啟動時間寫在 `REPORT` 那一行，費用的組成看得到。帶進：主機上 cron 寄出的失敗通知與心跳要換成 CloudWatch 的告警；非同步呼叫重試用完的失敗事件，沒有設 dead-letter queue 或失敗時的送達目的地就被丟棄；日誌可能要 5 到 10 分鐘才出現在 CloudWatch Logs（Sending Lambda function logs to CloudWatch Logs 那一頁）                                                                                                                                                                                                                                                                                                   |
| 等待成本       | 工作的輸出沒有人在固定時間等著讀時不適用：冷啟動多出的時間只反映在計費的時間上。下游在固定時間讀它的輸出時，冷啟動的一百多毫秒與失敗重試的 1 到 3 分鐘要算進排程的提前量                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| 協作成本       | 不適用：修改這支工作的人數與修改的方式由工作本身決定，不隨它放在主機還是函式上改變                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| 故障面與責任   | 降低與帶進都有。降低：主機停機、記憶體不夠被 OOM killer 結束、cron 本身停掉，這幾種失效不再讓這支工作停止執行。帶進：工作依賴 Lambda 與 EventBridge Scheduler 在那個區域的服務，那一層的失效由 AWS 排除，帳號這一側只能等它恢復；同一個帳號在一個區域的函式共用並行執行數（concurrent executions）的上限（預設 1,000，[Lambda quotas](https://docs.aws.amazon.com/lambda/latest/dg/gettingstarted-limits.html)），帳號在同一個區域還有接對外流量的函式時，流量尖峰把並行數用滿，這支工作的呼叫會被限流（throttling），被限流的事件回到佇列、預設最長重試 6 小時，超過就被丟棄（Configuring error handling for asynchronous invocation 那一頁）；用量突增直接反映在帳單上 |

整理起來，主機只為這支工作而租、工作的使用率低於損益兩平的值時，排程工作換到 Lambda 之後，財務成本、主機那一側的資源成本與故障面的風險都降低了；帶進了用量突增時沒有上限的帳單、函式那一側的知識成本，以及要重新建立的失敗通知。已經有一台有空閒容量的主機時，財務成本降不下來，兩邊的取捨變成主機那一側的資源成本與故障面的風險，對上函式那一側的知識與可見性成本。

## 延伸閱讀：交叉點的推法、費用失控的防護、規模交叉、主機上的排程與成本面向的框架

- 兩條成本線的交叉點、免費分鐘數與已經有叢集時的邊際成本，在 CI runner 上的推法：[CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈財務成本：按時間計費、按用量計費、依 job 開關的自架機器與共用既有叢集〉。
- 排程寫錯、重試與掛住讓按用量計費的費用突增時，預算門檻、配額與停損怎麼設：[租用雲端主機之前的費用規劃：費用訊號的延遲、停止之前的最大超支、扣款的信用卡額度、配額與預算門檻的計算，以及停損停到哪一層](/devops/operations/08-cost-management/spend-planning-before-renting/)。
- 自架與商業方案的固定成本與隨規模增加的成本，在哪個規模交叉：[自架 vs 雲端的成本交叉點](/devops/operations/08-cost-management/self-hosted-vs-cloud/)。
- 排程工作留在主機上時，失敗的通知與排程停掉時的偵測：[cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。
- 財務以外的面向與各面向的降低手段：[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/)。
