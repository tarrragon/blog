---
title: "Authoritative Resource（權威資源）"
date: 2026-12-23
description: "有人在主控台多加的規則、政策或成員，plan 有時列出有時不列，或 apply 之後別人加的權限不見了，要判斷這個資源宣告的是完整清單還是其中一項時"
weight: 79
tags: ["infra", "knowledge-cards", "iac", "terraform"]
---

權威資源（authoritative resource）是宣告內容等於某個範圍完整清單的 IaC 資源：這個範圍裡有、而宣告裡沒有的項目，`plan` 列成要移除，`apply` 會移除它。範圍可以是一個 [Security Group](/devops/infra/knowledge-cards/security-group/) 的全部規則、一個 IAM 角色附加的全部政策，或一個 GCP 專案的整份 IAM 政策。只宣告範圍裡的其中一項、不管其他項目的，稱為非權威資源（non-authoritative resource）。Google 的 provider 文件用 authoritative 這個詞，AWS 的 provider 文件寫成 exclusive；資源名稱以 `_exclusive` 結尾的那幾個，本站文章稱為獨占清單。

[DNS](/devops/infra/knowledge-cards/dns/) 裡的 authoritative 是另一個意思，指保存某個網域正式紀錄的名稱伺服器。

## 跟其他概念的關係

權威與非權威的差別在於 `plan` 比對的範圍。兩種資源都登記在 [State（IaC 狀態檔）](/devops/infra/knowledge-cards/state/) 裡；`plan` 對權威資源讀回整個範圍再比對，對非權威資源只讀回 State 登記的那一項。所以同一次手動新增，在權威資源底下是 `plan` 列得出來的 [Drift（設定漂移）](/devops/infra/knowledge-cards/drift/)，在非權威資源底下是一個 [Unmanaged Resource（未納管資源）](/devops/infra/knowledge-cards/unmanaged-resource/)，`plan` 回報沒有差異。

同一個範圍常有兩種資源可以選，名稱看不出是哪一種，要讀 provider 文件：

| 範圍                      | 權威資源                                                                                   | 非權威資源                                                                  |
| ------------------------- | ------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| security group 的規則     | `aws_security_group` 的 `ingress`、`egress` 區塊；`aws_vpc_security_group_rules_exclusive` | `aws_vpc_security_group_ingress_rule`、`aws_vpc_security_group_egress_rule` |
| IAM 角色附加的政策        | `aws_iam_role_policy_attachments_exclusive`                                                | `aws_iam_role_policy_attachment`                                            |
| 一份 IAM 政策附加到的對象 | `aws_iam_policy_attachment`，範圍是整個 AWS 帳號                                           | `aws_iam_role_policy_attachment`                                            |
| GCP 專案的 IAM 政策       | `google_project_iam_policy`（整份政策）、`google_project_iam_binding`（一個角色的成員）    | `google_project_iam_member`                                                 |

## 可觀察訊號與例子

- 有人在主控台多加一條規則或多附加一份政策，`plan` 回報 `No changes`：宣告用的是非權威資源。
- `apply` 之後，別的團隊附加的權限不見了，而這次的 PR 沒有提到它：宣告用的是權威資源，而那個範圍還有別的來源在寫入。
- 兩份設定檔輪流 `apply`，同一組項目每次都被加回又移除：兩邊都把同一個範圍宣告成自己的完整清單。

`aws_iam_policy_attachment` 是名稱容易誤認的例子，它跟 `aws_iam_role_policy_attachment` 只差一個 `role`。它宣告的是「這份政策在整個帳號裡只附加給這些對象」，設定檔裡只寫了 A 角色時，別的設定檔或主控台附加到 B 角色的同一份政策，會在 `apply` 時被卸下（[aws_iam_policy_attachment](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_policy_attachment)）。

## 判斷條件與後果

選哪一種，依這個範圍有幾個來源在寫入：

- **只由一份設定檔寫入**：權威資源讓 `plan` 列得出多出來的項目，臨時對外開放的規則不會一直留著。代價是故障時在主控台加的規則，沒有寫回設定檔就會在下一次 `apply` 被移除。
- **有好幾個來源寫入**（幾份設定檔、執行期加規則的程式、另一個團隊）：權威資源會移除其他來源加的項目，所以用非權威資源。代價是多出來的項目 `plan` 不列，要另外拿雲端的清單比對。
- **同一個範圍混用兩種**：權威資源把非權威資源加的項目當成多出來的，兩邊互相移除或覆蓋。例外是清單裡列得出那些項目的情形：獨占清單本來就跟非權威資源一起用，把每一項的 ID 列進清單就不衝突。

替既有的範圍加上權威資源時，新建與納入的結果不同。新建時 `plan` 只列出 `1 to add`，範圍裡原有而宣告沒有的項目不會列出，`apply` 之後就被移除；先用 [terraform import](/devops/infra/knowledge-cards/terraform-import/) 納入，`plan` 才會把它們列成要移除。這個差別在 security group 的獨占清單上實測過，步驟在 [雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回](/devops/infra/07-infra-as-pr/console-changes-in-plan-and-apply/) 的〈獨占清單的寫法，以及加到既有的 security group 上〉。範圍越大，漏列的後果越重：`google_project_iam_policy` 涵蓋整個專案的權限，漏列管理者自己時會失去專案的存取權，它的文件同樣建議先 import（[google_project_iam](https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/google_project_iam)）。

## 鄰卡

- [State（IaC 狀態檔）](/devops/infra/knowledge-cards/state/)
- [Drift（設定漂移）](/devops/infra/knowledge-cards/drift/)
- [Unmanaged Resource（未納管資源）](/devops/infra/knowledge-cards/unmanaged-resource/)
- [IAM（Identity and Access Management）](/devops/infra/knowledge-cards/iam/)
