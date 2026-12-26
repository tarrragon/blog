---
title: "Rust：從 Dart 的使用經驗學 Cargo、型別、所有權與借用"
date: 2026-12-25
description: "熟悉 Dart 或 Flutter、要讀懂或開始寫 Rust 程式時，從這裡進入 Cargo、型別與集合、所有權與借用、錯誤處理、測試與執行緒的教學，以及資源歸還、程式關閉與 async 的進階內容"
weight: 5
tags: ["rust"]
---

本模組收錄 Rust 的教學系列。章節表與待辦記在各系列自己的 `_index.md`。

| weight | 系列                                     | 收錄                                                                                                                                                                      |
| ------ | ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1      | [Rust 入門](/programming/rust/basic/)    | Cargo 與相依設定、變數與運算式、模組與 workspace、`struct` 與 `enum`、集合、所有權的移動與借用、文字型別與生命週期、`Option` 與 `Result`、測試、執行緒、trait、泛型與閉包 |
| 2      | [Rust 進階](/programming/rust/advanced/) | 用 `Drop` 歸還資源、釋放順序、多執行緒程式與 `async` 伺服器的正常關閉、略過錯誤的條件、在 `async` 程式裡執行同步的工作、存取 SQLite 的套件                                |

用 Rust 寫 Python 擴充模組的內容在 [模組六：用 Rust 擴展 Python](/programming/python/advanced/06-rust-extensions/)，那裡只附一段語法速覽，所有權與借用的規則以本模組為準。
