---
title: "處理沒有值與失敗：Option、Result 與 ?"
date: 2026-12-25
description: "要決定函式沒有結果或可能失敗時該回傳什麼，或看不懂 unwrap、? 與 let else 的寫法時，從這裡開始"
weight: 4
tags: ["rust", "error-handling"]
---

本章說明 Rust 怎麼表示與處理沒有值和失敗。`Option` 不說明原因，`Result` 帶著錯誤；各篇都建立在 `enum` 與 `match` 上。

| 文章                                                                                                                               | 交付                                                                                |
| ---------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| [Option 與 let else：取值、預設值與提早離開](/programming/rust/basic/04-absence-and-failure/option-let-else/)                      | 取值與給預設值的方法、`unwrap` 的行為、`?` 與 `let else` 的分工、取值對所有權的影響 |
| [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/)                              | 用 `?` 往外傳、依 `ErrorKind` 分開處理、把不同失敗混成一種的後果                    |
| [把不同來源的錯誤合成一種型別：From、map_err 與 Box dyn Error](/programming/rust/basic/04-absence-and-failure/custom-error-types/) | 自己宣告錯誤型別、同一種來源分成不同情形、依呼叫端的用途選擇錯誤型別                |
| [thiserror 與 anyhow：錯誤型別的產生與錯誤的說明](/programming/rust/basic/04-absence-and-failure/thiserror-and-anyhow/)            | 產生錯誤型別的實作、替錯誤加上說明並保留成因、成因重複印出的情形、兩個套件的選擇    |
