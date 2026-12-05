---
title: "RMS Error（均方根誤差）"
date: 2026-12-05
description: "比對一段音訊編碼、解碼之後跟原檔差多少，或讀到以 16-bit 刻度、dB 寫出的誤差數字，要判斷這個數字代表什麼、能不能跟別的量測比時"
weight: 15
tags: ["fundamentals", "media", "audio", "knowledge-cards"]
---

均方根誤差（root mean square error，RMS error）的算式是 `sqrt((1/N) × Σ (o[i] − d[i])²)`：兩組對齊的數列逐項相減、把差平方、取平均、再開根號。它在音訊上的用途是量 [Lossless and Lossy Compression（無損與有損壓縮）](/fundamentals/media/knowledge-cards/lossless-and-lossy-compression/) 裡有損編碼改變了多少波形。

比對音訊時，`o` 是原始的取樣，`d` 是編碼再解碼之後的取樣，`N` 是參與比對的取樣數。平方讓正負的差不互相抵消，開根號讓結果回到取樣值的單位，所以 16-bit 的取樣比出來的 RMS 也是 16-bit 刻度上的數字（滿刻度是 32767）。兩組取樣要先對齊，[Encoder Delay（編碼器延遲）](/fundamentals/media/knowledge-cards/encoder-delay/) 讓解碼結果整段平移時，沒對齊就算 RMS，量到的是平移造成的差，不是編碼造成的差。

## 跟其他概念的關係

RMS 誤差量的是整段波形的差，[Onset Detection（起音偵測）](/fundamentals/media/knowledge-cards/onset-detection/) 量的是起點這一個位置；兩者比對編碼前後時互補。RMS 誤差量的是有損編碼改變了多少波形：無損格式解碼之後逐取樣相同，RMS 是 0；有損格式的 RMS 大於 0，數值越大代表解碼結果跟原檔差得越多。它是波形層的差異，不是聽感：有損編碼刻意把誤差放在耳朵不容易察覺的頻段與時刻，兩個格式的 RMS 大小順序不一定等於聽起來的好壞順序。

換成 dB 時，常見的寫法是把 RMS 除以滿刻度再取 `20 × log10`：16-bit 刻度上 RMS 143 約是 −47 dBFS。跟 [Sample Rate and Bit Depth（取樣率與位元深度）](/til/audio/knowledge-cards/sample-rate-and-bit-depth/) 的位元深度一起看，16 位元的振幅量化本身就有一個很小的 RMS 誤差（約 0.3 個刻度），有損編碼的誤差遠大於它。

## 可觀察訊號與例子

一段 3 秒的單聲道合成音（196 Hz 加三個泛音、指數衰減、加上一層 ±0.01 的均勻雜訊）用 oggenc 編成 Ogg Vorbis，再用 ffmpeg 解碼回 16-bit：品質參數 `-q 3` 的 RMS 約 203，`-q 5` 約 143，品質參數調高時誤差變小、檔案變大（30 KB 對 35 KB）。這段合成音峰值超過滿刻度、轉成 16 位元時有削波，所以這兩個數字只能拿來比較同一段訊號的兩個品質參數，不能當成這兩個品質參數在真實取樣上的誤差（編碼與比對的步驟見 [用 oggenc 與 ffmpeg 編碼音訊取樣，並比對解碼之後的起音位置、長度與 RMS 誤差](/fundamentals/media/02-codec-and-container/hands-on/encode-and-check-onset-alignment/)）。

## 判斷條件與後果

兩個 RMS 的原始訊號、對齊方式、取樣範圍與分母都相同時，可以比大小，差距反映的是編碼設定的差別。其中有一項不同，數字就不能直接比：對齊方式不同時，量到的含平移造成的差；取樣範圍不同時，涵蓋的段落（起音、衰減、靜音）不同，誤差的分布也不同；分母不同時（例如一個以總取樣數為分母卻只加總其中一段），那一個會偏低；原始訊號不同（包括音量不同）時，同樣的編碼誤差在刻度上的大小也不同。

判斷聽不聽得出差別時，RMS 只是排除條件：RMS 是 0 代表聽不出差別，RMS 大於 0 不代表聽得出來，要用音量對齊的盲聽確認。
