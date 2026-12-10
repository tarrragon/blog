# blogmcp

讓本機的 MCP client（Claude Code、agy、Muse Code 這類 coding agent，或接本機模型的 agent）查這個 blog 的 stdio MCP server。資料從網站下載、快取在本機，檢索在本機跑，不需要 clone 這個 repo、不需要 Ollama，也不需要另外架伺服器。

## 資料從哪裡來

Hugo 建站時，`layouts/index.mcp.json` 多輸出兩種檔（設定在 `hugo.toml` 的 `[outputFormats.mcp]`）：

- `/mcp.json`：manifest，列出每個第一層 section 的分片網址與頁數。
- `/mcp/<section>.<sha256>.json`：分片，每篇一筆，內容是網址、原始檔路徑、標題、`description`、tags、正文 h2 的錨點，以及 markdown 原文。

所以網站上看得到的頁面才會進資料：`draft: true` 與未來日期的頁面不建，也就不在分片裡。分片的網址帶內容雜湊，blogmcp 啟動時讀 manifest，只下載網址變了的分片；之後每隔一小時在下一次工具呼叫時再檢查一次。網站連不上時改用快取，並在工具結果裡註明資料是哪一次建站的。

## 三個工具

| 工具           | 做什麼                                                                 |
| -------------- | ---------------------------------------------------------------------- |
| `search_blog`  | BM25 搜尋段落（依 `##` 切段），回傳標題、段標、帶錨點的網址與一段摘要  |
| `read_section` | 讀一段原文；不給段標時回傳 description、開頭一段與段標清單             |
| `list_topics`  | 不給資料夾時列第一層 section；給資料夾時列它底下的文章、子資料夾與網址 |

中文沒有空白分詞，所以 CJK 字元以相鄰兩字為一個詞（bigram），英數字照連續的字母數字切。換句話說的查詢（文章用術語、查詢用一般說法）BM25 找不到，這一類要靠模型換詞再查，或之後加向量檢索。

## 建置與測試

```bash
cd scripts/blogmcp
go build -o ~/bin/blogmcp .

blogmcp sync                       # 下載資料，印出頁數、段數與這次下載的分片數
blogmcp search sandbox localhost   # 在終端機試搜尋
blogmcp topics llm/04-applications
```

在 sandbox 裡建置時，Go 的快取要放在可寫的目錄：`GOCACHE=$TMPDIR/gocache go build ...`。

測試還沒部署的改動時，先把網站建到暫存目錄，再用 `-dir` 讀它，不經網路：

```bash
HUGO_PARAMS_GENERATESOCIALCARD=false hugo --minify -d "$TMPDIR/site"
blogmcp -dir "$TMPDIR/site" search 連線池
```

`HUGO_PARAMS_GENERATESOCIALCARD=false` 關掉社群卡片，因為它建站時要從 GitHub 下載字型，在 Claude Code 的 sandbox 裡會失敗。整份網站約 250 MB，測完就刪掉。

## 接到 MCP client

Claude Code：

```bash
claude mcp add blog -- ~/bin/blogmcp serve
```

其他 client 的設定格式各自不同，要填的都是「指令 `~/bin/blogmcp`、參數 `serve`、傳輸方式 stdio」。Muse Code 的設定檔是 `~/.config/muse/settings.json`，依 Meta 一篇 bug bounty 文章的說明支援 `stdio`；那篇文章的範例裡傳輸欄位有的寫 `transport`、有的寫 `type`，要以 CLI 實際接受的為準。agy 的設定方式還沒有確認。

## 資料格式改版

改 `layouts/index.mcp.json` 輸出的欄位時，同步改 `corpus.go` 的型別，並把模板與 `dataVersion` 的版本號一起加一；舊版的 blogmcp 讀到新版本號時會停下來，提示使用者更新，不會讀錯欄位。
