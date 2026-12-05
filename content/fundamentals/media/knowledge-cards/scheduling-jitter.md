---
title: "Scheduling Jitter（排程抖動）"
date: 2026-12-05
description: "計時器或排程工作實際執行的時刻每次都偏離預定時刻、偏離量每次不同，要判斷這種誤差能不能補償、它從哪裡來、改用哪一種觸發方式才避得開時"
weight: 5
tags: ["fundamentals", "media", "audio", "knowledge-cards"]
---

排程抖動（scheduling jitter）是一個預定在某個時刻執行的工作，實際開始執行的時刻偏離預定時刻的量，而且每一次的偏離量都不同。程式用計時器在每一拍的時刻呼叫播放時，計時器的回呼要等執行緒空下來才跑得到；那條執行緒上剛好在跑的工作（畫面的 build、垃圾回收、其他回呼）每一次都不一樣長，所以每一拍延後的時間也不一樣。這個延後跟著 [Audio Buffer（音訊緩衝區）](/fundamentals/media/knowledge-cards/audio-buffer/) 邊界的量化一起，構成計時器觸發播放的誤差。

## 跟其他概念的關係

排程抖動跟 [Output Latency（輸出延遲）](/fundamentals/media/knowledge-cards/output-latency/) 的分界在每一次是否相同：輸出延遲在同一個裝置、同一組設定下每一次都相同，量一次之後可以在程式裡補償；排程抖動每一次都不同，量到的只是它的分布，事先不知道下一次會偏多少，所以補償不了。量測時以第一拍為基準算相對誤差，消去的是每一拍都相同的固定延遲，留下的是排程抖動與緩衝區邊界的量化（量法見 [量測音訊的起音誤差](/fundamentals/media/04-measurement/onset-timing-measurement/)）。

「jitter」這個英文詞在本站還有兩個意思：

- 後端系統的 [Jitter](/backend/knowledge-cards/jitter/) 指刻意在重試或排程的等待時間裡加入隨機偏移，讓大量請求分散發生；那是設計出來的隨機量。
- 家用音響的 [Clock Jitter（時脈抖動）](/til/audio/knowledge-cards/clock-jitter/) 指 DAC 把每一個取樣轉成電壓的時間點偏離理想時刻，偏離量遠小於毫秒，造成的是失真。

排程抖動是程式的工作在執行緒上被延後造成的時間誤差，量級在毫秒；它影響的是一個聲音整體從哪一刻開始，不改變聲音的波形。

## 可觀察訊號與例子

排程抖動出現在「計時器到點才觸發」的做法裡，訊號是每一拍的誤差大小不一；依機制推論，計時器所在執行緒的負載越重，誤差的上限越大。用 Dart 的 `Timer` 到點才呼叫 flutter_soloud 的 `play`（2026 年 12 月、macOS、4.1.7 與 5.5.0、沒有 UI 負載；量法在 [flutter_soloud 預約播放的起音誤差量測（macOS）：playScheduled 與 Timer 加 play() 的對照](/programming/flutter/hands-on/flutter-soloud-scheduled-playback-timing/)），以混音器輸出量每一拍跟理想時刻的差：64 拍的 p95 約 45 到 47 ms、最大約 50 到 54 ms；有負載時的對照沒有量。這組數字同時包含排程抖動與緩衝區邊界的量化（緩衝區 2048 frame、44.1 kHz，一個緩衝區約 46 ms），兩者疊在一起時都表現成每一拍各不相同的誤差。

## 判斷條件與後果

- **誤差在每一拍都一樣時**，它是固定延遲，不是排程抖動；量出來之後提早觸發或延後畫面就補償得了。
- **誤差每一拍都不同、而觸發在一般執行緒的計時器上時**，誤差的上限由那條執行緒上最長的一段工作決定。畫面越複雜、垃圾回收越頻繁，上限越大；在同一條執行緒上縮短工作可以降低上限，但抖動不會消失，因為計時器仍然要等執行緒空下來。
- **改由音訊時鐘預約播放時**，計時器只負責在期限之前把請求送出，聲音開始的時刻由 [Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/) 決定，排程抖動不再進到聲音的起點；前提是請求在預約時刻之前送達，這個餘裕在 [Lookahead Scheduling（提前預約排程）](/fundamentals/media/knowledge-cards/lookahead-scheduling/) 卡。
