---
title: "terraform import"
date: 2026-12-23
description: "雲端上已經有手動建立的資源、想改由 Terraform 或 OpenTofu 管理，或 import 之後的 plan 沒有差異，要判斷這是否代表設定檔已經寫齊時"
weight: 81
tags: ["infra", "knowledge-cards", "iac", "terraform"]
---

`terraform import`（OpenTofu 是 `tofu import`）把雲端上既有的資源登記進 [State（IaC 狀態檔）](/devops/infra/knowledge-cards/state/)，對應到設定檔裡的一個資源位址，例如 `aws_security_group.api`。登記的動作只寫 State，不建立也不修改雲端上的資源。登記之後，`plan` 才會拿設定檔的宣告跟這個資源的現況比對。

同一件事有兩種寫法，差別在 import 的內容能不能在執行之前審查：

| 寫法                                          | 什麼時候寫進 State | 執行之前看得到什麼                         | 設定檔的內容                                                          |
| --------------------------------------------- | ------------------ | ------------------------------------------ | --------------------------------------------------------------------- |
| 指令：`terraform import <資源位址> <資源 ID>` | 執行當下           | 沒有預覽                                   | 要先自己寫好 `resource` 區塊，指令不產生設定檔                        |
| 設定檔裡的 `import` 區塊（Terraform 1.5 起）  | `apply` 的時候     | `plan` 列出 `1 to import` 與會一起做的修改 | 自己寫，或在 `plan` 加 `-generate-config-out=<檔名>` 依現況產生再修改 |

資源 ID 的格式依資源類型而不同，寫在 provider 文件該資源的 Import 段。

## 跟其他概念的關係

import 處理的對象是 [Unmanaged Resource（未納管資源）](/devops/infra/knowledge-cards/unmanaged-resource/)：資源在雲端上，而 State 沒有登記。資源已經登記、只是值被人改過時，那是 [Drift（設定漂移）](/devops/infra/knowledge-cards/drift/)，把設定檔改成要保留的值就好，不需要 import。

`plan -refresh-only` 與 import 都不修改雲端。refresh-only 指更新已登記資源的值；import 指替還沒登記的資源新增一筆登記。設定檔裡的資源改名或搬進 module 時，資源早已登記，用的是 `moved` 區塊，它改的是登記的位址。

## 可觀察訊號與例子

- `apply` 新建資源時，雲端回報重複或同名的錯誤，例如 `InvalidPermission.Duplicate`：要新建的規則已經在雲端上，只在設定檔補了宣告而沒有 import。
- import 之後 `plan` 列出修改：設定檔寫的值跟現況不同，`apply` 會把現況改成設定檔的值。

以一個手動建立、已經開啟儲存加密的 RDS 資料庫為例：import 之後補寫的設定檔漏了 `storage_encrypted`，provider 把沒寫的值當成 `false`，而這個屬性在建立之後不能修改，所以 `plan` 列出的是先刪後建（`-/+`）。import 本身沒有動到資料庫，接著的 `apply` 會刪掉它（從 AWS provider 6.75.0 的原始碼推論，沒有實跑）。

## 判斷條件與後果

import 之後的第一次 `plan`，結果分成下面幾種：

- **沒有差異**：設定檔宣告過的屬性跟現況一致。這個結果不涵蓋沒有宣告而 `plan` 不列差異的屬性，也不涵蓋附加在這個資源上、各自是一個資源的項目：import 了 security group 而漏掉其中一條獨立規則時，`plan` 照樣沒有差異，那條規則仍然沒有納管。要確認寫齊，得另外拿雲端的清單核對。
- **列出就地修改（`~`）**：`apply` 會改動雲端。要保留的是現況時，代表設定檔還沒寫對；要改的本來就是雲端時，這一列就是這次的變更。
- **列出先刪後建（`-/+`）或刪除**：設定檔跟現況差在不能就地修改的屬性。有狀態的資源在這時 `apply` 會遺失資料。

同一個雲端資源只能登記在一份 State 的一個位址底下。它已經由另一份 State 管理、又 import 進來時，兩份設定會輪流把它改回自己宣告的值。`import` 區塊的目標位址已經登記了別的資源時，區塊不生效，也不會取代原本的登記，要先用 `state rm` 移掉舊的。

一條規則或一個資源的寫回步驟，在 [雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回](/devops/infra/07-infra-as-pr/console-changes-in-plan-and-apply/) 的〈寫回的做法〉；一次納管一批的優先序、分批與驗證，在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/)。

## 鄰卡

- [State（IaC 狀態檔）](/devops/infra/knowledge-cards/state/)
- [terraform plan / apply](/devops/infra/knowledge-cards/terraform-plan-apply/)
- [Unmanaged Resource（未納管資源）](/devops/infra/knowledge-cards/unmanaged-resource/)
