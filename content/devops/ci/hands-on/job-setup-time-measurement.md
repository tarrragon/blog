---
title: "量出 CI job 準備時間各段的佔比，並設定快取與自建映像檔：GitHub Actions 上 Playwright 測試的實測"
date: 2026-12-22
description: "CI 的 job 測試很短、準備很久，要找出時間花在下載相依套件、安裝系統套件還是還原快取，並替 GitHub Actions 設定快取或自建映像檔時，查用 API 讀步驟時間的指令、各種設定在同一個測試上量到的秒數，以及快取命中之後時間仍然省不多的成因"
weight: 1
tags: ["CI", "CD", "GitHub Actions", "cache", "container", "playwright", "cost", "hands-on"]
---

> **事件說明**：2026-12-22，在一個公開的 GitHub repo 開一條專用的實驗分支，用 GitHub 託管的 `ubuntu-24.04` 標準 runner（公開 repo 上是 4 核心、16 GB 記憶體）跑同一個 Playwright 測試，比較不同的準備方式。測試只用 Chromium，版本是 Node.js 24、Playwright 1.60.0、`actions/checkout@v6`、`actions/setup-node@v5`、`actions/cache@v4`。實驗分兩輪執行，每一種做法每輪 5 個 job；第二輪多一種「快取命中，拿掉安裝系統套件的步驟」。

這篇量出一個 CI job 的準備時間花在哪裡，再替同一個 job 設定快取與自建映像檔，比較設定前後的秒數：

- 用 GitHub 的 API 讀出每個步驟的時間，算出準備時間佔 job 的比例，以及同一個 repo 裡比例很高與很低的兩條 workflow。
- 沒有快取時，下載套件、下載瀏覽器與安裝系統套件各花多久。
- `actions/cache` 的設定步驟、哪些分支讀得到快取、快取命中之後省下與沒有省下的部分，以及命中率多高才划算。
- 安裝系統套件那一步裝了什麼、跳過它的後果、套件鏡像站（mirror）變慢時的影響，以及作業系統版本不受支援時，這一步沒有安裝任何套件而仍然顯示成功。
- 自建映像檔、推送到 GitHub Container Registry（GHCR）、在 job 裡使用它的步驟，以及下載映像檔與等待建置 job 要花的時間。
- 各種做法的秒數對照、適用的條件、對帳單的影響，以及它們降低與帶進的成本。
- 這次沒有驗到的範圍，以及實驗留下的映像檔、快取與分支怎麼清理。

自建映像檔指自己寫 Dockerfile、在 job 開始之前就建好、含相依套件的映像檔。實驗用的是 Playwright，讀步驟時間、算命中率與看帳單的方法用在別的語言與工具上也一樣。各手段的取捨、runner 的選擇、計費方式的比較、縮短測試本身的執行時間，以及自架 runner 上的預熱環境，寫在 [CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/)。

## 從步驟時間算出準備時間的佔比

準備時間是一個 job 裡花在取得程式碼、下載映像檔並啟動容器、安裝工具與相依套件、還原與存放快取的時間；建置與測試的時間屬於執行時間。GitHub 的 API 替每個步驟記錄開始與結束的時間，精確到秒，不必改 workflow 就讀得到。用 `gh auth login` 登入之後執行：

```bash
gh api "repos/<owner>/<repo>/actions/runs/<run-id>/jobs?per_page=100" \
  --jq '.jobs[] | select(.completed_at)
        | "\(.name): \((.completed_at|fromdate) - (.started_at|fromdate))s",
          (.steps[] | select(.completed_at)
           | "  \(.name): \((.completed_at|fromdate) - (.started_at|fromdate))s")'
```

`<owner>/<repo>` 填 repo 的路徑，`<run-id>` 用 `gh run list -R <owner>/<repo> -w <workflow 檔名>` 查。輸出裡沒有縮排的那一行是整個 job 的秒數，縮排的各行是它的步驟；還沒跑完的 job 與步驟不列出。公開 repo 不登入也讀得到：用 `curl` 讀 `https://api.github.com/repos/<owner>/<repo>/actions/runs/<run-id>/jobs?per_page=100`，再把同一段過濾式交給 `jq -r`；未登入的請求每小時有次數上限，反覆查詢執行狀態很快就會用完，之後回傳的內容沒有 job 資料。

下列步驟算進準備時間：

- `Set up job`、`Initialize containers`（下載映像檔並啟動容器，用到容器的 job 才有）與 checkout。
- 安裝的步驟：安裝語言的工具鏈、相依套件、瀏覽器與系統套件。
- 還原快取的步驟，以及名稱以 `Post` 開頭的步驟。`Post` 步驟在測試之後才執行，例如把快取存起來，它也是準備方式帶進的時間。

佔比是這些步驟的秒數加總，除以整個 job 的秒數。一次執行加總一次，取最近幾次執行的中位數，單次的波動才不會被當成常態。

有些工具在建置或測試的步驟裡才下載相依套件，例如 `go test` 會先下載缺少的 module 再編譯。這時步驟時間顯示準備很短、執行很長，而下載的那一段可以快取。把下載拆成獨立的步驟（Go 是 `go mod download`）再量，兩段的時間才分得開；這次沒有量這一種 job。

同一個 repo 裡，兩條 workflow 最近 5 次成功的執行，中位數如下：

| workflow                                 | 準備時間 | 整個 job | 準備時間的佔比 |
| ---------------------------------------- | -------- | -------- | -------------- |
| 文件格式檢查（編譯一個 Go 工具再掃描）   | 13 秒    | 26 秒    | 約一半         |
| 瀏覽器回歸測試（先建置整個網站再跑測試） | 23 秒    | 743 秒   | 不到 4%        |

瀏覽器回歸測試的 workflow 已經設了快取，這 5 次也都命中；時間集中在建置網站的步驟（508 到 815 秒）。準備時間就算降到零，這個 job 也只縮短不到 4%，要縮短它得改建置的步驟。

準備時間的佔比是降低準備時間最多能省下的比例，實際能省多少，要看最大的那幾個步驟在做什麼。文件格式檢查的佔比高，而它的準備時間主要是 checkout 的 3 到 6 秒與安裝 Go 的 7 到 9 秒：checkout 不能用快取省掉，安裝 Go 的 `actions/setup-go` 預設已經開著快取，所以佔比雖高，再設一份快取也省不下多少。下面用來比較的 job 屬於另一種情形：佔比高，而且最大的幾段都是每次重新下載與安裝。

## 沒有快取的基準：每一步各花多久

用來比較的測試只開一個頁面、按一次按鈕、檢查數字變成 1，執行約 2 秒，所以整個 job 幾乎都是準備時間。基準的步驟全部從頭下載：

```yaml
jobs:
  test:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@v6
      - uses: actions/setup-node@v5
        with:
          node-version: "24"
          package-manager-cache: false
      - name: Install npm packages
        run: npm ci
      - name: Install browser
        run: npx playwright install chromium
      - name: Install system deps
        run: npx playwright install-deps chromium
      - name: Test
        run: npx playwright test
```

- **`runs-on: ubuntu-24.04`**：指定 runner 的作業系統版本。常見的寫法 `ubuntu-latest` 跟著 GitHub 更換版本，適合想自動用到新版的 workflow；這裡寫死版本，兩輪的結果才能互相比較。
- **`node-version: "24"`**：填專案使用的 Node.js 版本。Playwright 1.57 到 1.59 搭配 Node.js 24.16.0 時，`playwright install` 會在下載完成之後停住，紀錄見 [CI step silent hang：時間真空才是訊號、happy log 反而是 anti-signal](/work-log/ci-silent-hang-diagnosis/)；這次用的 1.60.0 沒有遇到。
- **`package-manager-cache: false`**：關掉 `setup-node` 的自動快取。它預設是 `true`，在 `package.json` 有 `packageManager` 欄位時自動快取套件管理器的下載內容（[setup-node 的說明](https://github.com/actions/setup-node/blob/v5/README.md)）；從機制推論，這個預設適合不想自己寫快取步驟的專案，README 沒有說明用意。基準要量的是沒有快取的時間，所以關掉。
- **瀏覽器與系統套件分成兩步**：`npx playwright install --with-deps chromium` 一次做完兩件事，分開寫才看得到各自的時間。
- **`chromium`**：填 `playwright.config` 的 `projects` 用到的全部瀏覽器，例如 `chromium firefox`。設定檔列了沒有安裝的瀏覽器時，那些測試會因為找不到執行檔而失敗。後面的 Dockerfile 也有同一個值，要一起改；含 Firefox 時，自建映像檔的 job 還要多一項設定，寫在〈自建映像檔：把安裝移到 job 之前〉。

10 個 job 的中位數與範圍：

| 步驟          | 中位數  | 範圍         |
| ------------- | ------- | ------------ |
| checkout      | 4 秒    | 3 到 6 秒    |
| setup-node    | 2.5 秒  | 0 到 4 秒    |
| 安裝 npm 套件 | 2 秒    | 1 到 4 秒    |
| 下載瀏覽器    | 9 秒    | 9 到 11 秒   |
| 安裝系統套件  | 17.5 秒 | 12 到 187 秒 |
| 測試          | 2 秒    | 1 到 4 秒    |
| 整個 job      | 43.5 秒 | 31 到 212 秒 |

各步驟的中位數加起來比整個 job 的中位數少，因為表裡沒有列出 `Set up job`（1 秒）與步驟之間的空檔，而且各步驟的中位數來自不同的 job，相加不等於整個 job 的中位數。

最大的一段是安裝系統套件，其次是下載瀏覽器。`npm ci` 只花 2 秒，因為這個專案的相依套件很少（lockfile 裡約 50 個），相依套件多的專案這一段會長得多。這些秒數依專案的相依套件、runner 的機型與當時的網路而變，要用〈從步驟時間算出準備時間的佔比〉的 `gh api` 指令量自己的 job。

## 設定快取：key、分支的讀取範圍、省下的時間與命中率

`actions/cache` 依 `key` 找之前存過的目錄，找到就還原，找不到就在 job 成功結束時把目錄存起來。在安裝步驟之前加上：

```yaml
      - name: Cache npm downloads
        uses: actions/cache@v4
        with:
          path: ~/.npm
          key: npm-${{ runner.os }}-${{ hashFiles('package-lock.json') }}
      - name: Cache browser
        uses: actions/cache@v4
        with:
          path: ~/.cache/ms-playwright
          key: playwright-${{ runner.os }}-${{ hashFiles('package-lock.json') }}
```

- **`path`**：要保存的目錄，填套件管理器或工具存放下載檔的位置。在 Linux 上，`~/.npm` 是 npm 的，`~/.cache/ms-playwright` 是 Playwright 存放瀏覽器的。用別的套件管理器時，填它的下載目錄，例如 pip 用 `pip cache dir` 查得到。
- **`key`**：把 lockfile 的雜湊放進 key。lockfile 改變時 key 跟著變，舊的快取不會被拿來用，瀏覽器的版本也就跟 lockfile 裡的 Playwright 版本一致。這種 key 的代價是升級任何一個套件都會讓瀏覽器的快取失效，即使 Playwright 沒有改版；瀏覽器的 key 改放 Playwright 的版本就沒有這個代價，但要多一個步驟讀出版本（沒有實跑）。
- **`hashFiles('package-lock.json')`**：路徑從 repo 的根目錄算起。lockfile 在子目錄，或專案用 yarn、pnpm 時要換成對應的路徑。找不到檔案時 `hashFiles` 回傳空字串，key 就固定不變，而 job 照樣成功：Playwright 改版之後，每個 job 都還原一份用不到的舊瀏覽器，再下載一次新的（從機制推論，沒有實跑）。從外面看得到的跡象是還原顯示命中，下載瀏覽器的步驟卻沒有降到 1 秒左右。
- **`runner.os`**：在每一個 Ubuntu 版本上的值都是 `Linux`，也不分 x64 與 arm64。Playwright 的 Firefox 與 WebKit 依 Ubuntu 版本下載不同的檔案，所以同一個 repo 混用幾種 runner 時，key 要另外加上 `${{ runner.arch }}` 與作業系統的版本，否則可能還原到在這台 runner 上啟動不了的瀏覽器（從 Playwright 的原始碼推論，沒有實跑）。只在一種 runner 上跑時沒有差別。
- **`restore-keys`**：這裡沒有寫的選填欄位，填 key 的前綴，key 沒有命中時改還原前綴相同的舊快取。不寫時，lockfile 一改就從頭下載。寫了之後，`npm ci` 可以沿用 npm 那一份裡沒變的套件，只補下載新的，而舊版的套件會留在快取裡越積越多（從機制推論）。瀏覽器那一份在 Playwright 改版時省不到下載：`playwright install` 會先刪掉還原回來、已經沒有套件在用的舊版，再下載新版（[Browsers](https://playwright.dev/docs/browsers) 的〈Stale browser removal〉），所以只是多花一次還原。這次沒有量加上它的結果。

安裝步驟照樣保留：快取命中時，`playwright install` 發現瀏覽器已經在目錄裡，約 1 秒就結束；沒有命中時，由它下載。npm 那一份也可以不寫 `actions/cache` 的步驟，改在 `setup-node` 加 `cache: "npm"`，由它保存同一個目錄；這次分開寫，是為了讓還原與存檔各自成為看得到時間的步驟。

沒有命中而 job 成功結束的執行都會存快取，存下來的快取由哪些執行讀得到，跟觸發的方式與分支有關（[Dependency caching](https://docs.github.com/en/actions/reference/workflows-and-actions/dependency-caching)）：

- **在一條分支上觸發的執行存的**：同一條分支之後的執行讀得到，其他分支的執行讀不到。預設分支是例外，它的快取每條分支與每個 pull request 的執行都讀得到。pull request 觸發的執行另外讀得到它的目標分支的快取，目標分支不是預設分支時也一樣。
- **由 pull request 觸發的執行存的**：只有同一個 pull request 之後的執行讀得到，合併之後在預設分支上的執行也讀不到。

所以 workflow 只在 `pull_request` 觸發時，預設分支上沒有快取，每個新的 pull request 第一次執行都不會命中。在 `on` 加上對預設分支的 `push`，預設分支上的執行就會存一份，給新分支與新的 pull request 還原。

實驗用的 key 另外帶了執行編號與 job 的編號，避免讀到既有的快取；上面的寫法是平常使用的版本。10 個 job 的中位數如下：

| 步驟                                    | 沒有快取 | 第一次建立快取 | 快取命中 |
| --------------------------------------- | -------- | -------------- | -------- |
| 還原 npm 套件與 Playwright 瀏覽器的檔案 | 沒有     | 不到 1 秒      | 4 秒     |
| 安裝 npm 套件                           | 2 秒     | 2 秒           | 1.5 秒   |
| 下載瀏覽器                              | 9 秒     | 10.5 秒        | 1 秒     |
| 安裝系統套件                            | 17.5 秒  | 17 秒          | 16 秒    |
| 存快取                                  | 沒有     | 約 5 秒        | 沒有     |
| 整個 job                                | 43.5 秒  | 45.5 秒        | 33.5 秒  |

快取實際省下的時間要從它作用到的步驟算，也就是還原、安裝 npm 套件與下載瀏覽器這三列。算法是先在每個 job 裡把這三步加總，再取 10 個 job 的中位數，所以結果跟表裡三列的中位數相加略有出入。沒有快取時是 11.5 秒，快取命中時是 7 秒，省下 4.5 秒。

整個 job 的中位數差了 10 秒，比 4.5 秒多出來的部分在快取作用不到的步驟上：安裝系統套件與 checkout 的中位數各少 1.5 秒，setup-node 少 1 秒，屬於每次執行之間的波動。分開看實驗的兩輪也看得到這個波動：第一輪沒有快取與快取命中的中位數是 45 秒與 32 秒，第二輪兩種都是 35 秒。只算作用到的步驟時，兩輪省下的是 6 秒與 3 秒，所以 4.5 秒是這次的估計值，不是固定的數字。

省下的時間不多，是因為還原同樣要下載再解壓縮。Playwright 瀏覽器的檔案存成快取有 259 MB，光還原這一份就要 3.5 秒左右，換掉的是下載瀏覽器的 9 秒。npm 的快取只有約 5 MB，安裝少了約 0.5 秒，還原卻要約 1 秒，合起來沒有省下，所以相依套件像這次這麼少時，只設瀏覽器那一份就夠。Playwright 的文件也寫明不建議快取瀏覽器，理由是還原的時間跟下載差不多，而且系統套件無法快取（[Continuous Integration](https://playwright.dev/docs/ci#caching-browsers)）。這次量到的還原比下載快幾秒，但最大的一段，也就是安裝系統套件，沒有變。

相依套件多的專案要自己量快取省下多少，因為快取 `~/.npm` 省下的只有下載，`npm ci` 解壓縮與寫入 `node_modules` 的時間照樣要花。設好快取之後跑兩次，拿第二次還原加安裝的秒數，跟沒有快取時安裝的秒數比較，差距就是快取省下的時間；差距小有兩種成因，還原跟下載差不多久，或時間主要花在解壓縮與寫入，兩種情形快取都幫不上忙。

快取沒有命中時，job 照樣下載，還多花約 5 秒存檔，所以划不划算取決於命中率。平均每個 job 省下的時間，是命中率乘上命中時省下的秒數，減去沒有命中的比率乘上存檔的秒數。

令這個值等於零，得到損益兩平的命中率：存檔的秒數 ÷（存檔的秒數 + 命中時省下的秒數）。這次是 5 ÷（5 + 4.5），約 53%；分別代入兩輪省下的 6 秒與 3 秒，是約 45% 與 63%。實際的命中率比它高，快取才省時間。

快取設好並跑過一段時間之後，命中率從步驟的紀錄數得出來：`gh run view <run-id> -R <owner>/<repo> --log` 的輸出裡，還原快取的步驟印出 `Cache restored from key` 是命中，印出 `Cache not found for input keys` 是沒有命中。設了 `restore-keys` 時，還原到前綴相同的舊快取也印前一行，要再比對印出的 key 跟這次的 key 是否相同，不同的不算命中。

還沒設快取時，可以拿最近幾十次執行估算，數出下列幾種執行，它們都不會命中，其餘的才算命中：

- **預設分支上沒有快取時，每個新的 pull request 的第一次執行**：workflow 只在 `pull_request` 觸發時屬於這一種，加上對預設分支的 `push` 之後就不算。
- **lockfile 改過之後的第一次執行**：同一次改動在 pull request 上有一次沒有命中，合併之後在預設分支上執行時又有一次。lockfile 每天改好幾次的 repo，命中率因此比很少改的 repo 低。
- **前一次沒有存成快取的執行**：job 失敗或被取消時不會存檔，下一次仍然沒有快取可以還原。
- **距離上一次讀取超過 7 天的執行**：GitHub 移除超過 7 天沒有被讀取的快取，所以間隔超過一週才跑一次的 workflow 每次都不會命中，還要多花存檔的時間。repo 的快取總量超過上限（預設 10 GB）時，GitHub 也先移除最久沒有讀取的。

## 安裝系統套件：裝了什麼、跳過的後果、鏡像站的影響與不受支援的作業系統

`playwright install-deps` 用 apt 把瀏覽器需要的函式庫與字型裝進系統目錄。這些檔案散在 `/usr` 底下，又登記在套件管理器的資料庫裡，所以沒有一個目錄可以直接交給 `actions/cache`。

從 job 的紀錄看得到，這一步更新 apt 的套件清單（下載 14.8 MB）、下載 22.7 MB 的套件，再逐一安裝。在 `ubuntu-24.04` 的 runner 上替 Chromium 安裝時，它新裝 9 個套件、升級 13 個。新裝的全部是字型與字型工具；升級的（dbus、cups、pango 等函式庫）runner 上原本就有舊一點的版本。

跑過這一步的 30 個 job 裡，有一個花了 187 秒，是第二輪沒有快取的其中一個。那個 job 從 apt 鏡像站下載的速度只有約 200 kB/s，清單與套件合計 37.5 MB 花了將近三分鐘，其他 job 只要一兩秒。job 每次都從外部鏡像站下載時，它的時間會跟著鏡像站的狀況變動，而重跑同一個 job 可能就恢復正常。

Chromium 需要的函式庫既然已經在 runner 上，第二輪加了一組快取命中、而且拿掉 `install-deps` 的 job，另外在第二輪的 job 裡用 `fc-list :lang=ja | wc -l` 與 `fc-list :lang=zh-tw | wc -l` 計算支援日文與繁體中文的字型：

| 做法                        | 整個 job（中位數） | 測試結果         | 日文字型（第二輪） | 繁體中文字型（第二輪） |
| --------------------------- | ------------------ | ---------------- | ------------------ | ---------------------- |
| 快取命中，保留 install-deps | 33.5 秒            | 10 個 job 都通過 | 10                 | 7                      |
| 快取命中，拿掉 install-deps | 19 秒              | 5 個 job 都通過  | 0                  | 0                      |

拿掉這一步省下的時間比快取還多，代價是 runner 上沒有中文與日文字型。測試只檢查按鈕與數字時沒有影響；測試會比對截圖、量文字寬度或產生 PDF 時，瀏覽器可能把中文字顯示成缺字的方框，或換成寬度不同的替代字型，結果就跟使用者看到的不同（這次只計算字型的數量，沒有比較截圖；截圖比對的差異閾值怎麼設，在 [螢幕截圖比對](/testing/04-ui-automation/visual-regression/) 的〈Diff 閾值設定〉）。只缺中文字型時，也可以改成只裝一套字型，例如 `sudo apt-get update && sudo apt-get install -y fonts-wqy-zenhei`，略過 `install-deps` 附帶的升級；它仍然要連到 apt 鏡像站，這種寫法沒有實跑。

函式庫齊全只在 Chromium、這個版本的 Playwright 與 runner 映像檔上確認過；runner 映像檔是 GitHub 替託管 runner 準備的作業系統與預裝軟體，跟下文的自建映像檔是兩回事。換成 Firefox 或 WebKit，或任一邊更新之後，瀏覽器可能因為缺少函式庫而啟動失敗；這時測試的步驟會失敗並印出缺少的函式庫，補回 `install-deps` 就恢復。

作業系統的版本也會改變這一步的行為。同一個 repo 平常的回歸測試用 `ubuntu-latest`，當時指到 `ubuntu-26.04`，這一步在 1 秒內結束，紀錄裡是：

```text
BEWARE: your OS is not officially supported by Playwright; installing dependencies for ubuntu26.04-x64 as a fallback.
Cannot install dependencies for ubuntu26.04-x64 with Playwright 1.60.0!
```

這一步沒有安裝任何套件，而步驟仍然顯示成功，後面的測試靠 runner 上既有的函式庫照常通過。所以安裝步驟突然變快時，一種成因是它沒有安裝任何套件，紀錄裡的 `Cannot install dependencies` 就屬於這一種。這也影響時間的比較：兩條 workflow 的 `Set up job` 步驟印出的 runner 映像檔不是同一個版本時，安裝步驟的秒數差距可能來自其中一條沒有安裝任何套件，跟準備方式無關。

## 自建映像檔：把安裝移到 job 之前

自建映像檔的做法，是在建置映像檔時就裝好 npm 套件、瀏覽器與系統套件，測試的 job 只要下載映像檔。Dockerfile 放在 `ci/Dockerfile`：

```dockerfile
FROM node:24-bookworm-slim

LABEL org.opencontainers.image.source=https://github.com/<owner>/<repo>

ENV PLAYWRIGHT_BROWSERS_PATH=/ms-playwright

RUN apt-get update \
  && apt-get install -y --no-install-recommends git ca-certificates \
  && rm -rf /var/lib/apt/lists/*

WORKDIR /opt/deps
COPY package.json package-lock.json ./
RUN npm ci && npm cache clean --force
RUN npx playwright install --with-deps chromium \
  && rm -rf /var/lib/apt/lists/*
```

實跑過的只有這份 Dockerfile 與後面的 YAML 本身（YAML 裡沒有執行到的兩行，寫在 YAML 的說明之後）。下面兩份說明寫到省略某項設定、換一種寫法或預設值適合哪一種用法時，都沒有實跑：附了官方文件連結的依文件，標明讀原始碼的依原始碼，其餘從機制推論。

- **`FROM node:24-bookworm-slim`**：基底映像檔。`24` 填專案使用的 Node.js 版本；`bookworm` 是 Debian 12，跟前面量測的 Ubuntu 24.04 不是同一個作業系統；`slim` 只含執行 Node.js 需要的套件，映像檔比較小。這個 tag 只固定 Node.js 的主版本與 Debian 的版本，官方更新時會重新推送同名的映像檔（見 [Image Tag Pinning](/linux/dotfile/knowledge-cards/image-tag-pinning/)）。這次用它建置時，Playwright 裝好了系統套件；換成別的基底時，要確認 Playwright 支援那個作業系統，否則 `--with-deps` 會跟 `install-deps` 在 `ubuntu-26.04` 上一樣，沒有安裝系統套件而步驟仍然成功。
- **`LABEL org.opencontainers.image.source`**：把映像檔連到 `<owner>/<repo>`。由這個 repo 的 workflow 第一次推送時，GitHub 會自動連結；從自己的電腦推送的映像檔要靠這個標籤才會連結（[Working with the Container registry](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)）。同名的映像檔以前推送過、又沒有連到這個 repo 時，workflow 的 `GITHUB_TOKEN` 沒有權限推送，要先在那個映像檔的 Packages 設定頁連結。
- **`PLAYWRIGHT_BROWSERS_PATH`**：瀏覽器的存放位置。預設在執行者的家目錄底下，適合安裝與執行都是同一個使用者的機器。GitHub Actions 在容器裡執行步驟時會把 `HOME` 換成另一個目錄，Playwright 在新的 `HOME` 底下找不到建置時安裝的瀏覽器，所以固定在 `/ms-playwright`。
- **`git`**：`slim` 的映像檔沒有附。checkout 找不到 git 時改用 REST API 下載檔案，拿到的目錄不是 git repo，後面要用 git 指令的步驟就會失敗（[actions/checkout 的說明](https://github.com/actions/checkout/blob/v6/README.md)），所以先裝好。
- **`/opt/deps`**：放 `node_modules` 的目錄。它不放在工作目錄，因為 job 開始時工作目錄會被換成 checkout 出來的內容；測試的 job 用 `ln -s` 在工作目錄建一個指向它的符號連結，`npx playwright` 才找得到套件。
- **`npm ci`**：會執行專案自己的 `postinstall` 與 `prepare`，而這時映像檔裡只有 `package.json` 與 lockfile。這兩個 script 用到原始碼時建置會失敗，要多 `COPY` 它們需要的檔案，或在用不到這些 script 時加 `--ignore-scripts`。
- **`--no-install-recommends`、`npm cache clean` 與刪除 `/var/lib/apt/lists`**：不裝建議套件、刪掉安裝用的暫存檔，讓映像檔小一點；拿掉也能執行，只是每個 job 要多下載一些。

建置的 job 用 lockfile 與 Dockerfile 的雜湊當映像檔的 tag。這兩個檔案都沒變時 tag 已經存在，就跳過建置；lockfile 一改，tag 跟著變，測試不會跑在舊的相依套件上。這個 tag 是輸入檔的雜湊，不是映像檔內容的雜湊，所以同一個 tag 重建之後內容可能不同。

建置與測試兩個 job 寫成這樣：

```yaml
permissions:
  contents: read

env:
  IMAGE: ghcr.io/${{ github.repository_owner }}/ci-playwright

jobs:
  build-image:
    runs-on: ubuntu-24.04
    permissions:
      contents: read
      packages: write
    outputs:
      tag: ${{ steps.tag.outputs.tag }}
    steps:
      - uses: actions/checkout@v6
      - id: tag
        run: echo "tag=${{ hashFiles('package-lock.json', 'ci/Dockerfile') }}" >> "$GITHUB_OUTPUT"
      - run: echo "${{ github.token }}" | docker login ghcr.io -u "${{ github.actor }}" --password-stdin
      - name: Build and push when the tag is new
        run: |
          ref="$IMAGE:${{ steps.tag.outputs.tag }}"
          if ! docker manifest inspect "$ref" > /dev/null; then
            docker build -f ci/Dockerfile -t "$ref" .
            docker push "$ref"
          fi

  test:
    needs: build-image
    runs-on: ubuntu-24.04
    permissions:
      contents: read
      packages: read
    container:
      image: ghcr.io/${{ github.repository_owner }}/ci-playwright:${{ needs.build-image.outputs.tag }}
      credentials:
        username: ${{ github.actor }}
        password: ${{ github.token }}
      options: --ipc=host
    steps:
      - uses: actions/checkout@v6
      - run: ln -s /opt/deps/node_modules node_modules
      - run: npx playwright test
```

- **`container`**：讓這個 job 的步驟都在 `image` 指定的映像檔裡執行。Node.js、npm 套件、瀏覽器與系統套件都已經在映像檔裡，所以測試的 job 沒有 `setup-node` 與安裝的步驟，runner 改在 `Initialize containers` 那一步下載映像檔。
- **`outputs` 與 `needs`**：把 tag 從建置的 job 傳給測試的 job。建置的 job 把 tag 寫進 `$GITHUB_OUTPUT`，再列在 `outputs`；測試的 job 用 `needs` 等它結束，從 `needs.build-image.outputs.tag` 讀到同一個值。
- **建置失敗時的必要檢查**：`build-image` 失敗時，`needs` 它的測試 job 會被略過，而 GitHub 的必要檢查把略過（skipped）當成可以合併的狀態（[Troubleshooting required status checks](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/collaborating-on-repositories-with-code-quality-features/troubleshooting-required-status-checks)）。只把測試的 job 設成必要檢查時，沒有跑過測試的 pull request 仍然可以合併；`build-image` 也列進必要檢查，它的失敗才會擋下合併。必要檢查與 `needs` 各自管什麼，在 [CI gate 與 workflow 邊界](/devops/ci/ci-gate-workflow-boundary/)。
- **`ci-playwright`**：自己取的映像檔名稱，可以改。它寫在 `IMAGE` 與 `container.image` 兩處，因為 `container.image` 讀不到 workflow 的 `env`；兩處要一致，否則測試的 job 會去下載不存在的映像檔。
- **`github.repository_owner`**：映像檔的名稱只接受小寫字母，這次的帳號名稱全是小寫。帳號或組織的名稱含大寫字母時，`docker build` 會回報名稱必須是小寫而失敗，要把兩處都換成寫死的小寫名稱。
- **`permissions`**：`GITHUB_TOKEN` 的權限。不寫時取自 repo 或組織的設定（Settings 的 Actions 頁），適合讓管理者在一處統一規定的組織。寫了之後，沒列出的項目都沒有權限，所以推送的 job 要列出 `packages: write`，下載的 job 要列出 `packages: read`。寫在最上層的那一段套用到同一個檔案的每個 job，貼進既有的 workflow 時，其他 job 用到的權限要補回去。
- **fork 送來的 pull request**：`GITHUB_TOKEN` 通常只有讀取權限。這種 pull request 改了 lockfile 或 Dockerfile 時，新的 tag 推送不上去，測試的 job 也跟著不執行。repo 接受外部貢獻時，維護者要替這種情形保留一條不用自建映像檔的測試路徑。
- **`credentials`**：下載映像檔用的帳號與權杖。映像檔在 `ghcr.io` 而省略這一段時，GitHub 託管的 runner 會自己用這個 job 的 `GITHUB_TOKEN` 登入（讀 runner 的原始碼得知）；映像檔放在其他需要登入的映像檔倉庫（registry）時，省略會讓 `Initialize containers` 那一步失敗。
- **`--ipc=host`**：讓容器使用主機的共享記憶體。Docker 預設替每個容器分開一小塊，適合需要互相隔離的服務；Playwright 的文件建議用 Chromium 時加上這個選項，否則瀏覽器可能因為記憶體不足而崩潰（[Docker](https://playwright.dev/docs/docker)）。
- **測試包含 Firefox 時**：容器裡的步驟以 root 執行，而 GitHub Actions 換上的 `HOME` 目錄屬於另一個使用者，Firefox 會因此拒絕啟動。Playwright 會印出 `Firefox is unable to launch if the $HOME folder isn't owned by the current user`，並建議在測試的步驟加上環境變數 `HOME: /root`（讀 Playwright 1.60.0 的原始碼得知）。

量秒數用的 workflow 把檢查、建置與推送寫成三個步驟：第一輪建置花 37 秒、推送 42 秒，連同 checkout 等步驟，整個建置 job 是 90 秒；第二輪 tag 已經存在，建置 job 花 13 秒。這幾個秒數各只量到一次。

上面的 YAML 把三個步驟併成一個，併完之後只在映像檔已經存在時跑過一次：建置 job 花 7 秒，從它開始到測試完成是 36 秒，測試通過。併在一起的 `docker build` 與 `docker push` 兩行因此還沒有執行過。

映像檔壓縮後 531 MB。使用它的 10 個 job，`Initialize containers` 的中位數是 19 秒，範圍 15 到 22 秒；整個 job 的中位數是 26.5 秒，範圍 23 到 31 秒。

自建映像檔省下的時間用跟快取相同的算法，從它取代的步驟算。沒有快取的 10 個 job，先在每個 job 裡把 setup-node、安裝 npm 套件、下載瀏覽器與安裝系統套件加總，再取中位數，是 32.5 秒；這四步換成 `Initialize containers` 的 19 秒，省下 13.5 秒。兩輪分開算是 14 秒與 7 秒。整個 job 的中位數差 17 秒（43.5 減 26.5），其中也含每次執行之間的波動。

測試的 job 要等 `build-image` 結束才開始，所以人等待的時間要從建置 job 開始算起。映像檔已經存在的第二輪，從建置 job 開始到 5 個測試 job 各自結束，中位數是 41 秒，範圍 38 到 46 秒。同樣在第二輪，沒有快取與快取命中的中位數都是 35 秒，所以自建映像檔讓測試的 job 變短，人等的時間反而多了 6 秒。這時沒有別的 job 在排隊，兩個 job 之間只隔約 2 秒；帳號同時進行的 job 數碰到上限時，測試的 job 要再排一次隊。第一輪要先建置映像檔，從建置 job 開始到 5 個測試 job 各自結束的中位數是 122 秒。

把建置移到另一條 workflow，測試的 job 就不必等它，等待預期接近測試 job 的 26.5 秒。代價是 tag 不再自動對應 lockfile：`container.image` 不能用 `hashFiles`（[Contexts reference](https://docs.github.com/en/actions/reference/workflows-and-actions/contexts) 的可用範圍表），tag 要寫在測試的 workflow 或 repo 的變數裡，重建映像檔之後由人或流程更新。lockfile 改了而它沒有跟著改時，測試會跑在舊的相依套件上，而且照常顯示結果。若另外加一個 job 計算雜湊、把 tag 傳給測試的 job，又會多等一個跟現在差不多久的 job。這些寫法都沒有實跑。

## 各做法的秒數、適用條件與計費

「開始到測試完成」從第一個 job 開始算到測試 job 結束；只有一個 job 的做法，它就是整個 job 的時間。自建映像檔的兩個值各來自一輪，跟同一輪的其他做法才能直接比較：沒有快取的中位數，第一輪是 45 秒，第二輪是 35 秒。

| 做法                        | 測試 job 中位數 | 範圍         | job 數 | 開始到測試完成（中位數）                                           |
| --------------------------- | --------------- | ------------ | ------ | ------------------------------------------------------------------ |
| 沒有快取                    | 43.5 秒         | 31 到 212 秒 | 10     | 43.5 秒                                                            |
| 第一次建立快取              | 45.5 秒         | 36 到 72 秒  | 10     | 45.5 秒                                                            |
| 快取命中                    | 33.5 秒         | 27 到 55 秒  | 10     | 33.5 秒                                                            |
| 自建映像檔                  | 26.5 秒         | 23 到 31 秒  | 10     | 第二輪映像檔已存在 41 秒，第一輪要先建置 122 秒（各 5 個測試 job） |
| 快取命中，拿掉 install-deps | 19 秒           | 16 到 23 秒  | 5      | 19 秒                                                              |

這組數字量自測試只跑 2 秒的 job。自建映像檔讓測試的 job 省下 13.5 秒，在這裡約三成；測試要跑十分鐘的 job 同樣省下 13.5 秒，比例只有 2% 左右。各做法適用的條件是：

- **下載與安裝的內容有測試用不到的部分時**，先減少它，不必維護快取或映像檔。`npx playwright install --only-shell chromium` 只下載無介面模式用的 headless shell，略過完整的 Chromium（[Browsers](https://playwright.dev/docs/browsers)），適合只用無介面模式、而且設定檔沒有指定 `channel` 的測試；快取要存的內容也跟著變小。這次沒有實跑。
- **最大的一段是下載檔案，而且那些檔案都放在一個目錄裡時**（例如瀏覽器的執行檔），快取有效，前提是還原比重新下載快，而且命中率高到足以抵過沒有命中時的存檔時間。
- **最大的一段是把相依套件解壓縮並寫進安裝目錄時**，快取下載目錄幫助有限，自建映像檔才把這一段移到 job 之前。
- **最大的一段是安裝系統套件時**，`actions/cache` 不能直接處理。runner 上已經有需要的函式庫、測試也不依賴 runner 上缺少的套件（例如這次的字型）時，拿掉安裝的步驟最快，也不必多維護一個映像檔。
- **安裝的步驟很久、又不能拿掉時**，自建映像檔才縮短等待。建置的 job 留在同一條 workflow 時，成立的條件是測試的 job 省下的時間大於等建置 job 的時間。這次映像檔已存在的第二輪省下約 7 秒、多等約 15 秒，所以沒有縮短；安裝要花好幾分鐘的 job，結果可能相反。lockfile 每改一次，都要另外多等一次建置。
- **不想等建置，也不想自己維護 Dockerfile 時**，可以改用 Playwright 官方的映像檔 `mcr.microsoft.com/playwright`：它已經裝好瀏覽器與系統套件，不必等建置，tag 要跟專案的 Playwright 版本一致，升級 Playwright 時要一起改，沒改時測試會找不到瀏覽器的執行檔（[Docker](https://playwright.dev/docs/docker)）。專案的 npm 套件不在官方映像檔裡，所以測試的 job 要拿掉 `ln -s` 那一步，改跑 `npm ci`。這種寫法沒有實跑，也沒有量下載的時間。
- **不希望測試受 apt 鏡像站影響時**，自建映像檔讓測試的 job 不再連到鏡像站，只有重建映像檔時才會連。30 個跑過 `install-deps` 的 job 裡有一個花了 187 秒，10 個使用映像檔的 job 沒有這麼慢的；數量太少，不足以比較兩者變慢的頻率。這個判斷的依據是測試的 job 不再連到 apt 鏡像站，改成依賴 GHCR。
- **測試的結果要在每次執行都一致時**，例如比對截圖，自建映像檔的好處跟省下多少秒無關：映像檔沒有重建時，每次執行用的作業系統、字型與瀏覽器都是同一個版本。重建之後就不保證：一個 pull request 升級了跟畫面無關的套件，lockfile 改變使映像檔重建，重建時 `node:24-bookworm-slim` 與 apt 的字型套件可能已經是新版，截圖就在沒有改畫面的 pull request 上比對失敗。`FROM` 改用基底映像檔的 digest（內容的雜湊，見 [Image Digest](/devops/ci/knowledge-cards/image-digest/)），apt 套件另外指定版本，重建之後的差異才會變小（沒有實跑）。
- **需要基底映像檔的安全更新時**，維護者要自己安排重建：tag 只跟 lockfile 與 Dockerfile 有關，基底映像檔更新時 tag 不變，映像檔不會重建。只替這條 workflow 加排程也不會重建，因為 tag 已經存在就跳過建置。重建會換掉字型與系統套件，跟上一項要求的一致互相抵觸，兩者都需要時，重建之後要重新產生截圖的基準。
- **準備時間只佔 job 的一小部分時**，這些做法都省不了多少，要處理的是執行時間。[CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈換大機器：核心數、單價與執行時間〉寫了換核心數較多的機器在什麼條件下划算，〈排隊：同時進行的 job 數與 runner 數〉寫了拆分測試省下的等待與多付的準備時間。

維護快取或映像檔划算的條件，是每次執行少等的秒數乘上每月的執行次數，大於每月維護它的工時。維護的工時包括調整 key 或 Dockerfile、更新基底映像檔、清理舊的 tag，以及排查它們造成的失敗。少等的秒數這樣算：

- **快取**：用算進命中率之後的平均值，也就是〈設定快取：key、分支的讀取範圍、省下的時間與命中率〉那條公式的結果。
- **自建映像檔**：測試的 job 省下的秒數，減去等建置 job 的秒數。映像檔已存在的執行與要重建的執行各算一次，再依次數加權平均。這次映像檔已存在的第二輪是 7 減 15，多等約 8 秒；要重建的第一輪是 14 減 93，多等約 79 秒。〈自建映像檔：把安裝移到 job 之前〉寫的多 6 秒是拿第二輪整個 job 的中位數相減，含跟做法無關的波動，所以跟 8 秒不同。
- **兩者都一樣的前提**：這個 job 是同一個 pull request 裡最晚結束的檢查，而且等的人這段時間做不了別的事。〈從步驟時間算出準備時間的佔比〉的兩條 workflow 同時跑時，26 秒的文件格式檢查縮短幾秒，pull request 仍然要等 743 秒的回歸測試，少等的是 0 秒。

[CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈選 runner 配置時要查的變數〉以自架 runner 上的預熱環境為例，示範了這個比較怎麼做。

帳單依進位後的分鐘數計算：GitHub 計費時，把每個 job 在託管 runner 上的時間各自進位到整分鐘（[Actions runner pricing](https://docs.github.com/en/billing/reference/actions-runner-pricing)）。比較兩種做法的費用時，把一次執行裡每個 job 進位後的分鐘數加總再比。公開 repo 使用標準 runner 不計費（[GitHub Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions)），所以這次的實驗沒有產生費用。

私有 repo 的標準 runner 要計費，規格也比較低：同樣是 `ubuntu-24.04`，私有 repo 上是 2 核心、8 GB 記憶體（[GitHub-hosted runners](https://docs.github.com/en/actions/reference/runners/github-hosted-runners)），秒數要在自己的 repo 上重量。費用往哪一邊變，看測試的 job 有多長：

- **測試的 job 本來就不到一分鐘時**：快取不改變帳單，仍然是 1 分鐘；自建映像檔多一個建置的 job，每次多算 1 分鐘，重建的那一次可能更多。
- **測試的 job 有好幾分鐘時**：兩種做法都可能讓帳單下降。例如測試的 job 從 9 分鐘降到 6 分鐘，加上建置的 job 1 分鐘，合計從 9 分鐘降到 7 分鐘（示意的數字）。

## 快取與自建映像檔降低與帶進的成本

各面向的定義在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈成本的面向〉。表裡的秒數跟沒有快取的做法比較；拿掉 `install-deps` 不帶進要維護的檔案，它的代價是缺少字型與更新之後可能啟動失敗，寫在〈安裝系統套件：裝了什麼、跳過的後果、鏡像站的影響與不受支援的作業系統〉：

| 面向           | 快取                                                                                      | 自建映像檔                                                                                                                                                                                                                                |
| -------------- | ----------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 知識成本       | 帶進：要懂 key、分支的讀取範圍與命中率                                                    | 帶進：要懂 Dockerfile、GHCR 的權限與容器裡的 `HOME`                                                                                                                                                                                       |
| 重複與遺忘成本 | 幾乎沒有：key 跟著 lockfile 變，不必人工更新                                              | 帶進：基底映像檔要有人更新，否則沒有安全更新；舊的 tag 要有人清理，否則一直留在 GHCR                                                                                                                                                      |
| 可見性成本     | 帶進：要看步驟紀錄才知道是否命中                                                          | 帶進：實際裝了哪些套件與版本，要進映像檔裡查                                                                                                                                                                                              |
| 等待成本       | 降低：命中時省下約 4.5 秒。帶進：沒有命中時多花約 5 秒存檔                                | 降低：測試的 job 省下約 13.5 秒。帶進：等建置的 job，映像檔已存在時約 15 秒（建置 13 秒加兩個 job 的間隔 2 秒），要重建時約 93 秒（建置 90 秒加間隔 3 秒）                                                                                |
| 資源成本       | 帶進：每一份約 264 MB（瀏覽器 259 MB 加 npm 約 5 MB），佔用 repo 的快取上限（預設 10 GB） | 帶進：每一個 tag 約 531 MB                                                                                                                                                                                                                |
| 財務成本       | 降低：私有 repo 上 job 進位後的分鐘數變少時，帳單下降；不變時沒有影響                     | 帶進：私有 repo 每次多算一個建置 job 的分鐘數。降低：測試的 job 進位後少掉的分鐘數比它多時，帳單下降。GHCR 的儲存與流量目前免費（[GitHub Packages billing](https://docs.github.com/en/billing/concepts/product-billing/github-packages)） |
| 協作成本       | 不適用：不改變多人同時修改同一份檔案的情形                                                | 不適用：理由同左                                                                                                                                                                                                                          |
| 故障面與責任   | 快取遺失時退回下載，job 照樣完成；`install-deps` 仍然依賴 apt 鏡像站，跟沒有快取時相同    | 降低：測試的 job 不再依賴 apt 鏡像站，重建時仍然依賴。帶進：GHCR 連不上或權限設錯時，用到這個映像檔的測試都不能跑                                                                                                                         |

## 沒有驗到的範圍：其他瀏覽器、相依套件多的專案、私有 repo 與替代寫法

- **Firefox 與 WebKit**：實驗只用 Chromium。其他瀏覽器的下載時間、需要的系統套件，以及在自建映像檔裡的設定都沒有實跑。
- **私有 repo 的 runner**：秒數都量自公開 repo 的 4 核心 runner。
- **相依套件很多的專案**：這個專案的 `npm ci` 只花 2 秒，npm 快取的效果看不出來。
- **替代寫法**：前面各節標明沒有實跑的寫法，例如官方映像檔、建置移到另一條 workflow 與 `--only-shell`，結果依文件或機制推論，省下的秒數都沒有量。

## 清理實驗留下的映像檔、快取與分支

實驗留下 GHCR 上的映像檔、repo 的快取與遠端分支。下面用 `gh api` 列出映像檔，登入的權杖要有 `read:packages` 權限，`gh auth login` 預設不含這一項，先用 `gh auth refresh -s read:packages` 補上。列出快取與映像檔，確認之後才刪：

```bash
gh cache list -R <owner>/<repo> --ref refs/heads/<實驗分支>
gh cache list -R <owner>/<repo> --ref refs/pull/<PR 編號>/merge
gh api "users/<owner>/packages/container/<映像檔名稱>/versions" --jq '.[] | "\(.id) \(.metadata.container.tags)"'
```

```bash
gh cache delete <快取的 id> -R <owner>/<repo>
git push origin --delete <實驗分支>
```

兩條 `gh cache list` 的差別在 workflow 的觸發方式：由 `push` 觸發的執行，快取存在分支底下；由 `pull_request` 觸發的，存在那個 pull request 的 merge ref 底下，用分支名稱列不出來。`<快取的 id>` 是 `gh cache list` 輸出的第一欄。`<映像檔名稱>` 是 workflow 裡 `ci-playwright` 那個位置的名稱；repo 屬於組織時，`users` 換成 `orgs`。

映像檔在網頁上刪除：repo 首頁右側的 Packages 點進那個映像檔，再進 Package settings，不需要另外的權杖權限。快取放著不刪時，超過 7 天沒有被讀取就會由 GitHub 移除；映像檔沒有這種期限。
