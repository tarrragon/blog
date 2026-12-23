---
title: "terraform plan / apply"
date: 2026-06-26
description: "IaC 的兩個核心操作：plan 只看不動（產出差異報告）、apply 真的動（執行差異）"
weight: 40
tags: ["infra", "knowledge-cards"]
aliases: ["/infra/knowledge-cards/terraform-plan-apply/"]
---

`terraform plan` 和 `terraform apply` 是 Terraform 操作基礎設施的兩個核心指令。plan 比對三方（[state](/devops/infra/knowledge-cards/state/) 檔、雲端現況、HCL 描述）產出差異報告，告訴使用者「如果 apply 會發生什麼」，但不做任何改動。apply 執行 plan 算出的差異，在雲端建立、修改或刪除資源。

## 跟其他概念的關係

plan/apply 的分離是 [IaC](/devops/infra/knowledge-cards/iac/) 可審查性的基礎。模組七（PR 流程）的核心機制就是「PR 觸發 plan → plan 結果貼回 PR → reviewer 看 plan 再決定要不要 apply」。這個「先看再動」的流程跟手動操作（直接在 Console 改）的根本差別。

## 可觀察訊號

需要理解 plan/apply 的情境包括：第一次跑 Terraform、review 別人的 infra PR（看 plan 輸出）、排查 drift（plan 在沒有 code 變更的情況下顯示差異）、或決定一次 apply 是否安全。

## 判斷條件與後果

plan 輸出的三種動作標記：

| 標記  | 意義                           | 風險                                                     |
| ----- | ------------------------------ | -------------------------------------------------------- |
| `+`   | 新增資源                       | 多數低（例外見表下）                                     |
| `~`   | 修改資源（in-place update）    | 中（看改什麼，改 tag 低風險、改 instance type 可能重啟） |
| `-/+` | 先刪後建（forces replacement） | 高（stateful 資源如 RDS 代表資料遺失）                   |
| `-`   | 刪除資源                       | 高（不可逆）                                             |

`+` 的例外有下面幾種。有人在主控台刪掉的資源要被重建時，先查刪掉的原因。資源已經在雲端上、只是沒有登記在 State 裡時，`apply` 會因為重複而失敗，或多建一份，要改用 [terraform import](/devops/infra/knowledge-cards/terraform-import/)。獨占清單（列出准許的全部規則或政策的資源，屬於 [Authoritative Resource（權威資源）](/devops/infra/knowledge-cards/authoritative-resource/)）直接新建時，會移除清單以外的既有項目，而 plan 不列出它們，實測在 [雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回](/devops/infra/07-infra-as-pr/console-changes-in-plan-and-apply/) 的〈主控台多加的 security group 規則：內嵌規則、獨立規則與獨占清單各自的結果〉。

review plan 時最需要警惕的是 `-/+`（forces replacement）——看起來只是改一個屬性，但某些屬性的修改會觸發資源重建（例如替既有的 RDS 資料庫把 `storage_encrypted` 改成 `true`）。`local_file` 只改 `file_permission` 也會印 `# forces replacement`，實跑的輸出在 [多台主機維護清單的實作紀錄：在容器上安裝 ansible-core 與 Terraform、由 Terraform 產生 inventory、用 Ansible 的範本部署每台的清單、以 sudo 與 systemd-run 執行檢查腳本，以及清理](/devops/operations/09-host-lifecycle/hands-on/multi-host-manifest-walkthrough/)〈由 Terraform 產生 inventory：init、plan、apply 與 local_file 的檔案權限〉。

plan 與 apply 之間可能有時間差。如果 plan 之後、apply 之前有人手動改了雲端資源，apply 時的實際行為可能跟 plan 預期的不同。多數團隊在 apply 階段會重跑一次 plan 並要求結果一致。

## 鄰卡

- [State](/devops/infra/knowledge-cards/state/)
- [Drift](/devops/infra/knowledge-cards/drift/)
- [IaC](/devops/infra/knowledge-cards/iac/)
