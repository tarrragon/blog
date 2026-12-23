---
title: "Infra 建置：IaC、身分與存取、網路、環境分離、核心服務、可觀測性、PR 流程與治理"
breadcrumb: "Infra"
date: 2026-06-26
description: "要用 IaC 從零建置雲端基礎設施、接手或升級別人建的環境，或規劃身分與存取憑證、網路分層、環境分離、核心服務、infra 的 PR 流程與治理，以及在組織裡推動這些做法時讀"
weight: 2
tags: ["infra"]
aliases: ["/infra/"]
---

基礎設施是服務跑起來之前就必須存在的地基：運算、網路、身分、儲存與可觀測性這些資源怎麼被建立、被管理、被演進。這套指南教兩件事 — infra 是什麼，以及怎麼從零把它一階一階做起來。

大部分公司不可能 day 1 就完整建置一整套成熟 infra，硬要一次做完反而變成另一種過度投資、一樣推不動。所以這套教材的章節核心是一條成熟度階梯：先立最小可行的地基與鐵律，再依序往上長身分、網路、環境分離、核心服務與治理能力。每一階都能獨立交付價值、也都是下一階的前提。

infra 的責任、風險、成本與決策是理解它的必要框架，這套教材刻意保持 vendor 中立。範例多以 AWS 與 Terraform / OpenTofu 說明（AWS 是各模組的參考實作，同一個概念在 Google Cloud、Oracle Cloud 上的設定與實測紀錄放在 [雲端業者的帳號申請與主機維運](/devops/infra/cloud-providers/) 的業者子資料夾），但每個模組講的是能力本身（身分怎麼設計、網路怎麼分層、變更怎麼走 review），讀者換到 GCP、Azure 或其他 IaC 工具時，判斷標準仍然適用。

## 和其他系列的關係

| 系列                                | 聚焦                                         | 和 Infra 的交集                                                    |
| ----------------------------------- | -------------------------------------------- | ------------------------------------------------------------------ |
| [服務上線地基](/devops/going-live/) | 第一次把服務上線的 vendor 中立入門           | 這套 IaC 治理預設你已懂上線地基；沒部署過先走 going-live 再回來    |
| [Backend](/backend/)                | 服務內部設計（資料庫、快取、佇列、可觀測）   | Backend 的部署平台與 secret / TLS 能力跑在 Infra 的地基上          |
| [DevOps 全景](/devops/)             | 交付生命週期三階段導覽（地基 → 管線 → 維運） | Infra 是這條生命週期的地基階段、這頁給全景與跨階段路由             |
| [運行期維運](/devops/operations/)   | 運行期維運（負載、擴展、容量、成本）         | Infra 把地基鋪好，維運管這些地基上的服務怎麼活下來                 |
| [CI/CD](/devops/ci/)                | 驗證、建置、發布 gate                        | Infra 變更走 PR 流程時，用的是 CI/CD 管線                          |
| [Monitoring](/devops/monitoring/)   | 客戶端監控體系（SDK、Collector）             | Infra 的 log / metric / alarm 是 observability 的底層              |
| [Dotfile](/linux/dotfile/)          | 個人工作環境配置管理                         | Infra 是組織的環境 as code，Dotfile 是個人的環境 as code，思想平行 |

Backend 教「服務怎麼設計」、維運教「設計好的服務怎麼營運」，Infra 教「這些服務跑在什麼樣的地基上、這套地基怎麼從零長出來」。模組九同時處理 infra 的組織面 — 怎麼向非技術決策者說明地基的價值、怎麼在信任不足的環境裡推動採用。

## 教學模組

模組編號標示成熟度階梯的位置，不是閱讀順序。模組負一是還沒站上 IaC 第一階的真實起點（全手動環境）；模組零是貫穿全系列的共用心智模型、不佔階梯刻度；模組一以後才是一階一階往上的建置順序。「接手維運」、「環境升級」與「雲端業者的帳號申請與主機維運」是橫切模組，跟成熟度階梯平行——接手、升級與在某一家開帳號建主機可能發生在任何階段。

| 模組                                                                 | 主題                                                                                  | 回答什麼問題                                 |
| -------------------------------------------------------------------- | ------------------------------------------------------------------------------------- | -------------------------------------------- |
| [雲端業者的帳號申請與主機維運](/devops/infra/cloud-providers/)       | 建立主機各欄位的意義、主控台各管理領域、各家的帳號結構、免費額度規則與實測建置紀錄    | 在某一家開帳號、建第一台主機時會遇到哪些設定 |
| [接手維運](/devops/infra/takeover/)                                  | 別人建的環境怎麼盤點、接管、逐步正規化                                                | 接手前人的專案，怎麼在不搞壞的前提下接管     |
| [環境與系統升級](/devops/infra/upgrade/)                             | runtime / 平台 / 資料庫 / OS 的帶電施工遷移                                           | 系統在服務中怎麼升級而不中斷                 |
| [斷網環境的 infra](/devops/infra/air-gapped/)                        | 離線套件、provider mirror、private registry、self-hosted 監控                         | 沒有網路時 IaC 和維運怎麼做                  |
| [模組負一：還沒有 infra 的環境](/devops/infra/before-infra/)         | 手動環境的底線、降低未來納管成本、導入訊號                                            | 還沒有 IaC 時怎麼盡量把事情做對              |
| [模組零：infra 是什麼](/devops/infra/00-infra-mindset/)              | 責任邊界、成熟度階梯、day 1 鐵律                                                      | 為什麼地基要先做、不先做的代價是什麼         |
| [模組一：最小可行 IaC](/devops/infra/01-minimal-iac/)                | 工具選型、remote state、Console 唯讀鐵律                                              | 第一行 IaC 該從哪裡開始                      |
| [模組二：身分與存取憑證地基](/devops/infra/02-identity-credentials/) | IAM role / policy、OIDC 取代長期 key                                                  | 誰能動什麼、存取憑證怎麼不外洩               |
| [模組三：網路地基](/devops/infra/03-network-foundation/)             | VPC、subnet 切分、route / NAT、security group、管理通道                               | 服務之間的網路邊界怎麼劃、管理員怎麼登入主機 |
| [模組四：環境分離與模組化](/devops/infra/04-environment-separation/) | dev / staging / prod、目錄結構、可重用 module                                         | 怎麼讓 dev 跟 prod 不互相污染又共用一套 code |
| [模組五：核心服務上 IaC](/devops/infra/05-core-services/)            | 資料庫、運算、儲存、load balancer                                                     | 地基鋪好後核心服務怎麼接上去                 |
| [模組六：可觀測性與 log](/devops/infra/06-observability-logging/)    | log group、metric、alarm 同生命週期管理                                               | 出事時怎麼追得到、查得到                     |
| [模組七：infra 走 PR 流程](/devops/infra/07-infra-as-pr/)            | plan / apply review、tflint / checkov 護欄、主控台與 IaC 的分工、手動修改的查法與寫回 | infra 變更怎麼像 code 一樣可審查可回溯       |
| [模組八：治理好習慣](/devops/infra/08-governance-habits/)            | tagging、secrets、成本可見性、最小可行節奏                                            | 規模長大後怎麼不失控                         |
| [模組九：怎麼把 infra 推動起來](/devops/infra/09-driving-adoption/)  | 技術正確 ≠ 推得動、期望值對齊、知識共享                                               | 為什麼 infra 常推不動、怎麼推得動            |

## 後續候選

還沒決定要不要建的知識卡，用法散在三篇以上而站上沒有對應的卡：

- 完整宣告與部分宣告的資源（英文文件用 authoritative、exclusive）：宣告的是「全部」還是「其中幾條」，決定多出來的項目會被刪掉，還是留著而 plan 不列；涵蓋 AWS 的內嵌規則與名稱以 `_exclusive` 結尾的資源、GCP 的 `google_project_iam_policy`。中文名稱還沒有定案。
- 沒有納管的資源（unmanaged resource）：跟 State、State 裡有而雲端沒有的資源、刻意不納管的資源之間的分界。
- 用 `import` 把既有資源納入 State：指令與區塊兩種寫法、只寫 State 不改雲端、匯入後零變更不涵蓋的範圍。

## 學習路線

| 路線         | 適合讀者                          | 建議順序                                                                                                                                                                                             |
| ------------ | --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 被指派 infra | 其他領域工程師、拿到公司雲端帳號  | [拿到雲端帳號的第一天](/devops/infra/00-infra-mindset/first-day-with-cloud-account/) → 依帳號狀態：空帳號走「從零建置」、有東西走「接手前人專案」                                                    |
| 入門認識     | 從沒碰過 infra 的個人開發者       | [個人專案到團隊服務](/devops/infra/00-infra-mindset/personal-project-to-infra/) → [一台機器到三個環境](/devops/infra/00-infra-mindset/one-machine-to-environments/) → 模組零                         |
| 從零建置     | 新專案 day 1、想一開始就鋪對地基  | 模組零 → 模組一 → 模組二（含[跨帳號策略](/devops/infra/02-identity-credentials/multi-account-strategy/)）→ 模組三 → 模組四 → 模組五                                                                  |
| 還沒有 IaC   | 全手動環境、暫時沒資源導入        | 模組負一 → 模組零                                                                                                                                                                                    |
| 救火後納管   | 已經有一堆手動資源、想收進 IaC    | 模組負一 → 模組一 → 模組二 → 模組四 → 模組七                                                                                                                                                         |
| 治理與成本   | infra 跑得起來但開始失控          | 模組八（含[職務交接設計](/devops/infra/08-governance-habits/handover-design/)）→ 模組六 → 模組七                                                                                                     |
| 說服決策者   | 要向非技術人解釋的工程師          | [給非工程人員的 infra 說明](/devops/infra/09-driving-adoption/infra-explained-for-non-engineers/) → [infra 投資的商業論證](/devops/infra/09-driving-adoption/infra-business-justification/) → 模組九 |
| 接手前人專案 | 繼承了別人建的環境、要接管維運    | [接手維運](/devops/infra/takeover/)（依環境類型選篇）→ 模組負一 → 模組一 → 模組七（已有半套 IaC 時）                                                                                                 |
| 環境升級     | 需要升級 runtime / 平台 / DB / OS | [升級框架](/devops/infra/upgrade/upgrade-framework/) → 依升級類型選篇 → 模組五（stateful 保護）                                                                                                      |
| 斷網環境     | 實體隔離或無法連網的環境          | [斷網通用原則](/devops/infra/air-gapped/air-gapped-principles/) → 依面向選篇（IaC / 容器 / 監控）                                                                                                    |
| 推不動的困局 | 技術做了一半、上層不買單          | 模組九 → 模組零                                                                                                                                                                                      |
