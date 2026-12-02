# 實機與模擬器上的陷阱與處置

> **何時讀**：`SKILL.md` 的流程在某一步出現跟預期不同的結果時（截圖全黑、操作沒反應、對話框不見、模擬器拍不到某個狀態），依症狀查下表；開始一批截圖之前，先讀〈會寫入資料的點按〉與〈設備設定的還原〉；這次的建置會遷移資料庫、或要在設備上跑大量寫入的測試時，第一次執行之前讀〈會遷移資料庫或大量寫入的建置與測試之前〉；改版會重建或遷移資料庫、而 APP 有匯出與匯入功能時，交付之前讀〈改版會重建或遷移資料庫時，用使用者的真實資料做往返驗證〉；使用者要求在他自己的資料上測會寫入的功能、或 agent 要按提示列上的「復原」時，讀〈在使用者的真實資料上測會寫入的功能〉；跑建置、整套測試或截圖迴圈之前讀〈主機的磁碟〉。

## 症狀與處置

| 症狀 | 成因 | 處置 |
|------|------|------|
| 截圖整張是黑的 | Android 螢幕關了或鎖上了。`drive.dart` 的點按是 APP 內部的事件，系統不把它算成使用者操作，螢幕逾時照樣計時 | `"${ADB:-adb}" -s "$ANDROID_SERIAL" shell dumpsys power \| grep mWakefulness` 是 `Dozing` 或 `Asleep` 時，請使用者解鎖。每一步之前送 `KEYCODE_WAKEUP`（`drive.sh` 已經做）只能延後螢幕關閉；螢幕已經鎖上時，喚醒鍵只點亮螢幕，解不開鎖 |
| `flutter run` 結束，log 最後是 `Lost connection to device` | debug 連線中斷，APP 本身通常還在跑。實測（Samsung SM-S9010、Android 16）出現在螢幕鎖上之後，另一次是使用者用臉部解鎖、系統佔用了相機 | 使用者解鎖後，先確認 APP 還在跑：`"${ADB:-adb}" -s "$ANDROID_SERIAL" shell pidof <applicationId>` 有印出 pid。還在跑時重新接上，不重新安裝：在 APP 專案根目錄背景執行 `flutter attach -d <設備 ID> --pid-file <暫存目錄>/flutter.pid > <暫存目錄>/flutter-attach-<第幾次>.log 2>&1`（APP 帶 `--dart-define-from-file` 啟動時照加；`attach` 沒有 `--flavor`），寫進新的 log 檔而不改名舊的：之後的指令把 `flutter.log` 換成它，`log-mark.txt`、`event-mark.txt` 重記，`write-ops.txt` 另起一段寫明對應哪一個 log 檔，交付紀錄附行號時也寫出（行號跨檔就對不上，寫入會歸錯人）。斷線到接回之間的 log 兩個檔都沒有，用 `"${ADB:-adb}" -s "$ANDROID_SERIAL" logcat -d --pid=<pid> > <暫存目錄>/logcat-gap.txt` 補讀存檔。等新 log 出現 VM service 那一行，取新的位址改寫 `<暫存目錄>/env.sh` 的 `FLUTTER_VM_WS`。整次驗證收尾時 `kill` 只結束 `flutter attach`，APP 另外用 `"${ADB:-adb}" -s "$ANDROID_SERIAL" shell am force-stop <applicationId>` 結束（依 Flutter 3.41 的原始碼，沒有在實機上驗）。沒有印出 pid 時，APP 已經結束，重新 `flutter run`，同樣改寫 `FLUTTER_VM_WS` |
| 修好的行為在重開 APP 之後又回到舊的 | 熱重啟只改了這個 `flutter run` 程序正在跑的那一份 APP；force-stop 之後、或使用者從主畫面重新開啟時，跑的是手機上安裝的 APK 裡的程式，也就是最後一次 `flutter run` 建置的版本，不含之後熱重啟進去的修改 | 要驗的步驟需要重開 APP（force-stop、冷啟動、驗生命週期）時，先結束 `flutter run` 再重新 `flutter run`（SKILL.md「啟動 APP」那一步，改寫 `env.sh`），讓安裝的 APK 含這次的修改，再做那一步。重開 APP 之後（`flutter run` 的連線會斷）照上一列接回；交付紀錄寫出那幾張截圖是在哪一次 `flutter run` 之後拍的 |
| 版面溢出（overflow）在截圖上看不到 | 溢出的那一塊被鍵盤或疊加層蓋住，或只差幾個像素；debug 版的黃黑斜紋畫在溢出的位置，被蓋住時截圖上看不到 | 操作之前與之後各數一次 log 裡的 `overflowed`：`grep -c 'overflowed' <暫存目錄>/flutter.log`（先熱重啟並確認 `Restarted application` 的行數增加，log 才算有在寫；第一次數到 0 時，再確認同一個檔裡有這個 APP 的 `flutter:` 輸出，且跑的是 debug 版）。數字變大就是這次操作造成的溢出，log 那一行寫出是哪一種 widget、往哪個方向溢出多少像素。數字沒變不一定是沒溢出：同一個 render object 的溢出只印一次，直到熱重載、熱重啟或它被重建。所以數之前先熱重啟，再第一次操作到那個狀態；已經到過的話，熱重啟之後重做，或改查這次熱重啟之後整段 log。只有 debug 版會印 |
| 把指令存進變數再執行，回報 `command not found: adb -s …`，冒號後面是整串指令（指令寫成含 `/` 的路徑時是 `no such file or directory: …`）。例如 `K="adb -s <序號> shell input keyevent"` 之後 `$K KEYCODE_BACK` | zsh 預設不把變數的值依空白切開，整串被當成一個指令的名字 | 改寫成 shell 函式：`k() { "${ADB:-adb}" -s "$ANDROID_SERIAL" shell input keyevent "$@"; }`，再 `k KEYCODE_BACK`。函式跟變數一樣留不到下一次 shell 呼叫，寫進 `env.sh`，或每次呼叫都重新定義 |
| 操作沒反應、畫面停在換頁中途，或之後的 push 與 back 都不再換頁 | 實測（Android 16 實機、iPhone 16 模擬器，Flutter 3.41）是動作送得太密：上一個換頁動畫（Flutter 3.41 預設 Material 450ms、Cupertino 500ms）還沒跑完就送下一個。實測當時的工作紀錄推測，機制是 Navigator 的除錯鎖（`_debugLocked`）在一次 assertion 之後沒有解開（沒有驗證）；`push` 或 `back` 印出的求值失敗訊息含 `_debugLocked` 時就是這個情形 | 每個動作之後等 0.8 秒（`drive.sh` 已經做），自己寫迴圈時不要省掉等待；已經不再換頁時熱重啟（`kill -USR2 <pid>`），從首頁重新操作 |
| 剛打開的面板或對話框不見了 | 拿「點一下畫面角落」當截圖觸發，那一下點按落在暗幕（modal barrier）上，APP 把面板關掉 | 截圖用 `drive.sh shot <path>`，不靠點按觸發 |
| 對話框裡的輸入框開著鍵盤，按返回鍵之後對話框也不見了 | Android 上（實測：Samsung SM-S9010、Android 16，APP 以 Flutter 3.41 建置、targetSdk 36）系統返回鍵會連對話框一起關掉，不是只收起鍵盤；換了 targetSdk 或預測式返回（predictive back）的設定要重測 | 要拍「鍵盤收起的對話框」時不用返回鍵。Flutter 在 Android 與 iOS 上預設不因為觸控點到輸入框外面而取消焦點（`drive.sh tap` 送的是觸控事件），只有 APP 自己實作了點外面失焦（`TextField` 的 `onTapOutside`，或外層呼叫 `unfocus()`）時，點對話框裡輸入框以外的位置才收得起鍵盤；APP 沒有實作時，只拍鍵盤開著的那一張，`states.md` 那一行寫「未拍（APP 沒有收起鍵盤的方式）」 |
| `type` 印出「求值失敗」，訊息含 Null check；或 `type` 把文字寫進了另一個輸入框 | 求值失敗是沒有任何輸入框有焦點（對話框還沒開完）；文字寫進別的輸入框是焦點在那一個輸入框 | 打開對話框之後先 `drive.sh shot` 截一張，確認對話框已經開完、游標在輸入框裡，再 `type` |
| iOS 模擬器的輸入畫面沒有鍵盤 | 模擬器把電腦的實體鍵盤當成輸入，螢幕鍵盤不出現 | 在 Simulator 的 I/O › Keyboard 關掉 Connect Hardware Keyboard（agent 沒有權限送按鍵時請使用者操作）；做不到時，鍵盤開著的狀態寫「未驗（模擬器：接著實體鍵盤）」 |
| iOS 模擬器的掃描或相機畫面只有權限說明 | 模擬器沒有相機 | 相機以外的路徑（手動輸入）照常驗；相機掃描本身留給實機，寫「未驗（模擬器：沒有相機）」 |
| 截圖右緣有一個圓角的半透明把手 | Samsung 的 Edge Panel，系統元件 | 不是 APP 的畫面；交給審查時寫明 |
| 改了程式碼、熱重啟之後畫面沒變 | 程式有編譯錯誤（`flutter.log` 有 `<檔案>:<行>:<欄>: Error:`，修好再送），`flutter run` 已經結束，或改到的是熱重啟不會重新載入的部分（原生碼、原生設定檔如 AndroidManifest、Info.plist、Gradle 設定，以及拿掉了的系統列樣式欄位；系統列欄位改值會反映） | 確認 `flutter run` 的程序還在（`--pid-file` 的 pid）；送 `kill -USR2 <pid>`（熱重啟）之後在 log 找 `Restarted application`，次數有增加才算成功。改到的是原生碼或原生設定檔時，熱重啟怎麼送都不會生效：結束 `flutter run`，重新執行（會重新建置與安裝，VM service 位址也會變，改寫 `env.sh`）；系統列的設定見下一列 |
| 系統列（狀態列、導覽列）的設定改了，熱重啟之後沒有回到預設 | 視窗保留上一次設定的系統列樣式；熱重啟不會重設 | 程式裡每個欄位寫明確的值；要確認預設行為時，結束 `flutter run`，照 SKILL.md「改程式碼之後熱重啟」那一步重新執行並改寫 `env.sh` |
| Gradle 建置失敗，錯誤指向快取裡的 journal 檔損壞 | 快取檔被寫壞（實測那一次是 macOS 主機的磁碟滿），背景的 Gradle daemon 還拿著壞掉的檔 | 先 `./gradlew --stop`（在 `android/` 底下），再刪錯誤訊息指出的那個 journal 檔，重新建置 |

## 會寫入資料的點按

同一個座標，在不同狀態下是不同的鍵。實例：條碼查詢的結果面板，查到的項目已經在 APP 的資料裡時，第一顆鍵是「繼續掃下一個」；不在資料裡時，第一顆鍵是「加入」，第二顆才是「繼續掃下一個」。照前一個狀態量的座標去關面板，會把測試資料寫進 APP。

- 點任何會寫入資料的鍵（加入、儲存、刪除、送出）之前，先截圖確認那個座標是哪一顆鍵；座標依狀態分開記，寫進腳本時在旁邊註明是哪一個狀態的哪一顆鍵。要關掉的面板上每一顆鍵都會寫入資料時（找不到關閉或取消鍵），用 `drive.sh back`，或點面板外的暗幕（點之前同樣先截圖確認那個位置是暗幕）。
- 用測試資料拍。開拍之前截一張顯示資料筆數的畫面（例如清單頁頂欄的總數），記下計數。誤寫之後，在 APP 裡把那筆資料刪掉，確認計數回到記下的原值，並把誤寫之後拍的截圖全部重拍：那些截圖裡的資料跟其他截圖不一致。
- 刪除這類動作在 APP 裡做，不直接改 APP 的資料庫檔：直接改檔會繞過 APP 的同步與快取，畫面跟資料庫可能對不上。

## 會遷移資料庫或大量寫入的建置與測試之前

這次的建置第一次在設備上執行就會遷移資料庫（改了 schema 版本、加了 migration），或要在設備上跑會大量寫入的測試（大量匯入、清空重建）時，改到的是設備上 APP 的資料，改了之後回不去。改動含 schema 版本或 migration 時，熱重啟也會重跑 main、當場遷移，送訊號之前同樣照這一節；判成不會遷移時，在 `states.md` 下方寫出 schema 版本的 `<檔>:<行>` 與它跟使用者原本裝的那一版相不相同（不知道那一版就照會遷移處理）。第一次執行這種建置或測試之前：

1. **判斷要不要備份**：照 `camera-scanning.md`〈開始之前：使用者的資料〉的「建變數」與「判斷要不要備份」做（先建 `measure/env.sh`：變數是空的時候 `pm path` 也沒有輸出，會被誤判成沒裝）。沒裝這個 APP、或使用者在這次對話裡明說資料可以丟時，跳過備份，把依據寫進交付紀錄。
2. **備份**：照 `profile-measurement.md`〈跑之前：資料保全〉的〈記下使用者原本裝的版本〉到〈在手機上也放一份還原檔〉五步做，備份集照那一節的 `app-files.txt`（不只資料庫檔）；其中〈從副本產生一份內容清單〉寫 `content-queries.sql` 時，另加每張主要資料表的 `SELECT COUNT(*)`。
3. **記下筆數**：啟動之後跑 `grep -c 'Uninstalling old version' <這次執行的 log>`（`flutter run` 的是 `flutter.log`，測試指令用它自己的 log），把印出的數字記進交付紀錄；不是 0 代表舊版與資料已經被刪，照「要還原時」那一項做。跑完遷移或測試之後，先結束 `flutter run` 並 `"${ADB:-adb}" -s "$ANDROID_SERIAL" shell am force-stop <applicationId>`，把資料庫檔（含 `-wal`、`-shm`）拉到 `<量測目錄>/after/`，對它的副本再跑一次，前後的筆數寫進交付紀錄。沒做備份時這一步也跳過，寫明。遷移不該增減資料的表，筆數要相同；遷移改了欄位名，舊查詢失敗時，新 schema 的查詢另存 `content-queries-after.sql`，不改原檔（還原時要用原檔比對）。`flutter drive` 與 `flutter test integration_test`（在設備上跑，依 flutter_tools 原始碼，沒有實測）結束時都會解除安裝 APP，跑完之後 `pm path "$APP_ID"` 沒有輸出時拉不到副本，筆數改由測試自己斷言，寫明。
4. **要還原時**（做過備份，而且遷移或測試失敗、使用者要回到原本的狀態、「記下筆數」那一項的 `Uninstalling old version` 不是 0，或測試以上面兩種方式跑、跑完之後 `pm path` 沒有輸出：APP 與資料被解除安裝，一律還原）：先結束 `flutter run`，再照 `profile-measurement.md`〈跑完之後：還原〉的〈裝回使用者原本的版本〉〈把還原檔放回去〉〈逐行比對內容〉依序做，步驟不在這裡另寫一份。順序不能換：安裝可能先解除安裝，資料要在裝完之後才放回；`-wal`、`-shm` 的取捨照那一節。
5. **收尾**：做過備份時，照 `profile-measurement.md`〈跑完之後：還原〉的〈清掉手機上的副本〉列出、問過再刪；不還原時另問使用者要不要裝回原本的版本（遷移過的資料庫，舊版 APP 讀不讀得了由 APP 決定，先問）。
6. **匯入檔**：測試或使用者要從系統的檔案選擇器挑匯入檔時，放進 `/sdcard/Download/`（沒有在本檔的配置實測）。檔名取這次專屬、不含空白的名字；推之前先 `"${ADB:-adb}" -s "$ANDROID_SERIAL" shell "ls -l '/sdcard/Download/<檔名>'"`，印出 `No such file` 才 `"${ADB:-adb}" -s "$ANDROID_SERIAL" push <主機上的檔> '/sdcard/Download/<檔名>'`，否則會蓋掉使用者的同名檔。用完在另一次執行裡用字面路徑刪：`"${ADB:-adb}" -s "$ANDROID_SERIAL" shell "rm '/sdcard/Download/<檔名>'"`。

## 改版會重建或遷移資料庫時，用使用者的真實資料做往返驗證

這次的改版會重建資料庫（換 schema、換資料庫套件、改匯入規則）或遷移資料，而 APP 有匯出與匯入功能時，交付之前用使用者的真實資料走一次往返：舊版匯出，新版匯入空的資料庫，再逐表比對兩邊的資料庫。先判斷使用者升級時資料走哪一條路，依據寫進交付紀錄（APP 的 migration 程式碼的 `<檔>:<行>`，或升級說明要使用者先匯出再匯入的那一段）。升級時要使用者匯出再匯入，或改的是匯入規則時，走本節。升級是覆蓋安裝、就地跑 migration 時，本節的「裝上新版」會先解除安裝，migration 從頭到尾沒有執行，驗到的只有匯入：這時另外用不解除安裝的方式（`"${ADB:-adb}" -s "$ANDROID_SERIAL" install -r <apk>`，或在新版的工作樹裡 `flutter run`）裝上新版讓它遷移，停掉之後照「新版匯入空的資料庫」的拉法把資料庫拉到 `<量測目錄>/roundtrip/migrated/`（清單檔寫成 `migrate-files.txt`、`migrate-db-files.txt`，不覆寫匯入那一輪的 `new-files.txt`），再比對備份與它的副本。這份比對的表清單不取 `format-scope.txt`（就地遷移不經過匯出，格式本來不含的表也可能在遷移時掉），取備份副本 `sqlite3 -readonly <副本> .tables` 列出的全部的表，查詢照本節「寫兩邊的查詢」的寫法另存 `migrate-old.sql`、`migrate-new.sql`，比對照「比對」的區塊，副本目錄與輸出檔一律加 `migrate-` 前綴（`migrate-old-copy/`、`migrate-diff.txt`），不跟匯入那一輪的 `new/`、`new.txt` 混用。〈會遷移資料庫或大量寫入的建置與測試之前〉「記下筆數」那一項要拉的 `after/` 就是這一份，拉一次就好。比對有差異時，照同一節的「要還原時」處置，差異與遷移的 `<檔>:<行>` 回報給使用者。只走就地遷移時，做本節的「備份」、「確認備份仍是最新的」、上面這份遷移比對，以及〈會遷移資料庫或大量寫入的建置與測試之前〉的「收尾」，其餘幾步不做。兩條路都有時兩邊都做，就地遷移排在「確認備份仍是最新的」之後、「裝上新版」之前：排在前面的話，遷移過的資料會讓雜湊比對判成備份過期、另拉的 `backup-2/` 是遷移過的資料；排在後面的話，「裝上新版」已經解除安裝、刪掉了使用者原本的資料。單元測試的期望值是寫測試的人照他理解的規則寫的，規則理解錯時，實作與測試一起錯，測試照樣全過；使用者的真實資料裡有測試資料沒有的情形（名稱相同而不是同一筆、同一個識別碼的兩筆、使用者標過「不是同一筆」的例外）。實例：把一個書庫 APP 的備份匯入空的書庫，4 本被當成「已存在」略過，它們跟留下的那本是書名作者相同、使用者標過不是同一本的套書不同冊，同名而內容不同的電子書，以及同一個 ISBN 的兩本實體書。單元測試全過，因為寫測試的人照錯的重複判定規則寫了期望值：規格寫的是同一個檔裡的書只比 id，實作與測試另外比了 ISBN 與書名作者。

1. **備份**：照〈會遷移資料庫或大量寫入的建置與測試之前〉的「判斷要不要備份」與「備份」做。往返要在手機上清掉資料再匯入，使用者原本的資料只剩這份備份；`<量測目錄>/backup/` 也是比對時舊版那一邊的資料庫，不另外拉。這個 session 稍早已經照那一節備份過時，沿用那一份，不重做：之後手機上若跑過新版，資料已經遷移，重做會用遷移過的資料覆寫 `backup/`。
   使用者裝的是 release 或商店版（`run-as` 回 `package not debuggable`）時，舊版那一邊的資料庫拉不到，停下來問使用者：往返改成只比對新舊兩份匯出檔，或在可除錯的同版建置上做。
2. **舊版匯出**：在使用者原本裝的那一版（`app-version.txt` 記的）上，用 APP 的匯出功能匯出（有範圍選項時選涵蓋最多的那一項）。先對照 `dumpsys package` 的版本與 `app-version.txt`，並跟使用者確認 `app-version.txt` 那一版是改版之前的版本；手機上已經不是那一版（這個 session 跑過新版）時，先照〈會遷移資料庫或大量寫入的建置與測試之前〉的「要還原時」裝回那一版並放回資料，再匯出。agent 要點舊版的畫面時，在裝回那一版用的工作樹裡用 `flutter run` 啟動（SKILL.md「啟動 APP」那一步）取得 `env.sh`，啟動之後 `grep -c 'Uninstalling old version'` 這次的 log 要是 0（不是 0 時資料已被刪，照「要還原時」重做再匯出），點按前照〈會寫入資料的點按〉先截圖確認座標；系統的檔案選擇器或分享面板不是 Flutter 畫面，用 `"${ADB:-adb}" -s "$ANDROID_SERIAL" shell input tap <實體像素 x> <y>` 點，或請使用者操作。匯出檔存在手機的哪裡由 APP 決定（下載目錄、分享面板選的位置；走分享面板時選存到裝置），路徑從 APP 匯出程式碼的 `<檔>:<行>` 或 `"${ADB:-adb}" -s "$ANDROID_SERIAL" shell ls -lt /sdcard/Download/` 取。`mkdir -p <量測目錄>/roundtrip` 之後用 `"${ADB:-adb}" -s "$ANDROID_SERIAL" pull '<手機上的路徑>' <量測目錄>/roundtrip/export.<副檔名>` 拉回，記下大小、`shasum -a 256` 的雜湊與它在手機上的路徑（收尾要用）。
3. **新版匯入空的資料庫**：
   - **確認備份仍是最新的**：結束舊版（`am force-stop`），取 `profile-measurement.md`〈清掉 APP 的資料〉第一次執行那一項的指令，把手機上的資料庫檔雜湊跟 `device.sha256` 比對；那一項自己寫的「不同時」處置不照做，不同時照本項處置。這時手機上仍是使用者原本的資料。相同就往下。不同時（舊版為了匯出被打開過，`-wal`、`-shm` 多半會變），不覆寫 `backup/`：照 `profile-measurement.md`〈停掉 APP，逐檔拉回並和手機上的原檔比對〉的拉法拉到新目錄 `<量測目錄>/backup-2/`，對它的副本跑 `content-queries.sql`，跟 `content-list.txt` 比對。內容相同就沿用 `backup/`；內容不同時，先把兩份內容清單的 diff 存檔並讀過：新增或改動的列只出現在舊版開啟時本來就會寫的表（附寫它的 `<檔>:<行>`）時，才以 `backup-2/` 為之後各步的備份與舊版那一邊，重新產生它的雜湊與內容清單，照 `profile-measurement.md`〈在手機上也放一份還原檔〉推到手機上的子目錄 `backup-2/`；其他情形（資料變少、別的表變了）停下來，把 diff 給使用者，`backup/` 繼續當還原檔。採用 `backup-2/` 時，之後各步與它們引用的 `profile-measurement.md`〈把還原檔放回去〉〈逐行比對內容〉裡的 `backup/`、`content-list.txt`、`device.sha256`（或 `backup.sha256`）與手機上的還原檔目錄，一律換成 `backup-2/` 那一套，包括第 4 步的筆數、第 6 步程式碼區塊的 `cp` 來源，以及「逐行比對內容」比對不同時重新推送的來源；不換時，還原會把舊的備份蓋回去。
   - **裝上新版**：在 APP 專案的根目錄（使用者的工作樹，不是〈裝回使用者原本的版本〉建的那一份工作樹）先 `source <暫存目錄>/measure/env.sh`，再 `flutter build apk --debug`（APP 平常帶建置設定檔或 flavor 時照帶）、`flutter install --debug -d "$ANDROID_SERIAL"`；在舊版的工作樹裡跑會裝回舊版，往返就變成舊版比舊版，比對照樣通過。APP 已經裝著時，`flutter install` 先解除安裝舊版，資料庫跟著刪掉（flutter_tools `commands/install.dart` 的 `installApp` 預設 `uninstall = true`），輸出印 `Uninstalling old version`，記下。從這裡起手機上已經不是使用者原本的資料：之後任何一步（含「分辨實際遺失」之後的重做）都不回到備份那幾步，也不跑〈清掉 APP 的資料〉第一次執行的雜湊比對，那幾步會用手機上的內容覆寫 `backup/`、`device.sha256`。
   - **確認資料是空的**：`source <暫存目錄>/measure/env.sh`（`$APP_ID`、`$APP_DIR` 在這一份裡），跑 `"${ADB:-adb}" -s "$ANDROID_SERIAL" shell "run-as $APP_ID find $APP_DIR -type f"`，確認沒有 `db-files.txt` 裡的資料庫檔；還在時（解除安裝失敗），照〈清掉 APP 的資料〉第二次執行那一項用絕對路徑刪。再照 SKILL.md「啟動 APP」那一步，在同一個工作樹裡 `flutter run`，確認畫面上的資料是空的。把匯出檔照〈會遷移資料庫或大量寫入的建置與測試之前〉的「匯入檔」那一項放進 `/sdcard/Download/`，用 APP 的匯入功能匯入，匯入結果的筆數（匯入幾筆、略過幾筆與原因，畫面或 log 上的）記進交付紀錄。結束 `flutter run`、`am force-stop` 之後，先跑 `"${ADB:-adb}" -s "$ANDROID_SERIAL" shell "run-as $APP_ID find $APP_DIR -type f" > <量測目錄>/roundtrip/new-files.txt`，從中取出新版的資料庫檔（主檔、`-wal`、`-shm`），寫進 `<量測目錄>/roundtrip/new-db-files.txt`；再照 `profile-measurement.md`〈停掉 APP，逐檔拉回並和手機上的原檔比對〉的拉法，把這些檔照相對路徑拉到 `<量測目錄>/roundtrip/new/`。
4. **列出匯出格式含哪些資料**：讀 `app-version.txt` 那一版（舊版）的匯出程式碼或格式規格，把匯出檔含哪些表與欄位寫進 `<量測目錄>/roundtrip/format-scope.txt`，每一項附 `<檔>:<行>` 與那一版的 commit；新版的匯出程式在這次改版裡可能改過，不能拿來判斷舊版寫出的檔含什麼。不在裡面的表與欄（借閱紀錄、使用者加的標記這類）是**格式本來不含**的資料：新版那一邊沒有，或由新版從其他欄位重建（重建出來的值在「分辨實際遺失」那一步的新版內部一致性檢查另外查），不放進比對查詢，另外列成 `<量測目錄>/roundtrip/format-excluded.txt`（**格式外資料清單**：每一列寫表或欄的名字、舊版的筆數與 `format-scope.txt` 的依據；舊版的筆數複製 `backup/` 的資料庫成副本，用 `sqlite3 -readonly <副本> 'SELECT COUNT(*) FROM <表>;'` 查），交付紀錄寫明往返之後這些資料不會留下。判成格式本來不含，依據只能是匯出格式的 `<檔>:<行>`；執行者自認「這張表不重要」不算。
5. **寫兩邊的查詢**：`<量測目錄>/roundtrip/old.sql` 與 `new.sql`，`format-scope.txt` 裡的每張表一組，兩邊輸出相同的欄、相同的順序，每一列開頭放表名，`ORDER BY` 輸出的每一欄（`ORDER BY 1, 2, …`：只排業務鍵時，識別碼與名稱相同的兩列順序不固定，diff 會印出假差異）；新版重新編號時，id 與外鍵不輸出，關聯表 join 回業務鍵（識別碼、名稱）再輸出；每張表另加一列 `SELECT '<表名>', COUNT(*) FROM <表>;`。排除時間戳（建立、修改、匯入時間）與衍生欄位（正規化過的搜尋欄、計數快取、排序用的鍵），排除了哪幾欄、各自的理由寫在查詢檔的註解，這就是比對欄位的紀錄。兩邊的 schema 不同（欄位改名、拆表）時，在查詢裡改寫成同一組輸出欄。
6. **比對**：用 `sqlite3 -readonly` 開副本，不開拉回來的檔（理由見 `profile-measurement.md`〈從副本產生一份內容清單〉）：

   ```bash
   R=<量測目錄>/roundtrip
   if mkdir "$R/old-copy" "$R/new-copy" &&                                       # 目錄已經存在時 mkdir 失敗，後面都不執行
      cp <量測目錄>/backup/<舊版資料庫的相對路徑>* "$R/old-copy/" &&              # 主檔與 -wal、-shm 一起複製
      cp "$R/new/<新版資料庫的相對路徑>"* "$R/new-copy/"; then
     sqlite3 -readonly "$R/old-copy/<舊版資料庫檔名>" < "$R/old.sql" > "$R/old.txt"
     sqlite3 -readonly "$R/new-copy/<新版資料庫檔名>" < "$R/new.sql" > "$R/new.txt"
     wc -l "$R/old.txt" "$R/new.txt"
     diff "$R/old.txt" "$R/new.txt" > "$R/diff.txt"; echo "diff exit=$?"
   else
     echo "副本目錄已經存在或複製失敗：換一個目錄名重跑，不覆寫"
   fi
   ```

   兩個資料庫的相對路徑與檔名在換資料庫套件時可能不同：舊版從 `db-files.txt` 取，新版從 `roundtrip/new-db-files.txt` 取；相對路徑是資料庫檔相對於 `$APP_DIR` 的路徑，`backup/` 與 `roundtrip/new/` 都照這個相對路徑存放。`diff exit=0`、而且兩個檔的行數都不是 0，才算相同；採用之前做一次正對照：把 `new.txt` 複製一份、刪掉其中一行，跟 `old.txt` diff，要印出那一行。
7. **分辨實際遺失**：比對查詢裡的表筆數不同、或 `diff.txt` 有行時，那幾行對應的資料是**實際遺失或被改寫**的資料。逐行對照匯入的 log 與匯入結果的略過原因，找出是哪幾筆、哪一條規則造成的。欄位值不同而匯入的程式刻意轉換的（附 `<檔>:<行>`），先對照改版之前的規格判斷這條規則對不對：判成對，才在兩邊的查詢裡把那一欄改成同一種寫法再比，不從比對拿掉；判成不對，照匯入的缺陷處理；判不了時，把差異與規則交給使用者。比對之外另跑兩項檢查，結果記進交付紀錄：
   - **新版內部的一致性**：同一件事記在兩張表時（書的借閱欄位與借閱紀錄表），對新版資料庫的副本寫一條查詢，列出兩邊對不上的列；格式外資料清單裡的表，新版應該從其他欄位重建或補寫的，也照這條查。新版只寫了其中一張表時，只跟舊版逐表比對的結果跟「格式本來不含」看起來一樣，所以要靠這條查詢分出來。
   - **新舊兩份匯出檔**：新版也匯出一份，拉回成 `<量測目錄>/roundtrip/export-new.<副檔名>`（重做時加 `-<n>`），記下它在手機上的路徑，跟 `export.<副檔名>` 逐筆比對；匯出檔帶著資料庫比對以外的欄位（原樣保存的欄位、時間的寫法）。時間時區、空欄位這類寫法不同而值相同的差異，先正規化成同一種寫法再比。其餘的是匯入的缺陷：把那幾筆與規則回報給使用者，修好之後從「新版匯入空的資料庫」的「裝上新版」那一項重做，之後的「確認資料是空的」與匯入、拉檔照做（「確認備份仍是最新的」不重做：手機上已經是匯入的結果）。重做時拉到 `roundtrip/new-<第幾次>/`，清單寫成 `new-files-<n>.txt`、`new-db-files-<n>.txt`，比對區塊的 `new-copy`、`old-copy`、`new.txt`、`diff.txt` 也加上 `-<n>`：沿用上一次的 `new/` 時，這次手機上沒有的 `-wal`、`-shm` 會留在目錄裡，被複製進副本，比對結果混進上一次的資料（推論，沒有實測）。`/sdcard/Download/` 裡這次推過的匯入檔沿用，`ls -l` 印出的大小要等於 `export.<副檔名>`。
8. **收尾**：手機上現在是新版與匯入的結果，不是使用者原本的資料：格式本來不含的那些表已經不在。有實際遺失時，照〈會遷移資料庫或大量寫入的建置與測試之前〉的「要還原時」還原。沒有遺失時，把格式外資料清單給使用者，問要留新版匯入的結果，還是還原成原本的資料與版本，回答記進交付紀錄；之後照同一節的「收尾」做（使用者選留新版時，跳過那一步「要不要裝回原本的版本」那一問）。舊版在手機上寫出的匯出檔（「舊版匯出」那一步記的路徑）、「匯入檔」那一項推進 `/sdcard/Download/` 的檔、新版匯出在手機上的檔（重做過時每一份都列）都含使用者的全部資料，跟 `/data/local/tmp/<applicationId>-measure/` 一起列給使用者，問過再用字面路徑刪；這一輪沒得到回答時，把這些路徑與刪除指令寫進給使用者的最後一則總結。

## 在使用者的真實資料上測會寫入的功能

〈會寫入資料的點按〉要求用測試資料拍。使用者在這次對話裡要求在他自己的資料上測會寫入的功能（合併、拆分、歸還這類），或測試資料重現不出要驗的情形而使用者同意用真實資料時，照這一節做：每一項寫入做完都要證明資料回到原狀，回不去時從基準還原。這一節與上一節〈改版會重建或遷移資料庫時…〉用的是 adb、`run-as` 與 `sqlite3`，適用 Android 實機、資料存在 SQLite、可除錯的建置；iOS 模擬器沒有寫在這兩節。

1. **先拉基準**：照〈會遷移資料庫或大量寫入的建置與測試之前〉的「判斷要不要備份」與「備份」做。`<量測目錄>/backup/`、`content-list.txt` 與手機上的 `/data/local/tmp/<applicationId>-measure/` 就是基準與還原檔。這個 session 稍早已經備份過時，先照往返那一節「確認備份仍是最新的」的比對確認手機上的資料仍等於備份；不同時（備份之後使用者自己寫過資料），不覆寫 `backup/`，基準另拉到 `<量測目錄>/baseline-<n>/`：重跑 `run-as … find` 列出現在的全部檔案，存成 `baseline-<n>/app-files.txt` 與 `db-files.txt`，照 `profile-measurement.md`〈停掉 APP，逐檔拉回並和手機上的原檔比對〉的拉法拉檔，產生它自己的雜湊與內容清單（使用者在備份之後新建的檔，例如封面圖，要在這份檔案清單裡，從基準還原時才不會被當成新建的檔刪掉），推到手機上的新子目錄，從基準還原時用這一份：拿舊的備份還原，會抹掉使用者在備份之後寫的資料。之後各步用四個名字指基準：**基準目錄**、**基準清單**、**基準雜湊**與**手機上的還原檔目錄**。沒有另拉時，它們是 `backup/`、`content-list.txt`、`device.sha256` 與 `/data/local/tmp/<applicationId>-measure/`；另拉時，是 `baseline-<n>/`、它的內容清單、它的雜湊檔與推上去的新子目錄。用到的是哪一套，記進交付紀錄。比對查詢涵蓋的表二選一，選了哪一種記進交付紀錄：(a) 從受測函式的寫入路徑取，每張表附寫它的 `<檔>:<行>`（合併會改到項目本身與關聯表、歸還會改到借閱紀錄）；(b) 比對全部的表（受測的建置會遷移資料庫時，表清單與兩種查詢都對下面 `migrated/` 的副本取，遷移新增的表才在範圍裡；全文搜尋的影子表、快取表這類衍生表照往返那一節「寫兩邊的查詢」排除並寫出理由）：對基準目錄裡資料庫的副本跑 `sqlite3 -readonly <副本> .tables` 列出全部的表，每張表一條 `SELECT * FROM <表> ORDER BY 1, 2, …`（排序寫到輸出的每一欄）。兩種都不選時間戳欄。執行者沒查寫入路徑就沿用原本的 `content-queries.sql`，合併留下的關聯列這類殘留留在沒被查的表裡，比對照樣相同。查詢改過時，對基準目錄的副本重跑一次，重新產生基準清單。受測的建置會遷移資料庫時，遷移之後的內容跟 `content-list.txt` 本來就不同，每一項都會被判成復原不完整：先用受測的建置開一次、停掉，照「每項做完拉一份跟基準比對」的拉法拉一份到 `<量測目錄>/migrated/`，對它的副本跑同一份查詢（遷移改了欄位名時用 `content-queries-after.sql`）存成 `<量測目錄>/content-list-migrated.txt`，「每項做完拉一份跟基準比對」改跟這一份比；從基準還原時放回的仍是遷移前的備份，放回之後再開一次會重新遷移。
2. **每項做完拉一份跟基準比對**：一項寫入做完（含按「復原」或在 APP 裡做反向操作）、畫面停住之後，照 `profile-measurement.md`〈逐行比對內容〉的拉法把資料庫檔（主檔、`-wal`、`-shm`）拉到 `<量測目錄>/after-<項目名>/`（`backup/` 以外的目錄），複製一份，用 `sqlite3 -readonly` 對副本跑「先拉基準」那一項定下的比對查詢，跟基準清單（受測的建置會遷移資料庫時，跟「先拉基準」那一項產生的 `content-list-migrated.txt`）逐行比對。相同才算這一項復原完整，比對結果與檔名記進交付紀錄。APP 開著時拉，三個檔不是同一刻拉的，可能多出或少了最後一次寫入（推論，沒有實測）：比對不同時，先結束 `flutter run` 並 `am force-stop` 再拉一次；仍然不同就照「復原失敗或要撤銷時從基準還原」還原。
3. **復原失敗或要撤銷時從基準還原**：結束 `flutter run`，再 `"${ADB:-adb}" -s "$ANDROID_SERIAL" shell am force-stop <applicationId>`。照 `profile-measurement.md`〈把還原檔放回去〉把手機上的還原檔目錄（「先拉基準」那一項定的）裡的檔 `run-as cp` 回 APP 的資料目錄，不重裝（手機上是這次 `flutter run` 裝的版本，放回的是它讀的那幾個檔；殘留的 `-wal`、`-shm` 與新建的檔照那一步刪）。放回之後跑下面這一條，跟基準雜湊逐檔比對（`$APP_ID`、`$APP_DIR` 在 `<暫存目錄>/measure/env.sh`，先 `source` 它）：

   ```bash
   source <暫存目錄>/measure/env.sh
   "${ADB:-adb}" -s "$ANDROID_SERIAL" shell "run-as $APP_ID sh -c 'cd $APP_DIR && sha256sum <./相對路徑...>'"
   ```

   `<./相對路徑...>` 填基準雜湊檔裡列的每一個路徑。相同之後才重新 `flutter run`（SKILL.md「啟動 APP」那一步，改寫 `<暫存目錄>/env.sh`），啟動之後 `grep -c 'Uninstalling old version'` 這次的 log 要是 0；不是 0 時資料又被刪了，重做「復原失敗或要撤銷時從基準還原」；重做之後仍不是 0 時停下來，把 log 那一行給使用者。
4. **按提示列（SnackBar）上的動作（「復原」）**：先讀 APP 那支 SnackBar 的 `persist` 與 `duration`，記下 `<檔>:<行>`。較新的 Flutter 裡，帶動作的 SnackBar 沒有設 `persist` 時預設不逾時（3.41.3 的 `material/snack_bar.dart` 寫 `persist = persist ?? action != null`；從哪一版開始沒有核對，看 APP 用的 SDK 裡這一行），開著 TalkBack 時也不逾時；這時沒有時間壓力，照一般流程截圖確認再按。`persist` 是 false 時，提示列只停留 `duration` 那幾秒（實測的 APP 把帶動作的提示列設成 9 秒），agent 截一張圖、讀圖、決定下一步的一輪常比這段時間長：實測兩次都在讀圖時錯過了「復原」，兩次都只能從基準還原。所以觸發寫入與按動作鍵寫在同一次 shell 呼叫，中間不截圖、不讀圖；寫入鍵的座標在這次呼叫之前照〈會寫入資料的點按〉先截圖確認。動作鍵的位置不從截圖量，用 `uiautomator dump` 讀：Flutter 的語意節點會出現在 dump 裡，提示列的鍵以 `text` 或 `content-desc` 出現，`bounds` 是那顆鍵在實體像素上的左上角與右下角。

   ```bash
   source <暫存目錄>/env.sh
   $D tap <寫入鍵的 x> <寫入鍵的 y>        # 觸發寫入（邏輯座標）；不帶 SHOT：截圖前等的 1.2 秒算在提示列的停留時間裡
   "${ADB:-adb}" -s "$ANDROID_SERIAL" shell uiautomator dump /data/local/tmp/<applicationId>-ui.xml
   "${ADB:-adb}" -s "$ANDROID_SERIAL" exec-out cat /data/local/tmp/<applicationId>-ui.xml > <暫存目錄>/ui.xml
   c=$(grep -oE '<node [^>]*(text|content-desc)="<動作鍵的字>"[^>]*' <暫存目錄>/ui.xml | head -1 | sed -E 's/.*bounds="\[([0-9]+),([0-9]+)\]\[([0-9]+),([0-9]+)\]".*/\1 \2 \3 \4/' | awk 'NF==4{print int(($1+$3)/2), int(($2+$4)/2)}')
   if [ -n "$c" ]; then read x y <<< "$c"; "${ADB:-adb}" -s "$ANDROID_SERIAL" shell input tap "$x" "$y"; echo "tap $x $y"; else echo "dump 裡沒有<動作鍵的字>"; fi
   ```

   `<動作鍵的字>` 從 APP 的字串資源取目前語系的那一個（「復原」）。`drive.sh tap` 接受邏輯座標，`adb shell input tap` 接受實體像素，`bounds` 已經是實體像素，不再乘裝置像素比；`read x y <<<` 在 bash 與 zsh 都會把兩個數字分開（zsh 不切變數，見〈症狀與處置〉）。時間成本：`drive.sh tap` 先送喚醒鍵、啟動一次 `dart` 求值，再等 `$WAIT`（預設 0.8 秒）；`uiautomator dump` 本身要幾秒（沒有逐次計時）。這幾段加總要小於提示列的停留時間，所以中間不加任何等待或截圖；加總是否來得及，先拿一次不寫入的點按，對同一段指令用 `time { …; }` 計時一次再用；計時超過停留時間時，這一項不由 agent 按「復原」，請使用者在手機上按，或改測 APP 裡的反向操作。印出 `tap` 那一行之後截一張圖，確認提示列消失、畫面回到寫入前，再照「每項做完拉一份跟基準比對」比對；印出「dump 裡沒有」或沒有印出 `tap` 時（提示列已經消失、字不對、dump 失敗），不再補按，照「復原失敗或要撤銷時從基準還原」還原。`/data/local/tmp/<applicationId>-ui.xml` 含畫面上的文字（使用者的資料），在「收尾」那一步列出。
5. **收尾**：最後一項比對相同之後，照〈會遷移資料庫或大量寫入的建置與測試之前〉的「收尾」做：列出 `/data/local/tmp/<applicationId>-measure/`（含另拉的基準子目錄）與 `/data/local/tmp/<applicationId>-ui.xml`，問過再用字面路徑刪（沒得到回答時，路徑與刪除指令寫進給使用者的最後一則總結）；問使用者要不要裝回 `app-version.txt` 那一版；受測的建置遷移過資料庫時，另問要不要從基準還原成遷移前的資料。

## 主機的磁碟

主機的磁碟寫滿時，建置會把 Gradle 的快取寫壞（〈症狀與處置〉的 Gradle 那一列），同一時間在跑的測試與截圖可能作廢（實測一次 6 套整套測試同時跑，其中 2 套的結果作廢），磁碟滿之後的結果要重跑才採用。所以：

- **每圈都截圖的迴圈寫上限**：連拍用 `for i in $(seq <N>)`，N 乘上每張截圖的大小要小於可用空間的一半，不寫沒有結束條件的迴圈。條件成立才截一張的輪詢只受次數上限管，不受這個限制。
- **同時跑幾套整套測試由可用空間決定**：每一套各自編譯一份建置產物。沒有量過一套的增量時，同時只跑一套。
- **建置之前看一次可用空間**：`df -h <APP 專案根目錄>`，跟這個專案一次建置用掉的量比（profile 版增量建置約 1 GB，見 `profile-measurement.md`〈跑之前：手機與主機的狀態〉的主機磁碟那一項；整套測試的增量另外量）。
- **刪檔之後等一下再看**：刪掉的檔佔的空間不一定立刻出現在可用空間裡（macOS 主機上遇過一次約 1 GB 過了約 20 秒才出現；有本機快照時可能一直不回來）。等 60 秒之後連續兩次（隔 20 秒）相同才採用，不要因為第一次的值不夠就再刪別的檔。

## 設備設定的還原

拍亮暗兩組、驗大字級或換 Android 導覽方式時，要改使用者設備的設定。改之前記下要改的那幾項的原值，拍完把改過的每一項還原並確認（沒改的不動）。先 `source` `env.sh`（SKILL.md 的啟動那一步）。表裡的 `adb` 指 `"${ADB:-adb}" -s "$ANDROID_SERIAL"`，`$IOS_UDID` 也取自 `env.sh`：adb 不在 PATH 時照 `SKILL.md`〈前置〉的順序找到路徑後設成 `ADB`；接了不只一台設備時要帶 `-s`，否則 adb 回報 more than one device。兩台設備各用一個子目錄時，`source` 的是那台的 `env.sh`，原值寫進那台的 `device-original.txt`。

| 設定 | 讀原值 | 改與還原 |
|------|--------|---------|
| Android 深色模式 | `adb shell cmd uimode night`（印 `Night mode: yes`、`no`、`auto` 或 `custom`） | `adb shell cmd uimode night <值>`，`<值>` 填 `yes`、`no` 或 `auto` 其中一個，還原時填讀到的原值。讀到的值不是 `yes`、`no`、`auto` 其中之一時（例如依排程或就寢時間切換的設定），這一批不切換深色模式，請使用者在手機上切換，拍完再請使用者切回 |
| Android 導覽方式 | `adb shell settings get secure navigation_mode`（`0` 三鍵導覽、`1` 兩鍵導覽（舊版 Android）、`2` 手勢導覽） | 請使用者在手機的設定裡切換，拍完再請使用者切回。`adb shell cmd overlay enable com.android.internal.systemui.navbar.threebutton`（切三鍵）與 `adb shell cmd overlay enable com.android.internal.systemui.navbar.gestural`（切手勢）在部分機型可以切換，在 Samsung 上沒有實測；用了之後照樣讀一次 `navigation_mode` 確認 |
| Android 字級 | `adb shell settings get system font_scale` | `adb shell settings put system font_scale <值>`（最大值依機型而定：請使用者在設定裡把字級拉到最大，讀一次 `font_scale` 記成這台的上限）；原值讀到 `null`（沒設過）時用 `adb shell settings delete system font_scale` 還原 |
| iOS 模擬器外觀 | `xcrun simctl ui "$IOS_UDID" appearance` | `xcrun simctl ui "$IOS_UDID" appearance <值>`，`<值>` 填 `light` 或 `dark`，還原時填讀到的原值 |
| iOS 模擬器字級 | `xcrun simctl ui "$IOS_UDID" content_size`（預設印 `large`） | `xcrun simctl ui "$IOS_UDID" content_size <值>`，值見 `xcrun simctl ui` 的說明，還原時填讀到的原值 |

原值寫進暫存檔，不只記在對話裡：context 被壓縮之後，對話裡的原值可能就讀不到了。使用者沒有要求驗的設定（例如字級）不改。
