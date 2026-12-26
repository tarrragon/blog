---
title: "工作筆記"
slug: "work-log"
description: "工作場景觸發的技術紀錄 — git 操作、build 工具、框架行為、環境設定與架構觀念"
tags: ["work-log", "debug", "工具"]
---

這個資料夾收錄**工作場景中遇到、值得記下來的內容** — 觸發時機是工作（debug、設定、討論、學到某個觀念），不限於事故後的解法，也包含工具設定、技術觀念整理、後端設計分析等。

內容大致分三類：

**版控與協作平台** — git rebase / fixup / 移除歷史內容，以及 GitHub 對 commit 內容的解析行為。例：

- [Git：把後面 commit 的部分檔案變更搬到前面的 commit](git_move_partial_change_to_earlier_commit/)
- [Git：修復後面的 commit 意外覆蓋前面 commit 的變更](git_fixup_rebase/)
- [commit message 引用外部 issue 會在對方 repo 留下事件——檔案內容裡的同一串字不會](github-cross-reference-from-commit-message/)
- [停止開發的專案封存：未提交修改、被忽略檔案、倉庫依賴、分支的收斂與遠端搬遷、還原驗證](project_archive_before_cleanup/)

**Build 工具與框架** — Gradle / Flutter / Dart / Node / CSS / Chrome 擴充功能的錯誤、行為、設計觀念、遷移、測試與量測，APP 資料的匯入、還原、疑似重複的比對與內建代碼表的核對，審查意見修正之後的逐條核對，以及介面配色的對比量測。例：

- `gradle_jvm_target_asymmetry` — Kotlin/Java target 不一致導致 build 失敗
- `gradle_evaluation_order_traps` — Gradle configuration phase 時序陷阱
- `flutter_hit_test_behavior` — Flutter widget hit test 行為
- `flutter_repaint_heartbeat` — 畫面落後邏輯狀態（重繪訊號沒進 frame 排程）的排查與心跳做法
- `flutter_schedule_frame` — `scheduleFrame()` 的設計意義：按需 render 的最底層「要一個 frame」原語
- `flutter_audio_volume_control` — per-player 音量 vs 系統音量、為何多數不該從 App 改系統音量
- [量終端機動畫程式的 CPU](terminal-animation-cpu-measurement/) — 用 pty 執行、認出 tsx 實際執行程式的程序、停掉之後檢查殘留、固定種子比較兩個版本，以及百分比不跟著工作量下降的讀法
- [CSS 規則沒生效時的量測與成因：範圍重設的特定性與宿主樣式、container-type 與 subgrid、捲動陰影的覆蓋漸層](css-silent-override-measurement/) — 用計算後的樣式與 DevTools 的 Styles 面板分出規則是沒套上還是輸了，以及展示頁沒載入宿主樣式時怎麼比較
- [狀態色塊配色的對比量測：文字對色塊、色塊對背景、細標記對底色，以及紅綠色覺差異](state-color-contrast-and-color-vision/) — 三道對比各自怎麼算、各自擋下哪個顏色，以及只靠紅綠區分時色覺差異的讀者看到什麼
- [CSS 改用 token 取值的重構與驗證：逐元素比對計算後的樣式、字級分成尺寸階與功能字級（primitive 與 semantic token）、!important 與提高特定性的 id 選擇器的替代寫法](css-token-refactor-verified-by-computed-style-diff/) — 重構前後逐元素比對計算後的樣式並歸類差異（預期內、字串不同而畫面相同、量測時序），字級的兩層 token，改寫選擇器取代 `!important` 與 id 加權、拿掉加權量出它是否還要贏過哪條規則，用檢查腳本擋新的寫死值，grid 子項 `min-width: auto` 的溢出，以及三個元件與 JavaScript 共用 token
- [Chrome 擴充功能提取書目之後書庫頁停在舊資料的排查：逐段計數、頁首總數的解析、轉送層覆蓋欄位寫錯 storage key、舊識別碼對不上而新增重複、修好之後的殘留資料](chrome-extension-library-stale-after-extraction/) — 沿著資料流在每一段取本數找出第一次對不上的位置，轉送層的附註佔用了下游拿來組 key 的欄位名，舊版程式用書名或封面當識別碼而重新提取時對不上，以及修好之後殘留資料的處理
- [Flutter drift 匯入大量書籍時的寫入耗時排查：手機上 SQLite 在背景 isolate 的逐條往返、一次送出的語句記錄器，以及依提交時間調整批次大小](flutter-drift-batch-write-isolate-round-trip/) — 測試裡匯入很快、手機上第 1 萬本要九分半鐘，從每本書的 SQL 條數找到成本在跨 isolate 的往返
- [Flutter 實機效能量測的排查：integration_test 的打字、無障礙樹、頁面監聽與背景等待，以及 flutter drive 解除安裝 APP 時的資料保全](flutter-integration-test-profile-measurement-pitfalls/) — 打字、無障礙樹、頁面監聽、背景等待與 timeline 連線讓量測照樣產出數字或卡住、逾時的缺陷，以及量完 APP 連同資料被刪掉時怎麼備份與還原
- [Flutter 書單捲動與換搜尋結果時的慢 frame 拆解：timeline 分段、排版細項、中文字串的排版時間與字型實驗](flutter-list-jank-cjk-text-layout-breakdown/) — 資料層的工作達標之後，搜尋套用到書單更新的時間與捲動時的慢 frame 仍然沒過，依時間段拆到文字排版，合成資料的隨機字與找替代字型的推測被量測推翻
- [Flutter 書庫 APP 冷啟動時間的排查：把全部的書載入記憶體、資料庫單例的並行開檔與每次啟動的完整性檢查](flutter-cold-start-database-open-and-integrity-check/) — 5 萬本時冷啟動從 7.3 秒到 1.33 秒，全書庫載入記憶體、單例並行開檔、每次啟動的完整性檢查各自的量測與修法
- [Flutter 條碼掃描辨識率低的排查：mobile_scanner 的去重複回報與 APP 的二次確認、通過檢查碼的誤讀、同一格畫面裡的兩條條碼](flutter-barcode-scan-detection-speed-and-read-confirmation/) — 條碼對準了卻常常逾時都沒採用，從實機的讀取序列分出是掃描器沒解出還是採用規則沒成立，用同一份序列模擬採用規則，`noDuplicates` 與「讀到兩次才採用」合起來，在畫面裡只有一條條碼、手穩而沒有誤讀時湊不到第二次讀取
- [Flutter 掃描頁的相機生命週期與狀態殘留的排查：許可權限、離開頁面、逾時與「繼續掃下一本」](flutter-scan-page-camera-lifecycle-and-stale-state/) — 相機、比頁面活得久的 ViewModel 與頁面三方的狀態在幾個事件之後沒有對齊：許可之後沒開相機、離開頁面沒關相機、逾時之後畫面還在動、上一本的號碼殘留讓查詢被擋掉，以及刻意忽略剛查過的書時怎麼在畫面上說明
- [既有 Flutter APP 換成元件庫的遷移順序與提交前的檢查：狀態矩陣與特徵測試、清單頁與資料層的先後、依元件依賴分波替換、把元件缺口補回契約與提交前的驗證組合](flutter-component-library-migration-order-and-gates/) — 已上線、每頁自己手刻 widget 的 APP 換成元件庫時，保留舊 API 並轉呼叫新變體會讓舊頁面提前改變，特徵測試要排在第一個既有元件改動之前；清單頁在什麼情形下要等資料層先改；依元件依賴分波替換、保留舊 API 或新舊並存各自的代價，元件缺口補回契約與在頁面裡繞過的後果；提交前要跑哪些測試、失敗怎麼跟遷移前就有的失敗逐支比對、怎麼用乾淨的工作樹判定是哪個 commit 造成；以及盤點到而沒有排進替換計畫的啟動畫面與全域對話框
- [Flutter widget 測試全過而實機上出現的缺陷：測試替身、測試環境與測試路徑沒有涵蓋的廠商鍵盤、系統導覽列、分享面板、轉場時序、相機控制器釋放、背景寫入、資料規模與對話框叫出的鍵盤](flutter-device-defects-tests-missed/) — 實機驗證找到、測試沒擋下的缺陷，各自是真實依賴的哪一種失效模式沒有被測試涵蓋；轉場時序、相機控制器釋放、並行寫入、鍵盤高度這幾類在測試裡重現得出症狀，廠商鍵盤與系統列只能斷言送出的請求值與 APP 自己畫的部分，讀取時間只能斷言逾時的邊界，真實的行為交給實機；分享面板的等待改成不再呼叫分享
- [匯入時的重複判定範圍與還原備份的往返驗證：跟書庫既有資料的比對、同一個檔案裡的不同紀錄、單元測試預期值的來源、續做時沿用只比 id 的規則，以及往返比對差異的分類](import-dedupe-scope-and-real-data-round-trip/) — 往空書庫還原備份卻有書被當成「已存在」略過：跟既有資料比對可以用 ISBN、書名作者這類推定的鍵，同一個檔案裡 id 不同的紀錄只比 id；測試把錯的規則寫成預期而全過，續做時依檔案位置沿用只比 id 的規則；往返比對的差異先分出發生在匯出還是匯入，再依舊版、匯出檔、新版三處的有無與新版內部表與表之間是否一致，分成寫法不同、值被新版改寫、匯出格式不含、匯入遺失、新版多出來與兩張表寫得不一致
- [內建代碼表的核對：圖書分類樹的類名逐項對照官方類表，以及已經用過的類號怎麼升級](builtin-reference-data-verified-against-authority/) — AI 產生的中文圖書分類樹只驗形狀的測試全過、類名大半錯誤：錯誤為什麼在上下層之間保持一致，用國家圖書館類表 PDF 與維基百科轉錄交叉比對，官方綱目表與詳表不一致時照哪一份，以及升級時保留類號改類名、照舊類名搬書或請使用者確認各自保住什麼
- [5 萬筆資料的疑似重複比對：從兩兩比較到分桶、超過分桶上限時漏掉的配對，以及背景計算與失敗時保留舊標記的寫入](near-duplicate-detection-bucketing-at-50k/) — 書庫的疑似重複檢查從兩兩比較改成分桶：ISBN、書名與別名、作者、書名片段四種桶各自保證哪一條判定規則的配對同桶，容許 k 處編輯距離時把短書名切成 k + 1 段、至少一段原封不動的鴿籠原理，跟舊實作逐對比較的等價驗證，桶的上限與每本配對數上限各自漏掉多少配對、什麼條件下每本仍有配對，以及背景 isolate 計算與失敗時舊標記保留的寫入
- [兩個 repo 共用交換格式時的往返驗證：共用情境檔、兩邊輪流重播到 golden 收斂、時間寫成符號、正對照找出沒走到的規則、跨語言正規化的排序，以及空書庫匯入之後讀不到書的缺陷](cross-repo-round-trip-verification-by-golden-replay/) — 瀏覽器擴充功能與手機 APP 各自的測試與單向契約 fixture 都通過，資料來回、兩邊各自編輯之後的結果沒有測試涵蓋：靠手動複製 fixture 的舊流程為什麼停止同步也沒有訊號，電腦上的重播與瀏覽器加實機兩層各驗什麼，各邊只重播自己的步驟、拿另一邊的 golden 當輸入的收斂機制，依時間取捨的規則用相對時間的符號表示，正對照沒失敗時情境缺了哪一種資料，JavaScript 與 Dart 的正規化排序不同造成的不符，以及寫入與讀取由不同測試各自準備資料而漏掉的空書庫匯入缺陷
- [在裝著使用者 APP 的 Android 手機上跑 Flutter integration test：另一個套件名稱的測試版隔離的範圍、各個 flutter 指令對準的套件名稱、只用 flutter build 加 adb 的流程，以及執行前後的保護與腳本的寫法](flutter-separate-package-test-build-and-flutter-drive-uninstall/) — 用 `applicationIdSuffix` 另外裝一個測試版，`flutter drive` 跑完卻解除安裝了使用者原本的 APP：另一個套件名稱隔離得了私有資料目錄而隔離不了公開儲存與雲端後端，flutter 工具在建置之前就從 `build/` 裡的舊 APK 或 manifest 決定套件名稱，從手機的 log 找出被解除安裝的套件，`flutter test integration_test`、`flutter run`、`flutter install` 各自對準哪個名稱，只用 `flutter build` 加 adb 指令的流程與結果回傳，執行前後的備份、安裝狀態比對與 `build/` 裡留下的測試版 APK，以及腳本裡改變手機狀態的指令集中在一個持有使用者套件名稱的函式
- [審查意見的逐條核對：338 條意見對照現行程式與規格、「規格已同步」回報涵蓋的範圍、程式與規格解決比例的差距、核對時找到的新缺陷怎麼重現，以及複核的範圍](review-findings-verified-item-by-item-after-fix/) — 分步修正的每一步都回報「規格已同步」，逐條核對後規格意見只解決約四分之一：回報的範圍是修正者改到的段落，一條規格意見涉及寫到同一件事的每一份文件；核對者唯讀、只讀現行內容、每條都要判定，程式有測試在擋而規格沒有，以及複核只核對未解決的項目並抽查改寫過的文件

**環境、設定與架構觀念** — 開發環境一次性設定、規則檔維護、coding agent（Claude Code）執行指令的 shell 與 sandbox、shell 別名在非終端機環境的陷阱、與後端協作時整理出的設計觀念等。例：

- [一行查詢放哪、一個測試留不留：結構改動後的兩次「還需要存在嗎」](flutter_query_ownership_and_structurally_immune_test/) — 查詢的責任歸屬（掛回資料擁有者）與被結構免疫掉的贅測
- [用指令把 Mac 的 Sidecar 連到指定的 iPad：列出 SidecarCore 的方法、先斷線再重連的腳本，以及斷線後程式當掉與列不出裝置的排查](sidecar-connect-specific-ipad-from-command-line/) — 從執行期的類別資訊讀出私有 framework 的方法與參數，Swift 腳本依名稱選 iPad 並先斷線再重連，自己宣告的函式型別少寫 `@escaping` 讓程式停在斷線之後，裝置清單是空的時分辨附近沒有 iPad 與 sandbox 擋下系統服務，以及 iPad 還連著另一台 Mac 時的 `-455` 錯誤
- [Deskflow 連線正常但游標切不到另一台電腦的排查：切換要通過的條件、預設 log 沒有寫出的擋下原因、macOS 殘留的滑鼠按鍵狀態，以及關掉按鍵檢查的代價](deskflow-stuck-mouse-button-blocks-switching/) — client 已連線、權限與螢幕佈局都正確、log 沒有跟切換有關的錯誤而游標過不去：從原始碼列出切換的條件與各條件的 log 等級，用腳本比對 macOS 的合併狀態與硬體狀態，找到已經放開、合併狀態卻仍記成按住的側鍵，再按一次側鍵之後恢復，以及 `disableLockToComputer` 會一起略過游標鎖定與滑鼠按鍵兩種檢查
- [規則檔 AGENTS.md 的瘦身紀錄：逼近讀取上限的成因、分冊的按需載入、agent 失敗歸因與修法擴張](agents-md-slimming-and-failure-attribution/) — 規則檔接近工具的讀取上限、越補越長而 agent 仍然犯錯，或修規則時同一段越改越長時，判斷該從大小、載入、規則文字還是動筆前的對齊處理
- [用 eza 取代 ls 之後，ls 在背景指令與管線裡卡住或列錯的排查：沒有路徑引數而 stdin 不是終端機時改讀 stdin 的觸發條件、管線與 /dev/null 與一般檔案與終端機當 stdin 的實測，以及依終端機分流的 ls 函式](eza-reads-stdin-when-not-a-tty/) — 背景腳本停在 `ls` 50 多分鐘，用 `pgrep -P`、`lsof`、`sample` 找到 eza 在讀 stdin，以及只在終端機裡用 eza 的寫法
- [Claude Code 的 Bash 工具裡的 shell 跟終端機不同的兩層：快照帶進來的使用者別名與函式（ls、cd）、Claude Code 換掉的 grep 與 find 和補上的 rg、同一條指令在腳本子程序裡的不同結果，以及 shell 設定的改法](claude-code-bash-tool-shell-snapshot/) — agent 的 `$(cd dir && pwd)` 拿到目錄清單、`grep -r` 找不到 `.gitignore` 列的檔案、腳本裡的 `rg` 不存在，查快照檔與兩層的成因、shell 設定的改法與腳本的寫法
- [Claude Code 開著 sandbox 時，Bash 指令與 Write 寫出的檔案在 sandbox 內外的可見性實驗：允許寫入的目錄裡的檔案、$TMPDIR 在 sandbox 內外的值，以及跨 sandbox 內外傳檔的路徑寫法](claude-code-sandbox-tmpdir/) — 以 md5 與 `git add` 比對 Write 與 sandbox 裡的 Bash 寫進允許目錄的檔、兩個暫存目錄之間的讀寫：寫進允許目錄的檔兩邊相同，`$TMPDIR` 在 sandbox 內外不同，用它組的路徑在另一邊找不到
- [Claude Code 開著 sandbox 時，agent 使用本機常駐服務的排查：服務由誰啟動與它的生命週期、sandbox 裡的指令連 localhost 被擋的成因，以及 allowLocalBinding 與 allowedDomains 各自管的連線](claude-code-sandbox-localhost-service/) — agent 啟動 `ollama serve` 回報 `bind: operation not permitted`、`curl` 連 `127.0.0.1` 在 0 ms 失敗：服務改由 launchd 常駐，Seatbelt 只放行連到 sandbox proxy 的連線而 `NO_PROXY` 讓 localhost 直接連，`allowedDomains` 只管走 proxy 的連線、Go 對 loopback 一律不走 proxy，`allowLocalBinding` 開放的是 localhost 的每一個 port 與監聽、另一個做法是 `excludedCommands`，sandbox 裡的 `brew services info` 不能當服務狀態的依據，以及排查途中兩次誤判的成因
- [Claude Code 開著 sandbox 時，agent 寫不進 .claude/skills 與家目錄的排查：允許寫入的範圍與寫入保護清單、Bash 指令與檔案工具受到的限制不同，以及要頻繁改 skill 時放寬 sandbox 與改用檔案工具的取捨](claude-code-sandbox-protected-write-paths/) — Bash 寫 `.claude/skills` 與 `mkdir ~/…` 回報 `operation not permitted`：允許寫入的範圍與寫入保護清單（`/sandbox` 的 Config 分頁查得到），Edit、Write 工具不在 sandbox 裡、由權限規則決定，寫入保護清單只能隨 `filesystem.disabled` 整個關掉，以及 repo 外的檔案由 agent 在 sandbox 的暫存目錄建好、使用者複製過去
- [AI coding agent 在家目錄的磁碟用量排查：Claude Code、Codex、Antigravity CLI 的資料組成與清理的結果和代價](ai-coding-agent-home-directory-disk-usage/) — `~/.claude`、`~/.codex`、`~/.gemini` 各自的大小分布、Claude Code 紀錄檔裡的重複寫入與 base64、清理單位與列清單的腳本、保留天數設定、Codex 的紀錄保留與日誌、`agy` 的清理子指令，以及依資料夾裡佔最多的項目判斷清理的結果與代價
- [Xcode 開著時接上 iPad，磁碟在幾分鐘內寫滿的排查：用建立時間找出正在寫入的目錄、用系統日誌對出寫入的程序，以及最早報錯的程序與寫入量最大的程序的分辨](xcode-device-support-written-on-ipad-connect/) — iPad 只當延伸螢幕，Xcode 仍寫入 3.3 GB 的 `iOS DeviceSupport` 符號：`find -newerBt` 找目錄、`log show` 對出 `DTFetchSymbols`、核心的 `ENOSPC` 紀錄列出受影響的程序，寫滿之前沒有量過可用空間時能下的結論，以及 Xcode 關閉與開啟時會不會再次寫入的對照
- [讓其他 AI 查 blog 當知識庫的需求檢討：可行性需求被做成準確度量測設計、能力探針的結論沒有寫進 repo 而在 context 壓縮之後被當成未知，以及使用者兩次糾正只修了被指出的那一點](blog-knowledge-base-feasibility-turned-into-benchmark/) — 使用者要知道 agy、Muse 能不能查這個 blog，agent 交出 80 題的準確度量測設計；能力探針 11 分鐘確認了各管道的可行性，結論只留在對話與 repo 以外的報告，兩次壓縮之後設計文件與下一個 session 又列成待確認，以及這次交付需求的 blogmcp 與各管道的結論

**硬體與裝置辨識** — 五篇的共同起點是一句話：**裝置的身分要從硬體那一側判定，不從程式那一側推論**。順著它展開的五個問題各成一篇——身分記在哪、判錯身分之後會發生什麼、判錯的設定存進去之後怎麼恢復、篩錯的代價該由誰承擔、以及怎麼取得身分。一批出自同一次 Android POS 一體機的印表機設定排查：

- [USB 類別代碼記在裝置層與介面層兩處，只讀裝置層的印表機會回報 0](usb-class-code-lives-in-two-layers/)
- [claim 一個 USB 介面等於接管它，原本用它的系統功能會停止回應](usb-claim-takes-the-hardware-away/)
- [會在開機自動生效的設定要在讀取端驗證，寫入端的把關救不了已經寫壞的機器](validate-persisted-settings-on-read/)
- [兩種錯法的代價不對稱時，過濾策略要讓失敗倒向可補救的那一邊](filter-strategy-follows-asymmetric-failure-cost/)
- [陌生機器的硬體盤點比從應用端反推便宜，因為它把假設換成可核對的值](inventory-hardware-before-inferring-from-the-app/)

**遠端 Android 實機診斷** — 機器不在手邊、只有一條指令通道時怎麼取值與判讀。上一組把判定的依據從程式的推論換成硬體的值，而機器不在手邊時，連取值這件事本身都要先決定信哪一種輸入：

- [用 adb 遠端診斷 Android 實機](adb-remote-android-diagnosis/)

連線本身（無線偵錯的配對與連接）在 [Android 無線調試連接指南](/other/android_wireless_debug/)，這一組從連上之後開始。

---

## 寫作模板與語域

work-log 的讀者由搜尋或站內路由帶來、自帶問題；文章的職責是讓他最快拿到判斷標準與脈絡。模板四條（原則見 [#254 寫給帶問題來的讀者](/report/write-for-readers-not-audiences/)）：

- **標題寫主旨**：寫這篇處理的對象與交付的內容種類（排查、判讀、機制、取捨），冒號之後寫涵蓋的成員。「X 決定 Y」「X 才是 Y」這類結論句留在正文推導走完的位置：讀者在乎那句結論的理由要由正文建立，而標題是他還沒讀正文時看到的那一行，被別篇當成連結文字時他連這篇的主題都還不知道。問句標題同樣不用，標題是檢索錨，掃標題列表的讀者要從它知道這篇講什麼。寫法與檢查方法見 `docs/rules/writing.md`〈標題與段標寫主旨〉。
- **結構是「情境條件 → 推導與驗證 → 判斷標準」**：開頭把情境講成條件描述——什麼樣的程式、什麼設定、什麼操作會遇到——讓讀者判斷自己在不在射程內；接著讓推導與實測帶著讀者走，判斷標準在推導走完的位置浮現，是讀者讀完推導已經能自己說出的結論。兩個方向都要避免：把判斷標準壓到文末扣住的三幕劇（第一次失敗、第二次失敗、頓悟）是懸念，要壓平成推導；把結論抽成開頭一段要讀者先記住是灌輸，沒有被推導承接的結論只能硬記。標題承載主旨、開頭承載情境、判斷標準由推導交付。
- **視角是客觀條件、不是第一人稱時間線**：檢討的脈絡（做錯了什麼、為什麼錯、為什麼要糾正）用條件語言承載——「reviewer 問了 X、後來才想清楚」寫成「這個做法沒有處理 X，X 出現時它會失效」；人物以角色出現（reviewer、修改者）。
- **事件說明寫在開場之前、不建結論摘要欄位組**：內容來自一次實際事件時，在開場之前寫一段事件說明，寫出事件的日期，以及在什麼環境、做什麼操作時發生。它交代來源，不摘要結論。「觸發場景 / 疑問來源 / 整理目的 / 本文邊界」這類文首欄位組把各段結論先摘出來放在推導之前，是灌輸的另一種形態——讀者拿到的是要硬記的摘要，不是可跟的推導。

範例見 [註解防不了改壞](comment_cannot_guard_invariant/)：案例推導帶著讀者走到判斷標準、reviewer 的退件理由呈現為檢視標準。

---

## 跟其他資料夾的邊界

| 議題                                      | 該放                                            |
| ----------------------------------------- | ----------------------------------------------- |
| blog 本身設定（Hugo / mdtools / Mermaid） | `posts/`（不是 work-log）                       |
| 從多個事件抽象的方法論                    | `record/`（中性）或 `report/`（從 case 抽原則） |
| 純 OS / 工具小技巧（不涉及開發專案）      | `other/`                                        |
| 工作場景觸發、想記下來的內容              | **本資料夾**                                    |

判斷流程：是「工作場景觸發、想記下來的」？→ work-log。是「blog 內部問題」？→ posts。是「跟工作脈絡無關的方法論整理」？→ record / report。

---

底下自動列出本資料夾的所有文章、依日期排序。
