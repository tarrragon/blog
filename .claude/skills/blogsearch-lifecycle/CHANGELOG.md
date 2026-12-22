# blogsearch-lifecycle 版本紀錄

新到舊。版號規則與兩個住址（本檔與 `SKILL.md` frontmatter 的 `metadata.version`）見專案的 skill 同步規範。

**Version**: 2.2.0 — 第二輪審查的修正。全量重建改成一條 `make rebuild`（原本先 `build` 再直接跑 `bin/blogsearch`），步驟補「確認結果」；使用者已經明說要重建時不再等同意、全量重建進行中要語意搜尋時直接查舊的 index，兩處原本各有兩種讀法；寫明 `Error 3` 是程式的 exit、哪些指令不會先重編。增量與全量一致的手動比對換成 `cmd/ingest_test.go` 的測試。刪掉 Linux `pgrep` 等待迴圈那一列：沒有步驟會用到等待迴圈

**Version**: 2.1.0 — 審查 2.0.0 之後的修正。`ingest` 不帶 `-full` 時不再自己改跑全量：沒有 index、讀不出來、切塊版本或模型不同時印 `needs full rebuild` 並以 exit 3 結束，全量重建一律帶 `-full`；更新時機改成直接跑 `make ingest`、照輸出決定下一步，取代原本「先跑 `status` 再依 exit 判斷」的表。更正與實測不符的內容：經 make 跑時 exit 是 2；Ollama 連不上的成因改看錯誤結尾的 `operation not permitted` 或 `connection refused`（log 會累積舊的 `Listening on`，0 毫秒失敗也分不出成因）；`-content` 路徑錯印的是 `walk error`；`truncate: true` 對中文長文沒有作用；第一個 `##` 之前的 chunk 沒有段標；檢索 MCP 不用這份 index。全量重建另成一節，估時改用檔數。程式另修：圍欄巢狀或縮排時段標切錯（`chunk.Version` 改為 `sections-v2`，既有 index 要全量重建一次）、只有 frontmatter 的檔每次都算成 changed、存檔失敗留下暫存目錄

**Version**: 2.0.0 — 流程改為增量更新：blogsearch 的 `ingest` 以檔案內容 hash 只重算改過與新增的檔、移出已刪除的檔，切塊版本或模型改變時自動全量重建；`status -content` 回報 changed／added／removed 並以 exit 3 表示過時，取代原本的 jq 比對；觸發規則改成提交、推送或拉取到 `content/` 變動之後直接跑增量更新，全量重建仍先問並說出耗時；前置條件改成 Ollama 由 launchd 常駐（`brew services`），拿掉從 agent 指令雙重 fork 啟動 `ollama serve` 的做法；補 sandbox（macOS）需要 `allowLocalBinding` 的原因與連線檢查、`GOCACHE` 改到暫存目錄；失敗處理補 context length 400、磁碟滿；驗證補增量與全量一致的比對。來源：2026-12-10 在 sandbox 開著的 macOS 上建置 index，實際碰到 Ollama 連線被 sandbox 擋、`/api/embed` 拒絕超長 chunk、磁碟滿三種失敗

**Version**: 1.5.0 — 偵測觸發表補一列「刪除、搬移或改名 content 的檔案」（偵測直接比對 `meta.json` 的 `metas[].source` 在工作樹裡存不存在。審查時先後試過 `git log --since=<meta.json 的修改時間> --diff-filter=DR`：`--name-only` 對改名印新路徑，2026-10-27 實跑 405 行裡 369 行是還存在的路徑；改取舊路徑之後仍有反例，分支上較早提交的搬移在 ingest 之後才 fast-forward 進 main 時查不到，ingest 進行中提交的也查不到，還沒提交的改動也看不到。比對 index 自己記的路徑沒有這些反例，同一天在 3828 個路徑的 index 上列出 315 個已經不存在），提醒表補同一個情境並附耗時，「說出耗時」從單篇文章的提示擴大到每一種提示，description 補觸發詞「content 搬移」（同時刪掉「適用於有 blogsearch 語意搜尋工具的專案」以免超過 250 字元）。來源：2026-10-27 把五個資料夾收進 content/devops/ 之後，index 裡 399 頁的路徑都過時，而原本的觸發表只列「寫完新文章」與「git pull」，搬移對不到任何一列

**Version**: 1.4.3 — 失敗處理表補一列：Linux procps 的 `pgrep -f` 會匹配等待迴圈自己的 shell，迴圈在 ingest 結束後停不下來；macOS 的 BSD pgrep 預設排除祖先行程不受影響（debian procps-ng 4.0.4 與 macOS 各實測一次，方括號 pattern 在 Linux 上正常結束）

**Version**: 1.4.2 — 耗時實測補 2026-09-29 一筆（3830 檔 / 33092 chunks / 2182 秒）；兩次速度差到每秒 1.1 與 1.8 檔，推估改成開跑後讀進度換算當次速度

**Version**: 1.4.1 — 術語校正：判準全數改為判斷標準（動作修飾語縮為「X 標準」、狀態義改為「X 條件」）。判準的語域在哲學與教育評量、工程讀者解析不了——五份低階模型探針一致回報非通用

**Version**: 1.4.0 — 全量 rebuild 的真實成本進 SOP：耗時改為按當前規模推估（2026-08 實測 3510 檔 / 29863 chunks / 3296 秒，取代過時的「約 4 分鐘」）、明寫無增量模式與它對 rebuild 時機的影響、補雙重 fork 的脫離跑法（掛在 agent 背景工作下會連同 ollama 一起被回收、經管線的輸出會被緩衝到看不見進度）；失敗處理表加這兩種形態；提示規則補「說出耗時量級再問要不要跑」

**Version**: 1.3.0 — SOP 改用 Makefile target（install / ingest / verify）、description 補 ingest 觸發詞
