---
title: "trait、泛型與閉包：同一段程式處理不同的型別"
date: 2026-12-26
description: "編譯器回報型別沒有實作某個 trait、方法存在卻找不到、無法推斷型別，或要把函式存進欄位時，從這裡開始"
weight: 7
tags: ["rust", "trait", "generics", "closure"]
---

本章說明怎麼讓同一段程式接受不同的型別，以及怎麼把一段程式當成值傳遞。三篇依序相接：泛型的條件用 trait 表達，閉包的型別也用 trait 描述。

| 文章                                                                                                | 交付                                                                                             |
| --------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| [trait：讓不同的型別提供相同的方法](/programming/rust/basic/07-traits-and-closures/traits/)         | 宣告與實作、方法要匯入 trait 才能使用、E0277 的讀法、`impl Trait` 與 `dyn Trait` 的選擇          |
| [泛型：型別參數、條件與推斷](/programming/rust/basic/07-traits-and-closures/generics/)              | 型別參數的條件、編譯器無法推斷時的寫法、`impl AsRef<Path>` 這類寬鬆的參數、與 Dart 的 `T` 的差別 |
| [閉包：捕捉變數、Fn 的三種條件與存進欄位](/programming/rust/basic/07-traits-and-closures/closures/) | `move`、`Fn`／`FnMut`／`FnOnce` 的差別、回傳與保存閉包、`Arc<dyn Fn>` 的案例                     |
