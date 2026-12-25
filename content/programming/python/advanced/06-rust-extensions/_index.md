---
title: "模組六：用 Rust 擴展 Python"
date: 2026-01-20
description: "學習使用 PyO3 和 Maturin 用 Rust 擴展 Python"
weight: 6
tags: ["python", "python-advanced", "rust", "pyo3"]
aliases: ["/python-advanced/06-rust-extensions/"]
---

本模組介紹如何使用 Rust 擴展 Python，結合 Rust 的記憶體安全與高效能。

## 選擇 Rust 的理由

- **記憶體安全**：沒有空指標、沒有資料競爭
- **零成本抽象**：高階語法，底層效能
- **現代工具鏈**：Cargo 生態系統的便利性

## 章節列表

| 章節                                                                                                      | 主題             | 關鍵收穫             |
| --------------------------------------------------------------------------------------------------------- | ---------------- | -------------------- |
| [5.1 選擇 Rust 的理由：記憶體安全與現代工具鏈](/programming/python/advanced/06-rust-extensions/why-rust/) | 選擇 Rust 的理由 | Rust vs C/C++ 的比較 |
| [5.2 PyO3 基礎](/programming/python/advanced/06-rust-extensions/pyo3-basics/)                             | PyO3 基礎        | Rust 的 Python 綁定  |
| [5.3 Maturin 開發流程](/programming/python/advanced/06-rust-extensions/maturin-workflow/)                 | Maturin 開發流程 | 建構與發布工具       |
| [5.4 實戰案例分析](/programming/python/advanced/06-rust-extensions/real-world-examples/)                  | 實戰案例分析     | 知名專案的 Rust 應用 |

## 使用 Rust 的知名 Python 套件

- **tiktoken**（OpenAI）：快速的 tokenizer
- **tokenizers**（Hugging Face）：NLP tokenizer
- **polars**：高效能 DataFrame 函式庫
- **pydantic-core**：Pydantic v2 的核心

## 先備知識

- 進階系列 [模組四：CPython 內部機制](/programming/python/advanced/04-cpython-internals/)
- 基本的 Rust 語言知識：所有權、借用、`Option` 與 `Result` 見 [Rust 入門：Cargo、型別、所有權與借用](/programming/rust/basic/)，那裡以 Dart 對照，沒寫過 Dart 也讀得懂；生命週期與 `?` 運算子那裡還沒有文章，見 [The Rust Programming Language](https://doc.rust-lang.org/book/)

## 學習時間

每章節約 45-60 分鐘，全模組約 3-4 小時

---

*上一模組：[模組五：用 C 擴展 Python](/programming/python/advanced/05-c-extensions/)*
*下一模組：[模組七：打包與發布](/programming/python/advanced/07-packaging/)*
