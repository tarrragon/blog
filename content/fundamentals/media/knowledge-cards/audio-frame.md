---
title: "Audio Frame（音訊幀）"
date: 2026-12-05
description: "讀到緩衝區大小、取樣數、frame count 或 sample-frame 這類單位，要換算成時間、判斷一個數字算的是單一聲道的取樣還是所有聲道的一組，或從交錯排列的資料取出某一個聲道時"
weight: 1
tags: ["fundamentals", "media", "audio", "knowledge-cards"]
---

音訊幀（audio frame，規格裡也寫作 sample frame 或 PCM frame）是同一個時刻、所有聲道各一個取樣組成的一組值：單聲道一個 frame 是 1 個取樣，立體聲是 2 個（左、右）。PCM 每隔「1 ÷ 取樣率（見 [Sample Rate and Bit Depth（取樣率與位元深度）](/til/audio/knowledge-cards/sample-rate-and-bit-depth/) 卡）」記錄一次振幅，每一次記錄在每個聲道上各得到一個取樣，合起來就是一個 frame；所以 frame 數除以取樣率就是時間長度，跟聲道數無關。[Audio Buffer（音訊緩衝區）](/fundamentals/media/knowledge-cards/audio-buffer/) 的大小與 [Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/) 的進度都以 frame 計。

## 跟其他概念的關係

音訊幀指的是時間上的一個點；視訊與畫面渲染裡的 frame 指一張畫面，涵蓋一段時間（60 Hz 的一幀約 16.7 ms）。Flutter 的 [FrameTiming（Flutter 每一幀的時間紀錄）](/programming/flutter/knowledge-cards/frame-timing/) 記的是後一種。音訊 API 寫 frame 時多半是前一種，44100 Hz 的一個音訊幀約 0.023 ms。

一個 frame 裡各聲道的取樣在記憶體裡有兩種排法，播放函式庫交給裝置的 [Audio Buffer（音訊緩衝區）](/fundamentals/media/knowledge-cards/audio-buffer/) 與擷取到的輸出串流都是其中一種：

- **交錯排列**（interleaved）：同一個 frame 的各聲道取樣相鄰，依序排下去，立體聲是「左、右、左、右……」。取第 0 聲道時，從索引 0 開始每隔聲道數取一個值。
- **非交錯排列**（non-interleaved，也稱 planar）：每個聲道各自一段連續的記憶體，左聲道整段在前、右聲道整段在後。

壓縮格式的「封包」可以包含很多個 frame（一個 AAC 封包是 1024 個 frame），所以封包數不能直接換算成時間，要先知道每個封包有幾個 frame。MP3 與 AAC 的規格把這種壓縮資料的單位也叫 frame（MP3 frame、AAC frame），那是壓縮資料的單位，不是這裡的音訊幀。

## 可觀察訊號與例子

規格與函式庫各自定義了同一件事：MDN 的 Web Audio 說明把 sample frame 定義為「某一個時刻所有聲道的值」；Apple Core Audio 的 `AudioStreamBasicDescription` 寫「a frame is one sample across all channels」；miniaudio 寫「A frame is a group of samples equal to the number of channels」。

flutter_soloud 的 `startMixerOutputStream` 預設送出 32 位元浮點數的 PCM，取樣率與聲道數跟引擎相同；引擎以 5.5.0 的預設值（立體聲、44100 Hz）初始化時，資料是左右交錯排列，程式從索引 0 開始每隔 2 個值取一個，得到的就是左聲道的取樣序列，序列的索引就是 frame 編號，除以取樣率（44100）就是秒數。

## 判斷條件與後果

- **一個大小寫成 frame 時**，除以取樣率就是時間：2048 frame 在 44100 Hz 是 46.44 ms，不論單聲道還是立體聲。
- **一個大小寫成 sample 或 byte 時**，先確認它算的是單一聲道的取樣、所有聲道的取樣總數，還是位元組數；立體聲 16 位元的資料，1 個 frame 是 2 個取樣、4 個位元組。把取樣總數當成 frame 數換算時間，立體聲會算成兩倍長。
- **從交錯排列的資料取單一聲道時**，間隔要等於聲道數；立體聲的資料間隔寫成 1 時，取到的是左右聲道交替的值，序列長度變成兩倍，以索引換算的時間也變成兩倍。
