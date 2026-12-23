---
title: "Unmanaged Resource（未納管資源）"
date: 2026-12-23
description: "主控台上看得到一個資源，而 repo 裡找不到它、plan 也沒有提到它，要分辨它是忘記納管、刻意留在主控台，還是由別的設定檔管理時"
weight: 80
tags: ["infra", "knowledge-cards", "iac", "terraform"]
autolink_terms: ["沒有納管的資源"]
---

雲端上存在、而沒有登記在 [State（IaC 狀態檔）](/devops/infra/knowledge-cards/state/) 裡的資源，稱為未納管資源（unmanaged resource）。資源經由 `apply` 建立，或用 [terraform import](/devops/infra/knowledge-cards/terraform-import/) 納入，才會登記進 State；在主控台、CLI 或別的工具建立的資源都不會。`plan` 從 State 登記的資源出發，逐一讀回現況，所以未納管資源被新建、修改或刪除，`plan` 都不列出來。

## 跟其他概念的關係

未納管資源與下面幾種情形都會讓雲端、State 與設定檔對不起來，差別在哪一邊有、哪一邊沒有：

- **[Drift（設定漂移）](/devops/infra/knowledge-cards/drift/)**：設定檔宣告的值跟雲端不同。改到已經納管的資源時，多半由 `plan` 列出；未納管資源沒有宣告的值可以比對。
- **State 裡有、雲端上沒有的登記**：資源在 IaC 以外被刪掉，State 還記著它。設定檔裡仍有宣告時，`plan` 把它列成要新建。這種登記有時也稱為 orphaned entry。
- **[Orphaned Resource（孤兒資源）](/devops/infra/knowledge-cards/orphaned-resource/)**：判斷的依據是還有沒有主機或服務在用，跟是否納管無關。沒有主機在用的磁碟可以仍然登記在 State 裡，正在服務客戶的主機也可以沒有納管。
- **以 `data` 區塊引用的資源**：設定檔讀取它的屬性，不負責建立或修改它，它在這份設定檔裡同樣沒有納管。

資源是否納管，是針對某一份 State 說的。網路團隊的 State 管理的 VPC，從應用程式團隊的 State 看是未納管資源。

## 可觀察訊號與例子

- 主控台的清單比 `terraform state list` 多，而 `plan` 回報 `No changes`。
- `apply` 新建資源時，雲端回報同名或重複的錯誤：同一個資源已經在雲端上，只是沒有登記。
- 納管的 security group 上有一條 repo 裡找不到的規則：每條規則各寫一個資源時，手動多加的那一條本身就是未納管資源。

例如一次故障中，值班的人在主控台另外建立一個 security group，讓監控主機連進 API 主機。服務恢復之後，每天執行的 `plan` 都沒有差異，這個 security group 一直留著；半年後盤點的人看到它，只能到稽核紀錄查是誰建的，而稽核紀錄可能已經過了保存期限。

## 判斷條件與後果

未納管本身不代表要處理，後果依它沒有納管的原因而不同：

- **由另一份 State、另一個工具或另一個團隊維護**：把它 import 進自己的設定檔，兩邊會互相覆蓋，因為兩份設定各自把它改回自己宣告的值。維持不納管，設定檔要用到它時以 `data` 區塊讀取。
- **刻意留在主控台**：代價是修改沒有經過 PR 審查，也沒有版本紀錄。沒有一份清單寫下留著的理由時，盤點的人分不出它是刻意留下的還是忘記納管的，每次盤點都要重查一次。
- **忘記納管**：屬於這一種的是應該由 repo 管理、而沒有人補上宣告的資源。security group 與 IAM 角色這類安全邊界的風險最高，因為放寬它的修改不會出現在任何一次 `plan` 裡；補上宣告並用 import 納入之後，宣告過的屬性再被改掉才列得出來。
- **`apply` 中途失敗**：資源已經建好，而工具還沒把它寫進 State。直接重跑 `apply` 會再建一次，結果是重複的錯誤或多出一份，要先 import 已經建好的那一個。

要找出未納管資源，得另外拿雲端的清單減去 State 的清單，做法在 [雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回](/devops/infra/07-infra-as-pr/console-changes-in-plan-and-apply/) 的〈拿雲端的清單減去 State 的清單〉。該不該納管的條件，在 [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/) 的〈寫進 IaC 或留在主控台的條件〉；一次納管一批的優先序與驗證，在 [Unmanaged Resource 批次 Import 工作流](/devops/infra/takeover/partial-iac-bulk-import/)。

## 鄰卡

- [State（IaC 狀態檔）](/devops/infra/knowledge-cards/state/)
- [terraform import](/devops/infra/knowledge-cards/terraform-import/)
- [Orphaned Resource（孤兒資源）](/devops/infra/knowledge-cards/orphaned-resource/)
- [Authoritative Resource（權威資源）](/devops/infra/knowledge-cards/authoritative-resource/)
