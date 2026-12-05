---
title: "Lossless and Lossy Compression（無損與有損壓縮）"
date: 2026-12-05
description: "在 WAV、FLAC、Vorbis、Opus、AAC 之間選格式，要判斷解碼之後的資料跟原始資料是不是逐取樣相同、檔案大小差多少，以及有損的誤差怎麼量時"
weight: 12
tags: ["fundamentals", "media", "audio", "codec", "knowledge-cards"]
---

無損壓縮（lossless compression）是解碼之後還原出跟原始資料逐位元相同的壓縮；有損壓縮（lossy compression）是為了更小的檔案，允許解碼結果跟原始資料不同。RFC 9639 定義 FLAC 時寫明它「以無損的方式」縮小數位音訊佔的空間，並把無損解壓縮定義為還原出完全相同的原始資料。Vorbis、Opus、AAC、MP3 是有損格式，它們依人耳的特性，把誤差放在不容易被聽出來的頻段與時刻。這是 [Codec（編碼格式）](/fundamentals/media/knowledge-cards/codec/) 本身的性質，跟 [Container Format（容器格式）](/fundamentals/media/knowledge-cards/container-format/) 無關。

## 跟其他概念的關係

無損與有損的差別，在波形層用 [RMS Error（均方根誤差）](/fundamentals/media/knowledge-cards/rms-error/) 量：無損是 0，有損大於 0。RMS 量的是數值的差；有損格式的設計目標是讓誤差聽不出來，所以 RMS 是 0 時可以排除聽得出差別，RMS 大於 0 不代表聽得出差別。

無損壓縮的壓縮率取決於訊號本身：訊號越可預測（安靜、規律），壓得越小；雜訊多的訊號難以預測，壓縮率低。有損壓縮的檔案大小主要由編碼參數（位元率或品質等級）決定。

有損格式還常在開頭多出幾個取樣（[Encoder Delay（編碼器延遲）](/fundamentals/media/knowledge-cards/encoder-delay/)）；編碼器延遲依編碼格式與實作而定，跟有損與否沒有固定的對應。

## 可觀察訊號與例子

一段 3 秒、44.1 kHz 單聲道、16 位元的合成音（帶一層持續的 ±0.01 均勻雜訊），在 2026 年 12 月用 Homebrew 的 FFmpeg 8.1.1 與 vorbis-tools 1.4.3 編碼：WAV 265 KB、FLAC 177 KB、Opus 64 kbps 約 25 KB、Ogg Vorbis 品質 3 約 30 KB、品質 5 約 35 KB。FLAC 解碼之後跟原檔逐取樣相同；Vorbis 兩種品質的 RMS 誤差約 203 與 143（16 位元刻度）。這段訊號的雜訊從頭到尾都在，讓 FLAC 的壓縮率偏低；依上一段無損壓縮的機制推論，真實的樂器取樣在聲音衰減之後接近安靜，FLAC 會壓得比這次小，這一點沒有實測。

## 判斷條件與後果

- **素材之後還要再編輯、再轉檔時**，有損格式每轉一次誤差就累積一次，無損的版本轉幾次都跟原始資料相同，所以要保留的是無損的那一份。
- **素材只用來播放、檔案大小要緊時**（App 內建的大量取樣、網路下載），有損格式的檔案比無損小很多（上面那次 Vorbis 品質 5 約是 FLAC 的五分之一）；用 RMS 確認誤差的量級，再用聽的確認聽不出差別。
- **播放的時間精度依賴解碼結果的起點時**，有損格式要另外確認解碼之後的起點與長度沒有改變，因為編碼器延遲的處理方式依格式與實作而不同。
