---
title: "雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回"
date: 2026-12-23
description: "環境已經用 IaC 管理、而有人在主控台改 security group 規則、加標籤、附加 IAM 政策、改 S3 設定或建立新資源之後，plan 是否列出、下一次 apply 是否改回去，以 OpenTofu 與模擬的 AWS API 實測；多加的 security group 規則在各種宣告方式下的結果，以及獨占清單適用的條件；plan 回報沒有差異時，各類改動要到哪裡查；緊急修改要撤回或寫回 repo 的判斷，以及寫回時改設定檔、import 與核對的做法"
slug: "console-changes-in-plan-and-apply"
weight: 5
tags: ["infra", "iac", "opentofu", "terraform", "drift", "security-group", "aws"]
---

這篇整理環境已經用 [Infrastructure as Code (IaC)](/devops/infra/knowledge-cards/iac/) 管理、而有人在雲端主控台（console，雲端業者提供的網頁管理介面）改了設定或另外建立資源之後，`plan` 與 `apply` 各自的結果，以及這些改動怎麼處理：

- `plan` 比對哪些資源與哪些屬性，以及改掉或刪掉一條 security group 規則、加標籤、替 IAM 角色附加政策、改 S3 的設定、建立新資源之後，`plan` 是否列出、下一次 `apply` 是否改回去。
- 在主控台替 security group 多加一條規則時，內嵌規則（寫在 security group 資源裡）與獨立規則（每條規則各寫一個資源）的結果差在哪裡，獨占清單（列出准許的全部規則，讓 `plan` 列得出多出來的規則）怎麼加到既有的 security group 上，以及哪些 security group 不適合加。
- `plan` 回報沒有差異時，它不列的改動有哪幾類、各自到哪裡查，以及 `-refresh-only` 與清單相減兩種查法的限制。
- 緊急時先在主控台做的修改，撤回或寫回 repo 的判斷，以及寫回時什麼情形只改設定檔、什麼情形要 `import`、寫回之後怎麼核對。

`plan` 列出 repo 宣告的值跟雲端上的值之間的差異，不改動雲端；`apply` 依這份差異改動雲端（見 [terraform plan / apply](/devops/infra/knowledge-cards/terraform-plan-apply/) 卡）。兩個指令都經由 provider 讀寫雲端，provider 是 IaC 工具用來呼叫某一家業者 API 的外掛。

這篇寫的 `plan` 行為用 OpenTofu 1.13.12 與 AWS provider 6.75.0 實跑，雲端換成在本機模擬 AWS API 的 moto 5.2.7，主控台上的修改換成直接呼叫同一組 API。主控台的畫面與稽核紀錄不在模擬的範圍裡，那兩項依 AWS 文件寫。文中的 `tofu` 指令在 Terraform 上是同名的 `terraform` 指令，這次沒有在 Terraform 上重跑。

一項設定要寫進 IaC 還是留在主控台、改動的人與原因要到哪裡查，在 [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/)；接手一個環境時已經累積的差異怎麼逐條分類，在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/)；既有資源怎麼成批納入 IaC，在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/)；`plan` 與 `apply` 怎麼放進 CI，在 [Terraform CI Pipeline 設定指南](/devops/infra/07-infra-as-pr/terraform-ci-pipeline-setup/)。

## plan 比對得到與比對不到的主控台改動

`plan` 比對的是**納管**的資源，也就是登記在 [State（IaC 狀態檔）](/devops/infra/knowledge-cards/state/) 裡的資源；用 `apply` 建立或用 `import` 納入的資源才會登記進去。資源沒有納管時，`plan` 不比對它，有人新建它或改掉它都不會列出來。對每一個納管的資源，`plan` 先讀回現況（資源在雲端上現在的值），再跟設定檔比對，比對的結果依屬性在設定檔裡怎麼寫而不同：

- **宣告過的屬性**：provider 讀得回現況時，跟宣告的值不同就列成差異。
- **沒有宣告的屬性**：依 provider 怎麼定義那個屬性而不同。[Security Group](/devops/infra/knowledge-cards/security-group/) 的 `tags` 沒有宣告時，等於宣告沒有標籤，雲端上有標籤就列成差異；`ingress` 沒有宣告時，`plan` 沿用雲端上的規則，不列差異。要知道手上的屬性是哪一種，在測試環境改一次再跑 `plan`。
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

實測涵蓋宣告過、沒有宣告與被忽略的屬性，內嵌與獨立兩種規則宣告方式，以及沒有納管的資源：先用 `apply` 建好資源、確認 `plan` 沒有差異，再各做一種修改。

| 設定檔的寫法                                 | 直接呼叫 API 做的修改                               | `plan` 的結果    | 下一次 `apply` 之後            |
| -------------------------------------------- | --------------------------------------------------- | ---------------- | ------------------------------ |
| 獨立規則                                     | 把規則的來源從 `10.0.0.0/16` 改成 `0.0.0.0/0`       | 列出差異         | 改回 `10.0.0.0/16`             |
| 獨立規則                                     | 刪掉一條規則                                        | 列成要新建的規則 | 沒有實測；依 `plan` 會重新建立 |
| 獨立規則                                     | 多加一條規則                                        | `No changes`     | 多出來的規則還在               |
| 內嵌規則                                     | 多加一條規則                                        | 列出差異         | 多出來的規則被刪掉             |
| 內嵌規則，`ingress` 列在 `ignore_changes` 裡 | 多加一條規則                                        | `No changes`     | 多出來的規則還在               |
| security group 沒有宣告 `tags`               | 加一個標籤                                          | 列出差異         | 標籤被移除                     |
| IAM 角色                                     | 替角色多附加一份政策                                | `No changes`     | 附加的政策還在                 |
| RDS 資料庫宣告了 `password`                  | 改掉主密碼                                          | `No changes`     | 沒有實測；依 `plan` 不會改動   |
| S3 bucket 沒有宣告物件版本控制               | 開啟物件版本控制（S3 Versioning，保留物件的舊版本） | `No changes`     | 仍然是開啟                     |
| S3 bucket 沒有宣告公開存取封鎖               | 關掉公開存取封鎖（Block Public Access）             | `No changes`     | 沒有實測；依 `plan` 不會改動   |
| 設定檔沒有這個資源                           | 建立一個新的 security group                         | `No changes`     | 沒有實測；`plan` 沒有讀到它    |

排查故障時遇到的主控台改動屬於表裡的哪一列，依那項設定原本是否寫在設定檔裡而不同。以監控主機收不到 API 主機的指標為例，成因是 API 主機的 security group 少了一條讓監控主機連進來的規則。這條規則寫在設定檔裡、被人在主控台刪掉時，`plan` 列得出來：用獨立規則宣告時列成要新建的規則，也就是表裡「刪掉一條規則」那一列；用內嵌規則宣告時列成 `ingress` 的差異（沒有實測，從內嵌規則宣告的是全部進站規則推論）。依 `plan` 的內容，下一次 `apply` 會把規則加回去。設定檔裡從來沒有這條規則，由值班的工程師在主控台加上時，屬於「多加一條規則」：指標恢復之後，下一次 `apply` 是否刪掉這條規則，依設定檔用內嵌規則還是獨立規則宣告而不同。

獨立規則的來源被改掉時，`plan` 印出下面這段差異：

```text
  ~ resource "aws_vpc_security_group_ingress_rule" "https" {
      ~ cidr_ipv4              = "0.0.0.0/0" -> "10.0.0.0/16"
        id                     = "sgr-4c9588546f68b7141"
        # (8 unchanged attributes hidden)
    }
```

箭頭左邊是現況，右邊是 `apply` 之後的值，也就是 repo 宣告的值。輸出沒有修改者與時間，要拿 security group 的 ID 到稽核紀錄（AWS 是 CloudTrail）查，查詢的指令在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/) 的〈故意的 drift vs 意外的 drift〉。沒有事先建立 trail（把事件持續存到 S3 的設定）時，稽核紀錄只查得到每個區域最近 90 天的事件，IAM 的事件要切到 `us-east-1` 查，說明在 [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/) 的〈主控台縮短的查詢時間與帶進的成本〉。`plan` 的輸出裡，`sgr-` 開頭的是規則的 ID，security group 的 ID 以 `sg-` 開頭，在主控台上看得到。

團隊可以定期跑 `plan`，用它發現主控台上的修改，這時的指令是 `tofu plan -detailed-exitcode`：exit code 0 是沒有差異、2 是有差異、1 是執行失敗；不加這個選項時，有差異與沒有差異的 exit code 都是 0，排程的腳本沒有依據決定要不要通知。不加是預設的情形，適合由人直接讀輸出的用法（從 exit code 的行為推論，OpenTofu 的 `plan` 指令文件沒有說明預設的理由）。讀差異時要留意哪幾種，在 [Console 唯讀鐵律與最小可行資源集合](/devops/infra/01-minimal-iac/console-readonly-minimal-viable/) 的〈drift 偵測〉。

## 主控台多加的 security group 規則：內嵌規則、獨立規則與獨占清單各自的結果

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

443 埠的規則沒有人改過，實跑的這個版本仍然把它印成先刪後加；`-` 與 `+` 兩邊都有的是沒有改動的規則，只出現在 `-` 的 22 埠才是多出來的。

獨立規則宣告的是「有這幾條規則」，State 裡沒有的規則不在比對範圍內。多出來的一條不會被刪，一般的 `plan`（沒有加 `-refresh-only`）也不列，加上 `-detailed-exitcode` 時相同：臨時對外開放的連接埠因此一直開著，而定期的 `plan` 每次都回報沒有差異。較早的 `aws_security_group_rule` 也是一條規則一個資源，實跑時多加一條規則同樣是 `No changes`，在這裡屬於獨立規則。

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

獨占清單在執行 `plan` 與 `apply` 時才作用：實跑時加上獨占清單，再從 API 多開一條 22 埠的規則，`plan` 列出多出來的規則 ID，`apply` 刪掉那條規則。有獨占清單時，別人照樣可以在主控台加規則，多出來的規則要等到下一次 `apply` 才移除。

替既有的 security group 加上獨占清單時，雲端上可能已經有沒寫進 repo 的規則，只有用 `import` 納入時 `plan` 才會先列出它們。實跑時雲端上已經多了一條 22 埠的規則：直接新建獨占清單，`plan` 只印出 `1 to add`，沒有提到那條規則，`apply` 之後它就消失了；用 `import` 納入，`plan` 把它的 ID 列在 `ingress_rule_ids` 底下要移除的項目。所以用 `import` 納入，並在 `apply` 之前逐條判斷列出的規則：還在用的與判斷不出來的，都先納管並加進清單，判斷不出來的等查清楚再刪；確定不要的不加進清單，由 `apply` 刪掉。

是否有別的來源會往這個 security group 加規則，是判斷要不要加獨占清單的依據。稽核紀錄裡新增規則的事件帶著呼叫者，執行 `apply` 的身分（在 CI 執行時是 CI 使用的角色，在自己的電腦上執行時是那個人）以外還有別的呼叫者時，就有別的來源。沒有查到別的呼叫者時還不能確定，因為稽核紀錄只有保存期限內的事件；雲端上有而設定檔裡沒有的規則，也可能是別的來源在更早以前加的，用 `import` 納入獨占清單之後從 `plan` 逐條查。

- **規則只由一份設定檔寫入**：適合加獨占清單。清單以外的規則不屬於任何一份設定檔，`plan` 列出它們、`apply` 刪掉它們，不會誤刪別的來源維護的規則。這份設定檔要全部用獨立規則宣告：AWS provider 的文件建議用 `aws_vpc_security_group_ingress_rule`，並警告它與 `ingress` 區塊不要用在同一個 security group 上，因為兩邊會互相覆蓋（[aws_security_group](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group)）。
- **規則寫在幾份設定檔裡，或有程式在執行期加規則**：不適合加獨占清單，因為別的來源加的規則會被當成多出來的而刪掉。Kubernetes 的 AWS Load Balancer Controller 是一例：負載平衡器的 security group 由它自動建立時，它會替後端主機的 security group 加上讓負載平衡器連進來的規則（[Security Groups](https://kubernetes-sigs.github.io/aws-load-balancer-controller/latest/deploy/security_groups/)），這些規則被刪掉之後，負載平衡器就連不到後端（從規則的作用推論）。這種 security group 也不適合用內嵌規則，原因相同。不加獨占清單是預設的情形，適合的就是這種用法（從比對範圍推論，provider 文件沒有說明預設的理由）。
- **已經用內嵌規則，而且只由一份設定檔寫入**：`plan` 自己就列得出多出來的規則，不需要獨占清單，也不必為了偵測改成獨立規則。

## 定期檢查 plan 不列的改動

`plan` 回報 `No changes` 時，能確定的是納管的資源上宣告過、沒有被忽略、而且 provider 讀得回現況的屬性跟現況一致。`plan` 比對的是執行當下的現況，改了又改回去的設定不會留下差異；兩次 `plan` 之間是否有人改過，要從稽核紀錄查。`plan` 不列的改動與各自的查法如下：

- **附加在納管資源上、各自是一個資源的項目**：多出來的獨立規則、多附加到 IAM 角色的政策都是。有人在主控台替納管的角色附加 `AdministratorAccess`，角色本身沒有差異，每一次 `plan` 都是 `No changes`。加上獨占清單之後 `plan` 就列得出來；不能加獨占清單時，拿雲端上的清單減去 State 裡的清單。IAM 角色的獨占清單是 `aws_iam_role_policy_attachments_exclusive`，替既有的角色加上它時同樣用 `import` 納入，`id` 是角色名稱；直接新建的話，`apply` 會卸下清單以外的政策，而 `plan` 事先不列出它們（依 provider 的原始碼與 security group 的實測推論，IAM 這一種沒有實跑）。直接寫在角色裡的內嵌政策（inline policy）不在這份清單的範圍，它的獨占清單是 `aws_iam_role_policies_exclusive`。
- **沒有宣告的屬性與設定**：到主控台或用 API 查現況。影響存取、加密與資料保留的設定，值跟預設值相同也寫進設定檔，之後有人改掉它，`plan` 才列得出來；代價是設定檔變長，每個寫出來的值都要有人維護，所以其他屬性不必這樣寫。
- **被忽略的屬性**：在 `ignore_changes` 旁邊用註解寫出實際的值由誰決定，查的人再到那個系統看。
- **provider 讀不回現況的屬性**：資料庫的主密碼是一例，雲端的 API 不回傳密碼，`plan` 只比對設定檔與 State，有人在主控台重設密碼時它不列。查的是稽核紀錄裡修改資料庫的事件。
- **沒有納管的資源**：拿雲端上實際有的資源清單，減去 State 裡的清單，再排除刻意不納管的資源。刻意不納管的資源記在哪裡，在 [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/) 的〈留在主控台的設定要另外保存的紀錄〉。

被忽略的屬性需要註解，是因為雲端與 repo 任一邊的值改了，`plan` 都不列：實跑時把設定檔裡被忽略的規則來源改成另一個 IP 範圍，`plan` 回報 `No changes`，雲端維持舊的值。設定檔裡的那個值對已經建好的資源沒有作用，資源新建或重建時才會用到。註解的寫法以自動擴展的機器台數為例：

```hcl
  lifecycle {
    ignore_changes = [desired_capacity] # 實際台數由自動擴展決定
  }
```

沒有設 `ignore_changes` 是預設的情形，`plan` 比對每一個宣告過的屬性。值只由 repo 決定的資源適合維持這個預設，因為每一次偏離都會列出來（從機制推論，OpenTofu 的 [Resource Behavior](https://opentofu.org/docs/language/resources/behavior/) 沒有說明預設的理由）。

S3 的物件版本控制與公開存取封鎖沒有宣告時，只讀 bucket 那一段設定的人看不出來。這兩項在主控台上都是 bucket 的選項，在 provider 裡各由另一個資源宣告（`aws_s3_bucket_versioning` 與 `aws_s3_bucket_public_access_block`）。沒有宣告時，實跑改動這兩項，`plan` 都是 `No changes`。

`tofu plan -refresh-only` 比對的是 State 上次記下的值與現況，用來查上一次 `apply` 之後，納管的資源在雲端上被改了什麼。實跑時，它列出了多加的獨立規則、多附加的 IAM 政策、被忽略的規則與 S3 的物件版本控制，原因是這幾項不論宣告過與否，都出現在納管的 security group、角色與 bucket 讀回來的屬性裡。讀不回來的它同樣不列：資料庫的主密碼、S3 的公開存取封鎖與新建的 security group 都沒有出現。輸出的 `+` 是雲端上比 State 多出來的內容，不是 `apply` 會做的改動。

`-refresh-only` 在使用上的限制：

- **只列得出上一次 `apply` 之後的改動**：`apply` 會把現況寫進 State，所以跑過一次 `apply` 之後，即使那次沒有改動任何資源，同一條多出來的規則就不再列出。要用它查，得在每次 `apply` 之前跑並保存輸出。CI 每天跑 `apply` 時，它最多只列得出一天之內的改動。寫成 `tofu apply -refresh-only` 時，它本身就會把現況寫進 State，之後同樣查不到這些改動。
- **輸出裡有不是任何人改的項目**：資源剛建好、State 還沒有更新過時，它會列出 `tags = {}` 這類補上的空值；資料庫的可還原時間（latest restorable time）這類由雲端服務自己更新的屬性，也會列出來。所以它的 exit code 不適合直接當警報。

拿雲端的清單減去 State 的清單，不受跑過幾次 `apply` 影響。雲端那一份從各服務的列表 API 或 AWS Resource Explorer 這類資源盤點服務取得，用列表 API 時要逐個帳號與區域列；security group 的規則用 `aws ec2 describe-security-group-rules` 列。State 那一份要取資源的 ID，因為 `tofu state list` 印的是設定檔裡的名稱（`aws_security_group.api`），跟雲端的 ID 對不起來：

```bash
tofu show -json | jq -r '.values.root_module | recurse(.child_modules[]?)
  | .resources[]? | select(.mode == "managed")
  | [.type, (.values.security_group_rule_id // .values.id)] | @tsv'
```

這條指令每一行印出一個資源的類型與 ID，中間用 tab 隔開，取 ID 的欄位與比對的對象依資源而不同：

- **security group 的規則**：取 `security_group_rule_id`，因為 `aws_security_group_rule` 的 `id` 不是 `sgr-` 開頭，跟雲端的清單對不起來。一個資源寫了好幾個來源時沒有這個值，印出來的是空白或 `sgrule-` 開頭的 ID，這種資源改用連接埠與來源比對。使用內嵌規則的 security group 不必相減，`plan` 自己就列得出多出來的規則。
- **RDS 資料庫**：`aws_db_instance` 的 `id` 是 `db-` 開頭的資源 ID，不是資料庫的名稱，所以雲端那一份取 `DbiResourceId`，不取 `DBInstanceIdentifier`。
- **IAM 角色的政策**：附加的政策沒有單獨的 ID，拿 State 裡的 `role` 與 `policy_arn` 跟 `aws iam list-attached-role-policies` 的輸出比對；內嵌政策另外用 `aws iam list-role-policies` 列出。

指令裡的 `recurse` 與 `select` 決定哪些資源納入比對。`recurse` 連設定檔用 `module` 區塊引用的模組（child module）裡的資源一起取。`select` 排除 `data` 區塊：`data` 只讀取一個別處建立的資源，那個資源沒有納管，把它的 ID 算進 State 那一份，相減之後就看不到這個沒有納管的資源。資源分在幾份 State 時，幾份都要取。列出雲端資源的指令，以及找到沒有納管的資源之後怎麼分類，在 [有半套 IaC 但文件缺失的環境接管](/devops/infra/takeover/partial-iac-no-docs/) 的〈哪些資源在 state 裡、哪些不在〉。只要找對整個網際網路開放的規則時，AWS Config 的規則可以持續檢查雲端上的現況，不管規則有沒有納管，做法在 [Security Group 稽核與清理](/devops/infra/03-network-foundation/security-group-audit-cleanup/) 的〈自動化持續治理〉。

## 緊急修改撤回或寫回 repo：判斷的依據，以及 security group 的內嵌規則、獨立規則與有獨占清單時的做法

服務中斷時先在主控台上改納管的資源，省掉的是 PR 與 `apply` 的等待。代價是從改完到寫回之前，repo 與現況不同（這種差異稱為 [Drift（設定漂移）](/devops/infra/knowledge-cards/drift/)）：這段期間任何人對同一份 State 跑 `apply`，都可能把修正蓋掉。所以改的人在服務恢復之後要先把改了哪幾處記進變更日誌、通知其他會跑 `apply` 的人，並在下一次 `apply` 之前處理完。變更日誌是修改的人每改一次就寫一筆的紀錄，寫下改了什麼與為什麼，欄位與範例在 [手動環境的可控底線與納管準備](/devops/infra/before-infra/manual-environment-baseline/) 的〈讓變更留下痕跡〉。

處理的第一步是判斷每一處修改要撤回還是寫回。修改補的是原本設定的錯誤時，寫回 repo；修改只是為了排除故障、或放寬了存取而故障已經排除時，撤回。半夜為了除錯對整個網際網路開放的 22 埠、暫時關掉的公開存取封鎖都屬於要撤回的，把它們寫回，臨時的開放就成了 repo 宣告的值，之後的 `plan` 都是 `No changes`。撤回的做法依 `plan` 是否列出這處修改而不同：`plan` 列成差異的修改，`apply` 會改回宣告的值；`plan` 不列的修改，例如沒有獨占清單時多加的獨立規則，`apply` 不會動它，要在主控台改回去，再看一次現況確認。接手環境時遇到的差異，不知道是誰改的、為什麼改，判斷的依據在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/) 的〈每條 drift 的處理決策〉；那裡在不確定時先保留，自己做的緊急修改知道原因，照這一段的條件判斷。

決定寫回時，做法依改到的內容而不同：

- **納管資源的屬性**：把設定檔的值改成現況，原本沒有宣告的屬性補上宣告，不需要 `import`。資料庫的機型這類修改可能排到下一個維護時段才生效，這時寫進設定檔的是等待生效的值；生效之前 `plan` 可能仍然列出這項差異（[aws_db_instance](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_instance)），不代表寫錯。
- **機密值**：緊急重設了資料庫的密碼時，不把新值寫進設定檔，因為明文會同時留在 repo 與 State 裡；在存放機密的位置更新它，存放的做法在 [Tagging 規範與 Secrets 不進 code](/devops/infra/08-governance-habits/tagging-secrets/) 的〈IaC 怎麼引用 secret〉。`plan` 不列這處修改，所以 `No changes` 不代表已經處理完。
- **由另一個資源宣告的設定**：補上那個資源的宣告，並用 `import` 納管。緊急開啟了 S3 的物件版本控制時，補的是 `aws_s3_bucket_versioning`。
- **被忽略的屬性**：設定檔沒有要改的值，記進變更日誌就好。

security group 的內嵌規則是 `aws_security_group` 的屬性，新增、修改或刪除都是照現況改 `ingress` 區塊，不需要 `import`；實跑新增一條，在設定檔補上同一條規則之後 `plan` 沒有差異。刪到一條都不剩時，要寫 `ingress = []`，不能只把區塊刪掉。區塊全部刪掉等於沒有宣告這個屬性，實跑時雲端上還有規則，`plan` 也回報 `No changes`：在 repo 刪掉最後一條規則來關閉連接埠的人，PR 合併、`apply` 成功，而連接埠仍然開著（沒有實跑 `apply`；[aws_security_group](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group) 的〈Removing All Ingress and Egress Rules〉寫明，刪掉這個參數不會刪掉規則）。寫成 `ingress = []` 時，實跑的 `plan` 列出要刪掉的規則，之後多加的規則也列得出來。用獨立規則的 security group 則不寫 `ingress`，寫成 `ingress = []` 的話，`plan` 會把獨立規則也列成要刪掉的規則（從這裡的實測推論）。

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

規則的 HCL 可以自己寫，也可以由 OpenTofu 產生。自己寫好 `monitoring` 這個資源時，加上 `import` 區塊跑一般的 `tofu plan` 就好。還沒有寫時，執行 `tofu plan -generate-config-out=generated.tf`，OpenTofu 依現況把對應的 HCL 寫進 `generated.tf`；檔名可以自己取，檔案不能已經存在。這個功能在 OpenTofu 文件裡標為實驗性質（[Generating configuration](https://opentofu.org/docs/language/import/generating-configuration/)），產生的內容要修改過才能提交：這次產生的檔案裡，security group 的 ID 是固定的字串，還有幾個值是 `null` 的欄位，要把 ID 改成引用 `aws_security_group` 資源，並刪掉那幾個欄位。其他要審查的項目在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/) 的〈生成 HCL 的 review 要點〉。

寫回一條新規則時，不論 HCL 是自己寫的還是產生的，完成之後的 `tofu plan` 都應該是 `Plan: 1 to import, 0 to add, 0 to change, 0 to destroy.`，寫回幾條，`import` 的數字就是幾。實跑時套用之後再跑一次 `plan`，回報 `No changes`。`change` 不是 0 時，看它列在哪個資源：列在規則上，代表 HCL 的值跟現況不同；列在獨占清單上，代表清單漏了新規則。

新規則所屬的 security group 有獨占清單時，寫回的人要在同一個 PR 把新規則加進清單：

```hcl
  ingress_rule_ids = [
    aws_vpc_security_group_ingress_rule.https.id,
    aws_vpc_security_group_ingress_rule.monitoring.id, # 這次寫回的規則
  ]
```

實跑時只加了 `import` 與規則的 HCL、沒有改清單，`plan` 是 `1 to import, 0 to add, 1 to change`；`apply` 回報成功，同時移除了剛匯入的規則，因為清單裡沒有它，緊急修正就此失效。把新規則也加進清單之後是 `1 to import, 0 to add, 0 to change`，規則留著。

寫回的 PR 上，`plan` 沒有差異或只有 `import`，代表寫進設定檔的部分已經跟現況一致，不代表緊急修改都處理完了。當時加了兩條獨立規則而只寫回一條時，沒有獨占清單的話，`plan` 不會列出漏掉的那一條，它留在雲端上；有獨占清單的話，漏掉的那一條列在清單的 `change` 裡，`apply` 會刪掉它。所以寫回的人要拿變更日誌逐筆核對。`plan` 還列出其他差異時，這次 `apply` 會把那幾處一起改回宣告的值，要先到稽核紀錄分辨它們是誰改的。寫回的人在 commit message 寫出那次故障、修改的原因與時間，之後查這條規則的人就不必回頭翻稽核紀錄。

緊急時才需要的寫入權限怎麼給、用完怎麼收回，寫在 [團隊權限分級與存取管理](/devops/infra/02-identity-credentials/team-access-management/) 的〈臨時提權（break-glass）〉。
