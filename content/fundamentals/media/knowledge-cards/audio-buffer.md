---
title: "Audio Buffer（音訊緩衝區）"
date: 2026-12-05
description: "設定播放函式庫的 bufferSize 或 period、遇到斷音或爆音，或觸發播放的時間被對齊到某個固定間隔時，要把緩衝區大小換算成時間、判斷改大改小各換到什麼時"
weight: 2
tags: ["fundamentals", "media", "audio", "knowledge-cards"]
---

音訊緩衝區（audio buffer）是播放管線一次處理、一次交給下一層的一段聲音資料，大小以 [Audio Frame（音訊幀）](/fundamentals/media/knowledge-cards/audio-frame/) 計。輸出裝置以固定的節奏向程式要資料：每當裝置快要播完手上的資料，就呼叫程式註冊的回呼，要一個緩衝區那麼多的 frame；[Audio Mixer（音訊混音器）](/fundamentals/media/knowledge-cards/audio-mixer/) 在這個回呼裡把所有正在播的聲音混成這一段，交出去。一個緩衝區的長度是「frame 數 ÷ 取樣率」，2048 frame 在 44100 Hz 是 46.44 ms。miniaudio 把這一段叫 period，它的文件寫：資料送進裝置的頻率取決於 period 的大小。

## 跟其他概念的關係

後端系統的 [Buffer](/backend/knowledge-cards/buffer/) 是一般意義的緩衝：用暫存空間吸收生產者與消費者之間的速度差。音訊緩衝區是其中一種，特別之處在消費者是一個不能等的裝置：裝置每隔固定時間就要一段資料，混音器來不及交出時（緩衝區欠載，underrun），裝置輸出的是靜音或重複的資料，聽到的是斷音或爆音。

緩衝區的大小同時決定三件事，方向互相衝突：

- **時間粒度**：混音以一個緩衝區為單位進行。程式在一個緩衝區混到一半時才要求播放，聲音要等到下一個緩衝區開始才出現，最多晚一個緩衝區的長度，這叫緩衝區邊界的量化（quantization）；[Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/) 也是一次前進一個緩衝區。
- **延遲**：資料在交給裝置之前要先排在緩衝區裡，緩衝區越大，從混音到發聲的 [Output Latency（輸出延遲）](/fundamentals/media/knowledge-cards/output-latency/) 越長。
- **斷音的機率**：緩衝區越小，回呼（callback）越頻繁、每一次可用的時間越短，混音器偶爾變慢時越容易來不及。

## 可觀察訊號與例子

flutter_soloud 5.5.0 的 `init` 把 `bufferSize` 預設為 2048，文件寫明較小的緩衝區延遲較低、但較容易 underrun。`play` 的文件寫它在「下一個輸出緩衝區的邊界」開始播放，延遲是 0 到 1 個緩衝區。一個 Flutter App 在 2026 年 12 月、macOS 上以 flutter_soloud 4.1.7 與 5.5.0 用計時器到點呼叫 `play`、量每一拍跟理想時刻的差，在 2048 frame 的設定下 p95 約 45 到 47 ms，接近一個緩衝區的長度。

緩衝區邊界的量化誤差依拍長與緩衝區大小週期變化。那次量測的拍長是 500 ms（22050 frame），不是 2048 的整數倍，每一拍的理想時刻到下一個緩衝區邊界的距離，比前一拍多 478 frame（2048 − 22050 mod 2048），累積超過一個緩衝區時折回；63 個誤差裡有 56 個依這個規律變化，其餘 7 個呼叫落進的緩衝區跟規律預測的差了一格，因為計時器每一拍延後的量不同。

## 判斷條件與後果

- **聲音要在指定時刻開始、而觸發方式是「到點才呼叫播放」時**，誤差的上限至少是一個緩衝區的長度；縮小緩衝區可以降低這個上限，代價是斷音的機率變高。改用以音訊時鐘預約的 API（[Sample-Accurate Scheduling（取樣精確的預約播放）](/fundamentals/media/knowledge-cards/sample-accurate-scheduling/)），起點不再被對齊到緩衝區邊界，緩衝區大小可以依斷音、延遲與提前量來選；緩衝區越大，音訊時鐘的粒度越粗，提前量與改設定時的反應時間都要跟著加大（[Lookahead Scheduling（提前預約排程）](/fundamentals/media/knowledge-cards/lookahead-scheduling/)）。
- **出現斷音或爆音、而 CPU 負載不高時**，緩衝區可能小到混音器的偶發延遲就會來不及；加大緩衝區降低斷音機率，代價是延遲與時間粒度都變大。
- **要估算輸出延遲時**，緩衝區長度是其中一段，但不是全部；作業系統與硬體在它之後還有各自的緩衝。
