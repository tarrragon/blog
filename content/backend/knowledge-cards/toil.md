---
title: "Toil"
tags: ["Toil", "重複手動工作"]
date: 2026-05-02
description: "說明重複、手動、無永久價值的工作如何成為工程治理對象"
weight: 316
---

Toil 的核心概念是「重複、手動、無永久價值、可自動化的工作」。它通常和 [on-call](/backend/knowledge-cards/on-call/) 壓力、[alert fatigue](/backend/knowledge-cards/alert-fatigue/) 與 [runbook](/backend/knowledge-cards/runbook/) 綁在一起。

## 跟其他概念的關係

Toil 位在 [alert-fatigue](/backend/knowledge-cards/alert-fatigue/)、[runbook](/backend/knowledge-cards/runbook/) 與 [post-incident-review](/backend/knowledge-cards/post-incident-review/) 之間。它把反覆出現的手動修復工作，轉成能被自動化或系統性消除的治理對象。

## 可觀察訊號與例子

系統需要 toil 治理的訊號是值班時間被重複修復工作吃掉，且每次事故後都只是多一個手動步驟。常見例子包括固定重啟、手動 replay、人工清 queue、或每週都要補同一份報表。

## 判斷條件與後果

重複的頻率與自動化的成本，是判斷一項 toil 是否值得先處理的依據：固定重啟、每週補同一份報表這類高頻工作，自動化之後省下的值班時間逐週累積。一項 toil 沒有 owner 時，它留在清單上，每次事故後只多一個手動步驟；沒有替代路徑（自動化、修掉根因或直接取消這項工作）時，它沒有方式離開清單；沒有移除條件時，無法判斷它何時算處理完。這四項齊備時，沒有長期價值的重複成本才會逐項減少。

很少出現的手動步驟不算 toil，判斷它是否值得自動化時，除了頻率還要算遺忘的成本：隔很久才做一次，執行的人每次都要從頭查回步驟，而還原這類步驟是在出事、時間最少的時候做。步驟查得回來、做錯了能重做時，自動化的成本可能高過省下的時間，留著手動做比較省，所以消滅所有手工流程既不必要也不現實。步驟多、在出事時才做，或做錯的後果追不回來時，頻率低仍然值得寫成腳本，因為腳本同時是步驟的紀錄；代價是不常執行的腳本失效了也沒有人發現，要靠定期演練確認它還能用。這種成本在成本面向裡稱為重複與遺忘成本，腳本降低它的機制與帶進的維護成本，寫在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈腳本：降低重複與遺忘成本〉。
