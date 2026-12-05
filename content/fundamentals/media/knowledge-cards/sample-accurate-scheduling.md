---
title: "Sample-Accurate Scheduling（取樣精確的預約播放）"
date: 2026-12-05
description: "節拍器、節奏遊戲或伴奏要讓每個聲音落在準確的時刻，要判斷一個播放 API 是到點才播、還是可以預約一個時刻，以及預約的起點會不會被對齊到緩衝區邊界時"
weight: 7
tags: ["fundamentals", "media", "audio", "knowledge-cards"]
---

取樣精確的預約播放（sample-accurate scheduling）是程式事先指定一個 [Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/) 上的時刻，由 [Audio Mixer（音訊混音器）](/fundamentals/media/knowledge-cards/audio-mixer/) 在產出包含那個時刻的緩衝區時，算出它落在緩衝區裡的第幾個 [Audio Frame（音訊幀）](/fundamentals/media/knowledge-cards/audio-frame/)，從那一個 frame 開始寫入聲音。聲音的起點由混音器依音訊時鐘決定，程式只要在混音器處理到那個緩衝區之前把請求送到。

## 跟其他概念的關係

取樣精確的預約播放跟「到點才播放」是兩種觸發方式。到點才播放的誤差有兩層：計時器觸發時的 [Scheduling Jitter（排程抖動）](/fundamentals/media/knowledge-cards/scheduling-jitter/)，以及請求要等到下一個 [Audio Buffer（音訊緩衝區）](/fundamentals/media/knowledge-cards/audio-buffer/) 邊界才生效的量化。預約播放把起點交給混音器，兩層誤差都不進到聲音的起點。

它解決的是聲音之間的相對時間；聲音被聽到的絕對時刻還要加上 [Output Latency（輸出延遲）](/fundamentals/media/knowledge-cards/output-latency/)。請求本身要提前多久送，是 [Lookahead Scheduling（提前預約排程）](/fundamentals/media/knowledge-cards/lookahead-scheduling/) 的範圍。

## 可觀察訊號與例子

Web Audio API 的 `AudioBufferSourceNode.start(when)` 以 `AudioContext.currentTime` 為基準預約；flutter_soloud 4.1.0 起提供 `playScheduled(sound, atTime)`，文件寫它以 engine time 為基準、「with sample accuracy」，同一版加入的 `stopScheduled` 文件寫明停止的時刻不被量化到輸出緩衝區的邊界。

`playScheduled` 的取樣精確在 2026 年 12 月的 macOS 上量過：flutter_soloud 4.1.7 與 5.5.0 各自預約 120 BPM 的 64 拍（click 是以 memory 模式載入的 44.1 kHz WAV），從混音器輸出量每一拍的起音（量法與完整結果在 [flutter_soloud 預約播放的起音誤差量測（macOS）：playScheduled 與 Timer 加 play() 的對照](/programming/flutter/hands-on/flutter-soloud-scheduled-playback-timing/)）。每個版本無負載與 UI 負載各跑 5 次，共 630 個拍間誤差都是 0 個取樣。拍長 500 ms（22050 frame）不是緩衝區 2048 frame 的整數倍，誤差仍然是 0，代表起點沒有被對齊到緩衝區邊界。同一套量法量「計時器到點呼叫 `play`」，p95 約 45 到 47 ms。

## 判斷條件與後果

- **函式庫提供以音訊時鐘為基準、文件寫明取樣精確的預約 API 時**，節奏的精度不再受計時器與緩衝區大小限制；剩下的條件是請求要在期限前送達，以及音訊時鐘要持續前進。量到的精度只適用於量過的解碼路徑與平台；解碼器在開頭多留的取樣會讓每一拍一起晚出現，拍間誤差量不到這種平移（解碼路徑的分別在 [音訊檔案格式的組成與解碼路徑](/fundamentals/media/02-codec-and-container/codec-container-and-decode-path/)）。
- **函式庫只有到點才播放的 API、也不開放輸出回呼時**，每一拍的誤差落在 0 到 1 個緩衝區之間（緩衝區邊界的量化），再加上計時器的抖動；縮小緩衝區能降低量化誤差，抖動仍然存在。
- **函式庫開放輸出回呼時**（Android 的 AAudio／Oboe、Core Audio 的 render callback、Web Audio 的 AudioWorklet），程式可以自己在回呼裡把每一拍寫在緩衝區內正確的 frame 上，效果等同取樣精確的預約；代價是回呼跑在即時執行緒上，回呼裡不能配置記憶體、等鎖或觸發垃圾回收。
- **預約的時刻已經過去時**，flutter_soloud 的 `playScheduled` 文件寫它改成盡快播放（plays as soon as possible），這一拍會晚；其他函式庫的處理方式要查各自的文件。預約要留的餘裕在 [Lookahead Scheduling（提前預約排程）](/fundamentals/media/knowledge-cards/lookahead-scheduling/) 卡。
