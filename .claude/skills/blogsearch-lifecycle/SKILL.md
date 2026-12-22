---
name: blogsearch-lifecycle
description: "blogsearch 向量 index 的生命週期管理：偵測 index 過時或不存在、增量更新與全量重建、Ollama 常駐與 sandbox 連線。觸發詞：blogsearch、rebuild index、ingest、增量更新、語意搜尋、index 過時、content 變動、content 搬移、pull 後更新、推送後更新。Use when content changes make the index stale or semantic search is needed."
license: MIT
metadata:
  version: 2.2.0
  category: tooling-lifecycle
---

# Blogsearch Index 生命週期管理

管理 `blogsearch` 向量搜尋工具的 index：什麼時候更新、怎麼更新、怎麼驗證。向量 index 是由 `content/` 算出來的衍生產物，不進 git，在 repo 根目錄的 `.blogsearch/`；`content/` 變動之後要更新，搜尋結果才反映最新內容。

`ingest` 有兩種模式：

- **增量更新**（預設）：以檔案內容的 sha256 比對 index 記下的 hash，沒變的檔沿用舊的 chunk（切塊後的一段文字）與向量，改過與新增的檔重新切塊、重新 embedding，已經不在 `content/` 的檔移出 index。改幾篇只要幾秒。
- **全量重建**（帶 `-full`）：全部的檔重算，以分鐘計。

沒有 index、index 讀不出來，或 index 記的切塊版本（`chunk.Version`）、embedding 模型跟目前的程式不同時，舊的向量不能沿用。不帶 `-full` 的 `ingest` 遇到這幾種情形不會自己改跑全量：它印出 `needs full rebuild: <原因>`，不動 index，以 exit 3 結束。

## 什麼時候更新

下列時機由 agent 直接跑增量更新（`make ingest`，見〈指令〉），不另外問使用者：

- 這個 session 推送了 `content/` 的改動之後。
- `git pull` 或 fast-forward 拿到 `content/` 的變動之後。
- 使用者要語意搜尋時，在查詢之前。全量重建正在跑的時候不先更新，直接查舊的 index，並告訴使用者結果來自舊的 index。
- 使用者說更新搜尋或更新 index 時。

照 `make ingest` 的輸出決定下一步：

| 輸出 | 下一步 |
| --- | --- |
| `done (incremental): …` | 更新完成 |
| `needs full rebuild: …` | 告訴使用者原因與估計的分鐘數，使用者同意之後照〈全量重建〉跑；使用者在這次的指示裡已經明說要重建時直接跑 |
| 其他錯誤（例如 `ollama not reachable …`） | 照〈失敗處理〉處理；這次修不好時，在最後一則總結寫出這一行輸出與要跑的指令 |

## 指令

指令包在 `scripts/blogsearch/Makefile`，在 repo 根目錄用 `make -C` 跑。`ingest`、`stale`、`rebuild` 會先重編 `bin/blogsearch`，所以用的是目前的程式；`verify` 與直接跑 `bin/blogsearch` 用的是上一次編好的，程式改過或 `bin/blogsearch` 不存在時先跑 `build`。`GOCACHE` 指到暫存目錄，是因為 sandbox 擋住寫 `~/Library/Caches/go-build`。

```bash
GOCACHE=$TMPDIR/gocache make -C scripts/blogsearch ingest   # 增量更新
GOCACHE=$TMPDIR/gocache make -C scripts/blogsearch stale    # 只看 index 落後多少，不更新
GOCACHE=$TMPDIR/gocache make -C scripts/blogsearch build    # 只重編
make -C scripts/blogsearch verify                           # status 加一個測試查詢
bin/blogsearch query -index .blogsearch "<查詢文字>"          # 語意搜尋
```

程式以非零的 exit 結束時，make 在最後一行印出那個數字（`make: *** [stale] Error 3` 是程式以 exit 3 結束），make 自己的 exit 則一律是 2。所以經 make 跑的時候看輸出的文字，不看 make 的 exit。

增量更新逐檔列出重算的檔與移出的檔，最後一行以 `done (incremental): N files [kept K, changed C, added A, removed R], M chunks in Ts` 開頭，K＋C＋A 等於 N。

`stale` 印的 `content: N files [changed C, added A, removed R]`，三個數字都是 0 代表 index 是最新的；印 `stale: scheme differs …` 或 `no index found` 時要全量重建。比對的是工作樹，已提交與還沒提交的改動都算進去；搬移與改名在 index 裡是舊路徑 removed、新路徑 added。直接跑 `bin/blogsearch status -index .blogsearch -content content` 時才讀得到它的 exit code：0 是最新、3 是過時或要全量重建、1 是沒有 index 或其他錯誤。

## 全量重建

1. 估時間：`find content -name '*.md' | wc -l` 取檔數，除以 120 是分鐘數。依據是 2026-12-10 在本機的實測：4450 檔、59817 個 chunk 花了 2248 秒。把這個數字告訴使用者；使用者在這次的指示裡沒有明說要重建時，等使用者同意再做下一步。
2. 在 repo 根目錄用 harness 的背景工作跑，輸出直接導進檔案、不經管線（`<暫存目錄>` 是這次工作的暫存目錄）：

   ```bash
   GOCACHE=$TMPDIR/gocache make -C scripts/blogsearch rebuild > <暫存目錄>/ingest.log 2>&1
   ```

3. 看進度：log 每累積 256 個以上的 chunk 才印一行，行數不是處理完的檔數；檔案依路徑排序處理，看最後一行的路徑排在 `content/` 的哪裡。
4. 確認結果：log 的最後一行以 `done (full)` 開頭就是完成，照〈驗證〉檢查；不是的話照〈失敗處理〉。

重建途中舊的 index 照常可以查詢：新 index 全部算完才換上。途中被中斷時舊 index 不受影響，但已經算的部分不會留下，重跑同一條指令要從頭算。

## 前置條件

- **Ollama 由 launchd 常駐**：使用者執行一次 `brew services start ollama`，之後登入時自動啟動；brew 提示 label migration 時，請使用者改跑 `brew services restart ollama`。agent 不用 `ollama serve &` 啟動它：那個行程是 agent 工作的子行程，session 結束或背景工作被回收時一起消失。
- **embedding 模型**：`nomic-embed-text`。沒有時 agent 透過 API 下載：`curl -sS -m 600 http://127.0.0.1:11434/api/pull -d '{"model":"nomic-embed-text","stream":false}'`。
- **sandbox 開著時（macOS）**：sandbox 裡的指令預設連不到 localhost，要在 `.claude/settings.local.json` 設 `sandbox.network.allowLocalBinding: true`，由使用者決定與設定，agent 不改設定檔。`allowedDomains` 只管經過 proxy 的連線，而 Claude Code 對 localhost 設了 `NO_PROXY`、Go 的 HTTP client 也不讓 loopback 走 proxy，所以白名單對 blogsearch 沒有作用。

## 驗證

全量重建之後檢查：

- `make verify` 印的 `chunks` 大於 0、dim 是 768、`files` 等於 `content/` 的 `.md` 檔數。
- 查詢一篇已知文章的主題，前幾名包含那篇文章。每筆結果印出 `heading`，chunk 文字以「文章標題 › 段標」開頭；第一個 `##` 之前的 chunk 沒有段標，`heading` 是空的，文字只以文章標題開頭。

改過 `scripts/blogsearch` 的程式之後：

- 跑 `(cd scripts/blogsearch && GOCACHE=$TMPDIR/gocache go test ./...)`，其中包含增量與全量結果一致的測試，不需要 Ollama。
- 切塊的結果會改變時，換掉 `chunk.Version` 的值，否則沒變的檔會沿用舊的切法；換掉之後既有的 index 要全量重建。

## 失敗處理

| 錯誤 | 原因 | 修法 |
| --- | --- | --- |
| `ollama not reachable …`，結尾是 `operation not permitted` | sandbox 擋住連線 | 請使用者設 `allowLocalBinding`（〈前置條件〉） |
| `ollama not reachable …`，結尾是 `connection refused` | Ollama 沒在跑 | 請使用者跑 `brew services restart ollama` |
| `ollama has no model "nomic-embed-text"` | 沒下載模型 | 照〈前置條件〉的 API 下載 |
| `status 400`，內容含 `the input length exceeds the context length` | 單一 chunk 超過模型的 context；送出時帶的 `truncate: true` 對中文長文沒有作用（Ollama 0.23.2 實測） | 切塊時會把超長段落依行與字數再切；仍出現時檢查 `chunk.splitOversized` |
| `failed to initialize build cache … operation not permitted` | sandbox 擋住寫 Go 的 build cache | 指令前加 `GOCACHE=$TMPDIR/gocache` |
| `no space left on device` | 磁碟或暫存空間滿 | 告訴使用者剩餘空間（`df -h`），不刪別的 session 的暫存檔 |
| `walk error: lstat …: no such file or directory` | `-content` 的路徑錯 | 檢查參數與執行的目錄 |
| `no records to save` | `-content` 的目錄裡沒有帶內文的 `.md` | 檢查參數 |
| 結果品質差 | 切塊或 embedding 模型不適合 | 先跑幾個已知查詢確認；換模型之後要全量重建 |

## 跟其他流程的關係

- **內容查重**：`blogsearch query` 可以多找一批候選；用什麼工具判定有沒有重疊，照 `docs/rules/content-folders.md`〈寫之前要做的查核〉。
- **檢索測試**：blogsearch 那一組的 index 從測試用的 `content/` 快照另外建（`scripts/retrieval-bench/DESIGN.md`），檢查它有沒有過時時，`status` 的 `-index` 指到那份 index、`-content` 指到那份快照。

版本紀錄在同目錄的 `CHANGELOG.md`。
