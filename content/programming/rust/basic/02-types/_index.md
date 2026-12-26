---
title: "用型別表達資料：struct、enum、match 與集合"
date: 2026-12-25
description: "要在 Rust 宣告自己的型別、選擇集合、排序或從文字讀回數字，或看不懂 impl、derive、match 與迭代器的寫法時，從這裡開始"
weight: 2
tags: ["rust", "type-system"]
---

本章說明 Rust 的兩種自訂型別：欄位同時存在的 `struct`，以及幾種情形只發生一種的 `enum`；另外說明標準函式庫的集合，用只包一個欄位的型別區分單位，以及值的比較、排序與固定格式的文字。集合那一篇用到所有權與借用的規則。

| 文章                                                                                                                                         | 交付                                                                                                   |
| -------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| [struct 與 impl：欄位、方法與自動產生的行為](/programming/rust/basic/02-types/struct-impl/)                                                  | 欄位與方法分開宣告、可變與否由變數決定、欄位的公開範圍、用 derive 取得行為                             |
| [enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/)                              | 列舉各種情形、漏寫時的編譯錯誤、`Option` 與 `Result` 是用 `enum` 宣告的型別、`struct` 與 `enum` 的選擇 |
| [集合與走訪：Vec、VecDeque、HashMap 與迭代器](/programming/rust/basic/02-types/collections-iteration/)                                       | 依存取方式選集合、走訪時借用或取走元素、迭代器方法的執行時機、累計每個鍵的數值                         |
| [用只包一個欄位的型別區分單位](/programming/rust/basic/02-types/newtype-units/)                                                              | 傳錯單位變成編譯錯誤、替新型別補上運算、用不公開的欄位保證內容合理、哪些數字值得包                     |
| [比較、排序與固定格式的文字：derive(Ord) 的欄位順序、max_by_key 與 parse 接受的內容](/programming/rust/basic/02-types/ordering-and-parsing/) | 欄位順序決定排序、文字與數字的順序怎麼一致、小數的排序、相同的鍵取哪一個、先檢查格式再轉換             |
