---
title: "量出 CI job 準備時間各段的佔比，並設定快取與預建映像檔：GitHub Actions 上 Playwright 測試的實測"
date: 2026-12-22
draft: true
description: "CI 的 job 測試很短、準備很久，要找出時間花在下載相依套件、安裝系統套件還是還原快取，並替 GitHub Actions 設定快取或自建映像檔時，查用 API 讀步驟時間的指令、各種設定在同一個測試上量到的秒數，以及快取命中之後時間仍然省不多的成因"
weight: 1
tags: ["ci-cd", "github-actions", "cache", "container", "playwright", "cost", "hands-on"]
---

> **事件說明**：2026-12-22，在一個公開的 GitHub repo 開一條專用的實驗分支，用 GitHub 託管的 `ubuntu-24.04` runner 跑同一個 Playwright 測試，比較不同的準備方式。版本是 Node.js 24、Playwright 1.60.0、`actions/checkout@v6`、`actions/setup-node@v5`、`actions/cache@v4`。實驗分兩輪執行，每一種做法每輪 5 個 job。

這篇量出一個 CI job 在測試開始之前的時間花在哪裡，再替同一個 job 設定快取與預建映像檔，比較設定前後的秒數：

- 用 GitHub 的 API 讀出每個步驟的時間，算出準備時間佔 job 的比例，以及同一個 repo 裡比例很高與很低的兩條 workflow。
- 沒有快取時，下載套件、下載瀏覽器與安裝系統套件各花多久。
- `actions/cache` 的設定步驟，以及快取命中之後省下與沒有省下的部分。
- 安裝系統套件那一步裝了什麼、跳過它的後果，以及套件鏡像站變慢時的影響。
- 自建映像檔、推送到 GitHub Container Registry（GHCR）、在 job 裡使用它的步驟，以及下載映像檔要花的時間。
- 各種做法的秒數對照、適用的條件，以及它們降低與帶進的成本。

各手段的取捨、runner 的選擇與計費方式的比較寫在 [CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/)。縮短測試本身的執行時間，以及自架 runner 上的預熱環境，不在本篇。

## 從步驟時間算出準備時間的佔比

準備時間是 runner 拿到 job 之後、開始跑測試之前的時間。GitHub 的 API 替每個步驟記錄開始與結束的時間，精確到秒，不必改 workflow 就讀得到：

```bash
gh api "repos/<owner>/<repo>/actions/runs/<run-id>/jobs?per_page=100" \
  --jq '.jobs[] | .name, (.steps[] | select(.completed_at)
        | "  \(.name): \((.completed_at|fromdate) - (.started_at|fromdate))s")'
```

`<owner>/<repo>` 填 repo 的路徑，`<run-id>` 用 `gh run list -R <owner>/<repo> -w <workflow 檔名>` 查。公開 repo 也能用 `curl` 不登入讀同一個網址，但未登入的請求每小時有次數上限，反覆查詢執行狀態很快就會用完，之後回傳的內容沒有 job 資料。

輸出裡，`Set up job`、`Initialize containers`、checkout、安裝與還原快取的步驟屬於準備時間，建置與測試的步驟屬於執行時間。名稱以 `Post` 開頭的步驟在測試之後才執行，例如把快取存起來，它也是準備方式帶進的時間，本篇一起算進準備時間。

同一個 repo 裡，兩條 workflow 最近 5 次成功的執行，中位數如下：

| workflow                                 | 準備時間 | 整個 job | 準備時間的佔比 |
| ---------------------------------------- | -------- | -------- | -------------- |
| 文件格式檢查（編譯一個 Go 工具再掃描）   | 13 秒    | 26 秒    | 約一半         |
| 瀏覽器回歸測試（先建置整個網站再跑測試） | 26 秒    | 743 秒   | 不到 4%        |

瀏覽器回歸測試已經設了快取，也都命中，準備只剩 26 秒；時間集中在建置網站的步驟（508 到 815 秒）。準備時間就算降到零，這個 job 也只縮短不到 4%，要縮短它得改建置的步驟。準備時間佔一半的那一條，才是本篇的手段作用得到的情形。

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

- **`runs-on: ubuntu-24.04`**：指定 runner 的作業系統版本。常見的寫法 `ubuntu-latest` 跟著 GitHub 更換版本，適合想自動用到新版的 workflow；這裡寫死版本，兩輪的結果才比得起來。
- **`package-manager-cache: false`**：關掉 `setup-node` 的自動快取。它預設是 `true`，在 `package.json` 有 `packageManager` 欄位時自動快取套件管理器的下載內容，服務的是不想自己寫快取步驟的專案（[setup-node 的說明](https://github.com/actions/setup-node/blob/v5/README.md)）。基準要量的是沒有快取的時間，所以關掉。
- **瀏覽器與系統套件分成兩步**：`npx playwright install --with-deps chromium` 一次做完兩件事，分開寫才看得到各自的時間。

10 次執行的中位數與範圍：

| 步驟          | 中位數  | 範圍         |
| ------------- | ------- | ------------ |
| checkout      | 4 秒    | 3 到 6 秒    |
| setup-node    | 2.5 秒  | 0 到 4 秒    |
| 安裝 npm 套件 | 2 秒    | 1 到 4 秒    |
| 下載瀏覽器    | 9 秒    | 9 到 11 秒   |
| 安裝系統套件  | 17.5 秒 | 12 到 187 秒 |
| 測試          | 2 秒    | 1 到 4 秒    |
| 整個 job      | 43.5 秒 | 31 到 212 秒 |

最大的一段是安裝系統套件，其次是下載瀏覽器。`npm ci` 只花 2 秒，因為這個專案的相依套件很少（lockfile 裡約 50 個），相依套件多的專案這一段會長得多。這些秒數依專案的相依套件、runner 的機型與當時的網路而變，要用上一節的指令量自己的 job。

## 設定快取：key、還原與存檔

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

- **`path`**：要保存的目錄。`~/.npm` 是 npm 存放下載檔的位置，`~/.cache/ms-playwright` 是 Playwright 在 Linux 上存放瀏覽器的位置。
- **`key`**：把 lockfile 的雜湊放進 key。lockfile 改變時 key 跟著變，舊的快取不會被拿來用，瀏覽器的版本也就跟 lockfile 裡的 Playwright 版本一致。

安裝步驟照樣保留：快取命中時，`playwright install` 發現瀏覽器已經在目錄裡，約 1 秒就結束；沒有命中時，它負責下載。

快取的讀取範圍跟分支有關：一條分支讀得到自己與預設分支的快取，讀不到別條分支的（[Dependency caching](https://docs.github.com/en/actions/reference/workflows-and-actions/dependency-caching)）。所以預設分支上要有會存快取的 workflow，新分支的第一次執行才有快取可以還原。

實驗用的 key 另外帶了執行編號，避免讀到預設分支既有的快取；上面的寫法是平常使用的版本。結果如下：

| 步驟                  | 沒有快取 | 第一次建立快取 | 快取命中 |
| --------------------- | -------- | -------------- | -------- |
| 還原 npm 與瀏覽器快取 | 沒有     | 不到 1 秒      | 4 秒     |
| 安裝 npm 套件         | 2 秒     | 2 秒           | 1.5 秒   |
| 下載瀏覽器            | 9 秒     | 10.5 秒        | 1 秒     |
| 安裝系統套件          | 17.5 秒  | 17 秒          | 16 秒    |
| 存快取                | 沒有     | 約 5 秒        | 沒有     |
| 整個 job              | 43.5 秒  | 45.5 秒        | 33.5 秒  |

快取把下載瀏覽器的 9 秒換成還原快取的 3.5 秒左右，因為瀏覽器的快取有 259 MB，還原同樣要下載再解壓縮。npm 的快取只有約 5 MB，下載本來就快，省下的時間不到 1 秒。Playwright 的文件也寫明不建議快取瀏覽器，理由是還原的時間跟下載差不多，而且系統套件無法快取（[Continuous Integration](https://playwright.dev/docs/ci#caching-browsers)）。這次量到的還原比下載快幾秒，但最大的一段沒有變。

## 安裝系統套件：快取作用不到的一段

`playwright install-deps` 用 apt 把瀏覽器需要的函式庫與字型裝進系統目錄。這些檔案散在 `/usr` 底下，又登記在套件管理器的資料庫裡，所以沒有一個目錄可以直接交給 `actions/cache`。

job 的紀錄顯示這一步做了三件事：更新 apt 的套件清單（下載 14.8 MB）、下載 22.7 MB 的套件、逐一安裝。在 `ubuntu-24.04` 的 runner 上，它新裝 9 個套件、升級 13 個。新裝的全部是字型與字型工具；升級的（dbus、cups、pango 等函式庫）runner 上原本就有舊一點的版本。

兩輪裡有一次這一步花了 187 秒。那一次 apt 鏡像站的下載速度只有約 200 kB/s，同樣 37.5 MB 花了將近三分鐘，其他次只要一兩秒。job 每次都從外部鏡像站下載時，它的時間會跟著鏡像站的狀況變動，而重跑同一個 job 可能就恢復正常。

瀏覽器需要的函式庫既然已經在 runner 上，第二輪加了一組快取命中、而且拿掉 `install-deps` 的 job，另外用 `fc-list :lang=ja | wc -l` 與 `fc-list :lang=zh-tw | wc -l` 計算支援日文與繁體中文的字型：

| 做法                 | 整個 job（中位數） | 測試結果    | 日文字型 | 繁體中文字型 |
| -------------------- | ------------------ | ----------- | -------- | ------------ |
| 快取命中，保留這一步 | 33.5 秒            | 10 次都通過 | 10       | 7            |
| 快取命中，拿掉這一步 | 19 秒              | 5 次都通過  | 0        | 0            |

拿掉這一步省下的時間比快取還多，代價是 runner 上沒有中文與日文字型。測試只檢查按鈕與數字時沒有影響；測試會比對截圖、量文字寬度或產生 PDF 時，中文字會缺字或換成別的寬度，結果就跟使用者看到的不同。函式庫齊全也只在這個版本的 runner 映像檔與 Playwright 上確認過，任一邊更新之後，瀏覽器可能因為缺少函式庫而啟動失敗，這種失敗在 CI 上看得到，補回 `install-deps` 就恢復。

作業系統的版本也會改變這一步的行為。同一個 repo 平常的回歸測試用 `ubuntu-latest`，當時指到 `ubuntu-26.04`，這一步在 1 秒內結束，紀錄裡是：

```text
BEWARE: your OS is not officially supported by Playwright; installing dependencies for ubuntu26.04-x64 as a fallback.
Cannot install dependencies for ubuntu26.04-x64 with Playwright 1.60.0!
```

這一步沒有安裝任何套件，而步驟仍然顯示成功，後面的測試靠 runner 上既有的函式庫照常通過。所以一個安裝步驟突然變快時，要讀它的紀錄，確認它裝了東西；比較兩條 workflow 的時間之前，也要確認 `Set up job` 步驟裡印的 runner 映像檔是同一個版本。

## 自建映像檔：把安裝移到 job 之前

預建映像檔把安裝套件、瀏覽器與系統套件都移到建置映像檔時做，job 只要下載映像檔。Dockerfile 放在 `ci/Dockerfile`：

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

- **`LABEL org.opencontainers.image.source`**：把映像檔連到 `<owner>/<repo>`。沒有這個標籤時，從命令列推送的映像檔不會連到任何 repo，workflow 的 `GITHUB_TOKEN` 就可能沒有權限存取它（[Working with the Container registry](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)）。
- **`PLAYWRIGHT_BROWSERS_PATH`**：瀏覽器的存放位置。預設在執行者的家目錄底下，適合安裝與執行都是同一個使用者的機器；GitHub Actions 在容器裡執行步驟時會把 `HOME` 換成另一個目錄，照預設安裝的瀏覽器就找不到，所以固定在 `/ms-playwright`。
- **`git`**：`slim` 的映像檔沒有附。checkout 找不到 git 時改用 REST API 下載檔案，拿到的目錄不是 git repo，後面要用 git 指令的步驟就會失敗（[actions/checkout 的說明](https://github.com/actions/checkout/blob/v6/README.md)），所以先裝好。
- **`/opt/deps`**：放 `node_modules` 的目錄。它不放在工作目錄，因為 job 開始時工作目錄會被換成 checkout 出來的內容。

建置的 job 用 lockfile 與 Dockerfile 的雜湊當映像檔的 tag。內容沒變時 tag 已經存在，就跳過建置；lockfile 一改，tag 跟著變，測試不會跑在舊的相依套件上：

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

- **`packages: write` 與 `packages: read`**：`GITHUB_TOKEN` 對映像檔的權限。寫了 `permissions` 之後，沒列出的項目都沒有權限，所以推送的 job 要列出寫入、下載的 job 要列出讀取，其他 job 拿不到。
- **`credentials`**：下載映像檔用的帳號。映像檔公開時可以省略；不公開而省略時，`Initialize containers` 那一步會因為沒有權限而失敗。
- **`--ipc=host`**：讓容器使用主機的共享記憶體。Docker 預設替每個容器分開一小塊，適合多數互相隔離的服務；Playwright 的文件建議用 Chromium 時加上這個選項，否則瀏覽器可能因為記憶體不足而崩潰（[Docker](https://playwright.dev/docs/docker)）。

這次建置花 37 秒、推送 42 秒，整個建置 job 是 90 秒；第二輪 tag 已經存在，同一個 job 花 13 秒。計時的兩輪把檢查、建置與推送分成三個步驟，上面的寫法把它們併成一個。併成一個之後實跑過一次，當時映像檔已經存在，它跳過建置，測試通過；`if` 裡的建置與推送沿用分開時跑過的指令，併起來之後沒有重跑。

映像檔壓縮後 531 MB。使用它的 10 個 job，`Initialize containers`（下載、解壓縮並啟動容器）的中位數是 19 秒，範圍 15 到 22 秒；整個 job 的中位數是 26.5 秒，範圍 23 到 31 秒。安裝的步驟全部消失，換成一次較大的下載，而且這個下載不經過 apt 鏡像站，兩輪都沒有出現離群值。

測試 job 要等 `build-image` 結束才開始，所以就算映像檔已經存在，從推送到測試完成也要多等那 13 秒。要省下這段等待，可以把建置移到另一條只在 lockfile 改變時觸發的 workflow；這種寫法沒有實跑，要另外處理測試比映像檔先開始的情形。

## 各做法的秒數、適用條件與計費

| 做法                             | 整個 job 中位數 | 範圍         | 次數 |
| -------------------------------- | --------------- | ------------ | ---- |
| 沒有快取                         | 43.5 秒         | 31 到 212 秒 | 10   |
| 第一次建立快取                   | 45.5 秒         | 36 到 72 秒  | 10   |
| 快取命中                         | 33.5 秒         | 27 到 55 秒  | 10   |
| 自建映像檔（不含建置的 job）     | 26.5 秒         | 23 到 31 秒  | 10   |
| 快取命中，拿掉安裝系統套件的步驟 | 19 秒           | 16 到 23 秒  | 5    |

這組數字的比較對象是測試只跑 2 秒的 job。從最慢到最快差了 24.5 秒，測試要跑十分鐘的 job 同樣省下這些秒數，比例就小到不值得多維護一個映像檔。各做法適用的條件是：

- **最大的一段是下載可以放進單一目錄的檔案時**，快取有效，前提是還原比下載快。快取越大，還原越久，省下的就越少。
- **最大的一段是安裝系統套件時**，快取作用不到。runner 上已經有需要的套件、測試也不依賴缺少的那些（這次是字型）時，拿掉安裝的步驟最快。測試依賴它們時，預建映像檔把安裝移到 job 之前，時間也比較穩定。
- **測試的結果要在每次執行都一致時**，例如比對截圖，映像檔固定了作業系統、字型與瀏覽器的版本，這項好處跟省下多少秒無關。
- **準備時間只佔 job 的一小部分時**，這些做法都省不了多少，要處理的是執行時間。

帳單不一定跟著秒數下降。GitHub 託管的 runner 把每個 job 的時間各自進位到整分鐘（[Actions runner pricing](https://docs.github.com/en/billing/reference/actions-runner-pricing)），上表的中位數都不到一分鐘，在私有 repo 裡計費都是 1 分鐘，省下的是等待而不是費用；自建映像檔多了一個建置的 job，反而多算 1 分鐘。公開 repo 使用標準 runner 不計費。

## 快取與自建映像檔降低與帶進的成本

各面向的定義在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/)：

| 面向           | 快取                                                      | 自建映像檔                                                                                                                                                |
| -------------- | --------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 知識成本       | 帶進：要懂 key 與分支的讀取範圍                           | 帶進：要懂 Dockerfile、GHCR 的權限與容器裡的 `HOME`                                                                                                       |
| 重複與遺忘成本 | 降低：每個 job 不再重新下載。維護少，key 跟著 lockfile 變 | 降低：安裝只在 lockfile 改變時做一次。帶進：基底映像檔要有人更新                                                                                          |
| 可見性成本     | 帶進：要看步驟紀錄才知道是否命中                          | 降低：環境寫在 Dockerfile 裡，看得到裝了什麼                                                                                                              |
| 等待成本       | 降低：這次省下約 10 秒。帶進：第一次要多花約 5 秒存快取   | 降低：這次省下約 17 秒。帶進：建置 job 的 13 秒，lockfile 改變時是 90 秒                                                                                  |
| 資源成本       | 帶進：每一份約 264 MB，佔用 repo 的快取上限（預設 10 GB） | 帶進：每一個 tag 約 531 MB，舊的 tag 要自己清理                                                                                                           |
| 財務成本       | 省下的秒數不到進位的一分鐘時，不影響帳單                  | 帶進：多一個建置 job。GHCR 的儲存與流量目前免費（[GitHub Packages billing](https://docs.github.com/en/billing/concepts/product-billing/github-packages)） |
| 協作成本       | 不明顯                                                    | 降低：本機與 CI 可以用同一個映像檔重現失敗                                                                                                                |
| 故障面與責任   | 快取遺失時退回下載，job 照樣完成                          | 降低：不再依賴 apt 鏡像站。帶進：GHCR 連不上或權限設錯時，所有測試都不能跑                                                                                |

## 這次沒有驗到的範圍

- **相依套件很多的專案**：這個專案的 `npm ci` 只花 2 秒，npm 快取的效果看不出來。
- **Playwright 官方的映像檔**：`mcr.microsoft.com/playwright` 已經裝好瀏覽器與系統套件，不必自己建置；沒有量它的下載時間。
- **截圖比對**：只計算了字型的數量，沒有比較有無字型時的截圖。
- **映像檔的更新**：tag 只跟 lockfile 與 Dockerfile 有關，基底映像檔發布安全更新時 tag 不變，映像檔不會自己重建。要定期重建時，得另外加排程。

## 清理

實驗留下 GHCR 上的映像檔、repo 的快取與遠端分支。先列出快取與映像檔，確認之後才刪：

```bash
gh cache list -R <owner>/<repo> --ref refs/heads/<實驗分支>
gh api "users/<owner>/packages/container/<映像檔名稱>/versions" --jq '.[] | "\(.id) \(.metadata.container.tags)"'
```

```bash
gh cache delete <快取的 id> -R <owner>/<repo>
git push origin --delete <實驗分支>
```

`<快取的 id>` 是第一條指令輸出的第一欄。映像檔在 GitHub 的 Packages 頁面刪除；用 `gh api` 列出或刪除時，登入的 token 要有 `read:packages` 或 `delete:packages` 權限，`gh auth login` 預設不含這兩項。快取放著不刪時，超過 7 天沒有被讀取就會由 GitHub 移除；映像檔沒有這種期限。
