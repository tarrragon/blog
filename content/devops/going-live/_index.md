---
title: "服務上線：部署、主機形態、域名與 HTTPS、十二要素、自架或託管、備份與還原、依階段補上的資安控制"
breadcrumb: "服務上線"
date: 2026-07-06
description: "第一次把在本機執行的服務放上網際網路，要決定部署方式、主機形態、域名與 HTTPS、照十二要素分離設定與程式碼、資料庫自架或託管、備份還原怎麼做，以及開發初期延後的資安控制在服務的哪個階段補上時讀"
weight: 1
tags: ["going-live", "deployment", "foundations"]
aliases: ["/going-live/"]
---

這一層補的是「我會寫 code、也在 localhost 跑起來過，但從沒把服務真的放上網際網路」跟「服務在雲上穩定服務真實使用者」之間那段落差。這段落差裡有一批東西，每個從業者都當常識——服務跑在哪、域名怎麼指過去、HTTPS 哪來的、DB 要不要自己顧、備份能不能還原——但正因為是常識，很少被寫成教學，反而成了第一次上線最容易卡住的地方。

其他系列（[Infra](/devops/infra/)、[運行期維運](/devops/operations/)、[Backend 服務選型](/backend/00-service-selection/)）把這些主題都講得很深，但都預設你已經懂這層地基、直接從進階講起。這一層刻意站在更低的高度、vendor 中立，把地基串成一條線，每一站在講清楚概念後往上路由到對應的深度內容——它是各獨立系列共同的 on-ramp，不取代它們，只把「第一次上線」該懂的順序理出來。

## 這一層的路徑

順序反映「第一次上線」實際會遇到的問題：

| 站  | 文章                                                                      | 回答什麼問題                                         |
| --- | ------------------------------------------------------------------------- | ---------------------------------------------------- |
| 1   | [部署到底是什麼](/devops/going-live/what-is-deploy/)                      | 「上線」這個動作實際在做什麼、跟本機跑起來差在哪     |
| 2   | [主機形態光譜](/devops/going-live/hosting-spectrum/)                      | 我的 code 到底跑在哪：VPS / PaaS / serverless 怎麼選 |
| 3   | [域名與 HTTPS 怎麼接上](/devops/going-live/domain-and-https/)             | 買的域名怎麼指到伺服器、HTTPS 憑證哪來的             |
| 4   | [十二要素基線](/devops/going-live/twelve-factor-baseline/)                | 一個服務要好部署、好搬家，該遵守哪些基本紀律         |
| 5   | [自架還是託管：以資料庫為例](/devops/going-live/self-host-vs-managed-db/) | VPS 上自己跑 DB 跟租 RDS，成本差在哪、差價在買什麼   |
| 6   | [備份與還原的地基](/devops/going-live/backup-restore-basics/)             | 為什麼「沒測過還原的備份等於沒有備份」               |
| 7   | [依服務階段延後的資安控制](/devops/going-live/security-by-service-stage/) | 開發初期延後的資安控制，各階段補什麼、怎麼察覺       |

## 已經有深度專篇的地基（這裡不重寫、直接連過去）

有些地基概念已經有紮實的專篇，只是站在進階高度。走完上面的路徑後，這些是往上的下一步：

- **dev / staging / prod 多環境**：[Infra 環境分離](/devops/infra/04-environment-separation/)、[一台機器到多環境](/devops/infra/00-infra-mindset/one-machine-to-environments/)
- **stateless 設計**：[運行期維運 無狀態設計](/devops/operations/02-horizontal-scaling/stateless-design/)
- **負載平衡 / 反向代理**：[運行期維運 反向代理職責](/devops/operations/01-load-balancing/reverse-proxy-responsibilities/)
- **secret 管理**：[Backend secret 治理](/backend/07-security-data-protection/secrets-and-machine-credential-governance/)
- **自架 vs 託管的成本曲線（進階）**：[運行期維運 自架 vs 雲端成本交叉點](/devops/operations/08-cost-management/self-hosted-vs-cloud/)

## Backlog

| 項目                                                                                                                                                                                                                                                                                               | 類型   | 前置條件                                  | 規模       |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ | ----------------------------------------- | ---------- |
| `backup-restore-basics.md` 結尾兩段幾乎相同的「備份是自己顧任何有狀態元件的底線」合成一段，並把它跟〈下一步〉那一段的分工理清（兩段都在新增資安控制那一句的前後，連讀時重複更明顯）                                                                                                                | 主章   | 無                                        | 小         |
| 知識卡 Multi-Factor Authentication、Certificate Transparency、Account Takeover：〈依服務階段延後的資安控制〉在第一次出現處行內說明，三個詞全站沒有卡；建卡之後那一篇改成連卡                                                                                                                       | 知識卡 | 卡片放 `content/backend/knowledge-cards/` | 3 張（小） |
| 〈依服務階段延後的資安控制〉依可達範圍、資料的所有者與持有權限的人與系統分階段，[6.5 跨進 production 的 routing 中樞](/llm/06-security/routing-to-production-security/) 依人數、SLA 與收費分成個人、團隊、production：兩套切法並排比對，判斷是同一個對象的兩種分解（要互連並寫出對照）還是不同對象 | 跨模組 | 無                                        | 小         |

## 跨分類引用

這一層是各深度系列的共同 on-ramp，往上接四個方向：

- → [Backend 模組零：服務選型](/backend/00-service-selection/)：這一層講「上線要懂什麼」，模組零講「自建還是託管、什麼狀態放哪」的選型理論
- → [Infra 建置：IaC、身分與存取、網路、環境分離、核心服務、可觀測性、PR 流程與治理](/devops/infra/)：從「一台 VPS 手動上線」往上長成「用 IaC 管一整套雲端地基」
- → [運行期維運](/devops/operations/)：服務上線後怎麼扛負載、擴展、控成本
- → [Dotfile 模組十：Prod Parity](/linux/dotfile/10-prod-parity/)：本機開發環境怎麼對齊線上的 runtime
