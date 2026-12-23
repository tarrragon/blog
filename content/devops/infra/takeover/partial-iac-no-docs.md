---
title: "有半套 IaC 但文件缺失的環境接管"
date: 2026-06-26
description: "IaC 覆蓋不完整、部分資源在 state 外、文件缺失的環境怎麼盤點差距、修復 state 健康、收斂 drift 並重建文件"
weight: 3
tags: ["infra", "takeover", "terraform", "drift", "state"]
aliases: ["/infra/takeover/partial-iac-no-docs/"]
---

接手一個有半套 IaC 的環境，比接手全手動的環境更難處理。全手動環境的規則簡單：所有東西都在 Console，逐一盤點就好。半套 IaC 的環境則有兩套真相並存 — 有些資源由程式碼管理、有些是手動加的、有些曾經由程式碼管理但後來被手動改過。`terraform plan` 跑出來一長串 diff，哪些是該收進來的手動變更、哪些是該回退的設定漂移、哪些資源根本不在 state 裡，都要逐一判斷。在搞清楚這些之前，任何 `apply` 都可能覆蓋正在服務客戶的設定。

本篇的操作流程從盤點差距開始，經過 state 健康檢查、drift 收斂、文件重建，到最後排出收斂的優先序。每一步都在不影響線上服務的前提下進行。

## state 與現實的差距盤點

盤點的第一步是跑 `terraform plan` 但不 apply — plan 的輸出列出已納管資源的宣告值跟雲端之間的差距。不在 state 裡的資源、多加的獨立規則與部分沒宣告的設定不會列出，查法在 [雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回](/devops/infra/07-infra-as-pr/console-changes-in-plan-and-apply/) 的〈定期檢查 plan 不列的改動〉。

```bash
terraform plan -no-color > plan-baseline-$(date +%Y%m%d).txt
```

把這份輸出存進 repo，它是接手時的基線快照。之後每一次收斂動作的效果都用「跟這份基線比少了幾項 diff」來衡量。

### 三類 diff 的判讀

plan 輸出的每一項 diff 歸屬三類，各自的風險等級與處理方式不同：

| diff 類型 | plan 標記             | 含義                                              | 風險 | 處理方式                                                                                                                              |
| --------- | --------------------- | ------------------------------------------------- | ---- | ------------------------------------------------------------------------------------------------------------------------------------- |
| 要改      | `~` (update in-place) | 資源存在於 state 與雲端，但屬性不一致             | 中   | 逐項判斷是採納手動變更還是回退                                                                                                        |
| 要建      | `+` (create)          | 資源在程式碼裡，但雲端不存在，或 state 沒有記錄它 | 中   | 先到雲端與稽核紀錄確認是哪一種：前人寫了沒 apply、有人在 Console 刪掉了它，或它在雲端但沒有 import；再決定 apply、刪掉程式碼或 import |
| 要刪      | `-` (destroy)         | 資源在 state 裡，而程式碼已經沒有它               | 高   | 絕對不要盲目 apply — 先確認資源是否仍在使用                                                                                           |

「要刪」是最危險的一類。常見成因是前人在程式碼裡移除了某段 HCL 但沒跑 apply（雲端資源還在、state 記得它）。先確認該資源是否仍被服務依賴，再決定是從 state 移除（`terraform state rm`）還是補回 HCL。

另一個需要留意的標記是 `-/+`（forces replacement）— 它代表 Terraform 判定這個屬性的變更無法原地更新，必須先刪除再重建。對 stateful 資源（RDS、EBS volume）來說這等於資料遺失，在接手階段看到這個標記要先暫停、查清楚是哪個屬性觸發了 replacement。

## 哪些資源在 state 裡、哪些不在

`terraform state list` 列出所有被 IaC 管理的資源。配合 `terraform show -json` 可以取得更結構化的 managed resource 摘要：

```bash
# state 裡有什麼（清單）
terraform state list > managed-resources.txt

# state 裡有什麼（類型 + 雲端的 ID，含子模組，排除只讀取的 data 區塊）
terraform show -json | jq -r '.values.root_module | recurse(.child_modules[]?)
  | .resources[]? | select(.mode == "managed") | [.type, .values.id] | @tsv' > managed-ids.tsv
```

跟雲端的清單比對時用 `managed-ids.tsv`：`state list` 印的是程式碼裡的名稱（`aws_security_group.web`），跟下面 AWS CLI 列出的 ID 對不起來。

但 state 只是一份已知的清單 — 雲端上可能還有大量不在這份清單裡的資源。用 CLI 列舉雲端資源跟 state 做比對：

```bash

# 雲端上有什麼（以 EC2 + RDS + SG 為例）
# RDS 取 DbiResourceId：state 裡 aws_db_instance 的 id 是 db- 開頭的資源 ID，不是資料庫的名稱
aws ec2 describe-instances --query 'Reservations[].Instances[].InstanceId' --output text > cloud-ec2.txt
aws rds describe-db-instances --query 'DBInstances[].DbiResourceId' --output text > cloud-rds.txt
aws ec2 describe-security-groups --query 'SecurityGroups[].GroupId' --output text > cloud-sg.txt
```

用這兩份清單做比對，分成三類：

| 類別   | 定義                 | 下一步                                                                                         |
| ------ | -------------------- | ---------------------------------------------------------------------------------------------- |
| 已管理 | state 裡有、雲端也有 | 處理 drift（上一節的 diff）                                                                    |
| 未管理 | 雲端有、state 裡沒有 | 評估是否需要 import                                                                            |
| 孤兒   | state 裡有、雲端沒有 | 決定重建就 apply，不要它就刪掉程式碼裡的宣告；plan 直接報 NotFound 時才用 `terraform state rm` |

未管理的資源需要逐一判斷：這個資源是前人刻意排除在 IaC 外的（例如一個還在實驗的測試機），還是應該納管但漏了？判斷依據是它的角色 — security group、IAM role、VPC 這類地基資源應該優先 import；一台跑完就該關的測試 EC2 可以暫時留在手動。完整的條件與留在手動時要補的紀錄，在 [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/) 的〈寫進 IaC 或留在主控台的條件〉。

手動比對 state list 與 CLI 輸出的效率有限，driftctl（現由 Snyk 維護、開源）可以自動掃描雲端資源與 Terraform state 的差異，一次列出所有 unmanaged resource。它跟 `terraform plan` 的差別在於 plan 只看已管理資源的 drift，driftctl 同時涵蓋根本不在 state 裡的資源。兩者互補：先用 driftctl 產出完整的 unmanaged 清單，再用 plan 處理已管理資源的 drift。

## state 的健康檢查

state 本身的存放方式決定了後續所有操作的安全性。接手後第一件事是確認 state 的健康狀態。

### 存放位置

```bash
# 查看 backend 設定
grep -A 10 'backend' *.tf
```

如果 backend 是 `local`（或沒有 backend 設定），state 檔只存在某台機器的磁碟上。這代表如果有第二個人從自己的機器跑 `apply`，兩人會用不同版本的 state 互相覆蓋。把 state 搬到 remote backend（S3 + DynamoDB lock）是接手後的第一優先事項，做法見[IaC 工具選型與 state 地基](/devops/infra/01-minimal-iac/iac-tool-state-backend/)。

### 加密與版本控制

如果 state 已經在 S3，確認三件事：

```bash
# bucket 有沒有 versioning
aws s3api get-bucket-versioning --bucket <state-bucket>

# bucket 有沒有加密
aws s3api get-bucket-encryption --bucket <state-bucket>

# 有沒有 lock table
aws dynamodb describe-table --table-name <lock-table> 2>/dev/null
```

versioning 沒開的話，一次壞掉的 apply 寫壞 state 就回不去了。加密沒開的話，state 裡的敏感值（資料庫密碼、private key 輸出）以明文存在 S3。

### state 裡的敏感值

state 檔經常包含不該暴露的值。確認 state 有沒有在 Git 歷史裡：

```bash
git log --all --diff-filter=A -- '*.tfstate' '*.tfstate.backup'
```

如果命中，代表 state 曾經被推進 repo。此時 Git 歷史裡的敏感值已經無法徹底清除（`git filter-branch` 或 `git filter-repo` 可以嘗試，但無法保證所有 clone 都更新）。務實的處理是：列出 state 裡的敏感值，全部輪替。

```bash
# 用 jq 從 state JSON 撈敏感值候選
terraform show -json | jq -r '
  [.. | objects | to_entries[] |
   select(.key | test("password|secret|key|token"; "i"))] |
  unique_by(.key) | .[] | "\(.key): \(.value)"
' 2>/dev/null
```

這個 jq 查詢會遞迴掃描 state JSON 裡所有欄位名稱含 password / secret / key / token 的值。命中的每一筆都要確認是否為真實密鑰、是否需要輪替。

## drift 收斂策略

盤點完差距、確認 state 健康之後，逐項收斂 drift。對 plan 輸出的每一項 diff 做一個二選一的決定：採納手動變更（改 HCL 去符合現實），或回退到程式碼版本（讓下一次 apply 把現實改回來）。

### 採納 vs 回退的判斷

多數 drift 應該採納。前人在 Console 手動改設定通常有一個操作理由（即使沒有記錄下來）— 加了一條 security group 規則可能是為了讓某個新服務連進來，改了 RDS 的 `max_connections` 可能是為了解決連線數不足。在沒有充分理解這些改動的背景之前，回退它們等於撤銷一個可能正在支撐服務運作的設定。

回退適用的情境是：drift 明顯是誤操作（例如 `0.0.0.0/0` 打開了不該打開的埠）、或 drift 的屬性是有標準答案的（例如 S3 的 `block_public_access` 被關掉了）。

### 操作步驟

```bash
# 1. 先存下 state 記錄與雲端現況的差異：它列得出一部分一般 plan 不列的改動
terraform plan -refresh-only -no-color > refresh-only-diff.txt

# 2. 跑一次 plan，存下程式碼與雲端的差異
terraform plan -no-color > plan-diff.txt

# 3. 對兩份輸出裡的 diff 逐項處理
#    採納：改 HCL 讓程式碼跟現實一致，多加的獨立規則另外用 import → plan 確認沒有差異
#    回退：plan 列出的，不改 HCL、讓 apply 改回 → 先確認影響
#          只出現在 refresh-only 輸出的，apply 不會動它，在 Console 改回
```

只出現在 refresh-only 輸出的項目，處理完之後 plan 本來就不列，要到雲端再查一次現況確認。

第一步要在任何一次 `apply` 之前做，寫成 `terraform apply -refresh-only` 的也算。`apply -refresh-only` 不會改動雲端資源，但它把手動變更「記進」state；多加的獨立規則、程式碼沒有宣告的屬性這類一般 plan 不列的改動，記進 state 之後就再也列不出來。S3 的公開存取封鎖沒有寫進程式碼時，兩份輸出都不會有它，要到雲端查。

### import 未管理的資源

對未管理的資源，用 `import` 區塊一次處理一個，每次 import 後都跑 plan 確認零新增 diff：

```hcl
import {
  to = aws_security_group.legacy_app
  id = "sg-0abc123def456"
}
```

```bash
# 生成對應的 HCL
terraform plan -generate-config-out=generated_legacy_app.tf

# 確認生成的 HCL 跟現實一致
terraform plan
# 預期：只有 import 動作、沒有 change/destroy
```

生成的 HCL 需要人工確認 — 有些屬性是雲端自動設的預設值，Terraform 會把它們全部列出來，造成 HCL 冗長。移除純預設值的屬性、只保留有意義的設定，讓 HCL 反映設計意圖而非雲端預設。

對於大量未管理資源需要一次性反推 HCL 的情境，Former2 可以從現有 AWS 資源批量生成 Terraform code。它掃描帳號裡的資源、產出對應的 HCL，品質不完美（命名會用資源 ID 而非有意義的名稱、屬性可能包含大量預設值），但作為起點比從零手寫每個資源快得多。產出後仍需逐檔清理命名與移除預設值。

## 文件重建

接手的環境通常沒有文件、或者文件已經過時到比沒有更糟（記載的是兩個版本前的架構）。文件重建的目標是讓下一個接手者不需要重複同樣的盤點過程，而非追求一份完美的架構文件。

### 來源

能重建的資訊來源有限，但每個都有價值：

| 來源           | 能找到什麼                                    |
| -------------- | --------------------------------------------- |
| Git log        | commit 訊息裡可能有「為什麼這樣改」的線索     |
| PR 歷史        | review 討論裡可能有決策脈絡                   |
| HCL 程式碼     | 變數命名、module 結構反映架構意圖             |
| CloudTrail     | 過去 90 天的 API 呼叫紀錄                     |
| 帳單           | 哪些服務在花錢、量級多大                      |
| terraform-docs | 從 HCL 自動產出 module 文件（inputs/outputs） |
| Inframap       | 從 state 產出依賴關係視覺化圖                 |

terraform-docs 用一條指令就能從現有 HCL 產出每個 module 的 inputs、outputs 和 resources 清單，省去手動整理 module 介面的時間。Inframap 從 state 或 HCL 產出依賴關係圖，比 `terraform graph | dot` 好用的地方在於它自動過濾掉 provider 和 data source 的噪音，大型 state 也能產出可讀的圖。

### 最小可行文件

寫一份 `INFRA-STATE.md` 放在 repo 根目錄，包含：

- **管理範圍**：哪些資源由 IaC 管理、哪些是手動的、為什麼手動的沒有 import（例：還在實驗、不穩定、計畫廢棄）
- **已知 drift**：目前 plan 輸出裡還有哪些未處理的 diff、每個 diff 的處理方向（採納/回退/待調查）
- **state 存放位置**：backend 設定、bucket 名稱、lock table 名稱
- **credential 狀態**：有幾把 access key、哪些還在用、上次輪替時間
- **接手日期與盤點結果**：盤點時的資源數量、覆蓋率（managed / total）

這份文件不需要精美，需要的是準確且持續更新。每次收斂一項 drift 或 import 一個資源，就更新對應的段落。前任團隊的知識已經不在了，這份文件取代它成為環境的記憶。

## 收斂到完整 IaC 的優先序

把整個收斂過程排成四個階段，每個階段都能獨立交付價值：

| 階段 | 目標        | 交付物                                    | 預估時間 |
| ---- | ----------- | ----------------------------------------- | -------- |
| 1    | state 健康  | remote backend + 加密 + versioning + lock | 1-2 天   |
| 2    | 地基 import | security group、IAM role、VPC 納管        | 1-2 週   |
| 3    | drift 收斂  | 已管理資源的 plan 歸零                    | 1-2 週   |
| 4    | 覆蓋率提升  | 應用層資源逐批 import                     | 持續     |

每個階段的驗證方式相同：`terraform plan` 的輸出是否比上一階段乾淨。階段一完成後，plan 的可信度才成立；階段二和三是把 plan 的 diff 清到零，plan 不列的規則與設定另外核對；階段四是擴大 plan 的管轄範圍。

每一步操作之前都先備份 state：

```bash
# 手動備份 state（不論 bucket 有沒有 versioning 都先拉一份）
terraform state pull > state-backup-$(date +%Y%m%d).json
```

state 操作失敗時的回退路徑是 `terraform state push state-backup.json` 從備份還原 — 資源本身不受影響，只是工具對現實的記憶回到上一個正確的版本。`state push` 是覆寫操作，只在確認備份版本正確時使用。

需要搬移資源在 state 裡的位址時（例如重構 module 結構），優先用 `moved {}` 區塊而非 `terraform state mv`。`moved` 是宣告式的、寫在 HCL 裡、可以被 PR review、plan 時會顯示搬移動作。`state mv` 是指令式的、直接改 state、沒有 review 機制、操作紀錄只在 CLI 歷史裡。

```hcl
moved {
  from = aws_security_group.old_name
  to   = module.network.aws_security_group.app
}
```

## 跨分類引用

- → [IaC 工具選型與 state 地基](/devops/infra/01-minimal-iac/iac-tool-state-backend/)：state 怎麼從 local 搬到 remote backend
- → [Console 唯讀鐵律](/devops/infra/01-minimal-iac/console-readonly-minimal-viable/)：drift 的來源與偵測
- → [環境分離與模組化](/devops/infra/04-environment-separation/)：收斂完成後怎麼把單環境拆成 per-env module
- → [infra 走 PR 流程](/devops/infra/07-infra-as-pr/)：收斂完成後的變更怎麼走 review
- → [State 修復與清理](/devops/infra/takeover/partial-iac-state-repair/)：state 損壞的操作修復步驟
- → [Drift 分類處理](/devops/infra/takeover/partial-iac-drift-triage/)：逐項判斷 adopt vs revert
- → [批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/)：unmanaged resource 的 import 操作
- → [過渡期操作](/devops/infra/takeover/partial-iac-dual-truth-operation/)：兩套真相並存時的安全操作規則
