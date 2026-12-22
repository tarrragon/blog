# 分 session 寫作

這份分冊管把寫作分給不同 session 時的規則：什麼時候拆、一個 session 怎麼判定自己是討論 session、審查 session 還是延伸文章 session，以及這三種各自做什麼、交接用的 `Review-Pending` 與 `Reviewed` 標記與 `bin/review-queue`、不改別的單位的檔案、草稿為什麼先提交也要推送、紀錄寫在草稿 commit 與修正 commit 的哪一個，以及遇到時停下來交給使用者的情形。每一種 session 依序做哪幾個動作、草稿 commit message 的範本與 `bin/review-queue` 輸出的讀法在 `multi-session-writing` skill。沒有拆開時，寫作照 `writing-process.md`〈文章產出流程〉在一個 session 裡走完。

## 什麼時候拆，三種 session

拆開時，`writing-process.md`〈文章產出流程〉的步驟分給討論 session、審查 session 與延伸文章 session 做，多輪審查改排在草稿 commit（討論 session 提交、等審查 session 審的 commit）之後；分出去的可以是一篇文章、一個模組，或一支 skill 與它改到的規則分冊。

拆一個模組時，討論 session 寫**綜論**（模組裡交代整個主題的那一篇，含它帶的綜合案例），登記在模組目錄頁 `## Backlog` 的其餘文章是**延伸文章**，由延伸文章 session 寫。Backlog 裡不是一篇文章的小項目（補一句、補卡的判斷條件），照 `writing-process.md`〈文章產出流程〉在一個 session 裡做。

一個 session 是哪一種，看使用者這次的指示屬於下面哪一項；三項都不是時不拆。下面用到的審查單位、修正 commit、待審單位的定義在〈交接：`Review-Pending` 與 `Reviewed`〉；「待討論 session 決定」段收的是修法要改使用者確認過的方向、因此沒修的 finding，定義在〈審查 session〉的「方向不改」：

- **討論 session**：使用者要求把一個主題分 session 寫、要求處理某個單位的修正 commit 裡「待討論 session 決定」的項目，或轉來延伸文章 session 要改的目錄頁內容或綜論的改法（〈延伸文章 session〉）。
- **審查 session**：使用者要求審查分 session 寫的草稿（待審單位）或跑 `bin/review-queue`。
- **延伸文章 session**：使用者要求寫某個模組 `## Backlog` 裡的一篇文章，而那個模組的綜論出現在草稿 commit 裡：`bin/review-queue --file <綜論的路徑>` 的 stderr 計數 `<路徑>: N marked commit(s), M listed commit(s)` 裡的 N 或 M 不是 0。N 是改過綜論、帶 `Review-Pending` 的 commit 數；M 是改過綜論、沒帶 `Review-Pending` 而被某個 commit 的 `Reviewed` 列到的 commit 數，標記開始使用之前提交、之後由審查 session 審過的綜論草稿沒有 `Review-Pending` 可讀，算進 M。N 與 M 都是 0 時不是延伸文章 session；路徑不存在時工具以 exit 2 結束，改正路徑再跑。模組沒有綜論時（不是照本分冊拆開寫的模組，或 Backlog 在大分類的目錄頁）也不是延伸文章 session：目錄頁 `_index.md` 不是綜論，拿它跑 `--file` 會算進改過目錄頁的其他草稿。

拆開的理由：寫文章的輸出，以及多輪審查時派發的 session 收到的 reviewer 報告，都佔掉大量 context；context 被壓縮之後，session 記得的對話內容變得不精確，而跟使用者討論方向的那個 session 最需要精確記得使用者確認過什麼。不拆的理由：拆開要多一次交接，討論 session 交接時漏給的材料（例如素材的原話），審查 session 要經由使用者再向討論 session 要一次。

## 交接：`Review-Pending` 與 `Reviewed`

討論 session 與審查 session 之間的交接寫在 commit message 裡，不另外傳訊息：討論 session 本來就要把交接的材料（方向、素材說法清單、掃描紀錄）寫進草稿 commit 的 message，再傳一份訊息就多一次交接，而且討論 session 要等到審查 session 開著、手上沒有別的審查，訊息才送得到。

- **標記**：討論 session 在草稿 commit 的 message 最後一段（trailer）寫 `Review-Pending: <審查單位名>`，一個草稿 commit 只寫一個審查單位：`bin/review-queue` 以 commit 為單位比對 `Reviewed` 列的 hash，一個 commit 帶兩個單位時，審完其中一個，另一個單位的這個 commit 也算審過。審查 session 為這次審查提交的 commit 是**修正 commit**，最後一輪沒有改檔、只帶紀錄的那一個也算；標題寫出審查單位名（審查 session 讀 `bin/review-queue` 的警告時，靠標題認出是哪個單位）。各輪之間的修正 commit 在最後一段寫 `Review-Round: <審查單位名>`，`bin/review-queue --check` 靠它判斷這個單位的審查還沒結束。最後一段寫 `Reviewed: <草稿 commit 的 hash...>` 的 commit，讓列到的草稿 commit 不再待審；帶這一行的 commit 有三種：最後一輪的修正 commit、補列漏掉的 hash 的 commit（〈審查 session〉的「修正與提交」）與撤回草稿的 commit（〈停下來交給使用者的情形〉末段），各輪之間的修正 commit 不寫。
- **審查單位**：一次一起審的那一組檔案（一篇文章與它改到的目錄頁、一支 skill 與它改到的規則分冊）。名字取它的內容（`cost-dimensions`、`multi-session-writing`），分大小寫；延伸文章的單位名用它在 `content/` 底下的路徑去掉 `.md`（`backend/01-database/vendors/mysql/migrate-to-postgresql`），因為不同模組常有同名的檔案（`vendors/sqlite/` 底下也有一篇 `migrate-to-postgresql`），同名的兩個單位會被 `bin/review-queue` 併成一個。同一個單位的草稿可以分好幾個 commit（提交與推送的時機在〈草稿先提交也要推送〉）；推送之後、`bin/review-queue` 還列著這個單位時照〈不改別的單位的檔案〉「補寫自己的單位」補寫的 commit，以及審查之後改稿再送審的 commit，也算這個單位，每個 commit 都寫同一個名字。
- **待審 commit 與待審單位**：帶 `Review-Pending`、還沒有被任何 commit 的 `Reviewed` 列到的草稿 commit 是待審 commit；一個單位裡有待審 commit，這個單位就是待審單位。`bin/review-queue` 從 git log 列出待審單位，依最舊的待審 commit 排序，每個待審 commit 印一行 `pending:`，並印出每個單位最新的待審 commit（`latest`）與這個單位的檔案（`file:`：待審 commit 改過的檔案，加上這個單位的草稿 commit 最近一次被 `Reviewed` 列到之後的 `Review-Round` commit 改過的檔案；已經審過的草稿改過的檔案不列）。
- **計數**：`bin/review-queue` 讀本地 `main` 的 git log，所以在分支或 worktree 上跑也看得到已經推送的草稿（沒有 `main` 時讀哪一條寫在工具的檔頭）；另一個 clone 的提交，併進本地 `main`（例如 pull）之前讀不到。在淺 clone 裡，工具讀不到較舊的草稿，所以以 exit 2 結束、不印計數。stderr 結尾的計數是 `N pending unit(s), M pending commit(s) of K marked commit(s)`。K 是帶 `Review-Pending` 的 commit 數，這個 repo 至少有 b63fedf4 一個；K 是 0 代表讀到的歷史不含 b63fedf4，這時不採用 N 的 0，照〈停下來交給使用者的情形〉處理。K 不是 0 而 N 是 0，代表沒有待審單位。

## 不改別的單位的檔案

討論 session、審查 session 與延伸文章 session 都在第一次改一個檔案之前，以及提交含這個檔案的 commit 之前，跑 `bin/review-queue`。這個檔案出現在某個待審單位的 `file:` 裡時不改，要改的內容寫進給使用者的回覆，由使用者轉交給提交那個單位草稿的 session（討論 session 或延伸文章 session）。這個 session 這次在審的單位、這個 session 自己提交、自己還沒跑 `bin/push-main` 推送的草稿所屬的單位，以及討論 session 照本節「補寫自己的單位」那一段補寫的自己的單位，不受這一條限制。所以討論 session 推送草稿之後，到 `bin/review-queue` 不再列出這個單位之前，不走補寫時，自己的單位也照這一條不改。提交之前跑的那一次 `bin/review-queue` 才在某個待審單位的 `file:` 列出這個檔案時，檔案已經改了：這個檔案不放進這次的 commit，改好的內容留在工作樹，把檔案與那個單位名寫進給使用者的回覆。

理由：兩個 session 改同一個檔案時，提交的一方會被 `bin/commit-files` 的編輯紀錄比對擋下（`[ASK-USER]`），審查的一方審的是過期的版本。不走這套流程的工作沒有這道檢查，`bin/review-queue` 也只讀得到這個 clone 裡的 git log，所以不走這套流程的工作與別的 clone 裡的提交，照樣會跟待審單位改到同一個檔案。

**補寫自己的單位**：討論 session 推送草稿之後、`bin/review-queue` 還列著這個單位時，要補寫跟這個單位互相補充的內容、跟原草稿一起送審的話，使用者還沒說明有沒有審查 session 已經開始審這個單位時，先在回覆裡問使用者；審查 session 在審別的單位不算。使用者回答或說明還沒有，而且 `bin/review-queue --check <單位名>` 在補寫之前印 `state: ready`、沒有 `dirty:` 行時，可以補寫。補寫照 `multi-session-writing` skill〈討論 session 的步驟〉從「對齊方向」走到「在回覆裡交代」：新增文章檔或換角度改寫時，照 `writing-process.md`〈新文章動筆前對齊方向〉先跟使用者對齊。補寫的草稿 commit 帶同一個單位名的 `Review-Pending`，方向段照〈討論 session〉改稿再送審的寫法（「同 <寫了方向段的那個草稿 commit 的 hash>」，再列出這次改了或新增的方向項目，新增的文章寫出它的讀者、切入角度、起點與不寫什麼）。提交之前再跑一次 `--check`：這一次的 `dirty:` 是自己的補寫造成的，只看 `state:`；`state:` 不是 `ready`，或它以 exit 2 結束（例如這個單位已經審完）時不提交，照〈停下來交給使用者的情形〉。使用者回答已經開始或不確定，或 `--check` 在補寫之前印 `state: in-progress` 或 `dirty:` 行時，不改這個單位 `file:` 列出的檔案，也不提交帶這個單位名的 `Review-Pending`；要補的內容排在這個單位審完之後，到 `multi-session-writing` skill〈討論 session 的步驟〉的「等審查結果」那一步跟「待討論 session 決定」的項目一起改，並在回覆裡告訴使用者。補寫的草稿推送之後才挑到這個單位的審查 session，挑單位時記下的 `pending:` 已經含補寫的草稿；在那之前就挑到這個單位的審查 session，在〈審查 session〉「修正與提交」那一項最後一輪提交之前，比對到 `pending:` 跟記下的 hash 不同，照〈停下來交給使用者的情形〉停下來。理由：補寫的內容跟原單位互相補充時，分成兩個單位各自審，先審的那一個單位審到的是缺了補充的版本，補充之後原單位為了接上補充而改的那幾處與它們所在的檔案要再審一次，可能是重複的工作；接起來的改動若判成不必再審，那幾處就沒有人審過；而審查 session 開始審之後、第一個 `Review-Round` 提交之前，工具讀不出它開始了沒有，使用者知道每個 session 在做什麼，所以由使用者確認。

## 討論 session

跟使用者問答，照〈紀錄寫在草稿 commit 與修正 commit〉方向段的各組對齊（讀者、切入角度、起點、不寫什麼那一組的寫法在 `writing-process.md`〈新文章動筆前對齊方向〉），走 `writing-process.md`〈文章產出流程〉從更新模組大綱到完稿檢查的步驟，提交帶 `Review-Pending` 的草稿並推送；推送之後交接就完成。討論 session 不跑多輪審查與探針。

審查結束之後，討論 session 照修正 commit 的「待討論 session 決定」段改稿（找修正 commit 的方法在 `multi-session-writing` skill〈討論 session 的步驟〉的「等審查結果」）。是否再審改稿照 `review.md`〈多輪審查〉的「什麼時候跑」判斷：要審就在改稿的 commit 帶同一個單位名的 `Review-Pending`，方向段（定義在〈紀錄寫在草稿 commit 與修正 commit〉）寫「同 <寫了方向段的那個草稿 commit 的 hash>」，再列出這次改了的方向項目（原草稿審過之後不再是待審 commit，審查 session 靠這個 hash 讀到沒改的那幾項）；不審時，在 commit message 寫出判斷的依據。修正 commit 沒有「待討論 session 決定」項目、使用者決定不再改方向，或改稿的 commit 判定不再審而提交了時，這個單位的分 session 寫作就完成，之後改這些檔案照一般的流程與〈不改別的單位的檔案〉。

## 審查 session

- **挑單位與版本**：跑 `bin/review-queue`，審列出的第一個單位；使用者指定單位時審那個單位，指定草稿 commit 的 hash 時審它所在的單位；那個 hash 不在列出的單位裡（討論 session 的 trailer 沒被讀到）時，照〈停下來交給使用者的情形〉。開始之前跑 `bin/review-queue --check <單位名>`，照〈停下來交給使用者的情形〉「審查 session 挑單位時」那一款讀。把這時列出的每一行 `pending:` 的 hash 與 `--check` 印的 `base:`（工具讀到的那一條歷史（通常是本地 `main`）上最新的 commit）記進審查筆記（審查 session 自己的暫存檔，context 被壓縮之後從這裡讀回），也寫進最後一輪修正 commit 的紀錄：之後推進來的草稿不在這次審查裡，`Reviewed` 只列記下的那幾個。各輪的受審版本照 `review.md`〈審查規則類文件時〉的「prompt 寫死受審版本」那一款取，受審的是文章或 skill 也照它，因為草稿與各輪修正都在別的 session 推送，`HEAD` 會移動。審查 session 還沒改稿的那一輪，受審版本是記下的 `base:`：不取 `latest`，因為上一個審查 session 在輪與輪之間提交過、或修正 commit 漏列草稿時，`latest` 比這個單位現在的檔案舊；也不取執行時的 `HEAD`，因為在落後 `main` 的分支或 worktree 上，`HEAD` 不含已經推送的草稿。方向與素材說法清單從那個單位每個待審 commit 的 message 讀；有「同 <hash>」的方向段時，連那個 hash 的 message 一起讀；找不到方向段時，照〈停下來交給使用者的情形〉。
- **frame**：每一輪跑哪些 frame（`multi-round-review` 每一輪裡各個 reviewer 負責的審查角度）由審查 session 讀稿之後判定，草稿 commit 寫的 frame 建議當成參考：判定 frame 要讀稿，審查 session 本來就要讀，討論 session 做這個判定要多讀一次稿，用掉的正是拆開要替它省下的 context。
- **修正與提交**：走 `writing-process.md`〈文章產出流程〉的審查與檢討。各輪之間提交修正時，標題寫單位名與輪次，最後一段寫 `Review-Round: <單位名>`，不帶 `Reviewed`，也不寫「待討論 session 決定」段（各輪記下的項目收齊在最後一輪那一段）：帶了 `Reviewed` 的話 `bin/review-queue` 就不再列出這個單位，討論 session 會在審查進行中開始改稿。審查 session 在最後一輪的修正 commit 帶 `Reviewed`，列出挑單位時記下的每個待審 commit，再推送；最後一輪拆成幾個 commit 時，`Reviewed`、最後一輪的紀錄與「待討論 session 決定」段都寫在最後一個，前面幾個帶 `Review-Round`。帶 `Reviewed` 的 commit 裡，`bin/review-queue --check` 的 `new-draft:` 列的每一篇拿掉 `draft: true`。最後一輪提交之前再跑一次不帶參數的 `bin/review-queue` 與 `--check`：這個單位的 `pending:` 跟記下的 hash 不同時（挑單位之後有草稿推進來、撤回或換了），或 `--check` 印 `behind:` 時，照〈停下來交給使用者的情形〉，因為別的草稿新增的文章也會列在 `new-draft:`，照它拿掉 `draft: true` 會讓沒審過的文章上線；只比數量的話，撤回一個又推進一個時數量相同。最後一輪沒有要改的檔案（finding 都寫進「待討論 session 決定」段，或審查沒有 finding），而且 `--check` 沒有印 `new-draft:`（單位裡沒有還帶 `draft: true` 的新文章）時，提交只帶紀錄與 `Reviewed` 的 commit（`bin/commit-files --reviewed-only`）。推送之後 `bin/review-queue` 仍列出這個單位、而 `pending:` 還列著的 hash 都在記下的那幾個裡（修正 commit 漏列了它們），同一個審查 session 補一個只帶 `Reviewed` 的 commit 列出它們，格式在 `multi-session-writing` skill〈審查 session 的步驟〉的「提交與推送」。已經推送的 commit 不 amend：amend 之後要強制推送，別的 session 已經讀到、或 `Reviewed` 已經列出的 hash 就對不到任何 commit。
- **方向不改**：修正不改使用者確認過的方向（方向段的各組，定義在〈紀錄寫在草稿 commit 與修正 commit〉）：finding 的修法要改方向段寫的內容時不修，收進最後一輪修正 commit 的「待討論 session 決定」段，並在給使用者的回覆裡列出，由使用者帶給討論 session，因為審查 session 沒有參與確認方向的那段對話。「待討論 session 決定」段的每一項，在修正 commit 與給使用者的回覆裡都寫成不讀別的材料也看得懂：寫出位置（檔案、段標與原文的一句）、reviewer 指出的問題（照現在的寫法讀者會怎麼讀錯或判錯，附 reviewer 給的反例或個案）、可能的修法（含 reviewer 指出這個修法會帶進的新條件或反例），以及要討論 session 決定的事；幾則 finding 合成一項時，每一則各寫出位置、問題與修法。只寫 finding 的編號（「Round 4 3-B F2」）、項數，或指到別段（同一個 commit 裡的段落也算）的項目不算寫出：編號指的 reviewer 報告與審查筆記只在審查 session 的對話與暫存目錄裡，討論 session 讀不到；每一項也要能單獨拿給使用者決定，使用者可能只轉交其中一項。討論 session 在草稿 commit 另外列出自己決定、審查可以改的項目時，那些項目不是使用者確認過的方向，finding 的修法要改它們時照常修。
- **派發**：審查 session 讀過 commit message 裡的方向與素材說法清單，是同源的審查者（定義在 `writing-process.md`〈掃描與探針的紀錄寫進 repo〉），派探針與冷讀 reviewer 時 prompt 不附這些說明。
- **一次一個單位**：修正推送之後，審查 session 在給使用者的回覆裡請使用者清空它的 context（Claude Code 的 `/clear`），清空之後才跑 `bin/review-queue` 挑下一個。理由：上一個單位的稿件、reviewer 報告與 commit message 裡的方向留在 context 裡，下一個單位的審查要在剩下的 context 裡做，壓縮更早發生，審查 session 也可能拿上一個單位使用者確認過的方向去判讀這一個。`bin/review-queue` 不記錄誰在審哪一個單位，兩個審查 session 同時跑它會挑到同一個單位；所以同時開兩個審查 session 時，由使用者指定各自審哪一個單位。

## 延伸文章 session

寫模組 `## Backlog` 裡的一篇時，對自己那一篇走討論 session 的流程，方向對齊也跟使用者做，單位名照〈交接：`Review-Pending` 與 `Reviewed`〉延伸文章的取法。要改的每一份目錄頁（延伸文章所在模組的目錄頁，與這一項 Backlog 所在的模組目錄頁；兩者是不同的檔時兩份都算）都照〈不改別的單位的檔案〉檢查，第一次改之前另外跑 `git diff HEAD -- <目錄頁>`：有輸出（另一個 session 有還沒提交的改動）時也不改。不能改的目錄頁，要改的內容（更新模組大綱、從 `## Backlog` 刪掉寫完的那一項）寫進給使用者的回覆，草稿照常提交，不含那份目錄頁的改動。要改綜論時不直接改，把檔案、段標、改法與理由寫進給使用者的回覆，由討論 session 對照使用者確認過的方向決定改不改。目錄頁的改法與綜論的改法都由使用者轉交：討論 session 可能已經結束或清空，訊息沒有收件的一方，而使用者知道要交給哪一個 session，或決定開新的討論 session。

## 草稿先提交也要推送

草稿先提交再審查，是因為 `bin/commit-files` 只重播提交者自己 session 的 Edit 與 Write（`claude-code.md`〈提交前對照編輯紀錄〉）：草稿沒有提交就交給審查 session，審查 session 提交時 `bin/commit-files` 一定印 `[ASK-USER]`；`bin/review-queue` 也只找得到已經提交的草稿。一個單位的草稿全部寫完之後，討論 session 才提交（分成幾個 commit 時連續提交），提交之後隨即自己推送：下一個跑 `bin/push-main` 的 session 會把本地 `main` 上的 commit 一起推出去（`commit-push.md`〈推送〉），寫到一半就提交、或提交之後放著的草稿，可能由別的 session 先推上線，討論 session 不知道它什麼時候上線，上線的內容也可能只寫了一半。

推送 main 會觸發網站部署，推上去的檔案也是每個 session 讀到的版本，所以草稿推送之後到審查結束之前，有下列幾種情形，討論 session 在給使用者的回覆裡寫出這次碰到的那幾種：

- **`content/` 的新文章**：新文章的 frontmatter 在草稿 commit 帶 `draft: true`（討論 session 提交之前逐篇確認：草稿提交到本地 `main` 之後，別的 session 可能先把它推出去，漏寫的那一篇就上線），審查 session 在帶 `Reviewed` 的修正 commit 拿掉；這段期間讀者在網站上點目錄頁指向新文章的連結，看不到內容。
- **改既有文章**：沒有 `draft: true` 這一層保護，審查之前的版本先上線。
- **skill 與規則分冊**：草稿推送之後，就是每個 session 讀到的現行規則。

共用 skill 的草稿不推上共用 skill 庫：別的專案的 session 用 `skill-sync pull` 取得推上共用庫的版本，而那裡沒有審查 session 會回頭修。任何 session 把 skill 推上共用 skill 庫（`skill-sync push`）之前，照 `skills.md`〈推送前的檢查〉的「這支 skill 沒有待審的草稿」那一項檢查。

## 紀錄寫在草稿 commit 與修正 commit

紀錄分寫在兩種 commit 的 message（`writing-process.md`〈掃描與探針的紀錄寫進 repo〉）；審查跑完之後、提交之前要做的檢討與紀錄（`writing-process.md`〈規則的三個時機〉的收尾），分在這兩種 commit 做：

- **草稿 commit**：級別判定、術語處置表、字句層逐類表、路由驗證、完稿檢查清單裡判成不適用的項目；多輪審查、理解探針、術語探針寫「未跑，排在審查 session」，並列出 `rg '\p{Han}（[A-Za-z]' <檔案>` 列出的譯名候選；另寫一句說明這是照本分冊拆開的草稿提交。審查 session 從 repo 讀不到的材料也寫在這裡：使用者確認過的方向寫在 message 裡「使用者確認過的方向」那一段（下稱**方向段**），討論 session 自己決定、審查可以改的項目另外列。方向段的各組如下，討論 session 依每一組自己的條件決定那一組寫什麼，在對齊方向時把要寫的各組寫出來交給使用者確認；「使用者修正過的項目」那一組在使用者回覆之後寫：
  - **讀者、切入角度、起點、不寫什麼**：`writing-process.md`〈新文章動筆前對齊方向〉適用的單位（條件在那一節）寫這幾項，寫法在那一節；不適用的單位改寫一行「不適用：<哪一種>」。
  - **使用者的原話與這一批要處理的情形**：單位改到規則類文件（範圍照 `AGENTS.md`〈改動的級別〉的清單，skill 與規則分冊都在內）時寫。原話逐字抄使用者在這一批說的要求與決定（含採用提議的那一句），不轉述。要處理的情形照對齊方向時交給使用者確認的內容寫。理由：審查 session 在 `multi-round-review` 的 `references/planning-and-stopping.md`〈設計稽核〉要取原話，而討論 session 跟使用者的對話，留在 repo 的只有寫進草稿 commit 的部分；對齊方向時使用者跟討論 session 討論這一批的範圍，判斷要處理哪些情形用的前後文在使用者手上；到了審查 session 在設計稽核停下來交給使用者決定時，使用者手上沒有這些前後文。
  - **使用者修正過的項目**：每個單位都寫，寫出使用者在對齊方向時修正過哪一項、原本的與修正後的，沒有時寫「無」。

  素材含外部說法（範圍照 `compositional-writing` bank〈素材的說法當討論對象〉的「素材說法的範圍」，作者憑記憶寫進稿件的流行說法也算）時，逐條寫素材說法清單，寫原文或忠實的轉述，不寫發言者的名字，審查 session 核對文章引用素材時有沒有超譯要用。這些內容跟著 commit 推上遠端，所以只寫審查用得到的部分，不附對話紀錄。最後一段寫 `Review-Pending: <審查單位名>`。
- **審查 session 的修正 commit**：標題與最後一段的 trailer 照〈審查 session〉的「修正與提交」。各輪之間的修正 commit 寫那一輪的 frame、finding 數與處置、修正的級別與修正行的字句層逐類表。最後一輪的修正 commit 寫挑單位時記下的 `pending` 與 `base:`、全部各輪的輪數、frame、finding 數與處置、探針的歸因與術語探針的判定、檢討的判定、這一輪修正的級別與修正行的字句層逐類表，有項目時另寫「待討論 session 決定」段。

## 停下來交給使用者的情形

遇到下列情形時，工作的 session 停下來：不開始或不繼續這次的審查與改檔，也不換成審別的單位，把看到的狀態（`bin/review-queue` 的輸出、相關的 hash 與檔案）寫進給使用者的回覆，照使用者的指示做；這是 `commit-push.md`〈要先問使用者的情形〉「分 session 寫作時」那一款的條件。理由：從工具的輸出與 git 歷史最多讀得出有這種狀態，讀不出另一個 session 是不是還開著、要不要接手，而使用者知道每個 session 現在在做什麼。

- **`bin/review-queue` 計數行裡帶 `Review-Pending` 的 commit 數（`of K marked commit(s)` 的 K）是 0**：讀到的歷史不含 b63fedf4（〈交接：`Review-Pending` 與 `Reviewed`〉的計數）。
- **審查 session 挑單位時，`bin/review-queue --check <單位名>` 印 `behind:`、`state: in-progress` 或 `dirty:` 行**：`behind:` 是這個工作樹的分支落後 `main`，審查 session 在這裡改到的會是草稿之前的檔案，分支怎麼更新由使用者決定；`state: in-progress` 是另一個審查 session 正在審（各輪之間沒有提交時沒有 `Review-Round` 可讀，`state: ready` 不代表沒有人在審）、上一個審查 session 中斷了，或上一個審查 session 在最後一輪的 `Reviewed` 把 hash 打錯（這時不帶參數的 `bin/review-queue` 有「對不到任何 commit」或「同時對到 N 個 commit」的警告）；`dirty:` 是另一個 session 在這個工作樹改了這個單位的檔案（正在改，或改好留在工作樹等使用者轉交，見〈不改別的單位的檔案〉），別的 worktree 裡的改動不在 `dirty:` 裡。
- **`bin/review-queue` 的警告列出的單位裡，有這次在審的單位以外的單位，而照 `multi-session-writing` skill〈`bin/review-queue` 的讀法〉判成還沒處理過**：警告同時列到這次的單位也算，例如帶了兩個以上單位的 `Review-Pending`、而且還待審的草稿 commit。
- **討論 session 補寫自己的單位，提交之前 `bin/review-queue --check <單位名>` 的 `state:` 不是 `ready`，或它以 exit 2 結束**：例如補寫期間有審查 session 開始審這個單位並提交了 `Review-Round`，或這個單位已經審完；補寫的內容留在工作樹，不提交（〈不改別的單位的檔案〉「補寫自己的單位」）。
- **審查 session 發現待審 commit 跟挑單位時記下的不同**：最後一輪提交之前，這個單位的 `pending:` 跟記下的 hash 不同（挑單位之後有草稿推進來、撤回或換了），或推送之後 `bin/review-queue` 的 `pending:` 還列著不在記下的那幾個裡的 hash。那幾個草稿不在這次審。
- **草稿 commit 不在 `bin/review-queue` 列出的單位裡**（討論 session 推送之後確認時，或使用者指定給審查 session 時；trailer 沒被讀到）：已經推送的 commit 不 amend，怎麼補標記由使用者決定。這份草稿改到共用 skill 時，`skills.md`〈推送前的檢查〉的「這支 skill 沒有待審的草稿」那一項擋不住它，討論 session 在回覆裡寫明這支 skill 在使用者決定之前不推上共用 skill 庫。
- **這份分冊與 `multi-session-writing` skill 沒寫到的情形**：例如上一個審查 session 的 `Reviewed` 打錯之後要由誰補列。

使用者要撤回一份草稿時，照使用者的指示做：`bin/commit-files --reviewed-only` 可以提交一個只帶 `Reviewed` 的 commit（標題寫單位名，正文寫一句撤回與撤回的 hash），讓 `bin/review-queue` 不再列出那個單位；是否改回內容、怎麼改回，也照使用者的指示。內容沒改回而單位改到共用 skill 時，`skills.md`〈推送前的檢查〉那一項不再擋這支 skill，在回覆裡寫明推不推上共用 skill 庫由使用者決定。
