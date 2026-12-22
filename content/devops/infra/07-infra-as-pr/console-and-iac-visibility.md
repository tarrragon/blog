---
title: "雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，plan 比對不到的改動，以及設定只留在主控台的條件"
date: 2026-12-22
description: "主控台、稽核紀錄、repo 與 plan 各自看得到一項雲端設定的哪些資訊；在主控台改 security group 規則、多加規則、建立新資源與開啟沒宣告的功能之後，plan 列出與不列出的改動，以 OpenTofu 與模擬的 AWS API 實測，以及不列出時的查法；依改錯的後果、是否重複建立、是否有別的資源依賴、存續時間與 provider 是否支援，判斷設定寫進 IaC 或留在主控台，以及留下時要補的紀錄與寫入權限；緊急修改要撤回或寫回 repo 的判斷與做法，以及兩邊在各成本面向的作用"
slug: "console-and-iac-visibility"
weight: 4
tags: ["infra", "iac", "opentofu", "terraform", "drift", "cost", "aws"]
---

這篇整理一個團隊同時使用雲端主控台（console，雲端業者提供的網頁管理介面）與 [Infrastructure as Code (IaC)](/devops/infra/knowledge-cards/iac/) 時，兩邊怎麼分工：

- 一項雲端設定有哪些資訊要查（現在的值、誰在什麼時候改的、為什麼改、跟 repo 的差異），以及主控台、稽核紀錄、repo 與 `plan` 各自看得到哪幾項。
- 主控台與 IaC 各自縮短哪一段查詢的時間，又各自帶進什麼成本。
- 有人在主控台改了設定之後，`plan` 列出哪些改動、不列出哪些改動，以及不列出時怎麼找到它們。
- 哪些設定要寫進 IaC、哪些設定只留在主控台是合理的，以及留在主控台時要另外保存的紀錄與寫入權限的範圍。
- 出事時先在主控台改掉的設定，之後要撤回還是寫回 repo，以及怎麼寫回，以 security group 的規則為例。
- 主控台與 IaC 在知識、重複與遺忘、等待、資源、財務、協作成本與故障面的作用。

`plan` 列出 repo 宣告的值跟雲端上的值之間的差異，不改動雲端；`apply` 依這份差異改動雲端（見 [terraform plan / apply](/devops/infra/knowledge-cards/terraform-plan-apply/) 卡）。兩個指令都經由 provider 讀寫雲端，provider 是 IaC 工具用來呼叫某一家業者 API 的外掛。

這篇寫的 `plan` 行為用 OpenTofu 1.13.12 與 AWS provider 6.75.0 實跑，雲端換成在本機模擬 AWS API 的 moto 5.2.7，主控台上的修改換成直接呼叫同一組 API。主控台的畫面與稽核紀錄不在模擬的範圍裡，那兩項依 AWS 文件寫。文中的 `tofu` 指令在 Terraform 上是同名的 `terraform` 指令，這次沒有在 Terraform 上重跑。

已經累積的差異怎麼逐條分類，在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/)；既有資源怎麼成批納入 IaC，在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/)；`plan` 與 `apply` 怎麼放進 CI，在 [Terraform CI Pipeline 設定指南](/devops/infra/07-infra-as-pr/terraform-ci-pipeline-setup/)。

## 查一項雲端設定時要的資訊：現在的值、改的人與時間、原因、跟 repo 的差異

可見性成本是一個人從想知道系統狀態到知道之間花的時間，這個定義寫在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈可見性成本：看出系統現在處在什麼狀態〉。套到雲端設定上，「狀態」要拆成幾項資訊，因為它們存放的位置不同。

以監控主機收不到 API 主機的指標為例。值班的工程師要先知道 API 主機的 [Security Group](/devops/infra/knowledge-cards/security-group/) 現在有哪些規則，一條規則由一個來源與它連得到的連接埠組成；看到少了一條規則之後，要知道是誰在什麼時候刪掉的；決定要不要加回去之前，要知道當初為什麼刪；加回去之後，還要知道這條規則會不會在下一次部署時又消失。這些資訊分散在主控台、稽核紀錄、repo 與 `plan`；表的最後一列另外列出 IaC 沒有管理的資源（下文稱沒有納管的資源）在哪裡看得到，因為這種資源在 repo 裡查不到任何一項：

| 要知道的事       | 主控台                                        | 稽核紀錄（AWS 是 CloudTrail）              | repo 裡的 IaC 設定                             | `plan`                                         |
| ---------------- | --------------------------------------------- | ------------------------------------------ | ---------------------------------------------- | ---------------------------------------------- |
| 資源現在的值     | 看得到                                        | 只有每次修改的內容，要自己拼出現在的值     | 只有宣告的值，跟現在的值可能不同               | 只印出有差異的屬性                             |
| 誰在什麼時候改的 | security group 的頁面不列；少數服務有版本紀錄 | 看得到，含主控台上的操作，限保存期限內     | 看得到經過 repo 的修改；主控台上的修改沒有紀錄 | 看不到                                         |
| 為什麼改         | 只有填了描述欄位才有                          | 看不到                                     | commit message 與 PR 寫了才有                  | 看不到                                         |
| 跟 repo 的差異   | 看不到                                        | 看不到                                     | 看不到                                         | 看得到納管的資源跟 repo 的差異，有幾種改動不列 |
| 沒有納管的資源   | 看得到，要逐個服務與區域找                    | 看得到建立它的那次操作，超過保存期限就沒有 | 看不到                                         | 看不到                                         |

表裡沒有一欄涵蓋全部的列，所以查的人要依資訊的種類分別到兩邊看。主控台上的修改由誰、在什麼時候做的，在 security group 的頁面與 repo 都查不到，要查稽核紀錄。

## 主控台縮短的查詢時間與帶進的成本

主控台把資源現在的值、關聯的資源與監控圖表放在同一組頁面上。值班的工程師從 API 主機點進它的 security group，就看得到現在的規則；用 CLI 查同一件事，要先查主機套用了哪幾個 security group，再查那幾個 security group 的規則。

在主控台上修改 security group 這類設定之後，資源頁面顯示的是新的值，舊的值與修改的原因都不在頁面上。各服務的頁面不同：IAM 的客戶管理政策最多保留五個版本，主控台看得到舊版（[Versioning IAM policies](https://docs.aws.amazon.com/IAM/latest/UserGuide/access_policies_managed-versioning.html)）。沒有版本紀錄的那些設定，之後要查這次修改時，要多花時間找下面幾項：

- **舊的值**：AWS 的稽核紀錄 CloudTrail 記下每次修改呼叫的 API 與參數，舊的值多半要從更早的一次修改推回來。事先開啟 AWS Config 並設定要記錄的資源時，它會留下每次改動前後的設定，就不必推（[What Is AWS Config?](https://docs.aws.amazon.com/config/latest/developerguide/WhatIsConfig.html)）。
- **修改者**：CloudTrail 的事件帶著呼叫者的身分。沒有另外建立 trail（把事件持續存到 S3 的設定）時，事件歷史只涵蓋每個區域最近 90 天的管理事件（management event，建立、修改、刪除資源這類呼叫），更早的修改查不到是誰做的（[Working with CloudTrail event history](https://docs.aws.amazon.com/awscloudtrail/latest/userguide/view-cloudtrail-events.html)）。IAM 這類全球服務的事件記在 `us-east-1`，要切到那個區域查（[CloudTrail concepts](https://docs.aws.amazon.com/awscloudtrail/latest/userguide/cloudtrail-concepts.html)）。
- **修改的來源**：用主控台工作階段的憑證發出的呼叫，事件會另外帶 `sessionCredentialFromConsole` 欄位，值是 `true`；這是選填的欄位，沒有出現不代表那次操作不是從主控台做的（[CloudTrail record contents](https://docs.aws.amazon.com/awscloudtrail/latest/userguide/cloudtrail-event-reference-record-contents.html)）。
- **原因**：稽核紀錄不含原因，要靠修改的人另外寫下來。

## IaC 縮短的查詢時間與帶進的成本

用 IaC 管理時，工程師把設定的值寫成 repo 裡的文字檔，所以改動有前後版本、有作者與時間，PR 上還有審查的討論。工程師對規則所在的檔案跑 `git log -p <檔案>` 或 `git blame <檔案>`，就查得到某一條規則是哪一次 commit 加的、為什麼加。`plan` 再把宣告的值跟現況（資源在雲端上現在的值）比對，差異不必由人逐頁對照。

用 IaC 管理時，查詢上帶進的成本如下：

- **讀 repo 的人可能讀到過期的值**：repo 記的是宣告的值，不是現況。有人在主控台改過之後，repo 與現況就不同，這種差異稱為 [Drift（設定漂移）](/devops/infra/knowledge-cards/drift/)。還沒跑 `plan` 之前，repo 裡沒有任何訊號，只看 repo 排查的人，會依一條在雲端上不存在的規則往下推論；跑了 `plan`，也只列得出它比對範圍內的差異。
- **看差異要先有執行環境**：`plan` 需要讀得到 [State（IaC 狀態檔）](/devops/infra/knowledge-cards/state/) 與雲端資源的權限、對應版本的 provider，以及等它逐一讀取資源的時間。只想看一條規則現在的值時，這比打開主控台慢。
- **查修改者時多一步**：CI 執行 `apply` 時，CloudTrail 記下的呼叫者是 CI 使用的角色，預設看不出是誰提出修改的，修改的人與原因要從 repo 查。CI 取得角色時可以把 PR 編號寫進工作階段的名稱（role session name），稽核紀錄就對得回那個 PR。

對一個納管的資源，稽核紀錄裡出現 CI 角色以外的寫入操作時，那一次沒有經過 CI。呼叫者是人時，可能是在主控台改的，也可能是在自己的電腦上跑 `apply`；呼叫者是自動擴展這類雲端服務時，是服務依設定調整資源，不是有人繞過 repo。

## plan 比對得到與比對不到的主控台改動

`plan` 比對的是**納管**的資源，也就是登記在 State 裡的資源；用 `apply` 建立或用 `import` 納入的資源才會登記進去。資源沒有納管時，`plan` 完全不讀它。對每一個納管的資源，`plan` 先讀回現況，再跟設定檔比對，屬性依設定檔怎麼寫分成三種結果：

- **宣告過的屬性**：provider 讀得回現況時，跟宣告的值不同就列成差異。
- **沒有宣告的屬性**：依 provider 怎麼定義那個屬性而不同。security group 的 `tags` 沒有宣告時，等於宣告沒有標籤，雲端上有標籤就列成差異；`ingress` 沒有宣告時，`plan` 沿用雲端上的規則，不列差異。要知道手上的屬性是哪一種，在測試環境改一次再跑 `plan`。
- **被忽略的屬性**：列在資源的 `lifecycle` 區塊的 `ignore_changes` 裡，宣告過也不比對，用在值由別的系統調整的屬性，例如自動擴展調整的機器台數。

AWS 的 security group 規則另有兩種宣告方式，`plan` 對它們的反應不同。**內嵌規則**（in-line rules）寫在 `aws_security_group` 的 `ingress` 區塊裡，**獨立規則**是每條規則各寫一個資源：

```hcl
# 內嵌規則
resource "aws_security_group" "api" {
  name   = "api"
  vpc_id = aws_vpc.main.id

  ingress {
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = ["10.0.0.0/16"]
  }
}

# 獨立規則：aws_security_group.api 裡不寫 ingress
resource "aws_vpc_security_group_ingress_rule" "https" {
  security_group_id = aws_security_group.api.id
  from_port         = 443
  to_port           = 443
  ip_protocol       = "tcp"
  cidr_ipv4         = "10.0.0.0/16"
}
```

區塊裡的 `api`、`https` 與 `main` 是示範用的資源名稱，連接埠與來源換成服務實際要開放的值。

實測涵蓋上面三種屬性、兩種規則宣告方式，以及沒有納管的資源：先用 `apply` 建好資源、確認 `plan` 沒有差異，再各做一種修改。

| 設定檔的寫法                                 | 直接呼叫 API 做的修改                               | `plan` 的結果    | 下一次 `apply` 之後            |
| -------------------------------------------- | --------------------------------------------------- | ---------------- | ------------------------------ |
| 獨立規則                                     | 把規則的來源從 `10.0.0.0/16` 改成 `0.0.0.0/0`       | 列出差異         | 改回 `10.0.0.0/16`             |
| 獨立規則                                     | 刪掉一條規則                                        | 列成要新建的規則 | 沒有實測；依 `plan` 會重新建立 |
| 獨立規則                                     | 多加一條規則                                        | `No changes`     | 多出來的規則還在               |
| 內嵌規則                                     | 多加一條規則                                        | 列出差異         | 多出來的規則被刪掉             |
| 內嵌規則，`ingress` 列在 `ignore_changes` 裡 | 多加一條規則                                        | `No changes`     | 多出來的規則還在               |
| security group 沒有宣告 `tags`               | 加一個標籤                                          | 列出差異         | 標籤被移除                     |
| IAM 角色                                     | 替角色多附加一份政策                                | `No changes`     | 附加的政策還在                 |
| RDS 資料庫宣告了 `password`                  | 改掉主密碼                                          | `No changes`     | 沒有實測                       |
| S3 bucket 沒有宣告物件版本控制               | 開啟物件版本控制（S3 Versioning，保留物件的舊版本） | `No changes`     | 仍然是開啟                     |
| S3 bucket 沒有宣告公開存取封鎖               | 關掉公開存取封鎖                                    | `No changes`     | 沒有實測                       |
| 設定檔沒有這個資源                           | 建立一個新的 security group                         | `No changes`     | 沒有實測；`plan` 沒有讀到它    |

監控主機收不到指標的那個例子，屬於表裡「刪掉一條規則」：規則還寫在設定檔裡時，`plan` 把它列成要新建，下一次 `apply` 會加回去。

獨立規則的來源被改掉時，`plan` 印出下面這段差異：

```text
  ~ resource "aws_vpc_security_group_ingress_rule" "https" {
      ~ cidr_ipv4              = "0.0.0.0/0" -> "10.0.0.0/16"
        id                     = "sgr-4c9588546f68b7141"
        # (8 unchanged attributes hidden)
    }
```

箭頭左邊是現況，右邊是 `apply` 之後的值，也就是 repo 宣告的值。輸出沒有修改者與時間，要拿 security group 的 ID 到稽核紀錄查，查詢的指令在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/) 的〈故意的 drift vs 意外的 drift〉。輸出裡 `sgr-` 開頭的是規則的 ID，security group 的 ID 以 `sg-` 開頭，在主控台上看得到。

團隊可以定期跑 `plan`，用它發現主控台上的修改，這時的指令是 `tofu plan -detailed-exitcode`：exit code 0 是沒有差異、2 是有差異、1 是執行失敗；不加這個選項時，有沒有差異都回傳 0，排程的腳本沒有依據決定要不要通知。接進 CI 的說明在 [Console 唯讀鐵律與最小可行資源集合](/devops/infra/01-minimal-iac/console-readonly-minimal-viable/) 的〈drift 偵測〉。

### 主控台多加的 security group 規則：內嵌規則、獨立規則與獨占清單各自的結果

內嵌規則宣告的是「這個 security group 的全部進站規則」，多出來的一條就是差異，`apply` 會刪掉它：在主控台加了規則的人看到服務恢復，下一次有人為了別的事跑 `apply`，規則消失，同一個故障再出現一次。這時 `plan` 的輸出不只有多出來的那一條，下面是多加一條 22 埠的規則之後的輸出，省略了值是空的欄位：

```text
      ~ ingress                = [
          - {
              - cidr_blocks      = [
                  - "0.0.0.0/0",
                ]
              - from_port        = 22
              - protocol         = "tcp"
              - to_port          = 22
            },
          - {
              - cidr_blocks      = [
                  - "10.0.0.0/16",
                ]
              - from_port        = 443
              - protocol         = "tcp"
              - to_port          = 443
            },
          + {
              + cidr_blocks      = [
                  + "10.0.0.0/16",
                ]
              + from_port        = 443
              + protocol         = "tcp"
              + to_port          = 443
            },
        ]
```

443 埠的規則沒有人改過，仍然印成先刪後加；`-` 與 `+` 兩邊都有的是沒有改動的規則，只出現在 `-` 的 22 埠才是多出來的。

獨立規則宣告的是「有這幾條規則」，State 裡沒有的規則不在比對範圍內。多出來的一條不會被刪，不加選項的 `plan` 也不列：臨時對外開放的連接埠因此一直開著，而定期的 `plan` 每次都回報沒有差異。較早的 `aws_security_group_rule` 也是一條規則一個資源，實跑時多加一條規則同樣是 `No changes`，在這裡屬於獨立規則。

使用獨立規則、又要發現多出來的規則時，可以加一個 `aws_vpc_security_group_rules_exclusive` 資源當**獨占清單**：它列出這個 security group 准許的全部規則 ID，清單以外的規則都算多出來的。

```hcl
resource "aws_vpc_security_group_rules_exclusive" "api" {
  security_group_id = aws_security_group.api.id
  ingress_rule_ids  = [aws_vpc_security_group_ingress_rule.https.id]
  egress_rule_ids   = []
}

# 替既有的 security group 加上獨占清單時，用 import 納入
import {
  to = aws_vpc_security_group_rules_exclusive.api
  id = "sg-0123456789abcdef0"
}
```

`import` 區塊的 `id` 是佔位的 security group ID。`egress_rule_ids` 是空清單，代表不准許任何出站規則，主機需要對外連線時要把出站規則的 ID 列進去。清單裡填的是 `sgr-` 開頭的規則 ID；`aws_security_group_rule` 的 `id` 不是這個格式，直接照填會對不上，要改用它的 `security_group_rule_id`，而這個屬性在一個資源寫了好幾個來源時是空的。

加上獨占清單之後再從 API 多開一條 22 埠的規則，實跑時 `plan` 列出多出來的規則 ID，`apply` 刪掉它。它不會阻止別人在主控台加規則，多出來的規則要等到下一次 `apply` 才移除。

替既有的 security group 加上獨占清單時，雲端上可能已經有沒寫進 repo 的規則，只有用 `import` 納入時 `plan` 才會先列出它們。實跑時雲端上已經多了一條 22 埠的規則：直接新建獨占清單，`plan` 只印出 `1 to add`，沒有提到那條規則，`apply` 之後它就消失了；用 `import` 納入，`plan` 把它的 ID 列在 `ingress_rule_ids` 底下要移除的項目。所以用 `import` 納入，並在 `apply` 之前逐條判斷列出的規則：還在用的先納管並加進清單，判斷不出來的也先納管，等查清楚再刪。

獨立規則是否適合加獨占清單，看是否有別的來源會往這個 security group 加規則。這可以從稽核紀錄判斷：新增規則的事件裡，呼叫者除了 CI 的角色之外還有誰。

- **規則只由一份設定檔寫入**：加上獨占清單。AWS provider 的文件建議用 `aws_vpc_security_group_ingress_rule`，並警告它與 `ingress` 區塊不要用在同一個 security group 上，因為兩邊會互相覆蓋（[aws_security_group](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group)）；加上獨占清單之後，多出來的規則也列得出來。
- **規則寫在幾份設定檔裡，或有程式在執行期加規則**：不加獨占清單，因為別的來源加的規則會被當成多出來的而刪掉。Kubernetes 的 AWS Load Balancer Controller 是一例，它會替後端主機的 security group 加上讓負載平衡器連進來的規則（[Security Groups](https://kubernetes-sigs.github.io/aws-load-balancer-controller/latest/deploy/security_groups/)），這些規則被刪掉之後，負載平衡器就連不到後端。這種 security group 也不適合用內嵌規則，原因相同。不加獨占清單是預設的情形，適合的就是這種用法（從比對範圍推論，provider 文件沒有說明預設的理由）。
- **已經用內嵌規則，而且只由一份設定檔寫入**：`plan` 自己就列得出多出來的規則，不需要獨占清單，也不必為了偵測改成獨立規則。

### 定期檢查 plan 不列的改動

`plan` 回報 `No changes` 時，能確定的是納管的資源上宣告過、沒有被忽略、而且 provider 讀得回現況的屬性跟現況一致。`plan` 比對的是執行當下的現況，改了又改回去的設定不會留下差異；要知道這段時間是否有人改過，查的是稽核紀錄。它不列的改動與各自的查法如下：

- **附加在納管資源上、各自是一個資源的項目**：多出來的獨立規則、多附加到 IAM 角色的政策都是。有人在主控台替納管的角色附加 `AdministratorAccess`，角色本身沒有差異，每一次 `plan` 都是 `No changes`。加上獨占清單之後 `plan` 就列得出來，IAM 角色對應的資源是 `aws_iam_role_policy_attachments_exclusive`；不能加獨占清單時，拿雲端上的清單減去 State 裡的清單。
- **沒有宣告的屬性與設定**：到主控台或用 API 查現況。影響存取、加密與資料保留的設定，值跟預設值相同也寫進設定檔，之後有人改掉它，`plan` 才列得出來；代價是設定檔變長，每個寫出來的值都要有人維護，所以其他屬性不必這樣寫。
- **被忽略的屬性**：在 `ignore_changes` 旁邊用註解寫出實際的值由誰決定，查的人再到那個系統看。
- **provider 讀不回現況的屬性**：資料庫的主密碼是一例，雲端的 API 不回傳密碼，`plan` 只比對設定檔與 State，有人在主控台重設密碼時它不列。查的是稽核紀錄裡修改資料庫的事件。
- **沒有納管的資源**：拿雲端上實際有的資源清單，減去 State 裡的清單，再排除刻意不納管的資源（見〈留在主控台的設定要另外保存的紀錄〉）。

被忽略的屬性需要註解，是因為雲端與 repo 任一邊的值改了，`plan` 都不列：實跑時把設定檔裡被忽略的規則來源改成另一個 IP 範圍，`plan` 回報 `No changes`，雲端維持舊的值。設定檔裡的那個值對已經建好的資源沒有作用，資源新建或重建時才會用到。

```hcl
  lifecycle {
    ignore_changes = [desired_capacity] # 實際台數由自動擴展決定
  }
```

沒有設 `ignore_changes` 是預設的情形，`plan` 比對每一個宣告過的屬性。值只由 repo 決定的資源適合維持這個預設，因為每一次偏離都會列出來（從機制推論，OpenTofu 的 [Resource Behavior](https://opentofu.org/docs/language/resources/behavior/) 沒有說明預設的理由）。

S3 有兩項設定容易漏掉。物件版本控制與公開存取封鎖（Block Public Access）在主控台上都是 bucket 的選項，在 provider 裡各由另一個資源宣告（`aws_s3_bucket_versioning` 與 `aws_s3_bucket_public_access_block`），只讀 bucket 那一段設定的人，看不出這兩項沒有宣告。沒有宣告時，實跑改動這兩項，`plan` 都是 `No changes`。

`tofu plan -refresh-only` 比對的是 State 上次記下的值與現況，用來查上一次 `apply` 之後，納管的資源在雲端上被改了什麼。實跑時，它列出了多加的獨立規則、多附加的 IAM 政策、被忽略的規則與 S3 的物件版本控制，原因是這幾項不論宣告過與否，都出現在納管的 security group、角色與 bucket 讀回來的屬性裡。讀不回來的它同樣不列：資料庫的主密碼、S3 的公開存取封鎖與新建的 security group 都沒有出現。輸出的 `+` 是雲端上比 State 多出來的內容，不是 `apply` 會做的改動。

`-refresh-only` 有兩個使用上的限制：

- **要在每次 `apply` 之前跑，並保存輸出**：`apply` 會把現況寫進 State，所以跑過一次 `apply` 之後，即使那次沒有改動任何資源，同一條多出來的規則就不再列出。CI 每天跑 `apply` 時，它最多只看得到一天之內的改動。寫成 `tofu apply -refresh-only` 時，它本身就會把現況寫進 State，之後同樣查不到這些改動。
- **不直接拿它的 exit code 當警報**：輸出裡有的項目不是任何人改的。資源剛建好、State 還沒有更新過時，它會列出 `tags = {}` 這類補上的空值；資料庫的可還原時間這類由雲端服務自己更新的屬性，也會列出來。

拿雲端的清單減去 State 的清單，不受跑過幾次 `apply` 影響。雲端那一份從各服務的列表 API 或 AWS Resource Explorer 這類資源盤點服務取得，用列表 API 時要逐個帳號與區域列；security group 的規則用 `aws ec2 describe-security-group-rules` 列。State 那一份要取資源的 ID，因為 `tofu state list` 印的是設定檔裡的名稱（`aws_security_group.api`），跟雲端的 ID 對不起來：

```bash
tofu show -json | jq -r '.values.root_module | recurse(.child_modules[]?)
  | .resources[]? | select(.mode == "managed")
  | [.type, (.values.security_group_rule_id // .values.id)] | @tsv'
```

這條指令取的欄位依資源而不同。有 `security_group_rule_id` 的資源取這一欄，因為 `aws_security_group_rule` 的 `id` 不是 `sgr-` 開頭，跟雲端的清單對不起來；一個資源寫了好幾個來源時這一欄是空的，要改用連接埠與來源比對。IAM 角色附加的政策沒有單獨的 ID，拿 State 裡的 `role` 與 `policy_arn` 跟 `aws iam list-attached-role-policies` 的輸出比對。使用內嵌規則的 security group 不必相減，`plan` 自己就列得出多出來的規則。

納入比對的資源由另外兩個部分決定。`recurse` 讓這條指令連子模組裡的資源一起取。`select` 排除 `data` 區塊：`data` 只讀取一個別處建立的資源，那個資源沒有納管，把它的 ID 算進 State 那一份，相減之後就看不到這個沒有納管的資源。資源分在幾份 State 時，幾份都要取。雲端那一份的列舉指令與找到之後的分類，在 [有半套 IaC 但文件缺失的環境接管](/devops/infra/takeover/partial-iac-no-docs/) 的〈哪些資源在 state 裡、哪些不在〉。只要找對整個網際網路開放的規則時，AWS Config 的規則可以持續檢查雲端上的現況，不管規則有沒有納管，做法在 [Security Group 稽核與清理](/devops/infra/03-network-foundation/security-group-audit-cleanup/) 的〈自動化持續治理〉。

## 寫進 IaC 或留在主控台的條件

設定寫進 IaC 要付出寫 HCL、審查與等待 `apply` 的時間，換到的是生效之前看得到差異、改動有紀錄，以及同一份設定可以再執行一次。整個環境什麼時候開始導入 IaC，在 [手動環境的可控底線與納管準備](/devops/infra/before-infra/manual-environment-baseline/) 的〈該開始導入 IaC 的訊號〉；下面的條件用來判斷單獨一項還沒有納管的設定，有兩種情形不必判斷：

- **資源已經納管，而且 provider 支援要改的那項設定**：在 repo 改。在主控台改它，修改會在下一次 `apply` 被蓋掉，或是留在雲端上而 `plan` 列不出來。
- **資源由另一個工具或服務建立並維護**：Kubernetes 的 controller 建立的 security group、自動擴展開出的主機、另一份 State 管的資源都是。把它 `import` 進來，兩邊會互相覆蓋；要納管的是產生它的那份設定。

**寫進 IaC 的條件**，下列任一項成立時，只留在主控台的後果是外洩、中斷、資料遺失、整套重做或改掉別人的修正，大於寫 HCL 花的時間：

- **改錯時會造成外洩、中斷或資料遺失**：防火牆規則、IAM 政策、bucket 的公開存取設定、DNS 紀錄、備份的保留天數、唯一一台提供服務的主機。在主控台上按下儲存就生效；寫進 IaC 之後，改的人在 `apply` 之前看得到差異，之後有人改掉宣告過的值，`plan` 也列得出來。團隊不只一個人時，還換到另一個人的審查。
- **同一組設定要建立超過一次**：dev 與 prod 各一套、另一個區域再建一套、每週開一次再刪掉的壓測環境，或故障後要在來不及逐頁重做的時間內重建。在主控台重做一次要逐頁對照舊環境，漏改一個有預設值的欄位時，主控台不會提示，兩套環境從那一刻起就不同。
- **之後會由別人來改，或稽核的範圍包含它**：後改的人在主控台上看不到前一個人為什麼這樣設，會把別人的修正改掉；稽核要的變更紀錄，在 repo 裡是 commit 與 PR，在主控台上要從稽核紀錄與聊天紀錄拼出來。
- **納管的資源依賴它**：設定檔裡寫著一把手動建立的加密金鑰的 ID，有人在主控台刪掉它再另建一把，ID 就改變，設定檔仍然指向舊的那一把，要到用這把金鑰的操作失敗時才會發現（從機制推論，沒有實跑）。

**紀錄沒有人用，所以留在主控台的條件**，下列任一項成立、而且寫進 IaC 的條件都不成立時，寫成 HCL 換到的差異比對與紀錄沒有人使用：

- **資源有確定的刪除時間，也沒有別的資源依賴它**：試一項新服務、重現一個錯誤時開的主機。它刪除之後，沒有要維持的值。這個條件靠刪除時間成立，過了那個時間還在的資源就不符合。
- **設定只影響一個人看到的畫面**：個人的查詢、釘選的頁面、臨時拼的監控圖表。遺失的後果是同一個人重新設定一次。值班的人開始依賴某一張圖表時，圖表遺失會影響到事故的處理，就要改照「改錯時會造成中斷」判斷。

**IaC 暫時做不到，所以先留在主控台的條件**，下列任一項成立時，即使寫進 IaC 的條件也成立，設定仍然先留在主控台，因為還寫不出可以執行的設定檔：

- **業者要求先手動建立的資源**：第一個雲端帳號。存放 State 的 bucket 與 CI 登入用的角色看起來也有先後的難題，但可以用一份 State 放在本機的小設定檔建立，做法在 [IaC 工具選型與 state 地基](/devops/infra/01-minimal-iac/iac-tool-state-backend/) 的〈自管 backend 的雞生蛋問題〉；已經手動建好的，之後用 `import` 納管。
- **provider 還沒有支援這項設定**：主控台上有這個選項，而在 provider 文件裡查不到，這個資源的參數沒有，名稱相近的其他資源也沒有。S3 的物件版本控制在 bucket 的參數裡看起來像沒有支援，實際由另一個資源宣告，所以要連名稱相近的資源一起找。AWS 另有依 Cloud Control API 產生的 `awscc` provider，`aws` 沒有而 `awscc` 有時，這項設定仍然寫得進 IaC，不屬於這一類。沒有支援的只是資源的一項設定時，留在主控台的也只有那一項，資源的其餘屬性照樣在 repo 改。

資源寫進 IaC 時，其中一個值可能要留在外面，常見的有兩種：

- **值由另一個系統持續調整**：自動擴展的機器台數是一例。實跑時在設定檔寫死台數 1、雲端上已經調整成 3，`plan` 就列出要改回 1，`apply` 會蓋掉自動擴展算出來的台數。設定檔宣告上限與下限，台數省略不寫，或寫了初始值再列進 `ignore_changes`，兩種寫法實跑都是 `No changes`。
- **值是機密**：資料庫的密碼、第三方的 API key 符合上面「改錯時會造成外洩」的條件，寫進設定檔卻會讓明文同時留在 repo 與 State 裡。寫進 IaC 的是存放機密的資源與它的存取權限，值另外寫入，做法在 [Tagging 規範與 Secrets 不進 code](/devops/infra/08-governance-habits/tagging-secrets/) 的〈IaC 怎麼引用 secret〉。

重新啟動主機、手動觸發一次備份這類操作做完就結束，沒有要維持的值，不屬於設定，在主控台上做與這裡的條件無關。它們會重複發生時，花時間的是每次重做與重新查步驟，寫成腳本可以省下這段時間。

一項資源可能同時符合「寫進 IaC」與「紀錄沒有人用」兩邊的條件，這時寫進 IaC 的條件優先，範圍是符合條件的那個資源。臨時開的測試主機有確定的刪除時間，但它的防火牆規則對整個網際網路開放 22 埠，改錯會外洩，而外洩的後果不會隨主機刪除而消失：寫進 IaC 的是那個 security group，主機本身可以留在主控台。

一項設定也可能哪一種條件都不符合：一個人維護、只有一套環境的服務，告警通知信裡的顯示名稱這類設定，改錯不會中斷服務，納管的資源也都不依賴它。這時比較的是寫 HCL 的時間，與之後每次查改動多花的時間乘上次數。很少修改、改的人也只有自己時，差異比對用不到，留在主控台，並補上〈留在主控台的設定要另外保存的紀錄〉列的紀錄就夠；第二個人開始修改它，或要建第二套環境時，就符合寫進 IaC 的條件。

### 留在主控台的設定要另外保存的紀錄

只留在主控台的設定，頁面上缺的是修改的原因、前後版本，以及它是刻意不納管的說明。原因寫進變更日誌，前後版本靠定期匯出，刻意不納管的說明寫進**不納管清單**，也就是 repo 裡列出哪些資源或設定只在主控台管理的一份清單。要補哪幾種，依留下的理由而不同：

| 留在主控台的理由                           | 要補的紀錄與檢查                                               | 理由                                         |
| ------------------------------------------ | -------------------------------------------------------------- | -------------------------------------------- |
| IaC 暫時做不到，改錯會外洩、中斷或資料遺失 | 變更日誌、前後版本、不納管清單，每次改動之前另外由第二個人確認 | 補上寫進 IaC 才有的審查、紀錄與差異比對      |
| IaC 暫時做不到，改錯的後果輕               | 變更日誌、不納管清單                                           | 之後查得到原因，provider 支援時也找得回來    |
| 有確定的刪除時間                           | 用標籤寫上負責人與到期日，並設一個會提醒的排程                 | 盤點的人靠標籤認得它，過期還在的有人重新判斷 |
| 只影響一個人的畫面                         | 不需要                                                         | 遺失時由同一個人重新設定                     |
| 哪一種條件都不符合                         | 變更日誌、不納管清單                                           | 之後查得到原因，盤點的人也知道不是忘記納管   |
| 由另一個工具或服務建立並維護               | 不納管清單，寫出產生它的工具                                   | 盤點的人知道它由哪一份設定管理               |

三種紀錄的做法如下：

- **變更日誌**：修改的人每改一次寫一筆，記下改了什麼與為什麼，欄位與範例在 [手動環境的可控底線與納管準備](/devops/infra/before-infra/manual-environment-baseline/) 的〈讓變更留下痕跡〉。資源有描述欄位時，把原因與負責人也寫進去，看主控台的人當場就讀得到。
- **前後版本**：用唯讀的 API 把設定匯出成 JSON、排序之後提交到 repo，兩次匯出之間就能用 `diff` 比對；先排序，`diff` 才只列出值的改動，不列出順序的改動。這份檔案只用來看，修改仍然在主控台上做；它跟 IaC 的差別是沒有工具會依它把設定改回來。不想自己維護匯出的排程時，AWS Config 也記錄前後的設定，另外計費。同一種匯出做法用在 BI 工具的權限上的例子，在 [1.22 給不寫 SQL 的人看資料：BI 工具的權限、資料庫唯讀角色與兩者的分工](/backend/01-database/bi-tool-permissions-and-database-roles/) 的〈BI 工具自己保存的資料：連線密碼、查詢結果快取與只在介面裡的權限設定〉。
- **不納管清單**：每一列寫出資源，只有其中一項設定不納管時也寫出那一項，並在備註欄寫出留下的理由。理由是 provider 還沒有支援時，寫出缺的參數，升級 provider 時逐項重查。沒有這份清單時，盤點的人看到一個不在 State 裡的資源，分不出它是刻意留下的還是忘記納管的。清單的格式在 [兩套真相並存的過渡期操作](/devops/infra/takeover/partial-iac-dual-truth-operation/) 的〈規則三：記錄哪些資源歸誰管〉，那一份同時列出已經納管的資源。

決定把設定留在主控台時，也要決定稽核紀錄保存多久：漏寫變更日誌的那一次修改，修改者只有稽核紀錄查得到。90 天不夠用時，要事先建立 trail 把事件存到 S3，trail 只送出建立之後的事件。

### 留在主控台的設定的寫入權限

修改留在主控台的設定，需要主控台的寫入權限。團隊成員平常只有唯讀權限時，在主控台上什麼都改不了，這能防止有人繞過 repo 改納管的資源，理由在 [Console 唯讀鐵律與最小可行資源集合](/devops/infra/01-minimal-iac/console-readonly-minimal-viable/) 的〈鐵律靠權限落地，不靠自律〉。負責維護留在主控台的設定的人，因此要另外有一個寫入角色，範圍只包含不納管清單上的項目、帶到期日標籤的臨時資源，以及查詢與圖表這類只影響自己畫面的項目；分級的方式在 [團隊權限分級與存取管理](/devops/infra/02-identity-credentials/team-access-management/) 的〈權限分級：admin / operator / viewer〉。

不納管的只是納管資源上的一項設定時，權限要縮到修改那一項的 API 動作。同一個動作也改得到其他屬性時縮不到那麼細，這個角色改得動納管的屬性，要靠改動前的第二個人確認與定期的 `plan` 補上。

## 緊急修改撤回或寫回 repo：判斷的依據，以及 security group 的內嵌規則、獨立規則與有獨占清單時的做法

服務中斷時先在主控台上改納管的資源，省掉的是 PR 與 `apply` 的等待。代價是從改完到寫回之前，repo 與現況不同：這段期間任何人對同一份 State 跑 `apply`，都可能把修正蓋掉。所以改的人在服務恢復之後要先把改了哪幾處記進變更日誌、通知其他會跑 `apply` 的人，並在下一次 `apply` 之前處理完。

處理的第一步是判斷每一處修改要撤回還是寫回。修改補的是原本設定的錯誤時，寫回 repo；修改只是為了排除故障、或放寬了存取而故障已經排除時，撤回。半夜為了除錯對整個網際網路開放的 22 埠、暫時關掉的公開存取封鎖都屬於要撤回的，把它們寫回，臨時的開放就成了 repo 宣告的值，之後的 `plan` 都是 `No changes`。撤回的做法依 `plan` 是否列出這處修改而不同：`plan` 列成差異的修改，`apply` 會改回宣告的值；`plan` 不列的修改，例如沒有獨占清單時多加的獨立規則，`apply` 不會動它，要在主控台改回去，再看一次現況確認。更多判斷的依據在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/) 的〈每條 drift 的處理決策〉。

決定寫回時，做法依改到的內容而不同：

- **納管資源的屬性**：把設定檔的值改成現況，原本沒有宣告的屬性補上宣告，不需要 `import`。資料庫的機型這類修改可能排到下一個維護時段才生效，這時寫進設定檔的是等待生效的值；生效之前 `plan` 可能仍然列出這項差異（[aws_db_instance](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_instance)），不代表寫錯。
- **機密值**：緊急重設了資料庫的密碼時，不把新值寫進設定檔，在存放機密的位置更新它。`plan` 不列這處修改，所以 `No changes` 不代表已經處理完。
- **由另一個資源宣告的設定**：補上那個資源的宣告，並用 `import` 納管。緊急開啟了 S3 的物件版本控制時，補的是 `aws_s3_bucket_versioning`。
- **被忽略的屬性**：設定檔沒有要改的值，記進變更日誌就好。

security group 的內嵌規則是 `aws_security_group` 的屬性，新增、修改或刪除都是照現況改 `ingress` 區塊，不需要 `import`；實跑新增一條，在設定檔補上同一條規則之後 `plan` 沒有差異。刪到一條都不剩時，要寫 `ingress = []`，不能只把區塊刪掉。區塊全部刪掉等於沒有宣告這個屬性，實跑時雲端上還有規則，`plan` 也回報 `No changes`：在 repo 刪掉最後一條規則來關閉連接埠的人，PR 合併、`apply` 成功，而連接埠仍然開著（從 `plan` 的結果推論，沒有實跑 `apply`）。寫成 `ingress = []` 時，實跑的 `plan` 列出要刪掉的規則，之後多加的規則也列得出來。

獨立規則各自是一個資源，依緊急修改的內容分開處理：

- **改了既有規則的值，規則 ID 沒有變**：把設定檔裡那個資源的值改成現況，不需要 `import`，因為它已經在 State 裡。實跑之後 `plan` 沒有差異。
- **刪掉既有的規則**：從設定檔刪掉那個資源，否則 `plan` 會把它列成要新建的規則。有獨占清單時，清單裡對它的引用也要一起刪，留著的話 `plan` 會以 `Reference to undeclared resource` 失敗。
- **換了來源的類型**：把來源從 IP 範圍換成另一個 security group 時，主控台不能直接改，要刪掉舊規則再新增一條（[Configure security group rules](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/changing-security-group.html)），規則 ID 因此不同，寫回時當成刪除加新增。
- **新增規則**：新的規則不在 State 裡，只加 HCL 的話，`plan` 會把它當成要新建的規則，`apply` 時 API 以 `InvalidPermission.Duplicate` 拒絕（實跑在 moto 上得到這個錯誤；AWS 的定義在 [Error codes for the Amazon EC2 API](https://docs.aws.amazon.com/AWSEC2/latest/APIReference/errors-overview.html)）。要用 `import` 區塊把雲端上那一條對應到設定檔裡的資源：

```hcl
import {
  to = aws_vpc_security_group_ingress_rule.monitoring
  id = "sgr-0123456789abcdef0"
}
```

`to` 是寫回之後這條規則在設定檔裡的資源名稱，由寫回的人取。`id` 是佔位的規則 ID，實際的值在主控台的規則列表，或 `aws ec2 describe-security-group-rules --filters Name=group-id,Values=<security group 的 ID>` 的輸出裡。`id` 的格式依 `to` 的資源類型而不同，在 provider 文件該資源的 Import 段查：`aws_security_group_rule` 用的是由 security group ID、方向、協定、連接埠與來源組成的字串，實跑時填 `sgr-` 開頭的 ID，`plan` 直接失敗。

規則的 HCL 有兩種寫法。自己寫好 `monitoring` 這個資源時，加上 `import` 區塊跑一般的 `tofu plan` 就好。還沒有寫時，執行 `tofu plan -generate-config-out=generated.tf`，OpenTofu 依現況把對應的 HCL 寫進 `generated.tf`；檔名可以自己取，檔案不能已經存在。這個功能在 OpenTofu 文件裡標為實驗性質（[Generating configuration](https://opentofu.org/docs/language/import/generating-configuration/)），產生的內容要修改過才能提交：這次產生的檔案裡，security group 的 ID 是固定的字串，還有幾個值是 `null` 的欄位，要把 ID 改成引用 `aws_security_group` 資源，並刪掉那幾個欄位。其他要審查的項目在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/) 的〈生成 HCL 的 review 要點〉。

寫回一條新規則時，兩種寫法完成之後的 `tofu plan` 都應該是 `Plan: 1 to import, 0 to add, 0 to change, 0 to destroy.`，寫回幾條，`import` 的數字就是幾。實跑時套用之後再跑一次 `plan`，回報 `No changes`。`change` 不是 0 時，看它列在哪個資源：列在規則上，代表 HCL 的值跟現況不同；列在獨占清單上，代表清單漏了新規則。

這個 security group 有獨占清單時，新規則要在同一個 PR 加進清單，也就是把那一行改成 `ingress_rule_ids = [aws_vpc_security_group_ingress_rule.https.id, aws_vpc_security_group_ingress_rule.monitoring.id]`。實跑時只加了 `import` 與規則的 HCL、沒有改清單，`plan` 是 `1 to import, 0 to add, 1 to change`，`apply` 回報成功，而剛匯入的規則同時被獨占清單移除，緊急修正就此失效；把新規則也加進清單之後是 `1 to import, 0 to add, 0 to change`，規則留著。

寫回的 PR 上，`plan` 沒有差異或只有 `import`，代表寫進設定檔的部分已經跟現況一致，不代表緊急修改都處理完了。當時加了兩條獨立規則而只寫回一條時，沒有獨占清單的話，`plan` 不會列出漏掉的那一條，它留在雲端上；有獨占清單的話，漏掉的那一條列在清單的 `change` 裡，`apply` 會刪掉它。所以寫回的人要拿變更日誌逐筆核對。`plan` 還有其他差異時，那些差異會跟著這次 `apply` 一起生效，要先到稽核紀錄分辨它們是誰改的。寫回的人在 commit message 寫出那次故障、修改的原因與時間，之後查這條規則的人就不必回頭翻稽核紀錄。

緊急時才需要的寫入權限怎麼給、用完怎麼收回，寫在 [團隊權限分級與存取管理](/devops/infra/02-identity-credentials/team-access-management/) 的〈臨時提權（break-glass）〉。

## 主控台與 IaC 在各成本面向的作用

〈主控台縮短的查詢時間與帶進的成本〉與〈IaC 縮短的查詢時間與帶進的成本〉寫的是可見性成本：主控台縮短看現況的時間，IaC 縮短查改動來源與比對差異的時間。[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 列的其他面向，兩邊的作用如下：

| 面向           | 主控台                                                                                   | IaC                                                                                                                        |
| -------------- | ---------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| 知識成本       | 降低：表單列出可以設的選項，第一次接觸一項服務時不必先知道欄位名稱                       | 帶進：要會 HCL、State 與 `plan` 輸出的讀法，以及哪些屬性改了會讓資源先刪除再重建                                           |
| 重複與遺忘成本 | 帶進：第二套環境要逐頁重做，隔一段時間再做要重新找到每個頁面                             | 降低：同一份設定檔再執行一次。帶進：provider 與工具的版本要更新                                                            |
| 等待成本       | 降低：按下儲存就生效                                                                     | 帶進：一次修改要經過 PR、審查與 `apply` 才生效；兩個 PR 改到同一份 State 時要排隊執行；State 裡的資源越多，`plan` 讀取越久 |
| 資源成本       | 不適用：主控台由雲端業者執行，不佔團隊的機器                                             | 帶進：執行 `plan` 與 `apply` 的 CI runner，用量隨執行次數與 State 裡的資源數增加                                           |
| 財務成本       | 主控台本身不收費。帶進：稽核紀錄要保存超過預設期限時的儲存費用；開啟 AWS Config 時的費用 | 帶進：State 的儲存費用與 CI 的執行時間；選用託管的 IaC 平台時另有平台費用                                                  |
| 協作成本       | 帶進：兩個人先後改同一項設定時，後改的人看不到前一個人的理由；交接要逐頁說明             | 降低：交接的人讀 repo 與 PR                                                                                                |
| 故障面與責任   | 帶進：改錯的設定在生效之前沒有人審查                                                     | 降低：改錯的設定在生效之前看得到差異，生效的次數減少。帶進：`apply` 蓋掉沒寫回的緊急修改；State 遺失或外洩                 |

知識成本那一列的重建，與故障面那一列的 State 遺失或外洩，後果如下。會讓資源先刪除再重建的修改，在 `plan` 裡標成 `-/+`，資料庫這類有狀態的資源因此會遺失資料，哪些屬性會觸發重建在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/) 的〈Stateful 資源的高風險 drift〉。State 記著每個資源的 ID 與全部屬性，遺失之後雲端上的資源都還在，但工具對不出設定檔裡的資源是雲端上的哪一個，下一次 `plan` 會把設定檔裡的資源全部列成要新建（從機制推論，沒有實跑）；外洩時，屬性裡的密碼也會外洩。State 的加密、版本保留與鎖定在 [IaC 工具選型與 state 地基](/devops/infra/01-minimal-iac/iac-tool-state-backend/) 的〈remote state backend：自管 vs 託管〉。

寫出 HCL 本身要花的工時不在這組面向裡，比較時另外算在 IaC 那一邊。

兩邊降低的項目不重疊：主控台縮短的是看現況、第一次上手與等修改生效的時間，IaC 縮短的是查改動來源、比對差異、重做與交接的時間，所以兩邊都留著用。看現況在主控台看。在哪一邊改，由資源是否納管決定：納管的資源在 repo 改，因為主控台上的修改會被 `apply` 蓋掉，或留在雲端上而 `plan` 列不出來，緊急時才先在主控台改，再撤回或寫回；沒有納管的資源，以及 provider 還沒有支援的那一項設定，在主控台改，依留下的理由補紀錄。這個分工要維持有效，還要有人定期檢查 `plan` 不列的改動，因為沒有獨占清單時多出來的規則、沒有納管的資源這類修改，不加選項的 `plan` 每次都回報 `No changes`。
