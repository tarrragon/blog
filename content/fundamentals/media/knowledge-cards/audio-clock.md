---
title: "Audio Clock（音訊時鐘）"
date: 2026-12-05
description: "要讓聲音在指定時刻播出、讀播放函式庫的 engine time 或 currentTime，或排程迴圈卡住不前進時，要判斷這個時鐘怎麼前進、讀到的值有多新、什麼情形下它會停"
weight: 6
tags: ["fundamentals", "media", "audio", "knowledge-cards"]
---

音訊時鐘（audio clock）是以混音器已經產出的 frame 數計時的時鐘：[Audio Mixer（音訊混音器）](/fundamentals/media/knowledge-cards/audio-mixer/) 每產出一個 [Audio Buffer（音訊緩衝區）](/fundamentals/media/knowledge-cards/audio-buffer/)，時鐘就前進「緩衝區的 frame 數 ÷ 取樣率」那麼長的時間。播放函式庫通常把它當成預約播放的時間基準，對外提供讀取的 API（flutter_soloud 的 `getEngineTime`、Web Audio 的 `AudioContext.currentTime`）。它跟系統時鐘（牆上時間、計時器用的時鐘）是兩個時鐘，前進的依據不同。

## 跟其他概念的關係

音訊時鐘跟聲音資料是同一個來源：時鐘上的每一個時刻都對應輸出資料裡的一個 [Audio Frame（音訊幀）](/fundamentals/media/knowledge-cards/audio-frame/)，所以以它為基準的預約可以精確到單一 frame，這是 [Sample-Accurate Scheduling（取樣精確的預約播放）](/fundamentals/media/knowledge-cards/sample-accurate-scheduling/) 成立的前提。系統時鐘跟聲音資料沒有這層對應，計時器在系統時鐘的某個時刻觸發時，聲音資料處理到哪裡要另外換算，中間還隔著 [Scheduling Jitter（排程抖動）](/fundamentals/media/knowledge-cards/scheduling-jitter/)。

音訊時鐘量的是混音器產出資料的進度，不是喇叭發聲的時刻：混音器產出的資料還要經過 [Output Latency（輸出延遲）](/fundamentals/media/knowledge-cards/output-latency/) 才被聽到。以音訊時鐘預約的兩個聲音彼此的間隔是準的；聲音實際被聽到的時刻，要在音訊時鐘的時刻上加上輸出延遲。

## 可觀察訊號與例子

時鐘以緩衝區為單位前進時，讀到的值是階梯狀的。量測程式每 25 ms 讀一次 flutter_soloud 的 `getEngineTime`（緩衝區 2048 frame、44100 Hz；2026 年 12 月，macOS，4.1.7 與 5.5.0 相同；量法在 [flutter_soloud 預約播放的起音誤差量測（macOS）：playScheduled 與 Timer 加 play() 的對照](/programming/flutter/hands-on/flutter-soloud-scheduled-playback-timing/)），讀到的值固定每 46.44 ms 跳一格，等於 2048 frame ÷ 44100 Hz，也就是一個緩衝區的長度；兩次跳格之間讀到的都是同一個值，所以讀到的值最多比實際進度落後一個緩衝區。

時鐘只在裝置運轉、混音器持續產出資料時前進。flutter_soloud 5.x 預設在引擎閒置（沒有正在播放的聲音，也沒有還沒開始播的預約）約 500 ms 後自動停止輸出裝置（4.1.7 沒有這個行為），`getEngineTime` 跟著停止前進。初始化之後、第一個預約送出之前超過 500 ms 時，依賴這個時鐘的排程迴圈等不到下一拍進入預約視窗（[Lookahead Scheduling（提前預約排程）](/fundamentals/media/knowledge-cards/lookahead-scheduling/) 只預約落在「現在」到「現在加上提前量」之間的拍），一直沒有送出預約；2026 年 12 月升到 5.5.0 的量測實際卡在這裡。依文件推論，兩拍之間沒有任何預約超過 500 ms 時也會落進同一個空檔：兩拍之間沒有預約的時間約是拍長減提前量，提前量 100 ms 時就是 BPM 低於 100，這個情形沒有實測。初始化之後呼叫 `setAudioDeviceIdleTimeout(null)` 讓裝置保持運轉，時鐘恢復前進。

## 判斷條件與後果

- **時鐘以緩衝區為單位跳格時**，提前預約的時間要大於一格的長度，否則讀到落後的值時已經來不及預約下一拍；緩衝區越大，一格越長，需要的提前量也越大（推導在 [Lookahead Scheduling（提前預約排程）](/fundamentals/media/knowledge-cards/lookahead-scheduling/) 卡）。
- **函式庫有閒置停止裝置的設定時**，在要持續預約的期間（例如節拍器開著、兩拍之間沒有聲音）時鐘可能停住；停住的期間依賴時鐘前進的排程不會推進。要嘛讓裝置在這段期間保持運轉，要嘛在恢復時重新讀取時鐘、重算後續的預約時刻。
- **要把畫面對齊聲音時**，以音訊時鐘的時刻加上輸出延遲換算出聲音被聽到的時刻；只用音訊時鐘，畫面會比聲音早一個輸出延遲。畫面依的是系統時鐘，所以還要先取得兩個時鐘在同一刻的對應（Web Audio 的 `getOutputTimestamp` 同時回傳兩邊的時刻）；音訊時鐘以緩衝區為單位跳格時，直接拿讀到的值對應當下的系統時間，會多出最多一個緩衝區的誤差。
