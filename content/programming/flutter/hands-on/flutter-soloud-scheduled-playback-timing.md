---
title: "flutter_soloud 預約播放的起音誤差量測（macOS）：playScheduled 與 Timer 加 play() 的對照"
date: 2026-12-05
description: "要在 macOS 上量 flutter_soloud 預約播放的時間精度、拿它當其他平台量測的起點，或想知道 4.1.7 與 5.5.0 在 macOS 上量到什麼時讀：自動量測的 Flutter macOS App 與完整程式、建置與執行、輸出的讀法、兩個版本的結果、5.x 閒置停止裝置讓引擎時鐘停走的處置、5.5.0 原始碼裡依格式與載入模式的解碼路徑，以及沒有量的部分"
weight: 3
tags: ["flutter", "audio", "flutter_soloud", "latency", "hands-on"]
---

2026-12-05 在一台 Mac16,10（Apple M4）、macOS 15.3.1（24D70）上做的量測，輸出到系統預設的內建喇叭。量了兩輪，下文依函式庫版本叫它們「4.1.7 那一輪」（Flutter 3.41.3、Dart 3.11.1）與「5.5.0 那一輪」（Flutter 3.50.2、Dart 3.14.2，用 fvm 釘版），兩輪都是 macOS 的 release build、同一份量測程式。當時一個 Flutter 吉他練習 App 以節拍器為主要功能，拍點的精準度排在第一位；選音訊套件時要確認 flutter_soloud 的預約播放在這台機器上能不能把每一拍放在預約的位置，並跟「計時器到點才呼叫 `play`」的做法比較。

這篇是一次可以重做的量測：一個 Flutter macOS App 啟動後自動執行，以 flutter_soloud 的 `playScheduled` 預約 120 BPM 的 64 拍 click，同時用 `startMixerOutputStream` 擷取混音器的輸出，從擷取到的資料找出每一拍的起音，跟預約的時刻比對；無負載與 UI 負載兩種條件交錯各跑 5 次，另外用同一套量法、在無 UI 負載下跑 2 次「`Timer` 到點才呼叫 `play`」當對照組，最後寫出 JSON 並自行結束。接著是建置與執行的指令、輸出的讀法、兩個版本的結果、5.x 預設閒置停止裝置、引擎時鐘跟著停的處置，兩個版本在 API、初始化耗時與依賴解析上的差別，以及從 5.5.0 的原始碼讀出的解碼路徑（依格式與載入模式交給哪一個解碼器，這次的 click 走哪一條）；完整的 `lib/main.dart` 附在文末。量測點的位置、[Onset Detection（起音偵測）](/fundamentals/media/knowledge-cards/onset-detection/)與誤差公式為什麼這樣設計，寫在〔[量測音訊的起音誤差](/fundamentals/media/04-measurement/onset-timing-measurement/)〕；計時器加 `play` 為什麼有排程抖動與緩衝區邊界的量化兩種誤差、預約播放為什麼避得開，寫在〔[音訊播放的時間誤差](/fundamentals/media/03-playback-and-clock/playback-timing-errors-and-scheduled-playback/)〕。

## 量測需要的環境：Flutter SDK、flutter_soloud 版本與 Mac

- **一台 Mac 與 Flutter SDK**：`flutter doctor` 的 macOS 那一項是綠的（要有 Xcode）。這次量的是混音器輸出，不需要麥克風，也不需要外接音訊裝置。
- **flutter_soloud 的版本跟 Flutter 版本綁在一起**：5.x 在 Flutter 3.41.3 上解析不出來。5.3.0 以後依賴 `web` 1.1.2 以上，要求 Dart 3.13 以上；5.0.0 到 5.2.x 依賴 `native_toolchain_c`，要求 `meta` 1.19 以上，跟 Flutter 3.41.3 釘住的 `meta` 1.17.0 衝突。所以 4.1.7 那一輪在 Flutter 3.41.3 上用 4.1.7（`getEngineTime`、`playScheduled`、`startMixerOutputStream` 都是 4.1.0 加入的，4.1.7 已經有），5.5.0 那一輪把 Flutter 升到 3.50.2 才用 5.5.0。
- **建置 4.1.7 要有 CMake，5.5.0 不需要**：4.1.7 的原生程式碼用 CMake 建置，那台機器沒有安裝系統的 CMake，4.1.7 那一輪把 Android SDK 附帶的 cmake 3.22.1 加到 `PATH` 前面解決（`export PATH="<Android SDK 路徑>/cmake/3.22.1/bin:$PATH"`，`<Android SDK 路徑>` 換成自己的安裝位置；用 `brew install cmake` 裝系統的 CMake 也可以，這次沒有試）；5.5.0 改用 Dart 的 build hooks 經由 `native_toolchain_c` 編譯，`PATH` 裡沒有 cmake 也建置成功。
- **fvm（選用）**：fvm 是在每個專案釘住 Flutter 版本的工具（安裝方式見 fvm 的官方文件）。重做時在 `audio_latency/` 裡執行 `fvm use 3.50.2`，它在那個目錄寫一個 `.fvmrc`（內容 `{"flutter": "3.50.2"}`）；這一行指令這次沒有重跑驗證。5.5.0 那一輪用的是 fvm 4.3.2；4.1.7 那一輪沒有用 fvm，用的是全域安裝的 Flutter 3.41.3。不用 fvm 時，裝好對應版本的 Flutter、把下面指令的 `fvm flutter` 換成 `flutter` 即可。

## 建立量測用的 Flutter macOS 專案

```bash
flutter create --platforms=macos --project-name audio_latency_spike audio_latency
```

這一行指令這次沒有重跑驗證（專案是用 Flutter 3.41.3 建的）。`--platforms=macos` 只產生 macOS 的 runner（包住 Flutter App 的原生殼專案）。`--project-name` 是 Dart package 名，`audio_latency_spike` 與資料夾名 `audio_latency` 都是這次取的名稱，沒有比較其他值；package 名會變成 build 出來的 `.app` 檔名，下面執行的路徑要跟著改。

`pubspec.yaml` 的依賴：

```yaml
environment:
  sdk: ^3.11.1

dependencies:
  flutter:
    sdk: flutter
  cupertino_icons: ^1.0.8
  flutter_soloud: 5.5.0
  material_ui: ^1.12.0
```

`flutter_soloud` 寫死版本，量的結果才對得上一個確定的版本；4.1.7 那一輪寫的是 4.1.7。`material_ui` 是 pub.dev 上的公開套件：Flutter 3.47 起把 Material 元件移到這個套件（material_ui 1.12.0 要求 Flutter 3.47 以上），`package:flutter/material.dart` 在 Flutter 3.50.2 的 SDK 裡仍在、但標為 deprecated。升到 5.5.0 那一輪時把 `lib/main.dart` 的 `import 'package:flutter/material.dart'` 改成 `import 'package:material_ui/material_ui.dart'` 並加上這個依賴。用 Flutter 3.47 以前的版本時沒有這個套件，拿掉 `material_ui`、import 改回 `package:flutter/material.dart`（4.1.7 那一輪的 3.41.3 就是這樣）；在 3.50.2 下保留舊的 import 能不能編譯，這次沒有試。`environment.sdk` 5.5.0 那一輪沒有改，仍是 `flutter create` 產生的 `^3.11.1`。

量測程式把結果寫到 App 容器以外的路徑，所以要關掉 macOS 的 App Sandbox。`flutter create` 產生的 `macos/Runner/Release.entitlements` 與 `DebugProfile.entitlements` 都把 `com.apple.security.app-sandbox` 設為 `true`：App Sandbox 限制 App 只能讀寫自己的容器與使用者授權的位置，這是 Mac App Store 上架的必要條件（Apple 的〈App Sandbox〉文件）。這次兩個檔都改成 `false`：

```xml
<key>com.apple.security.app-sandbox</key>
<false/>
```

release build 只讀 `Release.entitlements`；`DebugProfile.entitlements` 一併改，是為了用 `flutter run` 除錯時也寫得出結果。`Release.entitlements` 只有這一個鍵；`DebugProfile.entitlements` 另外有 `com.apple.security.cs.allow-jit` 與 `com.apple.security.network.server`，那兩個是 `flutter create` 的預設值，沒有改。不關 Sandbox 的做法是把結果寫進 App 自己的容器（`~/Library/Containers/<bundle id>/Data/` 底下），這次沒有試。量測只用 `startMixerOutputStream` 擷取混音器輸出，不需要麥克風權限。

完整的 `lib/main.dart` 在文末〈附錄：完整的 `lib/main.dart`〉，整份取代 `flutter create` 產生的範例。範例附帶的 `test/widget_test.dart` 引用的 `MyApp` 取代之後就不存在了：留著不影響 `flutter build macos`，但 `flutter analyze` 會報 `MyApp` 不存在、`flutter test` 會失敗。這個測試跟量測無關，這次把它刪掉。

## 量測程式的結構

`main` 啟動 App 之後呼叫 `_runAll`，它依序跑 10 次量測（偶數次無負載、奇數次 UI 負載，交錯執行）與 2 次對照組，每一次是一個 `_runOnce`。每一次都重新初始化 flutter_soloud：

```dart
await so.init(sampleRate: _sampleRate, bufferSize: _bufferSize, channels: Channels.stereo);
so.setAudioDeviceIdleTimeout(null);
```

`init` 的三個參數都填了 flutter_soloud 5.5.0 的預設值：`sampleRate` 44100、`bufferSize` 2048、`channels` 立體聲；寫出來是為了讓量測的條件明確，沒有比較其他值。`bufferSize` 決定混音器一次產出多少 frame，也就決定 `getEngineTime` 讀到的引擎時間（flutter_soloud 對 [Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/) 的叫法）一次前進多少；文件寫較小的值延遲較低、但較容易 underrun（混音器來不及交出資料，聽到斷音）。`lowLatency` 沒有傳，用預設的 `true`；文件寫設成 `false` 時改用較保守的混音設定，輸出可以被螢幕錄影擷取，代價是輸出延遲較高。

`setAudioDeviceIdleTimeout` 是 5.0.0 加入的設定，控制引擎閒置（沒有正在播放的聲音）多久之後自動停止輸出裝置，預設 500 ms。文件寫的理由是執行中的裝置佔用作業系統的資源，只在使用者正在播放或預期馬上要播放時才讓它運轉。這次傳 `null`，讓裝置在閒置時一直運轉：預約播放以 `getEngineTime` 為時間基準，文件寫這個時鐘只在裝置混音時前進，裝置停了，排程迴圈讀到的時間就不動。升到 5.5.0 之後第一次執行量測時程式還沒有這一行，排程迴圈因此卡住（下面〈flutter_soloud 5.x 的閒置停止與引擎時鐘：症狀、原因與處置〉）。4.1.7 沒有這個 API，4.1.7 那一輪的程式沒有這一行。

擷取混音器輸出：

```dart
final capSub = so
    .startMixerOutputStream(bufferSizeBytes: 16 * 1024 * 1024, notificationThresholdBytes: 4096)
    .listen((chunk) {
  final f = chunk.buffer.asFloat32List(chunk.offsetInBytes, chunk.lengthInBytes ~/ 4);
  for (var i = 0; i < f.length; i += 2) {
    captured.add(f[i]);
  }
});
```

`startMixerOutputStream` 預設的格式是 32 位元浮點數的 PCM，以引擎的取樣率與聲道數送出；引擎是立體聲，資料是左右交錯排列，所以從索引 0 開始每隔 2 個取一個，得到左聲道。`bufferSizeBytes` 是函式庫內部暫存擷取資料的大小，預設 1 MB，這次加大到 16 MB，讓 33 秒的立體聲浮點資料（約 11.7 MB）不會在 Dart 端來不及讀時被丟掉；16 MB 約裝得下 45 秒，用 `BEATS` 把拍數調到 80 拍以上時要照比例加大（依資料量推算，沒有實跑）；`notificationThresholdBytes` 用預設的 4096。

排程迴圈每 25 ms 由 `Timer.periodic` 喚醒一次，讀 `getEngineTime`，把落在「現在」到「現在 + 100 ms」之間的拍用 `playScheduled(click, at)` 預約出去，並記錄每一次預約的餘裕（`at` 減去讀到的時間）與遲到的次數。對照組在同一個迴圈裡改成依 `Stopwatch` 判斷到點、直接呼叫 `so.play(click)`。

裝置事件用 `SoLoudController().soLoudFFI.stateChangedEvents` 記錄，這要 import `package:flutter_soloud/src/bindings/soloud_controller.dart`。這是 `src` 底下的內部路徑，不是公開 API，版本更新之後可能失效。5.x 的公開 API `audioDeviceStartFailures` 只回報裝置自動啟動失敗，不涵蓋啟動、停止、切換輸出這類狀態變化；程式兩個都聽了。

UI 負載由 `_LoadView` 產生：`AnimationController` 持續驅動動畫，每次畫面 build 裡做 8 ms 的同步運算，再由 `CustomPaint` 畫 1500 個方塊。這段運算佔住 UI 執行緒，排程用的 `Timer` 也在同一條執行緒上（見 [Flutter Thread Model（Flutter 的執行緒模型）](/programming/flutter/knowledge-cards/flutter-thread-model/)）。

## 建置與執行

```bash
cd audio_latency
fvm flutter build macos --release --dart-define=OUT=/tmp/lat.json
./build/macos/Build/Products/Release/audio_latency_spike.app/Contents/MacOS/audio_latency_spike
```

`flutter build` 與直接執行 `.app` 那兩行這次沒有重跑驗證。4.1.7 那一輪沒有用 fvm，那一行是 `flutter build`，而且 `PATH` 前面加了 cmake。`OUT` 是結果 JSON 的路徑，預設 `/tmp/audio_latency_result.json`；`/tmp/lat.json` 是這裡舉的例子，換成自己要的路徑。`RUNS`（每種負載的次數，預設 5）、`BEATS`（每次的拍數，預設 64）、`CONTROL_RUNS`（對照組次數，預設 2）也可以用 `--dart-define` 改，這次都用預設值。

在其他平台重做時，下面幾處要改，這些是依程式推論、沒有實跑：iOS 與 Android 的 App 不能寫 `/tmp`，`OUT` 要改成 App 自己可寫的目錄（`path_provider` 取得的文件目錄），結果檔要另外從裝置取回；進度紀錄也寫在 `OUT` 旁邊，路徑不可寫時連錯誤紀錄都拿不到。App Sandbox 那一步只適用 macOS。

用 release build 是為了排除 debug 模式的 JIT 與檢查對計時的影響；debug build 服務的是熱重載與除錯，那些機制會讓計時的結果多出跟播放無關的延遲（依機制推論）。`progress.log` 是以附加的方式寫入，重跑之前先刪掉舊的那一份，否則新舊兩次的紀錄會混在同一個檔裡；結果 JSON 會被整個覆寫。直接執行 `.app` 裡的執行檔，App 的視窗會出現，量測自動開始，全部跑完（這次約 7 分鐘）後寫出 JSON 並自行結束；執行期間不要操作那台機器，其他程式的負載會混進量測。

## 輸出的讀法

執行期間，`OUT` 旁邊的 `<OUT>.progress.log` 逐行記錄進度。5.5.0 那一輪的開頭幾行：

```text
2026-12-05T12:56:12.914493 start: {bpm: 120, beats: 64, runsPerLoad: 5, lookaheadMs: 100, tickMs: 25, sampleRate: 44100, bufferSize: 2048, lowLatency: true, os: Version 15.3.1 (Build 24D70), dart: 3.14.2 (stable) (Tue Dec 1 00:07:37 2026 -0800) on "macos_arm64"}
2026-12-05T12:56:15.108188 after init: outLat=0.0ms hwLat=4.898ms engineTime=0:00:00.000000
2026-12-05T12:56:17.111044 2s after init: engineTime=0:00:02.043356 outLat=0:00:00.000000 hwLat=0:00:00.004898
2026-12-05T12:56:48.701068 run 0 (none): p50=0.0 p95=0.0 max=0.0 GREEN
```

`after init` 那一行是 `getOutputLatency`（`outLat`）與 `getHardwareOutputLatency`（`hwLat`）的值。`2s after init` 的 `engineTime` 是 2.043356 秒，等於 44 個 46.44 ms，引擎時間一次前進一個緩衝區。`run N (none|ui)` 是每一次量測的 p50、p95、最大誤差（ms）與判定；判定是 GREEN 的條件是 p95 不超過 5 ms、而且偵測到的起音數等於預約數。最後是兩行 `control`（兩次對照組各一行）與一行 `done`。

結果 JSON 的 `runs` 是每一次量測的明細。一次 UI 負載的量測摘錄：

```json
{
 "load": "ui",
 "initMs": 15.307,
 "hwOutputLatencyMs": 4.898,
 "uiFrames": 3914,
 "onsetCount": 64,
 "scheduledCount": 64,
 "absErrP95Ms": 0.0,
 "errSamples": [0, 0, 0, 0, 0, 0, 0, 0, ...],
 "marginMinMs": 53.56,
 "lateSchedules": 0,
 "engineStepP50Ms": 46.44,
 "verdict": "GREEN"
}
```

`errSamples` 是每一拍（第 1 拍到第 63 拍）相對第 0 拍的誤差，以取樣數計（擷取時只取了左聲道，取樣數等於音訊幀數），全部是 0 才代表逐取樣對齊。`marginMinMs` 是這一次所有預約裡最小的餘裕，`lateSchedules` 是預約時刻早於讀到的引擎時間的次數；讀到的引擎時間最多落後實際進度一個緩衝區，所以「預約時刻還沒過、但它所在的緩衝區已經混完」這種遲到，`lateSchedules` 算不到，要看 `errSamples`。`engineStepP50Ms` 是讀到的引擎時間每次跳的量。`uiFrames` 是負載期間畫面 build 的次數，用來確認負載在量測期間有執行。對照組的 `errSamples` 開頭是 `478, 956, 1434, 1912, 342, 820, ...`：每一拍比前一拍多等 478 個取樣、累積超過 2048 就折回，這是緩衝區邊界的量化（推導在〔[音訊播放的時間誤差](/fundamentals/media/03-playback-and-clock/playback-timing-errors-and-scheduled-playback/)〕）。

## flutter_soloud 4.1.7 與 5.5.0 的量測結果

每一列是 5 次（對照組 2 次，無 UI 負載）、每次 64 拍：

| 版本  | 條件                  | 判定（GREEN／RED） | p50                 | p95           | 最大             | 相鄰拍間隔偏差的最大值 |
| ----- | --------------------- | ------------------ | ------------------- | ------------- | ---------------- | ---------------------- |
| 4.1.7 | 無負載                | 5／0               | 0 ms（5 次相同）    | 0 ms          | 0 ms（0 個取樣） | 0 ms                   |
| 4.1.7 | UI 負載               | 5／0               | 0 ms（5 次相同）    | 0 ms          | 0 ms（0 個取樣） | 0 ms                   |
| 4.1.7 | 對照：Timer 加 play() | 0／2               | 23.3／20.3 ms       | 46.6／44.9 ms | 54.3／49.7 ms    | 57.3 ms                |
| 5.5.0 | 無負載                | 5／0               | 0 ms                | 0 ms          | 0 ms             | 0 ms                   |
| 5.5.0 | UI 負載               | 5／0               | 0 ms                | 0 ms          | 0 ms             | 0 ms                   |
| 5.5.0 | 對照：Timer 加 play() | 0／2               | 20.3 ms（兩次相同） | 44.9 ms       | 49.7 ms          | 57.3 ms                |

兩個版本的預約播放都是 0 誤差：無負載與 UI 負載合計 10 次、630 個拍間誤差，全部是 0 個取樣。拍長 500 ms 是 22050 個取樣，不是緩衝區 2048 的整數倍，誤差仍然是 0，所以起點沒有被對齊到緩衝區邊界。對照組量到 p95 約 45 到 47 ms，接近一個緩衝區（46.44 ms），代表這套量法分得出有誤差與沒有誤差。

其他量到的值：

| 項目                         | 4.1.7                                 | 5.5.0                                          |
| ---------------------------- | ------------------------------------- | ---------------------------------------------- |
| `getEngineTime` 每次前進的量 | 46.44 ms（固定）                      | 46.44 ms（固定）                               |
| 預約的最小餘裕、遲到次數     | 53.56 ms、0 次（兩種負載相同）        | 53.56 ms、0 次                                 |
| `init` 耗時                  | 第 1 次 123.0 ms，其後 6.4 到 15.3 ms | 第 1 次 189.7 ms，其後 13.3 到 19.1 ms         |
| `getHardwareOutputLatency`   | 沒有這個 API（5.3.0 加入）            | 4.898 ms（初始化後立刻讀與 500 ms 後讀都相同） |
| `getOutputLatency`           | —                                     | 0 ms（沒有啟用 render-ahead）                  |
| 第 0 拍的絕對對位（參考值）  | 0.023 ms（1 個取樣），10 次相同       | 同左                                           |
| 裝置事件                     | 0 筆                                  | 0 筆，`audioDeviceStartFailures` 也是 0 筆     |

預約的最小餘裕 53.56 ms 是提前量 100 ms 減去一個緩衝區 46.44 ms 的下限：第 0 拍的時刻取自讀到的引擎時間、落在格點上，剛好碰到它，其他拍的餘裕在 53.56 到 100 ms 之間（`marginP50Ms` 是 78.141），兩種負載相同。UI 負載每次 build 佔 8 ms，沒有讓任何一拍遲到（`lateSchedules` 是 0，`errSamples` 也全是 0）。這個餘裕不等於能容忍的停頓：讀到的引擎時間最多落後一個緩衝區，計時器最多晚 25 ms 才醒，從提前量扣掉這兩段，剩下約 100 − 25 − 46.44 ≈ 28.6 ms 可以分給停頓（相加得到的估算值，不是量到的上限）；停頓多長才真的遲到，還取決於停頓的相位與引擎時間所在的緩衝區是否已經混完（估算在〔[音訊播放的時間誤差](/fundamentals/media/03-playback-and-clock/playback-timing-errors-and-scheduled-playback/)〕），這次沒有量。第 0 拍的絕對對位是用「開始擷取之後讀到的引擎時間」近似擷取起點算的，只當參考。`getOutputLatency` 依文件回傳函式庫自己的 render-ahead 環狀緩衝區（ring buffer）深度加一個裝置 period；沒有啟用 render-ahead 時回傳 0，這個 0 代表那一段不存在，輸出延遲的其他段仍然在。

## flutter_soloud 5.x 的閒置停止與引擎時鐘：症狀、原因與處置

升到 5.5.0 之後第一次執行量測時，量測程式還沒有 `setAudioDeviceIdleTimeout(null)` 那一行，排程迴圈卡在第一次量測裡：`getEngineTime` 停止前進，迴圈等不到下一拍進入預約視窗，所以一直沒有送出預約。原因是 5.x 預設在引擎閒置 500 ms 之後自動停止輸出裝置，而引擎時間只在裝置混音時前進；`setAudioDeviceIdleTimeout` 的文件另外寫明這也適用於剛 `init` 完的引擎（剛初始化的引擎視為剛進入閒置）。量測程式在初始化之後先等 500 ms 讓系統穩定，這段時間沒有任何聲音在播、也還沒有預約，裝置就停了。4.1.7 沒有這個行為。

在 `init` 之後加上 `so.setAudioDeviceIdleTimeout(null)`，讓裝置在閒置時持續運轉、輸出靜音，量測恢復正常，上面 5.5.0 那一輪的結果都是加了這一行之後量的。`getEngineTime` 的文件寫，還沒開始播的 `playScheduled` 預約會讓裝置保持運轉；所以預約一直接續著的節拍器不會停，落進這個空檔的是兩種情形：按下開始之前（初始化之後還沒有任何預約），以及兩拍之間沒有任何預約超過 500 ms 的時候（拍長減去提前量大於 500 ms 時：提前 100 ms 的話，120 BPM 每拍之間沒有預約的空檔約 400 ms，BPM 低於 100 時就超過 500 ms）。處置是在要持續預約的期間讓裝置保持運轉，代價是裝置在這段期間一直佔用作業系統的音訊資源。

## flutter_soloud 5.5.0 的解碼路徑：原始碼裡依格式與載入模式的分流

flutter_soloud 5.5.0 的原生端依載入模式與檔案開頭的位元組選解碼器，這次量的 click 走哪一條解碼路徑、哪幾條沒有量到，由這個分流決定（下面是讀原始碼整理的，不是量測）；分流的意義與整理成的表在〔[音訊檔案格式的組成與解碼路徑](/fundamentals/media/02-codec-and-container/codec-container-and-decode-path/)〕。下面的路徑以 flutter_soloud 5.5.0 套件的根目錄起算，`flutter pub get` 之後在 pub cache 的 `hosted/pub.dev/flutter_soloud-5.5.0/`（macOS 預設是 `~/.pub-cache/`）。`loadFile`、`loadAsset`、`loadMem`、`loadUrl` 都有 `mode` 參數，預設 `LoadMode.memory`。分流寫在 `src/player.cpp` 的 `Player::decodeFile`（從檔案載入）與 `Player::decodeMem`（從記憶體載入）；`loadAsset` 與 `loadUrl` 在 iOS、Android、桌面平台上先把資料寫成暫存檔，再呼叫 `loadFile`，走的是 `decodeFile`。兩個函式都先依載入模式選類別、再由類別依檔案開頭選解碼器，類別載入失敗之後的退路兩者不同。原生端的判斷順序如下：

1. **依載入模式選 SoLoud 的類別**：`LoadMode.memory` 建 `SoLoud::Wav`，載入時整段解成 PCM；`LoadMode.disk` 建 `SoLoud::WavStream`，播放時一段一段解。
2. **類別依檔案開頭的四個位元組選解碼器**：`Wav` 與 `WavStream` 都依開頭分流（`Wav::testAndLoadFile`、`WavStream::parse`）：`OggS` 交給 `loadogg`，`RIFF` 交給 dr_wav，`fLaC` 交給 dr_flac，其餘的試 dr_mp3。`loadogg` 用的是 `MBOggDecoder`（`src/soloud/src/audiosource/wav/mb_ogg.cpp`），它判斷 Ogg 裡是哪一種編碼格式，Vorbis 經 libvorbis 的 vorbisfile API、Opus 經 libopus、FLAC 經 libFLAC 解碼。`MBOggDecoder` 以 48000 Hz 解 Opus，解碼時跳過 `OpusHead` 的 pre-skip 指定的取樣數。開頭是 `OggS`、`RIFF`、`fLaC` 時，類別的結果就是那個解碼器的結果，失敗了在類別裡也不再試 dr_mp3 與作業系統的解碼器（類別回報失敗之後，還有下一項的退路）；開頭不是這三種、dr_mp3 也失敗時，`Wav` 交給作業系統的解碼器（`NativeAudioDecoder`，M4A、MP4、AAC、AC-3、ALAC 這類）；從檔案載入的 M4A 與 MP4，`Wav::load` 讀到檔頭就直接交過去。`WavStream` 沒有作業系統解碼器這一條。
3. **類別載入失敗之後的兩條退路**：檔案開頭是 `OggS`、而 `isOggXiphBytes` 判定是 Ogg Opus 或 Ogg 封裝的 FLAC 時，交給 `decodeOggXiphBufferStream`，由 flutter_soloud 自己包裝的解碼器（底層同樣是 libopus 與 libFLAC）整段解成 `BufferStream`；`MBOggDecoder` 只接受一到兩個聲道的 Opus，多聲道的 Opus 會走到這一條。`LoadMode.disk` 載入作業系統格式的資料時，`WavStream` 一定失敗：`decodeFile` 在 Apple 平台與 Android 上把 M4A 與 MP4 改交 `NativeStream` 串流解碼（平台由 `src/native_stream/native_stream_decoder.h` 的編譯期巨集 `NATIVE_STREAM_SUPPORTED` 決定，在 Apple 平台與 Android 上定義為 1），其餘的格式與平台改用 `Wav` 整段解碼；`decodeMem` 沒有 `NativeStream` 這一支，一律改用 `Wav` 整段解碼。

flutter_soloud 解 Ogg 裡的 Vorbis、Opus 與 FLAC，用的是建置時連結的 Xiph.Org 函式庫，`decodeOggXiphBufferStream` 那條退路也用同一組函式庫。build hook（`hook/build.dart`）預設連結預先建置的版本：先找專案的 `.dart_tool/flutter_soloud/xiph/prebuild/`，沒有時從 flutter_soloud 的 GitHub release 下載；在 App 的 `pubspec.yaml` 的 `hooks.user_defines.flutter_soloud` 底下把 `no_xiph_libs` 設為 `true` 時，建置時定義 `NO_XIPH_LIBS`，`loadogg` 與那條退路都直接回傳失敗，Ogg 檔載入不了。這次的建置沒有改這個設定。

這次的 click 由程式產生成 44.1 kHz 的 WAV 位元組，以 `loadMem` 載入、沒有傳 `mode`，所以走的是 `Wav` 加 dr_wav，取樣率跟引擎相同、不經重新取樣。4.1.7 那一輪的 `loadMem` 同樣建 `Wav`，`Wav` 讀到 `RIFF` 同樣交給 dr_wav，click 走的是同一條路徑；4.1.7 解 Ogg 同樣用 `MBOggDecoder`，兩個版本其餘的分流沒有逐行比對。

## 這次沒有量的部分

- **混音器之後的延遲**：量測點是混音器輸出，作業系統、[DAC（數位類比轉換器）](/til/audio/knowledge-cards/dac/) 與喇叭加上的時間沒有量；`getHardwareOutputLatency` 的 4.898 ms 是作業系統回報的值，沒有用錄音驗證。
- **按下播放到第一聲的時間**、**更重的 UI 停頓與垃圾回收下的遲到率**、**較小的 `bufferSize`（例如 512）下的斷音**、**藍牙輸出**。
- **其他平台**：iOS、Android、Windows 沒有量。
- **其他解碼路徑**：click 走的是 `Wav` 加 dr_wav（〈flutter_soloud 5.5.0 的解碼路徑：原始碼裡依格式與載入模式的分流〉）。WAV 以外的格式（dr_flac 解的原生 FLAC、dr_mp3 解的 MP3、`MBOggDecoder` 解的 Ogg）、Ogg Opus 從 48 kHz 重新取樣到引擎的 44.1 kHz、`LoadMode.disk` 的 `WavStream`、`decodeOggXiphBufferStream` 與作業系統的解碼器，預約播放的精度都沒有量過。

## 附錄：完整的 `lib/main.dart`

5.5.0 那一輪的版本（原檔行尾的專案 lint 標記已去掉，程式本身相同）。4.1.7 那一輪的版本 import 的是 `package:flutter/material.dart`，沒有 `setAudioDeviceIdleTimeout`、`audioDeviceStartFailures` 與兩個延遲 API 的那幾行。

```dart
// Spike（0.0.1-W2-001.1）：量測 flutter_soloud playScheduled 在 macOS 的排程精度。
// 自動執行、寫檔、自行結束；不錄喇叭、不請求麥克風。
// 本檔為一次性量測器材，非產品碼：數字與字串皆為量測參數與日誌。
//
// 量測層：以 startMixerOutputStream 擷取「送進音訊裝置回呼的混音緩衝」（miniaudio
// data callback 的 pOutput，CoreAudio HAL 之前的最後一個軟體點），在擷取 PCM 中偵測
// click 起點樣本，與預約的引擎時刻比對。實際喇叭輸出未量。
import 'dart:async';
import 'dart:convert';
import 'dart:developer' as developer;
import 'dart:io';
import 'dart:math' as math;
import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';
import 'package:flutter_soloud/flutter_soloud.dart';
// ignore: implementation_imports
import 'package:flutter_soloud/src/bindings/soloud_controller.dart';

const _tag = 'audio_latency_spike';
const _outPath = String.fromEnvironment('OUT', defaultValue: '/tmp/audio_latency_result.json');
const _runsPerLoad = int.fromEnvironment('RUNS', defaultValue: 5);
const _beats = int.fromEnvironment('BEATS', defaultValue: 64);
const _bpm = 120;
const _controlRuns = int.fromEnvironment('CONTROL_RUNS', defaultValue: 2);
const _lookahead = Duration(milliseconds: 100);
const _tick = Duration(milliseconds: 25);
const _sampleRate = 44100;
const _bufferSize = 2048;
const _onsetThreshold = 0.05;
const _gapMs = 150;
const _uiBusyMicros = 8000;
const _p95GreenMs = 5.0;
const _settle = Duration(milliseconds: 500);
const _tail = Duration(milliseconds: 300);
const _errLevel = 1000;
const _warnLevel = 900;

final ValueNotifier<bool> uiLoadOn = ValueNotifier(false);
int framesDuringLoad = 0;

void _log(String msg, {int level = 800}) {
  developer.log(msg, name: _tag, level: level);
  File('$_outPath.progress.log').writeAsStringSync('${DateTime.now().toIso8601String()} $msg\n', mode: FileMode.append);
}

void main() {
  runZonedGuarded(() {
    WidgetsFlutterBinding.ensureInitialized();
    FlutterError.onError = (d) => _log('FlutterError: ${d.exceptionAsString()}', level: _errLevel);
    WidgetsBinding.instance.platformDispatcher.onError = (e, s) {
      _log('PlatformError: $e\n$s', level: _errLevel);
      return true;
    };
    runApp(const SpikeApp());
    unawaited(_runAll());
  }, (e, s) => _log('ZoneError: $e\n$s', level: _errLevel));
}

Uint8List _clickWav() {
  // 5ms、2kHz、首樣本即滿振幅（cos 起相），起點可在樣本層級精確偵測。
  const n = _sampleRate * 5 ~/ 1000;
  final pcm = ByteData(n * 2);
  for (var i = 0; i < n; i++) {
    final env = 1.0 - i / n;
    final v = 0.8 * env * math.cos(2 * math.pi * 2000 * i / _sampleRate);
    pcm.setInt16(i * 2, (v * 32767).round(), Endian.little);
  }
  final h = ByteData(44);
  void s(int o, String t) => t.codeUnits.asMap().forEach((i, c) => h.setUint8(o + i, c));
  s(0, 'RIFF');
  h.setUint32(4, 36 + n * 2, Endian.little);
  s(8, 'WAVE');
  s(12, 'fmt ');
  h.setUint32(16, 16, Endian.little);
  h.setUint16(20, 1, Endian.little);
  h.setUint16(22, 1, Endian.little);
  h.setUint32(24, _sampleRate, Endian.little);
  h.setUint32(28, _sampleRate * 2, Endian.little);
  h.setUint16(32, 2, Endian.little);
  h.setUint16(34, 16, Endian.little);
  s(36, 'data');
  h.setUint32(40, n * 2, Endian.little);
  return Uint8List.fromList([...h.buffer.asUint8List(), ...pcm.buffer.asUint8List()]);
}

double _pct(List<double> xs, double p) {
  if (xs.isEmpty) return double.nan;
  final s = [...xs]..sort();
  return s[((s.length - 1) * p).round()];
}

// JSON 不接受 NaN／Infinity：轉為 null（例：空清單的百分位）。
Object? _sanitize(Object? v) {
  if (v is double && !v.isFinite) return null;
  if (v is Map) return v.map((k, x) => MapEntry('$k', _sanitize(x)));
  if (v is List) return v.map(_sanitize).toList();
  return v;
}

double? _max(List<double> xs) => xs.isEmpty ? null : xs.reduce(math.max);

double _ms(Duration d) => d.inMicroseconds / 1000;

Future<void> _runAll() async {
  final results = <String, dynamic>{
    'config': {
      'bpm': _bpm,
      'beats': _beats,
      'runsPerLoad': _runsPerLoad,
      'lookaheadMs': _lookahead.inMilliseconds,
      'tickMs': _tick.inMilliseconds,
      'sampleRate': _sampleRate,
      'bufferSize': _bufferSize,
      'lowLatency': true,
      'os': Platform.operatingSystemVersion,
      'dart': Platform.version,
    },
    'runs': <Map<String, dynamic>>[],
  };
  final stateEvents = <String>[];
  _log('start: ${results['config']}');
  try {
    await Future<void>.delayed(_settle * 4);
    for (var r = 0; r < _runsPerLoad * 2; r++) {
      final load = r.isEven ? 'none' : 'ui';
      final run = await _runOnce(r, load, stateEvents);
      (results['runs'] as List).add(run);
      _log('run $r ($load): p50=${run['absErrP50Ms']} p95=${run['absErrP95Ms']} max=${run['absErrMaxMs']} ${run['verdict']}');
    }
    for (var c = 0; c < _controlRuns; c++) {
      final run = await _runOnce(_runsPerLoad * 2 + c, 'control_timer_play', stateEvents);
      (results['runs'] as List).add(run);
      _log('control $c: p50=${run['absErrP50Ms']} p95=${run['absErrP95Ms']} max=${run['absErrMaxMs']} ${run['verdict']}');
    }
  } catch (e, s) {
    results['fatal'] = '$e\n$s';
    _log('fatal: $e\n$s', level: _errLevel);
  }
  results['stateEvents'] = stateEvents;
  try {
    final encoder = JsonEncoder.withIndent('  ', (o) => o is double ? o.toString() : '$o');
    File(_outPath).writeAsStringSync(encoder.convert(_sanitize(results)));
    _log('done, wrote $_outPath');
  } catch (e, s) {
    _log('write failed: $e\n$s', level: _errLevel);
  }
  await Future<void>.delayed(_tail);
  exit(0);
}

Future<Map<String, dynamic>> _runOnce(int index, String load, List<String> stateEvents) async {
  final so = SoLoud.instance;
  final run = <String, dynamic>{'index': index, 'load': load};

  final initSw = Stopwatch()..start();
  try {
    await so.init(sampleRate: _sampleRate, bufferSize: _bufferSize, channels: Channels.stereo);
  } catch (e) {
    _log('init failed: $e', level: _warnLevel);
    run['initError'] = '$e';
    return run;
  }
  run['initMs'] = _ms(initSw.elapsed);
  // 5.x 預設空閒 500ms 後自動停裝置（引擎時鐘停走）；排程前須保持裝置運轉。
  so.setAudioDeviceIdleTimeout(null);
  so.audioDeviceStartFailures.listen((f) => _log('audioDeviceStartFailure: $f', level: _warnLevel));
  // 5.5.0 重測：補量兩個延遲 API（init 後立即讀取，並於 settle 後再讀一次）。
  run['outputLatencyMs'] = _ms(so.getOutputLatency());
  run['hwOutputLatencyMs'] = _ms(so.getHardwareOutputLatency());
  _log('after init: outLat=${run['outputLatencyMs']}ms hwLat=${run['hwOutputLatencyMs']}ms engineTime=${so.getEngineTime()}');
  Future<void>.delayed(const Duration(seconds: 2)).then((_) => _log('2s after init: engineTime=${so.getEngineTime()} outLat=${so.getOutputLatency()} hwLat=${so.getHardwareOutputLatency()}'));
  Future<void>.delayed(_settle).then((_) {
    run['outputLatencyAfterSettleMs'] = _ms(so.getOutputLatency());
    run['hwOutputLatencyAfterSettleMs'] = _ms(so.getHardwareOutputLatency());
  });
  // 以 stateChangedEvents 記錄裝置事件。
  final stateSub = SoLoudController().soLoudFFI.stateChangedEvents.listen((e) {
    stateEvents.add('run$index ${DateTime.now().toIso8601String()} $e');
    _log('device state: $e');
  });

  final click = await so.loadMem('click.wav', _clickWav());

  // 擷取混音輸出（F32LE、引擎聲道數），只取第 0 聲道。
  final captured = <double>[];
  final capSub = so
      .startMixerOutputStream(bufferSizeBytes: 16 * 1024 * 1024, notificationThresholdBytes: 4096)
      .listen((chunk) {
    final f = chunk.buffer.asFloat32List(chunk.offsetInBytes, chunk.lengthInBytes ~/ 4);
    for (var i = 0; i < f.length; i += 2) {
      captured.add(f[i]);
    }
  });
  final capStartEngine = so.getEngineTime();

  uiLoadOn.value = load == 'ui';
  final control = load == 'control_timer_play';
  framesDuringLoad = 0;
  await Future<void>.delayed(_settle);

  final clockSw = Stopwatch()..start();
  final engineSteps = <double>[];
  var lastEngine = so.getEngineTime();
  final beatLen = Duration(microseconds: 60000000 ~/ _bpm);
  final t0 = so.getEngineTime() + _lookahead;
  final scheduled = <Duration>[];
  final margins = <double>[];
  var late = 0;
  var next = 0;
  final done = Completer<void>();
  Timer.periodic(_tick, (t) {
    final now = so.getEngineTime();
    if (now != lastEngine) {
      engineSteps.add(_ms(now - lastEngine));
      lastEngine = now;
    }
    if (control) {
      // 正向對照：Dart Timer 到點才呼叫 play()（舊做法），預期出現非 0 誤差，驗證量測有鑑別力。
      while (next < _beats && clockSw.elapsed >= beatLen * next + _lookahead) {
        so.play(click);
        scheduled.add(t0 + beatLen * next);
        next++;
      }
    }
    while (!control && next < _beats && t0 + beatLen * next < now + _lookahead) {
      final at = t0 + beatLen * next;
      final margin = _ms(at - now);
      margins.add(margin);
      if (margin < 0) late++;
      so.playScheduled(click, at);
      scheduled.add(at);
      next++;
    }
    if (next >= _beats && now > t0 + beatLen * _beats + _tail) {
      t.cancel();
      done.complete();
    }
  });
  await done.future;
  final wallMs = _ms(clockSw.elapsed);
  final engineEnd = so.getEngineTime();
  uiLoadOn.value = false;
  run['uiFrames'] = framesDuringLoad;

  await Future<void>.delayed(_tail);
  so.stopMixerOutputStream();
  await capSub.cancel();
  await stateSub.cancel();

  // 起點偵測：前 _gapMs 靜音後第一個 |x| > 門檻的樣本。
  final onsets = <int>[];
  var lastLoud = -_sampleRate;
  for (var i = 0; i < captured.length; i++) {
    if (captured[i].abs() > _onsetThreshold) {
      if (i - lastLoud > _sampleRate * _gapMs ~/ 1000) onsets.add(i);
      lastLoud = i;
    }
  }
  run['capturedFrames'] = captured.length;
  run['capturedMs'] = captured.length * 1000 / _sampleRate;
  run['engineSpanMsDuringCapture'] = _ms(engineEnd - capStartEngine);
  run['onsetCount'] = onsets.length;
  run['scheduledCount'] = scheduled.length;
  run['wallMsSchedulingLoop'] = wallMs;
  run['engineMsSchedulingLoop'] = _ms(engineEnd - (t0 - _lookahead));

  final errs = <double>[];
  final intervals = <double>[];
  if (onsets.length == scheduled.length && onsets.isNotEmpty) {
    for (var i = 1; i < onsets.length; i++) {
      final obs = (onsets[i] - onsets[0]) * 1000 / _sampleRate;
      final exp = _ms(scheduled[i] - scheduled[0]);
      errs.add((obs - exp).abs());
      intervals.add(((onsets[i] - onsets[i - 1]) * 1000 / _sampleRate - _ms(beatLen)).abs());
    }
    // 絕對對位僅供參考：擷取起點的引擎時刻未知，只知道讀到 capStartEngine 時擷取已開始。
    run['firstOnsetMinusSchedFromCapReadMs'] = onsets[0] * 1000 / _sampleRate - _ms(scheduled[0] - capStartEngine);
  } else {
    run['mismatch'] = 'onsets ${onsets.length} != scheduled ${scheduled.length}';
  }
  final p95 = _pct(errs, 0.95);
  run['absErrP50Ms'] = _pct(errs, 0.5);
  run['absErrP95Ms'] = p95;
  run['absErrMaxMs'] = _max(errs);
  run['intervalDevP95Ms'] = _pct(intervals, 0.95);
  run['intervalDevMaxMs'] = _max(intervals);
  run['errSamples'] = errs.map((e) => (e * _sampleRate / 1000).round()).toList();
  run['marginMinMs'] = margins.isEmpty ? null : margins.reduce(math.min);
  run['marginP50Ms'] = _pct(margins, 0.5);
  run['lateSchedules'] = late;
  run['engineStepP50Ms'] = _pct(engineSteps, 0.5);
  run['engineStepMaxMs'] = _max(engineSteps);
  run['verdict'] = errs.isNotEmpty && p95 <= _p95GreenMs && onsets.length == scheduled.length ? 'GREEN' : 'RED';

  so.disposeSource(click);
  so.deinit();
  await Future<void>.delayed(_tail);
  return run;
}

class SpikeApp extends StatelessWidget {
  const SpikeApp({super.key});

  @override
  Widget build(BuildContext context) => MaterialApp(
        home: Scaffold(
          body: ValueListenableBuilder<bool>(
            valueListenable: uiLoadOn,
            builder: (_, on, __) => on ? const _LoadView() : const Center(child: Text('audio latency spike: idle')),
          ),
        ),
      );
}

class _LoadView extends StatefulWidget {
  const _LoadView();

  @override
  State<_LoadView> createState() => _LoadViewState();
}

class _LoadViewState extends State<_LoadView> with SingleTickerProviderStateMixin {
  late final AnimationController _c = AnimationController(vsync: this, duration: const Duration(seconds: 1))..repeat();

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AnimatedBuilder(
        animation: _c,
        builder: (_, __) {
          // 每幀同步運算約 _uiBusyMicros，模擬重 UI 負載（佔用 UI isolate，即排程 Timer 所在 isolate）。
          framesDuringLoad++;
          final sw = Stopwatch()..start();
          var acc = 0.0;
          while (sw.elapsedMicroseconds < _uiBusyMicros) {
            acc += math.sin(acc + 1);
          }
          return CustomPaint(painter: _Painter(_c.value, acc), size: Size.infinite);
        },
      );
}

class _Painter extends CustomPainter {
  _Painter(this.t, this.seed);
  final double t;
  final double seed;

  @override
  void paint(Canvas canvas, Size size) {
    final p = Paint();
    for (var i = 0; i < 1500; i++) {
      p.color = Color.fromARGB(255, (i * 7) % 255, (i * 13 + (t * 255).toInt()) % 255, 120);
      final x = (i * 37 + t * size.width) % size.width;
      final y = (i * 53) % size.height;
      canvas.drawRect(Rect.fromLTWH(x, y, 6, 6), p);
    }
  }

  @override
  bool shouldRepaint(_Painter old) => true;
}
```
