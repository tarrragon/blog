---
name: multi-session-writing
description: 把一篇文章的寫作分給不同 session：主 session 討論、對齊方向、寫綜論並跑完掃描後提交草稿與交接，審查 session 跑多輪審查，延伸文章 session 依 Backlog 寫實務篇。觸發詞：多 session 寫作、分 session 寫、交接審查、交付訊息、草稿先提交、延伸文章 session、審查排隊。
metadata:
  version: 0.1.0
---

# 多 session 寫作流程

這份 skill 是本 repo 把一篇文章（或一個模組的綜論）的寫作拆給幾個 session 時的操作手冊：每一種 session 從什麼時候開始做、做哪幾步、交出什麼，以及 session 之間的交付訊息要帶哪些欄位。每一步本身怎麼做，照規則分冊：方向對齊照 `docs/rules/writing-process.md`〈新文章動筆前對齊方向〉，寫稿與掃描照同一份的〈文章產出流程〉，審查照 `docs/rules/review.md`〈多輪審查〉，提交與推送照 `docs/rules/commit-push.md`〈提交〉〈推送〉。這裡只寫跨 session 的順序與交接，不重寫那些規則。

## 什麼時候用這個流程

**使用者在這次對話裡要求把寫作分給不同 session 時才用。** 照這個流程，多輪審查排在草稿 commit 之後，而 `writing-process.md`〈文章產出流程〉的審查那一步要求在 commit 之前跑完。skill 的優先序低於規則分冊，使用者在對話裡的指示高於分冊（`AGENTS.md`〈規則的優先序與住址〉），所以改這個順序的依據是使用者的指示，不是這份 skill。使用者沒有要求時，照〈文章產出流程〉在一個 session 裡走完，不套這份 skill。

拆開的理由：寫一篇文章的輸出本身就佔掉大量 context，多輪審查又會收到大量 reviewer 報告。context 用量高時，Claude Code 每次壓縮 context 都會讓 session 記得的對話內容變得不精確，而討論觀點的那個 session 最需要精確記得使用者確認過什麼。所以討論方向的 session 不跑審查、不寫延伸文章，只收別的 session 回報的一行結果。

## 三種 session 的分工

| session | 開始的時機 | 做的事 | 交出去的產物 |
| ------- | ---------- | ------ | ------------ |
| 主 session（討論與綜論） | 使用者開始討論一個主題 | 問答、對齊方向、寫綜論、跑字句層掃描與工具檢查 | 草稿 commit（commit message 帶掃描紀錄）、一則給審查 session 的交付訊息 |
| 審查 session | 收到交付訊息，而且手上沒有還沒回報的審查 | 判定各輪 frame、跑至少三輪審查、修正、提交修正 | 修正 commit、回給交付方的一行結果 |
| 延伸文章 session | 使用者指定它寫模組 Backlog 裡的某一篇，或修改既有的延伸文章 | 對自己那一篇走一次主 session 的流程 | 自己的草稿 commit 與交付訊息；要改綜論時給主 session 的修改請求 |

延伸文章與審查都可以各自開多個 session。開不開新 session 由使用者決定，agent 不自己開；審查 session 手上排了兩件以上而使用者在等結果時，交付方在給使用者的回覆裡寫出排隊的情形，由使用者決定要不要另開一個審查 session。

session 之間用 Claude Code 的 SendMessage 傳訊息，收件者寫 `ListAgents` 列出的 session 名稱。沒有跨 session 訊息工具的 agent（例如 Codex），把交付訊息全文寫進給使用者的回覆，由使用者轉交。

## 主 session 的步驟

1. **對齊方向**：照 `writing-process.md`〈新文章動筆前對齊方向〉寫出讀者、切入角度、起點、不寫什麼，等使用者回覆。使用者修正過的項目記下來，交付訊息要用。
2. **寫稿到完稿檢查**：照〈文章產出流程〉走更新模組大綱、寫草稿、術語掃描、字句層掃描、結構掃描、完稿檢查這幾步。延伸文章的題目在更新模組大綱那一步登記進模組目錄頁的 `## Backlog`，延伸文章 session 從那裡取題。
3. **不跑審查與探針**：多輪審查、理解探針、術語探針、主謂抽取探針都交給審查 session。在 commit message 裡對這些項目寫「未跑，排在審查 session」；譯名候選（`rg '\p{Han}（[A-Za-z]' <檔案>` 列出的那些）一起列進去，審查 session 才知道要送哪幾個詞給術語探針。
4. **提交草稿並推送**：照 `commit-push.md`〈提交〉用 `bin/commit-files` 提交，在 commit message 裡寫級別判定、字句層逐類表、術語處置、其他檢查（`writing-process.md`〈掃描與探針的紀錄寫進 repo〉），另外寫一段說明這是草稿提交：使用者指定由另一個 session 審查，〈文章產出流程〉的審查步驟因此排在這個 commit 之後。接著照〈推送〉推送。先提交的理由：`bin/commit-files` 的編輯紀錄比對只重播提交者自己 session 的 Edit 與 Write，審查 session 若要提交主 session 寫的內容，工具一定印 `[ASK-USER]`；草稿先提交之後，審查 session 只提交自己的修正，比對通過。
5. **送交付訊息**：欄位見〈交付訊息的欄位〉。
6. **等結果**：收到審查 session 的一行結果之前，主 session 不改審查對象的檔案。同一個檔案有兩個 session 同時在改時，提交的一方會被編輯紀錄比對擋下（`[ASK-USER]`），審查 session 也可能在審一份已經過期的版本。收到結果後轉告使用者；結果附了待決定項目的檔案時，讀那份檔案，把項目帶給使用者決定。

主 session 在字句層掃描跑完、草稿提交之後就交接，不先跑任何一輪審查。

## 交付訊息的欄位

交付訊息只放審查 session 從 repo 讀不到的材料；掃描紀錄已經在草稿 commit 的 message 裡，訊息裡寫 commit hash 就夠。材料超過幾行時寫進交付方 session 的 scratchpad 檔，訊息裡給那個檔案的完整絕對路徑。

| 欄位 | 內容 | 何時必填 |
| ---- | ---- | -------- |
| 審查對象 | 這次要審的每個檔案的 repo 路徑 | 一律 |
| 草稿 commit | 草稿 commit 的 hash；審查以這個版本為準 | 一律 |
| 使用者確認過的方向 | 讀者、切入角度、起點、不寫什麼，以及使用者修正過哪一項、改成什麼 | 一律 |
| 素材說法清單 | 素材裡的外部說法，逐條寫原文或忠實的轉述，不寫發言者的名字；審查 session 核對文章有沒有超譯或扭曲素材時要用 | 素材含外部說法（論壇、問答、訪談、AI 回答）時 |
| 回報要求 | 「完成後回一行：審查對象、通過與否、修正 commit 的 hash」 | 一律 |
| 排序 | 「完成目前的〈對方手上那件審查〉並回報〈那件的交付方〉之後，再開始這一件」 | 收件的審查 session 手上還有沒回報的審查時 |

訊息的範本與一次實際走過的例子在 [references/handoff-example.md](references/handoff-example.md)。

## 審查 session 的步驟

1. **排隊**：照收到的順序做，手上那件回報之後才開始下一件。交付訊息寫了「完成目前的……之後」時照那一句排。
2. **讀材料**：用 `git log -1 --format=%B <草稿 commit>` 讀主 session 留的掃描紀錄與「未跑」的項目，讀交付訊息與它給的 scratchpad 檔。
3. **判定各輪 frame**：審查 session 讀稿之後自己判定每一輪跑哪些 frame、不跑哪些與理由，照 `multi-round-review` skill 與 `review.md`〈多輪審查〉跑至少三輪。判定歸審查 session，因為它無論如何都要讀稿，而主 session 做這個判定要多讀一次稿，用掉的正是這個流程要替主 session 省下的 context。主 session 在交付訊息裡附了 frame 建議時，當成參考。審查對象是規則類文件時，reviewer 與探針的 prompt 寫死草稿 commit 的 hash（`review.md`〈審查規則類文件時〉）。
4. **派探針與冷讀 reviewer 時不附交付訊息**：審查 session 讀過方向說明，是同源的審查者（定義在 `writing-process.md`〈掃描與探針的紀錄寫進 repo〉）；探針與冷讀 reviewer 要的是異源的讀者，prompt 只給稿件與任務，不附方向、素材說法清單與主 session 的說明。
5. **修正**：用 Edit 改稿。修正不改變使用者確認過的方向；finding 的修法要改讀者、切入角度、起點或不寫什麼時，不修，寫進待決定項目的 scratchpad 檔，回報時附路徑。
6. **檢討、提交與推送**：照 `writing-process.md`〈寫完之後的檢討〉判定要不要檢討：它的觸發條件之一是同一類 finding 在兩輪以上的審查裡出現，這只有跑審查的 session 看得到。在修正 commit 的 message 裡寫審查紀錄（輪數、每輪的 frame、finding 數與處置、探針的歸因）、級別與檢討的判定，照 `commit-push.md` 提交並推送。
7. **回一行**：照交付訊息的回報要求回給交付方，例如 `content/devops/cost-dimensions/：通過，修正 1a2b3c4d`；有待決定項目時寫 `……：有待主 session 決定的項目（/絕對路徑/pending.md），修正 1a2b3c4d`。不送完整報告：報告內容已經在修正 commit 的 message 裡。

## 延伸文章 session 的步驟

1. **取題**：讀綜論所在模組目錄頁的 `## Backlog`，寫使用者指定的那一項；使用者沒有指定時，列出 Backlog 的項目請使用者選。
2. **走主 session 的流程**：對自己那一篇從〈主 session 的步驟〉的對齊方向做到等結果，方向對齊也是跟使用者做，交付對象是審查 session。延伸文章 session 對自己那一篇就是主 session。
3. **更新 Backlog**：寫完的那一項在草稿 commit 裡從 Backlog 刪除（Backlog 不留已完成的項目）。改目錄頁之前跑 `git diff HEAD -- <目錄頁>`：有輸出代表另一個 session 有還沒提交的改動，不改，把要刪的那一項寫進給主 session 的訊息，由主 session 改。
4. **要改綜論時回報，不直接改**：綜論的方向是主 session 跟使用者確認的，延伸文章 session 沒有那段對話。用 SendMessage 給主 session 寫出檔案、段標、要改成什麼與理由；主 session 對照使用者確認過的方向判斷要不要改，要改時由它改、它提交。

## 版本紀錄

版本紀錄在同目錄的 `CHANGELOG.md`。
