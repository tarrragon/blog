---
title: "Lookahead Scheduling（提前預約排程）"
date: 2026-12-05
description: "用計時器定期把接下來一段時間內的聲音預約給播放引擎時，要決定預約視窗多長、計時器多久醒一次，或排程出現遲到的拍、改了速度卻慢半拍才生效時"
weight: 8
tags: ["fundamentals", "media", "audio", "knowledge-cards"]
---

提前預約排程（lookahead scheduling）是一個計時器定期醒來，讀 [Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/) 的現在時刻，把時刻落在「現在」到「現在加上提前量」之間、還沒預約的聲音，以 [Sample-Accurate Scheduling（取樣精確的預約播放）](/fundamentals/media/knowledge-cards/sample-accurate-scheduling/) 交給播放引擎。計時器本身有 [Scheduling Jitter（排程抖動）](/fundamentals/media/knowledge-cards/scheduling-jitter/)，但它只負責在期限前送出請求，聲音的起點由音訊時鐘決定，所以抖動加上時鐘的粒度與計時器的間隔不超過提前量，就不會出現在聲音裡。Chris Wilson 的〈A Tale of Two Clocks〉（web.dev，2013）在 Web Audio 上描述了這個做法：`setTimeout` 定期喚醒，把下一段時間內的音符以 `AudioContext.currentTime` 為基準預約。Opus 規格裡的 lookahead 指編碼器多看的取樣數，算進 [Encoder Delay（編碼器延遲）](/fundamentals/media/knowledge-cards/encoder-delay/)，跟這裡的提前預約是兩件事。

## 跟其他概念的關係

這個做法有兩個參數：計時器醒來的間隔，以及提前量（預約視窗的長度）。提前量要大於下面三項的和，請求才不會遲到：

- 計時器的間隔：兩次醒來之間到期的聲音，要在前一次就預約好。
- 音訊時鐘的粒度：讀到的現在時刻跟還來得及預約的最早時刻差多少，依函式庫怎麼定義時鐘而定。flutter_soloud 的時鐘以 [Audio Buffer（音訊緩衝區）](/fundamentals/media/knowledge-cards/audio-buffer/) 為單位前進，讀到的值最多落後一個緩衝區；Web Audio 的規格把 `currentTime` 定義成下一個要處理的區塊（128 frame）的開始。
- 計時器所在執行緒的最長停頓：畫面的 build、垃圾回收佔住執行緒時，計時器延後醒來。

提前量越長，已經預約出去的聲音越多；使用者改了速度或按下停止時，這些聲音要逐一取消，或等它們播完，新的設定才生效。〈A Tale of Two Clocks〉建議以 100 ms 的提前量、25 ms 的間隔作為起點，並寫明 100 ms 的代價是速度的改變要十分之一秒才生效；一般原則是提前量長、間隔相對短，在較慢的機器與作業系統上提前量要加大。

## 可觀察訊號與例子

一個 Flutter App 用 flutter_soloud 做節拍器，計時器每 25 ms 醒一次、提前量 100 ms，緩衝區 2048 frame（46.44 ms）。記錄每次預約時「預約時刻減去讀到的音訊時鐘（flutter_soloud 的 `getEngineTime`）」的最小值，是 53.56 ms，等於 100 − 46.44：音訊時鐘一次跳一個緩衝區，跳格的那一刻新進入視窗的拍，離讀到的時間不少於提前量減一格，第 0 拍剛好落在這個下限。在每次畫面 build 佔用 UI 執行緒 8 ms 的負載下（2026 年 12 月，flutter_soloud 4.1.7 與 5.5.0），沒有任何一拍遲到。這個 53.56 ms 不是能容忍的停頓：讀到的時鐘最多落後一個緩衝區、計時器最多晚一個間隔才醒，從提前量扣掉這兩段，剩下約 100 − 25 − 46.44 ≈ 28.6 ms 可以分給停頓（相加得到的估算值，不是量到的上限）；停頓超過這個值時，那一拍所在的緩衝區可能已經混完，函式庫改成盡快播放，這個情形那次沒有量。

## 判斷條件與後果

- **緩衝區變大時**，音訊時鐘的粒度變粗，同樣的提前量剩下的餘裕變小；把提前量至少加大同樣的量，餘裕才維持不變。
- **計時器所在的執行緒有長停頓時**（重畫面、頻繁的垃圾回收），停頓超過「提前量減去計時器間隔與時鐘粒度」的那幾拍會遲到；提前量要涵蓋預期的最長停頓，或把排程移到不受畫面影響的執行緒。
- **使用者要即時改變節奏時**（調速、停止、跳段），提前量越長，生效越慢，而且要處理已經預約出去的聲音；這時用剛好涵蓋計時器間隔、時鐘粒度與執行緒最長停頓的最小提前量，並在改變時取消還沒播的預約。
