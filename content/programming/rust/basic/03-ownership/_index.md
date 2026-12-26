---
title: "所有權：移動、借用與方法的 self"
date: 2026-12-25
description: "編譯器回報變數已經移動、無法借用成可變，要求標示生命週期、需要 String 卻得到 &str，或要決定函式與方法的參數該不該加上 & 時，從這裡開始"
weight: 3
tags: ["rust", "ownership"]
---

本章說明 Rust 的值由誰負責釋放，以及怎麼使用一個值而不取得它的所有權。移動、借用與 `self` 三篇依序相接，文字型別、生命週期與內部可變性用到借用的規則，接在後面讀。

| 文章                                                                                                                  | 交付                                                                                |
| --------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| [所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數](/programming/rust/basic/03-ownership/move-copy-clone/)        | 指定與傳參數之後原本的變數能否使用、值何時釋放、複製的成本、實作 `Copy` 的條件      |
| [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)                   | 兩種參考能否同時存在、借用在哪一行結束、參數型別的選擇                              |
| [&self、&mut self 與 self：方法對值的讀取、修改與取得](/programming/rust/basic/03-ownership/self-receivers/)          | 三種寫法各允許做的事、改變寫法後呼叫端要修改的位置、依方法的操作選擇寫法            |
| [String 與 &str：擁有的文字、借用的文字與位元組位置](/programming/rust/basic/03-ownership/string-and-str/)            | 兩種文字型別的差別與轉換、借用暫時的 `String`、以位元組計算的長度、參數與欄位的選擇 |
| [生命週期：回傳的參考借用自哪個參數](/programming/rust/basic/03-ownership/lifetimes/)                                 | `'a` 的意思、可以省略的情形、標示太寬的影響、`struct` 存放參考                      |
| [內部可變性：用 Cell 與 RefCell 在 &self 的方法裡修改欄位](/programming/rust/basic/03-ownership/interior-mutability/) | 只有 `&self` 時修改欄位、執行時的借用檢查與 panic、只設定一次的值、使用的依據       |
