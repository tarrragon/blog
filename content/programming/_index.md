---
title: "程式語言：Python、Go、PHP、Flutter、Rust"
date: 2026-11-03
description: "要學某一門程式語言的語言精神、標準函式庫、並發與工程實踐，或某個語言在伺服器與行動端的執行方式時，從這裡進入 Python、Go、PHP、Flutter 與 Rust 各自的教學系列"
weight: 30
tags: ["programming", "python", "go", "php", "flutter", "rust"]
---

本分類收錄綁定特定程式語言或框架的教學系列：Python（入門 `python/basic/` 與進階 `python/advanced/`）、Go（入門 `go/basic/` 與進階 `go/advanced/`）、PHP 的伺服器執行模型（`php/`）、Flutter 與 Dart（`flutter/`），以及 Rust（入門 `rust/basic/` 與進階 `rust/advanced/`）。2026-11-03 Rust 以外的系列從首頁的頂層分類搬進本分類，同一個語言的入門與進階合進同一個語言資料夾；舊網址由各頁 frontmatter 的 `aliases` 導向新位置。

## 子分類與排序

列表頁依 weight 排出子分類，前四個沿用搬移之前首頁列出這些系列的順序：

| weight | 子分類                           | 收錄                                                                                                                                                          | 排在這個位置的理由                                   |
| ------ | -------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------- |
| 1      | [Python](/programming/python/)   | 入門：以 Hook 系統為範例的語言基礎與重構；進階：asyncio、元編程、CPython 內部機制、C/Rust 擴展                                                                | 沿用首頁順序                                         |
| 2      | [Go](/programming/go/)           | 入門：語言精神、型別、標準函式庫、錯誤處理與測試；進階：並發模式、WebSocket、runtime 與服務架構                                                               | 沿用首頁順序                                         |
| 3      | [PHP](/programming/php/)         | PHP 在伺服器上的執行模型：CGI、mod_php、FastCGI、PHP-FPM、OPcache、常駐 worker                                                                                | 範圍只有伺服器上的執行模型，比 Python 與 Go 的系列窄 |
| 4      | [Flutter](/programming/flutter/) | Dart 型別設計、狀態與渲染、測試策略與工具鏈                                                                                                                   | 框架層教材，章節從 work-log 的 case 聚類             |
| 5      | [Rust](/programming/rust/)       | 入門：Cargo 與專案結構、`struct` 與 `enum`、集合、所有權與借用、`Option` 與 `Result`、測試、執行緒；進階：資源的歸還、程式的關閉、`async`、存取 SQLite 的套件 | 最晚加入；以 Dart 對照，排在 Flutter 之後            |

語言子分類之內，入門（`basic/`，weight 1）排在進階（`advanced/`，weight 2）之前：進階系列的目標讀者是讀完入門系列的人。

## 分類的範圍與相鄰分類

- 語言無關的設計原則與 DDD 放 [軟體設計](/software-design/)；各語言系列引用那裡的定義，那裡不依賴任何語言的實作。
- 跨語言的後端能力（資料庫、快取、佇列、觀測、部署）放 [Backend](/backend/)；語言系列寫實作，連回 Backend 的能力與選型。

## Backlog

| 項目                                                                                                                                                                   | 類型 | 前置條件 | 規模 |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---- | -------- | ---- |
| 各語言的 `title` 與 `description` 寫法不一致（Python 入門寫「維護工程師實戰指南」、Go 寫「入門實戰指南」），讀者在列表上分不出兩者是同一層級的系列；並排檢視後統一寫法 | 維護 | 無       | 小   |
