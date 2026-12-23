---
title: "Drift（設定漂移）"
date: 2026-06-26
description: "沒有人改過程式碼而 plan 列出變更，或發現雲端上的設定跟 repo 宣告的不同，要判斷它從哪裡來、該改回去還是寫回程式碼時"
weight: 3
tags: ["infra", "knowledge-cards", "drift", "iac"]
autolink_terms: ["Infrastructure Drift"]
aliases: ["/infra/knowledge-cards/drift/", "/devops/ci/knowledge-cards/infrastructure-drift/", "/ci/knowledge-cards/infrastructure-drift/"]
---

Drift 指的是 IaC 宣告的設定（程式碼，與上一次 apply 記下的 [state](/devops/infra/knowledge-cards/state/)）跟雲端上的實際資源狀態之間的不一致。最常見的來源是有人繞過 IaC、直接在 Console 手動修改資源設定（這種操作方式英文常稱 ClickOps）——state 不知道這次改動發生了。改到的是 `plan` 比對得到的屬性時，下一次 `plan` 會把手動改的設定列成要修正回程式碼的版本；比對不到的改動，`plan` 不會列出。人以外的來源也會造成 drift：自動擴展這類外部的控制程式調整了資源的值，或 provider 升級之後改了某個屬性的預設值。

Drift 的代價會延遲浮現。手動改的當下看起來沒問題——設定改了、服務正常。問題出在後續某次不相關的 `apply`：那次的 `plan` 把手動改的設定列成要改回的差異，而跑 `apply` 的人沒有看出它跟這次的 PR 無關，設定就被改回程式碼的版本，服務因此斷線，PR 的程式碼差異裡看不到這件事。Drift 累積越多，每次 `apply` 的不確定性越高，最終團隊會開始害怕跑 `apply`，IaC 名存實亡。

## 跟其他概念的關係

Drift 是 Console 唯讀鐵律存在的根本理由。[模組一：Console 唯讀鐵律](/devops/infra/01-minimal-iac/console-readonly-minimal-viable/)用權限機制（人類身分唯讀、寫入權限留給自動化身分，見 [IAM](/devops/infra/knowledge-cards/iam/)）讓「在 Console 改不動」成為預設狀態，從源頭消除 drift 的產生。

部署前的審查也依賴宣告與現況一致。[Environment Protection](/devops/ci/knowledge-cards/environment-protection/) 要求部署到 production 之前由人核准，而核准的人看的是程式碼與 `plan`；有 `plan` 列不出來的 drift 時，他看到的內容跟真實環境不同。

## 可觀察訊號

Drift 存在的訊號：`terraform plan` 在沒人改過程式碼的情況下顯示變更（可能是有人在 Console 動了東西，也可能是合併的 PR 還沒 apply）、團隊開始說「跑 plan 前先看看有沒有奇怪的差異」、某次例行 apply 意外改掉了不該改的設定。

偵測 drift 的主動方式是定期跑 `terraform plan` 但不 apply，把 diff 輸出當成 drift 偵測的報告。plan 只比對 state 裡有的資源：有人在主控台另外新增、不在 state 裡的資源（例如寫成獨立資源的一條防火牆規則），plan 照樣回報 `No changes`，範圍見 [多台主機的維護清單：值的分層與合併的位置、用 Ansible 的 inventory 與範本產生每台的清單、由 Terraform 的輸出產生 inventory、跨主機執行的 exit code，以及單台清單的適用範圍](/devops/operations/09-host-lifecycle/multi-host-manifest/)〈清單裡要到主控台確認的項目與 terraform plan 的比對範圍〉；各種手動修改在 `plan` 與 `apply` 的結果，實測在 [雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回](/devops/infra/07-infra-as-pr/console-changes-in-plan-and-apply/)〈plan 比對得到與比對不到的主控台改動〉。Terraform Cloud 有內建的 drift detection 功能，定期比對 state 與雲端現實。

## 判斷條件與後果

Drift 的修正方向取決於 Console 上那次手動修改的性質。手動修改是失誤時，程式碼仍是正確的版本：`plan` 列得出來的，`apply` 把雲端改回程式碼的版本；`plan` 不列的（例如設定檔把每條規則各寫成一個資源時，在主控台多加的一條規則），`apply` 不會動它，要在主控台改回去，再查一次現況。手動修改是有理由的修正時，`plan` 列得出來的會被 `apply` 覆蓋掉，原本修好的狀況再發生一次；`plan` 不列的會留在雲端上，而 repo 沒有紀錄。兩種都要把那次改動寫回 HCL，讓程式碼跟上雲端。

偵測頻率決定 drift 在被發現之前累積多久。只在 PR 觸發 plan 時，沒有人開 PR 的模組可以一直帶著 drift，直到某次不相關的 apply 把手動設定覆蓋掉；定期排程跑 plan 時，plan 比對得到的 drift 最晚在下一次排程被發現。plan 比對不到的改動（例如在主控台多加、設定檔把每條規則各寫成一個資源的防火牆規則）不會出現在排程的輸出裡，要另外拿雲端的清單比對。

有沒有指定負責處理的人，決定發現之後 drift 會不會減少。沒有負責人時，`plan` 裡的非預期變更持續累積，之後每一次 `plan` 都要有人重新分辨哪些變更是這次 PR 帶來的。

人手動造成的 drift，前提是 Console 上有寫入權限。人類身分只有唯讀權限、寫入只經過有 review 的 CI gate 時，手動修改從源頭就做不到，偵測與修正要處理的 drift 跟著變少。

## 鄰卡

- [State](/devops/infra/knowledge-cards/state/) — 工具靠它認得納管的資源，再拿程式碼跟現況比對出 drift
- [IaC](/devops/infra/knowledge-cards/iac/) — drift 破壞 IaC 的 source of truth 地位
- [State Lock](/devops/ci/knowledge-cards/state-lock/) — 讓同一份 state 一次只被一個 apply 修改，避免併發寫入造成 state 與雲端不一致
- [Configuration Management（組態管理）](/devops/infra/knowledge-cards/configuration-management/) — 主機內部的套件與設定檔跟宣告不一致，由組態管理工具處理
