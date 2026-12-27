---
title: "Rust 進階：資源的歸還、程式的關閉與測試、略過與重試錯誤、C 介面、async、HTTP 錯誤回應與接收時限、SQLite 與建置快取"
breadcrumb: "進階"
date: 2026-12-26
description: "會寫基本的 Rust 程式之後，要確保檔案、名額與鎖都會歸還，要讓多執行緒的程式或 async 伺服器在收到 Ctrl+C 時正常關閉，要判斷一個錯誤能不能略過或重試，移除的資料再次出現，要與 C 函式交換結構，要在 async 程式裡使用同步的程式碼，要選擇存取 SQLite 的套件，要比較 Rust 伺服器的效能，合併的結果隨接收順序改變，要測試會結束自己的程式，建置成功而執行檔是舊的，要統一 axum 的錯誤回應，要批次寫入或分頁讀取 SQLite，用戶端送到一半就停住，伺服器要定期清除資料，或要刪除的資料還被其他資料參照時，從這裡開始"
weight: 2
tags: ["rust"]
---

本系列寫給讀過 [Rust 入門](/programming/rust/basic/) 或已經會寫基本 Rust 程式的工程師，內容是長時間執行的程式會遇到的設計：資源在哪一刻歸還、執行緒怎麼一起結束、錯誤什麼時候可以略過或重試、好幾份資料怎麼保持一致、怎麼與 C 函式交換結構、同步與 `async` 的程式怎麼接在一起、資料庫套件怎麼選、伺服器的錯誤怎麼回應、要求送到一半停住時怎麼處理、批次寫入與分頁怎麼寫、定期工作怎麼停止、刪除的判斷怎麼與資料庫分開，以及關閉流程的測試與建置快取。

| 文章                                                                                                                                         | 交付                                                                                                                                |
| -------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| [用 Drop 歸還資源：離開函式的路徑、不會執行的情形與歸還失敗](/programming/rust/advanced/returning-resources-with-drop/)                      | 函式不論怎麼離開都歸還、panic 與 Ctrl+C 時會不會執行、`let _` 的立刻釋放、歸還失敗時的做法                                          |
| [Rust 的釋放順序：變數、欄位、閉包捕捉的值與兩個案例](/programming/rust/advanced/release-order/)                                             | 變數、欄位與閉包捕捉的值的釋放順序、指定順序的方法、順序錯誤造成的偶發失敗                                                          |
| [多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒](/programming/rust/advanced/graceful-shutdown-condvar/)                       | 等待其他執行緒完成、檢查條件的理由、可以執行的伺服器關閉範例、關閉步驟的順序                                                        |
| [用執行緒的程式接收 Ctrl+C 與 SIGTERM：交給主執行緒關閉、處理函式的限制與第二次 Ctrl+C](/programming/rust/advanced/stop-signals-in-threads/) | 用 `signal-hook` 接收訊號、處理函式不能做的事、關閉停住時的第二次要求、子行程與 Windows 的差別                                      |
| [用 let _ 略過錯誤的條件：中斷連線失效的案例與控制先後的測試](/programming/rust/advanced/ignored-errors/)                                    | `let _` 丟掉的資訊、中斷連線失效的案例、測試沒有發現的原因、控制先後的測試寫法、略過錯誤的條件                                      |
| [執行緒各自持有一份清單時的過期資料：移除的項目再次出現的成因與處理方式](/programming/rust/advanced/stale-shared-copies/)                    | 兩份清單不一致的成因、`Arc::make_mut` 的影響範圍、記住移除的項目與清除條件、處理方式的選擇                                          |
| [用泛型函式包住重試：FnMut、可以重複的動作與磁碟已滿的案例](/programming/rust/advanced/retry-with-fnmut/)                                    | 接收閉包的重試函式、可以重複的動作、回傳哪一個錯誤、不必寫滿磁碟的測試、適合重試的錯誤                                              |
| [呼叫 C 函式時的結構與指標：repr(C)、對齊與借用的標示](/programming/rust/advanced/ffi-structs-and-pointers/)                                 | 欄位的排列、讓 C 函式填寫結構、沒有對齊的位址、用生命週期表示指標借用的來源                                                         |
| [在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消](/programming/rust/advanced/blocking-work-in-async/)                          | 同步的工作怎麼讓其他工作停住、移到其他執行緒、限制同時數量、取消與結束程式時的行為、執行緒與 `async` 的選擇依據                     |
| [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)                      | 接收結束訊號、時間上限無法中止同步寫入的案例、準時結束的寫法與結束碼、容器的等待時間、用戶端斷線對寫入的影響                        |
| [Rust 存取 SQLite 的套件：rusqlite 與 sqlx 的 SQL 檢查、migration 與選擇依據](/programming/rust/advanced/rusqlite-or-sqlx/)                  | 兩個套件的查詢寫法、SQL 寫錯時發現的時機、migration 工具的差異、連結同一個 C 函式庫的版本衝突、選擇依據                             |
| [比較 Rust 伺服器效能時的建置方式：libc、記憶體配置器與選擇量測的要求種類](/programming/rust/advanced/build-variants-in-benchmarks/)         | glibc、musl 與 mimalloc 對延遲與記憶體的影響、更換記憶體配置器、選擇量測的要求、量測結果能支持的結論                                |
| [合併多台裝置的變更：與接收順序無關的規則和找出測試盲點的方法](/programming/rust/advanced/order-independent-merge/)                          | 逐筆比較隨順序改變的成因、從全部候選決定、要保留哪幾筆、所有排列的測試、測試資料的盲點                                              |
| [測試會結束自己行程的程式：子行程、結束碼、訊號與時間上限](/programming/rust/advanced/testing-process-exit/)                                 | 用測試的執行檔當子行程、等到指定的輸出再送出訊號、不量測耗時的時間上限測試、選擇測試方式的依據                                      |
| [共用 target 資料夾時的舊執行檔：Cargo 依修改時間判斷、Docker 的快取與避免的寫法](/programming/rust/advanced/stale-binary-shared-target/)    | 建置成功而執行檔是舊的、會遇到的環境、在 Dockerfile 更新修改時間、確認執行檔的內容                                                  |
| [axum 的錯誤回應：兩層錯誤型別、IntoResponse、檢查的先後與日誌的內容](/programming/rust/advanced/axum-error-responses/)                      | 錯誤轉成狀態碼與 JSON、新增錯誤時漏掉的處理、維持一種回應格式、Content-Type 的檢查、檢查的先後、不開啟連接埠的測試                  |
| [SQLite 的批次寫入：每筆一個 SAVEPOINT、STRICT 的型別轉換與記憶體狀態的更新時機](/programming/rust/advanced/sqlite-batch-writes/)            | 只撤銷不符合的一筆、與整批重做的耗時差別、`STRICT` 仍會轉換的值、記憶體狀態在 COMMIT 之後更新、選擇依據                             |
| [axum 伺服器的接收時限：上傳內容、標頭與不必等待的測試](/programming/rust/advanced/request-read-timeouts/)                                   | 會一直等待的連線、每次等待與總時間兩個時限、用 `hyper` 設定標頭時限、時限與用戶端保留連線的時間、暫停時鐘的測試與它的限制、選擇依據 |
| [逐列讀取的 SQLite 分頁：一頁結束的位置、重複的查詢參數與測試資料](/programming/rust/advanced/sqlite-paging-by-rows/)                        | 讀到一次修改的邊界才結束、耗時與索引的關係、重複的查詢參數、測試的迴圈要檢查前進、整齊的資料漏掉的錯誤                              |
| [async 伺服器的定期工作：停止通知、與關閉流程的銜接和不必等待的測試](/programming/rust/advanced/async-periodic-job/)                         | 用 `watch` 與 `select!` 接收停止通知、`biased` 的作用、與 `axum` 一起等待、分批清理、用暫停的時鐘測試、與外部排程的選擇依據         |
| [先規劃、再套用：把刪除的判斷寫成純函式](/programming/rust/advanced/plan-then-apply/)                                                        | 用閉包傳入查詢、泛型的錯誤型別、同一個交易裡讀取與刪除、不用資料庫的測試、與 `ON DELETE CASCADE` 和單一 SQL 的選擇依據              |

各篇可以分開讀。釋放順序、關閉與 `async` 各篇都用 `Drop` 歸還資源，先讀 `Drop` 那一篇比較順；略過錯誤的案例來自關閉連線的步驟，與接收訊號那一篇一起接在關閉之後；與 C 函式交換結構的寫法以入門的 `unsafe` 那一篇為起點；`async` 伺服器的關閉用到 `spawn_blocking`，接在執行同步工作那一篇之後，測試關閉流程的方法另外成篇；合併多台裝置的變更以入門的比較與排序那一篇為起點；`axum` 的錯誤回應以入門的合成錯誤型別那一篇為起點；批次寫入與分頁以選擇 SQLite 套件那一篇為起點；接收時限接在 `async` 伺服器的關閉與錯誤回應之後；定期工作接在 `async` 伺服器的關閉之後，先規劃、再套用以入門的閉包那一篇為起點。

## 教學寫作方向

- 範例、Dart 對照、案例與用詞的規則照 [Rust 入門](/programming/rust/basic/) 目錄頁的〈教學寫作方向〉。
- **範例的套件**：需要第三方套件時，文章寫出加入套件的指令與版本，提交前用那個版本重新編譯。
- **關閉、取消與偶發錯誤這類行為**：先寫小程式實測再寫進文章，不只照開發紀錄或原始碼的註解。

### 案例材料的來源與稱呼

案例取自 disk-monitor 專案，部分檔案之後會拆分或改寫，引用時以提交的版本為準；那個專案的 repo 不公開，文章只放程式碼片段，不放連結。開發紀錄在那個專案的 `docs/rust-notes/`。

文章寫到「伺服器選型的試驗」時，案例取自另一個不公開的專案，它評估把 Go 伺服器改成 Rust，檔案在那個專案的 `docs/rust-notes/`，路徑以該目錄為準。文章稱它「一個單人使用的伺服器，讓同一個人的幾台裝置保持相同的資料」（不寫「同步伺服器」，在談 `async` 的文章裡會讀成 synchronous），不寫專案名稱與實際的資料表定義，也不寫成已經上線的經驗。
