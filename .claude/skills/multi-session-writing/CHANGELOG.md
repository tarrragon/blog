# CHANGELOG

**Version**: 0.4.0 — 交接改成寫在 commit message 裡：草稿 commit 帶 `Review-Pending: <審查單位名>`，修正 commit 帶 `Reviewed: <hash...>`，審查 session 清空之後用 `bin/review-queue` 挑最舊的待審單位；拿掉 SendMessage 的交付訊息、回一行與 idle 通知；方向、素材說法清單與 frame 建議改寫進草稿 commit 的 message；references/handoff-example.md 改成草稿 commit message 的範本。

**Version**: 0.3.0 — 審查請求不在審查 session 那裡排隊：一個審查 session 一次只審一件，回報之後請使用者用 `/clear` 清空，清空之後交付方才送下一件；交付方在對方忙碌時把交付訊息存進 scratchpad、訂 idle 通知並告訴使用者在等誰；審查 session 手上有審查時不接新請求；交付訊息拿掉「排序」欄。

**Version**: 0.2.0 — 規則本身（什麼時候拆、三種 session 做什麼與不做什麼、草稿先提交的理由、紀錄分寫在哪兩個 commit）移到 writing-process 分冊〈分給不同 session 的寫作流程〉，SKILL.md 只留操作步驟並連過去；「主 session」改名「討論 session」，因為審查規則裡的「主 session」指派出 reviewer 的那個 session；交付訊息加選填的 frame 建議欄；審查 session 收到暫緩或換 commit 的訊息時以最後一則為準。

**Version**: 0.1.0 — 草稿：主 session、審查 session、延伸文章 session 的分工與步驟，交付訊息的欄位，範本與 cost-dimensions 模組走過一次的例子；進入條件是使用者在對話裡要求分 session 寫作。
