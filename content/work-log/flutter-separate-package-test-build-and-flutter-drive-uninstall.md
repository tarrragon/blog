---
title: "在裝著使用者 APP 的 Android 手機上跑 Flutter integration test：另一個套件名稱的測試版隔離的範圍、各個 flutter 指令對準的套件名稱、只用 flutter build 加 adb 的流程，以及執行前後的保護與腳本的寫法"
slug: "flutter-separate-package-test-build-and-flutter-drive-uninstall"
date: 2026-12-03
draft: false
description: "要在一支裝著使用者真實資料的 Android 手機上跑會寫入資料的 Flutter integration test，打算用 applicationIdSuffix 另外裝一個套件名稱的測試版來隔離；或跑完 flutter drive 之後手機上使用者原本的 APP 不在了，要查是哪個指令解除安裝了哪個套件時讀"
tags: ["flutter", "android", "integration_test", "flutter-drive", "adb", "testing", "data-safety"]
---

事件發生在 2026 年 12 月 3 日。環境是一個 Flutter 3.41.3 的書庫 APP、Android 實機 Samsung SM-S9010（Android 16），以及一台 macOS 的開發機。手機上裝著這個 APP 的 debug 版，存著使用者真實的書庫（一千多本書）。當時在做的操作是讓一支 integration test 在這支手機上跑：測試在 APP 裡匯入、編輯筆記、匯出，經由 `adb reverse` 跟開發機上的腳本交換檔案，驗證 APP 與瀏覽器擴充功能之間的資料往返（往返驗證的設計在 [兩個 repo 共用交換格式時的往返驗證：共用情境檔、兩邊輪流重播到 golden 收斂、時間寫成符號、正對照找出沒走到的規則、跨語言正規化的排序，以及空書庫匯入之後讀不到書的缺陷](/work-log/cross-repo-round-trip-verification-by-golden-replay/)）。為了不動到使用者的資料，APP 的 gradle 設定加了一個屬性：建置時帶這個屬性，套件名稱後面就加上 `.e2e`，建出來的測試版是另一個 APP。

這篇整理另一個套件名稱的測試版要怎麼做，才跟使用者的 APP 分開：另一個套件名稱隔離的範圍、`flutter drive` 解除安裝的套件名稱從哪裡來、從手機的 log 找出被解除安裝的是哪一個套件、`flutter test integration_test`、`flutter run` 與 `flutter install` 各自對準哪一個套件名稱、只用 `flutter build` 加 adb 指令的流程與測試結果的回傳、執行前後的保護（備份、安裝狀態的比對、`build/` 裡留下的測試版 APK），以及腳本裡改變手機上的套件或畫面的指令怎麼集中在一個函式。使用者資料的備份與還原步驟，以及用 `sqlite3` 查看 WAL 模式的備份會改到備份這件事，寫在 [Flutter 實機效能量測的排查：integration_test 的打字、無障礙樹、頁面監聽與背景等待，以及 flutter drive 解除安裝 APP 時的資料保全](/work-log/flutter-integration-test-profile-measurement-pitfalls/) 的〈`flutter drive` 結束時解除安裝 APP〉與〈查看備份時改到備份〉兩節，這篇不重寫。這篇只涵蓋 Android。

## 另一個套件名稱的測試版隔離的範圍

Android 以套件名稱（applicationId）區分 APP：套件名稱不同的兩個 APK 是兩個 APP，各自安裝、各自有私有資料目錄（`/data/user/0/<套件名稱>/`），解除安裝其中一個不影響另一個。Flutter 專案的套件名稱寫在 `android/app/build.gradle`（或 `build.gradle.kts`）的 `defaultConfig` 的 `applicationId`。同一個區塊的 `applicationIdSuffix` 預設不設，建出來的套件名稱就是 `applicationId`，自己裝來用的與發布出去的都是這一個名稱，下文把它叫做**正式套件名稱**，也就是使用者 APP 的套件名稱。要讓同一支手機同時裝著兩份時，用 `applicationIdSuffix` 替其中一份加後綴；寫成只在帶某個 gradle 屬性時才加，平常的建置不受影響：

```groovy
if (project.hasProperty("e2e")) {
    applicationIdSuffix = ".e2e"
}
```

`e2e` 是自取的屬性名，建置時用 `-P e2e=true` 帶入；`flutter build apk`、`flutter run` 與 `flutter drive` 接受 `-P`，轉交給 gradle，`flutter test` 不接受。`build.gradle.kts` 的寫法相同。

這樣建出來的測試版跟使用者的 APP 分開的是私有資料目錄與安裝本身。公開儲存空間（例如 `Download/`）裡的檔，以及 APP 連到的雲端後端，兩個 APP 都讀寫得到，測試寫到這兩種地方時，使用者的資料一樣會被改到。依套件名稱註冊的設定（例如 Firebase 的 `google-services.json` 只列了正式套件名稱）對不上加了後綴的名稱，這類專案加了後綴的建置可能失敗。

這份隔離成立的前提，是每一個會安裝、停止或解除安裝 APP 的指令都對準測試版的套件名稱。這次的事件裡，加了後綴的建置本身是對的，出錯的是 `flutter drive` 結束時對準的套件名稱。

## `flutter drive` 解除安裝的套件名稱從哪裡來

`flutter drive` 跑完測試之後，預設會停止並解除安裝 APP，APP 的資料跟著刪掉；帶 `--keep-app-running` 時兩者都不做。這次跑的是 `flutter drive -P e2e=true --target=<測試檔> --driver=<driver 檔>`，跑完之後手機上的測試版還在，使用者原本的 APP 不在了，所以要查的是被解除安裝的套件名稱從哪裡來，以及為什麼不是加了後綴的那一個。

flutter_tools 的原始碼寫出了套件名稱的來源（路徑相對於 Flutter SDK 的 `packages/flutter_tools/lib/src/`）。`drive/drive_service.dart` 在啟動 APP 之前，就向 `android/application_package.dart` 要這次的套件。沒有用 `--use-application-binary` 指定 APK 時，`application_package.dart` 先找 `build/app/outputs/flutter-apk/app-<模式>.apk`（有 flavor 時是 `app-<flavor>-<模式>.apk`），檔案存在時讀這個 APK 的套件名稱，原始碼的註解寫的理由是 gradle 可能改掉套件名稱、要看實際建出來的是什麼；檔案不存在時，取 `AndroidManifest.xml` 的 `package` 屬性或 `build.gradle` 的 `namespace`。測試結束時，`drive_service.dart` 的 `stop` 用這個套件停止 APP，再解除安裝它。

這個 APK 是建置之前就在 `build/` 裡的檔，也就是上一次建置留下的那一份。這次跑 `flutter drive` 之前，同一個專案最後一次建置是 `flutter run` 建的、不帶後綴的 debug 版，`build/app/outputs/flutter-apk/app-debug.apk` 的套件名稱是正式套件名稱。所以 `flutter drive` 決定的套件名稱是使用者 APP 的名稱；它接著建出加了後綴的測試版、裝上、跑完測試，結束時解除安裝的卻是使用者的 APP。`build/` 裡沒有舊 APK 時，套件名稱取自 manifest 或 `namespace`，同樣不含 `-P` 加上的後綴。

`flutter drive --use-application-binary <APK>` 走另一條路：套件名稱取自指定的 APK，`flutter drive` 不建置，結束時解除安裝的是那個 APK 的套件（`flutter_application_package.dart`、`drive/drive_service.dart`）。把 `flutter build` 建出的測試版 APK 交給它，結束時解除安裝的就是測試版。這條路是讀原始碼得到的，沒有在手機上跑過；這次用的是下面實測過的 adb 流程。

## 從手機的 log 找出被解除安裝的是哪一個套件

APP 不見之後，`adb shell pm list packages` 列不到它，從這一點看不出是哪個指令、什麼時候解除安裝的。手機的 log 記下了 adb 收到的每一條 shell 指令與套件被移除的事件：

```bash
adb logcat -d -v time | grep -E "cmd package 'uninstall'|PACKAGE_REMOVED" | grep <使用者 APP 的套件名稱>
```

`-d` 讀出目前 log 緩衝區裡的內容後結束，`-v time` 在每一行前面印出時間。最後一段 `grep` 填使用者 APP 的套件名稱：測試版的名稱是它加上後綴，所以兩者的紀錄都會列出。這次讀到的是下面三行（日期與程序編號刪掉了，套件名稱換成範例的 `com.example.books`）：

```text
01:01:20.983 I/adbd: adbd service requested 'shell,v2,...:cmd package 'uninstall' 'com.example.books''
01:01:21.413 D/SdpManagerImpl.receiver: On android.intent.action.PACKAGE_REMOVED : DATA = package:com.example.books, ... Is replacing? false
01:01:21.485 I/adbd: adbd service requested 'shell,v2,...:cmd package 'uninstall' 'com.example.books.e2e''
```

第一行是 adbd（手機上接收 adb 指令的程序）收到解除安裝使用者 APP 的指令，時間落在 `flutter drive` 結束的那一刻。第二行是系統發出套件被移除的廣播時，一個系統元件印的紀錄：`Is replacing? false` 代表這是解除安裝，不是覆蓋安裝時的移除（覆蓋安裝時這個欄位是 `true`）。第三行是開發機上的腳本在收尾時解除安裝測試版，晚了半秒。這兩種字串都是在這支 Samsung 手機上讀到的：`SdpManagerImpl` 是 Samsung 的系統元件，其他廠牌的手機不一定印這一行；`adbd` 那一行在其他機型上印不印，沒有確認。log 緩衝區的大小有限，舊的紀錄會被新的蓋掉，所以發現 APP 不見時要盡快讀；讀到的時間對得上哪一次執行，比對執行腳本或 `flutter drive` 的輸出時間。

## `flutter test integration_test`、`flutter run` 與 `flutter install` 對準的套件名稱

`flutter drive` 以外，會在手機上安裝 APP 的 flutter 指令還有三個。它們在什麼時候決定套件名稱、對那個名稱做什麼，同樣寫在 flutter_tools 的原始碼裡；這三個指令沒有在這次的手機上跑過，下表是讀原始碼得到的：

| 指令                            | 建置              | 對套件做的事與對準的名稱                                                                                                                                                                                      | 原始碼                                                 |
| ------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------ |
| `flutter test integration_test` | 建置；不接受 `-P` | 建置之前先讀 `build/` 裡上一次建出的 APK 的套件名稱，沒有 APK 時取 manifest 的 `package` 或 `build.gradle` 的 `namespace`（同〈`flutter drive` 解除安裝的套件名稱從哪裡來〉）；結束時用這個名稱停止並解除安裝 | `test/integration_test_device.dart`                    |
| `flutter run`                   | 建置；接受 `-P`   | 安裝，以及安裝失敗時的解除安裝與重裝：對準建置之後從新的 APK 重讀的名稱；按 `q` 或 Ctrl-C 結束時停止 APP：對準建置前讀到的名稱（`build/` 裡上一次的 APK 或 manifest）                                         | `android/android_device.dart`、`resident_runner.dart`  |
| `flutter install`               | 不建置；不讀 `-P` | 依模式（預設 release，帶 `--debug` 時是 debug）取 `build/` 裡對應的 APK，沒有這個檔時取 manifest 或 `namespace` 的名稱；手機上已經有這個名稱的 APP 時，先解除安裝它再安裝，APK 不存在時解除安裝之後安裝失敗   | `commands/install.dart`、`runner/flutter_command.dart` |

這三個指令在裝著使用者 APP 的手機上，後果各不相同。下面假設 manifest 或 `namespace` 的名稱等於正式套件名稱（Flutter 專案範本建出來時兩者相同）。`flutter test integration_test` 不接受 `-P`，只建得出正式套件名稱的建置；`build/` 裡是正式套件名稱的 APK、或沒有 APK 時，結束時解除安裝的是使用者的 APP，跟這次的 `flutter drive` 相同。`flutter run -P e2e=true` 安裝的、安裝失敗時解除安裝的都是測試版，對使用者的資料沒有動作；結束時它用建置前讀到的名稱停止 APP，那個名稱是正式套件名稱時，被停止的是使用者的 APP（只停止程序，資料還在）。不帶 `-P` 的 `flutter run` 在使用者的 APP 上覆蓋安裝；覆蓋安裝失敗時，`flutter run` 不看失敗的原因，接著把使用者的 APP 連同資料解除安裝再重裝。手機上那一份是另一把金鑰簽的（商店版、設定了正式簽章的 release 版、別台開發機建的 debug 版），或它的 versionCode 比這次建的高（`flutter run` 安裝時沒有帶允許降版的選項），覆蓋安裝都會失敗。`flutter install` 不帶 `--debug` 時讀的是 `app-release.apk`：這個檔不存在時名稱取自 manifest，它先把使用者的 APP 連同資料解除安裝，接著因為檔案不存在而安裝失敗；這個檔存在而且是正式套件名稱的建置時（不帶模式的 `flutter build apk` 預設建 release），它同樣先解除安裝使用者的 APP，再裝上那一份。

所以測試版的流程裡，腳本呼叫的 flutter 指令只有 `flutter build`：它在開發機上建置，不連手機，對手機上的任何套件都沒有動作。安裝、啟動與解除安裝改用 adb 指令，每一條都寫出測試版的套件名稱。`flutter run -P` 對使用者的資料沒有風險，這次沒有用它，因為這個流程不需要開發機連著 APP 的除錯連線。

## 只用 `flutter build` 加 adb 指令的流程

測試版的建置、安裝、啟動與解除安裝拆開來做，每一步對準的套件名稱都由這次建出的 APK 決定。下面的指令在 APP 專案的根目錄執行：

```bash
flutter build apk --debug -P e2e=true --target=integration_test/<測試檔>.dart --dart-define=<變數名>=<port>
<Android SDK>/build-tools/<版本>/aapt2 dump packagename build/app/outputs/flutter-apk/app-debug.apk
<Android SDK>/build-tools/<版本>/aapt2 dump badging build/app/outputs/flutter-apk/app-debug.apk | grep launchable-activity
adb install -r -t <APK 的絕對路徑>
adb reverse tcp:<port> tcp:<port>
adb shell am start -n <測試版的套件名稱>/<launchable-activity 的 name>
```

- `--target` 指向 integration test 的檔案：建出來的 APK，進入點就是這支測試的 `main`。`--dart-define` 把開發機上 HTTP 服務的埠號傳給測試，`<變數名>` 是測試裡 `const int.fromEnvironment('<變數名>')` 讀的名字，`<port>` 取開發機上沒被佔用的埠。
- APK 的路徑相對於專案根目錄；有 flavor 時檔名是 `app-<flavor>-debug.apk`，`flutter build` 最後一行印出的就是這次建出的檔。`<APK 的絕對路徑>` 填的是 `aapt2` 讀過的同一個檔。
- `aapt2` 在 Android SDK 的 `build-tools/<版本>/` 底下（`<Android SDK>` 在 macOS 預設是 `~/Library/Android/sdk`，`<版本>` 取任一個有 `aapt2` 的版本），通常不在 PATH 上，所以寫完整路徑。它讀出 APK 實際的套件名稱與啟動用的 activity。印出的套件名稱跟使用者 APP 相同時，`-P` 沒有套用，這個 APK 不裝；buildType 或 flavor 也帶後綴時，名稱會多一段（例如 `.e2e.debug`）。之後每一條指令寫的都是 `aapt2` 印出的字面值，不自己拼。activity 的類別名不跟著套件名稱的後綴變，所以也從 APK 讀。
- `adb install` 只安裝這一個檔：`-r` 讓同一個套件名稱的 APP 已經裝著時覆蓋安裝（這裡是上一次留下的測試版），`-t` 允許安裝帶 `testOnly` 標記的 APK。
- `adb reverse` 把手機上的 `127.0.0.1:<port>` 轉到開發機的同一個埠。測試一啟動就連開發機，所以這一條在 `am start` 之前。
- `am start` 之後，integration test 的 `main` 直接開始跑測試，不需要 `flutter drive` 連上（實測）。用 `flutter drive` 跑時，driver 經由 VM service 向測試要結果（每一個測試通過或失敗，以及 `reportData`）；用 `am start` 啟動時沒有 driver 來要，所以結果由測試自己用 HTTP 送到開發機，要交回的檔案也一起送。
- 開發機收到標明測試結束的那一筆結果，才算跑完；這次的做法是開發機依情境逐步發指令給測試，最後一步的結果回來就結束。開發機在腳本設定的時限內沒收到下一筆，或 `adb shell pidof <測試版的套件名稱>` 沒有輸出（測試的程序已經結束），算失敗，原因在 `adb logcat -d` 裡。

收尾時用 `adb uninstall <測試版的套件名稱>` 解除安裝測試版、`adb reverse --remove tcp:<port>` 拿掉轉送，套件名稱同樣寫 `aapt2` 印出的字面值。

## 執行前後的保護：備份、安裝狀態的比對與 `build/` 裡留下的測試版 APK

〈只用 `flutter build` 加 adb 指令的流程〉裡，每一條會改變手機上的套件的指令寫的都是測試版的套件名稱。這個性質要每一步都照做才成立：腳本被改過，或有人在同一個專案順手跑了 `flutter drive`、`flutter test integration_test`，使用者的 APP 就可能被解除安裝。所以每一次執行的前後各有保護。

**執行之前備份使用者的資料**。這次的腳本用 `run-as` 把使用者 APP 私有資料目錄裡的 `databases/`、`app_flutter/`、`files/`、`shared_prefs/` 打包讀到開發機；[Flutter 實機效能量測的排查：integration_test 的打字、無障礙樹、頁面監聽與背景等待，以及 flutter drive 解除安裝 APP 時的資料保全](/work-log/flutter-integration-test-profile-measurement-pitfalls/) 的〈`flutter drive` 結束時解除安裝 APP〉那一節的步驟只讀 `databases/` 裡的資料庫檔（先 `am force-stop` 使用者的 APP，再逐檔讀出、記下 `shasum` 雜湊與 `ls -l` 的權限），APP 的資料只存在資料庫裡時兩者等效。`run-as` 只對 debug 版有效。使用者裝的是商店版或 release 版時，資料讀不出來，備份做不到；被解除安裝的風險不變，而資料無法還原，所以這種手機只跑沒有任何安裝、停止或解除安裝的指令對準使用者套件名稱的流程，也就是〈只用 `flutter build` 加 adb 指令的流程〉，並且照樣比對安裝狀態。

**執行前後比對使用者 APP 的安裝狀態**：

```bash
adb shell "dumpsys package <使用者 APP 的套件名稱> | grep -E 'firstInstallTime|lastUpdateTime|versionCode'" > user-app-before.txt
# 執行之後
adb shell "dumpsys package <使用者 APP 的套件名稱> | grep -E 'firstInstallTime|lastUpdateTime|versionCode'" > user-app-after.txt
diff user-app-before.txt user-app-after.txt && adb shell pm path <使用者 APP 的套件名稱>
```

Android 的 `PackageInfo` 文件把 `firstInstallTime` 定義成第一次安裝的時間，`lastUpdateTime` 定義成最後一次安裝或更新的時間。由這兩個定義推得：解除安裝後重裝時兩者都變成重裝的時間，覆蓋安裝時只有 `lastUpdateTime` 變；`versionCode` 在裝上 versionCode 不同的建置時變（同一份 `pubspec.yaml` 建的版本相同，這時只有 `lastUpdateTime` 變）。`diff` 沒有輸出、`pm path` 印出路徑，代表使用者的 APP 還在，而且沒有被重裝或覆蓋。執行之後的輸出要存成另一個檔：寫回 `user-app-before.txt` 的話，基準被蓋掉，比對永遠相同。這三項只反映安裝與更新，測試在使用者的 APP 裡寫入資料、或有人對它跑了 `pm clear` 時，三項都不變；資料有沒有被改，要把資料庫拉回開發機逐列比對。

**`build/` 裡留下的測試版 APK** 改變的是下一次讀這個檔的 flutter 指令對準哪個套件。流程跑完之後，`flutter build` 最後一行印出的那個 APK（`app-debug.apk`）是測試版。之後在同一個專案跑 `flutter install --debug`，裝上的是測試版而不是正式套件名稱的建置。用 debug 模式（兩者的預設）跑不帶 `-P` 的 `flutter drive` 或 `flutter test integration_test`，它們在建置前決定的是測試版的名稱，接著把正式套件名稱的建置覆蓋安裝在使用者的 APP 上，結束時解除安裝的是測試版：覆蓋成功時資料還在，使用者的 APP 換成以測試檔為進入點、套件名稱是正式套件名稱的建置；簽章或版本不合而覆蓋失敗時，flutter 工具先解除安裝使用者的 APP 再重裝。把這個 APK 刪掉或重建成正式套件名稱的建置，這兩個指令就回到這次事件的情形，結束時解除安裝使用者的 APP；`flutter drive --profile` 讀的是 `app-profile.apk`，同樣是這次事件的情形。

這兩個指令對準哪個套件，取決於 `build/` 裡上一次建置留下的那一份，跟這一次的指令無關。不帶 `-P` 時，不論留著哪一份，都會覆蓋安裝或解除安裝使用者的 APP；`flutter drive` 帶 `-P` 時，只有 `build/` 裡剛好是測試版 APK 才對準測試版，而那一份是誰留下的，指令本身不檢查，所以不拿它當保護。保住使用者 APP 的做法，是不在這支手機上跑沒有用 `--use-application-binary` 指定 APK 的 `flutter drive`、`flutter test integration_test`（它沒有這個選項）與 `flutter install`。收尾時用不帶 `-P` 的 `flutter build apk --debug` 重建一次，讓 `build/` 裡回到這個專案平常的建置；這一步不會讓那三個指令變安全。

這次在改用這個流程之後，在同一支手機上跑了一次完整的測試，執行前後的保護由腳本做：執行之前備份使用者的資料、記下 `firstInstallTime`，執行之後確認使用者的 APP 還在、`firstInstallTime` 前後相同（腳本記下了 `lastUpdateTime` 而沒有比對，沒有記 `versionCode`）。腳本之外，執行之後另外把使用者 APP 的資料庫拉回開發機，對副本用 `sqlite3` 查書、套書、套書成員、標籤、作者對應與借閱，共 6545 列逐列跟執行之前相同，18 張表的筆數也相同；手機的 log 裡這段時間被解除安裝的只有測試版。執行之前的那一份，是事件之後從備份還原的資料：還原時放回手機的 13 個檔逐檔用雜湊跟備份比對過，資料庫內容也逐列比對過。

## 腳本裡改變手機上的套件或畫面的指令

整個流程寫成腳本時，會改變手機上的套件或畫面的 adb 指令有 `install`、`uninstall`、`am start`、`am force-stop`、`pm clear`，以及依座標的點按（`adb shell input tap`，測試要操作 APP 以外的畫面時才用，例如系統的檔案選擇器）。這幾種指令寫在同一個函式裡時，腳本改變手機狀態的入口只有那一個：有人在別處加一條 `flutter drive`、或對使用者的套件名稱下一條 `am force-stop`，審查的人在腳本裡搜尋 `adb` 與 `flutter`，確認函式以外只剩 `flutter build`、唯讀的 adb 指令（`dumpsys`、`pm path`、`pm list packages`、`logcat`、`pidof`、備份用的 `exec-out run-as … tar`）與 `adb reverse`，就找得到那一條；分散在腳本各處時，每一條 adb 指令都要逐條判斷它對準哪個套件。

這個函式要擋的是錯的套件名稱，所以判斷的依據不能取自要檢查的那個 APK：`-P` 沒套用時，`aapt2` 印出的名稱就是使用者 APP 的名稱，照收到的名稱放行，等於放行它唯一該擋的那一種。建議的寫法是函式自己持有使用者 APP 的套件名稱，只接受以「使用者 APP 的套件名稱 + `.e2e`」開頭、而且不等於使用者 APP 套件名稱的名稱（buildType 再加的 `.debug` 這類後綴照樣通過），其他名稱一律中止腳本；建置之後拿 `aapt2` 印出的名稱跟使用者 APP 比對的那一道檢查，也由這個函式做。這次的腳本比這個寫法簡單：守衛函式只收動作名（解除安裝、啟動、停止），套件名稱在腳本裡寫死成使用者 APP 的名稱加 `.e2e`；安裝寫在另一個函式，安裝之前用 `aapt2` 比對。

依座標點按之前，先確認前景是測試版：測試版閃退回到桌面之後，座標點按會落在使用者的 APP 或其他 APP 上。`adb shell dumpsys window | grep mCurrentFocus` 印出的值形如 `mCurrentFocus=Window{1a2b3c4 u0 com.example.books.e2e/com.example.books.MainActivity}`：大括號裡第一段是視窗的雜湊，第二段是使用者編號，`/` 前面是套件名稱、後面是 activity 的類別名。類別名帶著正式套件名稱的前綴，所以拿正式套件名稱做子字串比對時，兩個 APP 在前景都會命中；拿測試版名稱做子字串比對時，名稱以它開頭的其他套件（例如另一個 `.e2e.debug` 建置）也會通過。所以取出 `/` 前面那一段，跟測試版的套件名稱完整比對（例如 `sed -n 's/.*Window{[^ ]* [^ ]* \([^/]*\)\/.*/\1/p'`，先跳過雜湊與使用者編號兩段，再取到 `/` 之前）。這次的手機是單螢幕，只印一組；多螢幕的手機可能印出好幾組（沒有實測），這時比對不成立就中止，不點按。

## 判斷標準：另一個套件名稱在什麼條件下才隔離得了使用者的 APP

另一個套件名稱的測試版跟使用者的 APP 分開的，是私有資料目錄與安裝本身；這份隔離成立的條件，是每一個安裝、停止與解除安裝的指令都對準測試版的套件名稱。沒有用 `--use-application-binary` 指定 APK 時，`flutter drive` 在建置之前決定這個名稱，來源是 `build/` 裡上一次的 APK 或 manifest，跟這一次 `-P` 加上的後綴無關，所以結束時被解除安裝的可能是使用者的 APP；`flutter test integration_test` 用同一套方式決定名稱，而且不接受 `-P`；`flutter install` 不建置，依模式取 `build/` 裡的 APK，沒有這個檔時取 manifest 的名稱，先解除安裝那個名稱的 APP 再安裝；不帶 `-P` 的 `flutter run` 覆蓋安裝失敗時（簽章不同、手機上那一份的 versionCode 較高），不看原因就解除安裝使用者的 APP 再重裝。`flutter build` 只建置、不連手機，配上從 APK 讀出套件名稱的 adb 指令，每一步的對象才由這一次建出的檔決定。

發現 APP 不見時，讀手機 log 的人從 adb 收到的解除安裝指令與它的時間，比對執行的時間，分得出是哪一次執行、哪一個指令；這支 Samsung 手機另外記下套件被移除的事件，從 `Is replacing` 的值分得出是解除安裝還是覆蓋安裝。

流程對了之後，使用者的 APP 仍然只在每一步都照做時才安全。使用者裝的是 debug 版時，執行之前一定備份；裝的是商店版或 release 版時，備份做不到，被解除安裝的資料無法還原，這支手機只跑〈只用 `flutter build` 加 adb 指令的流程〉。執行之後比對 `firstInstallTime`、`lastUpdateTime` 與 `versionCode`，分得出解除安裝後重裝與覆蓋安裝；測試在 APP 裡寫入的資料不改變這三項，要逐列比對資料庫。`build/` 裡留下的 APK 決定的是下一次讀它的指令對準哪個套件，這一份是誰留下的，指令本身不檢查。所以在裝著使用者 APP 的手機上，沒有用 `--use-application-binary` 指定 APK 的 `flutter drive`、`flutter test integration_test`（它沒有這個選項）與 `flutter install`，都可能覆蓋或解除安裝使用者的 APP；不帶 `-P` 的 `flutter drive` 與 `flutter test integration_test` 不論 `build/` 裡留著哪一份都會動到它，`flutter install` 在 `build/` 裡對應模式的 APK 是正式套件名稱的建置、或不存在時解除安裝它。手機上那一份跟這次的建置簽章不同（商店版、設定了正式簽章的 release 版、別台開發機建的 debug 版）或 versionCode 較高時，不帶 `-P` 的 `flutter run` 覆蓋安裝失敗，接著也會解除安裝它。

腳本裡改變手機狀態的指令集中在一個函式、由函式持有使用者 APP 的套件名稱並拒絕它時，審查的人讀那個函式，再加一次對 `adb` 與 `flutter` 的搜尋，就確認得了腳本沒有對使用者的 APP 下指令；`aapt2` 讀出的名稱不能當函式的判斷依據，因為 `-P` 沒套用時它就是使用者 APP 的名稱。這些判斷依據的是 Flutter 3.41.3 的 flutter_tools；flutter 工具改版之後，套件名稱的來源可能改變，判斷之前先讀那一版的 `android/application_package.dart`、`drive/drive_service.dart`、`test/integration_test_device.dart`、`android/android_device.dart`、`resident_runner.dart`、`commands/install.dart`、`runner/flutter_command.dart` 與 `flutter_application_package.dart`。
