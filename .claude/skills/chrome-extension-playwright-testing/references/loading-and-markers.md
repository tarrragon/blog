# 載入擴充功能、注入本機頁、用標記判斷跑的是哪一版

本 reference 給以 Playwright 實際載入擴充功能來驗證的做法：全新載入一份建置、讓 content script 注入本機測試頁、開啟擴充功能頁、讀 service worker、停掉 service worker，以及判斷跑的是哪一版程式的標記與正對照。

## 全新載入一份建置

每次測試都全新載入，content script 與 service worker 就一定是當下的建置（它們只在載入時讀檔，見 `chrome-extension-dev-loop` skill）。

1. 把建置輸出複製到暫存目錄，不直接載入使用者瀏覽器正在用的那個資料夾：測試期間改的檔案、加的 manifest 設定會影響使用者的瀏覽器。
2. 以持久 context 載入副本：

   ```js
   const { chromium } = require('playwright')
   const ctx = await chromium.launchPersistentContext('', {
     channel: 'chromium',
     headless: true,
     args: [`--disable-extensions-except=${extDir}`, `--load-extension=${extDir}`]
   })
   const sw = ctx.serviceWorkers()[0] || await ctx.waitForEvent('serviceworker', { timeout: 15000 })
   const extId = new URL(sw.url()).host
   ```

   `extDir` 是副本的絕對路徑。`channel: 'chromium'` 用 Playwright 下載的 Chromium，這個執行檔就是 Chrome for Testing（macOS 上的程式名是 `Google Chrome for Testing.app`），它的新版 headless 模式可以載入擴充功能；`launchPersistentContext` 的第一個引數給空字串，代表用暫存的使用者資料目錄。

   專案用的是 Puppeteer 時，另寫一支暫存的腳本，把 `executablePath` 指向同一個 Chrome for Testing，同樣用 headless 載入（要改專案既有的 E2E 啟動設定時先問使用者，SKILL.md〈測試開出的瀏覽器：關閉與殘留〉規定跑專案的套件時只用它指定的設定）：

   ```js
   const cftPath = require('playwright').chromium.executablePath()   // 或 puppeteer.executablePath()，兩者都是 Chrome for Testing
   const browser = await puppeteer.launch({
     headless: true,                     // Puppeteer 22 起是新版 headless；19 到 21 版寫 headless: 'new'
     executablePath: cftPath,
     args: [`--disable-extensions-except=${extDir}`, `--load-extension=${extDir}`]
   })
   const sw = await browser.waitForTarget(
     (t) => t.type() === 'service_worker' && t.url().startsWith('chrome-extension://'),
     { timeout: 15000 })
   const extId = new URL(sw.url()).host
   ```

   `cftPath` 是 Chrome for Testing 執行檔的絕對路徑，各作業系統與架構的路徑不同，從 `executablePath()` 取，不寫死（macOS arm64 的例子：`~/Library/Caches/ms-playwright/chromium-<版本>/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing`；Playwright 升級時會刪掉舊版號的資料夾）。不指定 `userDataDir` 時，Puppeteer 自己建暫存的 profile、關閉時刪掉，SKILL.md〈測試開出的瀏覽器：關閉與殘留〉的 `pgrep` pattern 也比對得到它；指定了的話，那條 pattern 改成這個目錄名。實測 Puppeteer 22.15 加 Playwright 的 chromium-1217 載入得了。專案的註解或文件寫「headless 載入不了擴充功能」時，可能是舊版 headless 的經驗：跑一次上面的程式碼，15 秒內拿到擴充功能的 service worker 就是載入得了。擴充功能的 manifest 沒有 `background.service_worker` 時沒有 service worker 可等，改開一個擴充功能頁（〈開啟擴充功能頁〉）確認載入。Puppeteer 22.15 沒指定 `executablePath`、又找不到自己下載的 Chrome 時會丟錯；專案的啟動程式另外寫了退回系統 Chrome 的路徑時，用到的是品牌版 Chrome，新版本的品牌版不接受 `--load-extension`（SKILL.md〈限制〉）。
   Puppeteer 的測試本體同樣包在 `try { … } finally { await browser.close() }` 裡。
3. 測試本體包在 `try { … } finally { await ctx.close() }` 裡，測試失敗或丟錯時也關得到瀏覽器。第一次在一台機器上跑時，在 `try` 區塊裡、`close()` 之前跑一次 SKILL.md〈測試開出的瀏覽器：關閉與殘留〉的 `pgrep` 指令，確認它列得出這個瀏覽器；這是測完那一次「沒有輸出」的正對照，列不出來代表 pattern 對不上這台機器的 profile 目錄名。

## 讓 content script 注入本機測試頁

content script 只注入 manifest `content_scripts[].matches` 列出的網址。要在不連外、不登入的情況下驗證注入與訊息往返：

1. 在副本的 `manifest.json` 的 `content_scripts[0].matches` 加上 `http://127.0.0.1/*`。這個改動在載入之前做，不是要測的變因。
2. 用 Node 的 `http.createServer` 在 `127.0.0.1` 的隨機埠開一個回傳簡單 HTML 的伺服器。
3. `page.goto('http://127.0.0.1:<port>/')`，等一兩秒讓 content script 注入。

真實網站才有的 DOM 結構（例如書城的書籍清單）在本機頁上沒有，依賴那些結構的流程照樣要在使用者的瀏覽器上驗證。

## 開啟擴充功能頁

`page.goto(\`chrome-extension://${extId}/<頁面路徑>\`)`，例如 popup 的 HTML 路徑。這是真的擴充功能頁，`chrome.*` API 都是真的；要控制 API 的回應（例如模擬「在某個網站上」），改用 `popup-state-rendering.md` 的假 API 渲染。

頁面上的按鍵會觸發下載時（例如匯出檔），Puppeteer 用 CDP 讓瀏覽器把下載存進暫存目錄，測試再讀那個檔（Playwright 改用 `page.waitForEvent('download')` 取得下載，再呼叫它的 `saveAs(<路徑>)`）：

```js
const cdp = await browser.target().createCDPSession()
// 每一次下載：先建新的空目錄，再重送一次 setDownloadBehavior，才按鍵
await cdp.send('Browser.setDownloadBehavior', { behavior: 'allow', downloadPath: downloadDir })
await page.click(exportButtonSelector)
```

1. `downloadDir` 是暫存目錄裡為這一次下載新建的空目錄，寫絕對路徑；`exportButtonSelector` 是觸發下載的按鍵。每一次下載都換新目錄並重送 `setDownloadBehavior`：只換目錄、沒重送時，瀏覽器照樣存進前一次的目錄，新目錄永遠等不到檔。
2. 按下之後每 200 毫秒列一次 `downloadDir`，出現副檔名是預期格式的檔（例如 `.json`）才讀它的內容；目錄裡只有以 `.crdownload` 結尾的檔時，Chrome 還在寫，繼續等。等 30 秒仍沒有完整的檔，算這一次匯出失敗，截圖頁面看有沒有錯誤訊息。
3. 這個設定作用在瀏覽器預設的 context；測試另外建了 browser context 時，在 `setDownloadBehavior` 帶那個 context 的 `browserContextId`。

## 用標記判斷跑的是哪一版

要知道某段程式是新版還是舊版，在檔案尾端加一行標記，再從外面讀：

| 位置 | 加在檔案尾端 | 讀法 |
|------|------------|------|
| content script | `document.documentElement.setAttribute('data-cs-marker', 'v2')` | `page.evaluate(() => document.documentElement.getAttribute('data-cs-marker'))`；content script 與頁面共用 DOM |
| service worker | `self.__swMarker = 'v2'` | `worker.evaluate(() => self.__swMarker)` |
| 擴充功能頁 | `window.__pageMarker = 'v2'` | 開啟頁面後 `page.evaluate(() => window.__pageMarker)` |

## 停掉 service worker 並確認它停過

```js
const cdp = await ctx.newCDPSession(page)
const statuses = []
cdp.on('ServiceWorker.workerVersionUpdated', (e) => {
  for (const v of e.versions) if (v.scriptURL.includes(extId)) statuses.push(v.runningStatus)
})
await cdp.send('ServiceWorker.enable')
await cdp.send('ServiceWorker.stopAllWorkers')
```

`page` 是任一個已開啟的分頁。之後開啟一個擴充功能頁、呼叫 `chrome.runtime.sendMessage` 就會喚醒 worker。只看 Playwright 的 worker 物件判不出它停過：停掉再喚醒後拿到的可能還是同一個物件。`statuses` 出現 `stopped` 再出現 `starting`、`running`，才算真的停過再喚醒。

## 正對照

結論是「讀到舊版」或「沒有反應」時，加一組正對照：用同一份改過的檔案全新載入擴充功能，確認讀得到新標記。正對照讀不到新標記，代表標記沒寫進去或讀法錯了，前面的結果不能用。正對照不能用 `chrome.runtime.reload()` 做，理由見 SKILL.md〈限制〉。
