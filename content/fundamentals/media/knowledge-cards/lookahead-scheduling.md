---
title: "Lookahead Scheduling（提前預約排程）"
date: 2026-12-05
description: "用計時器定期把接下來一段時間內的聲音預約給播放引擎時，要決定預約視窗多長、計時器多久醒一次，或排程出現遲到的拍、改了速度卻慢半拍才生效時"
weight: 8
tags: ["fundamentals", "media", "audio", "knowledge-cards"]
---

節拍器、音序器這類要讓每個聲音落在準確時刻、卻只能用一般計時器觸發的程式，常用提前預約排程（lookahead scheduling）：一個計時器定期醒來，讀 [Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/) 的現在時刻，把時刻落在「現在」到「現在加上提前量」之間、還沒預約的聲音，以 [Sample-Accurate Scheduling（取樣精確的預約播放）](/fundamentals/media/knowledge-cards/sample-accurate-scheduling/) 交給播放引擎。計時器本身有 [Scheduling Jitter（排程抖動）](/fundamentals/media/knowledge-cards/scheduling-jitter/)，但它只負責在期限前送出請求，聲音的起點由音訊時鐘決定，所以計時器因執行緒停頓而延後的量，加上時鐘的粒度與計時器的間隔不超過提前量，就不會出現在聲音裡。Chris Wilson 的〈A Tale of Two Clocks〉（web.dev，2013）在 Web Audio 上描述了這個做法：`setTimeout` 定期喚醒，把下一段時間內的音符以 `AudioContext.currentTime` 為基準預約。Opus 規格裡的 lookahead 指編碼器多看的取樣數，算進 [Encoder Delay（編碼器延遲）](/fundamentals/media/knowledge-cards/encoder-delay/)，跟這裡的提前預約是兩件事。

## 跟其他概念的關係

這個做法有兩個參數：計時器醒來的間隔，以及提前量（預約視窗的長度）。提前量要大於下面三項的和，請求才不會遲到：

- 計時器的間隔：兩次醒來之間到期的聲音，要在前一次就預約好。
- 音訊時鐘的粒度：讀到的現在時刻跟還來得及預約的最早時刻差多少，依函式庫怎麼定義時鐘而定。flutter_soloud 的時鐘以 [Audio Buffer（音訊緩衝區）](/fundamentals/media/knowledge-cards/audio-buffer/) 為單位前進，讀到的值最多落後一個緩衝區；Web Audio 的規格把 `currentTime` 定義成下一個要處理的區塊（128 frame）的開始。
- 計時器所在執行緒的最長停頓：畫面的 build、垃圾回收佔住執行緒時，計時器延後醒來。

提前量越長，已經預約出去的聲音越多；使用者改了速度或按下停止時，這些聲音要逐一取消，或等它們播完，新的設定才生效。〈A Tale of Two Clocks〉建議以 100 ms 的提前量、25 ms 的間隔作為起點，並寫明 100 ms 的代價是速度的改變要十分之一秒才生效；一般原則是提前量長、間隔相對短，在較慢的機器與作業系統上提前量要加大。

## 可觀察訊號與例子

提前量扣掉計時器間隔與音訊時鐘的粒度之後，剩下的才是能分給執行緒停頓的時間，而時鐘粒度隨緩衝區大小變。以時鐘一次跳一個緩衝區計（flutter_soloud 的情形），計時器每 25 ms 醒一次、提前量 100 ms 時，緩衝區 512 frame、取樣率 48 kHz（一格約 10.7 ms）剩下約 64 ms；緩衝區 2048 frame、44.1 kHz（一格 46.44 ms）只剩約 28.6 ms。這兩個數字是從提前量減出來的估算，能容忍的最長停頓沒有實測；停頓多長才實際遲到，還取決於停頓開始的時刻相對於計時器醒來與緩衝區邊界的位置，以及預約時刻所在的緩衝區在請求送到之前是否已經混完（讀到的時鐘最多落後一個緩衝區，所以預約時刻還沒過，它所在的緩衝區也可能已經混完，這一拍就會晚）。

在自己的程式裡，每次預約記下「預約時刻減去讀到的音訊時鐘」，這個餘裕的最小值會落在提前量減一格附近，看得出時鐘粒度吃掉了多少提前量。2048 frame、44.1 kHz 是 flutter_soloud 5.5.0 `init` 的預設值；2026 年 12 月在 macOS 上（4.1.7 與 5.5.0），以這組設定、計時器每 25 ms、提前量 100 ms，在每次畫面 build 佔用 UI 執行緒 8 ms 的負載下量過，沒有任何一拍遲到。8 ms 落在 28.6 ms 的估算之內；比 8 ms 長的停頓沒有量。實測的最小餘裕與 28.6 ms 每一項的來源在 [音訊播放的時間誤差：排程抖動、緩衝區邊界的量化、輸出延遲，以及以音訊時鐘預約播放](/fundamentals/media/03-playback-and-clock/playback-timing-errors-and-scheduled-playback/)。

## 判斷條件與後果

- **緩衝區變大**：音訊時鐘的粒度變粗，同樣的提前量剩下的餘裕變小；把提前量至少加大同樣的量，餘裕才維持不變。
- **計時器所在執行緒的長停頓**（重畫面、頻繁的垃圾回收）：停頓超過「提前量減去計時器間隔與時鐘粒度」的那幾拍會遲到；提前量要涵蓋預期的最長停頓，或把排程移到不受畫面影響的執行緒。
- **使用者即時改變節奏**（調速、停止、跳段）：提前量越長，生效越慢，而且要處理已經預約出去的聲音；這時用剛好涵蓋計時器間隔、時鐘粒度與執行緒最長停頓的最小提前量，並在改變時取消還沒播的預約。
