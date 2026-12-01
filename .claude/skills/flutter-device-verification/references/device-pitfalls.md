# 實機與模擬器上的陷阱與處置

> **何時讀**：`SKILL.md` 的流程在某一步出現跟預期不同的結果時（截圖全黑、操作沒反應、對話框不見、模擬器拍不到某個狀態），依症狀查下表；開始一批截圖之前，先讀〈會寫入資料的點按〉與〈設備設定的還原〉；這次的建置會遷移資料庫、或要在設備上跑大量寫入的測試時，第一次執行之前讀〈會遷移資料庫或大量寫入的建置與測試之前〉；跑建置、整套測試或截圖迴圈之前讀〈主機的磁碟〉。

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
