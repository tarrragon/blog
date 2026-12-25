---
title: "執行緒：交出資料、傳送訊息與共用資料"
date: 2026-12-25
description: "Rust 的多執行緒程式要把工作放到另一個執行緒，遇到 Send 或 'static 的編譯錯誤，要停止背景執行緒，或要讓好幾個執行緒修改同一份資料時，從這裡開始"
weight: 6
tags: ["rust", "concurrency"]
---

本章說明資料怎麼交給另一個執行緒、執行緒之間怎麼傳送訊息、背景執行緒怎麼停止，以及怎麼共用同一份資料。前置知識是所有權的移動與借用，以及 `match` 與 `Result` 的寫法，分別在 [所有權](/programming/rust/basic/03-ownership/)、[用型別表達資料](/programming/rust/basic/02-types/) 與 [處理沒有值與失敗](/programming/rust/basic/04-absence-and-failure/) 這幾章。

| 文章                                                                                                             | 交付                                                                                                                                     |
| ---------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/)            | 執行緒的建立與等待、閉包取得所有權、在固定範圍內借用區域變數、`'static` 與 `Send` 各自排除的資料、泛型函式的條件寫法、錯誤代碼對應的條件 |
| [用 channel 在執行緒之間傳送資料：mpsc、接收結束的條件與等待上限](/programming/rust/basic/06-threads/channel/)   | 傳送與接收、傳送端釋放之後的結果、限制等待另一個執行緒的時間、接收方法的選擇依據                                                         |
| [停止背景執行緒並完成收尾：停止要求、recv_timeout 與 join](/programming/rust/basic/06-threads/stopping-threads/) | 定時工作的停止、用 `struct` 保存執行緒、多種停止來源的收尾流程、依工作有沒有等待選擇停止的寫法                                           |
| [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)                      | 共同持有與輪流修改的分工、`Sync`、解鎖的時機、死結、持有鎖時 panic 的處理、channel 與共用的選擇依據                                      |
