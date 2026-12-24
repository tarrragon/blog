---
title: "Python 維護工程師實戰指南"
breadcrumb: "入門"
date: 2026-01-20
description: "以 Hook 系統為範例的 Python 開發教學"
weight: 1
tags: ["python"]
aliases: ["/python/"]
---

本教學文件專為需要維護和擴展 Hook 系統的工程師設計。透過實際專案範例，幫助你快速掌握 Python 開發的核心技能。

## 目標讀者

- 有程式經驗的工程師（非 Python 專家）
- 需要維護和擴展現有 Hook 系統
- 需要理解 Python 設計理念和可用技術

## 學習目標

1. 理解 Python 語言的設計理念
2. 能看懂現有架構和邏輯
3. 知道有哪些技術可以用來實現概念
4. 學習識別程式碼壞味道並進行重構
5. 理解「降低認知負擔」是所有原則的核心目的

## 教學模組

### [模組零：設計哲學（序章）](/programming/python/basic/00-philosophy/)

所有程式碼設計原則的統一視角：降低閱讀者的認知負擔。

- [認知負擔：程式碼設計的核心目的](/programming/python/basic/00-philosophy/cognitive-load/)
- [命名的藝術：讓程式碼說故事](/programming/python/basic/00-philosophy/naming-art/)
- [開放封閉原則與認知負擔](/programming/python/basic/00-philosophy/open-closed-principle/)
- [成本思維：軟體開發的隱性代價](/programming/python/basic/00-philosophy/cost-thinking/)

### [模組一：Python 基礎概念](/programming/python/basic/01-basics/)

快速回顧 Python 的核心概念，包括語言哲學、script 到 package 的成長路線、模組組織和導入機制。

- [Python 哲學與設計理念](/programming/python/basic/01-basics/philosophy/)
- [從單一 script 到多檔案專案](/programming/python/basic/01-basics/script-to-package/)
- [模組與套件組織](/programming/python/basic/01-basics/modules/)
- [導入機制與路徑管理](/programming/python/basic/01-basics/imports/)

### [模組二：型別系統](/programming/python/basic/02-type-system/)

現代 Python 的型別系統，讓程式碼更易讀、更易維護。

- [Type Hints 基礎](/programming/python/basic/02-type-system/type-hints/)
- [Optional、Union、泛型](/programming/python/basic/02-type-system/optional-union/)
- [Dataclass 資料結構](/programming/python/basic/02-type-system/dataclass/)
- [Enum 列舉型別](/programming/python/basic/02-type-system/enum/)

### [模組三：標準庫實戰](/programming/python/basic/03-stdlib/)

Python 標準庫的常用模組，這些都是 Hook 系統中實際使用的工具。

- [pathlib - 路徑操作](/programming/python/basic/03-stdlib/pathlib/)
- [json - 序列化](/programming/python/basic/03-stdlib/json/)
- [subprocess - 執行外部命令](/programming/python/basic/03-stdlib/subprocess/)
- [re - 正規表達式](/programming/python/basic/03-stdlib/regex/)
- [logging - 日誌系統](/programming/python/basic/03-stdlib/logging/)
- [argparse - CLI 介面](/programming/python/basic/03-stdlib/argparse/)
- [並行處理 - threading、multiprocessing、concurrent.futures](/programming/python/basic/03-stdlib/concurrency/)
- [效能迷思與改善策略](/programming/python/basic/03-stdlib/performance/)

### [模組四：物件導向設計](/programming/python/basic/04-oop/)

Python 的物件導向設計模式，從類別設計到設計模式。

- [類別設計原則](/programming/python/basic/04-oop/class-design/)
- [抽象基類 ABC](/programming/python/basic/04-oop/abc/)
- [工廠模式](/programming/python/basic/04-oop/factory/)
- [單例與快取模式](/programming/python/basic/04-oop/singleton-cache/)

### [模組五：錯誤處理與測試](/programming/python/basic/05-error-testing/)

穩健程式碼的基石：異常處理和單元測試。

- [異常處理策略](/programming/python/basic/05-error-testing/exception/)
- [返回值設計](/programming/python/basic/05-error-testing/return-values/)
- [unittest 基礎](/programming/python/basic/05-error-testing/unittest/)
- [Mock 與測試隔離](/programming/python/basic/05-error-testing/mock/)
- [Hook 系統可觀測性設計](/programming/python/basic/05-error-testing/observability-design/)

### [模組六：實戰指南](/programming/python/basic/06-practical/)

將所學應用到實際工作中，包含完整的操作流程。

- [如何新增一個 Hook](/programming/python/basic/06-practical/new-hook/)
- [如何擴展共用模組](/programming/python/basic/06-practical/extend-lib/)
- [如何新增語言解析器](/programming/python/basic/06-practical/new-parser/)

### [模組七：重構實戰](/programming/python/basic/07-refactoring/)

基於 v0.28.0 重構經驗，學習識別程式碼問題並進行系統性重構。

- [重構的動機與策略](/programming/python/basic/07-refactoring/refactoring-strategy/)
- [程式碼壞味道偵測](/programming/python/basic/07-refactoring/code-smells/)
- [DRY 原則與共用程式庫](/programming/python/basic/07-refactoring/dry-principle/)
- [配置分離與常數管理](/programming/python/basic/07-refactoring/constants-management/)
- [大規模統一化重構](/programming/python/basic/07-refactoring/unified-infrastructure/)
- [重構陷阱與防護](/programming/python/basic/07-refactoring/refactoring-pitfalls/)
- [完整案例回顧](/programming/python/basic/07-refactoring/case-study/)
- [作用域迴歸案例研究](/programming/python/basic/07-refactoring/scope-regression/)
- [拆分 Python 模組](/programming/python/basic/07-refactoring/python-module-split/)

### [模組八：整批資料的處理與分析](/programming/python/basic/08-data-analysis/)

資料整批進入程式之後的工具選擇。軸是運算發生在資料庫端還是程式的記憶體端。

- [Python 的幾種工作與資料進入程式的單位：Web 後端、資料工程與分析、機器學習、自動化與系統工具](/programming/python/basic/08-data-analysis/data-unit-splits-work/)
- [運算發生的位置：資料庫端與記憶體端的工具、分工條件與 DuckDB](/programming/python/basic/08-data-analysis/where-computation-runs/)
- [ORM 與 DataFrame 的分辨：回傳值的形狀、連線物件與查詢送出的時機](/programming/python/basic/08-data-analysis/orm-and-dataframe/)
- [SQL 子句與 pandas 方法的對應：篩選、連接、分組彙總、視窗函數，以及空值、索引與順序的語意差異](/programming/python/basic/08-data-analysis/same-relational-algebra/)
- [pandas 的記憶體邊界：資料與運算過程的佔用估算，推回資料庫、換引擎與分散式的代價](/programming/python/basic/08-data-analysis/memory-is-the-boundary/)

### [知識卡片](/programming/python/basic/knowledge-cards/)

Python 語言與工具鏈特有的術語。語言無關的設計原則（單一職責等）在[軟體設計原則](/software-design/design-principles/)。

- [pytest fixture（測試夾具）](/programming/python/basic/knowledge-cards/pytest-fixture/)
- [monkeypatch（測試期間的替換）](/programming/python/basic/knowledge-cards/monkeypatch/)

## 範例來源

模組零到模組七的範例取自實際的 Hook 系統程式碼，取樣日期在 2026-01-20 前後，這個系列的維護者還沒有確認取樣時的程式碼版本；模組八的範例來自 pandas 與 SQLAlchemy，與該系統無關。

下面的檔案清單是取樣當時 `.claude/lib/` 的快照。[tarrragon/blog#24](https://github.com/tarrragon/blog/issues/24) 記錄，2026-11-13 Hook 系統框架的 repo 的 `.claude/lib/` 裡，模組比這份清單多；還沒有人逐章核對各章片段引用的路徑、檔名與函式名跟現行程式碼是否一致，這項待辦記在本頁的 `## Backlog`。

```text
.claude/lib/
├── __init__.py           # 模組初始化
├── config_loader.py      # 配置載入
├── git_utils.py          # Git 操作
├── hook_io.py            # 輸入輸出
├── hook_logging.py       # 日誌系統
├── hook_validator.py     # 驗證工具
├── markdown_link_checker.py  # 連結檢查
└── tests/                # 測試檔案
```

## 如何使用本教學

1. **快速查閱**：直接跳到需要的章節
2. **系統學習**：按模組順序閱讀
3. **實戰練習**：配合模組六進行實作

## Backlog

| 項目                                                                                                                                                                                                                                                                                                                                                                    | 類型 | 前置條件                                                                                                                                                                                                                                                                             | 規模                 |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------- |
| 逐章對照模組零到模組七的片段引用的 `.claude/` 路徑、檔名與函式名跟 Hook 系統框架的 repo 裡現行的程式碼是否一致；依對照結果，在〈範例來源〉補上取樣的版本，或把對不上的片段改寫成不依賴該系統路徑、能獨立執行的片段。同一次確認頁尾與模組七寫的 v0.28.0 到 v0.32.0 是哪一個專案的版號，以及 `07-refactoring/_index.md` 引的 commit `60f1b95`、`3cf47d4e` 出自哪一個 repo | 主章 | 取得 Hook 系統框架的 repo 的 checkout（本 repo 讀不到它）；作者指出 v0.28.0 到 v0.32.0 是哪一個專案的版號（2026-12-23 在 Hook 系統框架的 repo 查過，這組版號與 `60f1b95`、`3cf47d4e` 都不在它的歷史裡）。這一項來自 [tarrragon/blog#24](https://github.com/tarrragon/blog/issues/24) | 8 個章節資料夾（大） |
| 寫一篇網站上的讀者讀得到的文章，交代模組零到模組七的範例取自哪一個專案的程式碼、取樣的日期與版本，並從引用 `.claude/` 路徑的各章文章連到這一篇。本頁〈範例來源〉的正文不會輸出到網站（`layouts/_default/list.html` 不輸出 `.Content`），讀者在各章讀到那些路徑時讀不到取樣日期                                                                                          | 主章 | 作者指出 v0.28.0 到 v0.32.0 是哪一個專案的版號；在那之前，這一篇的內容只有取樣日期。這一篇是新文章，動筆前照 `docs/rules/writing-process.md`〈新文章動筆前對齊方向〉跟作者對齊。這一項來自 [tarrragon/blog#24](https://github.com/tarrragon/blog/issues/24)                          | 1 篇（中）           |

---

*文件版本：v0.32.0*
*最後更新：2026-01-20*
*新增內容：並行處理、效能改善章節*
