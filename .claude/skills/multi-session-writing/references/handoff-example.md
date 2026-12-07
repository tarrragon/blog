# 草稿 commit message 的範本與一次實際走過的例子

這份 reference 給 `multi-session-writing` 的討論 session 與延伸文章 session 寫草稿 commit 的 message 時用：先照範本填欄位，再對照例子檢查有沒有漏掉素材說法清單這一類審查 session 從 repo 讀不到的材料。每個欄位要寫什麼，規則在 `docs/rules/writing-process.md`〈分給不同 session 的寫作流程〉的草稿 commit 那一項。

## 範本

```text
<type>(<scope>): <這次草稿的內容>（草稿）

<改了什麼>

這是照 writing-process〈分給不同 session 的寫作流程〉拆開的草稿提交：多輪審查由審查
session 在這個 commit 之後跑。

級別：<級別>。改動的段落：<…>

## 使用者確認過的方向

- 讀者：<…>
- 切入角度：<…>（使用者修正過：<原本的> → <修正後的>）
- 起點：<…>
- 不寫什麼：<…>

## 素材說法清單

（素材沒有外部說法時寫「無外部素材」）
- <說法一：原文或忠實的轉述，不寫發言者的名字>
- <說法二>

## frame 建議（選填）

- <寫稿時已經知道的風險，例如某一節依賴外部素材、某個譯名沒有知識卡>

## 字句層掃描逐類表

<…>

## 術語處置

<…>

## 其他檢查

<…>

## 審查與探針

- 多輪審查、理解探針、術語探針：未跑，排在審查 session。
- 譯名候選（rg '\p{Han}（[A-Za-z]' <檔案>）：<…>

Review-Pending: <審查單位名>
Co-Authored-By: <…>
```

`Review-Pending` 那一段前面要空一行，那一段裡只放 `Key: value` 格式的行；寫進正文的 `Review-Pending:` 不算標記，`bin/review-queue` 讀不到。

## 一次實際走過的例子：DevOps 模組「技術的成本面向」

這是本 repo 第一次照這個分工寫一個模組，`content/devops/cost-dimensions/` 的綜論與 CI 綜合案例。當時這份 skill 還沒有寫成，交接用的是 SendMessage 傳訊息加 scratchpad 的交接檔，討論 session 在對話裡稱為「主 session」。

1. **討論 session 對齊方向**：寫出讀者、切入角度、起點、不寫什麼之後，使用者修正了一次切入角度，討論 session 照修正後的角度寫。
2. **討論 session 寫稿並提交草稿**：寫了模組目錄頁、綜論與 CI 綜合案例，各「面向 × 技術模組」的實務篇登記在模組目錄頁的 Backlog；跑完字句層掃描、術語處置、`bin/lint-delta` 與 `bin/empty-sections`，提交草稿 `e9c102a9` 並推送。
3. **討論 session 交付**：用 SendMessage 送給名為「多輪審查」的 session，訊息附 scratchpad 的交接檔，內容是方向、字句層逐類表、frame 判定。
4. **審查 session 回頭補要素材說法清單**：審查 session 跑素材核對那一類 frame 時，要比對文章與外部素材的說法，而交接檔裡沒有素材說法清單，只好回頭問討論 session。這是範本把「素材說法清單」列成一段的由來。

照現行做法，這次的不同在三處：

- **交接方式**：方向與素材說法清單寫進 `e9c102a9` 的 message，最後一段加 `Review-Pending: cost-dimensions`，推送之後就完成交接，不傳訊息、不留 scratchpad 的交接檔。審查 session 清空之後跑 `bin/review-queue` 找到它。
- **frame 判定**：這次由討論 session 預先判定；現行做法由審查 session 判定，討論 session 只在「frame 建議」段寫已知的風險。
- **逐類表**：這次在 commit message 與交接檔各有一份；現行做法只在 commit message。
