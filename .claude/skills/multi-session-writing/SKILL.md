---
name: multi-session-writing
description: 把一篇文章的寫作分給不同 session 時的操作步驟：討論 session 對齊方向、寫綜論、跑完掃描後提交草稿並交接，審查 session 跑多輪審查，延伸文章 session 依 Backlog 寫實務篇。觸發詞：多 session 寫作、分 session 寫、交接審查、交付訊息、草稿先提交、延伸文章 session、審查前清空 session。
metadata:
  version: 0.3.0
---

# 多 session 寫作流程

這份 skill 是本 repo 把一篇文章（或一個模組的綜論）的寫作分給幾個 session 時的操作步驟：每一種 session 依序做哪幾個動作、session 之間怎麼傳訊息、交付訊息帶哪些欄位、審查 session 手上有審查時交付方怎麼等。規則本身在 `docs/rules/writing-process.md`〈分給不同 session 的寫作流程〉：什麼時候拆、三種 session 各自做什麼與不做什麼、為什麼草稿先提交、紀錄分寫在哪兩個 commit。開始之前先讀那一節；這份 skill 與那一節不一致時，以那一節為準。

## 什麼時候用

使用者在這次對話裡要求把寫作分給不同 session 時用。沒有這個要求時，照 `writing-process.md`〈文章產出流程〉在一個 session 裡走完，不用這份 skill。

## session 之間怎麼傳訊息

- Claude Code 用 SendMessage 傳訊息，收件者寫 `ListAgents` 列出的 session 名稱；`ListAgents` 的那一列同時顯示對方是 busy 還是 idle。
- 沒有跨 session 訊息工具的 agent（例如 Codex），把交付訊息全文寫進給使用者的回覆，由使用者轉交。
- 開不開新的 session、什麼時候清空一個 session，由使用者決定，agent 不自己開、不自己清空。
- 審查請求不在審查 session 那裡排隊：一個審查 session 一次只審一件，兩件之間由使用者清空它的 context（規則與理由在〈分給不同 session 的寫作流程〉）。清空之後那個 session 不記得清空之前收到的訊息，所以排在它那裡的請求會跟著消失。

## 討論 session 的步驟

1. **對齊方向**：照 `writing-process.md`〈新文章動筆前對齊方向〉寫出各項，等使用者回覆。使用者修正過哪一項、改成什麼，記進 scratchpad 檔，交付訊息要用。
2. **寫稿到完稿檢查**：照〈文章產出流程〉從更新模組大綱做到完稿檢查。延伸文章的題目在更新模組大綱時登記進模組目錄頁的 `## Backlog`，延伸文章 session 從那裡取題。
3. **提交草稿並推送**：commit message 照〈分給不同 session 的寫作流程〉的草稿 commit 那一項寫，用 `bin/commit-files` 提交，再用 `bin/push-main` 推送。
4. **送交付訊息**：照〈交付訊息的欄位〉寫好，先存進 scratchpad 檔。送之前看 `ListAgents` 裡審查 session 那一列：
   - 顯示 idle、而使用者說過它已經清空（或它是新開的 session）時，用 SendMessage 送出。
   - 顯示 busy，或還沒清空時，不送。用 SendMessage 帶 `notify_when_idle: true`、不帶 `message`，訂一次它變成 idle 的通知；在給使用者的回覆裡寫出交付訊息檔的路徑，以及這件在等哪一個審查 session 完成並清空。收到 idle 通知時，請使用者確認它已經回報手上那件、清空它；使用者說清空了才送。
   - 送出之後收到「手上有審查，完成並清空之後再送」的回覆時，照上一項等。
5. **等結果**：收到一行結果之前不改受審的檔案。收到後轉告使用者；結果附了待決定項目的檔案時，讀那份檔案，把每一項帶給使用者決定，決定之後由討論 session 改稿、提交。

## 交付訊息的欄位

交付訊息只放審查 session 從 repo 讀不到的材料；掃描紀錄已經在草稿 commit 的 message 裡，訊息裡寫 commit hash 就夠。材料超過幾行時寫進交付方的 scratchpad 檔，訊息裡給那個檔案的完整絕對路徑。

| 欄位 | 內容 | 何時必填 |
| ---- | ---- | -------- |
| 審查對象 | 這次要審的每個檔案的 repo 路徑 | 一律 |
| 草稿 commit | 草稿 commit 的 hash；審查以這個版本為準 | 一律 |
| 使用者確認過的方向 | 讀者、切入角度、起點、不寫什麼，以及使用者修正過哪一項、改成什麼 | 一律 |
| 素材說法清單 | 素材裡的外部說法，逐條寫原文或忠實的轉述，不寫發言者的名字；審查 session 核對文章引用素材時有沒有超譯要用 | 素材含外部說法（論壇、問答、訪談、AI 回答）時 |
| frame 建議 | 討論 session 寫稿時已經知道的風險，例如某一節依賴外部素材、某個譯名沒有知識卡；審查 session 只當參考 | 選填 |
| 回報要求 | 「完成後回一行給〈交付方的 session 名稱〉：審查對象、通過與否、修正 commit 的 hash；有待決定的項目時附檔案路徑」 | 一律 |

訊息的範本與一次實際走過的例子在 [references/handoff-example.md](references/handoff-example.md)。

## 審查 session 的步驟

1. **一次一件**：手上有還沒回報的審查時收到別的審查請求，不接，用 SendMessage 回給送來的一方「手上有〈那件的審查對象〉，完成並清空之後再送」。手上那件的交付方送來「暫緩」或換了草稿 commit 的訊息時，以最後一則為準。
2. **讀材料**：用 `git log -1 --format=%B <草稿 commit>` 讀討論 session 留的紀錄與「未跑」的項目，讀交付訊息與它給的 scratchpad 檔。
3. **判定各輪 frame**：讀稿之後自己判定每一輪跑哪些 frame、不跑哪些與理由，照 `multi-round-review` skill 與 `review.md`〈多輪審查〉跑至少三輪。判定歸審查 session：它本來就要讀稿，討論 session 做這個判定要多讀一次稿，用掉的正是拆開要替它省下的 context。受審的是規則類文件時，reviewer 與探針的 prompt 寫死草稿 commit 的 hash。
4. **派探針與冷讀 reviewer**：prompt 只給稿件與任務，不附交付訊息裡的方向、素材說法清單與討論 session 的說明。
5. **修正**：用 Edit 改稿。finding 的修法要改使用者確認過的方向時不修，寫進待決定項目的 scratchpad 檔，每一項寫出位置、finding 與可能的改法。
6. **提交與推送**：commit message 照〈分給不同 session 的寫作流程〉的修正 commit 那一項寫，用 `bin/commit-files` 提交、`bin/push-main` 推送。
7. **回一行**：照回報要求回給交付方，例如 `content/devops/cost-dimensions/：通過，修正 1a2b3c4d`；有待決定的項目時寫 `content/devops/cost-dimensions/：有待討論 session 決定的項目（/絕對路徑/pending.md），修正 1a2b3c4d`。不送完整報告：審查紀錄已經在修正 commit 的 message 裡。
8. **請使用者清空**：回完一行之後，在給使用者的回覆裡寫「這件審查已完成並回報〈交付方〉；下一件審查開始之前，請用 `/clear` 清空這個 session」。

## 延伸文章 session 的步驟

1. **取題**：讀綜論所在模組目錄頁的 `## Backlog`，寫使用者指定的那一項；使用者沒有指定時，列出 Backlog 的項目請使用者選。
2. **走討論 session 的步驟**：對自己那一篇從對齊方向做到等結果，交付對象是審查 session。
3. **更新 Backlog**：寫完的那一項在草稿 commit 裡從 Backlog 刪除（Backlog 不留已完成的項目）。改目錄頁之前跑 `git diff HEAD -- <目錄頁>`：有輸出代表另一個 session 有還沒提交的改動，不改，把要刪的那一項寫進給討論 session 的訊息，由討論 session 改。
4. **要改綜論時**：用 SendMessage 給討論 session 寫出檔案、段標、要改成什麼與理由，不直接改。

## 版本紀錄

版本紀錄在同目錄的 `CHANGELOG.md`。
