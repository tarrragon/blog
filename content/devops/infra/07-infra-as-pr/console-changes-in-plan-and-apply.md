---
title: "雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回"
date: 2026-12-23
description: "環境已經用 IaC 管理、而有人在主控台改 security group 規則、加標籤、附加 IAM 政策、改 S3 設定、重設資料庫主密碼或建立新資源之後，plan 是否列出、下一次 apply 是否改回去，以 OpenTofu 與模擬的 AWS API 實測；多加的 security group 規則在各種宣告方式下的結果，以及獨占清單適用的條件；plan 回報沒有差異時，各類改動要到哪裡查；緊急修改要撤回或寫回 repo 的判斷，以及寫回時改設定檔、import 與核對的做法"
slug: "console-changes-in-plan-and-apply"
weight: 5
tags: ["infra", "iac", "opentofu", "terraform", "drift", "security-group", "aws"]
---

這篇的對象是已經用 [Infrastructure as Code (IaC)](/devops/infra/knowledge-cards/iac/) 管理的環境：有人在雲端主控台（console，雲端業者提供的網頁管理介面）改了設定或另外建立資源之後，`plan` 與 `apply` 各自的結果，以及這些改動怎麼處理。內容如下：

- `plan` 比對哪些資源與哪些屬性，以及改掉或刪掉一條 security group 規則、加標籤、替 IAM 角色附加政策、改 S3 的設定、重設資料庫的主密碼、建立新資源之後，`plan` 是否列出、下一次 `apply` 是否改回去。
- 在主控台替 security group 多加一條規則時，內嵌規則（寫在 security group 資源裡）與獨立規則（每條規則各寫一個資源）的結果差在哪裡，獨占清單（列出准許的全部規則，讓 `plan` 列得出多出來的規則）怎麼加到既有的 security group 上，以及哪些 security group 不適合加；IAM 角色的政策也有同樣的清單。
- 定期執行 `plan` 的指令與 exit code 的讀法；`plan` 回報沒有差異時，它不列的改動有哪幾類、各自到哪裡查，以及 `plan -refresh-only` 與拿雲端的清單減去 State 的清單這兩種查法的限制。
- 緊急時先在主控台做的修改，由誰處理、撤回或寫回 repo 的判斷，以及寫回時什麼情形只改設定檔、什麼情形要 `import`、寫回之後怎麼核對。

`plan` 列出 repo 宣告的值跟雲端上的值之間的差異，不改動雲端；`apply` 依這份差異改動雲端（見 [terraform plan / apply](/devops/infra/knowledge-cards/terraform-plan-apply/) 卡）。兩個指令都經由 provider 讀寫雲端，provider 是 IaC 工具用來呼叫某一家業者 API 的外掛。

這篇寫的 `plan` 行為用 OpenTofu 1.13.12 與 AWS provider 6.75.0 實跑，雲端換成在本機模擬 AWS API 的 moto 5.2.7，主控台上的修改換成直接呼叫同一組 API。主控台的畫面與稽核紀錄不在模擬的範圍裡，那兩項依 AWS 文件寫。文中的 `tofu` 指令在 Terraform 上是同名的 `terraform` 指令，這次沒有在 Terraform 上重跑。

一項設定要寫進 IaC 還是留在主控台、改動的人與原因要到哪裡查，在 [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/)；接手一個環境時已經累積的差異怎麼逐條分類，在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/)；既有資源怎麼成批納入 IaC，在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/)；`plan` 與 `apply` 怎麼放進 CI，在 [Terraform CI Pipeline 設定指南](/devops/infra/07-infra-as-pr/terraform-ci-pipeline-setup/)；緊急時的寫入權限怎麼給、用完怎麼收回，在 [團隊權限分級與存取管理](/devops/infra/02-identity-credentials/team-access-management/) 的〈臨時提權（break-glass）〉。

## plan 比對得到與比對不到的主控台改動

`plan` 比對的是**納管**的資源，也就是登記在 [State（IaC 狀態檔）](/devops/infra/knowledge-cards/state/) 裡的資源；用 `apply` 建立或用 `import` 納入的資源才會登記進去。資源沒有納管時，`plan` 不比對它，有人新建它或改掉它都不會列出來。對每一個納管的資源，`plan` 先讀回現況（資源在雲端上現在的值），再跟設定檔比對，比對的結果依屬性在設定檔裡怎麼寫而不同：

- **宣告過的屬性**：provider 讀得回現況時，跟宣告的值不同就列成差異；少數屬性的差異由 provider 依設計略過，例子在〈定期檢查 plan 不列的改動〉。
- **沒有宣告的屬性**：依 provider 怎麼定義那個屬性而不同。[Security Group](/devops/infra/knowledge-cards/security-group/) 的 `tags` 沒有宣告時，等於宣告沒有標籤，雲端上有標籤就列成差異；`ingress` 沒有宣告時，`plan` 沿用雲端上的規則，不列差異。要知道手上的屬性是哪一種，在測試環境改一次再跑 `plan`。
- **被忽略的屬性**：列在資源的 `lifecycle` 區塊的 `ignore_changes` 裡，雲端與設定檔任一邊的值改了，`plan` 都不列。設定檔裡的值對已經建好的資源也沒有作用，資源新建或重建時才會用到：實跑時把被忽略的規則來源改成另一個 IP 範圍，`plan` 回報 `No changes`，雲端維持舊的值。它用在值由別的系統調整的屬性，例如自動擴展調整的機器台數。不設 `ignore_changes` 是預設的情形，`plan` 比對每一個宣告過的屬性，適合值只由 repo 決定的資源（從機制推論，OpenTofu 的 [Resource Behavior](https://opentofu.org/docs/language/resources/behavior/) 沒有說明預設的理由）。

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

實測涵蓋宣告過、沒有宣告與被忽略的屬性，內嵌與獨立兩種規則宣告方式，以及沒有納管的資源：先用 `apply` 建好資源、確認 `plan` 沒有差異，再各做一種修改。表裡的獨占清單是另外寫的一個資源，列出准許的全部規則或政策，清單以外的都算多出來的，寫法在〈主控台多加的 security group 規則：內嵌規則、獨立規則與獨占清單各自的結果〉。

| 設定檔的寫法                                 | 直接呼叫 API 做的修改                               | `plan` 的結果    | 下一次 `apply` 之後                              |
| -------------------------------------------- | --------------------------------------------------- | ---------------- | ------------------------------------------------ |
| 獨立規則                                     | 把規則的來源從 `10.0.0.0/16` 改成 `0.0.0.0/0`       | 列出差異         | 改回 `10.0.0.0/16`                               |
| 獨立規則                                     | 刪掉一條規則                                        | 列成要新建的規則 | 沒有實測；依 `plan` 會重新建立                   |
| 獨立規則，沒有獨占清單                       | 多加一條規則                                        | `No changes`     | 多出來的規則還在                                 |
| 內嵌規則                                     | 多加一條規則                                        | 列出差異         | 多出來的規則被刪掉                               |
| 內嵌規則，`ingress` 列在 `ignore_changes` 裡 | 多加一條規則                                        | `No changes`     | 多出來的規則還在                                 |
| security group 沒有宣告 `tags`               | 加一個標籤                                          | 列出差異         | 標籤被移除                                       |
| IAM 角色，沒有獨占清單                       | 替角色多附加一份政策                                | `No changes`     | 附加的政策還在                                   |
| RDS 資料庫宣告了 `password`                  | 改掉主密碼                                          | `No changes`     | 沒有實測；`plan` 沒有列出，推論 `apply` 不會改它 |
| S3 bucket 沒有宣告物件版本控制               | 開啟物件版本控制（S3 Versioning，保留物件的舊版本） | `No changes`     | 仍然是開啟                                       |
| S3 bucket 沒有宣告公開存取封鎖               | 關掉公開存取封鎖（Block Public Access）             | `No changes`     | 沒有實測；`plan` 沒有列出，推論 `apply` 不會改它 |
| 設定檔沒有這個資源                           | 建立一個新的 security group                         | `No changes`     | 沒有實測；`plan` 沒有讀到它，推論它還在          |

表裡 `No changes` 的各列屬於不同的類別：多加的獨立規則與多附加的政策，各自是附加在納管資源上的另一個資源；物件版本控制與公開存取封鎖是設定檔沒有宣告的設定；主密碼是 provider 讀不回現況的屬性；`ingress` 列在 `ignore_changes` 裡時是被忽略的屬性；新建的 security group 是沒有納管的資源。各類的查法在〈定期檢查 plan 不列的改動〉。

排查故障時遇到的主控台改動屬於表裡的哪一列，依那項設定原本是否寫在設定檔裡而不同。以監控主機收不到 API 主機的指標為例，成因是 API 主機的 security group 少了一條讓監控主機連進來的規則。這條規則寫在設定檔裡、被人在主控台刪掉時，屬於「刪掉一條規則」：用獨立規則宣告時 `plan` 列成要新建的規則，用內嵌規則宣告時列成 `ingress` 的差異（沒有實測，從內嵌規則宣告的是全部進站規則推論）。設定檔裡從來沒有這條規則，由值班的工程師在主控台加上時，屬於「多加一條規則」，兩種宣告方式的結果在表裡各有一列。

獨立規則的來源被改掉時，`plan` 印出下面這段差異：

```text
  ~ resource "aws_vpc_security_group_ingress_rule" "https" {
      ~ cidr_ipv4              = "0.0.0.0/0" -> "10.0.0.0/16"
        id                     = "sgr-4c9588546f68b7141"
        # (8 unchanged attributes hidden)
    }
```

箭頭左邊是現況，右邊是 `apply` 之後的值，也就是 repo 宣告的值。輸出沒有修改者與時間，要拿 security group 的 ID 到稽核紀錄（AWS 是 CloudTrail）查：security group 的 ID 以 `sg-` 開頭，在主控台上看得到，`plan` 輸出裡 `sgr-` 開頭的是規則的 ID。查詢的指令在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/) 的〈故意的 drift vs 意外的 drift〉，稽核紀錄的保存期限與 IAM 事件所在的區域在 [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/) 的〈主控台縮短的查詢時間與帶進的成本：現在的值，以及要到稽核紀錄查的舊值、修改者與來源〉。

## 主控台多加的 security group 規則：內嵌規則、獨立規則與獨占清單各自的結果

內嵌規則（寫在 `aws_security_group` 的 `ingress` 區塊裡）宣告的是「這個 security group 的全部進站規則」，多出來的一條就是差異，`apply` 會刪掉它。為了排除連線故障而在主控台加的規則，會在下一次有人為了別的事跑 `apply` 時被刪掉，同一個故障就再出現一次。有多出來的規則時，`plan` 的輸出不只有多出來的那一條，下面是多加一條 22 埠的規則之後的輸出，省略了值是空的欄位：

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

內嵌規則要刪到一條都不剩時，寫成 `ingress = []`，不能只把區塊刪掉。區塊全部刪掉等於沒有宣告這個屬性，實跑時雲端上還有規則，`plan` 也回報 `No changes`：在 repo 刪掉最後一條規則來關閉連接埠的人，PR 合併、`apply` 成功，而連接埠仍然開著（沒有實跑 `apply`；[aws_security_group](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group) 的〈Removing All Ingress and Egress Rules〉寫明，刪掉這個參數不會刪掉規則）。寫成 `ingress = []` 時，實跑的 `plan` 列出要刪掉的規則，之後多加的規則也列得出來。

獨立規則（每條規則各寫一個資源，例如 `aws_vpc_security_group_ingress_rule`）宣告的是「有這幾條規則」，State 裡沒有的規則不在比對範圍內。多出來的一條不會被刪，一般的 `plan` 也不列（加上 `-refresh-only` 的結果不同，在〈定期檢查 plan 不列的改動〉）：臨時對外開放的連接埠因此一直開著，而定期的 `plan` 每次都回報沒有差異。較早的 `aws_security_group_rule` 也是一條規則一個資源，實跑時多加一條規則同樣是 `No changes`，在這裡屬於獨立規則。

使用獨立規則、又要發現多出來的規則時，可以加一個 `aws_vpc_security_group_rules_exclusive` 資源當**獨占清單**，它是 [Authoritative Resource（權威資源）](/devops/infra/knowledge-cards/authoritative-resource/) 的一種：它列出這個 security group 准許的全部規則 ID，清單以外的規則都算多出來的，由 `plan` 列出、由 `apply` 刪掉。適合加的前提，是沒有別的來源往這個 security group 寫入規則，否則別的來源加的規則也會被刪掉；別的來源指另一份設定檔，或在執行期加規則的程式。

### 加獨占清單之前查別的來源

別的來源從稽核紀錄（AWS 是 CloudTrail）裡寫入規則的事件查：新增進站規則是 `AuthorizeSecurityGroupIngress`，新增出站規則是 `AuthorizeSecurityGroupEgress`，修改既有規則是 `ModifySecurityGroupRules`。事件裡記錄了呼叫者，呼叫者分成下面幾種：

- **執行這份設定檔 `apply` 的身分**：在 CI 執行時是 CI 使用的角色，在自己的電腦上執行時是那個人。幾份設定檔由同一個身分執行 `apply` 時，呼叫者相同，從稽核紀錄分不出來，要到各份設定檔裡找是否有規則資源引用這個 security group。
- **程式、另一條 CI 的角色，或用另一份設定檔與腳本寫入的人**：屬於別的來源，之後還會寫入規則。
- **在主控台操作的人**：不算別的來源；加獨占清單的用途，就是讓 `plan` 列出他們多加的規則。

呼叫者是人時，看事件的 `userAgent` 分辨呼叫是從主控台還是從本機的工具發出的；事件另有 `sessionCredentialFromConsole` 欄位時，代表用的是主控台工作階段的憑證（[CloudTrail record contents](https://docs.aws.amazon.com/awscloudtrail/latest/userguide/cloudtrail-event-reference-record-contents.html)）。從這兩個欄位分不出來時，問那個人。

沒有查到別的來源時還不能確定，因為稽核紀錄只有保存期限內的事件：沒有建立 trail（把事件持續存到 S3 的設定）時，只有最近 90 天。雲端上有而設定檔裡沒有的規則，也可能是別的來源在更早以前加的，所以加清單時還要逐條核對 `plan` 列出的規則，做法在下面的〈獨占清單的寫法，以及加到既有的 security group 上〉。

查完之後，依規則的來源與現在的宣告方式分成下面幾種情形：

- **規則只由一份設定檔寫入，而且用獨立規則宣告**：適合加獨占清單。同一個 security group 的規則要全部用獨立規則宣告：AWS provider 的文件建議用 `aws_vpc_security_group_ingress_rule`，並警告它與 `ingress` 區塊不要用在同一個 security group 上，因為兩邊會互相覆蓋（[aws_security_group](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group)）。
- **規則只由一份設定檔寫入，而且用內嵌規則宣告**：`plan` 自己就列得出多出來的規則，不需要獨占清單，也不必為了偵測改成獨立規則。
- **規則寫在幾份設定檔裡，或有程式在執行期加規則**：不適合加獨占清單，也不適合用內嵌規則，因為別的來源加的規則會被當成多出來的而刪掉。Kubernetes 的 AWS Load Balancer Controller 是一例：負載平衡器的 security group 由它自動建立時，它會替後端主機的 security group 加上讓負載平衡器連進來的規則（[Security Groups](https://kubernetes-sigs.github.io/aws-load-balancer-controller/latest/deploy/security_groups/)），這些規則被刪掉之後，負載平衡器就連不到後端（從規則的作用推論）。多出來的規則改用〈定期檢查 plan 不列的改動〉裡拿雲端的清單減去 State 的清單的方式查，每一份設定檔的 State 都要取，程式加的規則另外排除。

不加獨占清單是預設的情形，適合規則有好幾個來源的 security group（從比對範圍推論，provider 文件沒有說明預設的理由）。

### 獨占清單的寫法，以及加到既有的 security group 上

獨占清單與它的 `import` 區塊寫成下面這樣：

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

`import` 區塊的 `id` 是佔位的 security group ID。`egress_rule_ids` 是空清單，代表不准許任何出站規則，`apply` 會刪掉既有的出站規則。兩份清單都是必填的參數（[aws_vpc_security_group_rules_exclusive](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/vpc_security_group_rules_exclusive)），所以只想管進站規則時，也要把准許的出站規則 ID 全部列進去。

清單裡填的是 `sgr-` 開頭的規則 ID。`aws_security_group_rule` 的 `id` 不是這個格式，直接照填會對不上，要改用它的 `security_group_rule_id`；這個屬性在一個資源寫了好幾個來源時是空的，這種資源要先拆成每個來源各一個資源，才列得進清單。

獨占清單在執行 `plan` 與 `apply` 時才作用：實跑時加上獨占清單，再從 API 多開一條 22 埠的規則，`plan` 列出多出來的規則 ID，`apply` 刪掉那條規則。有獨占清單時，別人照樣可以在主控台加規則，多出來的規則要等到下一次 `apply` 才移除。

替既有的 security group 加上獨占清單時，雲端上可能已經有沒寫進 repo 的規則，只有用 `import` 納入時 `plan` 才會先列出它們。實跑時雲端上已經多了一條 22 埠的規則：直接新建獨占清單，`plan` 只印出 `1 to add`，沒有提到那條規則，`apply` 之後它就消失了；用 `import` 納入，`plan` 把它的 ID 列在 `ingress_rule_ids` 底下要移除的項目。所以用 `import` 納入，先只跑 `plan`，逐條查列出的規則由誰維護：到其他設定檔裡找引用這個 security group 的規則資源，看規則的描述與標籤，再問可能使用它的團隊。處理完每一條之後才跑 `apply`：

- **由別的來源維護，或查不出由誰維護**：這條規則不納管，這個 security group 也不加獨占清單，多出來的規則改用清單相減的方式查。
- **確認不是別的來源加的，而且還在用，或判斷不出來是否還在用**：先納管（`import` 區塊的寫法在〈緊急修改撤回或寫回 repo：判斷的依據、各類修改寫回的做法，以及寫回之後的核對〉的「新增規則」）並加進清單，判斷不出來的等查清楚再刪。
- **確認不是別的來源加的，而且不要**：不加進清單，由 `apply` 刪掉。

## IAM 角色的獨占清單：附加的政策與內嵌政策

IAM 角色的獨占清單依政策的種類分成兩個資源：附加的政策是 `aws_iam_role_policy_attachments_exclusive`，直接寫在角色裡的內嵌政策（inline policy）是 `aws_iam_role_policies_exclusive`。替既有的角色加上時同樣用 `import` 納入，`id` 是角色名稱。直接新建的話，`apply` 會卸下清單以外的政策，而 `plan` 事先不列出它們（依 provider 的原始碼與 security group 的實測推論，IAM 這一種沒有實跑）。

加之前同樣要查別的來源，呼叫者的分法跟 security group 相同，查的事件是 `AttachRolePolicy`（附加政策）與 `PutRolePolicy`（內嵌政策）；IAM 的事件要切到 `us-east-1` 查。

## 定期檢查 plan 不列的改動

定期檢查分成兩部分：`plan` 列得出的改動，由排程執行的 `plan` 發現；`plan` 不列的改動，照種類各有查法。檢查的間隔依團隊能接受主控台上的改動多久不被發現而定；超過稽核紀錄的保存期限才發現的改動，查不到是誰做的。

### 排程執行的 plan：指令與 exit code

排程執行的指令是 `tofu plan -detailed-exitcode`：exit code 0 是沒有差異、2 是有差異、1 是執行失敗。2 只代表 repo 與現況不同，PR 已經合併而還沒 `apply` 時也是 2，要從輸出看差異在哪一處，才知道是不是主控台上的修改。不加這個選項時，有差異與沒有差異的 exit code 都是 0，排程的腳本沒有依據決定要不要通知。不加是預設的情形，適合由人直接讀輸出的用法（從 exit code 的行為推論，OpenTofu 的 `plan` 指令文件沒有說明預設的理由）。

CI 執行 `plan` 要的憑證與步驟在 [Terraform CI Pipeline 設定指南](/devops/infra/07-infra-as-pr/terraform-ci-pipeline-setup/) 的〈Plan 階段的完整 workflow〉。那份 workflow 由 PR 觸發，定期執行時要改下面幾處：

- 觸發條件換成排程。
- 拿掉把 `plan` 貼回 PR 的步驟，因為排程執行時沒有 PR 編號。
- 通知的條件加 `always()`，並讀 `steps.plan.outputs.exitcode`，不是 0 時送出；前面的步驟失敗、`plan` 沒有執行時，這個值是空的，同樣會送出。不用步驟的成敗判斷：`setup-terraform` 的包裝腳本把 2 當成成功，指令後面接了 `| tee`，1 也不會讓步驟失敗（從包裝腳本的原始碼與 GitHub Actions 預設的 shell 推論，沒有實跑）。

### plan 不列的改動與各自的查法

`plan` 回報 `No changes`，只代表它比對的屬性跟現況沒有差異。改了又改回去的設定不會留下差異，因為 `plan` 比對的是執行當下的現況；兩次 `plan` 之間是否有人改過，要從稽核紀錄（AWS 是 CloudTrail）查。`plan` 不列的改動分成下面幾類，由人改的都到稽核紀錄查是誰：

- **附加在納管（登記在 State 裡）的資源上、各自是一個資源的項目**：多出來的獨立規則（每條 security group 規則各寫一個資源的宣告方式）、多附加到 IAM 角色的政策都是。有人在主控台替納管的角色附加 `AdministratorAccess`，角色本身沒有差異，每一次 `plan` 都是 `No changes`。加上獨占清單（列出准許的全部項目的資源）之後 `plan` 就列得出來，寫法與適用的條件在〈主控台多加的 security group 規則：內嵌規則、獨立規則與獨占清單各自的結果〉與〈IAM 角色的獨占清單：附加的政策與內嵌政策〉；不適合加時，拿雲端的清單減去 State 的清單。
- **沒有宣告、而 `plan` 不列差異的屬性與設定**：security group 的 `ingress`、S3 的物件版本控制與公開存取封鎖都是；`tags` 沒有宣告時 `plan` 照樣列出差異，不屬於這一類。現況到主控台或用 API 查；設定檔裡沒有值可以對照，從現況看不出是否被改過，要另外查修改該資源的事件。S3 那兩項在主控台上都是 bucket 的選項，在 provider 裡各由另一個資源宣告（`aws_s3_bucket_versioning` 與 `aws_s3_bucket_public_access_block`），只讀 bucket 那一段設定的人，看不出這兩項沒有宣告。影響存取、加密與資料保留的設定，值跟預設值相同也寫進設定檔，之後有人改掉它，`plan` 才列得出來；代價是設定檔變長，每個寫出來的值都要有人維護，所以其他屬性不必這樣寫。
- **被忽略的屬性（列在 `ignore_changes` 裡）**：在設定檔裡用註解寫出實際的值由誰決定，查的人再到那個系統看，例如 `ignore_changes = [desired_capacity] # 實際台數由自動擴展決定`。方括號裡填要忽略的屬性名稱，`desired_capacity` 是 `aws_autoscaling_group` 的台數屬性。
- **provider 讀不回現況的屬性**：資料庫的主密碼是一例，雲端的 API 不回傳密碼，`plan` 只比對設定檔與 State，有人在主控台重設密碼時它不列。查的是 CloudTrail 裡修改資料庫的事件（`ModifyDBInstance`）。
- **provider 依設計略過的差異，以及還沒生效的修改**：RDS 資料庫兩種都有。設了 `max_allocated_storage`（儲存空間自動擴展的上限）時，`allocated_storage` 變大不列（[aws_db_instance](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_instance)）；由人加大的查 `ModifyDBInstance`，自動擴展的不會記進 CloudTrail（[Managing capacity automatically with Amazon RDS storage autoscaling](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_PIOPS.Autoscaling.html)），要用 `aws rds describe-events --duration 20160` 看，單位是分鐘，最久查得到 14 天，不加時只列最近一小時（[describe-events](https://docs.aws.amazon.com/cli/latest/reference/rds/describe-events.html)）。在主控台改了機型而排到維護時段時，生效之前不列（從 provider 的原始碼推論，沒有實跑），要看 `aws rds describe-db-instances` 輸出的 `PendingModifiedValues`。其他會被略過的屬性，在 provider 文件該資源的參數說明裡查。
- **沒有納管的資源**：拿雲端的清單減去 State 的清單，再排除刻意不納管的資源。刻意不納管的資源本身是否被改過，要比對定期匯出的設定。這類資源記在哪裡、設定怎麼匯出，在 [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/) 的〈留在主控台的設定要另外保存的紀錄〉。

### plan -refresh-only 的輸出與限制

`tofu plan -refresh-only` 比對的是 State 上次記下的值與現況，用來查上一次 `apply` 之後，納管的資源在雲端上被改了什麼。緊急修改剛做完、還沒有人跑 `apply` 時，適合用它核對改過的地方有沒有漏記。

實跑時，它列出了多加的獨立規則、多附加的 IAM 政策、被忽略的規則與 S3 的物件版本控制，原因是這幾項不論宣告過與否，都出現在納管的 security group、角色與 bucket 讀回來的屬性裡。不在這些屬性裡的，它同樣不列：資料庫的主密碼、S3 的公開存取封鎖與新建的 security group 都沒有出現。

輸出的讀法跟一般的 `plan` 不同。`+` 是雲端上比 State 多出來的內容，不是 `apply` 會做的改動。箭頭左邊是 State 上次記下的值，右邊是現況：規則的來源從 `10.0.0.0/16` 被改成 `0.0.0.0/0` 時，這裡印的是 `"10.0.0.0/16" -> "0.0.0.0/0"`，一般的 `plan` 印的方向相反（箭頭的方向從比對的對象與 `+` 的意思推論，沒有實跑）。

使用 `-refresh-only` 時有下列限制：

- **只列得出上一次 `apply` 之後的改動**：`apply` 會把現況寫進 State，所以實際執行過一次 `apply` 之後，即使那次沒有改動任何資源，同一條多出來的規則就不再列出。要用它查，得在每次 `apply` 之前跑並保存輸出。`tofu apply -refresh-only` 也會把現況寫進 State，之後同樣查不到這些改動。
- **輸出裡有不是任何人改的項目**：資源剛建好、State 還沒有更新過時，它會列出 `tags = {}` 這類補上的空值；資料庫的可還原時間（latest restorable time）這類由雲端服務自己更新的屬性，也會列出來。所以它的 exit code 不適合直接當警報。

### 拿雲端的清單減去 State 的清單

清單相減查的是雲端上多出來的資源：多加的獨立規則、多附加的政策，以及沒有納管的資源。結果不受跑過幾次 `apply` 影響。雲端那一份從各服務的列表 API 或 AWS Resource Explorer 這類資源盤點服務取得，用列表 API 時要逐個帳號與區域列。State 那一份要取資源的 ID，因為 `tofu state list` 印的是設定檔裡的名稱（`aws_security_group.api`），跟雲端的 ID 對不起來：

```bash
tofu show -json | jq -r '.values.root_module | recurse(.child_modules[]?)
  | .resources[]? | select(.mode == "managed")
  | [.type, (.values.security_group_rule_id // .values.id)] | @tsv'
```

這條指令每一行印出一個資源的類型與 ID，中間用 tab 隔開。它用 `recurse` 取出設定檔以 `module` 區塊引用的模組（child module）裡的資源，用 `select` 篩掉 `data` 區塊讀取的資源：`data` 只讀取一個別處建立的資源，那個資源沒有納管，把它的 ID 算進 State 那一份，相減之後就看不到這個沒有納管的資源。資源分在幾份 State 時，幾份都要取。

取 ID 的欄位與比對的對象依資源而不同，下面是欄位容易取錯的三種；其他資源的 ID 格式在 provider 文件該資源的 Import 段查：

- **security group 的規則**：State 那一份取 `security_group_rule_id`，因為 `aws_security_group_rule` 的 `id` 不是 `sgr-` 開頭，跟雲端的清單對不起來。一個資源寫了好幾個來源時沒有這個值，印出來的是空白或 `sgrule-` 開頭的 ID（provider 自己編的，雲端上沒有），這種資源改用連接埠與來源比對。雲端那一份用 `aws ec2 describe-security-group-rules` 列，取 `SecurityGroupRuleId`；不加篩選時列出的是整個區域的規則，要先依 `GroupId` 排除兩種 security group：沒有納管的，以及使用內嵌規則的（規則寫在 `aws_security_group` 的 `ingress` 區塊裡，`plan` 自己就列得出多出來的規則）。
- **RDS 資料庫**：`aws_db_instance` 的 `id` 是 `db-` 開頭的資源 ID，不是資料庫的名稱。雲端那一份在 `aws rds describe-db-instances` 的輸出裡取同樣是 `db-` 開頭的 `DbiResourceId`，不取記著資料庫名稱的 `DBInstanceIdentifier`。
- **IAM 角色的政策**：附加的政策沒有單獨的 ID，要把上面指令最後一行的方括號換成 `[.type, .values.role, .values.policy_arn]`，取 `aws_iam_role_policy_attachment` 那幾行的角色與政策 ARN，跟 `aws iam list-attached-role-policies --role-name <角色名稱>` 的輸出比對。這條 `aws iam` 指令不列內嵌政策，內嵌政策另外用 `aws iam list-role-policies --role-name <角色名稱>` 列出，State 那一份用原本的指令，`aws_iam_role_policy` 的 ID 是「角色名稱:政策名稱」。

列出雲端資源的指令，以及找到沒有納管的資源之後怎麼分類，在 [有半套 IaC 但文件缺失的環境接管](/devops/infra/takeover/partial-iac-no-docs/) 的〈哪些資源在 state 裡、哪些不在〉。

只要找對整個網際網路開放的 security group 規則時，可以改用 AWS Config 的檢查項目（Config rule），它持續檢查雲端上的現況，不管 security group 有沒有納管。涵蓋任意連接埠的是 [vpc-sg-open-only-to-authorized-ports](https://docs.aws.amazon.com/config/latest/developerguide/vpc-sg-open-only-to-authorized-ports.html)，准許對外開放的連接埠填在它的參數裡。

## 緊急修改撤回或寫回 repo：判斷的依據、各類修改寫回的做法，以及寫回之後的核對

服務中斷時先在主控台上改納管（登記在 State 裡）的資源，或另外建立資源，省掉的是 PR 與 `apply` 的等待。代價是從改完到寫回之前，repo 與現況不同（這種差異稱為 [Drift（設定漂移）](/devops/infra/knowledge-cards/drift/)）：這段期間任何人對同一份 State 跑 `apply`，都可能把修正蓋掉。

### 記錄、通知，以及確認由誰維護

改的人每改一處就記進變更日誌，並通知其他會跑 `apply` 的人先不要跑；服務恢復之後，在下一次 `apply` 之前處理完。合併 PR 就由 CI 執行 `apply` 的團隊，要通知的是會合併 PR 的人；`apply` 另有排程時，先暫停排程。變更日誌是修改的人每改一次就寫一筆的紀錄，寫下改了什麼與為什麼，欄位與範例在 [手動環境的可控底線與納管準備](/devops/infra/before-infra/manual-environment-baseline/) 的〈讓變更留下痕跡〉。

處理之前先確認改到的資源由誰維護；看不出來時，查資源的標籤，以及稽核紀錄裡建立它的呼叫者。規則各自寫成一個資源時，依新加的規則該寫進哪一份設定檔判斷，不依 security group 本身寫在哪一份。由另一份 State、另一個工具或別的團隊維護的資源，撤回或寫回都在維護它的那份設定裡做，不用 `import` 納進自己的設定檔，因為同一個資源登記在兩份 State 裡時，兩邊會互相覆蓋。改的人要立刻通知那個團隊，他們的下一次 `apply` 可能蓋掉這次修改。下面的判斷與做法，適用於由自己這份設定檔維護、或還沒有人納管的資源。

### 撤回或寫回的判斷

雲端服務不提供反向操作的修改撤不回去，直接把現況寫回 repo，例如 RDS 的儲存空間不能就地縮小，要縮小得另建一個較小的資料庫再切換過去（[Managing capacity automatically with Amazon RDS storage autoscaling](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_PIOPS.Autoscaling.html)），S3 的物件版本控制啟用之後只能暫停，回不到沒有啟用過的狀態（[Retaining multiple versions of objects with S3 Versioning](https://docs.aws.amazon.com/AmazonS3/latest/userguide/Versioning.html)）。

其餘的修改，看拿掉它之後，故障是否會再發生，或再發生時損失是否會變大。兩項有一項成立就屬於「會」：

- **會**：寫回 repo。監控主機收不到 API 主機的指標時，讓監控主機連進來的規則屬於這一種，拿掉之後指標又會中斷。緊急時開放得比需要的寬時，寫回的是縮小之後的值，例如只准許監控主機的來源，不是當時的 `0.0.0.0/0`。修改只是暫時繞過故障時，例如記憶體洩漏時調高台數，同樣先寫回，並在 PR 寫明根因修好之後要把台數調回。
- **不會**：這次修改只在排查時用到，撤回。半夜為了除錯對整個網際網路開放的 22 埠、暫時關掉的 S3 公開存取封鎖都屬於這一種，把它們寫回，臨時的開放就成了 repo 宣告的值，之後的 `plan` 都是 `No changes`。
- **還不知道**：先寫回，確定用不到時另開 PR 調回原值，例如流量高峰時調高的資料庫機型；直接撤回的代價是同一個故障再發生。放寬了存取，或關掉、調弱了保護的（例如縮短備份的保留天數），寫回的不是當時的值，因為留著的代價是外洩或資料遺失：放寬的先縮小到服務實際用到的來源或權限，保護先改回原本的值，再把這時的值寫回。之後故障再發生，就屬於「會」；沒有再發生，而縮小的值也用不到時，另開 PR 撤回。一次改了好幾處、分不出哪一處有效時，逐處這樣處理。

定期檢查才發現的改動，先到稽核紀錄查出改的人、問到原因，再照上面的依據判斷。問不到原因時（接手環境時常見），關掉或調弱了保護的，確認沒有服務依賴現在的值之後改回去；對整個網際網路開放的，查出實際連線的來源之後縮小；其餘的照現況寫回，因為 `plan` 列得出來的差異不寫回的話，下一次 `apply` 就會改掉它。逐條判斷的依據在 [Drift 分類處理指南](/devops/infra/takeover/partial-iac-drift-triage/) 的〈每條 drift 的處理決策〉。

### 撤回的做法

撤回之前要確認這個動作不會造成別的損害：調回資料庫機型會停機，要排時段；切換到備用主機的期間寫入的資料，要先搬回原本的主機。撤回的做法依 `plan` 是否列出這處修改而不同：

- **`plan` 列成差異的修改**：確認 `plan` 只列出要撤回的項目之後跑一次 `apply`，就改回宣告的值；還列出要寫回的項目時，先把它們寫進設定檔。CI 執行的是事先存下的 plan 檔時，要先重新產生，因為存檔之後才做的修改不在裡面。
- **`plan` 不列的修改**：例如沒有獨占清單（列出准許的全部規則的資源）時多加的獨立規則（每條規則各寫一個資源），`apply` 不會動它，要在主控台改回去，再看一次現況確認。限定來源的規則刪掉之後，已經建立的連線不會立刻中斷（[Amazon EC2 security group connection tracking](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/security-group-connection-tracking.html)），要確認對方已經斷線時，到主機上看現有的連線。
- **刪掉舊的再新增的修改**：兩種做法都要做。把獨立規則的來源從 IP 範圍換成另一個 security group 是一例：`plan` 只列出要加回去的舊規則，跑過 `apply` 之後新規則還開著，要在主控台刪掉。

### 寫回的做法

寫回時是否需要 `import`，看雲端上現在的那個資源是否登記在 State 裡，比對的是資源的 ID，不是設定檔裡的資源名稱。State 登記的 ID 就是它時，把設定檔的值改成要保留的值就好。沒有登記時，只補宣告的話 `plan` 會把它當成要新建的資源，所以另外要用 `import` 把雲端上的資源對應到設定檔裡的宣告。改到的內容分成下面幾種：

- **納管資源的屬性**：資源已經在 State 裡，把設定檔的值改成要保留的值，原本沒有宣告的屬性補上宣告。資料庫的機型這類修改可能排到下一個維護時段才生效，這時寫進設定檔的是等待生效的值；生效之前 `plan` 可能仍然列出這項差異（[aws_db_instance](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_instance)），不代表寫錯。
- **機密值**：緊急重設了資料庫的密碼時，不把新值寫進設定檔，因為明文會同時留在 repo 與 State 裡；在存放機密的位置更新它，做法是 [Tagging 規範與 Secrets 不進 code](/devops/infra/08-governance-habits/tagging-secrets/) 的〈IaC 怎麼引用 secret〉裡，IaC 只建立容器、值在 IaC 之外寫入的那一種。`plan` 不列這處修改，所以 `No changes` 不代表已經處理完；沒有更新存放的位置時，應用程式下一次從那裡讀到的是舊密碼，就連不上資料庫（從機制推論）。
- **由另一個資源宣告的設定**：宣告它的資源不在 State 裡，補上那個資源的宣告，並用 `import` 納管。緊急開啟了 S3 的物件版本控制時，補的是 `aws_s3_bucket_versioning`。
- **緊急時新建的資源**：整個資源都不在 State 裡，補上宣告並用 `import` 納管，`import` 區塊的寫法跟下面的「新增規則」相同。新資源取代了 State 裡既有的資源、又沿用原本的資源名稱時，例如從備份還原的資料庫，先用 `tofu state rm` 把舊的移出 State，再 `import` 新的；舊的從此沒有納管，還要留一段時間時，用標籤寫上負責人與到期日。一次要納管一批時，優先序、分批與驗證在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/)。
- **緊急時刪掉的納管資源**：從設定檔刪掉它的宣告，否則 `plan` 會把它列成要新建。
- **被忽略的屬性（列在資源的 `ignore_changes` 裡）**：設定檔裡的值對已經建好的資源沒有作用，要改的是決定這個值的設定。自動擴展的台數被手動調高時，改的是擴展的上下限或政策，否則自動擴展會再把台數調低。資源重建時也要保留這次的值時，把設定檔裡的初始值一起改掉。`plan` 不列這處修改，所以要記進變更日誌。
- **留在主控台的設定**：刻意不納管，或 provider 沒有支援的，沒有設定檔可以寫回，記進變更日誌；有定期匯出的，重新匯出一次。要保存哪幾種紀錄在 [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/) 的〈留在主控台的設定要另外保存的紀錄〉。

security group 的內嵌規則是 `aws_security_group` 的屬性，新增、修改或刪除都是把 `ingress` 區塊改成要保留的規則，不需要 `import`；實跑新增一條，在設定檔補上同一條規則之後 `plan` 沒有差異。刪到一條都不剩時的寫法，在〈主控台多加的 security group 規則：內嵌規則、獨立規則與獨占清單各自的結果〉。

獨立規則各自是一個資源，依緊急修改的內容分開處理：

- **改了既有規則的值，規則 ID 沒有變**：把設定檔裡那個資源的值改成要保留的值，不需要 `import`，因為它已經在 State 裡。要保留的就是現況時，實跑之後 `plan` 沒有差異；要保留的是縮小之後的值時，`plan` 列出從現況縮小到新值的改動，由 `apply` 套用。
- **刪掉既有的規則**：從設定檔刪掉那個資源，否則 `plan` 會把它列成要新建的規則。有獨占清單時，清單裡對它的引用也要一起刪，留著的話，清單引用的資源在設定檔裡已經不存在，`plan` 會以 `Reference to undeclared resource` 失敗。
- **刪掉之後又新增，規則 ID 換掉**：把來源從 IP 範圍換成另一個 security group 時，主控台不能直接改，要刪掉舊規則再新增一條（[Configure security group rules](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/changing-security-group.html#add-remove-security-group-rules)）；規則被刪掉之後又在主控台加回同一條時也一樣。State 登記的還是舊規則的 ID，不處理的話，`plan` 會把設定檔裡的那條規則列成要新建，加回的是同一條時 `apply` 因為規則重複而失敗（從新增規則沒有 `import` 的實測推論，沒有實跑）。寫回時當成刪除加新增：新規則在設定檔用一個新的資源名稱，舊的那個資源刪掉。沿用原本的名稱時，State 裡那個名稱還登記著舊規則，`import` 區塊不生效（[Import](https://opentofu.org/docs/language/import/)），要先用 `tofu state rm` 移掉舊的登記。
- **新增規則**：新的規則不在 State 裡，只加 HCL（設定檔用的語言）的話，`plan` 會把它當成要新建的規則，`apply` 時 API 以 `InvalidPermission.Duplicate` 拒絕（實跑在 moto 上得到這個錯誤；AWS 的定義在 [Error codes for the Amazon EC2 API](https://docs.aws.amazon.com/AWSEC2/latest/APIReference/errors-overview.html)）。要用 `import` 區塊把雲端上那一條對應到設定檔裡的資源：

```hcl
import {
  to = aws_vpc_security_group_ingress_rule.monitoring
  id = "sgr-0123456789abcdef0"
}
```

`to` 是寫回之後這條規則在設定檔裡的資源名稱，由寫回的人取。`id` 是佔位的規則 ID，實際的值在主控台的規則列表，或 `aws ec2 describe-security-group-rules --filters Name=group-id,Values=<security group 的 ID>` 的輸出裡。`id` 的格式依 `to` 的資源類型而不同，在 provider 文件該資源的 Import 段查：`aws_security_group_rule` 用的是由 security group ID、方向、協定、連接埠與來源組成的字串，實跑時填 `sgr-` 開頭的 ID，`plan` 直接失敗。

規則的 HCL 可以自己寫，也可以由 OpenTofu 依現況產生：加上 `import` 區塊之後執行 `tofu plan -generate-config-out=generated.tf`，對應的 HCL 會寫進 `generated.tf`；檔名可以自己取，檔案不能已經存在。這個功能在 OpenTofu 文件裡標為實驗性質（[Generating configuration](https://opentofu.org/docs/language/import/generating-configuration/)），產生的內容要修改過才能提交：security group 的 ID 是固定的字串，要改成引用 `aws_security_group` 資源，值是 `null` 的欄位要刪掉。其他要審查的項目在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/) 的〈生成 HCL 的 review 要點〉。

新規則所屬的 security group 有獨占清單時，寫回的人要在同一個 PR 把新規則加進清單；政策所屬的 IAM 角色有獨占清單時也一樣。規則的清單改成下面這樣：

```hcl
  ingress_rule_ids = [
    aws_vpc_security_group_ingress_rule.https.id,
    aws_vpc_security_group_ingress_rule.monitoring.id, # 這次寫回的規則
  ]
```

實跑時只加了 `import` 與規則的 HCL、沒有改清單，`plan` 是 `1 to import, 0 to add, 1 to change`；`apply` 回報成功，同時移除了剛用 `import` 納管的規則，因為清單裡沒有它，緊急修正就此失效。把新規則也加進清單之後是 `1 to import, 0 to add, 0 to change`，規則留著。

### 寫回之後的核對

規則的值照現況寫回時，不論 HCL 是自己寫的還是產生的，完成之後的 `tofu plan` 都應該是 `Plan: 1 to import, 0 to add, 0 to change, 0 to destroy.`，寫回幾條，`import` 的數字就是幾。實跑時 `apply` 之後再跑一次 `plan`，回報 `No changes`。數字不同時，看多出來的改動屬於哪一種：

- **`import` 比寫回的條數少，`add` 不是 0**：少的那一條 `import` 區塊沒有生效，多半是 `to` 填了 State 裡已經登記的名稱。
- **`destroy` 不是 0**：`plan` 要刪掉這次納管的資源再重建。資料庫這類有狀態的資源會遺失資料，不能 `apply`，要先把 HCL 改成現況。規則的來源從 IP 範圍改成另一個 security group 時也會這樣，因為來源的類型不能就地修改（依 provider 的原始碼，沒有實跑）；重建的期間這條規則短暫不存在，接受這段中斷時才 `apply`。
- **`change` 列在這次納管的資源上**：HCL 的值跟現況不同，`apply` 會把現況改成 HCL 的值。寫回的是縮小之後的值時，列出的就是這項改動，確認只有這一處就可以 `apply`。只有 `tags_all` 不同時，是 provider 要補上設定裡的預設標籤（`default_tags`），也可以 `apply`（從機制推論，沒有實跑）。從備份還原的資料庫常列出 `identifier`、參數群組與 security group：`identifier` 在設定檔改成新的名稱，後兩項是還原時沒有指定就套用預設的（[Restoring to a DB instance](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_RestoreFromSnapshot.html)）。
- **`change` 列在獨占清單上**：清單漏了新規則，或雲端上另有清單以外的規則，看要移除的規則 ID 是哪一條。

寫回的 PR 上，`plan` 沒有差異或只有 `import`，代表寫進設定檔的部分已經跟現況一致，不代表緊急修改都處理完了。加了兩條獨立規則而只寫回一條時，漏掉的那一條在沒有獨占清單時留在雲端上，`plan` 不列；有獨占清單時列在清單的 `change` 裡，`apply` 會刪掉它。所以寫回的人要拿變更日誌逐筆核對。

`plan` 還列出其他差異時，這次 `apply` 會把那幾處一起改回宣告的值，要先到稽核紀錄分辨它們是誰改的；是別人還沒處理完的緊急修改時，等那個人撤回或寫回之後再 `apply`。寫回的人在 commit message 寫出那次故障、修改的原因與時間，之後查這條規則的人就不必回頭翻稽核紀錄。
