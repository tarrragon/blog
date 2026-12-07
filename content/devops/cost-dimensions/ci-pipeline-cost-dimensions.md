---
title: "CI pipeline 的成本面向：排隊、job 的準備時間、計費方式與 merge conflict 重跑各自的降低手段"
slug: "ci-pipeline-cost-dimensions"
date: 2026-12-07
description: "把成本面向的框架套在 CI pipeline 上：等待成本裡的排隊與 job 準備時間、固定機器與按用量計費的財務成本、merge conflict 造成重跑的協作成本，以及 PR 少、PR 多與建置量極大三種情境下各自划算的 runner 配置"
weight: 2
tags: ["devops", "cost", "ci", "github-actions", "merge-queue", "runner"]
---

這篇把 [技術的成本面向與降低手段：面向、手段與時點的檢查框架，以及降不下來的故障面與責任](/devops/cost-dimensions/cost-dimensions-framework/) 的框架套在 CI pipeline 上，逐面向檢查一條每個 pull request 都要跑的 pipeline 成本落在哪裡。內容依序是：CI pipeline 的成本涉及哪幾個面向；等待成本裡的排隊與 job 準備時間，以及平行開 ephemeral runner、換大機器、在自架機器上預熱環境各自怎麼降低它；財務成本裡固定的 runner 機器、Kubernetes 上的 Actions Runner Controller 與 serverless 函式各自的計費結構；協作成本裡 merge conflict 造成的重跑，以及打散 hot code、merge queue 與結構化 merge 工具；最後依 PR 量與建置量分成 PR 少、PR 多與建置量極大的情境，寫出每一種情境的主要成本與划算的配置，並整理從 pipeline 的量測值判斷成本落在哪個面向的依據。

runner 與 merge queue 的設定步驟、各家 CI 產品的價格比較不在本篇；flaky test 造成的重跑在 [Flaky test 治理](/devops/ci/flaky-test-governance/)，required checks 與 workflow 的分工在 [CI gate 與 workflow 邊界](/devops/ci/ci-gate-workflow-boundary/)。

## CI pipeline 的成本涉及哪幾個面向

CI pipeline 是每一次變更都要經過的驗證流程：每開一個 pull request 或推一次 commit，runner 就準備環境、安裝相依套件、建置、跑測試。它的成本同時落在好幾個面向：

- **等待成本**：開 PR 的人等 pipeline 跑完才知道能不能合併，等待由排隊時間、準備時間與執行時間組成。
- **財務成本**：runner 機器的費用，由機器的計費方式決定它是固定的還是隨用量變化的。
- **協作成本**：多個 PR 同時進行時，合併順序造成的衝突與重跑。
- **知識、資源與故障面**：自架 runner 時，runner 的環境、擴縮機制與硬體由團隊自己維護。

同一個「CI 太慢」的現象可能落在其中任何一個面向，而每個面向有效的手段不同：等待成本來自排隊時，加機器有效；來自每個 job 的準備時間時，加機器會把準備時間乘上機器數；來自衝突造成的重跑時，機器再多也會重跑。

## 等待成本：排隊與 job 的準備時間

等待成本由排隊時間、準備時間與執行時間組成。排隊時間是 job 等到有空的 runner 之前的時間；準備時間是 runner 拿到 job 之後、開始跑測試之前的時間（啟動機器、下載映像檔、安裝相依套件、還原快取）；執行時間是建置與測試本身。三段的降低手段各不相同。

### 排隊：固定機器數與同時進行的 PR 數

排隊來自同時進行的 PR 數超過 runner 的數量。固定三台 runner 時，第三十個同時開的 PR 要等前面的 job 輪流跑完；每個 job 跑十二分鐘時，最後一個 PR 的作者要等兩小時左右才拿到結果（這裡的分鐘數是示意用的假設值，各 pipeline 的實際值依建置內容而定）。這段等待在 PR 少的時候幾乎不存在，在多人或多個 agent 同時開 PR 時成為主要的等待成本。

按分鐘計費的 ephemeral runner（每個 job 開一台、跑完就銷毀的 runner）把排隊時間降到接近零，而且在 PR 之間平行時不增加機器時數：三十個 PR 各跑十二分鐘，不論是一台機器依序跑、還是三十台同時跑，總機器時數都是三百六十分鐘，帳單相近，差別是最後一個 PR 等十二分鐘還是等六小時。這是平行開機器「越快關越省」的機制：費用依機器時數計算，平行只改變等待，不改變時數。

平行在 PR 之間成立的前提是每個 PR 原本就各自是一個 job。把同一個 PR 的測試拆成好幾個 job 平行跑（sharding）時，每多一個 job 就多付一次準備時間，GitHub 也把每個 job 的使用時間各自進位到整分鐘（[Actions runner pricing](https://docs.github.com/en/billing/reference/actions-runner-pricing)）；拆成十份的測試，總機器時數多了九次準備時間與九次進位。

### 換大機器：單價隨核心數上升

換成核心數較多的 runner 降低的是執行時間。GitHub 託管的 Linux runner 單價大致隨核心數成比例上升（費率列在 [Actions runner pricing](https://docs.github.com/en/billing/reference/actions-runner-pricing)），所以換大機器是否划算，取決於建置與測試是否用得上多出來的核心：能平行的編譯與測試，核心數加倍時執行時間接近減半，總費用相近而等待減少；準備時間與單執行緒的步驟不隨核心數縮短，這兩段佔比越高，換大機器的費用增加得越多。

### job 的準備時間：預建映像檔、快取與分層檔案系統

準備時間在短 job 裡常常比測試本身還長：每個 job 都從一台乾淨的機器開始，要下載映像檔、安裝相依套件、還原快取。這段時間在平行時被乘上 job 數，所以它同時是等待成本與財務成本。

託管 runner 上降低準備時間的手段是把每次重做的部分移到 job 之前：預建好含相依套件的映像檔、快取套件管理器的下載內容。自架 runner 可以做得更徹底：預先準備一層裝好所有相依套件的唯讀檔案系統，每個 PR 的 job 只在上面疊一層可寫的空層（overlayfs 或檔案系統快照這類分層技術），工作目錄放在 tmpfs（記憶體裡的檔案系統，讀寫比硬碟快、job 結束就丟棄）。底層一直保持在機器上，開新的隔離環境只需要建一層空的可寫層，準備時間接近零，PR 之間的檔案也互相隔離。

這個做法換來的是準備時間，付出的是自架的成本：底層的映像檔要隨相依套件更新、主機與檔案系統要自己維護、出事時要自己排查，知識成本與故障面都由團隊承擔。

## 財務成本：固定機器、Kubernetes 上的 runner 與 serverless

CI runner 的財務成本取決於計費方式，常見配置的計費結構各不相同：

- **固定的幾台機器**（例如三台雲端主機當 GitLab Runner）：按時間計費，沒有 job 時也付費。PR 數穩定、機器的使用率高時，單位成本低，配置也最簡單；PR 數波動大時，尖峰時排隊、離峰時閒置。
- **Kubernetes 上的 Actions Runner Controller（ARC）**：ARC 是 GitHub 提供的 Kubernetes operator，依排隊中的 workflow job 數自動增減 runner 的 Pod，runner 可以設成每個 job 用完就刪除（[Actions Runner Controller](https://docs.github.com/en/actions/concepts/runners/actions-runner-controller)）。runner 本身按需開關，但叢集本身是固定成本：託管 Kubernetes 的 control plane 依業者與方案可能另外按時間計費，node 也要維持最低數量，兩者都跟是否有 job 無關。叢集已經為其他服務存在時，CI 共用它的邊際成本低；為了 CI 才建叢集時，CI 要負擔整個叢集的固定成本與維運。
- **serverless 函式**（例如用 AWS Lambda 跑 job）：沒有工作時不付費，固定成本接近零。代價是執行環境的限制：單次執行時間與暫存空間有上限（列在 [Lambda quotas](https://docs.aws.amazon.com/lambda/latest/dg/gettingstarted-limits.html)），函式的執行環境也沒有啟動 Docker daemon 所需的權限；適合短的檢查與輕量的腳本，不適合長時間的建置或要起容器的整合測試。job 數少、每個 job 短時，它的總費用可能低於一個 Kubernetes 叢集的固定費用。

固定機器、ARC 與 serverless 函式之間的分界在固定成本與使用率：使用率高而穩定時，固定機器的單位成本最低；使用率低或波動大時，按用量計費的配置省下閒置的時間；已經有 Kubernetes 叢集時，ARC 讓 CI 共用既有的固定成本。

## 協作成本：merge conflict 造成的重跑

協作成本在 CI 上的形態是重跑。多個 PR 同時進行時，先合併的 PR 改變了 main；後面的 PR 若改到同一段程式碼就產生 merge conflict，作者要 rebase、解衝突、push，pipeline 整個重跑一次；重跑的期間若又有別的 PR 先合併，同樣的循環再發生一次。這些重跑同時增加等待成本與財務成本，而加機器只縮短每一次重跑的等待，重跑的次數不變。

降低重跑次數的手段分別作用在程式結構、流程與工具上：

- **程式結構：打散 hot code**。hot code 指幾乎每個 PR 都會修改的檔案或位置：集中的路由表、DI 註冊、plugin 清單、匯出列表、大型設定檔、CHANGELOG。它們的共同點是各個 PR 都往同一個位置加新的項目，通常是檔案結尾。改成每個功能各自一個檔案（路由由各模組的檔案註冊、啟動時掃描目錄；CHANGELOG 改成每個 PR 新增一個小檔案，發版時再合併），或把清單改成一行一項、依字母排序，新增的項目就分散到不同位置，PR 之間不再改到同一行。代價是間接性：自動註冊讓「這個功能在哪裡被接上」比較難找。
- **流程：merge queue**。merge queue 由系統依序把 PR 合併到最新的 main 上、跑測試，通過才真正合併（GitHub 內建的 merge queue 是這一種），作者不必反覆手動 rebase 與等待。它也補上一個人工合併容易漏掉的檢查：兩個 PR 各自的測試都通過，合併在一起之後才失敗的情形，在 queue 裡會被測到。
- **工具：結構化 merge**。git 預設的 merge 以行為單位，兩邊改到同一行或相鄰的行就判定衝突，不理解程式語法；兩個 PR 各自在檔案結尾加一個不相干的函式，也會被判成衝突。結構化的 merge 工具先把程式碼解析成語法樹，用「新增了一個函式」這類語法單位比對。Mergiraf 是一個例子：它先做一般的行合併，行合併有衝突時才用 tree-sitter 解析三個版本、做結構化合併，解不開的部分留下衝突標記交給人（[Mergiraf 的架構說明](https://mergiraf.org/architecture.html)），透過 git 的 merge driver 設定啟用。

打散 hot code、merge queue 與結構化 merge 降低的都是文字層的衝突。文字沒有衝突不代表邏輯正確：一個 PR 改了函式的參數，另一個 PR 新增一處用舊參數的呼叫，兩者可以合併得毫無衝突，程式卻是壞的。所以合併之後的結果仍然要跑一次測試，這是 merge queue 在合併前先測合併結果的原因。

## 依 PR 量與建置量分的情境：PR 少、PR 多與建置量極大

同一條 CI pipeline，在 PR 量與建置量不同的團隊裡，成本落在不同的面向。

### PR 少、建置短：維護成本是主要成本

一天只有幾個 PR、每次建置幾分鐘的專案，幾乎不排隊，衝突也少。這時 CI 的主要成本是維護它的知識成本與故障面，固定幾台機器或直接用託管 runner 就夠，配置越簡單越好。在這個規模導入 ARC、自架預熱環境或 merge queue，增加的維護成本換不到對應的等待或重跑的減少。

### PR 多、同時開：排隊與重跑是主要成本

多人或多個 agent 同時開幾十個 PR 時，主要成本移到等待與協作：固定的幾台機器排隊排到最後一個 PR 要等數小時，先合併的 PR 又讓後面的 PR 衝突、重跑。這時按分鐘計費的 ephemeral runner 把排隊降到接近零而總機器時數不變，所以平行開機器、跑完就關在這個情境下費用相近而等待大幅縮短；接著要處理的是重跑，打散 hot code、導入 merge queue 與結構化 merge 工具降低的是重跑次數，而重跑次數不是加機器降得下來的。

### 建置量極大：準備時間與長時間建置的費用是主要成本

建置一整套 Linux 發行版這類工作，每次要編譯大量套件，單次建置的時間與相依套件都很大。這時每個 job 從乾淨機器開始的準備時間佔比很高，長時間建置在按用量計費的 runner 上費用也高。自架的本地 runner 在這個情境下划算：底層環境一直保持在機器上，搭配 tmpfs 與分層檔案系統的隔離，每個 PR 的準備時間接近零，長期的費用是硬體與維護而不是按分鐘的帳單。這個配置要求團隊有能力維護分層檔案系統與主機；建置量降下來之後，它的維護成本就不再換得到對應的準備時間。

每一種配置都在某些面向便宜、在另一些面向付出代價：固定機器省維護、多付排隊，平行的 ephemeral runner 省排隊、多付準備時間，自架的預熱環境省準備時間、多付維護。雲端的平行 runner 已經比託管 runner 暖機快、等待也夠短時，再投入自架的預熱環境，省下的準備時間不一定抵得過增加的維護，這是等待與維護成本之間的取捨，由團隊依自己的 PR 量與建置量決定。

## 從 pipeline 的量測值判斷成本落在哪個面向

判斷一條 CI pipeline 的成本落在哪個面向，依據是把一個 job 的時間拆成排隊、準備與執行，再加上每個 PR 因衝突重跑的次數；GitHub Actions 的 job 紀錄列出每個步驟的時間（準備與執行兩段從這裡讀），REST API 回傳的 job 資料有建立時間 `created_at` 與開始執行時間 `started_at`，兩者的差是排隊時間。各條件與它代表的狀態：

- **排隊時間佔大部分**：runner 數少於同時進行的 job 數，成本落在等待面向，增加 runner 或換成 ephemeral runner 有效，總機器時數不因此增加。
- **準備時間佔大部分**：每個 job 重做的環境準備是主要消耗，平行越多付得越多；有效的是預建映像檔、快取，或自架的預熱環境。
- **執行時間佔大部分而能平行**：換多核心的機器或拆分測試有效，前提是準備時間佔比低。
- **重跑次數高**：成本落在協作面向，原因是 PR 之間改到同一段程式碼；有效的是打散 hot code、merge queue 與結構化 merge，加機器只縮短每次重跑的等待。
- **機器大部分時間閒置**：固定機器的財務成本高於使用量，按用量計費的配置省下閒置時間；已經有 Kubernetes 叢集時，ARC 讓 CI 共用叢集的固定成本。

這組依據把「CI 太慢」拆回框架的面向：同樣是慢，排隊、準備、執行與重跑各自對應不同的面向與手段，量出佔比之後，才判斷得出加機器、改快取、改程式結構還是換計費方式對這條 pipeline 有效。框架本身、CI 以外的 SQLite、Docker 與 Kubernetes 的例子，在 [技術的成本面向與降低手段：面向、手段與時點的檢查框架，以及降不下來的故障面與責任](/devops/cost-dimensions/cost-dimensions-framework/)。
