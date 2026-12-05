---
title: "Audio Mixer（音訊混音器）"
date: 2026-12-05
description: "播放函式庫同時播好幾個聲音、要知道它們在哪裡疊成一路輸出，或量測時擷取「混音器輸出」，要判斷這個位置量得到與量不到哪些時間誤差時"
weight: 3
tags: ["fundamentals", "media", "audio", "knowledge-cards"]
---

同時播放好幾個聲音的播放函式庫，交給輸出裝置的每一段聲音，都是音訊混音器（audio mixer）把所有正在播放的聲音（每一個叫一個 voice）相加成的一路輸出；混音器是函式庫裡做這件事的元件。輸出裝置每次要一個 [Audio Buffer（音訊緩衝區）](/fundamentals/media/knowledge-cards/audio-buffer/) 的資料時，混音器逐一取出每個 voice 在這段時間該播的取樣，套上音量與效果，加總成這個緩衝區的內容，交給作業系統。預約播放的起點、停止的時刻、淡入淡出，都是混音器在產出緩衝區時依 [Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/) 決定的。

## 跟其他概念的關係

混音器是播放函式庫控制得到的最後一層。它之後的作業系統音訊服務、驅動、DAC 與喇叭各自加上一段時間，合起來是 [Output Latency（輸出延遲）](/fundamentals/media/knowledge-cards/output-latency/)；那一段函式庫只能讀作業系統回報的值，改變不了。

錄音室與現場音控用的混音台（mixing console）是實體設備，把多路類比或數位訊號混成一路；這裡的混音器是程式裡的一個步驟，對象是記憶體裡的取樣。兩者做的都是加總，差在對象與位置。

## 可觀察訊號與例子

flutter_soloud 的 `startMixerOutputStream` 擷取的是 master mixer 的輸出，以引擎的取樣率與聲道數送出（不重新取樣），格式可以是 32 位元浮點數的 PCM。它在函式庫把資料交給 miniaudio 的 data callback、再由 miniaudio 交給 macOS Core Audio 之前取出，所以擷取到的資料反映混音器把每個聲音放在哪一個取樣。預約播放的起音逐取樣對在預約位置：拿這份資料量 64 拍（2026 年 12 月，macOS，flutter_soloud 4.1.7 與 5.5.0；量法在 [flutter_soloud 預約播放的起音誤差量測（macOS）：playScheduled 與 Timer 加 play() 的對照](/programming/flutter/hands-on/flutter-soloud-scheduled-playback-timing/)），每一拍都對在預約的取樣上；同一份資料看不出 Core Audio 之後加了多少延遲。

## 判斷條件與後果

- **量測點設在混音器輸出時**，量得到函式庫的排程精度（起點有沒有放在預約的取樣、有沒有被對齊到緩衝區邊界），量不到輸出延遲與它的變動；結論寫成「混音器輸出的起音在預約位置」，不寫成「聽到的聲音在預約時刻」。
- **要知道使用者實際聽到的時刻時**，混音器輸出的資料還沒經過輸出延遲，量不到這個時刻；量測點設在混音器之後（用麥克風或線路輸入錄下實際輸出，跟預約時刻比對）才包含喇叭那一段。量法的比較在 [量測音訊的起音誤差：量測點的位置、從輸出串流偵測起音、誤差的定義與執行次數](/fundamentals/media/04-measurement/onset-timing-measurement/)。
- **同時播放的聲音很多、出現斷音時**，混音器在一個緩衝區的時間內加總不完所有 voice；減少同時播放的數量，或加大緩衝區，讓每一次回呼有更多時間。
