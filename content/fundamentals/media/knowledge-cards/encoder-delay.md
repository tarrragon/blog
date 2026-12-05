---
title: "Encoder Delay（編碼器延遲）"
date: 2026-12-05
description: "音訊編碼之後再解碼，開頭多了一小段靜音、整段往後移，或接續播放的兩段之間出現空隙，要判斷這段多出的取樣從哪裡來、由容器的哪個欄位記錄、解碼端有沒有裁掉時"
weight: 13
tags: ["fundamentals", "media", "audio", "codec", "knowledge-cards"]
---

編碼器延遲（encoder delay，也稱 priming）是有損編碼器在輸出的開頭多產生的取樣數。多數有損 [Codec（編碼格式）](/fundamentals/media/knowledge-cards/codec/) 以固定長度的區塊處理聲音，區塊之間互相重疊，第一個區塊之前要先「預熱」，所以編碼結果的開頭比原始聲音多出一段；結尾則補到填滿最後一個區塊。解碼端要知道多了幾個取樣、把它們丟掉，解碼結果才跟原始聲音對齊。這個數字記在 [Container Format（容器格式）](/fundamentals/media/knowledge-cards/container-format/) 或檔頭的欄位裡，解碼端照著裁掉。

## 跟其他概念的關係

各格式記錄與處理這段延遲的方式：

- **Opus**：RFC 7845 在 Ogg 的識別檔頭 `OpusHead` 定義了 pre-skip 欄位，單位是 48 kHz 下的取樣數，播放端開始播放時要把解碼輸出的這麼多取樣丟掉（解碼但不輸出）。pre-skip 的值由編碼器決定，RFC 要求它等於編碼器的 lookahead 加上額外的取樣；libopus 在預設的音訊模式下 lookahead 是 312 個取樣（6.5 ms），這是從原始碼算出的值，RFC 沒有寫出這個數字。48 kHz 是 pre-skip 與時間標記的計數單位，解碼器可以用其他取樣率輸出。
- **Vorbis**：Vorbis I 規格寫明第一個封包不輸出資料，用來預熱解碼器。第一個音訊頁的 granule position 比那一頁實際解出的取樣數少時，可以推得音訊的開頭位置在時間零之前，多出的開頭取樣要丟掉（規格說這用來在取樣的精度上剪輯起點；granule position 本身是正值）；最後一頁的 granule position 小於實際解出的量時，多出的結尾取樣要丟掉。
- **AAC**：Apple 的 TN2258〈AAC Audio - Encoder Delay and Synchronization〉寫明早期實作最常見的延遲是 2112 個取樣（1024 + 1024 + 64），並建議播放端假設延遲是 2112。
- **MP3（LAME）**：LAME 把開頭的補齊量寫在第一個 MP3 frame（壓縮資料的單位，不是音訊幀）的 LAME 標頭（INFO tag），LAME 的解碼器照它移除；沒有讀這個標頭的解碼器，播出來的開頭會多一段。

這段延遲跟 [Output Latency（輸出延遲）](/fundamentals/media/knowledge-cards/output-latency/) 是兩件事：編碼器延遲是檔案內容本身多出來的取樣，在解碼時就決定了；輸出延遲是播放時聲音經過輸出路徑的時間。前者沒裁掉，聲音在每一次播放都晚同樣的量，跟輸出延遲疊加。

## 可觀察訊號與例子

一段 3 秒、44.1 kHz 單聲道的合成音用 `oggenc`（libvorbis 1.3.7）編成 Ogg Vorbis，再用 FFmpeg 解碼回 WAV：長度仍是 132300 個取樣，用互相關比對原檔，偏移是 0，代表 FFmpeg 照 granule position 裁掉了開頭與結尾。同一段音用 FFmpeg 的 libopus 編成 Opus、再用 FFmpeg 解碼並轉回 44.1 kHz，長度也是 132300；這一組只用振幅門檻比對起點，沒有做互相關。用 FFmpeg 內建的 Vorbis 編碼器（只接受雙聲道）編出的檔案，解碼之後是 132352 個取樣，多了 52 個。

## 判斷條件與後果

- **解碼之後的長度跟原檔相同、互相關的偏移是 0 時**，這個「編碼器加解碼器」的組合正確處理了延遲；換一個解碼器（播放函式庫實際使用的那一個）要重新確認，因為是否裁掉由解碼端決定。
- **解碼之後開頭多了一段、整段往後移時**，可能是編碼端沒有寫入正確的延遲資訊，也可能是解碼端沒有照它裁；換一個解碼器解同一個檔，分得出是哪一端（FFmpeg 內建 Vorbis 編碼器那個檔，用同一個 FFmpeg 解碼也多了 52 個取樣，差別出在編碼端）。用這種檔案預約播放，每一個聲音都會晚同一個量，量得出來就能補償，但換一個解碼器之後量又不同。
- **要讓兩段聲音接續播放而中間沒有空隙時**（gapless），開頭的延遲與結尾的補齊都要裁掉；只裁開頭，結尾補齊的那一段會在接縫處多出一小段。
