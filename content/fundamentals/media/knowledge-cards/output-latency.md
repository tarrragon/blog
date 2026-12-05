---
title: "Output Latency（輸出延遲）"
date: 2026-12-05
description: "畫面跟聲音對不齊、要補償固定的延遲，或讀到 getOutputLatency、kAudioDevicePropertyLatency 這類 API 回傳的值，要判斷這個值涵蓋輸出路徑的哪幾段、能不能拿來補償時"
weight: 4
tags: ["fundamentals", "media", "audio", "latency", "knowledge-cards"]
---

輸出延遲（output latency）是一段聲音離開播放函式庫的 [Audio Mixer（音訊混音器）](/fundamentals/media/knowledge-cards/audio-mixer/)，到喇叭實際發出聲音之間的時間。這段路徑依序經過函式庫自己的 [Audio Buffer（音訊緩衝區）](/fundamentals/media/knowledge-cards/audio-buffer/)、作業系統的音訊服務與驅動層的緩衝、裝置內部的處理，以及 DAC 與喇叭；每一段各自佔一段時間，在同一個裝置、同一組設定下，每一次大致相同。

## 跟其他概念的關係

輸出延遲跟 [Scheduling Jitter（排程抖動）](/fundamentals/media/knowledge-cards/scheduling-jitter/) 的分界在每一次是否相同：輸出延遲在設定不變時每次相同，量一次之後可以在程式裡補償，例如畫面提早顯示同樣的時間；排程抖動每次不同，補償不了。

輸出延遲接在 [Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/) 之後：音訊時鐘記錄混音器產出資料的進度，聲音被聽到的時刻是音訊時鐘的時刻加上輸出延遲。

各平台與函式庫回報的延遲，涵蓋的段落不同：

- macOS Core Audio 的 `kAudioDevicePropertyLatency` 是裝置的延遲（以 frame 計），文件寫明串流另有 `kAudioStreamPropertyLatency`，兩者相加才是那個串流的總延遲；緩衝區大小（`kAudioDevicePropertyBufferFrameSize`）與安全餘裕（`kAudioDevicePropertySafetyOffset`）是另外的屬性。
- flutter_soloud 5.5.0 分成兩個值：`getOutputLatency` 是函式庫自己的部分（render-ahead 環狀緩衝區的深度加一個裝置 period），沒有啟用 render-ahead 時是 0；`getHardwareOutputLatency` 是函式庫以外的部分（作業系統的音訊管線、HAL 與 DSP、DAC），文件建議把兩者相加當成總延遲。

## 可觀察訊號與例子

2026 年 12 月在 Mac16,10（Apple M4）、macOS 15.3.1 上輸出到系統預設的內建喇叭時，flutter_soloud 5.5.0 的 `getHardwareOutputLatency` 回報 4.898 ms，初始化之後立刻讀與 500 ms 之後再讀都相同；`getOutputLatency` 為 0，因為沒有啟用 render-ahead。這個 4.898 ms 是作業系統回報的數字，它跟實際發聲的落差沒有用錄音驗證。〔[macOS 的多重輸出裝置](/til/audio/macos-multi-output-device/)〕在同型號的 Mac 上把 Core Audio 的裝置延遲、串流延遲、安全餘裕與緩衝區大小四個屬性相加，讀到內建揚聲器約 11.5 ms；`getHardwareOutputLatency` 涵蓋哪幾個屬性，文件沒有寫，兩個數字的差可能來自相加的範圍不同（推論，沒有比對）。

換成藍牙耳機時，輸出路徑多了編碼、無線傳輸與耳機端的緩衝，每一段都加進輸出延遲（藍牙那一段的編碼見 [Bluetooth Audio Codec（藍牙的音訊編碼格式）](/til/audio/knowledge-cards/bluetooth-audio-codec/)）；換裝置之後要重新讀取。

## 判斷條件與後果

- **要讓畫面跟聲音同時出現時**，畫面的時刻以音訊時鐘的預約時刻加上輸出延遲計算；只用預約時刻，畫面會比聲音早一個輸出延遲。這個時刻在音訊時鐘上，畫面依的是系統時鐘，換算的做法在 [Audio Clock（音訊時鐘）](/fundamentals/media/knowledge-cards/audio-clock/) 卡。
- **讀到的延遲值是 0 時**，先確認那個 API 涵蓋哪幾段：可能是那一段確實沒有延遲（flutter_soloud 沒有啟用 render-ahead 時的 `getOutputLatency`），也可能是平台不支援回報（文件寫明不支援時回傳 0）；兩種情形讀到的值相同，補償的結果不同。
- **要知道實際的延遲時**，API 回報的值是作業系統的宣告，準確度依平台與驅動而定；用錄音迴路比對預約時刻與實際發聲，才量得到包含喇叭在內的實際值。
- **使用者換了輸出裝置時**（內建喇叭換成耳機或藍牙），延遲跟著改變，補償的值要在換裝置之後重新讀取；Web Audio 的規格也寫明 `outputLatency` 在播放期間可能改變、要經常重讀，無線輸出最常碰到這種情形。
