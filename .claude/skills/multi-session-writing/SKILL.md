---
name: multi-session-writing
description: 把一篇文章的寫作分給不同 session 時的操作步驟：討論 session 寫綜論並提交標記待審的草稿，審查 session 清空後用 bin/review-queue 挑未審的單位審查，延伸文章 session 依 Backlog 寫實務篇。觸發詞：多 session 寫作、分 session 寫、待審查、Review-Pending、review-queue、延伸文章 session。
metadata:
  version: 0.4.0
---

# 多 session 寫作流程

這份 skill 是本 repo 把一篇文章（或一個模組的綜論）的寫作分給幾個 session 時的操作步驟：每一種 session 依序做哪幾個動作、草稿 commit 的 message 要寫哪些欄位、`bin/review-queue` 的輸出怎麼讀。規則本身在 `docs/rules/writing-process.md`〈分給不同 session 的寫作流程〉：什麼時候拆、三種 session 各自做什麼與不做什麼、審查單位是什麼、為什麼草稿先提交、為什麼審查 session 一次只審一個單位、紀錄分寫在哪兩個 commit。開始之前先讀那一節；這份 skill 與那一節不一致時，以那一節為準。

## 什麼時候用

使用者在這次對話裡要求把寫作分給不同 session 時用。沒有這個要求時，照 `writing-process.md`〈文章產出流程〉在一個 session 裡走完，不用這份 skill。

## 交接寫在 commit message 裡

討論 session 與審查 session 之間不傳訊息：討論 session 推送帶 `Review-Pending` 的草稿就完成交接，審查 session 從 `bin/review-queue` 找到它。trailer 是 commit message 的最後一段，前面空一行，每行寫成 `Key: value`；`Co-Authored-By` 也在同一段。

```text
Review-Pending: multi-session-writing
Co-Authored-By: ...
```

```text
Reviewed: fdc01d40 f9c108ba 2f3e9c2f
Co-Authored-By: ...
```

`Review-Pending` 的值是審查單位名，同一個單位的每個草稿 commit 寫同一個名字。`Reviewed` 的值是這次審過的每個草稿 commit 的 hash，至少 7 碼，以空白或逗號分隔。

## `bin/review-queue` 的讀法

不帶參數跑。stdout 每個待審單位一組，最舊的排第一：

```text
unit: multi-session-writing
  pending: fdc01d40 feat(skills): 新增 multi-session-writing（草稿）…
  pending: f9c108ba docs(rules): writing-process 新增…
  latest: f9c108ba
  file: .claude/skills/multi-session-writing/SKILL.md
  file: docs/rules/writing-process.md
```

- `pending` 是這個單位還沒被 `Reviewed` 列到的草稿 commit，由舊到新；修正 commit 的 `Reviewed` 要列出全部。
- `latest` 是審查要用的版本：reviewer 與探針的 prompt 寫死這個 hash。
- `file` 是這幾個 commit 改過的檔案，也就是審查對象。
- stderr 結尾印 `review-queue: N pending unit(s), M pending commit(s) of K marked commit(s)`。N 是 0 代表沒有待審的單位。討論 session 剛推送了草稿而 K 沒有增加時，那個 commit 的 trailer 沒寫對（沒有放在最後一段，或前面沒空一行），用 `git log -1 --format='%(trailers)' <hash>` 確認。
- stderr 印「`Reviewed` 列的 <hash> 對不到任何 Review-Pending commit」時，那個修正 commit 的 hash 打錯，對應的單位會一直留在待審清單裡。在下一個修正 commit 的 `Reviewed` 補上正確的 hash。
- exit 2：不在 repo 裡，或帶了參數，照 stderr 改。

## 討論 session 的步驟

1. **對齊方向**：照 `writing-process.md`〈新文章動筆前對齊方向〉寫出各項，等使用者回覆，記下使用者修正過哪一項、改成什麼。
2. **寫稿到完稿檢查**：照〈文章產出流程〉從更新模組大綱做到完稿檢查。延伸文章的題目在更新模組大綱時登記進模組目錄頁的 `## Backlog`。
3. **提交草稿並推送**：commit message 照〈分給不同 session 的寫作流程〉的草稿 commit 那一項寫，範本在 [references/handoff-example.md](references/handoff-example.md)。用 `bin/commit-files` 提交、`bin/push-main` 推送，再跑 `bin/review-queue` 確認這個單位列出來了。
4. **在回覆裡交代**：在給使用者的回覆裡寫出審查單位名與草稿 commit 的 hash，以及審查 session 要在清空之後才開始。
5. **等審查結果**：`bin/review-queue` 不再列出這個單位之前，不改受審的檔案。要讀審查結果時，用 `git log -E --grep='^Reviewed:.*<草稿 hash 前 7 碼>' --format='%h %s%n%b'` 找修正 commit，讀它的「待討論 session 決定」段，把每一項帶給使用者決定，決定之後由討論 session 改稿、提交。

## 審查 session 的步驟

1. **確認是清空之後**：審完上一個單位之後要先由使用者清空 context。這個 session 的對話裡還有上一個單位的審查時，不開始，在回覆裡請使用者用 `/clear` 清空。
2. **挑單位**：跑 `bin/review-queue`，審第一個單位；使用者指定了單位時審那一個。
3. **讀材料**：用 `git show -s --format='%h %s%n%b' <pending 的每個 hash...>` 讀方向、素材說法清單、掃描紀錄與「未跑」的項目。
4. **判定各輪 frame**：讀稿之後自己判定每一輪跑哪些 frame、不跑哪些與理由，照 `multi-round-review` skill 與 `review.md`〈多輪審查〉跑至少三輪。判定歸審查 session：它本來就要讀稿，討論 session 做這個判定要多讀一次稿，用掉的正是拆開要替它省下的 context。草稿 commit 的 message 寫了 frame 建議時當成參考。受審的是規則類文件時，reviewer 與探針的 prompt 寫死 `latest` 的 hash。
5. **派探針與冷讀 reviewer**：prompt 只給稿件與任務，不附 commit message 裡的方向、素材說法清單與討論 session 的說明。
6. **修正**：用 Edit 改稿。finding 的修法要改使用者確認過的方向時不修，記下位置、finding 與可能的改法，寫進修正 commit 的「待討論 session 決定」段。
7. **提交與推送**：commit message 照〈分給不同 session 的寫作流程〉的修正 commit 那一項寫，最後一段的 `Reviewed` 列出 `pending` 的每一個 hash。用 `bin/commit-files` 提交、`bin/push-main` 推送，再跑 `bin/review-queue` 確認這個單位不再列出。
8. **請使用者清空**：在給使用者的回覆裡寫出審查單位、通過與否、修正 commit 的 hash、「待討論 session 決定」的項目，以及「下一個單位開始之前，請用 `/clear` 清空這個 session」。

## 延伸文章 session 的步驟

1. **取題**：讀綜論所在模組目錄頁的 `## Backlog`，寫使用者指定的那一項；使用者沒有指定時，列出 Backlog 的項目請使用者選。
2. **走討論 session 的步驟**：對自己那一篇從對齊方向做到等審查結果，審查單位用那一篇自己的名字。
3. **更新 Backlog**：寫完的那一項在草稿 commit 裡從 Backlog 刪除（Backlog 不留已完成的項目）。改目錄頁之前跑 `git diff HEAD -- <目錄頁>`：有輸出代表另一個 session 有還沒提交的改動，不改，把要刪的那一項交給討論 session 改。
4. **要改綜論時**：寫出檔案、段標、要改成什麼與理由，用 SendMessage 送給討論 session（沒有跨 session 訊息工具時寫進給使用者的回覆，由使用者轉交），不直接改。

## 版本紀錄

版本紀錄在同目錄的 `CHANGELOG.md`。
