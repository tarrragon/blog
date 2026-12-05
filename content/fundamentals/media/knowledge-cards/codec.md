---
title: "Codec（編碼格式）"
date: 2026-12-05
description: "選音訊或視訊的檔案格式、讀到 Vorbis、Opus、FLAC、AAC 這類名字，或同一個格式換了編碼器之後結果不同，要分清楚編碼格式、容器格式與編碼器實作各指什麼時"
weight: 10
tags: ["fundamentals", "media", "audio", "codec", "knowledge-cards"]
---

編碼格式（codec，coder-decoder 的縮寫）是把聲音或影像的原始資料轉成另一種表示、以及轉回來的規則：規格定義了編碼之後的資料長什麼樣、解碼器要怎麼還原。音訊的 Vorbis、Opus、FLAC、AAC、MP3 都是編碼格式。編碼格式決定資料能壓縮多少、還原之後跟原始資料差多少（[Lossless and Lossy Compression（無損與有損壓縮）](/fundamentals/media/knowledge-cards/lossless-and-lossy-compression/)），以及開頭要多產生幾個取樣（[Encoder Delay（編碼器延遲）](/fundamentals/media/knowledge-cards/encoder-delay/)）。

## 跟其他概念的關係

一個媒體檔案由編碼格式與 [Container Format（容器格式）](/fundamentals/media/knowledge-cards/container-format/) 兩層組成：編碼格式決定資料本身怎麼編，容器格式決定編好的資料怎麼分段、怎麼標時間、跟其他資料（另一條音軌、中繼資料）怎麼放在同一個檔案。副檔名通常反映容器，`.ogg` 裡面可以是 Vorbis、Opus 或 FLAC。

codec 這個詞也常指編碼器或解碼器的實作。同一個編碼格式可以有好幾個實作，壓縮效率、品質與支援的參數都可能不同：Vorbis 是格式，libvorbis 是參考實作，FFmpeg 另有一個內建的 Vorbis 編碼器。所以「用 Vorbis 編碼」要寫出用的是哪一個編碼器，結果才重現得出來。

藍牙傳輸時用的編碼格式（SBC、AAC、LDAC）在 [Bluetooth Audio Codec（藍牙的音訊編碼格式）](/til/audio/knowledge-cards/bluetooth-audio-codec/) 卡，那裡的格式由傳送端與接收端協商決定，跟檔案用的格式是兩回事：檔案先被解碼成 PCM，再由系統依藍牙連線重新編碼。

## 可觀察訊號與例子

FFmpeg 內建的 Vorbis 編碼器被標成實驗性（要加 `-strict experimental` 或 `-strict -2` 才肯用），而且只接受雙聲道：拿單聲道的 WAV 去編，FFmpeg 8.1.1 印出 `Current FFmpeg Vorbis encoder only supports 2 channels.` 後中止。FFmpeg 的 wiki 建議改用 libvorbis，理由是內建編碼器的品質比不上它。Homebrew 安裝的 FFmpeg 沒有連結 libvorbis 時，要嘛另外裝 vorbis-tools、用 libvorbis 的 `oggenc` 編，要嘛接受內建編碼器的限制。

## 判斷條件與後果

- **兩份同格式的檔案大小或音質不同時**，差別多半來自編碼器實作或參數：同一個格式由不同的實作、不同的參數編出來，壓縮率與誤差都可能不同，所以比較之前要先對齊這兩項。
- **選格式時**，編碼格式決定壓縮率、音質與解碼成本，容器格式決定播放端認不認得這個檔案；只看副檔名時，同一個 `.ogg` 裝的是 Opus 而播放端只支援 Ogg Vorbis，這個檔案會被拒絕，或走到另一條解碼路徑。所以要對照的是目標函式庫支援的「容器格式加編碼格式」組合。
- **要在文件或文章裡記錄一次編碼時**，只寫格式名，別人用另一個實作重做，得到的檔案可能不同；寫出編碼器的名稱與版本、參數，這次的結果才重現得出來。
