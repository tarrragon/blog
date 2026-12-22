---
title: "雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，plan 比對不到的改動，以及設定只留在主控台的條件"
date: 2026-12-22
draft: true
description: "主控台、稽核紀錄、repo 與 plan 各自看得到一項雲端設定的哪些資訊；在主控台改 security group 規則、多加規則、建立新資源與開啟沒宣告的功能之後，plan 列出與不列出的改動，以 OpenTofu 與模擬的 AWS API 實測；依改錯的後果、是否重複建立、是否有別的資源依賴、存續時間與 provider 是否支援，判斷設定寫進 IaC 或留在主控台；緊急修改寫回 repo 的做法，以及兩邊各自降低與帶進的成本"
slug: "console-and-iac-visibility"
weight: 4
tags: ["infra", "iac", "opentofu", "terraform", "drift", "cost", "aws"]
---

這篇整理一個團隊同時使用雲端主控台（console，雲端業者提供的網頁管理介面）與 [Infrastructure as Code (IaC)](/devops/infra/knowledge-cards/iac/) 時，兩邊怎麼分工：

- 一項雲端設定有哪些資訊要查（現在的值、誰在什麼時候改的、為什麼改、跟 repo 的差異），以及主控台、稽核紀錄、repo 與 `plan` 各自看得到哪幾項。
- 主控台與 IaC 各自縮短哪一段查詢的時間，又各自帶進什麼成本。
- 有人在主控台改了設定之後，`plan` 列出哪些改動、不列出哪些改動，以及不列出時怎麼找到它們。
- 哪些設定要寫進 IaC、哪些設定只留在主控台是合理的，以及留在主控台時要另外保存的紀錄。
- 出事時先在主控台改掉的設定，之後怎麼寫回 repo。

`plan` 列出 repo 宣告的值跟雲端上的值之間的差異，不改動雲端；`apply` 依這份差異改動雲端（見 [terraform plan / apply](/devops/infra/knowledge-cards/terraform-plan-apply/) 卡）。這篇寫的 `plan` 行為用 OpenTofu 1.13.12 與 AWS provider 6.75.0 實跑（provider 是 IaC 工具用來呼叫某一家業者 API 的外掛），雲端換成在本機模擬 AWS API 的 moto 5.2.7，主控台上的修改換成直接呼叫同一組 API。在這個環境可以實測 `plan` 比對了哪些改動；主控台的畫面與稽核紀錄不在模擬的範圍裡，那兩項依 AWS 文件寫。文中的 `tofu` 指令在 Terraform 上是同名的 `terraform` 指令，這次沒有在 Terraform 上重跑。

已經累積的差異怎麼逐條分類，在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/)；既有資源怎麼成批納入 IaC，在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/)；`plan` 與 `apply` 怎麼放進 CI，在 [Terraform CI Pipeline 設定指南](/devops/infra/07-infra-as-pr/terraform-ci-pipeline-setup/)。

## 查一項雲端設定時要的資訊：現在的值、改的人與時間、原因、跟 repo 的差異

可見性成本是一個人從想知道系統狀態到知道之間花的時間，這個定義寫在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈可見性成本：看出系統現在處在什麼狀態〉。套到雲端設定上，「狀態」要拆成幾項資訊，因為它們存放的位置不同。

以監控主機收不到 API 主機的指標為例。值班的工程師要先知道 API 主機的 [Security Group](/devops/infra/knowledge-cards/security-group/) 現在有哪些規則，一條規則寫明一個來源與它連得到的連接埠；看到少了一條規則之後，要知道是誰在什麼時候刪掉的；決定要不要加回去之前，要知道當初為什麼刪；加回去之後，還要知道這條規則會不會在下一次部署時又消失。這些資訊分散在主控台、稽核紀錄、repo 與 `plan`；表的最後一列另外列出 IaC 沒有管理的資源在哪裡看得到，因為這種資源在 repo 裡查不到任何一項：

| 要知道的事         | 主控台                                        | 稽核紀錄（AWS 是 CloudTrail）              | repo 裡的 IaC 設定                             | `plan`                              |
| ------------------ | --------------------------------------------- | ------------------------------------------ | ---------------------------------------------- | ----------------------------------- |
| 資源現在的值       | 看得到                                        | 只有每次修改的內容，要自己拼出現在的值     | 只有宣告的值，跟現在的值可能不同               | 只印出有差異的屬性                  |
| 誰在什麼時候改的   | security group 的頁面不列；少數服務有版本紀錄 | 看得到，含主控台上的操作，限保存期限內     | 看得到經過 repo 的修改；主控台上的修改沒有紀錄 | 看不到                              |
| 為什麼改           | 只有填了描述欄位才有                          | 看不到                                     | commit message 與 PR 寫了才有                  | 看不到                              |
| 跟 repo 的差異     | 看不到                                        | 看不到                                     | 看不到                                         | 看得到 IaC 管理的資源，屬性各有例外 |
| IaC 沒有管理的資源 | 看得到，要逐個服務與區域找                    | 看得到建立它的那次操作，超過保存期限就沒有 | 看不到                                         | 看不到                              |

表裡沒有一欄涵蓋全部的列，所以主控台與 IaC 依資訊的種類分工，要把這幾項資訊查齊的人兩邊都得看。主控台上的修改由誰、在什麼時候做的，在 security group 的頁面與 repo 都查不到，要查稽核紀錄。

## 主控台縮短的查詢時間與帶進的成本

主控台把資源現在的值、關聯的資源與監控圖表放在同一組頁面上。值班的工程師從 API 主機點進它的 security group，就看得到現在的規則；用 CLI 查同一件事，要先查主機套用了哪幾個 security group，再查那幾個 security group 的規則。負責的人對這個服務不熟時，主控台的表單還列出有哪些選項可以設，不必先知道欄位名稱，所以它也降低第一次接觸一項服務時的知識成本。

在主控台上修改 security group 這類設定之後，資源頁面顯示的是新的值，舊的值與修改的原因都不在頁面上。各服務的頁面不同：IAM 的客戶管理政策最多保留五個版本，主控台看得到舊版（[Versioning IAM policies](https://docs.aws.amazon.com/IAM/latest/UserGuide/access_policies_managed-versioning.html)）。沒有版本紀錄的那些設定，帶進的成本集中在之後要查這次修改的時候：

- **舊的值**：AWS 的稽核紀錄 CloudTrail 記下每次修改呼叫的 API 與參數，舊的值多半要從更早的一次修改推回來。事先開啟 AWS Config 並設定要記錄的資源時，它會留下每次改動前後的設定，就不必推（[What Is AWS Config?](https://docs.aws.amazon.com/config/latest/developerguide/WhatIsConfig.html)）。
- **修改者**：CloudTrail 的事件帶著呼叫者的身分。用主控台工作階段的憑證發出的呼叫，會另外帶 `sessionCredentialFromConsole` 欄位，值是 `true`；這是選填的欄位，沒有出現不代表那次操作不是從主控台做的（[CloudTrail record contents](https://docs.aws.amazon.com/awscloudtrail/latest/userguide/cloudtrail-event-reference-record-contents.html)）。沒有另外建立 trail（把事件持續存到 S3 的設定）時，事件歷史只涵蓋每個區域最近 90 天的管理事件（management event，建立、修改、刪除資源這類呼叫），更早的修改查不到是誰做的（[Working with CloudTrail event history](https://docs.aws.amazon.com/awscloudtrail/latest/userguide/view-cloudtrail-events.html)）。IAM 這類全球服務的事件記在 `us-east-1`，要切到那個區域查（[CloudTrail concepts](https://docs.aws.amazon.com/awscloudtrail/latest/userguide/cloudtrail-concepts.html)）。
- **原因**：稽核紀錄不含原因，要靠修改的人另外寫下來。

修改之後不留前後版本這一點，也出現在雲端主控台以外的圖形介面：BI 工具的權限只在介面裡設定時，前後版本要靠定期匯出才比對得了，做法寫在 [1.22 給不寫 SQL 的人看資料：BI 工具的權限、資料庫唯讀角色與兩者的分工](/backend/01-database/bi-tool-permissions-and-database-roles/) 的〈BI 工具自己保存的資料：連線密碼、查詢結果快取與只在介面裡的權限設定〉。

## IaC 縮短的查詢時間與帶進的成本

用 IaC 管理時，工程師把設定的值寫成 repo 裡的文字檔，所以改動有前後版本、有作者與時間，PR 上還有審查的討論。工程師對一條規則跑 `git log -p` 或 `git blame`，就查得到它是哪一次 commit 加的、為什麼加。`plan` 再把宣告的值跟現況（資源在雲端上現在的值）比對，差異不必由人逐頁對照。

用 IaC 管理帶進的成本有下面幾項：

- **讀 repo 的人可能讀到過期的值**：repo 記的是宣告的值，不是現況。有人在主控台改過之後，repo 與現況就不同，這種差異稱為 [Drift（設定漂移）](/devops/infra/knowledge-cards/drift/)。還沒跑 `plan` 之前，repo 裡沒有任何訊號，只看 repo 排查的人，會依一條在雲端上不存在的規則往下推論；跑了 `plan`，也只列得出它比對範圍內的差異。
- **看差異要先有執行環境**：`plan` 需要讀得到 [State（IaC 狀態檔）](/devops/infra/knowledge-cards/state/) 與雲端資源的權限、對應版本的 provider，以及等它逐一讀取資源的時間。只想看一條規則現在的值時，這比打開主控台慢。
- **知識成本**：修改的人要會 HCL、看得懂 `plan` 的輸出，還要知道哪些屬性改了會讓資源重建。
- **等待成本**：一次修改要經過 PR、審查與 `apply` 才生效，服務中斷時，這段等待就是中斷時間的一部分。兩個 PR 改到同一份 State 時，`apply` 還要排隊執行。
- **State 是另一份要保護的資料**：它記著資源的全部屬性，其中可能有密碼這類敏感值。加密、版本保留與鎖定寫在 [IaC 工具選型與 state 地基](/devops/infra/01-minimal-iac/iac-tool-state-backend/) 的〈remote state backend：自管 vs 託管〉。

CI 執行 `apply` 時，CloudTrail 記下的呼叫者是 CI 使用的角色，預設看不出是誰提出修改的，修改的人與原因要從 repo 查。CI 取得角色時可以把 PR 編號寫進工作階段的名稱（role session name），稽核紀錄就對得回那個 PR。對一個由 IaC 管理的資源，稽核紀錄裡出現 CI 角色以外的寫入操作時，那一次沒有經過 CI：呼叫者是人時，可能是在主控台改的，也可能是在自己的電腦上跑 `apply`；呼叫者是自動擴展這類雲端服務時，是服務依設定調整資源，不是有人繞過 repo。

## plan 比對得到與比對不到的主控台改動

`plan` 比對的是**納管**的資源，也就是登記在 State 裡的資源；用 `apply` 建立或用 `import` 納入的資源才會登記進去。對每一個納管的資源，`plan` 先讀回現況，再跟設定檔比對，其中有三種屬性的結果不同：

- 設定檔宣告過的屬性，現況跟宣告的值不同就列成差異。
- 設定檔沒有宣告的屬性，結果依 provider 怎麼定義那個屬性而不同：有的沿用雲端上的值，`plan` 沒有差異；有的把沒宣告當成宣告為空，雲端上有值就列成差異。
- 列在 `ignore_changes` 裡的屬性，宣告過也不比對。

資源沒有納管時，`plan` 完全不讀它。實測先用 `apply` 建好資源、確認 `plan` 沒有差異，再各做一種修改；表裡的規則都是 security group 的進站規則，`ignore_changes` 是資源的 `lifecycle` 區塊裡讓 `plan` 不比對某些屬性的設定：

| 直接呼叫 API 做的修改                                              | `plan` 的結果    | 下一次 `apply` 之後            |
| ------------------------------------------------------------------ | ---------------- | ------------------------------ |
| 把既有規則的來源從 `10.0.0.0/16` 改成 `0.0.0.0/0`                  | 列出差異         | 改回 `10.0.0.0/16`             |
| 刪掉一條宣告過的規則，每條規則各自寫成一個資源                     | 列成要新建的規則 | 沒有實測；依 `plan` 會重新建立 |
| 多加一條規則，規則寫在 `aws_security_group` 的 `ingress` 裡        | 列出差異         | 多出來的那一條被刪掉           |
| 多加一條規則，每條規則各自寫成一個資源                             | `No changes`     | 那一條還在                     |
| 多加一條規則，`ingress` 列在 `ignore_changes` 裡                   | `No changes`     | 那一條還在                     |
| 替 security group 加一個標籤，設定檔沒有宣告 `tags`                | 列出差異         | 標籤被移除                     |
| 開啟 S3 bucket 的物件版本控制（S3 Versioning），設定檔沒有宣告這項 | `No changes`     | 仍然是開啟                     |
| 建立一個新的 security group                                        | `No changes`     | 沒有實測；`plan` 沒有讀到它    |

監控主機收不到指標的那個例子，屬於表裡「刪掉一條宣告過的規則」：規則還寫在設定檔裡時，`plan` 把它列成要新建，下一次 `apply` 會加回去。

每條規則各自是一個資源、有人改了既有規則的來源時，`plan` 印出下面這段差異：

```text
  ~ resource "aws_vpc_security_group_ingress_rule" "https" {
      ~ cidr_ipv4              = "0.0.0.0/0" -> "10.0.0.0/16"
        id                     = "sgr-0df73e0a6606b31f8"
        # (9 unchanged attributes hidden)
    }
```

箭頭左邊是雲端上現在的值，右邊是 `apply` 之後的值，也就是 repo 宣告的值。輸出沒有修改者與時間，要拿 `id` 或 security group 的 ID 到稽核紀錄查。`tofu plan -detailed-exitcode` 用 exit code 區分結果，0 是沒有差異、2 是有差異、1 是執行失敗；不加這個選項時，有沒有差異都回傳 0，排程檢查分不出來。排程的做法在 [Console 唯讀鐵律與最小可行資源集合](/devops/infra/01-minimal-iac/console-readonly-minimal-viable/) 的〈drift 偵測〉。

### security group 規則的兩種宣告方式，與 plan 對多出來的規則的反應

AWS 的 security group 規則有兩種宣告方式，`plan` 對多出來的規則反應不同。`ingress` 寫在 `aws_security_group` 裡時，宣告的是「這個 security group 的全部進站規則」，多出來的一條就是差異，`apply` 會刪掉它：在主控台加了規則的人看到服務恢復，下一次有人為了別的事跑 `apply`，規則消失，同一個故障再出現一次。這時 `plan` 會把沒有改動的規則也印成先刪後加，要逐條比對 `-` 與 `+` 兩組，只出現在 `-` 那一組的才是多出來的。

每條規則各自寫成 `aws_vpc_security_group_ingress_rule` 時，宣告的是「有這幾條規則」，State 裡沒有的規則不在比對範圍內。多出來的一條不會被刪，一般的 `plan` 也不列：臨時對外開放的連接埠因此一直開著，而定期的 `plan` 每次都回報沒有差異。較早的 `aws_security_group_rule` 也是一條規則一個資源，依同樣的機制屬於這一種（沒有另外實跑）。AWS provider 的文件建議用 `aws_vpc_security_group_ingress_rule`，並警告 `ingress` 與各自成為資源的規則不要用在同一個 security group 上，因為兩邊會互相覆蓋（[aws_security_group](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group)）。

規則各自寫成資源、又要發現多出來的規則時，可以加一個 `aws_vpc_security_group_rules_exclusive` 資源當**獨占清單**：它列出這個 security group 准許的全部規則 ID，清單以外的規則都算多出來的。

```hcl
resource "aws_vpc_security_group_rules_exclusive" "api" {
  security_group_id = aws_security_group.api.id
  ingress_rule_ids  = [aws_vpc_security_group_ingress_rule.https.id]
  egress_rule_ids   = []
}
```

這段設定裡的 `api` 與 `https` 是示範用的資源名稱，換成自己設定檔裡的名稱；`egress_rule_ids` 是空清單，代表不准許任何出站規則，主機需要對外連線時要把出站規則的 ID 列進去。實跑時加上它之後再從 API 多開一條 22 埠的規則，`plan` 列出多出來的規則 ID，`apply` 刪掉它。它不會阻止別人在主控台加規則，多出來的規則要等到下一次 `apply` 才移除。不寫這個資源是預設的情形，適合由幾份設定檔各自替同一個 security group 加規則的用法（從比對範圍推論，provider 文件沒有說明預設的理由）：宣告了獨占清單之後，另一份設定檔加的規則會被當成多出來的而刪掉。

### 沒宣告的屬性、沒納管的資源與 ignore_changes

設定檔沒寫到的設定只代表沒有人宣告過，實際的值可能已經跟預設值不同。S3 的物件版本控制是一例：在主控台上它是 bucket 的一個選項，在 provider 裡由另一個資源 `aws_s3_bucket_versioning` 宣告，沒有寫這個資源時，有人開啟或關閉它，`plan` 都回報 `No changes`。讀 repo 的人要確認一項安全設定時，設定檔裡找不到它，就要到主控台或用 API 看實際的值。影響存取、加密與資料保留的設定，值跟預設值相同也寫進設定檔，之後有人改掉它，`plan` 才一定列得出來；代價是業者改變預設值時，`plan` 會多出一筆要判讀的差異，所以其他屬性不必這樣寫。

`plan` 加上 `-refresh-only` 時比對的是另一組對象：State 上次記下的值與現況。表裡一般的 `plan` 回報 `No changes` 的修改中，實跑時它列出了多加的獨立規則與 S3 的物件版本控制，因為這兩項改動出現在納管的 security group 與 bucket 讀回來的屬性裡。這個查法有兩個限制。`apply` 會把現況寫進 State，所以跑過一次 `apply` 之後，即使那次沒有改動任何資源，同一條多出來的規則就不再列出，它只看得到上一次 `apply` 之後的改動。沒有納管的資源它同樣不讀，新建的 security group 沒有列出。

資源沒有納管時，要把雲端上實際有的資源減去 State 裡的資源。前一份清單從各服務的列表 API 或 AWS Resource Explorer 這類資源盤點服務取得，用列表 API 時要逐個區域列。後一份從 `tofu show -json` 的輸出取每個資源的 ID 或 ARN，因為 `tofu state list` 印的是設定檔裡的名稱（`aws_security_group.api`），跟雲端的 ID 對不起來；資源分在幾份 State 時，幾份都要取。列舉的指令與找到之後的分類，在 [有半套 IaC 但文件缺失的環境接管](/devops/infra/takeover/partial-iac-no-docs/) 的〈哪些資源在 state 裡、哪些不在〉。

`ignore_changes` 寫在資源的 `lifecycle` 區塊裡，讓 `plan` 不比對列出的屬性。預設是不忽略任何宣告過的屬性，值只由 repo 決定時，這個預設會列出每一次偏離（從機制推論，OpenTofu 的 [Resource Behavior](https://opentofu.org/docs/language/resources/behavior/) 沒有說明預設的理由）。列進去之後，雲端與 repo 任一邊的值改了，`plan` 都不列：實跑時把設定檔裡被忽略的規則來源改成另一個網段，`plan` 回報 `No changes`，雲端維持舊的值。設定檔裡的那個值對已經建好的資源沒有作用，資源新建或重建時才會用到，所以被忽略的屬性旁邊要用註解寫出實際的值由誰決定。

## 寫進 IaC 或留在主控台的條件

設定寫進 IaC 要付出寫 HCL、審查與等待 `apply` 的時間，換到的是生效之前看得到差異、改動有紀錄，以及同一份設定可以再執行一次。是否有人用得到這幾項，依下面的條件而定。

**寫進 IaC 的條件**，下列任一項成立時，只留在主控台的後果是外洩、中斷、資料遺失或整套重做，大於寫 HCL 花的時間：

- **改錯時會造成外洩、中斷或資料遺失的設定**：防火牆規則、IAM 政策、bucket 的公開存取設定、DNS 紀錄、備份的保留天數。在主控台上按下儲存就生效；寫進 IaC 之後，改的人在 `apply` 之前看得到差異，團隊裡還有另一個人審查，之後有人改掉宣告過的值，`plan` 也列得出來。要連多出來的防火牆規則一起發現，規則就要寫在 `ingress` 裡，或加上獨占清單。
- **同一組設定要建立超過一次**：dev 與 prod 各一套、另一個區域再建一套、每週開一次再刪掉的壓測環境，或故障後要在來不及逐頁重做的時間內重建。在主控台重做一次要逐頁對照舊環境，漏改一個有預設值的欄位時，主控台不會提示，兩套環境從那一刻起就不同。
- **納管的資源依賴它**：設定檔裡寫著一把手動建立的加密金鑰的 ID，有人在主控台刪掉它再另建一把，ID 就改變，設定檔仍然指向舊的那一把，要到用這把金鑰的操作失敗時才會發現（從機制推論，沒有實跑）。
- **資源已經納管**：在主控台改它，修改會在下一次 `apply` 被蓋掉，或是留在雲端上而 `plan` 列不出來，取決於改到的是哪一種屬性。

**紀錄沒有人用，所以留在主控台的條件**，下列任一項成立、而且寫進 IaC 的條件都不成立時，寫成 HCL 換到的差異比對與紀錄沒有人使用：

- **資源有確定的刪除時間，也沒有別的資源依賴它**：試一項新服務、重現一個錯誤時開的主機。它刪除之後，沒有要維持的值。這個條件靠刪除時間成立，過了那個時間還在的資源就不符合，所以建立時要用標籤寫上負責人與到期日，並設一個會提醒的排程。
- **設定只影響一個人看到的畫面**：個人的查詢、釘選的頁面、臨時拼的監控圖表。遺失的後果是同一個人重新設定一次；值班的人開始依賴某一張圖表時，這個條件就不成立了。

**IaC 暫時做不到，所以先留在主控台的條件**，寫進 IaC 的條件成立時也一樣，因為這時沒有可以執行的設定檔。改動仍然可能造成外洩或中斷，在做得到之前，靠變更日誌與第二個人確認補上審查與紀錄：

- **業者要求先手動建立的資源**：第一個雲端帳號。存放 State 的 bucket 與 CI 登入用的角色看起來也有先後的難題，但可以用一份 State 放在本機的小設定檔建立，做法在 [IaC 工具選型與 state 地基](/devops/infra/01-minimal-iac/iac-tool-state-backend/) 的〈自管 backend 的雞生蛋問題〉；已經手動建好的，之後用 `import` 納管。
- **provider 還沒有支援這項設定**：AWS 上可以先查另一個 provider `awscc` 有沒有，它依 AWS 的 Cloud Control API 產生，跟主要的 `aws` provider 支援的項目不同；兩個都沒有時，等支援之後再納管。

資源寫進 IaC、而其中一個值由另一個系統持續調整時，留在外面的只有那個值。自動擴展的機器台數是一例：實跑時設定檔寫死台數 1、雲端上已經調整成 3，`plan` 就列出要改回 1，`apply` 會蓋掉自動擴展算出來的台數。設定檔宣告上限與下限，台數省略不寫，或寫了初始值再列進 `ignore_changes`，兩種寫法實跑都是 `No changes`。

重新啟動主機、手動觸發一次備份這類操作做完就結束，沒有要維持的值，不屬於設定，在主控台上做與這裡的條件無關。它們會重複發生時，花時間的是每次重做與重新查步驟，寫成腳本可以省下這段時間。

一項資源可能同時碰到兩邊的條件，這時寫進 IaC 的條件優先，範圍是碰到條件的那個資源。臨時開的測試主機有確定的刪除時間，但它的防火牆規則對整個網際網路開放 22 埠，改錯會外洩，而外洩的後果不會隨主機刪除而消失：寫進 IaC 的是那個 security group，主機本身可以留在主控台。

兩邊的條件也可能都不成立：一個人維護、只有一套環境的服務，告警通知信裡的顯示名稱這類設定，改錯不會中斷服務，也沒有納管的資源依賴它。這時比較的是寫 HCL 的時間，與之後每次查改動多花的時間乘上次數。很少修改、改的人也只有自己時，差異比對用不到，留在主控台，並在變更日誌記下改了什麼與為什麼，就查得到原因；第二個人開始修改它，或要建第二套環境時，條件改變，再寫進 IaC。

### 留在主控台的設定要另外保存的紀錄

只留在主控台的設定，缺的紀錄是修改的原因、前後版本，以及它刻意不納管的說明，各有對應的做法：

- **原因**：修改的人每改一次在變更日誌寫一筆，欄位與範例在 [手動環境的可控底線與納管準備](/devops/infra/before-infra/manual-environment-baseline/) 的〈讓變更留下痕跡〉。資源有描述欄位時，把原因與負責人也寫進去，看主控台的人當場就讀得到。
- **前後版本**：用唯讀的 API 把設定匯出成 JSON、排序之後提交到 repo，兩次匯出之間就能用 `diff` 比對；先排序，`diff` 才只列出值的改動，不列出順序的改動。這份檔案只用來看，修改仍然在主控台上做；它跟 IaC 的差別是沒有工具會依它把設定改回來。不想自己維護匯出的排程時，AWS Config 也記錄前後的設定，另外計費。
- **刻意不納管的說明**：在 repo 裡列一份清單，寫出哪些資源只在主控台管理，並在備註欄寫出符合上面哪一個條件。沒有這份清單時，盤點的人看到一個不在 State 裡的資源，分不出它是刻意留下的還是忘記納管的。清單的格式在 [兩套真相並存的過渡期操作](/devops/infra/takeover/partial-iac-dual-truth-operation/) 的〈規則三：記錄哪些資源歸誰管〉。

決定把設定留在主控台時，也要決定稽核紀錄保存多久：漏寫變更日誌的那一次修改，修改者只有稽核紀錄查得到。90 天不夠用時，要事先建立 trail 把事件存到 S3，trail 只送出建立之後的事件。

修改這些設定的人需要主控台的寫入權限。團隊成員平常使用的身分只有唯讀權限的做法，管的是已經納管的資源，理由在 [Console 唯讀鐵律與最小可行資源集合](/devops/infra/01-minimal-iac/console-readonly-minimal-viable/) 的〈鐵律靠權限落地，不靠自律〉；清單上留在主控台的資源，另外給範圍只涵蓋它們的寫入角色，分級的方式在 [團隊權限分級與存取管理](/devops/infra/02-identity-credentials/team-access-management/) 的〈權限分級：admin / operator / viewer〉。

## 緊急修改寫回 repo：寫在 security group 內的規則與各自成為資源的規則

服務中斷時先在主控台上改納管的資源，省掉的是 PR 與 `apply` 的等待。代價是從改完到寫回之前，repo 與現況不同：這段期間任何人對同一份 State 跑 `apply`，都可能把修正蓋掉。所以改的人在服務恢復之後要先把改了哪幾處記進變更日誌、通知其他會跑 `apply` 的人，並在下一次 `apply` 之前寫回；這幾步的順序在 [兩套真相並存的過渡期操作](/devops/infra/takeover/partial-iac-dual-truth-operation/) 的〈規則二：不手動改 managed 資源〉。寫回的做法依規則的宣告方式而不同。

規則寫在 `ingress` 裡時，新增、修改或刪除都是照主控台上的值改 `ingress` 區塊，不需要 `import`；實跑新增一條，設定檔補上相同的值之後 `plan` 沒有差異。把 `ingress` 區塊全部刪掉則不等於宣告「沒有規則」：實跑時 `plan` 回報 `No changes`，雲端上的規則還在。

規則各自是一個資源時，依緊急修改的內容分開處理：

- **改了既有規則的值**：把設定檔裡那個資源的值改成相同的值，不需要 `import`，因為它已經在 State 裡。
- **刪掉既有的規則**：從設定檔刪掉那個資源，否則 `plan` 會把它列成要新建的規則。
- **新增規則**：新的規則不在 State 裡，只加 HCL 的話，`plan` 會把它當成要新建的規則，`apply` 時 API 以 `InvalidPermission.Duplicate` 拒絕（實跑在 moto 上得到這個錯誤；AWS 的定義在 [Error codes for the Amazon EC2 API](https://docs.aws.amazon.com/AWSEC2/latest/APIReference/errors-overview.html)）。要用 `import` 區塊把雲端上那一條對應到設定檔裡的資源：

```hcl
import {
  to = aws_vpc_security_group_ingress_rule.monitoring
  id = "sgr-0123456789abcdef0"
}
```

`to` 是寫回之後這條規則在設定檔裡的資源名稱，由寫回的人取；`id` 是佔位的規則 ID，實際的值在主控台的規則列表或 `aws ec2 describe-security-group-rules` 的輸出裡。執行 `tofu plan -generate-config-out=generated.tf` 時，OpenTofu 依雲端上的值把對應的 HCL 寫進 `generated.tf`，這個檔名可以自己取，檔案不能已經存在。實跑的結果是 `Plan: 1 to import, 0 to add, 0 to change, 0 to destroy.`，套用之後再跑一次 `plan`，回報 `No changes`。這個功能在 OpenTofu 文件裡標為實驗性質（[Generating configuration](https://opentofu.org/docs/language/import/generating-configuration/)），產生的內容要修改過才能提交：這次產生的檔案把 security group 的 ID 寫成固定的字串，還留著幾個值是 `null` 的欄位，要把 ID 改成引用 `aws_security_group` 資源，並刪掉那幾個欄位。其他要審查的項目在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/) 的〈生成 HCL 的 review 要點〉。

這個 security group 有獨占清單時，新規則的 ID 要在同一個 PR 加進 `ingress_rule_ids`。實跑時只加了 `import` 與規則的 HCL、沒有改清單，`plan` 是 `1 to import, 0 to add, 1 to change`，`apply` 回報成功，而剛匯入的規則同時被獨占清單移除，緊急修正就此失效；把 ID 也加進清單之後是 `1 to import, 0 to add, 0 to change`，規則留著。

寫回的 PR 上，`plan` 沒有差異或只有 `import`，代表寫進設定檔的部分已經跟現況一致，不代表緊急修改都寫回了：規則各自是資源時，當時加了兩條而只寫回一條，漏掉的那一條 `plan` 不會列出。所以寫回的人要拿變更日誌逐筆核對。`plan` 還有其他差異時，那些差異會跟著這次 `apply` 一起生效，要先分辨它們是誰改的。寫回的人在 commit message 寫出那次故障、修改的原因與時間，之後查這條規則的人就不必回頭翻稽核紀錄。

緊急時才需要的寫入權限怎麼給、用完怎麼收回，寫在 [團隊權限分級與存取管理](/devops/infra/02-identity-credentials/team-access-management/) 的〈臨時提權（break-glass）〉。

## 主控台與 IaC 在各成本面向降低與帶進的成本

照 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 列的面向逐一看，兩邊的作用如下：

| 面向           | 主控台                                                                                         | IaC                                                                                                                                            |
| -------------- | ---------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| 可見性成本     | 降低：看一個資源現在的值與它關聯的資源。帶進：查修改者要到稽核紀錄，查原因要靠修改的人另外記錄 | 降低：查改動的時間、作者與原因，以及納管的資源跟現況的差異。帶進：repo 的值可能過期；沒納管的資源、被忽略的屬性與部分沒宣告的屬性，`plan` 不列 |
| 知識成本       | 降低：表單列出可以設的選項，第一次接觸一項服務時不必先知道欄位名稱                             | 帶進：HCL、State、`plan` 輸出的讀法，以及哪些屬性改了會重建資源                                                                                |
| 重複與遺忘成本 | 帶進：第二套環境要逐頁重做，隔一段時間再做要重新找到每個頁面                                   | 降低：同一份設定檔再執行一次。帶進：provider 與工具的版本要更新                                                                                |
| 等待成本       | 降低：按下儲存就生效                                                                           | 帶進：PR、審查與 `apply` 的時間；State 裡的資源越多，`plan` 讀取越久                                                                           |
| 資源成本       | 不適用：主控台由雲端業者執行，不佔團隊的機器                                                   | 帶進：執行 `plan` 與 `apply` 的 CI runner，用量隨執行次數與 State 裡的資源數增加                                                               |
| 財務成本       | 帶進：主控台本身不收費；稽核紀錄要保存超過預設期限時，付儲存的費用                             | 帶進：State 的儲存費用與 CI 的執行時間；選用託管的 IaC 平台時另有平台費用                                                                      |
| 協作成本       | 帶進：兩個人先後改同一項設定時，後改的人看不到前一個人的理由；交接要逐頁說明                   | 降低：交接的人讀 repo 與 PR。帶進：兩個 PR 改到同一份 State 時要排隊執行                                                                       |
| 故障面與責任   | 帶進：改錯的設定在生效之前沒有人審查                                                           | 降低：生效之前看得到差異。帶進：`apply` 蓋掉沒寫回的緊急修改；State 遺失或外洩                                                                 |

寫出 HCL 本身要花的工時不在這組面向裡，比較時另外算在 IaC 那一邊。

兩欄降低的項目不重疊：主控台縮短的是看現況、第一次上手與等修改生效的時間，IaC 縮短的是查改動來源、比對差異、重做與交接的時間。所以納管的資源，日常的分工是在主控台看、在 repo 改，緊急時才先在主控台改再寫回；不納管的那些，在主控台改，用變更日誌、匯出的設定與清單補上缺的紀錄。

這個分工要維持有效，要有人定期查 `plan` 不列的改動。排程執行的 `plan` 查得到宣告過的屬性被改掉。它不列的有四種，各有查法：

- 規則各自寫成資源時，多出來的規則由獨占清單列出；規則寫在 `ingress` 裡時，`plan` 自己就列得出來，不加獨占清單，因為它管的是各自成為資源的規則。
- 影響存取、加密與資料保留的設定，寫進設定檔之後才一定比對得到。
- 沒納管的資源，由雲端的資源清單減去 State 裡的資源找出來，再對照刻意不納管的清單。
- 被忽略的屬性，照註解寫的那個系統查實際的值。

`plan` 回報 `No changes` 時，能確定的只有納管的資源上宣告過、而且沒有被忽略的屬性跟現況一致。要確認是否有人在主控台做過其他修改，得看上面幾項檢查與稽核紀錄。
