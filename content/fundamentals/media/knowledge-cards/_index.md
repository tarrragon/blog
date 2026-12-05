---
title: "媒體的知識卡片"
date: 2026-12-05
description: "讀媒體模組各篇或播放函式庫的文件時碰到音訊幀、緩衝區、混音器、輸出延遲、排程抖動、音訊時鐘、預約播放、提前預約、起音偵測、編碼格式、容器格式、有損與無損、編碼器延遲、整段與串流解碼、均方根誤差這類術語，要查它的定義、在播放管線裡的位置與判斷方式時"
weight: 99
tags: ["fundamentals", "media", "knowledge-cards"]
---

這個資料夾收錄媒體模組各章反覆用到的術語，一張卡一個術語：定義、它在播放管線或檔案格式裡的位置、什麼情形下它成為判讀重點、判斷的條件，以及名字相近的概念各自指什麼。各篇文章在術語第一次出現的位置連到卡，正文只寫它在那一篇論證裡的作用。取樣率與位元深度的卡在 [家用音響的知識卡片](/til/audio/knowledge-cards/)，本模組連過去，不另建一張。

## 卡片索引

### 資料與播放管線

| 卡片                                                                              | 核心內容                                                                             |
| --------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| [Audio Frame（音訊幀）](/fundamentals/media/knowledge-cards/audio-frame/)         | 同一時刻各聲道各一個取樣；frame 數除以取樣率是時間，交錯與非交錯是它在記憶體裡的排法 |
| [Audio Buffer（音訊緩衝區）](/fundamentals/media/knowledge-cards/audio-buffer/)   | 播放管線一次處理的一段 frame；大小同時決定時間粒度、延遲與斷音的機率                 |
| [Audio Mixer（音訊混音器）](/fundamentals/media/knowledge-cards/audio-mixer/)     | 把所有正在播的聲音加總成一路輸出的元件，播放函式庫控制得到的最後一層                 |
| [Output Latency（輸出延遲）](/fundamentals/media/knowledge-cards/output-latency/) | 聲音離開混音器到喇叭發聲的時間，設定不變時每次相同、可以補償；各 API 回報的段落不同  |

### 時間與排程

| 卡片                                                                                                                | 核心內容                                                                                |
| ------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| [Scheduling Jitter（排程抖動）](/fundamentals/media/knowledge-cards/scheduling-jitter/)                             | 預定的工作實際執行的時刻每次偏離不同的量，補償不了；跟後端的 Jitter、DAC 的時脈抖動不同 |
| [Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/)                                         | 以裝置處理的取樣量計時的時鐘，以緩衝區為單位前進，裝置停止時跟著停                      |
| [Sample-Accurate Scheduling（取樣精確的預約播放）](/fundamentals/media/knowledge-cards/sample-accurate-scheduling/) | 以音訊時鐘預約時刻、由混音器決定起點，排程抖動與緩衝區量化都不進到聲音的起點            |
| [Lookahead Scheduling（提前預約排程）](/fundamentals/media/knowledge-cards/lookahead-scheduling/)                   | 計時器定期把接下來一段時間的聲音預約出去；提前量要大於計時器間隔、時鐘粒度與停頓        |

### 量測

| 卡片                                                                                | 核心內容                                                                 |
| ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| [Onset Detection（起音偵測）](/fundamentals/media/knowledge-cards/onset-detection/) | 從聲音資料找出每個聲音開始的時刻；量測用的測試聲音要讓偵測方法不移動起點 |
| [RMS Error（均方根誤差）](/fundamentals/media/knowledge-cards/rms-error/)           | 兩段對齊的取樣逐項相減的均方根，量有損編碼的波形差異，不等於聽感         |

### 檔案格式

| 卡片                                                                                                                            | 核心內容                                                                 |
| ------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| [Codec（編碼格式）](/fundamentals/media/knowledge-cards/codec/)                                                                 | 資料怎麼編、怎麼還原的規則；格式與編碼器實作是兩件事                     |
| [Container Format（容器格式）](/fundamentals/media/knowledge-cards/container-format/)                                           | 編好的資料怎麼分段、標時間、放進檔案；副檔名反映容器，不一定反映編碼格式 |
| [Lossless and Lossy Compression（無損與有損壓縮）](/fundamentals/media/knowledge-cards/lossless-and-lossy-compression/)         | 還原結果是否逐取樣相同；無損的壓縮率看訊號，有損的大小看參數             |
| [Encoder Delay（編碼器延遲）](/fundamentals/media/knowledge-cards/encoder-delay/)                                               | 有損編碼器在開頭多產生的取樣，記在容器或檔頭，由解碼端裁掉               |
| [Full Decode and Streaming Decode（整段解碼與串流解碼）](/fundamentals/media/knowledge-cards/full-decode-and-streaming-decode/) | 解碼在載入時還是播放時發生；在一條解碼路徑上量到的精度只適用於同一條路徑 |
