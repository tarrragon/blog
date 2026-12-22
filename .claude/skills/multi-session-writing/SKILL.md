---
name: multi-session-writing
description: 把一篇文章、一個模組或一支 skill 與它的規則分冊的寫作分給不同 session 時的操作步驟：討論 session 提交標記待審的草稿，審查 session 清空後用 bin/review-queue 挑待審單位審查並在修正 commit 寫 Reviewed，延伸文章 session 依 Backlog 寫延伸文章。觸發詞：多 session 寫作、分 session 寫、審查 session、待審查、審下一個、Review-Pending、Reviewed、review-queue、延伸文章 session。
metadata:
  version: 0.9.0
---

# 多 session 寫作流程

這份 skill 是在本 repo 把一篇文章、一個模組，或一支 skill 與它改到的規則分冊的寫作分給幾個 session 時的操作步驟：討論 session、審查 session 與延伸文章 session 各自依序做哪幾個動作、草稿 commit 的 message 要寫哪些欄位、`bin/review-queue` 的輸出怎麼讀。規則本身（含名詞的定義與每一條的理由）在 `docs/rules/multi-session.md`，開始之前先讀那一份；這份 skill 與那一份不一致時，以那一份為準。

## 什麼時候用

使用者這次的指示屬於 `multi-session.md`〈什麼時候拆，三種 session〉列的其中一種時用（討論 session、審查 session、延伸文章 session）。都不是時，照 `writing-process.md`〈文章產出流程〉在一個 session 裡走完，不用這份 skill。

## 交接寫在 commit message 裡

討論 session 推送帶 `Review-Pending` 的草稿就完成交接，審查 session 從 `bin/review-queue` 找到它。一個草稿 commit 只寫一個審查單位；單位名的取法（分大小寫，延伸文章用 `content/` 底下的路徑去掉 `.md`）在 `multi-session.md`〈交接：`Review-Pending` 與 `Reviewed`〉。

trailer 是 commit message 的最後一段，前面空一行，段裡每一行都寫成 `Key: value`，`Co-Authored-By` 也在同一段；段裡不夾別的文字（例如 `級別：規則級`），夾了的話 git 多半不把整段當 trailer。寫進正文的 `Review-Pending:` 不算 `Review-Pending` 標記。下面 `Reviewed` 那一段範例的 hash 是示意：

```text
Review-Pending: multi-session-writing
Co-Authored-By: ...
```

```text
Reviewed: 1a2b3c4d 5e6f7a8b
Co-Authored-By: ...
```

各輪之間的修正 commit 在同一段寫 `Review-Round: <單位名>`，不寫 `Reviewed`。`Reviewed` 的 hash 至少 7 碼，以半形空白或半形逗號分隔。

## `bin/review-queue` 的讀法

不帶參數跑時，stdout 每個待審單位一組，依最舊的待審 commit 排序，最舊的排第一：

```text
unit: multi-session-writing
  pending: 1a2b3c4d feat(skills): 新增 multi-session-writing（草稿）…
  pending: 5e6f7a8b docs(rules): writing-process 新增…
  latest: 5e6f7a8b
  file: .claude/skills/multi-session-writing/SKILL.md
  file: docs/rules/writing-process.md
```

- `pending` 是這個單位的待審 commit，由舊到新。
- `latest` 是這個單位最新的待審 commit，只用來看最新推進來的是哪一個；受審版本照 `review.md`〈審查規則類文件時〉的「prompt 寫死受審版本」那一款取。
- `file` 是這幾個待審 commit 改過的檔案，加上這個單位的草稿最近一次被 `Reviewed` 列到之後的 `Review-Round` commit 改過的檔案。
- stderr 結尾的計數 `N pending unit(s), M pending commit(s) of K marked commit(s)` 的讀法在 `multi-session.md`〈交接：`Review-Pending` 與 `Reviewed`〉。
- stderr 的警告，每一則都寫出是哪個 commit 帶了那一行。「……多半是漏列了」那一則在之後的 commit 補列之後就不再印；其餘幾則寫在改不掉的 git 歷史裡，之後每次執行都會再印。先讀出警告指的單位（修正 commit 看標題；草稿 commit 跑 `git log -1 --format='%(trailers:key=Review-Pending,valueonly)' <hash>`），再照下面各則判斷處理過沒有；牽涉這次在審的單位以外、而判成還沒處理過的，照 `multi-session.md`〈停下來交給使用者的情形〉寫進給使用者的回覆，不開始審：
  - 「<修正 commit> 的 `Reviewed` 列的 <hash> 對不到任何 commit」或「同時對到 N 個 commit」：提交那個修正 commit 的審查 session 把 hash 打錯、不足 7 碼或前綴太短，那個 hash 不算任何一個審過。單位是這次要審的、而那個修正 commit 不是這個 session 提交的時，不判處理過沒有，照 `multi-session.md`〈停下來交給使用者的情形〉；是這個 session 自己最後一輪提交的時，照〈審查 session 的步驟〉的「提交與推送」補列。其餘的單位：不在 stdout，或 `bin/review-queue --history <單位名>` 裡比那個修正 commit 舊的 `draft:` 底下都有 `reviewed-by:`，代表之後已經有 commit 的 `Reviewed` 列了那幾個草稿，已經處理過。
  - 「<草稿 commit> 比 <修正 commit> 舊，……多半是漏列了」：這個草稿 commit 還是待審。成因是提交那個修正 commit 的審查 session 審了同一個單位卻沒列它，或它是那次挑單位之後才推進來的草稿；處置相同：單位是這次在審的、而這個 hash 在記下的 `pending` 裡時，在這次最後一輪的 `Reviewed` 一起列出。
  - 「<修正 commit> 的 `Reviewed` 列到 N 個單位」：那個修正 commit 列了另一個單位的草稿 commit，`bin/review-queue` 因此不再列出那個單位。跑 `bin/review-queue --history <另一個單位名>`：被列到的那個草稿底下有一行 `reviewed-by:`，而那一行的修正 commit 標題寫著另一個單位名時，已經處理過。
  - 「<草稿 commit> 帶了 N 個單位的 Review-Pending」：那個草稿 commit 不合 `multi-session.md`〈交接：`Review-Pending` 與 `Reviewed`〉「一個草稿 commit 只寫一個審查單位」。這個 commit 已經不在 stdout 的 `pending` 裡時，已經處理過；還是待審時，照 `multi-session.md`〈停下來交給使用者的情形〉處理。
- `bin/review-queue --history <單位名>`：討論 session 找修正 commit 用，每個 `draft:` 底下的 `reviewed-by:` 是列到它的修正 commit。輸出格式與計數的讀法在工具的檔頭。
- `bin/review-queue --check <單位名>`：審查 session 挑單位時與最後一輪提交之前用；討論 session 補寫自己的單位時，補寫之前與提交之前各用一次，提交之前那一次的 `dirty:` 是自己的補寫造成的，只看 `state:`（`multi-session.md`〈不改別的單位的檔案〉的「補寫自己的單位」）。`base:` 是工具讀到的那一條歷史（通常是本地 `main`）最新的 commit，記進審查筆記、當第一輪的受審版本。挑單位時，`behind:`、`state: in-progress` 或 `dirty:` 行照 `multi-session.md`〈停下來交給使用者的情形〉不開始；最後一輪提交之前跑時，`state:`、`round:` 與 `dirty:` 是自己的 `Review-Round` 與還沒提交的修正造成的，不看；`behind:` 照 `multi-session.md`〈停下來交給使用者的情形〉，`new-draft:` 是這個單位還帶 `draft: true` 的新文章。各行的定義與計數在工具的檔頭。
- `bin/review-queue --file <路徑>`：判定延伸文章 session 用，讀法在 `multi-session.md`〈什麼時候拆，三種 session〉。
- exit 2：參數不對、不在 repo 裡、淺 clone、git 指令失敗、`--file` 的路徑在讀到的歷史裡不存在，或 `--check` 的單位沒有待審 commit（單位名打錯、已經審完，或草稿的 trailer 沒被讀到），照 stderr 改，這時不印計數；討論 session 補寫自己的單位、在提交之前碰到 `--check` 的 exit 2 時，不提交，照 `multi-session.md`〈停下來交給使用者的情形〉。

## 討論 session 的步驟

使用者要求處理某個單位的修正 commit 裡「待討論 session 決定」的項目時（多半是新開的 session），從「等審查結果」那一步開始，方向從那個單位的草稿 commit 的 message 讀。

1. **對齊方向**：照 `multi-session.md`〈紀錄寫在草稿 commit 與修正 commit〉方向段的各組，寫出這個單位要寫的各組，交給使用者、等使用者回覆；使用者修正過哪一項、改成什麼，寫進之後草稿 commit 的方向段。
2. **寫稿到完稿檢查**：照 `writing-process.md`〈文章產出流程〉從更新模組大綱做到完稿檢查，第一次改每個檔案之前照 `multi-session.md`〈不改別的單位的檔案〉跑 `bin/review-queue`。延伸文章的題目在更新模組大綱時登記進模組目錄頁的 `## Backlog`。`content/` 的新文章在 frontmatter 帶 `draft: true`。
3. **提交草稿並推送**：commit message 照 `multi-session.md`〈紀錄寫在草稿 commit 與修正 commit〉的草稿 commit 那一項寫，範本在 [references/handoff-example.md](references/handoff-example.md)。提交之前再跑一次 `bin/review-queue`（`multi-session.md`〈不改別的單位的檔案〉「提交含這個檔案的 commit 之前」那一次）。這次有新增 `content/` 的文章時，提交之前另外跑 `rg -cH '^draft: true' <這次新增的每一篇文章...>`，每一篇都要出現在輸出裡，沒出現的補上 `draft: true` 再提交：草稿提交到本地 `main` 之後，別的 session 可能先把它推出去。用 `bin/commit-files` 提交；分成幾個 commit 時，全部寫完才連續提交。提交之後隨即用 `bin/push-main` 推送，再跑 `bin/review-queue`，確認這次推送的每一個草稿 commit 的 hash 都在這個單位的 `pending:` 裡（改到共用 skill 時不跑 `skill-sync push`：`docs/rules/skills.md`〈推送前的檢查〉的「這支 skill 沒有待審的草稿」那一項不成立）。`pending:` 缺了其中一個 hash 時，對那個 hash 用 `git log -1 --format='%(trailers)' <hash>` 看原因：
   - 輸出空白：git 沒把那一段讀成 trailer（段裡夾了別的文字、前面沒空一行，或它後面還有一段文字）。
   - 輸出有其他 key 而沒有 `Review-Pending`：`Review-Pending` 寫在最後一段之前的另一段。
   - 輸出有 `Review-Pending` 而值是空的：單位名漏寫，這個 commit 沒有標記。
   - 輸出的單位名跟這次的不同：單位名打錯，`bin/review-queue` 把這個 commit 算在打錯的那個單位名底下。

   已經推送的 commit 不 amend、不強制推送；在給使用者的回覆裡寫出這個 hash、審查單位名與原因，怎麼補標記由使用者決定；這份草稿改到共用 skill 時另寫的一句，在 `multi-session.md`〈停下來交給使用者的情形〉「草稿 commit 不在 `bin/review-queue` 列出的單位裡」那一款。
4. **在回覆裡交代**：在給使用者的回覆裡寫出審查單位名與草稿 commit 的 hash、審查 session 要在清空之後才開始，以及 `multi-session.md`〈草稿先提交也要推送〉列的草稿上線情形裡這次碰到的那幾種。
5. **等審查結果**：`bin/review-queue` 不再列出這個單位之前，不改這個單位 `file:` 列出的檔案；推送之後、`bin/review-queue` 還列著這個單位時，要補寫跟這個單位互相補充的內容、跟原草稿一起送審的話，照 `multi-session.md`〈不改別的單位的檔案〉的「補寫自己的單位」判斷能不能補寫，能的話照「對齊方向」到「在回覆裡交代」這幾步做。不再列出之後，跑 `bin/review-queue --history <單位名>`（單位名打錯的草稿，用打錯的那個名字跑），讀這次送審的每個 `draft:`（這個 session 推送的草稿 commit；新開的 session 取 `--history` 輸出裡最後一行 `reviewed-by:` 的 commit（輸出由舊到新），讀它的 `Reviewed` 列的那幾個）底下每一行 `reviewed-by:` 的 commit 的「待討論 session 決定」段（`git show -s --format='%b' <hash>`）；讀到的是補列 hash 的 commit 時，照它正文寫的 hash 讀最後一輪修正 commit。把每一項帶給使用者決定，決定之後改稿；判斷是否再送審改稿、單位什麼時候完成，照 `multi-session.md`〈討論 session〉。
6. **收到延伸文章 session 的交付時**：使用者轉來延伸文章 session 要改的目錄頁內容或綜論的改法時，照對齊過的方向決定改不改，改的話照「寫稿到完稿檢查」到「在回覆裡交代」這幾步提交，審查單位名照 `multi-session.md`〈交接：`Review-Pending` 與 `Reviewed`〉的取法。要改的檔案在自己還沒審完的單位的 `file:` 裡時，照「等審查結果」那一步的補寫判斷：能補寫就照那一步，從「對齊方向」做起併進那個單位；不能補寫時先不改，在回覆裡告訴使用者這份交付排在那個單位審完之後，到「等審查結果」那一步跟「待討論 session 決定」的項目一起改。

## 審查 session 的步驟

1. **確認是清空之後**：審完上一個單位之後要先由使用者清空 context。這個 session 的對話裡還有上一個單位的審查時，不開始，在回覆裡請使用者用 `/clear` 清空。
2. **挑單位**：跑 `bin/review-queue`，照 `multi-session.md`〈審查 session〉的「挑單位與版本」取單位；計數的讀法照 `multi-session.md`〈交接：`Review-Pending` 與 `Reviewed`〉。再跑 `bin/review-queue --check <單位名>`：印 `behind:`、`state: in-progress` 或 `dirty:` 行時，照 `multi-session.md`〈停下來交給使用者的情形〉不開始。把每一行 `pending:` 的 hash 與 `--check` 印的 `base:` 寫進審查筆記（暫存目錄裡的檔案；Claude Code 是 scratchpad）。
3. **讀材料**：用 `git show -s --format='%h %s%n%b' <pending 的每個 hash...>` 讀方向、素材說法清單、掃描紀錄與「未跑」的項目；方向段寫「同 <hash>」時連那個 hash 一起讀。找不到方向段時，照 `multi-session.md`〈停下來交給使用者的情形〉不開始。
4. **判定各輪 frame**：讀稿之後判定每一輪跑哪些 frame、不跑哪些與理由，照 `multi-round-review` skill 與 `review.md`〈多輪審查〉跑。照 `review.md`〈多輪審查〉的「什麼時候跑」判成不跑多輪審查時（例如只改目錄頁的單位），不派 reviewer，直接做「提交與推送」的最後一輪，commit message 寫出級別與判成不跑的依據。
5. **派探針與冷讀 reviewer**：prompt 只給稿件與任務，不附 commit message 裡的方向、素材說法清單與討論 session 的說明。prompt 寫死這一輪的受審版本（`review.md`〈審查規則類文件時〉的「prompt 寫死受審版本」那一款；受審的是文章或 skill 也照它，第一輪是挑單位時記下的 `base:`）。
6. **修正**：用 Edit 改稿；finding 的修法要改方向時照 `multi-session.md`〈審查 session〉的「方向不改」，在發現的那一輪就照「方向不改」對每一項的寫法記進審查筆記（reviewer 給的反例與修法帶進的新條件從當輪的報告抄進來，報告在 context 壓縮之後讀不回），最後一輪收進「待討論 session 決定」段。第一次改這個單位的 `file:` 以外的檔案（補卡、改別篇的交叉引用）之前，照 `multi-session.md`〈不改別的單位的檔案〉跑 `bin/review-queue`。
7. **提交與推送**：各輪之間與最後一輪的提交，照 `multi-session.md`〈審查 session〉的「修正與提交」與〈紀錄寫在草稿 commit 與修正 commit〉的修正 commit 那一項寫；提交之前再跑一次 `bin/review-queue`（`multi-session.md`〈不改別的單位的檔案〉「提交含這個檔案的 commit 之前」那一次）。最後一輪的 `Reviewed` 列出「挑單位」時記下的每一個 `pending` hash；最後一輪提交之前跑不帶參數的 `bin/review-queue` 與 `bin/review-queue --check <單位名>`：這個單位的 `pending:` 跟記下的 hash 不同，或 `--check` 印 `behind:` 時，照 `multi-session.md`〈停下來交給使用者的情形〉不提交；相同時，`new-draft:` 列的每一篇在帶 `Reviewed` 的那一個 commit 拿掉 `draft: true`。沒有要改的檔案、`--check` 也沒有印 `new-draft:` 時，用 `bin/commit-files --reviewed-only -F <訊息檔>`。推送之後跑 `bin/review-queue`，這個單位還列出、而 `pending:` 還列著的 hash 都在記下的那幾個裡時，用 `bin/commit-files --reviewed-only -F <訊息檔>` 補一個 commit：標題寫單位名，正文寫一句「待討論 session 決定見 <最後一輪修正 commit 的 hash>」，最後一段寫 `Reviewed: <那幾個 hash>`；有不在記下的那幾個裡的 hash 時，照 `multi-session.md`〈停下來交給使用者的情形〉。單位改到的 skill 要推上共用 skill 庫時，照 `docs/rules/skills.md`〈推送前的檢查〉：`bin/review-queue` 每個單位的 `file:` 都不再列出這支 skill 的檔案之後才推。
8. **請使用者清空**：在給使用者的回覆裡寫出審查單位、各輪的 finding 數與處置、修正 commit 的 hash、「待討論 session 決定」的項目（每一項的寫法照 `multi-session.md`〈審查 session〉的「方向不改」，跟修正 commit 裡那一段寫得一樣完整），以及「下一個單位開始之前，請用 `/clear` 清空這個 session」。

## 延伸文章 session 的步驟

1. **取題**：讀綜論（定義在 `multi-session.md`〈什麼時候拆，三種 session〉）所在模組目錄頁的 `## Backlog`，寫使用者指定的那一項；使用者沒有指定時，列出 Backlog 的項目請使用者選。
2. **檢查目錄頁**：照 `multi-session.md`〈延伸文章 session〉檢查要改的每一份目錄頁；不能改的，要改的內容寫進給使用者的回覆，草稿照常提交。
3. **走討論 session 的步驟**：對自己那一篇從「對齊方向」做到「等審查結果」，審查單位名用這一篇在 `content/` 底下的路徑去掉 `.md`。「寫稿到完稿檢查」第一次改目錄頁之前，`git diff HEAD -- <目錄頁>` 再跑一次。目錄頁能改時，寫完的那一項在同一個草稿 commit 裡從 Backlog 刪除（Backlog 不留已完成的項目）。
4. **要改綜論時**：寫出檔案、段標、要改成什麼與理由，寫進給使用者的回覆，由使用者轉交給討論 session，不直接改。

## 版本紀錄

版本紀錄在同目錄的 `CHANGELOG.md`。
