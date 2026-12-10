---
name: blogsearch-lifecycle
description: "blogsearch 向量 index 的生命週期管理：偵測 index 過時或不存在、增量更新與全量重建、Ollama 常駐與 sandbox 連線。觸發詞：blogsearch、rebuild index、ingest、增量更新、語意搜尋、index 過時、content 變動、content 搬移、pull 後更新、提交後更新。Use when content changes make the index stale or semantic search is needed."
license: MIT
metadata:
  version: 2.0.0
  category: tooling-lifecycle
---

# Blogsearch Index 生命週期管理

管理 `blogsearch` 向量搜尋工具的 index：什麼時候更新、怎麼更新、怎麼驗證。向量 index 是 derived artifact（不進 git，在 repo 根目錄的 `.blogsearch/`），content 變動之後要更新才反映最新內容。

`ingest` 預設是**增量更新**：以檔案內容的 sha256 比對 index 記下的 hash，沒變的檔沿用舊的 chunk 與向量，改過與新增的檔重新切塊、重新 embedding，已經不在 `content/` 的檔移出 index。index 不存在、帶 `-full`，或 index 記的切塊版本（`chunk.Version`）或 embedding 模型跟目前的程式不同時，改成全量重建。

## 前置條件

- **Ollama 由 launchd 常駐**：`brew services start ollama`（使用者執行一次；登入後自動啟動）。不用 `ollama serve &` 從 agent 的指令啟動：那個行程是 agent 工作的子行程，session 結束或背景工作被回收時一起消失。brew 提示 label migration 時改跑 `brew services restart ollama`。
- **embedding 模型**：`nomic-embed-text`。沒有時 agent 透過 API 下載：`curl -sS -m 600 http://127.0.0.1:11434/api/pull -d '{"model":"nomic-embed-text","stream":false}'`。
- **sandbox 開著時（macOS）**：sandbox 裡的指令預設連不到 localhost，要在 `.claude/settings.local.json` 設 `sandbox.network.allowLocalBinding: true`（使用者決定與設定，agent 不改設定檔）。`allowedDomains` 只管經過 proxy 的連線，而 Claude Code 對 localhost 設了 `NO_PROXY`、Go 的 HTTP client 也不讓 loopback 走 proxy，所以白名單對 blogsearch 沒有作用。
- **build**：`cd scripts/blogsearch && make build`。sandbox 擋住寫 `~/Library/Caches/go-build` 時，指令前加 `GOCACHE=$TMPDIR/gocache`。

連線檢查：`curl -sS -m 5 http://127.0.0.1:11434/api/version` 回 `{"version":...}` 代表連得上；`Couldn't connect to server` 而 0 毫秒就失敗，多半是 sandbox 沒開 `allowLocalBinding`，不一定是 Ollama 沒跑。

## 偵測 index 過時

```bash
bin/blogsearch status -index .blogsearch -content content
```

在 repo 根目錄跑。輸出與 exit：

| 輸出 | exit | 意思 |
| --- | --- | --- |
| `ollama: ok (...)` | — | Ollama 連得上、模型在 |
| `content: N files [changed C, added A, removed R]`，三個數字都是 0 | 0 | index 是最新的 |
| 同一行，有任何一個數字不是 0 | 3 | 有 C+A 個檔要重算、R 個檔要移出；跑增量更新 |
| `stale: scheme differs ...` | 3 | 切塊版本或模型換了，下一次 ingest 是全量重建 |
| `no index found` | 1 | index 不存在，下一次 ingest 是全量重建 |

`removed` 涵蓋刪除、搬移與改名（搬移在 index 裡是舊路徑 removed、新路徑 added）。比對的是工作樹，已提交與還沒提交的改動都算進去。

## 什麼時候更新

| 情境 | 行為 |
| --- | --- |
| 這個 session 提交並推送了 `content/` 的改動 | 推送之後跑 `status`；exit 3 而且不是 scheme 變更時，直接跑增量更新，不另外問 |
| `git pull` 或 fast-forward 拿到 `content/` 的變動 | 同上 |
| 使用者要語意搜尋 | 先跑 `status`；過時就先增量更新再查 |
| 使用者明說 rebuild、更新搜尋 | 照指示跑 |
| `status` 印 `stale: scheme differs` 或 `no index found` | 提示「要全量重建，以目前規模約 X 分鐘」，使用者同意再跑 |
| Ollama 連不上 | 不更新，在最後一則總結寫出 `status` 的輸出與要跑的指令 |

增量更新的成本跟改動的檔數成正比，改幾篇只要幾秒，所以提交與拉取之後直接跑；全量重建以分鐘計，要說出耗時、讓使用者決定時機。

## 指令

所有指令都在 `scripts/blogsearch/Makefile`：

```bash
cd scripts/blogsearch
make ingest    # 增量更新（index 不存在或 scheme 變了時自動全量）
make rebuild   # 強制全量重建
make stale     # = status -content；exit 3 代表過時
make verify    # status + 一個測試查詢
```

增量更新的輸出逐檔列出重算的檔與移出的檔，最後一行是 `done (incremental): N files [kept K, changed C, added A, removed R], M chunks in Ts`。kept 加 changed 加 added 等於 N。

**全量重建的耗時**：2026-12-10 在本機實測，全量重建 4450 檔、59817 個 chunk 花了 2248 秒（約 37 分鐘）；增量更新改了 10 檔時花了 13 秒。問使用者時照 chunk 數的比例估。全量模式的 log 每送出一批向量（`-batch` 的 8 倍個 chunk）才印一行，行數不是處理完的檔數，看進度用最後一行的檔名在 `content/` 依字母排序的位置。開跑前 `find content -name '*.md' | wc -l` 取檔數，耗時大致跟 chunk 數成正比。全量重建要放進 harness 的背景工作，輸出直接導進檔案（`bin/blogsearch ingest ... > <暫存目錄>/ingest.log 2>&1`），不經管線，進度隨時可讀。Ollama 由 launchd 管，背景工作被回收時它不受影響；ingest 中途中斷時舊 index 保持完整，因為新 index 寫進 `.blogsearch.tmp-<pid>`、全部完成才換上。

## 驗證

- `status` 顯示 chunk 數 > 0、dim 768、`files` 等於 `content/` 的 `.md` 檔數。
- `bin/blogsearch query -index .blogsearch "<一篇已知文章的主題>"` 的前幾名包含那篇文章；每筆結果印出 `heading`，chunk 文字以「文章標題 › 段標」開頭。
- 改過切塊或增量邏輯的程式時，另外驗證增量與全量一致：在暫存目錄放一份小型 content 複本，先全量建、再改一篇、刪一篇、加一篇跑增量，另外對同一份內容全量重建，比對兩邊的 `files`、每個 `(source, chunk_idx)` 的文字與向量（cosine 應為 1.0）。

## 失敗處理

| 錯誤 | 原因 | 修法 |
| --- | --- | --- |
| `ollama not reachable` 或 `Couldn't connect to server`（0 ms） | Ollama 沒在跑，或 sandbox 沒開 `allowLocalBinding` | 先用 `curl` 檢查；log（`/opt/homebrew/var/log/ollama.log`）有 `Listening on 127.0.0.1:11434` 時是 sandbox，請使用者設定；沒有時請使用者 `brew services restart ollama` |
| `ollama has no model "nomic-embed-text"` | 沒下載模型 | 照〈前置條件〉的 API 下載 |
| `status 400: the input length exceeds the context length` | 單一 chunk 超過模型的 context | 程式已在送出時帶 `truncate: true`，切塊也會把超長段落依行與字數再切；仍出現時檢查 `chunk.splitOversized` |
| `no space left on device` | 磁碟或暫存空間滿 | 告訴使用者剩餘空間（`df -h`），不刪別的 session 的暫存檔 |
| `no records to save` | `-content` 路徑錯或目錄是空的 | 檢查參數 |
| 結果品質差 | 切塊或 embedding 模型不適合 | 先跑幾個已知查詢確認；換模型會讓下一次 ingest 自動全量重建 |
| 等 ingest 結束的迴圈在 Linux 上停不下來 | procps 的 `pgrep -f` 會匹配迴圈自己的 shell | 改盯 PID：`while kill -0 <PID>; do sleep 20; done`；或寫成 `pgrep -f '[b]in/blogsearch ingest'` |

## 跟其他流程的關係

- **內容查重**：查重時可用 `blogsearch query` 代替手動翻 collection index。
- **檢索測試與檢索 MCP**：index 是檢索工具（MCP）的資料來源；index 落後內容時，檢索結果會指向已經搬走的檔，評分前先跑 `status`。

版本紀錄在同目錄的 `CHANGELOG.md`。
