---
title: "首頁"
description: "Tarragon blog 首頁，整理教學系列、工作筆記、事後檢討與工程方法論"
tags: ["首頁", "教學", "工程筆記"]
---

龍蒿又稱龍艾，具有類似大茴香的香甜芳香，帶有胡椒的辛辣感。
適合用於烹調肉類、魚類、雞肉、蛋類，以及製作醬料、沙拉醬等。
芳香也能用於製作茵蒿醋，增添食物風味，全聯有進。

目前工作上開發flutter，前端後端也都有寫過。

- **blogroll**：我追的部落格
- [開發記錄](/record/)：工作方法論的整理 — 工作模式、流程、設計判斷與 AI 協作
- [工作筆記](/work-log/)：開發遇到的狀況
- [Skills](/skills/)：寫作方法論與其他可重用的方法 skill
- **資訊分享**：撿到的文章或者資訊
- [書單推薦](/books/)：依主題整理值得投資時間的書 — 每本書解什麼問題、什麼階段讀最有效、哪些問題該去其他領域找答案，以及讀不動長篇文字時同一份知識走哪條路
- [TIL 學習筆記](/til/)：工程之外學到的小知識 — 單字字源、概念由來、冷知識
- [macOS](/macos/)：macOS 系統架構、磁碟與程序資源、開發環境設定、捷徑與腳本的自動化
- [其他](/other/)：沒想到分類的東西

## 教學系列

第一次要把服務放上網際網路的讀者，從 [服務上線：部署、主機形態、域名與 HTTPS、十二要素、自架或託管、備份與還原、依階段補上的資安控制](/devops/going-live/) 開始：它依序交代部署是什麼、主機怎麼選、域名與 HTTPS 怎麼接、資料庫自架或託管、備份怎麼做、資安控制在服務的哪個階段補上，每一篇再連到 Backend 與 DevOps 底下談同一件事的深入章節。

- [程式語言：Python、Go、PHP、Flutter、Rust](/programming/)：綁定特定語言或框架的教學系列
  - [Python](/programming/python/)：[入門](/programming/python/basic/)以 Hook 系統為範例；[進階](/programming/python/advanced/)深入內部機制與擴展開發
  - [Go](/programming/go/)：[入門](/programming/go/basic/)理解 Go 語言精神與核心開發能力；[進階](/programming/go/advanced/)深入 Go 並發、WebSocket、runtime 與服務架構
  - [PHP 伺服器執行模型](/programming/php/)：CGI、mod_php、FastCGI、PHP-FPM、OPcache 到常駐 worker，PHP 在伺服器上被執行的方式與各自的成本
  - [Flutter 實戰指南](/programming/flutter/)：Dart 型別設計、狀態與渲染、測試策略與工具鏈，從實際專案 case 抽出判斷標準
  - [Rust](/programming/rust/)：[入門](/programming/rust/basic/)以 Dart 的使用經驗為起點，說明 Cargo 與模組、型別與集合、所有權與生命週期、錯誤處理、測試、執行緒、trait、泛型與閉包，以及條件編譯、`unsafe` 與 serde；[進階](/programming/rust/advanced/)說明資源的歸還、程式與伺服器的關閉、錯誤的略過與重試、與 C 函式交換結構、`async`、HTTP 伺服器的錯誤回應與接收時限，SQLite 的套件選擇、批次寫入與分頁，以及定期工作與過期資料的刪除
- [程式基礎：資料表示、編碼與底層機制](/fundamentals/)：一種機制或一種資料表示怎麼運作的教學系列，範圍以底下各模組收錄的主題為準，各語言系列寫到這類機制時引用這裡的概念
  - [媒體](/fundamentals/media/)：編碼格式與容器格式、播放管線與音訊時鐘、時間誤差的量測，目前收錄音訊
- [軟體設計：設計原則與 DDD 領域驅動設計](/software-design/)：語言無關的設計理論，各語言系列引用這裡的定義
  - [軟體設計原則](/software-design/design-principles/)：語言無關的設計原則與對應的壞味道 — 單一職責以改變的理由定義、發散式變更與散彈式修改，以及幾個相關專案放在同一個 Git repo 或分開各換到什麼，各語言模組的拆檔與類別設計引用這裡的定義
  - [DDD 領域驅動設計指南](/software-design/ddd/)：領域模型的理論與判斷標準層 — entity 判斷標準、不變式強制層次、稽核軌跡，實作限制路由到各語言模組
- [Backend 服務實務指南](/backend/)：整理資料庫（含 [SQL 查詢語言的設計](/backend/01-database/sql/)）、快取、訊息佇列、觀測、部署與可靠性驗證等跨語言後端能力
- [DevOps：服務上線、基礎設施、CI/CD、運行期維運、監控與成本面向](/devops/)：軟體從本機放上網際網路、建置雲端基礎設施、驗證與交付變更，到服務在 production 持續運作與監控的教學系列，以及逐面向檢查一項技術的成本與降低手段的思考框架
  - [服務上線：部署、主機形態、域名與 HTTPS、十二要素、自架或託管、備份與還原、依階段補上的資安控制](/devops/going-live/)：第一次把服務放上網際網路時要做的決定，不綁特定業者
  - [Infra 建置：IaC、身分與存取、網路、環境分離、核心服務、可觀測性、PR 流程與治理](/devops/infra/)：用 IaC 從零建置雲端基礎設施，或接手、升級別人建的環境
  - [CI/CD：驗證與發布 gate、artifact、失敗到修復的流程，以及各部署場域的差異](/devops/ci/)：讓每一次變更經過驗證再交付，含前端、後端、App、容器、Serverless 等部署場域
  - [運行期維運：負載平衡、擴展、流量管控、探活、容量、高可用、突發流量、成本與單台主機維護](/devops/operations/)：服務上線之後在 production 持續運作所需的工程
  - [非伺服器端程式的監控：行為蒐集、錯誤回報、效能指標、SDK 與 Collector 設計、商業方案](/devops/monitoring/)：行動 App、網頁、本機腳本與本機服務在使用者端發生了什麼；伺服器端的可觀測性在 Backend
  - [技術的成本面向：知識、重複與遺忘、可見性、等待、資源、財務與協作成本的降低手段](/devops/cost-dimensions/)：導入或維運任何一項技術時，逐面向檢查成本由誰承擔、在哪個時點出現，以及 AI、腳本、圖形介面、程式結構與流程、計費方式各自降低哪些面向
- [本地 LLM 寫 code 實務指南](/llm/)：在 Apple Silicon Mac 上跑本地 LLM、整合 VS Code 寫 code 的最短可行路徑
- [商業概念與策略分析](/business/)：整理商業模式、單位經濟、競爭護城河等術語卡片，並用 WRAP 框架拆解具體市場案例
- [Testing 測試策略](/testing/)：三層測試分層、mock 遮蔽機制、protocol integration test、客戶端可觀測性、agent 產出程式碼的判斷標準來源與品質閘門，從終端機 app 的實機測試教訓出發
- [UX Design 畫面設計](/ux-design/)：畫面狀態矩陣、gate fallback、輸入機制、錯誤回復、導航模式，mobile app 的 UX 設計判斷
- [Linux 完整指南](/linux/)：從零安裝 Linux、出問題怎麼除錯、各情境的工具選擇（CLI / 圖形桌面 / 遠端），以及用 dotfile 管理整個工作環境 — 安裝、除錯、工具選單與 dotfile 管理四大子分類
- [免伺服器自動化實務指南](/automation/)：不租主機、用免費雲端服務給靜態站補上動態能力 — 以「幫 GitHub Pages blog 做流量統計」為貫穿案例，教 Google Apps Script + Sheets 的膠水層、beacon、Sheets 當資料庫、排程彙總與配額安全
- [神經多樣性](/neurodiversity/)：為神經多樣性讀者（ADHD、自閉、需求迴避）設計 AI 與文件輸出 — 拆解三個真實 skill 各自解什麼問題、抽出共用的輸出設計方法論，再整合成單一可組合的 skill

---
