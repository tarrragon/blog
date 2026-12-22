---
title: "量出 CI job 準備時間各段的佔比，並設定快取與預建映像檔：GitHub Actions 上 Playwright 測試的實測"
date: 2026-12-22
draft: true
description: "CI 的 job 測試很短、準備很久，要找出時間花在下載相依套件、安裝系統套件還是還原快取，並替 GitHub Actions 設定快取或自建映像檔時，查用 API 讀步驟時間的指令、各種設定在同一個測試上量到的秒數，以及快取命中之後時間仍然省不多的成因"
weight: 1
tags: ["CI", "CD", "GitHub Actions", "cache", "container", "playwright", "cost", "hands-on"]
---

> **事件說明**：2026-12-22，在一個公開的 GitHub repo 開一條專用的實驗分支，用 GitHub 託管的 `ubuntu-24.04` runner 跑同一個 Playwright 測試，比較不同的準備方式。版本是 Node.js 24、Playwright 1.60.0、`actions/checkout@v6`、`actions/setup-node@v5`、`actions/cache@v4`。實驗分兩輪執行，每一種做法每輪 5 個 job；第二輪多一種「快取命中，拿掉安裝系統套件的步驟」。

這篇量出一個 CI job 的準備時間花在哪裡，再替同一個 job 設定快取與預建映像檔，比較設定前後的秒數：

- 用 GitHub 的 API 讀出每個步驟的時間，算出準備時間佔 job 的比例，以及同一個 repo 裡比例很高與很低的兩條 workflow。
- 沒有快取時，下載套件、下載瀏覽器與安裝系統套件各花多久。
- `actions/cache` 的設定步驟、快取命中之後省下與沒有省下的部分，以及命中率多高才划算。
- 安裝系統套件那一步裝了什麼、跳過它的後果，以及套件鏡像站（mirror）變慢時的影響。
- 自建映像檔、推送到 GitHub Container Registry（GHCR）、在 job 裡使用它的步驟，以及下載映像檔與等待建置 job 要花的時間。
- 各種做法的秒數對照、適用的條件，以及它們降低與帶進的成本。

預建映像檔指在 job 開始之前就建好、含相依套件的映像檔；本篇自己寫 Dockerfile 建它，下文稱自建映像檔。各手段的取捨、runner 的選擇、計費方式的比較、縮短測試本身的執行時間，以及自架 runner 上的預熱環境，寫在 [CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/)。

## 從步驟時間算出準備時間的佔比

準備時間是一個 job 裡花在取得程式碼、安裝工具與相依套件、還原與存放快取的時間，建置與測試的時間屬於執行時間。GitHub 的 API 替每個步驟記錄開始與結束的時間，精確到秒，不必改 workflow 就讀得到：

```bash
gh api "repos/<owner>/<repo>/actions/runs/<run-id>/jobs?per_page=100" \
  --jq '.jobs[] | select(.completed_at)
        | "\(.name): \((.completed_at|fromdate) - (.started_at|fromdate))s",
          (.steps[] | select(.completed_at)
           | "  \(.name): \((.completed_at|fromdate) - (.started_at|fromdate))s")'
```

`<owner>/<repo>` 填 repo 的路徑，`<run-id>` 用 `gh run list -R <owner>/<repo> -w <workflow 檔名>` 查。輸出裡沒有縮排的那一行是整個 job 的秒數，縮排的各行是它的步驟；還沒跑完的 job 與步驟不列出。公開 repo 也能用 `curl` 不登入讀同一個網址，但未登入的請求每小時有次數上限，反覆查詢執行狀態很快就會用完，之後回傳的內容沒有 job 資料。

`Set up job`、`Initialize containers`、checkout、安裝與還原快取的步驟算進準備時間。名稱以 `Post` 開頭的步驟在測試之後才執行，例如把快取存起來，它也是準備方式帶進的時間，同樣算進準備時間。佔比是這些步驟的秒數加總，除以整個 job 的秒數。

有些工具在建置或測試的步驟裡才下載相依套件，例如 `go test` 會先下載缺少的 module 再編譯。這時步驟時間顯示準備很短、執行很長，而下載的那一段可以快取。把下載拆成獨立的步驟（Go 是 `go mod download`）再量，兩段的時間才分得開。

同一個 repo 裡，兩條 workflow 最近 5 次成功的執行，中位數如下：

| workflow                                 | 準備時間 | 整個 job | 準備時間的佔比 |
| ---------------------------------------- | -------- | -------- | -------------- |
| 文件格式檢查（編譯一個 Go 工具再掃描）   | 13 秒    | 26 秒    | 約一半         |
| 瀏覽器回歸測試（先建置整個網站再跑測試） | 23 秒    | 743 秒   | 不到 4%        |

瀏覽器回歸測試已經設了快取，也都命中；時間集中在建置網站的步驟（508 到 815 秒）。準備時間就算降到零，這個 job 也只縮短不到 4%，要縮短它得改建置的步驟。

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
- **`node-version: "24"`**：填專案使用的 Node.js 版本。
- **`package-manager-cache: false`**：關掉 `setup-node` 的自動快取。它預設是 `true`，在 `package.json` 有 `packageManager` 欄位時自動快取套件管理器的下載內容（[setup-node 的說明](https://github.com/actions/setup-node/blob/v5/README.md)）；從機制推論，這個預設服務的是不想自己寫快取步驟的專案，README 沒有說明用意。基準要量的是沒有快取的時間，所以關掉。
- **瀏覽器與系統套件分成兩步**：`npx playwright install --with-deps chromium` 一次做完兩件事，分開寫才看得到各自的時間。
- **`chromium`**：填 `playwright.config` 的 `projects` 用到的全部瀏覽器，例如 `chromium firefox`。實驗的設定檔只用 Chromium；設定檔列了沒有安裝的瀏覽器時，那些測試會因為找不到執行檔而失敗。後面的 Dockerfile 也有同一個值，要一起改。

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

各步驟的中位數加起來比整個 job 的中位數少，因為表裡沒有列出 `Set up job`（1 秒）與步驟之間的空檔，而且各步驟的中位數來自不同的執行，相加不等於整個 job 的中位數。

最大的一段是安裝系統套件，其次是下載瀏覽器。`npm ci` 只花 2 秒，因為這個專案的相依套件很少（lockfile 裡約 50 個），相依套件多的專案這一段會長得多。這些秒數依專案的相依套件、runner 的機型與當時的網路而變，要用〈從步驟時間算出準備時間的佔比〉的 `gh api` 指令量自己的 job。

## 設定快取：key、還原、存檔與命中率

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

- **`path`**：要保存的目錄，填套件管理器或工具存放下載檔的位置。在 Linux 上，`~/.npm` 是 npm 的，`~/.cache/ms-playwright` 是 Playwright 存放瀏覽器的。
- **`key`**：把 lockfile 的雜湊放進 key。lockfile 改變時 key 跟著變，舊的快取不會被拿來用，瀏覽器的版本也就跟 lockfile 裡的 Playwright 版本一致。這種 key 的代價是升級任何一個套件都會讓瀏覽器的快取失效，即使 Playwright 沒有改版。
- **`hashFiles('package-lock.json')`**：路徑從 repo 的根目錄算起。lockfile 在子目錄，或專案用 yarn、pnpm 時要換成對應的路徑；找不到檔案時 `hashFiles` 回傳空字串，key 就固定不變，lockfile 改了也繼續還原舊的快取。
- **`runner.os`**：在每一個 Ubuntu 版本上的值都是 `Linux`，也不分 x64 與 arm64。Playwright 的 Firefox 與 WebKit 依 Ubuntu 版本下載不同的檔案，所以同一個 repo 混用幾種 runner 時，key 要另外加上 `${{ runner.arch }}` 與作業系統的版本，否則可能還原到不合用的瀏覽器。只在一種 runner 上跑時沒有差別。

安裝步驟照樣保留：快取命中時，`playwright install` 發現瀏覽器已經在目錄裡，約 1 秒就結束；沒有命中時，它負責下載。npm 那一份也可以不寫 `actions/cache` 的步驟，改在 `setup-node` 加 `cache: "npm"`，由它保存同一個目錄；這次分開寫，是為了讓還原與存檔各自成為看得到時間的步驟。

快取的讀取範圍跟分支有關：一條分支讀得到自己與預設分支的快取，讀不到別條分支的；pull request 觸發的執行另外讀得到目標分支的快取，而它自己存的快取只有同一個 pull request 重跑時讀得到（[Dependency caching](https://docs.github.com/en/actions/reference/workflows-and-actions/dependency-caching)）。所以預設分支上要有會存快取的 workflow，新分支的第一次執行才有快取可以還原。

實驗用的 key 另外帶了執行編號與 job 的編號，避免讀到既有的快取；上面的寫法是平常使用的版本。結果如下：

| 步驟                                    | 沒有快取 | 第一次建立快取 | 快取命中 |
| --------------------------------------- | -------- | -------------- | -------- |
| 還原 npm 套件與 Playwright 瀏覽器的檔案 | 沒有     | 不到 1 秒      | 4 秒     |
| 安裝 npm 套件                           | 2 秒     | 2 秒           | 1.5 秒   |
| 下載瀏覽器                              | 9 秒     | 10.5 秒        | 1 秒     |
| 安裝系統套件                            | 17.5 秒  | 17 秒          | 16 秒    |
| 存快取                                  | 沒有     | 約 5 秒        | 沒有     |
| 整個 job                                | 43.5 秒  | 45.5 秒        | 33.5 秒  |

快取實際省下的時間要從它作用到的步驟算：還原、安裝 npm 套件與下載瀏覽器這三列，每個 job 各自加總再取中位數，沒有快取時是 11.5 秒，快取命中時是 7 秒，省下 4.5 秒。整個 job 的中位數差了 10 秒，多出的部分來自 checkout、安裝系統套件這些跟快取無關的步驟，屬於每次執行之間的波動：分開看兩輪，第一輪沒有快取與快取命中的中位數是 45 與 32 秒，第二輪都是 35 秒。

省下的時間不多，是因為還原同樣要下載再解壓縮。Playwright 瀏覽器的檔案存成快取有 259 MB，光還原這一份就要 3.5 秒左右，換掉的是下載瀏覽器的 9 秒。npm 的快取只有約 5 MB，安裝少了約 0.5 秒，還原卻要約 1 秒，合起來沒有省下。Playwright 的文件也寫明不建議快取瀏覽器，理由是還原的時間跟下載差不多，而且系統套件無法快取（[Continuous Integration](https://playwright.dev/docs/ci#caching-browsers)）。這次量到的還原比下載快幾秒，但最大的一段，也就是安裝系統套件，沒有變。

快取沒有命中時，job 不但照樣下載，還多花約 5 秒存檔，所以划不划算取決於命中率：平均每個 job 省下的時間，是命中率乘上命中時省下的秒數，減去沒有命中的比率乘上存檔的秒數。代入這次的 4.5 秒與 5 秒，命中率要超過一半（5 ÷ 9.5，約 53%），快取才開始省時間。命中率從同一條 workflow 最近的執行數得出來：還原快取那一步的紀錄印出 `Cache restored from key` 是命中，印出 `Cache not found for input keys` 是沒有命中。lockfile 每天改好幾次、分支又多的 repo，命中率會比 lockfile 很少改的 repo 低。

## 安裝系統套件：裝了什麼、跳過的後果與鏡像站的影響

`playwright install-deps` 用 apt 把瀏覽器需要的函式庫與字型裝進系統目錄。這些檔案散在 `/usr` 底下，又登記在套件管理器的資料庫裡，所以沒有一個目錄可以直接交給 `actions/cache`。

從 job 的紀錄看得到，這一步更新 apt 的套件清單（下載 14.8 MB）、下載 22.7 MB 的套件，再逐一安裝。在 `ubuntu-24.04` 的 runner 上，它新裝 9 個套件、升級 13 個。新裝的全部是字型與字型工具；升級的（dbus、cups、pango 等函式庫）runner 上原本就有舊一點的版本。

兩輪裡有一次這一步花了 187 秒。那一次 apt 鏡像站的下載速度只有約 200 kB/s，同樣 37.5 MB 花了將近三分鐘，其他次只要一兩秒。job 每次都從外部鏡像站下載時，它的時間會跟著鏡像站的狀況變動，而重跑同一個 job 可能就恢復正常。

瀏覽器需要的函式庫既然已經在 runner 上，第二輪加了一組快取命中、而且拿掉 `install-deps` 的 job，另外用 `fc-list :lang=ja | wc -l` 與 `fc-list :lang=zh-tw | wc -l` 計算支援日文與繁體中文的字型：

| 做法                        | 整個 job（中位數） | 測試結果    | 日文字型 | 繁體中文字型 |
| --------------------------- | ------------------ | ----------- | -------- | ------------ |
| 快取命中，保留 install-deps | 33.5 秒            | 10 次都通過 | 10       | 7            |
| 快取命中，拿掉 install-deps | 19 秒              | 5 次都通過  | 0        | 0            |

拿掉這一步省下的時間比快取還多，代價是 runner 上沒有中文與日文字型。測試只檢查按鈕與數字時沒有影響；測試會比對截圖、量文字寬度或產生 PDF 時，中文字可能顯示成缺字的方框，或用替代字型而寬度不同，結果就跟使用者看到的不同（這次只計算字型的數量，沒有比較截圖）。函式庫齊全也只在這個版本的 runner 映像檔與 Playwright 上確認過，任一邊更新之後，瀏覽器可能因為缺少函式庫而啟動失敗；這時測試的步驟會失敗並印出缺少的函式庫，補回 `install-deps` 就恢復。

作業系統的版本也會改變這一步的行為。同一個 repo 平常的回歸測試用 `ubuntu-latest`，當時指到 `ubuntu-26.04`，這一步在 1 秒內結束，紀錄裡是：

```text
BEWARE: your OS is not officially supported by Playwright; installing dependencies for ubuntu26.04-x64 as a fallback.
Cannot install dependencies for ubuntu26.04-x64 with Playwright 1.60.0!
```

這一步沒有安裝任何套件，而步驟仍然顯示成功，後面的測試靠 runner 上既有的函式庫照常通過。所以一個安裝步驟突然變快時，要讀它的紀錄，確認它裝了套件；比較兩條 workflow 的時間之前，也要確認 `Set up job` 步驟裡印的 runner 映像檔是同一個版本。

## 自建映像檔：把安裝移到 job 之前

自建映像檔把安裝 npm 套件、瀏覽器與系統套件都移到建置映像檔時做，測試的 job 只要下載映像檔。Dockerfile 放在 `ci/Dockerfile`：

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

- **`FROM node:24-bookworm-slim`**：基底映像檔。`24` 填專案使用的 Node.js 版本；`bookworm` 是 Debian 12，跟前面量測的 Ubuntu 24.04 不是同一個作業系統；`slim` 只含執行 Node.js 需要的套件，映像檔比較小。換成別的基底時，要確認 Playwright 支援那個作業系統，否則 `--with-deps` 會跟 `install-deps` 在 `ubuntu-26.04` 上一樣，沒有安裝系統套件而步驟仍然成功。
- **`LABEL org.opencontainers.image.source`**：把映像檔連到 `<owner>/<repo>`。由這個 repo 的 workflow 第一次推送時，GitHub 會自動連結；從自己的電腦推送的映像檔要靠這個標籤才會連結（[Working with the Container registry](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)）。同名的映像檔以前推送過、又沒有連到這個 repo 時，workflow 的 `GITHUB_TOKEN` 沒有權限推送，要先在那個映像檔的 Packages 設定頁連結。
- **`PLAYWRIGHT_BROWSERS_PATH`**：瀏覽器的存放位置。預設在執行者的家目錄底下；從機制推論，這適合安裝與執行都是同一個使用者的機器。GitHub Actions 在容器裡執行步驟時會把 `HOME` 換成另一個目錄，Playwright 在新的 `HOME` 底下找不到建置時安裝的瀏覽器，所以固定在 `/ms-playwright`。
- **`git`**：`slim` 的映像檔沒有附。checkout 找不到 git 時改用 REST API 下載檔案，拿到的目錄不是 git repo，後面要用 git 指令的步驟就會失敗（[actions/checkout 的說明](https://github.com/actions/checkout/blob/v6/README.md)），所以先裝好。
- **`/opt/deps`**：放 `node_modules` 的目錄。它不放在工作目錄，因為 job 開始時工作目錄會被換成 checkout 出來的內容；測試的 job 用 `ln -s` 在工作目錄建一個指向它的符號連結，`npx playwright` 才找得到套件。
- **`npm ci`**：會執行專案自己的 `postinstall` 與 `prepare`，而這時映像檔裡只有 `package.json` 與 lockfile。這兩個 script 用到原始碼時建置會失敗，要多 `COPY` 它們需要的檔案，或在用不到這些 script 時加 `--ignore-scripts`。
- **`--no-install-recommends`、`npm cache clean` 與刪除 `/var/lib/apt/lists`**：不裝建議套件、刪掉安裝用的暫存檔，讓映像檔小一點；拿掉也能執行，只是每個 job 要多下載一些。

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

- **`ci-playwright`**：自己取的映像檔名稱，可以改。它寫在 `IMAGE` 與 `container.image` 兩處，因為 `container.image` 讀不到 workflow 的 `env`；兩處要一致，否則測試的 job 會去下載不存在的映像檔。
- **`github.repository_owner`**：映像檔的名稱只接受小寫字母，這次的帳號名稱全是小寫。帳號或組織的名稱含大寫字母時，`docker build` 會回報名稱必須是小寫而失敗，要把兩處都換成寫死的小寫名稱。
- **`permissions`**：`GITHUB_TOKEN` 的權限。不寫時取自 repo 或組織的設定（Settings 的 Actions 頁），從機制推論，這適合讓管理者在一處統一規定的組織。寫了之後，沒列出的項目都沒有權限，所以推送的 job 要列出 `packages: write`，下載的 job 要列出 `packages: read`。寫在最上層的那一段套用到同一個檔案的每個 job，貼進既有的 workflow 時，其他 job 用到的權限要補回去。
- **fork 送來的 pull request**：`GITHUB_TOKEN` 通常只有讀取權限。這種 pull request 改了 lockfile 或 Dockerfile 時，新的 tag 推送不上去，測試的 job 也跟著不執行。接受外部貢獻的 repo 要替這種情形保留一條不用自建映像檔的測試路徑（這次沒有實跑）。
- **`credentials`**：下載映像檔用的帳號與權杖。映像檔在 `ghcr.io` 而省略這一段時，GitHub 託管的 runner 會自己用這個 job 的 `GITHUB_TOKEN` 登入（讀 runner 的原始碼得知，沒有實跑）；映像檔放在其他需要登入的 registry 時，省略會讓 `Initialize containers` 那一步失敗。
- **`--ipc=host`**：讓容器使用主機的共享記憶體。Docker 預設替每個容器分開一小塊，從機制推論，適合需要互相隔離的服務；Playwright 的文件建議用 Chromium 時加上這個選項，否則瀏覽器可能因為記憶體不足而崩潰（[Docker](https://playwright.dev/docs/docker)）。

第一輪建置花 37 秒、推送 42 秒，整個建置 job 是 90 秒；第二輪 tag 已經存在，同一個 job 花 13 秒，兩個數字各只量到一次。計時的兩輪把檢查、建置與推送分成三個步驟，上面的寫法把它們併成一個。合併後的寫法實跑過一次，那次映像檔已經存在，建置 job 花 7 秒、測試通過；`docker build` 與 `docker push` 兩行沿用分開時跑過的指令，在合併後的寫法裡沒有執行過。

映像檔壓縮後 531 MB。使用它的 10 個 job，`Initialize containers`（下載、解壓縮並啟動容器）的中位數是 19 秒，範圍 15 到 22 秒；整個 job 的中位數是 26.5 秒，範圍 23 到 31 秒。安裝的步驟全部消失，換成一次較大的下載，而且這個下載不經過 apt 鏡像站。

測試的 job 要等 `build-image` 結束才開始，所以人等待的時間要從建置 job 開始算起：映像檔已經存在的第二輪，從建置 job 開始到 5 個測試 job 各自結束，中位數是 41 秒，範圍 38 到 46 秒，比快取命中的 33.5 秒久，跟沒有快取的 43.5 秒差不多。第一輪要先建置映像檔，同樣的算法是 122 秒。

要拿到 26.5 秒，建置得移到另一條只在 lockfile 或 Dockerfile 改變時觸發的 workflow，測試的 workflow 就不必等它。這種寫法沒有實跑，它要另外處理測試比映像檔先開始的情形：新的 tag 還沒推送時，測試的 job 會因為找不到映像檔而在 `Initialize containers` 失敗（從機制推論）。

## 各做法的秒數、適用條件與計費

「開始到測試完成」從第一個 job 開始算到測試 job 結束；只有一個 job 的做法，它就是整個 job 的時間：

| 做法                        | 測試 job 中位數 | 範圍         | 次數 | 開始到測試完成                                      |
| --------------------------- | --------------- | ------------ | ---- | --------------------------------------------------- |
| 沒有快取                    | 43.5 秒         | 31 到 212 秒 | 10   | 43.5 秒                                             |
| 第一次建立快取              | 45.5 秒         | 36 到 72 秒  | 10   | 45.5 秒                                             |
| 快取命中                    | 33.5 秒         | 27 到 55 秒  | 10   | 33.5 秒                                             |
| 自建映像檔                  | 26.5 秒         | 23 到 31 秒  | 10   | 映像檔已存在 41 秒（5 次），要先建置 122 秒（5 次） |
| 快取命中，拿掉 install-deps | 19 秒           | 16 到 23 秒  | 5    | 19 秒                                               |

這組數字量自測試只跑 2 秒的 job。自建映像檔讓測試的 job 比沒有快取時少 17 秒，在這裡接近四成；測試要跑十分鐘的 job 同樣少 17 秒，比例就不到 3%。各做法適用的條件是：

- **最大的一段是下載可以放進單一目錄的檔案時**，快取有效，前提是還原比下載快，而且命中率高到足以抵過沒有命中時的存檔時間。快取越大，還原越久，省下的就越少。
- **最大的一段是安裝系統套件時**，快取作用不到。runner 上已經有需要的函式庫、測試也不依賴 runner 上缺少的套件（例如這次的字型）時，拿掉安裝的步驟最快，也不必多維護一個映像檔。
- **測試依賴那些系統套件，而且建置能移到另一條 workflow 時**，自建映像檔才縮短等待。建置留在同一條 workflow 時，測試的 job 變短，人等的時間卻沒有比快取命中短。lockfile 常改時，每改一次就要多等一次建置。
- **不希望測試受 apt 鏡像站影響時**，自建映像檔讓測試的 job 不再連到鏡像站，只有重建映像檔時才會連。跑過 `install-deps` 的 30 個 job 裡出現一次 187 秒的離群值，使用映像檔的 10 個沒有出現；次數太少，不足以比較兩者變慢的頻率，成立的依據是少了一個外部來源。
- **測試的結果要在每次執行都一致時**，例如比對截圖，同一個 tag 的映像檔裡作業系統、字型與瀏覽器的版本都相同，這項好處跟省下多少秒無關。lockfile 改變而重建時，`node:24-bookworm-slim` 與 apt 套件可能已經更新，字型也可能跟著變；要跨重建固定基底，`FROM` 改用映像檔的 digest（內容的雜湊，見 [Image Digest](/devops/ci/knowledge-cards/image-digest/)），apt 套件仍然要另外指定版本。
- **準備時間只佔 job 的一小部分時**，這些做法都省不了多少，要處理的是執行時間：換核心數較多的機器與拆分測試各自的條件，寫在 [CI pipeline 的成本面向：排隊、準備與執行時間、計費方式與合併造成的重跑各自的降低手段，以及 runner 配置的判斷](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈換大機器：核心數、單價與執行時間〉。

佔比介於中間時，拿最大那一段的秒數乘上每月的 job 數，得到最多能省下的等待，再跟維護快取或映像檔的工時比較；同一篇的〈選 runner 配置時要查的變數〉寫了怎麼比。

帳單依進位後的分鐘數計算：GitHub 託管的 runner 把每個 job 的時間各自進位到整分鐘（[Actions runner pricing](https://docs.github.com/en/billing/reference/actions-runner-pricing)），所以省下的秒數要讓進位後的分鐘數變少，帳單才會下降。上表測試 job 的中位數都不到一分鐘，在私有 repo 裡都算 1 分鐘，省下的只有等待。自建映像檔每次多一個建置的 job，多算 1 分鐘，重建的那一次是 90 秒，算 2 分鐘；一個月跑幾百次時，這項差額要乘上次數。公開 repo 使用標準 runner 不計費（[GitHub Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions)）。

## 快取與自建映像檔降低與帶進的成本

各面向的定義在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈成本的面向〉：

| 面向           | 快取                                                                                   | 自建映像檔                                                                                                                                                                         |
| -------------- | -------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 知識成本       | 帶進：要懂 key、分支的讀取範圍與命中率                                                 | 帶進：要懂 Dockerfile、GHCR 的權限與容器裡的 `HOME`                                                                                                                                |
| 重複與遺忘成本 | 幾乎沒有：key 跟著 lockfile 變，不必人工更新                                           | 帶進：基底映像檔要有人更新，舊的 tag 要有人清理                                                                                                                                    |
| 可見性成本     | 帶進：要看步驟紀錄才知道是否命中                                                       | 降低：安裝的指令集中寫在 Dockerfile 裡。帶進：實際裝了哪些套件與版本，要進映像檔裡查                                                                                               |
| 等待成本       | 降低：命中時省下約 4.5 秒。帶進：沒有命中時多花約 5 秒存檔                             | 降低：測試的 job 少約 17 秒。帶進：等建置的 job，映像檔已存在時約 13 秒，要重建時約 90 秒                                                                                          |
| 資源成本       | 帶進：每一份約 264 MB，佔用 repo 的快取上限（預設 10 GB）                              | 帶進：每一個 tag 約 531 MB                                                                                                                                                         |
| 財務成本       | 進位後的分鐘數不變時，不影響帳單                                                       | 帶進：私有 repo 每次多算一個建置 job 的分鐘數。GHCR 的儲存與流量目前免費（[GitHub Packages billing](https://docs.github.com/en/billing/concepts/product-billing/github-packages)） |
| 協作成本       | 不明顯                                                                                 | 不明顯                                                                                                                                                                             |
| 故障面與責任   | 快取遺失時退回下載，job 照樣完成；`install-deps` 仍然依賴 apt 鏡像站，跟沒有快取時相同 | 降低：測試的 job 不再依賴 apt 鏡像站，重建時仍然依賴。帶進：GHCR 連不上或權限設錯時，所有測試都不能跑                                                                              |

## 沒有驗到的範圍：相依套件多的專案、官方映像檔、截圖與映像檔的更新

- **相依套件很多的專案**：這個專案的 `npm ci` 只花 2 秒，npm 快取的效果看不出來。快取 `~/.npm` 省下的是下載，`npm ci` 解壓縮與寫入 `node_modules` 的時間照樣要花；要知道自己的專案省下多少，設好快取之後跑兩次，拿第二次「還原加安裝」的秒數，跟沒有快取時安裝的秒數比較。
- **Playwright 官方的映像檔**：`mcr.microsoft.com/playwright` 已經裝好瀏覽器與系統套件，不必自己建置，也就沒有建置 job 的等待；沒有量它的下載時間。它的 tag 要跟專案的 Playwright 版本一致，否則 Playwright 找不到對應版本的瀏覽器。
- **截圖比對**：只計算了字型的數量，沒有比較有無字型時的截圖。
- **映像檔的更新**：tag 只跟 lockfile 與 Dockerfile 有關，基底映像檔發布安全更新時 tag 不變，映像檔不會自己重建。要定期重建時，得另外加排程。

## 清理實驗留下的映像檔、快取與分支

實驗留下 GHCR 上的映像檔、repo 的快取與遠端分支。列出映像檔的登入權杖要有 `read:packages` 權限，刪除要有 `delete:packages`，`gh auth login` 預設不含這兩項，用 `gh auth refresh -s read:packages` 補上。先列出快取與映像檔，確認之後才刪：

```bash
gh cache list -R <owner>/<repo> --ref refs/heads/<實驗分支>
gh api "users/<owner>/packages/container/<映像檔名稱>/versions" --jq '.[] | "\(.id) \(.metadata.container.tags)"'
```

```bash
gh cache delete <快取的 id> -R <owner>/<repo>
git push origin --delete <實驗分支>
```

`<映像檔名稱>` 是 workflow 裡 `ci-playwright` 那個位置的名稱；repo 屬於組織時，`users` 換成 `orgs`。`<快取的 id>` 是 `gh cache list` 輸出的第一欄。映像檔在 GitHub 的 Packages 頁面刪除。快取放著不刪時，超過 7 天沒有被讀取就會由 GitHub 移除；映像檔沒有這種期限。
