---
title: "與系統互動：條件編譯、unsafe 與 serde"
date: 2026-12-26
description: "要讓同一支程式支援不同的作業系統、呼叫 C 寫的函式，或把資料轉成 JSON 與另一支程式交換時，從這裡開始"
weight: 8
tags: ["rust", "unsafe", "serde", "conditional-compilation"]
---

本章說明 Rust 程式與外面互動的部分：不同的作業系統、C 寫的函式，以及其他程式送來的資料。共同的做法是把編譯器無法檢查的部分集中在少數位置，其他程式只使用檢查過的結果。

| 文章                                                                                                                          | 交付                                                                                             |
| ----------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| [條件編譯：讓同一支程式支援不同的作業系統](/programming/rust/basic/08-system-and-data/conditional-compilation/)               | `#[cfg]` 與 `cfg!` 的差別、每個系統一個模組的寫法、只在特定系統加入的套件、檢查其他系統能否編譯  |
| [unsafe：把呼叫 C 函式的部分包在安全的函式裡](/programming/rust/basic/08-system-and-data/wrapping-unsafe/)                    | `unsafe` 允許與不允許的事、安全的函式要負責的條件、SAFETY 註解、指標指向已釋放內容的錯誤         |
| [serde 與一行一則訊息的連線：JSON 的讀寫、缺少的欄位與長度上限](/programming/rust/basic/08-system-and-data/serde-and-socket/) | 用 `derive` 讀寫 JSON、`Option` 欄位缺少時不報錯、用 socket 傳送訊息的格式、對方不照規定時的處理 |
