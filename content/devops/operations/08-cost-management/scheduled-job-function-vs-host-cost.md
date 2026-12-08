---
title: "排程工作在無伺服器函式與常駐主機上的費用：交叉點、冷啟動與計費單位、執行時間上限，以及已經有主機時的邊際成本"
slug: "scheduled-job-function-vs-host-cost"
date: 2026-12-09
description: "一支排程工作放在 AWS Lambda 加 EventBridge Scheduler 與放在常駐主機的 cron 上，兩邊的月費怎麼算：每次執行的 GB-秒怎麼從主機上量到的執行時間、CPU 時間與最高記憶體推出來，損益兩平的使用率隨工作耗 CPU 或等待回應而不同，冷啟動的計費、日誌、NAT gateway 與失敗重試帶進的費用，放不進函式的工作，以及已經有主機時成本移到資源與故障面"
weight: 7
draft: true
tags: ["devops", "cost-management", "serverless", "lambda", "cron", "crossover"]
---

這篇比較一支排程工作（每天的彙總、每小時的同步、每幾分鐘向外部服務取一次資料）放在無伺服器函式與放在常駐主機的 cron 上的費用，函式以 AWS Lambda 加 EventBridge Scheduler 為例。內容依序是：兩邊各自按什麼計費；哪些工作放不進函式（單次執行時間、暫存空間、容器與工作讀寫的資料所在的位置）；從主機上量到的執行時間、CPU 時間與最高記憶體推算每次執行的 GB-秒；交叉點，也就是損益兩平的使用率在耗 CPU 的工作與等待回應的工作上各落在哪裡、有免費額度時落在哪裡；冷啟動的計費與計費的最小單位；函式那一側跟著計費的日誌、NAT gateway 與失敗重試；已經有常駐主機時，放在主機上的財務邊際成本，以及移到資源與故障面的成本；最後逐面向整理排程工作換到函式上降低與帶進的成本。

交叉點的算法沿用 [CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈財務成本：按時間計費、按用量計費、依 job 開關的自架機器與共用既有叢集〉，這篇把它套在排程工作上。按時間與按用量兩種收費維度在帳單上的樣子在 [計費模式理解](/devops/operations/08-cost-management/billing-models/)；按用量計費的費用失控防護（預算門檻、配額與停損）在 [租用雲端主機之前的費用規劃：費用訊號的延遲、停止之前的最大超支、扣款的信用卡額度、配額與預算門檻的計算，以及停損停到哪一層](/devops/operations/08-cost-management/spend-planning-before-renting/)；函式的打包、版本與回退在 [Serverless function 版本、事件來源與回復流程](/devops/ci/serverless-deploy/function-version-event-flow/)；cron 工作失敗時的通知與排程停掉時的偵測在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、交給工作的環境與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。文中的單價是 2026-12-09 從 AWS Price List API 取得的 US East (N. Virginia) 價格，換成別的區域或日後調價時數字會變，讀者把自己的單價代進同一個算法。函式的程式寫法、長工作拆成多段的編排、以容器執行的排程服務、Kubernetes 的 CronJob 與 GitHub Actions 的排程觸發不在這篇。

## 兩種放法各自的計費項目：Lambda 的 GB-秒與請求數、常駐主機的計費時數

Lambda 函式的費用由兩項組成：每次呼叫的請求費，以及執行時間乘上記憶體設定的運算費。運算費的單位是 GB-秒：記憶體設定 1 GB 的函式執行 1 秒算 1 GB-秒，設定 128 MB（0.125 GB）的函式執行 8 秒也算 1 GB-秒。計費的執行時間以毫秒為單位、不足 1 毫秒進位（[AWS Lambda standardizes billing for INIT Phase](https://aws.amazon.com/blogs/compute/aws-lambda-standardizes-billing-for-init-phase/)）。記憶體設定可以在 128 MB 到 10,240 MB 之間以 1 MB 為單位調整，Lambda 依記憶體設定按比例配給 CPU，設定 1,769 MB 時相當於一顆虛擬 CPU（vCPU）（[Configure Lambda function memory](https://docs.aws.amazon.com/lambda/latest/dg/configuration-memory.html)）。所以記憶體設定同時決定每毫秒的單價與工作分到的 CPU，之後各節的推算都從這一點出發。EventBridge Scheduler 依排程運算式（固定間隔或 cron 運算式）呼叫函式，按呼叫次數另外計費。

常駐主機按時間計費，計費的時數跟主機上有沒有工作在跑無關。這篇拿來比較的主機是 Amazon Lightsail 含公開 IPv4 位址的 0.5 GB 方案（2 vCPU、20 GB SSD），每小時 0.00672 美元，每月最多 5 美元。

| 計費項目                                  | 單價（US East (N. Virginia)，2026-12-09 查詢）                                | 每月的免費額度                            |
| ----------------------------------------- | ----------------------------------------------------------------------------- | ----------------------------------------- |
| Lambda 運算（x86）                        | 每 GB-秒 0.0000166667 美元（每月前 60 億 GB-秒）                              | 400,000 GB-秒                             |
| Lambda 請求                               | 每百萬次 0.20 美元                                                            | 100 萬次                                  |
| EventBridge Scheduler 呼叫                | 超過免費額度之後每百萬次 1.00 美元                                            | 1,400 萬次                                |
| CloudWatch Logs，Lambda 的日誌寫入        | 每 GB 0.50 美元（每月前 10 TB）                                               | 5 GB（寫入、封存與 Logs Insights 的掃描） |
| NAT gateway                               | 每小時 0.045 美元，經過的資料每 GB 0.045 美元（定價頁以 US East (Ohio) 為例） | 無                                        |
| Lightsail 0.5 GB 方案（含公開 IPv4 位址） | 每小時 0.00672 美元，每月最多 5 美元                                          | 無                                        |

表中 Lambda、CloudWatch Logs 與 Lightsail 的單價取自 AWS Price List API 的價格檔（`https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/<服務代碼>/current/<區域代碼>/index.json`，服務代碼依序是 `AWSLambda`、`AmazonCloudWatch`、`AmazonLightsail`，區域代碼換成 `ap-northeast-1` 這類代碼就是那個區域的價格）。免費額度取自 [AWS Lambda pricing](https://aws.amazon.com/lambda/pricing/)、[Amazon EventBridge pricing](https://aws.amazon.com/eventbridge/pricing/) 與 [Amazon CloudWatch pricing](https://aws.amazon.com/cloudwatch/pricing/)，NAT gateway 的單價取自 [Amazon VPC pricing](https://aws.amazon.com/vpc/pricing/)。Lambda 的日誌從 2025-05-01 起改成依每月寫入量分級計價（[Amazon CloudWatch launches tiered pricing and additional destinations for AWS Lambda logs](https://aws.amazon.com/about-aws/whats-new/2025/05/amazon-cloudwatch-tiered-pricing-additional-destinations-aws-lambda-logs/)），表中是用量最少的那一級。Arm（Graviton）架構的函式每 GB-秒 0.0000133334 美元，約是 x86 的八成；兩種架構的 CPU 不同，耗 CPU 的工作在 Arm 上的執行時間要另外量。免費額度算的是整個帳號每月的用量，帳號裡已經有其他函式在用時，留給這支排程工作的額度就少了那些函式用掉的部分。

## 放不進函式的排程工作：單次執行時間、暫存空間、容器與工作讀寫的資料位置

一支排程工作放不放得進 Lambda，由函式執行環境的幾項上限與工作讀寫的資料在哪裡決定；這幾項不成立時，兩邊沒有費用可以比較。

- **單次執行時間**：Lambda 的逾時設定預設 3 秒，最長 1,800 秒（30 分鐘）（[Configure Lambda function timeout](https://docs.aws.amazon.com/lambda/latest/dg/configuration-timeout.html)，2026-12-09 查詢）。一次要跑超過 30 分鐘的工作，在 Lambda 上會在 30 分鐘時被中止。
- **暫存空間**：函式能寫的本機空間是 `/tmp`，可以設在 512 MB 到 10,240 MB 之間（[Lambda quotas](https://docs.aws.amazon.com/lambda/latest/dg/gettingstarted-limits.html)），超過 512 MB 的部分按 GB-秒另外計費。工作要在本機展開比這更大的檔案時放不進去。
- **容器**：函式的執行環境是唯讀的檔案系統、只有 `/tmp` 可寫，函式裡起不了 Docker daemon，執行中要 `docker build` 或 `docker run` 的工作放不進去；這項限制與它的出處寫在 CI pipeline 那一篇的〈財務成本〉。
- **工作讀寫的資料位置**：工作讀的是主機本機的檔案時（應用程式寫在本機的存取紀錄、SQLite 的資料庫檔），函式讀不到那個檔案。要放進函式，寫檔的服務得先把資料送到物件儲存或資料庫，函式每次執行再取回來，取回的時間算進計費的執行時間。SQLite 的備份腳本讀主機上的資料庫檔，屬於留在主機上的工作，見 [SQLite 的每日備份與每週還原檢查寫成排程腳本：備份的驗證、送到另一台機器與輪替，以及從 Litestream replica 還原](/backend/01-database/vendors/sqlite/hands-on/scheduled-backup-and-restore-check/)。

碰到這幾項上限的工作留在主機上，或改用以容器執行、上限較寬的排程服務；以容器執行的排程服務計費方式跟 Lambda 不同，這篇沒有涵蓋。

## 每次執行的 GB-秒：從主機上量到的執行時間、CPU 時間與最高記憶體推算

一支工作在 Lambda 上每次執行的 GB-秒，等於記憶體設定乘上計費的執行時間，而執行時間又隨記憶體設定配到的 CPU 改變。推算要用到這支工作在主機上實際經過的時間、CPU 時間與最高記憶體：實際時間與 CPU 時間的比例分得出工作的時間花在 CPU 上還是花在等待上，最高記憶體決定記憶體設定的下限。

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

**取資料工作**依序向外部 API 取三頁資料；實驗裡的 API 是同一台虛擬機上的一支模擬程式，每個請求等 2 秒才回應。兩支工作各用 `/usr/bin/time` 執行三次：

```bash
# /usr/bin/time 是 GNU time（Debian 的套件名稱是 time），shell 內建的 time 不支援 -f 與 %M
/usr/bin/time -f "wall=%e user=%U sys=%S maxrss_kb=%M" python3 aggregate.py access.jsonl summary.json
/usr/bin/time -f "wall=%e user=%U sys=%S maxrss_kb=%M" python3 fetch.py
```

`-f` 後面的格式字串裡，`%e` 是實際經過的秒數，`%U` 與 `%S` 是工作在使用者態與核心態用掉的 CPU 秒數，`%M` 是工作執行期間最高的常駐記憶體（KB）。`aggregate.py` 的兩個引數是輸入的存取紀錄與輸出的彙總檔。量讀者自己的工作時，`/usr/bin/time -f "…"` 後面接的是那支工作在 crontab 裡的指令，資料量取工作平常處理的量，量到的三個值才對應得上排程時的執行。兩支工作的輸出各取一行：

```text
wall=2.72 user=2.68 sys=0.04 maxrss_kb=135872
wall=6.06 user=0.04 sys=0.01 maxrss_kb=18984
```

彙總工作三次的實際時間是 2.71、2.72 與 3.30 秒，每一次的實際時間都等於使用者態加核心態的 CPU 時間，時間都花在 CPU 上，屬於**耗 CPU 的工作**（CPU-bound）；最高記憶體約 133 MiB。取資料工作三次都是 6.06 秒，CPU 只用了 0.05 秒，其餘 6 秒在等 API 回應，屬於**等待回應的工作**（I/O-bound 的一種，時間花在等網路回應）；最高記憶體約 19 MiB。兩種工作在 Lambda 上的 GB-秒算法不同：

- **耗 CPU 的工作**：記憶體設定在 1,769 MB 以下時，設定減半，配到的 CPU 也減半，單執行緒的工作執行時間約加倍，GB-秒因此大致不變，約為主機上的 CPU 秒數乘以 1,769 ÷ 1,024，也就是約 1.73 倍。彙總工作約 2.7 × 1.73 ≈ 4.7 GB-秒：記憶體設 256 MB 時執行約 19 秒，設 1,769 MB 時約 2.7 秒，費用相同。設定超過 1,769 MB 之後，配到的第二顆 vCPU 單執行緒的工作用不到，執行時間不再縮短，GB-秒隨設定增加。這組推算從 Lambda 文件「CPU 與記憶體設定成比例、1,769 MB 相當於一顆 vCPU」推出，沒有在 Lambda 上實跑。
- **等待回應的工作**：等待的時間不隨 CPU 縮短，執行時間接近主機上的實際時間，GB-秒跟記憶體設定成正比。取資料工作設 128 MB 時，那 0.05 秒的 CPU 工作在約 1/14 顆 vCPU 上要約 0.7 秒，執行時間約 6.7 秒，約 0.84 GB-秒；設 1,769 MB 時約 1.73 × 6.06 ≈ 10.5 GB-秒，費用是 128 MB 的 12 倍多，多配的 CPU 在等待時閒置。

記憶體設定控制配給函式的記憶體，以及按比例配給的 CPU；預設 128 MB，也是最低的設定（[Configure Lambda function memory](https://docs.aws.amazon.com/lambda/latest/dg/configuration-memory.html)）。那一頁沒有說明這個預設值服務的情境；從計費方式推論，128 MB 每毫秒的單價最低，記憶體放得下、時間大多花在等待的工作，用預設值的費用最低，取資料工作屬於這一種。彙總工作的最高記憶體超過 128 MB，要調高；它耗 CPU，在 1,769 MB 以內 GB-秒大致不隨設定改變，所以設到 1,769 MB 時執行時間最短而費用相同。記憶體設定的下限要比主機上量到的最高記憶體多留 Lambda runtime 本身的用量：主機上量到的是 Python 直譯器加工作本身，Lambda 回報的最高記憶體另外含 runtime，[Log and monitor Python Lambda functions](https://docs.aws.amazon.com/lambda/latest/dg/python-logging.html) 的範例裡，一支只印出日誌的 Python 函式回報 56 MB。

這組推算的輸入是主機上量到的 CPU 秒數，而主機的 CPU 跟 Lambda 配給的 vCPU 速度不同，所以推算出的 GB-秒只到量級。部署之後，每次執行結束時 Lambda 寫進日誌的 `REPORT` 那一行有實際的數字，Log and monitor Python Lambda functions 那一頁的範例是：

```text
REPORT RequestId: 1c8df7d3-xmpl-46da-9778-518e6eca8125 Duration: 2.75 ms Billed Duration: 117 ms Memory Size: 128 MB Max Memory Used: 56 MB Init Duration: 113.51 ms
```

`Billed Duration` 是計費的執行時間，乘上 `Memory Size` 就是這一次的 GB-秒；`Max Memory Used` 是這一次最高的記憶體用量，用來確認記憶體設定還留有餘裕。這一行的 `Billed Duration` 比 `Duration` 多出的部分是冷啟動的初始化時間，計費方式寫在〈按用量計費要成立的條件：冷啟動的計費與計費的最小單位〉。

## 排程工作的交叉點：耗 CPU 與等待回應的工作各自的損益兩平使用率，以及免費額度

排程工作的交叉點沿用 CI pipeline 那一篇的推法：損益兩平的使用率等於按時間計費的每小時單價，除以按用量計費每實際執行一小時的價格（兩條成本線怎麼推出交叉點，見 Break-even Point（損益兩平點）卡）。排程工作的使用率是這支工作每月在主機上執行的時數，除以主機計費的時數。Lambda 每實際執行一小時的價格是記憶體設定（GB）× 3,600 × 每 GB-秒的單價，x86 每 GB 每小時約 0.06 美元。跟主機的每小時單價相比時，記憶體設定取能讓工作在 Lambda 上的執行時間跟在主機上相近的值，而這個值隨工作的類型不同：

- **耗 CPU 的工作**：在主機上佔滿一顆 CPU 的工作，在 Lambda 上要 1,769 MB（一顆 vCPU）才跑得一樣快，每實際執行一小時約 0.104 美元。Lightsail 0.5 GB 方案每小時 0.00672 美元，損益兩平的使用率約 0.00672 ÷ 0.104 ≈ 6.5%。
- **等待回應的工作**：在 Lambda 上 128 MB 就跑得跟主機上差不多快，每實際執行一小時約 0.0075 美元，損益兩平的使用率約 0.00672 ÷ 0.0075 ≈ 90%。

兩支範例工作在幾種執行頻率下的月費如下。一個月以 30 天計，Lambda 用 x86 的單價、含請求費，EventBridge Scheduler 的呼叫次數都在免費額度內；Lambda 月費那一欄不計 Lambda 的免費額度，也就是帳號的免費額度已經被其他函式用完時的月費：

| 工作與執行頻率                 | 每月執行次數 | 每月 GB-秒 | Lambda 月費（不計免費額度） | 在主機上的使用率 |
| ------------------------------ | ------------ | ---------- | --------------------------- | ---------------- |
| 彙總工作，每小時一次           | 720          | 約 3,400   | 約 0.06 美元                | 約 0.08%         |
| 彙總工作，每 5 分鐘一次        | 8,640        | 約 40,300  | 約 0.67 美元                | 約 0.9%          |
| 彙總工作，每分鐘一次           | 43,200       | 約 201,500 | 約 3.37 美元                | 約 4.5%          |
| 彙總工作，每 40 秒一次         | 64,800       | 約 302,300 | 約 5.05 美元                | 約 6.8%          |
| 取資料工作，每 5 分鐘一次      | 8,640        | 約 7,200   | 約 0.12 美元                | 約 2%            |
| 取資料工作，一次結束就接下一次 | 約 387,000   | 約 324,000 | 約 5.48 美元                | 約 91%           |

彙總工作每 40 秒執行一次時，Lambda 的月費約 5.05 美元，跟 Lightsail 方案的 5 美元相當，這時的使用率約 6.8%，對得上前面算出的 6.5%。取資料工作一次結束就接下一次、執行一整個月時，Lambda 的月費約 5.48 美元，使用率約 91%，同樣對得上 90%。交叉點兩側的條件、後果與理由如下：

- **主機只為這支排程工作而租，而工作的使用率低於損益兩平的值時**，放在 Lambda 上比較便宜。理由是主機計費的時數裡，工作沒在跑的時間都是閒置；每 5 分鐘跑一次的彙總工作，主機有 99% 以上的時間閒置，Lambda 一個月約 0.67 美元，主機 5 美元。
- **工作的使用率高於損益兩平的值時**，常駐主機比較便宜。理由是 Lambda 每實際執行一小時的價格比主機的每小時單價高：耗 CPU 的工作差約 15 倍（0.104 對 0.00672 美元），使用率超過約 6.5% 之後，Lambda 按實際執行時數計的月費就超過主機整個月的月費。
- **工作的類型比執行頻率更影響交叉點的位置**：耗 CPU 的工作約 6.5%、等待回應的工作約 90%，兩者差了十幾倍。同樣每 5 分鐘跑一次，每次佔滿 CPU 20 秒的工作已經超過交叉點（使用率約 6.7%），每次等 20 秒回應的工作離交叉點還很遠。

有免費額度時，交叉點落在較高的使用率。每月 400,000 GB-秒換算成 1,769 MB 的函式，約 64 小時的執行時間，所以帳號裡沒有其他函式用掉額度時，彙總工作要每 17 秒左右執行一次，月費才會到 5 美元。128 MB 的函式一整個月不停地執行也只用掉約 324,000 GB-秒，取資料工作即使一次接一次地跑，運算費也在免費額度內。這兩個結果都以免費額度只給這一支工作用為前提，帳號裡的其他函式用掉多少，這支工作就少多少。

## 按用量計費要成立的條件：冷啟動的計費與計費的最小單位

[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈計費方式：把固定的財務成本換成隨用量變化的成本〉寫了按用量計費要省得下錢的兩個條件：每件工作的啟動與準備時間比工作本身短很多，計費的最小單位也比工作本身短很多。排程工作在這兩個條件上的位置如下。

**啟動與準備時間**：Lambda 收到呼叫而沒有可以重用的執行環境時，要下載程式碼、建立執行環境，再執行函式裡處理函式以外的初始化程式碼（Init 階段），這段稱為冷啟動（Cold Start）。從 2025-08-01 起，以 ZIP 打包、使用 Lambda 提供的語言 runtime（Python、Node.js 這類）的函式，在沒有預先保留執行環境的一般呼叫時，Init 的時間也算進 `Billed Duration`；容器映像檔、自訂 runtime 與預先保留執行環境的 Provisioned Concurrency 原本就算（[AWS Lambda standardizes billing for INIT Phase](https://aws.amazon.com/blogs/compute/aws-lambda-standardizes-billing-for-init-phase/)）。呼叫結束之後，Lambda 會保留執行環境一段時間給下一次呼叫重用，文件沒有寫明保留多久，而且每隔幾小時會終止執行環境（[Understanding the Lambda execution environment lifecycle](https://docs.aws.amazon.com/lambda/latest/dg/lambda-runtime-environment.html)），所以每小時或每天執行一次的排程工作，估算時把每一次都當成冷啟動。〈每次執行的 GB-秒：從主機上量到的執行時間、CPU 時間與最高記憶體推算〉那一節的 `REPORT` 範例裡，Init 約 114 毫秒，跟彙總工作的 2.7 到 19 秒相比不到 5%；一支每次只執行 200 毫秒的工作，Init 會讓計費的時間多出一半以上。冷啟動多出的時間對排程工作的影響只在費用上：沒有人在等排程工作回應，多等的一百多毫秒不構成等待成本。

排程工作的準備時間還包括主機上一直留著、函式每次執行都要重新取得的資料與狀態：本機的資料檔、建立好的資料庫連線、下載過的快取。彙總工作在主機上直接讀本機的 212 MB 存取紀錄；放進函式時，每次執行要先從物件儲存取回這份檔案，取回的時間乘上記憶體設定，同樣算進 GB-秒。

**計費的最小單位**：Lambda 的執行時間以 1 毫秒為單位進位，對幾秒到幾分鐘的排程工作，進位多出的費用可以忽略。這一點跟 CI pipeline 那一篇的 runner 不同：那裡每個 job 進位到整分鐘，一個 job 跑 10 秒也付 1 分鐘。

所以每次執行幾秒以上、不必每次重新取得大量資料的排程工作，兩個條件都成立。不成立的是每次只跑幾百毫秒、Init 跟工作本身差不多長的工作，以及每次都要重新取得大量資料、取回的時間比處理還長的工作。

## 函式那一側跟著計費的項目：日誌、連外網的 NAT gateway 與失敗重試

函式那一側除了運算費與請求費，日誌、NAT gateway 與失敗重試的費用也跟著工作的寫法與網路配置變化，大小可能超過運算費本身。

**日誌**：Lambda 預設把函式每次執行的輸出寫進 CloudWatch Logs 的 `/aws/lambda/<函式名稱>` 日誌群組（[Sending Lambda function logs to CloudWatch Logs](https://docs.aws.amazon.com/lambda/latest/dg/monitoring-cloudwatchlogs.html)），寫入量每 GB 0.50 美元。一支每 5 分鐘執行一次、每次印出 1 MB 的工作，一個月寫入約 8.4 GB，約 4.2 美元（帳號每月 5 GB 的免費額度沒被用掉時約 1.7 美元），跟 Lightsail 方案的月費相當。同一支工作放在主機上時，輸出寫進本機的 log 檔或由 cron 寄信，佔用的是主機的磁碟空間，不按 GB 計費。

**連外網的 NAT gateway**：Lambda 函式預設在 Lambda 管理的網路裡執行，連得到網際網路。函式要存取自己 VPC 裡的資源（私有子網路裡的資料庫）時要接上那個 VPC，接上之後函式要經過私有子網路的 NAT gateway 才連得到網際網路，接在公有子網路也連不到（[Enable internet access for VPC-connected Lambda functions](https://docs.aws.amazon.com/lambda/latest/dg/configuration-vpc-internet.html)）。NAT gateway 每小時 0.045 美元，一個月 730 小時約 33 美元，另外每 GB 經過的資料 0.045 美元；那一頁建議每個可用區域各建一個以提高可用性，兩個可用區域就是約 66 美元。一支要讀私有資料庫、又要呼叫外部 API 的排程工作，為它新建 NAT gateway 時，函式那一側多了一筆比 Lightsail 方案貴好幾倍的固定費用，這時常駐主機那一側比較便宜；VPC 裡已經有其他服務在用的 NAT gateway 時，這支工作增加的只有每 GB 的處理費。

**失敗重試與逾時**：EventBridge Scheduler 以非同步方式呼叫 Lambda（[Invoke a Lambda function on a schedule](https://docs.aws.amazon.com/lambda/latest/dg/with-eventbridge-scheduler.html)），呼叫的一方把事件交給 Lambda 排進佇列就返回，不等函式執行完。非同步呼叫的函式回傳錯誤時（逾時也算），Lambda 預設再執行兩次，第一次重試前等 1 分鐘，第二次前等 2 分鐘（[Configuring error handling for asynchronous invocation](https://docs.aws.amazon.com/lambda/latest/dg/invocation-async-error-handling.html)），每一次都計費。一支掛住、每次都跑到逾時的工作，一次排程就計費三次逾時的長度：記憶體設 1,769 MB、逾時設到最長的 1,800 秒時，一次排程約 9,300 GB-秒、約 0.16 美元，每 5 分鐘一次、一天 288 次就是約 45 美元。同一支工作在主機的 cron 上掛住時，cron 不重試，帳單上沒有多出的費用；下一次的排程時間到了，cron 照樣再啟動一次，掛住的程序一個個累積，佔著主機的 CPU 與記憶體。

逾時設定控制一次執行最長能跑多久，跑到這個長度時 Lambda 中止這一次執行並當成錯誤；預設 3 秒（[Configure Lambda function timeout](https://docs.aws.amazon.com/lambda/latest/dg/configuration-timeout.html)）。那一頁沒有說明 3 秒這個預設值服務的情境；從機制推論，逾時越短，一次掛住的執行最多計費的時間就越短。彙總工作在 1,769 MB 下約 2.7 秒，取資料工作在 128 MB 下約 6.7 秒，都超過 3 秒，所以要把逾時調高；調到比 `REPORT` 裡平常的 `Duration` 多一些、而不是直接調到 1,800 秒，掛住時的費用就停在那個長度乘以三次。重試的次數也可以調低（Configuring error handling for asynchronous invocation 那一頁）；那一頁同樣沒有說明預設兩次重試服務的情境，從機制推論，外部 API 短暫回錯誤這類暫時性的失敗，會在重試時成功。工作本身已經有自己的重試，或失敗後重跑會把同一批資料寫入兩次時，把重試調成 0 次，失敗的那一次只計費一次，也不會重複寫入。重試用完仍然失敗的事件，Lambda 會丟棄，要保留下來得另外設定存放失敗事件的 dead-letter queue，或失敗時的送達目的地（同一頁）。

排程運算式寫錯時，費用跟著執行次數成倍增加：本來要每小時一次的工作寫成每分鐘一次，執行次數變成 60 倍。按用量計費的帳單沒有固定的上限，排程寫錯、重試與掛住這幾種用量突增，在帳單上的防護（預算門檻、配額與停損）寫在 [租用雲端主機之前的費用規劃：費用訊號的延遲、停止之前的最大超支、扣款的信用卡額度、配額與預算門檻的計算，以及停損停到哪一層](/devops/operations/08-cost-management/spend-planning-before-renting/)。

## 已經有常駐主機時的成本：財務面向的邊際成本，以及資源與故障面

已經有一台常駐主機在跑服務時，排程工作放在那台主機的 cron 上，帳單不會多出任何一筆費用：主機的月費已經算在服務的帳上，這支工作在財務面向的邊際成本接近零，〈排程工作的交叉點：耗 CPU 與等待回應的工作各自的損益兩平使用率，以及免費額度〉那一節算出的損益兩平值在這個情形不適用。條件是主機在工作執行的那段時間有足夠的空閒記憶體與 CPU：彙總工作執行時佔一顆 CPU 約 2.7 秒、記憶體約 133 MiB，在 Lightsail 0.5 GB 的方案上約是全部記憶體的四分之一。

這時成本移到資源與故障面。工作執行的那幾秒，同一台主機上的服務能用的 CPU 與記憶體變少，回應可能變慢；空閒的記憶體不夠時，核心的 OOM killer 會挑一個程序結束，被挑中的可能是服務本身（見 [OOM Killer and Exit Code 137（OOM killer 與退出碼 137）](/linux/dotfile/knowledge-cards/oom-exit-code-137/) 卡）。主機停機時，排程工作跟著停，而且沒有任何紀錄，偵測要靠主機以外的心跳服務；cron 交給工作的環境（`PATH`、`SHELL`）也跟登入時不同，這兩項寫在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、交給工作的環境與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。[CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈財務成本：按時間計費、按用量計費、依 job 開關的自架機器與共用既有叢集〉寫過同一種情形：已經有 Kubernetes 叢集時，Actions Runner Controller 在財務面向的邊際成本接近零，建置尖峰佔用的是正式服務的容量。

主機要為這支工作加大規格時（記憶體不夠、要換成大一級的方案），加大的那部分月費算在這支工作的帳上，交叉點的比較改成加大的月費對 Lambda 的月費。

## 排程工作從主機的 cron 換到 Lambda 加 EventBridge Scheduler 降低與帶進的成本

[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的每一個成本面向上，排程工作從主機的 cron 換到 Lambda 加 EventBridge Scheduler 降低或帶進的項目如下：

| 成本面向       | 從主機的 cron 換到 Lambda 加 EventBridge Scheduler 帶來的變化                                                                                                                                                                                                                                                                                                                                          |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 財務成本       | 降低與帶進都有。降低：只為這支工作租的主機月費換成按 GB-秒與請求數計費，使用率低於損益兩平的值時費用較低，常常落在免費額度內。帶進：費用隨執行次數、記憶體設定、日誌量與重試增加，沒有固定的上限；函式要接上 VPC 又要連外網時，新建的 NAT gateway 是一筆按小時計費的固定費用。已經有主機而有空閒容量時，換過去不降低財務成本                                                                           |
| 資源成本       | 降低：工作執行時不再佔用主機的 CPU 與記憶體，主機上的服務不再跟它搶資源。函式那一側的記憶體與 CPU 由記憶體設定決定，用量直接換算成財務成本                                                                                                                                                                                                                                                             |
| 知識成本       | 降低與帶進都有。降低：不必再處理 cron 交給工作的環境（`PATH`、`SHELL`、百分號）與主機的寄信設定。帶進：要懂函式的執行角色要給哪些 IAM 權限、EventBridge Scheduler 的排程運算式、記憶體設定與 CPU 的比例、非同步呼叫的重試與逾時、部署套件怎麼打包                                                                                                                                                      |
| 重複與遺忘成本 | 降低與帶進都有。降低：不必再為這支工作維護主機的作業系統更新與 cron 的設定。帶進：Lambda 的語言 runtime 有預定的停止支援日期，那個日期之後一段時間先不能建立、再不能更新使用它的函式（[Lambda runtimes](https://docs.aws.amazon.com/lambda/latest/dg/lambda-runtimes.html)），函式要定期改用新的 runtime 重新部署                                                                                      |
| 可見性成本     | 降低與帶進都有。降低：每次執行的計費時間、記憶體用量與冷啟動時間寫在 `REPORT` 那一行，費用的組成看得到。帶進：主機上 cron 寄出的失敗通知與心跳要換成 CloudWatch 的告警；非同步呼叫重試用完的失敗事件，沒有設 dead-letter queue 或失敗時的送達目的地就被丟棄；日誌可能要 5 到 10 分鐘才出現在 CloudWatch Logs（Sending Lambda function logs to CloudWatch Logs 那一頁）                                 |
| 等待成本       | 不適用：排程工作沒有人在等它完成，冷啟動多出的時間只反映在計費的時間上                                                                                                                                                                                                                                                                                                                                 |
| 協作成本       | 不適用：這篇比較的是一支工作放在哪裡，修改這支工作的人數與修改的方式不隨放法改變                                                                                                                                                                                                                                                                                                                       |
| 故障面與責任   | 降低與帶進都有。降低：主機停機、記憶體不夠被 OOM killer 結束、cron 本身停掉，這幾種失效不再讓這支工作停止執行。帶進：工作依賴 Lambda 與 EventBridge Scheduler 在那個區域的服務；同一個帳號在一個區域的函式共用並行執行數的上限（預設 1,000，[Lambda quotas](https://docs.aws.amazon.com/lambda/latest/dg/gettingstarted-limits.html)），其他函式用滿時這支工作的呼叫會被限流；用量突增直接反映在帳單上 |

整理起來，排程工作換到 Lambda 之後，只為這支工作租主機時的財務成本，以及主機那一側的資源與故障面都降低了；帶進了用量突增時沒有上限的帳單、函式那一側的知識成本，以及要重新建立的失敗通知。已經有一台有空閒容量的主機時，財務成本降不下來，兩邊的取捨變成主機那一側的資源與故障面，對上函式那一側的知識與可見性成本。

## 延伸閱讀：共用的固定成本、費用失控的防護、規模交叉與主機上的排程

- 兩條成本線的交叉點、免費分鐘數與已經有叢集時的邊際成本，在 CI runner 上的推法：[CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈財務成本：按時間計費、按用量計費、依 job 開關的自架機器與共用既有叢集〉。
- 排程寫錯、重試與掛住讓按用量計費的費用突增時，預算門檻、配額與停損怎麼設：[租用雲端主機之前的費用規劃：費用訊號的延遲、停止之前的最大超支、扣款的信用卡額度、配額與預算門檻的計算，以及停損停到哪一層](/devops/operations/08-cost-management/spend-planning-before-renting/)。
- 固定成本與隨規模增加的成本，換成自架與商業方案時在哪個規模交叉：[自架 vs 雲端的成本交叉點](/devops/operations/08-cost-management/self-hosted-vs-cloud/)。
- 排程工作留在主機上時，失敗的通知與排程停掉時的偵測：[cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、交給工作的環境與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。
- 財務以外的面向與各面向的降低手段：[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/)。
