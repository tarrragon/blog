---
title: "起步：Cargo、變數、模組與相依設定"
date: 2026-12-25
description: "要建立第一個 Rust 專案，打開陌生的 Rust 專案想知道檔案各自的用途，或套件裝了卻找不到內容時，從這裡開始"
weight: 1
tags: ["rust", "cargo"]
---

本章說明 Rust 專案由哪些檔案組成、用 Cargo 執行與測試的方式、變數與運算式的寫法、模組與套件的劃分，以及相依的設定。

| 文章                                                                                                                       | 交付                                                                                         |
| -------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| [Cargo 與專案結構：建立、執行、測試與加入套件](/programming/rust/basic/01-basics/cargo-project/)                           | 設定檔與鎖定檔的分工、拆檔要宣告模組、測試的位置、版本範圍的寫法、從檔案判斷專案的種類與入口 |
| [變數與運算式：let、mut、遮蔽、區塊的值與整數型別](/programming/rust/basic/01-basics/variables-and-expressions/)           | 重新指定與遮蔽的差別、`if` 與區塊的值、結尾的分號、整數的轉換與溢位                          |
| [模組與 workspace：檔案的層級、公開範圍與拆成多個套件](/programming/rust/basic/01-basics/modules-and-workspace/)           | 模組與檔案的對應、公開範圍的寫法、workspace 的設定、選擇模組或套件的依據                     |
| [Cargo.toml 的相依設定：選用功能、測試專用的相依與要求的 Rust 版本](/programming/rust/basic/01-basics/cargo-dependencies/) | 選用功能沒有開啟的錯誤、只在測試開啟的功能、`rust-version` 的作用與檢查方法                  |
