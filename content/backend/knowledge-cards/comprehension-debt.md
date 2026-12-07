---
title: "Comprehension Debt（理解債）"
date: 2026-12-07
description: "用 AI 產出的設定或程式跑起服務、自己沒讀懂它，或要評估讓 coding agent 大量產出程式之後團隊還剩多少排查能力時，查理解債怎麼累積、在哪個時點付回來"
weight: 516
tags: ["AI", "Comprehension Debt", "maintenance", "incident"]
---

理解債（comprehension debt）是系統裡存在的程式與設定，跟負責它的人實際理解的部分之間的差距。工程師在不理解的情況下讓一份 AI 產出的設定或程式跑起來，平常運作時看不出差別；它出錯時，理解它的成本延到出事的時候，以排查時間的形式付回來，而那時服務停著，排查的人手上沒有 [Runbook](/backend/knowledge-cards/runbook/) 寫得出的步驟，因為寫 runbook 的前提正是理解。英文討論用 comprehension debt 稱呼程式產出得比團隊理解得快的情形（[Comprehension Debt in GenAI-Assisted Software Engineering Projects](https://arxiv.org/html/2604.13277)）；也有人寫成 cognitive debt，這個詞另外指個人長期依賴 AI 之後自己思考與記憶的投入下降，範圍比理解債大。

## 跟其他概念的關係

理解債與技術債的差別在債記在哪裡：技術債記在程式碼上（重複的邏輯、過時的相依套件），讀程式碼的人看得到；理解債記在人與團隊對系統的理解上，程式碼本身可以寫得很乾淨，而團隊裡沒有人說得出它為什麼這樣寫。它付回來的形式是 [MTTR](/backend/knowledge-cards/mttr/) 變長：排查的人要在出事當下補學導入時跳過的概念，排查時間裡多出的那一段就是當初沒付的理解成本。它跟 [Toil](/backend/knowledge-cards/toil/) 也不同：Toil 是頻繁重做的手動工作，每次都在付；理解債平常不付，集中在出事那一次付。

## 可觀察訊號與例子

用 kubeadm 在一台主機上建 Kubernetes 叢集，AI 產出的指令與 manifest 一個下午就讓服務跑起來，導入的人不知道叢集裡有哪幾組憑證。kubeadm 簽發的 client 憑證效期一年，只在升級 control plane 時自動續期（[Certificate Management with kubeadm](https://kubernetes.io/docs/tasks/administer-cluster/kubeadm/kubeadm-certs/)）；一年沒有升級，憑證過期之後 `kubectl` 連不上 API server。這一年裡日常運行沒有一步碰到憑證，所以過期之前沒有訊號，止血要先查清楚憑證怎麼續期，這正是導入時沒付的那一段理解。其他訊號：設定檔裡有負責的人說不出作用的欄位；出事時排查的人說不出是哪個元件出錯，第一步只能把錯誤訊息貼給 AI；code review 只看測試有沒有通過，沒有人讀過產出的程式。

## 判斷條件與後果

一份 AI 產出的設定或程式，負責它的人是否讀懂了它、它出錯時的代價有多高，是判斷理解債要不要先付的條件。讀懂了的設定，出事時排查的人知道先查哪個元件，理解債接近零；沒讀懂、而它管的是資料、憑證、網路或權限這類出錯時服務整個停下的元件時，延後的理解成本在出事時以最高的單位成本付回來，因為服務停著、時間最少；沒讀懂、而它是出錯只影響單次執行、可以整份重產生的一次性腳本時，延後付的代價小。AI 能縮短寫出設定的時間，但讀懂產出這一段仍要由人做，所以理解債在導入時付的形式是讀懂產出、寫下它依賴的、會過期或會改變的設定與狀態（憑證效期、預設值、版本）。理解債在成本面向裡屬於知識成本被延後的情形，各時點的對照在 [技術的成本面向與降低手段](/devops/cost-dimensions/cost-dimensions-framework/) 的〈AI：降低「知道要寫什麼」的知識成本〉與〈時點：同一個面向在選型、導入、日常運行與出事時的樣子〉。
