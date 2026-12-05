---
title: "Full Decode and Streaming Decode（整段解碼與串流解碼）"
date: 2026-12-05
description: "播放函式庫有 memory 與 disk、Wav 與 WavStream 這類載入模式可選，要判斷解碼在播放之前還是播放當中發生、各自佔多少記憶體與 CPU，以及在一種模式上量到的時間精度能不能沿用到另一種時"
weight: 14
tags: ["fundamentals", "media", "audio", "codec", "knowledge-cards"]
---

同一個 [Codec（編碼格式）](/fundamentals/media/knowledge-cards/codec/) 的解碼器可以在載入時或播放時工作。整段解碼（full decode）在載入時就把整個檔案解碼成 PCM 取樣、放在記憶體裡，播放時只從記憶體複製資料；串流解碼（streaming decode）在播放時一段一段讀檔、一段一段解碼。SoLoud 的文件把兩者寫成兩個類別：`Wav` 在載入時把整個聲音解碼成浮點取樣（44.1 kHz 立體聲每秒約 350 KB），播放時的處理主要是記憶體複製；`WavStream` 在播放時一段一段載入，CPU 用量較多、記憶體用量少很多，文件建議用在背景音樂這類長的聲音。

## 跟其他概念的關係

解碼發生的時間點決定播放時混音器能直接取用的資料：整段解碼時，[Audio Mixer（音訊混音器）](/fundamentals/media/knowledge-cards/audio-mixer/) 在每一個緩衝區只要從記憶體取出對應位置的取樣，起點可以精確到單一 [Audio Frame（音訊幀）](/fundamentals/media/knowledge-cards/audio-frame/)；串流解碼時，混音器要等解碼器交出資料，解碼器來不及時就會斷音，起點的處理也依實作而不同。

播放函式庫往往不只這兩條路：同樣是整段解碼，不同格式可能由不同的解碼器處理、存成不同的資料結構。所以一個格式實際走的解碼路徑（解碼器、整段或串流、解碼後的取樣率跟引擎不同時的重新取樣）才是判斷它播放行為的依據，「整段還是串流」是路徑的其中一個屬性。

## 可觀察訊號與例子

flutter_soloud 5.5.0 的 `loadFile` 有 `mode` 參數，預設 `LoadMode.memory`：文件寫它把整個解壓縮後的 PCM 載入記憶體，用途是避免開始播放或跳轉時的空隙與延遲（CPU 少、記憶體多）；`LoadMode.disk` 則是需要時才從檔案載入（CPU 多、記憶體少）。文件沒有寫這兩個模式對應 SoLoud 的哪一個類別。

flutter_soloud 5.5.0 的原始碼裡，`LoadMode.memory` 對應 SoLoud 的 `Wav`、`LoadMode.disk` 對應 `WavStream`。WAV、原生 FLAC、MP3 與 Ogg 封裝的 Vorbis、Opus、FLAC，每一種格式在兩種模式下用的是同一個解碼器，差別只在 `Wav` 載入時整段解碼、`WavStream` 播放時串流解碼，所以 Ogg Opus 在 memory 模式下整段解碼、在 disk 模式下串流解碼。作業系統解碼的格式與退路解碼器另有分流，整理成的表在〔[音訊檔案格式的組成與解碼路徑](/fundamentals/media/02-codec-and-container/codec-container-and-decode-path/)〕。這些格式與模式的組合裡，只有 memory 模式載入 WAV 那一種在 macOS 上量過預約播放的精度。

## 判斷條件與後果

- **聲音短、會反覆觸發、要求起點精確時**（節拍、打擊、取樣樂器的單音），整段解碼的記憶體成本換到的是播放時不必解碼、起點穩定；用串流解碼要另外確認解碼器的速度與起點的處理。
- **聲音長、只播一次時**（背景音樂、長段錄音），整段解碼佔用的記憶體跟長度成正比；串流解碼用 CPU 換記憶體。
- **在一條解碼路徑上量到的播放精度**，只適用於走同一條路徑的格式；換格式之前先查它走哪一條，走到沒量過的路徑時，精度要重新量。
