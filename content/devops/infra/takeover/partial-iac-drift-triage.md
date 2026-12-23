---
title: "Drift 分類處理指南"
date: 2026-06-26
description: "接手半套 IaC 環境時，怎麼讀 plan 輸出分類 drift、判斷保留還是回退、處理 stateful 資源的高風險漂移，以及批次收斂的工作流"
weight: 21
tags: ["infra", "takeover", "terraform", "drift"]
aliases: ["/infra/takeover/partial-iac-drift-triage/"]
---

`terraform plan` 跑完後如果出現非零差異，每一行差異都需要判斷：這是該保留的手動改動，還是該回退的意外漂移。這些差異就是 [drift](/devops/infra/knowledge-cards/drift/) — 程式碼宣告的設定跟雲端實際狀態之間的落差。判斷錯誤的代價從「設定被覆蓋」到「stateful 資源被重建導致資料遺失」不等，所以分類要在 apply 之前完成。半套 IaC 環境的 drift 通常比全 IaC 環境更多，因為有人在 Console 改了已經納管的資源。

## 讀 plan 輸出：三種變更類型

`terraform plan` 的輸出用符號標示每個資源的預期變更。三種類型的風險等級不同，處理方式也不同：

```text
# in-place update（~）：修改屬性，資源本身不動
~ resource "aws_security_group_rule" "api_ingress" {
    ~ cidr_blocks = ["10.0.0.0/16"] -> ["10.0.1.0/24"]
  }

# forces replacement（-/+）：刪除後重建，新資源取得新 ID
-/+ resource "aws_db_instance" "primary" {
    ~ storage_encrypted = true -> false # forces replacement
  }

# destroy（-）：刪除資源
- resource "aws_security_group" "legacy_api" {
  }
```

| 符號  | 意義               | 風險等級 | 處理原則                                |
| ----- | ------------------ | -------- | --------------------------------------- |
| `~`   | in-place update    | 中       | 逐項判斷，多數可安全 apply              |
| `-/+` | forces replacement | 高       | stateful 資源絕對不能直接 apply         |
| `-`   | destroy            | 極高     | 代表 state 有但 code 沒有，apply 會刪除 |

`-`（destroy）是最危險的類型。它代表某個資源還在 state 裡、但 Terraform code 裡已經沒有它，例如前任維護者刪了 code 但沒跑 apply。不論原因，直接 apply 會把這個資源從雲端刪除。手動建立而沒有 import 的資源、以及被 `state rm` 移除過的資源都不在 state 裡，plan 不會列出它們，要靠盤點找，見 [有半套 IaC 但文件缺失的環境接管](/devops/infra/takeover/partial-iac-no-docs/) 的〈哪些資源在 state 裡、哪些不在〉。

`-/+`（forces replacement）的危險在於它看起來像修改但實際是先刪後建。對 stateless 資源（security group rule、IAM policy）影響有限，對 stateful 資源（RDS、EBS volume）意味著資料遺失。

## 故意的 drift vs 意外的 drift

不是所有 drift 都是問題。接手的環境裡，手動改動可能有兩種來源：

**故意的改動**是前任維護者為了解決特定問題而做的。常見形態：臨時開了一條 security group 規則讓外部監控系統連進來、調高了 RDS 的 `max_connections` 參數來應對流量成長、手動把 instance type 從 `t3.small` 升到 `t3.medium` 因為記憶體不夠。這類改動通常是正確的操作決策，只是沒有同步回 code。

**意外的漂移**是無意中造成的。常見形態：在 Console 測試時改了某個設定但忘了改回來、另一個 Terraform workspace 的 apply 動到了共用的資源、AWS 自動更新了某些屬性（如 default security group 的描述）。

區分兩者的方法是查 CloudTrail——看這個改動是誰做的、什麼時候、有沒有對應的 ticket 或 changelog 記錄。IAM 這類全球服務的事件要切到 `us-east-1` 查；沒有建立 trail 時只查得到最近 90 天，更早的改動查不到是誰做的，細節在 [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/) 的〈主控台縮短的查詢時間與帶進的成本：現在的值，以及要到稽核紀錄查的舊值、修改者與來源〉。如果 CloudTrail 顯示改動發生在一次事故期間、由當時的值班工程師執行，大概率是故意的。如果改動來自一個不認識的 IAM user、或時間點跟任何已知事件對不上，可能是意外。

```bash
aws cloudtrail lookup-events \
  --lookup-attributes AttributeKey=ResourceName,AttributeValue=sg-0abc123 \
  --start-time 2026-01-01 \
  --query 'Events[].[EventTime,Username,EventName]' \
  --output table
```

## 每條 drift 的處理決策

每條 plan 差異都需要一個明確的決定：保留手動改動（更新 HCL）、回退到 code 的版本（apply）、還是暫時擱置（不動）。

### 保留（adopt into HCL）

適用條件：手動改動是正確的操作決策，雲端的現況是期望狀態。處理方式是把 HCL 改成跟雲端一致，讓下次 plan 對這項顯示零差異。

多數 drift 應該走這條路。前任維護者調大了 instance type、加了一條 security group 規則、改了 RDS parameter——這些改動通常有操作上的理由。把 code 對齊現實，比把現實改回 code 安全。規則各自寫成一個資源時，手動多加的規則不會出現在 plan 裡，要另外查；保留它要補 HCL 並用 `import` 區塊納入，只補 HCL 會被當成新建而 apply 失敗。新增、修改、刪除各自的做法在 [雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回](/devops/infra/07-infra-as-pr/console-changes-in-plan-and-apply/) 的〈緊急修改撤回或寫回 repo：判斷的依據、各類修改寫回的做法，以及寫回之後的核對〉。

### 回退（apply to revert）

適用條件：手動改動是錯誤的、或已經不再需要（如臨時開的除錯 port）。確認回退不會影響運行中的服務後，讓 Terraform apply 把設定改回 code 描述的版本。plan 沒有列出的改動，apply 不會改回，例如規則各自寫成一個資源時手動多加的一條，要在 Console 刪掉，再查一次雲端的現況確認。

回退前要確認的事：這條規則還有沒有服務在用？這個參數改回去會不會讓連線斷開？如果不確定，先 adopt 再說——adopt 的成本是改一行 HCL，回退錯誤的成本可能是服務中斷。

### 擱置（defer）

適用條件：目前無法判斷該保留還是回退（缺乏 context），或改動涉及 stateful 資源的 forces replacement 需要更多準備。擱置的做法是在 code 裡加 `lifecycle { ignore_changes = [...] }` 暫時跳過這項差異，並留下註解說明為什麼擱置、預計什麼時候處理。

```hcl
resource "aws_db_instance" "primary" {
  # drift: 有人在 Console 改了資料庫的名稱，HCL 還是舊名稱
  # 擱置原因：直接 apply 會改回舊名稱，資料庫重新啟動、連線端點改變
  # 預計處理：查出各服務連的是哪一個端點，再把 HCL 改成現在的名稱
  lifecycle {
    ignore_changes = [identifier]
  }
}
```

擱置不是永久解法。`ignore_changes` 會讓這個屬性脫離 IaC 管理，累積越多就越接近「回到手動」。定期回顧擱置清單，逐項決定保留或回退。

## Stateful 資源的高風險 drift

stateful 資源（RDS、EBS volume、DynamoDB table）的 drift 需要特別處理，因為 forces replacement 意味著資料遺失。以下屬性的改動在 plan 裡會顯示 `-/+`（forces replacement），直接 apply 會先刪除再重建：

| 資源類型   | 觸發 replacement 的屬性                         | 後果                        |
| ---------- | ----------------------------------------------- | --------------------------- |
| RDS        | `engine`、`storage_encrypted`、`username`       | 資料庫被刪除重建，資料遺失  |
| EBS volume | `availability_zone`、`encrypted`、`snapshot_id` | volume 被刪除重建，資料遺失 |
| DynamoDB   | `hash_key`、`range_key`                         | table 被刪除重建，資料遺失  |

表裡的屬性取自 AWS provider 6.75.0 的原始碼，其他版本以 plan 的輸出為準。接手的環境裡，這類差異常來自 HCL 跟現況不符，而不是有人改了雲端：資料庫是加密的，而補寫的 HCL 漏了 `storage_encrypted`，provider 就當成 `false`，plan 列成要重建。

plan 標成 `~` 的差異也可能中斷服務或無法套用。RDS 的 `identifier`（資料庫名稱）是就地改名，資料庫會重新啟動，連線端點也跟著改變，還連著舊端點的服務會斷線（[Renaming a DB instance](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_RenameInstance.html)）。EBS volume 的 `size` 改小時，AWS 不接受縮小（[Modify an Amazon EBS volume](https://docs.aws.amazon.com/ebs/latest/userguide/ebs-modify-volume.html)），推論 apply 會失敗，volume 維持原樣。

發現 stateful 資源的 forces replacement 時，處理步驟：

1. 在 `lifecycle` 加 `ignore_changes` 暫時跳過
2. 備份資源（RDS snapshot、EBS snapshot）
3. 確認正確的目標狀態後，把 HCL 的值改成跟雲端一致；重建的原因是 HCL 裡的資源改了名稱或搬進 module 時，用 `moved` block 或 `terraform state mv` 對應新舊位址
4. 用 `terraform plan` 驗證變更類型從 `-/+` 變成 `~`（in-place）或零差異
5. 移除 `ignore_changes`

## refresh-only：讓 state 跟上雲端現況

`terraform apply -refresh-only` 只更新 state 來反映雲端現況，不改變任何雲端資源。它適用於「雲端被手動改了、想讓 state 跟上現實但還沒準備好改 HCL」的情境。

```bash
# 先存下 state 記錄與雲端現況的差異，再更新 state
terraform plan -refresh-only -no-color > refresh-only-diff.txt
terraform apply -refresh-only
```

先存輸出，是因為 `plan -refresh-only` 列得出一般 plan 不列的改動（多加的獨立規則、一部分程式碼沒有宣告的屬性；S3 的公開存取封鎖與沒有納管的資源仍然不列），`apply -refresh-only` 把現況寫進 state 之後，這些改動就再也列不出來。

refresh-only 之後，state 跟雲端一致了，但 state 跟 HCL 之間的差異仍然存在——plan 列得出來的那些 drift，下次跑 plan 仍會看到。它解的是「state 過時」的問題，不是「code 跟現實不一致」的問題。兩者要分開處理：先存下 `plan -refresh-only` 的輸出，再用 `apply -refresh-only` 更新 state，之後逐項決定 HCL 要不要對齊。

使用 refresh-only 的前提是確認 state backend 有 versioning——如果 refresh-only 把 state 改壞了（例如併發操作導致 state 衝突），需要能回捲到上一個版本。

## 批次 drift 收斂工作流

接手環境的 drift 通常不是一兩條，可能有幾十條。逐條處理可以但效率低，按類型批次處理比較實際：

**第一批：安全類**。security group 規則、IAM policy 的 drift 優先處理，因為它們直接影響存取邊界。全開的規則該關就關（回退；plan 沒有列出的規則要在 Console 刪），故意開的規則 adopt 進 code。

**第二批：stateless 資源的 in-place drift**。tag 不一致、description 不一致、非關鍵屬性的變更。這類 drift 風險低，可以批次 adopt（把 HCL 改成跟雲端一致）然後一次 apply 驗證。

**第三批：stateful 資源**。RDS parameter、backup retention、instance class 的變更。逐個處理，每個都要確認是 in-place update 而非 forces replacement。

**第四批：擱置項**。forces replacement、無法判斷的改動。加 `ignore_changes` 暫緩，排進 backlog 定期回顧。

每一批處理完後跑一次 plan，確認該批的 drift 消失、其他批次的 drift 沒被影響；第一批裡 plan 不列的規則與政策，另外到雲端再查一次。不要一次 apply 所有批次——分批的目的是控制每次 apply 的影響範圍。

整個 drift 收斂流程的時程取決於 drift 數量和 stateful 資源的比例。20 條以內的 drift、多數是 stateless 的 in-place 變更，2-3 天可以收完。50 條以上、含多個 stateful 資源的 forces replacement，需要 1-2 週分階段處理。

## 跨分類引用

- → [有半套 IaC 但文件缺失的環境接管](/devops/infra/takeover/partial-iac-no-docs/)：本文的上層總覽
- → [State 修復與清理](/devops/infra/takeover/partial-iac-state-repair/)：drift 處理前先確認 state 本身是健康的
- → [Unmanaged resource 批次 import](/devops/infra/takeover/partial-iac-bulk-import/)：drift 收斂完成後，開始 import unmanaged resource
- → [Console 唯讀鐵律](/devops/infra/01-minimal-iac/console-readonly-minimal-viable/)：drift 的根本防線
- → [模組四：環境分離與模組化](/devops/infra/04-environment-separation/)：drift 收斂後的環境拆分路徑
