# 交付訊息的範本與一次實際走過的例子

這份 reference 給 `multi-session-writing` 的討論 session 與延伸文章 session 寫交付訊息時用：先照範本填欄位，再對照例子檢查有沒有漏掉素材說法清單這一類審查 session 從 repo 讀不到的材料。欄位的定義與何時必填在 SKILL.md〈交付訊息的欄位〉。

## 範本

```text
審查請求：<審查對象的 repo 路徑，一行一個>
草稿 commit：<hash>（審查以這個版本為準；掃描紀錄與「未跑」的項目在它的 commit message）
使用者確認過的方向：<讀者／切入角度／起點／不寫什麼；使用者修正過的項目與修正後的內容>
素材說法清單：<scratchpad 檔的完整絕對路徑>（素材沒有外部說法時寫「無外部素材」）
frame 建議：<討論 session 已經知道的風險；沒有就刪掉這一行>
排序：完成目前的 <對方手上那件審查> 並回報 <那件的交付方> 之後，再開始這一件（對方手上沒有審查時刪掉這一行）
回報：完成後回一行給 <交付方的 session 名稱>：審查對象、通過與否、修正 commit 的 hash；有待決定的項目時附檔案路徑。
```

方向與素材說法清單超過幾行時，寫進交付方 session 的 scratchpad 檔，訊息裡只給路徑。素材說法清單的每一條寫原文或忠實的轉述，不寫發言者的名字：審查 session 用它核對文章引用素材時有沒有超譯，用不到是誰說的。

## 一次實際走過的例子：DevOps 模組「技術的成本面向」

這是本 repo 第一次照這個分工寫一個模組，`content/devops/cost-dimensions/` 的綜論與 CI 綜合案例。當時這份 skill 還沒有寫成，討論 session 在對話與交接檔裡稱為「主 session」。

1. **討論 session 對齊方向**：寫出讀者、切入角度、起點、不寫什麼之後，使用者修正了一次切入角度，討論 session 照修正後的角度寫。
2. **討論 session 寫稿並提交草稿**：寫了模組目錄頁、綜論與 CI 綜合案例，各「面向 × 技術模組」的實務篇登記在模組目錄頁的 Backlog；跑完字句層掃描、術語處置、`bin/lint-delta` 與 `bin/empty-sections`，提交草稿 `e9c102a9` 並推送。討論 session 在 commit message 裡寫了「這是草稿提交：使用者指定主 session 先提交草稿，多輪審查由另一個 session 進行」，主謂抽取探針寫「未跑（排在審查 session）」。
3. **討論 session 交付**：用 SendMessage 送給名為「多輪審查」的 session，訊息附 scratchpad 的交接檔，內容是方向、字句層逐類表、frame 判定。
4. **審查 session 回頭補要素材說法清單**：審查 session 跑素材核對那一類 frame 時，要比對文章與外部素材的說法，而交接檔裡沒有素材說法清單，只好回頭問討論 session。這是 SKILL.md 把「素材說法清單」列為交付欄位的由來。

這次與現行 SKILL.md 不同的兩處：

- **frame 由討論 session 預先判定**：這次討論 session 判定了各輪跑哪些 frame、不跑哪些與理由。SKILL.md 改成由審查 session 判定，討論 session 只在 frame 建議那一欄寫已知的風險，理由寫在 SKILL.md〈審查 session 的步驟〉的判定各輪 frame 那一步。
- **逐類表放進交接檔**：逐類表已經在草稿 commit 的 message 裡，交接檔再放一份是重複的副本。SKILL.md 改成交付訊息只給 commit hash。

照現行 SKILL.md 寫，這次的交付訊息是：

```text
審查請求：content/devops/cost-dimensions/_index.md
  content/devops/cost-dimensions/cost-dimensions-framework.md
  content/devops/cost-dimensions/ci-pipeline-cost-dimensions.md
  content/devops/_index.md
  content/_index.md
草稿 commit：e9c102a9（掃描紀錄與「未跑」的項目在它的 commit message）
使用者確認過的方向：/絕對路徑/scratchpad/cost-dimensions-direction.md
素材說法清單：/絕對路徑/scratchpad/cost-dimensions-sources.md
回報：完成後回一行給 blog-95：審查對象、通過與否、修正 commit 的 hash；有待決定的項目時附檔案路徑。
```
