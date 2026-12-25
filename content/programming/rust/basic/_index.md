---
title: "Rust 入門：Cargo、型別、所有權與借用"
breadcrumb: "入門"
date: 2026-12-25
description: "會寫 Dart 或 Flutter 而第一次讀寫 Rust，需要知道專案怎麼組成、型別怎麼宣告、值交出去之後變數為什麼不能再使用時，從這裡開始"
weight: 1
tags: ["rust", "dart"]
---

本系列寫給熟悉 Dart 或 Flutter、第一次寫 Rust 的工程師。每篇先用可以單獨執行的小程式說明一個概念，有合適的實例時再接一段磁碟監控程式的真實程式碼，並在讀者會套用 Dart 習慣而出錯的位置寫出對照。

## 章節

| 章節資料夾                                          | 文章                                                                                                                                                                                                                                                                                                                              |
| --------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [起步](/programming/rust/basic/01-basics/)          | [Cargo 與專案結構：建立、執行、測試與加入套件](/programming/rust/basic/01-basics/cargo-project/)                                                                                                                                                                                                                                  |
| [用型別表達資料](/programming/rust/basic/02-types/) | [struct 與 impl：欄位、方法與自動產生的行為](/programming/rust/basic/02-types/struct-impl/)、[enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/)                                                                                                                      |
| [所有權](/programming/rust/basic/03-ownership/)     | [所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數](/programming/rust/basic/03-ownership/move-copy-clone/)、[借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)、[&self、&mut self 與 self：方法對值的讀取、修改與取得](/programming/rust/basic/03-ownership/self-receivers/) |

所有權的三篇依序相接：借用處理移動之後不能再使用的限制，`self` 的寫法把借用的規則用在方法上。

## 教學寫作方向

- **範例**：每個小程式都是完整的程式，讀者可以整段貼進 `src/main.rs`。提交前把文章裡的程式碼抽出來重新編譯，錯誤訊息用編譯器的原文，並寫出 rustc 的版本；節錄時在開場說明省略了哪些部分。
- **基礎語法**：變數、函式與格式字串不另外成篇，在第一次用到的位置就地解釋。
- **磁碟監控程式只當案例**：理解範例需要的背景寫在文章裡，不要求讀者認識那個專案。它的開發紀錄在 disk-monitor 專案的 `docs/rust-notes/`；紀錄註明沒有發生錯誤、或錯誤是事後重現的，文章照實寫。
- **Dart 對照**：寫在行為不同而讀者會判斷錯誤的位置，對照的行為要用 Dart 實際執行過。
- **用詞**：Rust 的一方寫「值」，「物件」只用在 Dart；`enum` 的 variant 寫「情形」；attribute 寫「編譯指示」，因為「屬性」在 Dart 與 Flutter 的文章裡指 property，「標記語法」在術語探針裡被讀成 HTML 與 Markdown 那一類。

## Backlog

材料寫在前置條件欄，檔名都在 disk-monitor 專案的 `docs/rust-notes/`。

| 項目                                                                | 類型 | 前置條件                                                                                                                                                                                                             | 規模       |
| ------------------------------------------------------------------- | ---- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------- |
| Rust 與 Dart 的差異、什麼時候選 Rust                                | 主章 | 本表「trait；泛型…」「`Send`…」「條件編譯…」三列各至少完成一篇，比較時才有例子可以引用；動筆前先讀 `why-rust.md` 的〈何時選擇 Rust〉與 Go 模組 `concurrency-language-position.md` 的〈Go vs Rust〉，寫出跟它們的分工 | 1 篇（中） |
| `Cargo.toml` 的相依設定：選用功能與最低 Rust 版本                   | 主章 | 無（`cargo-features.md`、`minimum-rust-version.md`）；不寫「最低支援版本」，它會自動連到 backend 講行動 App 退場的同名卡                                                                                             | 1 篇（中） |
| 變數、`mut` 與運算式                                                | 主章 | 無；動筆前先確認已完成的文章就地解釋過哪些，只補沒有涵蓋的                                                                                                                                                           | 1 篇（中） |
| 模組與 workspace                                                    | 主章 | 無                                                                                                                                                                                                                   | 1 篇（中） |
| `String` 與 `&str`；生命週期 `'a` 標示回傳的參考借用自誰            | 主章 | 無（後者的材料是 `lifetime-elision.md`，錯誤是事後重現的）                                                                                                                                                           | 2 篇（中） |
| `Option` 與 `let else`（下一批）                                    | 主章 | 無；材料直接讀 disk-monitor 的 `crates/core/src/queries.rs` 與 `crates/core/src/event/history.rs`                                                                                                                    | 1 篇（中） |
| `Result` 與 `?`（下一批）                                           | 主章 | 錯誤分類的開發紀錄已寫進 `docs/rust-notes/`（disk-monitor 提交 `59dfc8e`、`dff7d30`）；寫完後從 Go 模組 `happy-path.md` 寫到 `?` 運算子的那一句連過來                                                                | 1 篇（中） |
| 集合與走訪：`Vec`、`VecDeque`、`HashMap` 與走訪方法的串接（下一批） | 主章 | 無；材料直接讀 `crates/core/src/event/history.rs`                                                                                                                                                                    | 1 篇（中） |
| 測試與假物件（下一批）                                              | 主章 | 偶發失敗的測試（`8e6f32c`）與假物件這兩份開發紀錄已寫進 `docs/rust-notes/`                                                                                                                                           | 1 篇（中） |
| trait；泛型；閉包與 `Arc<dyn Fn>`                                   | 主章 | 無（`trait-in-scope.md`、`generic-type-inference.md`、`unrelated-type-in-error.md`、`arc-dyn-fn.md`）；E0277 的通用讀法寫在 trait 篇，並決定 trait 要不要另建知識卡                                                  | 3 篇（大） |
| 用只包一個欄位的型別區分單位                                        | 主章 | 無；材料直接讀 `crates/core/src/timestamp.rs`                                                                                                                                                                        | 1 篇（中） |
| 內部可變性：`Cell`、`RefCell` 與 `Mutex` 讓欄位經由共享參考修改     | 主章 | 無；`struct-impl.md` 與 `self-receivers.md` 只提到這個例外，沒有說明用法                                                                                                                                             | 1 篇（中） |
| `Send` 與 `'static`；用事件或 channel 溝通；`Arc` 與 `Mutex`        | 主章 | 無（`send-and-static.md`、`arc-mutex-callback.md`）                                                                                                                                                                  | 3 篇（大） |
| 條件編譯；把 `unsafe` 包在安全的函式裡；serde 與 socket             | 主章 | 無（`wrap-unsafe.md`、`option-missing-field.md`）                                                                                                                                                                    | 3 篇（大） |
