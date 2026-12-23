---
title: "Merge Queue（合併佇列）"
date: 2026-12-07
description: "多個 pull request 同時等著合併、每合進一個其餘的就要更新分支重跑 CI，或要判斷合併佇列能降低哪一種重跑、多付哪些 CI 執行時，查合併佇列怎麼把 PR 疊在最新的 main 上驗證"
tags: ["CI", "merge-queue", "branch-protection", "knowledge-card"]
weight: 28
---

合併佇列（merge queue）是由代管平台依序合併 pull request 的機制：PR 加進佇列之後，系統把它疊在最新的 main 與排在它前面的 PR 上，建一個暫存分支跑 [Required Checks](/devops/ci/knowledge-cards/required-checks/)，通過才真正合進 main。GitHub 內建的 merge queue 照先進先出的順序處理，暫存分支以 `gh-readonly-queue/<base branch>` 開頭；用 GitHub Actions 回報必要檢查的 workflow 要另外在 `merge_group` 事件上觸發，否則 PR 進佇列之後必要檢查不會執行，合併因此失敗（[Managing a merge queue](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)）。

## 跟其他概念的關係

合併佇列是 [Branch Protection](/devops/ci/knowledge-cards/branch-protection/) 底下的一條規則，它取代的是「要求分支在合併前跟上 main」由作者手動完成的那一段：沒有佇列時，作者自己更新分支、等 CI、再合併；有佇列時，這一串由系統依序執行。它降低的是 [Rerun](/devops/ci/knowledge-cards/rerun/) 卡談到的另一種重跑，也就是 PR 因為 main 前進而在新的 commit 上再跑一次 pipeline；同一個 commit、同一段流程的重新執行不在它的作用範圍。合併佇列指的是代管平台合併 PR 的順序；[Queue](/backend/knowledge-cards/queue/) 指服務之間傳遞訊息的佇列，兩者只共用「排隊」這個字面。

## 可觀察訊號與例子

十個 PR 都已經通過 CI、等著合併，而 repo 要求分支跟上 main 時，每合進一個，其餘九個就落後 main，下一個要更新分支、再跑一次 CI；每次 CI 跑十二分鐘時（示意值），第十個 PR 至少要等九次依序的重跑。改用合併佇列之後，第二個 PR 的暫存分支已經包含第一個 PR 的改動，兩個暫存分支的 CI 可以同時跑，作者不必反覆手動更新分支。另一個訊號是兩個 PR 各自通過測試、合併後 main 卻壞了：一個改了函式的參數，另一個新增一處用舊參數的呼叫，兩者沒有文字衝突。合併佇列測的是疊在一起之後的結果，這一類錯誤在合進 main 之前就被測到。

## 判斷條件與後果

同時等著合併的 PR 數與 CI 的時長，是判斷合併佇列划不划算的條件。PR 少、合併很少撞在一起時，分支落後 main 的重跑本來就少，佇列帶進的成本佔多數：每個 PR 在合併前都要在暫存分支上多跑一次必要檢查，CI 的執行次數與費用跟著增加；佇列裡有一個 PR 失敗或跟 main 有文字衝突時，它被移出佇列，排在後面的 PR 的暫存分支要拿掉它的改動重建，已經跑到一半的 CI 重來一次。同時開很多 PR（多人或多個 AI coding agent 並行）時，依序手動更新分支造成的等待隨 PR 數累積，佇列省下的等待大於多跑的 CI。文字衝突在佇列裡一樣會讓 PR 失敗、作者一樣要 rebase，所以衝突多的 repo 要另外靠拆開共用的檔案降低衝突。重跑的各種成因、合併佇列與其他手段的分工，在 [CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈協作成本：重跑的成因與各自的降低手段〉。

GitHub 內建的合併佇列只開放給組織帳號（organization）擁有的公開 repo，以及使用 GitHub Enterprise Cloud 的組織的私有 repo（[Managing a merge queue](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)），個人帳號擁有的 repo 開不了。這類 repo，以及不經 PR、直接推送主分支的 repo，連續推送時重疊的 CI 執行改用 GitHub Actions 的 `concurrency` 取消或排隊，寫在 [連續推送時重疊的 CI 執行：GitHub Actions concurrency 的取消與排隊、測試與部署各自適合的設定，以及較舊的 commit 較晚部署完成](/devops/ci/overlapping-runs-concurrency/)。
