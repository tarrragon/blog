---
title: "Container Format（容器格式）"
date: 2026-12-05
description: "讀到 Ogg、WAV、MP4、Matroska 這類檔案格式，或同一個副檔名的檔案被播放端用不同方式處理，要分清楚容器裝了什麼、跟編碼格式的分工時"
weight: 11
tags: ["fundamentals", "media", "audio", "codec", "knowledge-cards"]
---

容器格式（container format，也稱封裝格式）是把編碼好的媒體資料分段、標上時間與屬性，放進同一個檔案或串流的格式。它規定的是資料怎麼裝（資料怎麼壓縮由編碼格式規定）：每一段資料屬於哪一條軌、對應哪一個時間點、檔頭寫了哪些參數。RFC 3533 定義的 Ogg 寫明它是「一般用途的封裝格式」，可以把任意種類、任意數量的音訊與視訊編碼格式放進同一個位元流。[Codec（編碼格式）](/fundamentals/media/knowledge-cards/codec/) 是容器裡裝的東西。

## 跟其他概念的關係

常見的音訊容器與它們常裝的編碼格式：

- **WAV**：RIFF 結構的容器，最常裝未壓縮的 PCM（Microsoft 的 RIFF 說明以 .wav 為例；美國國會圖書館的格式說明另列出 µ-Law、A-Law、ADPCM 等編碼）。
- **Ogg**：Vorbis、Opus、FLAC 各有封裝進 Ogg 的規格（Vorbis I 規格的附錄 A、RFC 7845、RFC 9639 §10.1）。
- **原生 FLAC**（`.flac`）：FLAC 自己定義的檔案結構，不經過 Ogg。同樣是 FLAC 編碼的資料，可以是原生 FLAC 檔，也可以裝在 Ogg 裡。

所以副檔名標示的是容器格式，不一定標示編碼格式：一個 `.ogg` 檔要讀它第一個封包的開頭（Vorbis、`OpusHead`、`\x7FFLAC`）才知道裡面是什麼。

容器也負責標記時間。Ogg 的每一頁帶一個 granule position，Vorbis 與 Opus 用它標出累計的取樣數。[Encoder Delay（編碼器延遲）](/fundamentals/media/knowledge-cards/encoder-delay/) 加在開頭的取樣與結尾補齊的取樣，Vorbis 的解碼端靠 granule position 裁掉開頭與結尾；Opus 的開頭靠識別檔頭 `OpusHead` 的 pre-skip 欄位裁，結尾靠最後一頁的 granule position。

這裡的容器跟後端部署用的 [Container](/backend/knowledge-cards/container/)（Docker 這類執行環境的隔離單位）是不同的東西，兩者共用的只有「容器」這個字。

## 可觀察訊號與例子

flutter_soloud 5.5.0 載入檔案時，SoLoud 的 `Wav` 與 `WavStream` 類別判斷 WAV、FLAC 與 Ogg 時，讀檔案開頭的四個位元組：`RIFF` 是 WAV、`fLaC` 是原生 FLAC、`OggS` 是 Ogg。讀到 Ogg 之後再讀第一個封包判斷編碼格式，Vorbis 交給 libvorbis、Opus 交給 libopus、FLAC 交給 libFLAC。同樣是 `.ogg` 副檔名，裝 Vorbis 與裝 Opus 由不同的解碼器處理；flutter_soloud 讓 libopus 以 48 kHz 輸出（libopus 可選的輸出取樣率裡沒有 44.1 kHz），在 44.1 kHz 的引擎上播放時還多一段重新取樣。

## 判斷條件與後果

- **播放端依副檔名決定怎麼處理時**，裝了不同編碼格式的同名容器可能被拒絕，或走到另一條解碼路徑；確認播放端支援的是「容器加編碼格式」的哪幾種組合。
- **要把同一份 FLAC 資料換容器時**（原生 FLAC 與 Ogg FLAC），資料不必重新編碼，但播放端處理兩者的方式可能不同，要分別確認。
- **要靠容器的時間標記裁掉開頭的延遲時**，編碼與解碼兩端都要照那個容器的規格寫入與讀取；任一端忽略它，解碼結果會多出開頭的取樣。
