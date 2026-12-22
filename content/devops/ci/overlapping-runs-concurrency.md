---
title: "連續推送時重疊的 CI 執行：GitHub Actions concurrency 的取消與排隊、測試與部署各自適合的設定，以及較舊的 commit 較晚部署完成"
date: 2026-12-22
draft: true
description: "推送的間隔比 CI 的執行時間短時，多次執行同時進行的後果：測試跑完時結果已經過期、GitHub Pages 以 due to in progress deployment 拒收部署、網站內容退回舊版；GitHub Actions 的 concurrency 在不設、排隊、取消（新的推送中止進行中的執行）與全部排隊時的實測，鎖住整個 workflow 與只鎖部署 job 各自適合的部署，用一個 repo 的推送紀錄推算各設定完成幾次、要等多久才有結果，哪些執行要共用一把鎖與選設定的條件，執行顯示 cancelled 時怎麼分辨成因，以及各設定降低與帶進的成本"
weight: 32
tags: ["CI", "CD", "GitHub Actions", "concurrency", "deployment", "cost"]
---

這篇整理推送的間隔比 CI 的執行時間短、好幾次執行同時進行時，怎麼決定要取消哪幾次、讓哪幾次等待、哪些工作每一次都要跑完：

- 執行重疊的後果：結果已經過期的測試、被 GitHub Pages 拒收的部署、較舊的 commit 較晚部署完成。
- GitHub Actions 的 `concurrency` 控制什麼，以及不設、排隊、取消與全部排隊的實測。
- 鎖住整個 workflow 與只鎖部署 job 的差別、各自適合的部署，以及排隊的部署要配的 `timeout-minutes`。
- 用一個 repo 的推送紀錄，推算各設定完成幾次測試、推送之後多久有結果。
- 哪些執行要共用一把鎖，以及選設定的條件：結果是否可由較新的一次取代、中途停止的影響、推送的密度、執行之間共用的狀態。
- 同一個 workflow 由 PR 與主分支共用、或同時放測試與部署時的寫法，以及改了設定之後怎麼比較效果。
- 執行顯示 cancelled 時怎麼分辨成因：由排隊或取消的規則造成、逾時、手動取消。
- 各設定在每個成本面向降低與帶進的成本。

縮短單次執行的時間，以及 runner（執行 job 的機器）的選擇，不在本篇。合併佇列也不在本篇：它讓等待合併的 PR 依序測試、通過才合併，運作與取捨在 [CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈協作成本：重跑的成因與各自的降低手段〉。GitHub 內建的合併佇列只開放給組織帳號（organization）擁有的公開 repo，以及使用 GitHub Enterprise Cloud 的組織的私有 repo（[Managing a merge queue](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)）；`concurrency` 沒有這項限制，直接推送主分支的 repo 也用得到。

## 執行重疊的後果：過期的測試結果、被拒收的部署、網站內容退回舊版

GitHub Actions 預設替每次推送各觸發一次 workflow 的執行（run），各次執行互不等待；下文的「一次執行」都指一次 workflow run。一次推送帶了好幾個 commit 時也只觸發一次執行，測的是最後一個 commit（[Events that trigger workflows](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows) 的 `push`）。這個預設適合每次推送都要有自己的結果、執行之間也不共用外部狀態的工作（從機制推論）。**外部狀態**指執行結束之後仍然留著、別次執行也會讀寫的資料與環境，例如部署的網站與測試資料庫。

推送的間隔比執行時間長時，前一次在下一次開始之前就跑完；間隔較短時，兩次執行有一段時間同時進行，本篇稱為**重疊**。往同一條分支推送的人或 AI coding agent 越多，推送的間隔越短，重疊的次數就越多。

下面的紀錄來自一個用 GitHub Pages 發布的靜態網站 repo，好幾個 agent 直接推送 `main`，測試與部署的 workflow 在這段期間都沒有寫 `concurrency`。取 2026-12-08 到 12-22 之間、測試與部署各最近 100 次推送觸發的執行，扣掉取紀錄時還沒跑完的，有結果的測試是 98 次，部署是 97 次。重疊的後果有下面幾種：

- **過期的測試結果**：測試還沒跑完，分支上已經有更新的 commit 時，這次測試的結果就過期了。測試每次約 12.5 分鐘，98 次裡有 41 次還沒跑完，下一次推送就到了。這 41 次在那之後又跑了約 300 分鐘，佔 98 次合計 1247 分鐘的四分之一。
- **失敗的部署**：97 次部署裡有 15 次失敗。跟另一次部署重疊的 74 次裡失敗 14 次，沒有重疊的 23 次裡失敗 1 次。這 15 次裡，6 次的錯誤訊息是 `due to in progress deployment`，也就是 GitHub Pages 已經有一次部署在進行，拒收了這一次；另外 9 次是等待部署完成時逾時，紀錄裡看不出逾時是否由重疊造成。
- **較舊的 commit 較晚部署完成**：每次部署都用自己那個 commit 的內容取代整個網站，所以後完成的一方是舊 commit 時，網站內容退回舊版，直到下一次部署。紀錄裡有 3 對部署，較舊的 commit 完成的時間比較新的晚。網站退回舊版是從完成時間推論的，沒有當場讀網站確認。

這幾種後果被發現的難易不同。過期的測試多花執行時間，部署失敗會讓執行顯示紅燈；網站內容退回舊版時，兩次執行都顯示成功，從 CI 的畫面看不出異常。

## `concurrency` 的作用：`group`、`cancel-in-progress` 與 `queue` 各自控制什麼

`concurrency` 替執行加上一把鎖，鎖的名稱是 `group`。同一個 repo 裡 `group` 相同的執行，同一時間只有一次在進行，其餘的怎麼處理由 `cancel-in-progress` 與 `queue` 控制（[Control the concurrency of workflows and jobs](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency)）。下面的區塊寫在 workflow 檔的最上層，後兩行寫的是預設值，省略時結果相同：

```yaml
concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: false
  queue: single
```

- **`group`**：上面的寫法由 workflow 名稱與 `github.ref` 組成。`github.ref` 在推送觸發時是分支（`refs/heads/main`）；在 `pull_request` 觸發時是 GitHub 替那個 PR 建的合併結果的參照（merge ref，`refs/pull/<編號>/merge`）。所以用這兩種事件觸發時，每條分支、每個 PR 各有一把鎖。少了 workflow 名稱，同一條分支上的測試與部署會共用一把鎖；少了 `github.ref`，兩條分支的測試會共用一把鎖，互相取消或等待。
- **`cancel-in-progress`**：新的執行觸發時，是否取消同一個 `group` 裡進行中的那一次。預設是 `false`，適合中斷之後會留下半完成狀態的工作，例如部署（從機制推論，文件沒有說明選這個預設值的理由）。
- **`queue`**：等待的執行可以有幾次。預設是 `single`，只留最晚開始等待的那一次，更早的等待者被取消，適合最新一次已經包含前面內容的工作（同樣是推論）。改成 `max` 時最多留 100 次，滿了之後被取消的是新加入的那一次。`queue: max` 不能跟 `cancel-in-progress: true` 一起用，兩個都寫時 workflow 的驗證會失敗。

這幾個鍵的組合分成不設、排隊、取消與全部排隊：

- **不設**：不寫 `concurrency`，每一次都立即執行。
- **排隊**：只寫 `group`。進行中的那一次跑完，等待的只留最晚開始等待的那一次，更早的等待者還沒開始就被取消。
- **取消**：加上 `cancel-in-progress: true`，新的一次中止進行中的那一次。
- **全部排隊**：加上 `queue: max`，等待的執行一次一個全部跑完。

所以設成排隊時仍然有執行被取消，被取消的是還沒開始的那幾次。

### 四次連續推送在各設定下的結果

各設定的差別是哪幾次執行會跑完，以及最後一次推送要等多久才有結果，下面用同一組推送各測一次。實測在 2026-12-22 進行，用一條只放實驗 workflow 的分支，每隔約 27 秒推送一個 commit，共四個；每次執行只跑 `sleep 120`（等待 120 秒，代替一件固定長度的工作），用 GitHub 託管的 `ubuntu-latest`：

| 設定                             | 四次推送的結果                                 | 跑完的次數 | 從最後一次推送到它觸發的執行跑完 |
| -------------------------------- | ---------------------------------------------- | ---------- | -------------------------------- |
| 不設                             | 四次同時進行，都跑完                           | 4          | 2 分 13 秒                       |
| 排隊：只寫 `group`               | 第一次跑完，中間兩次在等待時取消，最後一次跑完 | 2          | 3 分 17 秒                       |
| 取消：`cancel-in-progress: true` | 前三次在執行途中取消，最後一次跑完             | 1          | 2 分 45 秒                       |
| 全部排隊：`queue: max`           | 四次依序跑完                                   | 4          | 7 分 21 秒                       |

除了不設，最後一次推送都比較晚有結果，多出來的時間花在等前面的執行。設成排隊時，最後一次要先等第一次跑完，再跑自己的 120 秒。設成取消時比不設多花約半分鐘，因為新的執行要等前一次停下來才開始；前一次多久停下來依工作而變，這裡的 `sleep` 收到訊號就結束，有 `if: always()` 的清理步驟時會更久。設成全部排隊時，等待隨推送的次數累積，每多一次推送，最後一次多等的時間約是一次執行時間減去推送的間隔（這次實測約 130 秒減 27 秒），推送的間隔越短，累積得越快。

## 鎖住整個 workflow 與只鎖部署 job：部署順序、上線等待時間與各自適合的部署

`concurrency` 可以寫在兩個位置：寫在 workflow 檔的最上層，鎖的對象是整次執行；寫在 `jobs.<job_id>` 底下，鎖的對象只有那個 job。部署的 workflow 通常包含建置與部署，互相衝突的只有部署，只鎖部署 job 的寫法是：

```yaml
jobs:
  deploy:
    needs: build
    concurrency:
      group: "pages"
      cancel-in-progress: false
```

這種寫法讓建置照常同時進行，部署一次一個。部署的先後由各次建置完成的時間決定，跟 commit 的先後無關，因為部署 job 要等自己的建置完成，才開始等鎖。較舊的那一次沒有命中快取、要重新下載相依套件，或較晚才拿到 runner 時，它的建置會比較新的 commit 晚完成。這個區塊用的是預設的 `queue: single`，最新的 commit 可能因此沒有部署；下面的實測寫出經過，〈鎖設在 workflow 層的部署順序與等待，以及鎖設在哪一層的條件〉寫出要另外加的設定。

### 只鎖部署 job 時，較舊的 commit 最後上線的實測

這項實測用四個 commit，第一個的建置時間比後三個長，看部署的先後跟 commit 的先後差在哪裡。第一個 commit 建置 100 秒，之後三個各建置 10 秒；部署 job 用 `sleep 30` 代替，四個共用同一個 `group`，用預設的 `queue: single`。第四個 commit 建置完成前後，鎖的狀態如下（2026-12-22，UTC）：

| 時刻          | 發生的事                                     | 事件之後，輪到哪一個 commit 部署 | 事件之後，在等鎖的 commit |
| ------------- | -------------------------------------------- | -------------------------------- | ------------------------- |
| 09:50:25 之前 | 第二、三個 commit 的建置已經完成             | 第二個                           | 第三個                    |
| 09:50:25      | 第四個的建置完成，開始等鎖，第三個因此被取消 | 第二個                           | 第四個                    |
| 09:50:26      | 第二個部署完成                               | 第四個                           | 無                        |
| 09:50:32      | 第一個的建置完成，開始等鎖                   | 第四個                           | 第一個                    |
| 09:51:07      | 第四個部署完成                               | 第一個                           | 無                        |
| 09:52:01      | 第一個部署完成                               | 無                               | 無                        |

最後完成部署的是第一個 commit，換成實際的網站部署時，留下的就是它的內容；而第一次與第四次執行都顯示成功。

最新的 commit 也可能完全沒有部署。`queue: single` 留下的是最晚開始等待的那一次，不一定是最新的 commit。第一個 commit 的建置如果在第四個還在等鎖時完成（上表的 09:50:25 到 09:50:26 之間），被取消的就是第四個（從上面的規則推論，這次實測沒有發生）。

### 鎖設在 workflow 層的部署順序與等待，以及鎖設在哪一層的條件

鎖設在 workflow 層時，建置與部署在同一把鎖底下，較新的一次執行要等較舊的整個跑完才開始建置，順序因此通常跟觸發的先後一致。代價是建置不能同時進行：前一次剛開始時推送的 commit，要等將近兩次完整的執行時間才上線。GitHub 替 Pages 提供的 Hugo 範本也設在 workflow 層，並寫明不取消進行中的部署（[starter-workflows 的 pages/hugo.yml](https://github.com/actions/starter-workflows/blob/main/pages/hugo.yml)）：

```yaml
concurrency:
  group: "pages"
  cancel-in-progress: false
```

`pages` 是代表這個 Pages 網站的固定字串，選名稱的依據在〈哪些執行要共用一把鎖，以及各種關係下 `group` 的名稱〉。

鎖設在 workflow 層時，順序仍然沒有保證。GitHub 依各次開始等鎖的先後放行，而開始等鎖的時間會有差異，所以文件寫明不保證順序（同一份 [Control the concurrency of workflows and jobs](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency)）。在 GitHub 上重跑較舊的失敗部署，也會讓網站退回舊版，因為重跑用的是原本那個 commit（[Re-running workflows and jobs](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs)）；後面已經有較新的部署時，要重跑的是最新的那一次。要完全避免退回舊版，部署步驟要自己查目前上線的是哪一個 commit，較舊的就不部署。

所以網站這類只留最新內容的部署，鎖設在 workflow 層比較合適，付出的是上線要多等一次執行，以及順序偶爾顛倒時，舊內容會留到下一次部署。

建置很長、等不起將近兩次執行時間時，只鎖部署 job 比較合適，條件是部署步驟會自己比對 commit，而且部署 job 的鎖加上 `queue: max`。只比對 commit 而用預設的 `queue: single` 時，較舊的 commit 開始等鎖，仍然會讓正在等鎖的最新 commit 被取消，最新的內容就沒有部署。等待的全部留下來依序執行時，等待沒有超過 100 次，最新的就輪得到，較晚開始等鎖的舊 commit 比對之後立刻停下；依序到達的每一次仍然會完整部署，所以部署的時間要比推送的間隔短，等待才不會累積（從規則推論，沒有實測）。部署步驟還不會比對 commit 時，鎖留在 workflow 層。

### 排隊的部署要配的 `timeout-minutes`

部署改成排隊之後，一次卡住的部署會佔住鎖，在它結束之前後面的部署都不會開始。`timeout-minutes` 寫在 `jobs.<job_id>` 底下，控制一個 job 最多執行多久，從 job 開始執行算起，超過就由 GitHub 取消（[Workflow syntax](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax)）。佔住鎖的時間上限依鎖的位置而不同：

- **鎖設在部署 job**：部署 job 開始執行之後，上限就是它自己的 `timeout-minutes`。
- **鎖設在 workflow 層**：佔住鎖的是整次執行，上限是依序執行的各個 job 的 `timeout-minutes` 相加，再加上等 runner 的時間；其中一個 job 沒有設，就用 360 分鐘計（從機制推論）。

部署的 `environment` 要人核准時，等待核准的時間不算在 `timeout-minutes` 裡，沒有人處理時要到 30 天才自動失敗（[Control deployments](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/control-deployments)）。鎖設在 workflow 層時，這段時間執行還沒有結束，所以部署 job 的 `timeout-minutes` 設 10 分鐘，鎖仍然可能被佔住 30 天，後面的部署都不會開始（從機制推論）。鎖設在要核准的那個 job 時，也有人回報等待核准會佔住鎖（[community discussion 17401](https://github.com/orgs/community/discussions/17401)，官方文件沒有寫）。要讓等待核准的執行不佔鎖，把核准拆成前面一個不寫 `concurrency` 的 job，鎖寫在後面實際部署的 job（同一則討論的做法，本篇沒有實測）。核准的人還要確認那一次是最新的 commit，因為核准較舊的一次會把正式環境換回舊版。

預設的 360 分鐘適合執行時間不固定、也沒有其他執行在等它的工作（從機制推論，文件沒有說明選這個值的理由）；有別的執行在等的 job，合適的值是平常最長的執行時間加上一段餘裕。設得比正常的部署還短時，部署會在途中停下，留下半完成的狀態。[本 blog 專案的 GitHub Actions workflow](/devops/ci/blog-project-deploy/github-actions-workflows/) 的〈Deploy Hugo site to Pages〉寫了一個實際的部署 workflow 怎麼設這把鎖，以及各 job 的 `timeout-minutes` 取多長。

## 用推送紀錄推算取消、排隊與全部排隊：完成幾次、多久有結果

推送的密度是測試選取消或排隊的依據。推送的間隔一直短於測試的執行時間時，設成取消的分支上，每一次測試都在跑完之前被下一次取消，整段期間沒有任何結果；設成排隊時，進行中的那一次會跑完，所以每經過一次測試的執行時間，就有一個結果。

下面把〈執行重疊的後果〉那個靜態網站 repo 有結果的 98 次測試，依實際的推送時間與執行時間，換成各種設定推算一次。推算的規則是：

- 不設：直接取紀錄裡的實際值。
- 取消：下一次推送時，還沒跑完的那一次立即停止。
- 排隊：進行中的跑完，接著跑最晚開始等待的那一次，其餘不跑。
- 全部排隊：依推送的先後，前一次跑完才開始下一次。

「多久有結果」算的是從一次推送，到第一次有包含它的測試跑完：

| 設定     | 跑完的測試 | 執行時間合計 | 多久有結果（中位數） | 多久有結果（最久） |
| -------- | ---------- | ------------ | -------------------- | ------------------ |
| 不設     | 98 次      | 1247 分鐘    | 12.4 分鐘            | 16.2 分鐘          |
| 取消     | 58 次      | 948 分鐘     | 14.3 分鐘            | 38.2 分鐘          |
| 排隊     | 86 次      | 1096 分鐘    | 14.8 分鐘            | 27.2 分鐘          |
| 全部排隊 | 98 次      | 1247 分鐘    | 15.1 分鐘            | 126.2 分鐘         |

設成取消時，98 次裡跑完 58 次，其餘 40 次被取消（前面過期的 41 次，有一次的下一次推送不在這 98 次裡，推算沒有計入）。

各設定的中位數接近，推送密集的時段才拉開差距，反映在最久的那一欄：

- **排隊**：一次推送的結果，最多等進行中的那一次跑完，再加上包含它的那一次，所以最久約是兩次執行時間。
- **取消**：最久的等待，是間隔都短於執行時間的那一段連續推送，從第一次到最後一次的時間，加上最後一次的執行時間。推送不停就沒有上限。
- **全部排隊**：密集時段的等待一次一次累積，推算裡最多同時有 10 次在等。

推算把取消當成立即停止，也沒有計入搶不到 runner 的等待。這張表的值依推送的密度與執行時間而變，用在別的 repo 時，從 workflow runs 的 API 取每次的開始與結束時間，照同樣的規則重算。推送的密度按同一把鎖分開算：PR 的測試按 PR 分，主分支的測試按分支分；把整個 repo 的推送算在一起，會高估密度。

最新一次測試失敗時，造成失敗的可能是上一次成功之後的任何一次推送。不設時每次推送都有結果，直接看得到從哪一次開始失敗。照這份紀錄推算，設成取消時有 40 次推送沒有自己的結果，設成排隊時有 12 次，要在這些 commit 上補跑，才找得到造成失敗的是哪一個。

在 GitHub 上補跑沿用的是原本的 commit 與分支，所以會進同一把鎖（從文件推論，沒有實測）：

- 設成排隊時，一次重跑好幾個，仍然只有進行中與最晚開始等待的會跑完，所以要一個跑完再按下一個。
- 設成取消時，補跑會取消進行中的最新一次，下一次推送也會取消補跑。推送還在進行時，在本機用 `git bisect` 逐次對半找比較合適。

## 選擇設定的條件：哪些執行共用一把鎖、結果能否由較新的一次取代、中途停止的影響與推送的密度

選擇設定之前要先決定哪些執行共用一把鎖，因為「較新的一次能否取代較舊的」比的是同一把鎖底下的執行，鎖的範圍不同，答案就不同。

### 哪些執行要共用一把鎖，以及各種關係下 `group` 的名稱

執行共用一把鎖的理由有兩種：較新的一次能取代較舊的，例如同一個 PR 的測試；或讀寫同一份外部狀態，不能同時進行，例如部署到同一個網站。`group` 的名稱決定鎖的範圍：

| 執行之間的關係                               | `group` 的名稱                                                 | 寫在哪一層                                                                            | 名稱寫錯時的後果                                                                |
| -------------------------------------------- | -------------------------------------------------------------- | ------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------- |
| 同一條分支或同一個 PR 的測試，不共用外部狀態 | `${{ github.workflow }}-${{ github.ref }}`                     | workflow 層                                                                           | 少了 `github.ref` 時，不同分支與 PR 的測試共用一把鎖，互相取消或等待            |
| 部署到同一個目標，不論由哪個 workflow 觸發   | 代表那個目標的固定字串，例如 `pages`                           | 只放部署的 workflow 寫在 workflow 層；同一份 workflow 也由 PR 觸發時寫在部署 job 底下 | 名稱含 workflow 或分支時，另一個 workflow 或分支的部署會同時進行                |
| 用 matrix 一次部署到好幾個目標               | 固定字串加上 matrix 的變數，例如 `deploy-${{ matrix.region }}` | 部署 job 底下，workflow 層讀不到 matrix 的變數                                        | 名稱都相同、目標有三個以上時，同一次執行的部署 job 互相取消，有的目標沒有部署到 |
| 由 tag 觸發的發布，都會改同一份檔案          | 代表那份檔案的固定字串，例如 `release`                         | workflow 層，或會改那份檔案的 job 底下                                                | 用 `github.ref` 組成時，每個 tag 各有一把鎖，彼此不會等待                       |
| 好幾個 PR 的測試共用同一個測試資料庫         | 代表那個資料庫的固定字串，例如 `test-db`                       | 測試 job 底下                                                                         | 用 `github.ref` 組成時，每個 PR 各有一把鎖，擋不住互相干擾                      |

用 matrix 部署的 workflow 是唯一的部署來源時，把固定字串的鎖設在 workflow 層更簡單：同一次執行的幾個目標照常同時部署，不同次的執行一次一個。鎖寫在部署 job 底下時，要照只鎖部署 job 的條件比對 commit、加上 `queue: max`，否則幾個目標可能停在不同的 commit。

能互相取代的執行，跟不能同時進行的執行，範圍可能不同，這時一把鎖不夠用，要拆成兩層：workflow 層的鎖管哪幾次能互相取代，job 層的鎖管哪幾次不能同時進行。好幾個 PR 的測試共用一個測試資料庫時就是這樣：同一個 PR 的新測試可以取代舊的，不同 PR 的測試不能同時進行，也不能互相取代。

```yaml
concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true

jobs:
  test:
    concurrency:
      group: test-db
      queue: max
```

workflow 層讓同一個 PR 的新推送取消舊的測試，job 層讓不同 PR 的測試依序使用資料庫。測試會因此在途中停下，所以每次測試開始時要先重設資料（從規則推論，沒有實測）。

兩層的名稱要不同。名稱相同時，job 等的是自己這次執行已經佔住的鎖，GitHub 會取消它，註記是 `Canceling since a deadlock for concurrency group`（[vscode-github-actions issue 135](https://github.com/github/vscode-github-actions/issues/135)）。被其他 workflow 呼叫的 reusable workflow 也要用不同的名稱：裡面的 `github.workflow` 是呼叫端的名稱，兩邊用同一個公式就會撞名，設成取消時被取消的是呼叫端（[Reusing workflow configurations](https://docs.github.com/en/actions/reference/workflows-and-actions/reusing-workflow-configurations)）。

`github.ref` 的值依觸發的事件而不同，用下面的事件觸發時，名稱要換一種寫法（[Events that trigger workflows](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows)）：

- **`pull_request_target`**：`github.ref` 是預設分支，不論 PR 要合併到哪一條分支，全部的 PR 會共用一把鎖。名稱改成 `${{ github.workflow }}-${{ github.event.pull_request.number }}`。
- **定時觸發（`schedule`）**：`github.ref` 也是預設分支，定時的完整掃描會跟推送主分支的測試共用一把鎖，設成排隊時在等待中被下一次推送取消，設成取消時在執行途中被中止。兩者跑的內容不同時，名稱改成 `${{ github.workflow }}-${{ github.event_name }}-${{ github.ref }}`。

鎖只管同一個 repo 裡寫了同一個 `group` 的執行，兩個 repo 寫同一個名稱也不會互相等待。別的 repo、本機的指令也會讀寫同一份狀態時，要靠那份狀態自己的鎖（例如 Terraform 的 [State Lock](/devops/ci/knowledge-cards/state-lock/)），或讓每次執行各用一份，例如各自建立測試資料庫。

### 依同一把鎖底下的執行選設定

鎖的範圍決定之後，選擇的依據是少跑一次、或跑到一半停下來會失去什麼，以及同時執行是否互相干擾。「較新的一次取代得了較舊的」那一欄比較的是同一把鎖底下的執行：只需要最新一次的結果，而且最新一次包含其他各次的內容時，是「可以」；每一次的結果或成果都要留下，或同一把鎖底下有別的 PR 的執行時，是「不行」。

| 設定     | 較新的一次取代得了較舊的 | 其他條件                                                                     | 例子                                                             |
| -------- | ------------------------ | ---------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| 取消     | 可以                     | 中途停下來沒有影響，而且推送最密集的時段，等到結果的最長時間團隊仍能接受     | 不共用外部狀態的 PR 測試                                         |
| 排隊     | 可以                     | 進行中的那一次要跑完：停下來會留下半完成的狀態，或設成取消時要等太久才有結果 | 鎖設在 workflow 層的網站部署；觸發間隔短於執行時間的定時掃描     |
| 全部排隊 | 不行                     | 共用外部狀態，同時執行會互相干擾                                             | 好幾個 PR 共用同一個測試資料庫；每次都在同一份索引檔加一列的發布 |
| 不設     | 不行                     | 不共用外部狀態                                                               | 要直接看出哪一次推送造成失敗的主分支測試                         |

**取消**適合不共用外部狀態的 PR 測試，因為審查與合併依據的是最新 commit 的結果，舊 commit 的結果沒有人用。

**排隊**適合進行中的那一次要跑完的工作，原因有兩類。設成取消會一直沒有結果的，例如每小時觸發一次、每次要跑 90 分鐘的掃描。中途停下來會留下半完成狀態的，例如：

- 用整份內容取代舊版、鎖設在 workflow 層的部署。只鎖部署 job 時要改成全部排隊，並由部署步驟比對 commit，因為 `queue: single` 留下的是最晚開始等待的那一次，不一定是最新的 commit，見〈鎖設在 workflow 層的部署順序與等待，以及鎖設在哪一層的條件〉。
- 合併之後從主分支執行的 Terraform apply。中途中斷可能留下沒有釋放的 Terraform state 鎖，之後的 apply 全部卡住。
- 用版本化 migration 工具套用的資料庫變更。工具記錄套用到哪一份，最新一次會補上前面還沒套用的，所以少跑中間幾次不會少掉變更，見 [1.20 Schema 變更由誰寫出、何時套用：應用程式啟動時依 model 改 schema、從 model 差異產生 migration 檔、宣告目標 schema 與手寫版本化 migration](/backend/01-database/schema-change-management/)。

**全部排隊**適合每一次都做了別次不會做的事、而且同時執行會互相干擾的工作，少跑一次就少了那一份成果。套件的發布是一例：每次推送各發布一個版本，又都在同一份版本索引檔加上自己那一列。

好幾個 PR 的測試共用同一個測試資料庫是另一例。較新的一次可能屬於別的 PR，取代不了這一個 PR 的結果；這把鎖設成排隊時，PR B 的推送會取消 PR A 等待中的測試，A 因此不能合併。鎖設在 job 層時，A 的必要檢查顯示 cancelled，不在 GitHub 接受的狀態（success、skipped、neutral）裡（[Troubleshooting required status checks](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/collaborating-on-repositories-with-code-quality-features/troubleshooting-required-status-checks)）；鎖設在 workflow 層時，被取消的那一次一個 job 都沒有開始，沒有檢查結果可以回報，PR 的頁面停在 `Expected — Waiting for status to be reported`。

全部排隊最多留 100 次等待，之後加入的會被取消，所以推送頻率長期高於執行速度的工作仍然會少跑。能讓每次執行各用一份狀態的（例如各自的測試資料庫），可以改成不設；狀態必須共用的（例如版本索引檔），全部排隊也不保證每一次都執行。

需要每個 commit 都有紀錄的團隊（例如受稽核要求），不論設成全部排隊或不設，都要一次只推送一個 commit，因為一次推送只測最後一個 commit。

設成排隊或全部排隊，都不保證執行的先後跟 commit 一致。較舊的一次較晚執行會蓋掉較新內容的工作（部署網站、把 `latest` 標籤指到剛發布的版本），要由執行的步驟比對目前生效的是哪一個版本，較舊的就停下；最新的一次在等待中被取消，則要靠 `queue: max` 避免。寫入資料時的同類做法見 [Fencing Token](/backend/knowledge-cards/fencing-token/)。

### 主分支的測試：依失敗時是否補跑中間的 commit 選設定

主分支的測試不共用外部狀態時，較新的一次能否取代較舊的，取決於團隊失敗時是否願意補跑中間的 commit：

- **願意補跑**：推送最密集的時段仍等得到結果時設成取消，要等太久才有結果時設成排隊。省下的是重疊的執行時間，付出的是失敗時逐一補跑。
- **不願意補跑**：不設。每次推送的結果都留著，付出的是重疊的執行時間。

重疊的執行時間要付出多少，依計費與機器而不同。執行時間按分鐘計費，或 runner 不夠用而讓別的工作等不到機器時，重疊的代價高，補跑比較划算。公開 repo 使用標準的託管 runner 不收費（[GitHub Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions)），同時執行的 job 數也沒有碰到帳號的上限時，重疊幾乎沒有代價，不設比較划算。

### PR 與主分支、測試與部署共用一個 workflow 時的寫法

同一份 workflow 同時由 PR 與主分支觸發時，`cancel-in-progress` 可以寫成運算式，讓兩邊用不同的設定。下面的區塊寫在 workflow 檔的最上層，PR 的執行設成取消，主分支設成排隊：

```yaml
concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: ${{ github.event_name == 'pull_request' }}
```

PR 觸發時運算式的值是 `true`，新的推送取消舊的測試；推送主分支時是 `false`，照排隊處理。`false` 得到的是排隊，不是不設：主分支等待中的執行仍然會被下一次推送取消。主分支要不設時，讓它的每一次執行各用一把鎖：

```yaml
concurrency:
  group: ${{ github.workflow }}-${{ github.event_name == 'pull_request' && github.ref || github.run_id }}
  cancel-in-progress: true
```

`github.run_id` 是每次執行各自不同的編號，所以主分支的執行不會互相等待，也沒有同一把鎖底下的執行可以取消；PR 的執行仍然用 `github.ref`，照樣取消舊的測試。

測試與部署寫在同一個 workflow、部署用 `needs` 等測試時，workflow 層的設定同時作用在兩者，所以主分支照部署的條件設成排隊，用 `cancel-in-progress` 寫成 `${{ github.event_name == 'pull_request' }}` 的那個區塊：主分支設成取消的話，新的推送會中斷進行中的部署。

這時 workflow 層的 `group` 保留 `github.ref`，不換成 `pages` 這類固定字串：換了之後，PR 的執行跟主分支的部署共用同一把鎖，PR 的推送會取消主分支進行中的部署。主分支的部署仍然共用一把鎖，因為它們的 `github.ref` 相同；另有別的 workflow 會部署到同一個網站時，在部署 job 底下再寫一層 `group: "pages"`。

測試要取消、部署要排隊時，也可以不寫 workflow 層的鎖，在測試與部署兩個 job 底下各寫自己的 `concurrency`。部署的順序這時由測試完成的先後決定，所以部署步驟同樣要比對 commit，部署 job 的鎖也要加上 `queue: max`。測試與部署要放在同一個還是不同的 workflow，在 [CI gate 與 workflow 邊界](/devops/ci/ci-gate-workflow-boundary/) 的〈Workflow 邊界〉。

### 改了設定之後的比較：失敗的部署、跑完的測試與多久有結果

設定的效果，可以從改動前後兩段長度相同、推送密度也接近的期間比較出來。部署改成排隊之後，因為已有部署在進行而被拒收的次數應該減少。鎖設在 workflow 層時，較舊的 commit 較晚部署完成的對數也應該減少；只鎖部署 job 時不一定減少。測試改成取消或排隊之後，跑完的次數會變少，多久有結果的中位數與最久值會變長，這是換到較少執行時間的代價。測試設成取消、而最久值超過團隊能接受的等待時，推送已經密集到不適合取消。

## 執行顯示 cancelled 時的成因：排隊或取消的規則、逾時與手動取消

排隊與取消都會產生被取消的執行，在 GitHub 的畫面上顯示 cancelled，跟失敗是不同的狀態。通知規則把 cancelled 也當成失敗時，訂閱的人在推送密集的時段會收到大量不需要處理的通知，所以要先分辨取消的成因。推送密集時，不論哪一種成因，後面多半都有較新的執行，所以有較新的執行不足以判定是規則造成的。

執行頁面的 Annotations 一欄有註記寫出成因。規則與逾時的註記取自本篇的實測與那個 repo 的執行紀錄，其餘取自公開的回報：

| 成因                                    | 註記                                                                        |
| --------------------------------------- | --------------------------------------------------------------------------- |
| 排隊或取消的規則                        | `Canceling since a higher priority waiting request for <group 名稱> exists` |
| job 超過 `timeout-minutes`              | `The job has exceeded the maximum execution time of <時間>`                 |
| workflow 層與 job 層的 `group` 名稱相同 | `Canceling since a deadlock for concurrency group`                          |
| 手動取消                                | `The run was canceled by @<帳號>`                                           |

被規則取消時，哪些 job 有結果依鎖的位置而不同。鎖設在 workflow 層、等待時被取消的執行，一個 job 都沒有開始，註記仍然寫在執行頁面上；只鎖部署 job 時，前面的 job 照常有結果，例如建置成功而部署顯示 cancelled。

## 排隊與取消在各成本面向降低與帶進的成本

下表照 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈成本的面向：每一種成本是哪一種活動的消耗、由誰承擔、用什麼單位量〉，彙整替重疊的執行加上 `concurrency` 之後，每個面向降低與帶進的成本：

| 面向           | 降低                                                                                     | 帶進                                                                                                   |
| -------------- | ---------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| 協作成本       | 好幾個人同時推送時，不必互相約定推送的時間來避免部署被拒收                               | 無                                                                                                     |
| 等待成本       | 同時執行的 job 數碰到上限時，其他工作早一點拿到 runner                                   | 設成排隊要等進行中的那一次跑完；設成取消，推送密集的時段要更久才有結果；設成全部排隊，等待一次一次累積 |
| 資源成本       | 自架 runner 空出機器時間，託管 runner 空出帳號共用的並行名額                             | 測試失敗時，在沒有結果的 commit 上補跑，用掉執行時間                                                   |
| 財務成本       | 按分鐘計費時跟著執行時間降低；公開 repo 使用標準的託管 runner 時沒有差別                 | 按分鐘計費時，補跑的執行時間照樣計費                                                                   |
| 可見性成本     | 部署的紅燈不再混進因重疊而被拒收的失敗                                                   | 執行被取消的那幾次推送沒有自己的測試結果；讀執行紀錄的人要分辨 cancelled 的成因                        |
| 知識成本       | 無                                                                                       | 要懂 `group` 的名稱涵蓋哪些執行、預設只留一次等待，以及鎖設在 workflow 層與 job 層的差別               |
| 重複與遺忘成本 | 部署被拒收之後不必手動重跑                                                               | 新增 workflow 時要記得寫 `concurrency`，否則它照預設各自執行                                           |
| 故障面與責任   | 同一時間只有一次部署在進行；鎖設在 workflow 層時，較舊的 commit 較晚部署完成的情形也減少 | 一次卡住的部署結束之前，後面的部署都不會開始；`group` 寫錯時，不相關的執行會互相取消或等待             |

執行時間減少多少依設定而變：前面推算的 98 次測試裡，設成取消少約四分之一，設成排隊少約八分之一，設成全部排隊沒有減少。按分鐘計費時，省下的執行時間算進財務成本，就不再算進資源成本。
