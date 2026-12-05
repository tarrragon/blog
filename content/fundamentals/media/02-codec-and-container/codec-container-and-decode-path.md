---
title: "音訊檔案格式的組成與解碼路徑：編碼格式與容器格式、有損與無損、encoder delay，以及函式庫依格式選擇的解碼方式"
date: 2026-12-05
description: "WAV、FLAC、Ogg Vorbis、Ogg Opus 各由哪一種編碼格式與容器格式組成，編碼器實作不同時結果的差別，有損與無損在檔案大小與波形誤差上的差別，編碼器在開頭多產生的取樣怎麼被記錄與裁掉，播放函式庫依容器格式裡的內容把同一個副檔名分到不同的解碼路徑，以及選格式時解碼路徑、解碼後的起點與長度、檔案大小與音質三項的先後"
weight: 1
tags: ["fundamentals", "media", "audio", "codec"]
---

這篇整理選音訊檔案格式時要分開看的幾件事：一個檔案格式由編碼格式與容器格式兩層組成，WAV、FLAC、Ogg Vorbis、Ogg Opus 各是哪兩層的組合，以及同一個編碼格式換一個編碼器實作時結果為什麼不同；有損與無損在檔案大小與解碼後的波形上差多少；有損編碼器在開頭多產生的取樣記在哪裡、由誰裁掉，沒裁掉時起點怎麼移動；播放函式庫怎麼依容器格式裡的內容把同一個副檔名分到不同的解碼路徑，以 flutter_soloud 5.5.0 的原始碼為例；最後是在時間精度要求高的 App 裡選取樣音檔的格式時，解碼路徑有沒有量過、解碼後的起點與長度、檔案大小與音質這三項為什麼要依序確認。例子的數字來自一組 3 秒合成音的編碼實驗，編碼與比對的步驟在 [用 oggenc 與 ffmpeg 編碼音訊取樣，並比對解碼之後的起音位置、長度與 RMS 誤差](/fundamentals/media/02-codec-and-container/hands-on/encode-and-check-onset-alignment/)。預約播放本身的誤差來源在 [音訊播放的時間誤差](/fundamentals/media/03-playback-and-clock/playback-timing-errors-and-scheduled-playback/)。編碼格式內部的壓縮原理、專利與授權，這篇沒有寫。

## 檔案格式的兩層：編碼格式與容器格式

一個音訊檔案由兩層組成。[Codec（編碼格式）](/fundamentals/media/knowledge-cards/codec/) 規定聲音資料怎麼編成位元、怎麼還原；[Container Format（容器格式）](/fundamentals/media/knowledge-cards/container-format/) 規定編好的資料怎麼分段、標上時間、放進檔案。副檔名通常只標示容器格式那一層：

| 常見的叫法 | 容器格式               | 編碼格式           | 解碼後跟原始資料比 |
| ---------- | ---------------------- | ------------------ | ------------------ |
| WAV        | RIFF（`.wav`）         | 多半是未壓縮的 PCM | 相同（未壓縮）     |
| FLAC       | 原生 FLAC（`.flac`）   | FLAC               | 相同（無損）       |
| Ogg FLAC   | Ogg（`.oga`、`.ogg`）  | FLAC               | 相同（無損）       |
| Ogg Vorbis | Ogg（`.ogg`）          | Vorbis             | 不同（有損）       |
| Ogg Opus   | Ogg（`.opus`、`.ogg`） | Opus               | 不同（有損）       |

同樣是 `.ogg`，裡面可能是 Vorbis、Opus 或 FLAC；同樣是 FLAC 編碼的資料，可以是原生 FLAC 檔，也可以裝在 Ogg 裡。播放端要分辨的時候，讀的是 Ogg 裡第一個封包的開頭：Vorbis 的識別檔頭、`OpusHead`，或 `0x7F` 加 `FLAC`。所以選格式時，容器格式與編碼格式要一起寫出來，只寫「Ogg」還沒有決定編碼格式。

編碼格式之下還有一層實作。同一個格式可以由不同的編碼器產生：Vorbis 有參考實作 libvorbis（vorbis-tools 的 `oggenc` 用它），FFmpeg 另有一個內建、被標成實驗性、只接受雙聲道的 Vorbis 編碼器。下一節那組 3 秒合成音的編碼實驗裡，oggenc 編的檔解碼之後長度跟原檔相同，FFmpeg 內建編碼器編的檔解碼之後多了 52 個取樣（〈編碼器在開頭多產生的取樣〉那一節）。所以一次編碼要記下編碼器的名稱、版本與參數，只記格式名，別人重做出來的檔案可能不同。

## 有損與無損：檔案大小與解碼後的誤差

[Lossless and Lossy Compression（無損與有損壓縮）](/fundamentals/media/knowledge-cards/lossless-and-lossy-compression/) 的差別在解碼之後的資料：無損格式逐取樣還原原始資料，有損格式允許誤差、換到小很多的檔案。一段 3 秒、44.1 kHz 單聲道、16 位元的合成音（196 Hz 加三個泛音、指數衰減、加上一層持續的 ±0.01 均勻雜訊），在 2026 年 12 月用 [Homebrew](/llm/knowledge-cards/homebrew/) 的 FFmpeg 8.1.1 與 vorbis-tools 1.4.3 編碼，結果如下：

| 格式與參數                     | 大小     | 解碼後的長度（取樣） | 跟原檔的比對                                                     |
| ------------------------------ | -------- | -------------------- | ---------------------------------------------------------------- |
| WAV（PCM 16 位元）             | 264678 B | 132300               | 原檔                                                             |
| FLAC（FFmpeg）                 | 177215 B | 132300               | 逐取樣相同                                                       |
| Opus 64 kbps（FFmpeg libopus） | 25078 B  | 132300               | 起點對齊沒有結論（解碼時重新取樣到 44.1 kHz，沒有做互相關）      |
| Ogg Vorbis `-q 3`（oggenc）    | 29663 B  | 132300               | 互相關（cross-correlation）偏移 0，RMS 誤差約 203（16 位元刻度） |
| Ogg Vorbis `-q 5`（oggenc）    | 35408 B  | 132300               | 互相關偏移 0，RMS 誤差約 143                                     |

「互相關偏移」是把解碼結果前後移動、找出跟原檔最相似的位置，0 代表整段沒有平移。Opus 那一列用的是門檻法（找第一個超過約 −30 dBFS 的取樣），解碼結果的起點比原檔早 1 個取樣；Opus 解碼時從 48 kHz 重新取樣回 44.1 kHz，重新取樣與編碼都會移動穿越門檻的位置，所以這 1 個取樣分不出是整段平移還是波形改變。[RMS Error（均方根誤差）](/fundamentals/media/knowledge-cards/rms-error/) 量的是波形的數值差：品質參數從 3 調到 5，誤差少了約三成，檔案大了約兩成。這個數字不等於聽感，有損編碼器依聽覺模型把誤差分配在不容易聽出來的頻段與時段；它的用途是比較同一段訊號在不同參數下的差距。

這段測試訊號有兩個限制，讀這張表時要一起看。訊號的峰值超過滿刻度，轉成 16 位元時有 2170 個取樣被削波（clipping）；雜訊從頭到尾都在、不隨聲音衰減，依無損壓縮的機制推論，這會讓 FLAC 的壓縮率比真實的樂器取樣音檔差（沒有拿真實的取樣音檔量）。所以表裡的大小比例與 RMS 只適用於這一段訊號，換成真實的取樣音檔時要重新量。

## 編碼器在開頭多產生的取樣

有損編碼器以重疊的區塊處理聲音，第一個區塊之前要先預熱，輸出的開頭因此比原始聲音多出一段，結尾則補到填滿最後一個區塊。這段多出的取樣是 [Encoder Delay（編碼器延遲）](/fundamentals/media/knowledge-cards/encoder-delay/)。各格式把它記在容器格式或檔頭裡，由解碼端照著裁掉：Ogg Opus 的 `OpusHead` 有 pre-skip 欄位（以 48 kHz 計的取樣數）；Vorbis 的解碼器本來就不輸出第一個封包的資料，Ogg Vorbis 另外靠第一個音訊頁與最後一頁的 granule position 標出要丟掉的開頭與結尾；AAC 與 MP3 各有自己的慣例與標頭。

編碼端寫入延遲資訊，解碼端決定是否照它裁掉，所以起點是否移動，要對「編碼器加解碼器」這個組合量了才確定。上面那張表裡，oggenc 編的 Vorbis 用 FFmpeg 解碼，長度跟原檔相同、互相關偏移是 0，代表這個組合把開頭與結尾都裁對了。同一段音改用 FFmpeg 內建的 Vorbis 編碼器（加上 `-ac 2` 轉成雙聲道才編得出來），用同一個 FFmpeg 解碼之後是 132352 個取樣，多了 52 個；解碼器相同而結果不同，代表差別出在這個編碼器寫入的延遲資訊。這個檔案沒有再量起點的偏移。

解碼結果的開頭多了 N 個取樣時，每一個以這個檔案預約的聲音都晚 N 個取樣出現。量得出來就能補償，但換一個解碼器（從 FFmpeg 換成播放函式庫內建的那一個）時，N 可能不同，要重新確認。

## 播放函式庫依格式選擇的解碼路徑

播放函式庫拿到一個檔案時，依容器格式與編碼格式決定交給哪一個解碼器、解成什麼樣的資料結構。這個分流決定了在一種格式上量到的播放行為，能不能沿用到另一種格式。

以 Flutter 的音訊套件 flutter_soloud 為例。它底層包了 C++ 的音訊引擎 SoLoud，SoLoud 再經由 miniaudio 跟作業系統的音訊 API 交換資料；dr_flac、dr_wav、stb_vorbis 是 SoLoud 內建的單檔解碼器。所以下面有兩個擁有者：SoLoud 的類別，以及 flutter_soloud 自己另外加上的解碼器。flutter_soloud 5.5.0 的原始碼（`src/player.cpp`）在兩處做這個判斷：從檔案載入（`loadFile`）與從記憶體載入（`Player::decodeMem`）。從檔案載入時，判斷的順序是：

1. 先依載入模式交給 SoLoud 的類別：預設的 `LoadMode.memory` 交給 `Wav`，在載入時整段解碼；`LoadMode.disk` 交給 `WavStream`，播放時一段一段解碼。這兩個類別處理 WAV、原生 FLAC、Ogg Vorbis 與 MP3：原生 FLAC 由 dr_flac 解碼，Ogg Vorbis 由 stb_vorbis 解碼，MP3 由 dr_mp3 解碼，WAV 由 dr_wav 讀出 PCM。SoLoud 自己的解碼器都認不得時，`Wav` 改交給作業系統的解碼器（M4A、MP4、AAC、AC-3、ALAC 這類），這條路依平台而不同。
2. SoLoud 的類別載入失敗時，才讀檔頭：開頭是 `OggS`、而 `isOggXiphBytes` 判定是 Ogg Opus 或 Ogg 封裝的 FLAC（它逐頁掃描 Ogg 的封包，開頭是 `OpusHead`，或是 `0x7F` 加 `FLAC`、而 offset 9 是 `fLaC`），就交給 `decodeOggXiphBufferStream`。它的註解寫「Decode a whole Ogg Opus/FLAC file into a PRESERVED BufferStream」，也就是由 flutter_soloud 自己的解碼器整段解成另一種資料結構；Opus 的 pre-skip 在 `src/audiobuffer/opus_stream_decoder.cpp` 處理，讀 `OpusHead` 的 pre-skip，依解碼的取樣率換算成要跳過的取樣數。

所以同一個格式走哪條路，同時取決於格式與載入模式（[Full Decode and Streaming Decode（整段解碼與串流解碼）](/fundamentals/media/knowledge-cards/full-decode-and-streaming-decode/)）：預設的 memory 模式下，WAV、原生 FLAC、Ogg Vorbis、MP3 經 `Wav` 整段解碼；disk 模式下，這幾種改經 `WavStream` 串流解碼；Ogg Opus 與 Ogg FLAC 經 `decodeOggXiphBufferStream` 整段解碼；M4A、AAC 這類交給作業系統的解碼器，每個平台是不同的解碼器。另外，音檔的取樣率跟引擎的取樣率不同時，混音器在播放時重新取樣（SoLoud 預設用線性內插），這也是路徑的一部分。一個 Flutter 練習 App 在 macOS 上量過 flutter_soloud 預約播放的精度（量法與結果在 [flutter_soloud 預約播放的起音誤差量測（macOS）](/programming/flutter/hands-on/flutter-soloud-scheduled-playback-timing/)），量測用的 click 是 WAV、以 `loadMem` 經 `Wav` 載入，click 的取樣率跟引擎同為 44.1 kHz，所以「起點逐取樣對齊」這個結論成立的範圍是 `Wav` 那一條路徑、而且不經重新取樣；`WavStream`、`decodeOggXiphBufferStream`、作業系統的解碼器，以及取樣率跟引擎不同的音檔，都沒有量過。

同一條路徑上的格式，還差一個解碼器。WAV 不經解碼，原生 FLAC 是無損，解碼結果跟原始資料逐取樣相同。Ogg Vorbis 經 stb_vorbis 解碼之後的起點，取決於 stb_vorbis 是否照 granule position 裁掉開頭；確定的方法是用 stb_vorbis 解碼之後跟原檔做互相關。〈編碼器在開頭多產生的取樣〉那一節用 FFmpeg 解碼量到的偏移 0，代表 oggenc 寫入的延遲資訊正確，stb_vorbis 是否照著裁要另外量。

## 選格式時三項確認的先後：解碼路徑、解碼後的起點與長度、檔案大小與音質

在節拍器、節奏遊戲這類時間精度要求高的 App 裡選取樣音檔的格式，要確認的三件事有先後：後一項的結論，只在前一項成立時才有意義。

第一項是格式在目標函式庫裡、以 App 實際用的載入方式（flutter_soloud 是 `LoadMode.memory` 或 `disk`）走哪一條解碼路徑，那條路徑的播放精度有沒有量過；交給作業系統解碼器的格式，要在每一個目標平台各算一次，音檔的取樣率跟引擎不同時也算另一條路徑。走到沒量過的路徑時，檔案再小也要先量；量的方法跟原本那條路徑相同，換掉的只有載入的檔案。第二項是解碼之後的起點與長度：用目標函式庫實際使用的解碼器確認開頭有沒有多出取樣；做不到時，至少確認編碼器寫入的延遲資訊正確（用另一個照規格裁的解碼器解碼比對），這時解碼器那一半還沒有確認。第三項才是檔案大小與音質：在前兩項都成立的格式之間，用 RMS 比較誤差的量級，再用音量對齊的盲聽（[ABX Test（ABX 測試）](/til/audio/knowledge-cards/abx-test/)）確認聽不出差別。檔案大小影響的是安裝包與下載量；以整段解碼載入之後，記憶體裡放的是解碼後的 PCM，佔用量跟原本是哪一種格式無關，有損格式還多花載入時的解碼時間。另一種做法是發佈時放壓縮檔、第一次啟動時自己解成 WAV 存起來，第二項就只剩一個解碼器要確認。

上面量過預約精度的那個 Flutter 練習 App，取樣音檔最後選了 Ogg Vorbis 單聲道、oggenc 品質 5。三項的狀態是：Ogg Vorbis 以預設的 memory 模式載入時，跟量過的 WAV 走同一條 `Wav` 路徑；第二項只做了編碼器那一半，oggenc 加 FFmpeg 的組合起點偏移 0、長度不變，stb_vorbis 解碼後的起點還沒量；在那段測試訊號上，檔案大小約是 FLAC 的五分之一（真實取樣音檔的比例沒有量），RMS 比品質 3 小。代價是開發機要多裝 vorbis-tools，因為那台機器上 Homebrew 的 FFmpeg 沒有連結 libvorbis，內建的 Vorbis 編碼器又只接受雙聲道。Ogg Opus 檔案更小，但它走的是沒量過的路徑，要改用它，得先在目標平台上量那條路徑的預約精度。
