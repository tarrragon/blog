---
title: "SQLite Hands-on 操作路線"
date: 2026-05-21
description: "SQLite local file lab、backup / restore drill、每日備份與每週還原檢查的排程腳本、WAL busy reproduction、migration fixture、D1 / Turso preview、換機搬遷演練、Litestream 還原內容驗證的操作型章節設計"
tags: ["backend", "database", "sqlite", "hands-on"]
---

SQLite hands-on 操作路線的核心責任是把單檔正式狀態轉成可演練流程。這一層對齊 LLM `hands-on/`：讀者能建立一個 SQLite 檔案、製造 WAL / lock 訊號、跑 backup / restore、套 migration，並知道何時該升級到 server SQL 或 edge SQLite。

## 章節列表

| 章節                                                                    | 主題                                                                                                                                           | 產出 artifact                                                 |
| ----------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------- |
| [Local file quickstart](local-file-quickstart/)                         | 建立 `.db`、schema、seed data、basic query                                                                                                     | database file、schema version、query sample                   |
| [Backup restore drill](backup-restore-drill/)                           | `.backup` / `VACUUM INTO` / restore validation                                                                                                 | backup file、restore record、validation query                 |
| [WAL busy reproduction](wal-busy-reproduction/)                         | long transaction、`SQLITE_BUSY`、checkpoint growth                                                                                             | busy error sample、WAL size evidence                          |
| [Migration fixture lab](migration-fixture-lab/)                         | `user_version`、table rebuild、fixture snapshot                                                                                                | migration log、fixture DB、rollback note                      |
| [D1 / Turso preview lab](d1-turso-preview-lab/)                         | local SQLite 到 edge SQLite product 的 compatibility preview                                                                                   | export / import note、compatibility gap                       |
| [換機搬遷演練](host-migration-drill/)                                   | Litestream sidecar 容器、停止順序、`litestream restore`、UID 對齊、舊主機複製沒停用時的 replica                                                | 停止前後的筆數、restore 驗證、兩台寫同一個 replica 的日誌     |
| [每日備份與每週還原檢查的排程腳本](scheduled-backup-and-restore-check/) | `.backup` 之後的驗證、送到 NAS、本機與 NAS 的輪替、從 NAS 與 Litestream replica 還原檢查、cron 的 `PATH`、失敗的信與心跳、腳本降低與帶進的成本 | 備份腳本與還原檢查腳本、各種 `FAIL` 的輸出、cron 寄出的信     |
| [Litestream 還原內容的驗證演練](litestream-crash-restore-drill/)        | 交易中強制中止程式、還原後逐筆比對、寫入後立刻遺失主機時少了幾筆、`wal_autocheckpoint` 設成 0 的作用                                           | 可以停在交易途中的寫入程式、遺失筆數的紀錄、`-wal` 大小的對照 |

## 設計原則

SQLite hands-on 章節要以檔案生命週期為中心。操作指令只在能產出 evidence 時出現；每篇都要回答 database file 在哪裡、sidecar file 如何處理、restore 如何驗證，以及 application release 如何知道它仍相容。

## 引用路徑

- 上游：[SQLite overview](/backend/01-database/vendors/sqlite/)
- Structure：[SQLite overview](/backend/01-database/vendors/sqlite/) 的〈撰寫底稿〉節
- Deep article：[File lifecycle / backup boundary](/backend/01-database/vendors/sqlite/file-lifecycle-backup-boundary/)
