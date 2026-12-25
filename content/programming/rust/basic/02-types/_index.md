---
title: "用型別表達資料：struct、enum 與 match"
date: 2026-12-25
description: "要在 Rust 宣告自己的型別，或看不懂 impl、derive 與 match 的寫法時，從這裡開始"
weight: 2
tags: ["rust", "type-system"]
---

本章說明 Rust 的兩種自訂型別：欄位同時存在的 `struct`，以及幾種情形只發生一種的 `enum`。

| 文章                                                                                                            | 交付                                                                                                   |
| --------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| [struct 與 impl：欄位、方法與自動產生的行為](/programming/rust/basic/02-types/struct-impl/)                     | 欄位與方法分開宣告、可變與否由變數決定、欄位的公開範圍、用 derive 取得行為                             |
| [enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/) | 列舉各種情形、漏寫時的編譯錯誤、`Option` 與 `Result` 是用 `enum` 宣告的型別、`struct` 與 `enum` 的選擇 |
