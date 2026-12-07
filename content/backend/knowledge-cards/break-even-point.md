---
title: "Break-even Point（損益兩平點）"
date: 2026-12-07
description: "在按時間計費與按用量計費、自架與託管、provisioned 與 serverless 之間選一種，要算用量或使用率到多少時兩邊的總成本相等時，查損益兩平點怎麼從固定成本與隨用量的成本推出來"
weight: 517
tags: ["cost", "Break-even Point", "capacity", "FinOps"]
---

損益兩平點（break-even point）是兩種計費或兩種配置的總成本相等時的用量或使用率：一邊的成本大部分固定（按時間計費的主機、自架的硬體與維運人力、provisioned 的資料庫容量），不隨用量變；另一邊的成本隨用量增加（按分鐘或按請求計費、[Serverless](/backend/knowledge-cards/serverless/) 的執行時間）。用量低於損益兩平點時，隨用量計費的一邊比較便宜，因為固定成本的那一邊付了費的時數裡有閒置的時數；高於它時，固定成本的那一邊比較便宜。它跟 [Cost Per Request](/backend/knowledge-cards/cost-per-request/) 一起用：從 cost per request 讀得到目前每單位用量的成本，從損益兩平點讀得到換成另一種計費之前，用量要變到多少。

## 跟其他概念的關係

損益兩平點的位置由兩邊的單價決定。CI runner 是一個算得出公式的例子：按時間計費的常駐 runner 月費是每小時價格乘上整個月的時數；按用量計費的月費是同等規格每實際執行一小時的價格乘上整個月的時數再乘上使用率。兩者相等時，使用率等於按時間計費每小時的價格除以按用量計費每實際執行一小時的價格，這個比值就是損益兩平的使用率（推導與它在 CI 上的用法在 [CI pipeline 的成本面向](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈財務成本：按時間計費、按用量計費與共用既有叢集〉）。[Autoscaling](/backend/knowledge-cards/autoscaling/) 讓固定成本的那一邊也能隨負載增減機器數，兩條線因此不再是一條水平線與一條斜線，交叉點要用擴縮之後的機器時數重算。

## 可觀察訊號與例子

損益兩平點出現在每一個固定成本與隨用量成本並存的選擇上。[自架 vs 雲端的成本交叉點](/devops/operations/08-cost-management/self-hosted-vs-cloud/) 比較自架與商業方案在多大的使用者規模交叉；[CockroachDB Cloud Serverless 適用判斷：按用量 vs dedicated 的取捨與 RU 計費結構](/backend/01-database/vendors/cockroachdb/cloud-serverless/) 比較 serverless 的浮動成本與 dedicated 的固定容量成本；[Aurora Serverless v2 適用判斷：ACU 自動擴縮、混合 cluster 與何時不該用](/backend/01-database/vendors/aurora/serverless-v2-scaling/) 說明穩定高負載時 serverless 比 provisioned 貴；[ECS Fargate 成本分析與改善](/devops/infra/05-core-services/ecs-fargate-cost-optimization/) 的〈Fargate vs EC2 launch type 的成本比較〉以 task 數與流量波動比較兩種 launch type。要回頭算損益兩平點的訊號是用量形狀變了：只在上班時間有工作的服務改成全天有流量，或全天有流量的服務流量掉到只剩尖峰。

## 判斷條件與後果

目前的用量或使用率落在損益兩平點的哪一側，以及用量會不會跨過它，是選計費方式的條件。用量穩定落在低於損益兩平點的一側時，隨用量計費比較便宜，代價是每次重新啟動與準備的時間，以及帳單隨用量上升的不可預測性；穩定落在高於它的一側時，固定成本的一邊比較便宜，代價是閒置時照付與尖峰時容量不夠。用量在損益兩平點附近波動時，兩邊的總成本差距小，選擇改由計費以外的成本決定（維運工時、冷啟動、執行環境的限制）。算損益兩平點時只比較帳單，自架那一邊的維運人力就沒算進去，算出來的點會偏向自架；把人力用工程師的時薪換成金額加進固定成本之後，損益兩平點往用量高的一側移。
