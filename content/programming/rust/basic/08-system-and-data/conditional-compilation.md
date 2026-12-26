---
title: "條件編譯：讓同一支程式支援不同的作業系統"
date: 2026-12-26
description: "說明 #[cfg] 怎麼讓一段程式只在某個作業系統編譯、它與在 if 裡使用的 cfg! 有什麼差別、怎麼把各系統的實作集中成一組相同的名稱、怎麼只在需要的系統加入套件，以及在自己的電腦上看不到的編譯錯誤要怎麼發現"
weight: 1
tags: ["rust", "conditional-compilation", "cross-platform", "dart"]
---

讀取磁碟、送出通知這類功能，每個作業系統提供的介面不同。Rust 用條件編譯（conditional compilation）決定哪些程式要編譯進執行檔。本篇說明 `#[cfg]` 的條件寫法、它與 `cfg!` 的差別、把各系統的實作集中成同一組名稱的做法、還不支援的系統怎麼處理、只在特定系統使用的套件，以及怎麼發現其他系統的編譯錯誤。對照的對象是 Dart 的 `Platform.isMacOS`。

選用功能也使用 `#[cfg]`，寫法在 [Cargo.toml 的相依設定：選用功能、測試專用的相依與要求的 Rust 版本](/programming/rust/basic/01-basics/cargo-dependencies/)；模組的宣告在 [模組與 workspace：檔案的層級、公開範圍與拆成多個套件](/programming/rust/basic/01-basics/modules-and-workspace/)。輸出取自 rustc 1.101.0 與 macOS 15.3。

## #[cfg]：依條件決定是否編譯

`#[cfg(...)]` 寫在函式、模組、欄位或一段程式之前，條件不成立時，編譯器把它當成不存在：

```rust
#[cfg(target_os = "macos")]
fn data_dir() -> &'static str {
    "Library/Application Support/disk-report"
}

#[cfg(windows)]
fn data_dir() -> &'static str {
    "AppData\\Local\\disk-report"
}

fn main() {
    println!("{}", data_dir());
}
```

在 macOS 上印出 `Library/Application Support/disk-report`。兩個函式同名而沒有衝突，因為每次編譯只留下其中一個。在 Linux 編譯時兩個都不存在，錯誤是找不到 `data_dir`。

常用的條件是 `target_os = "macos"`、`windows` 與 `unix`，後者包含 macOS 與 Linux。`not(...)`、`any(...)` 與 `all(...)` 組合條件，分別表示不成立、任一成立與全部成立。

系統的名稱寫錯時，那一段永遠不會編譯。用 Cargo 編譯時，編譯器會核對系統的名稱並提出警告，後面還會出現找不到 `data_dir` 的錯誤：

```text
warning: unexpected `cfg` condition value: `macoss`
   |
   |     #[cfg(target_os = "macoss")]
   |           ^^^^^^^^^^^^--------
   |                       |
   |                       help: there is a expected value with a similar name: `"macos"`
```

## cfg! 與 #[cfg] 的差別

`cfg!(...)` 是巨集，編譯時就換成 `true` 或 `false`，用在一般的 `if`。兩個分支都會編譯，所以都要能通過編譯器的檢查：

```rust
fn main() {
    if cfg!(target_os = "macos") {
        println!("在系統設定允許通知");
    } else {
        println!("在通知中心允許通知");
    }
}
```

只有文字或數值不同時，`cfg!` 比較簡單，而且不論在哪個系統編譯，兩個分支的錯誤都看得到。分支裡用到只有某個系統才有的函式或套件時，另一個系統找不到它，就要用 `#[cfg]`。

Dart 的 `Platform.isMacOS` 也用在一般的 `if`，兩個分支都要通過編譯器的檢查，用法接近 `cfg!`；編譯成發布版時，不會執行的分支同樣會被移除。Dart 不需要 `#[cfg]` 這種寫法，是因為 `dart:io` 在每個原生平台提供相同的函式；Rust 的標準函式庫有一部分只在某些系統存在，例如 `std::os::unix`。

## 把各系統的實作集中成相同的名稱

`#[cfg]` 散落在各個函式時，讀程式的人很難看出某個系統完整的行為。常用的做法是每個系統一個模組，提供同一組名稱，再用一個位置選擇：

```rust
#[cfg(target_os = "macos")]
mod macos {
    pub const NAME: &str = "macOS";

    pub fn data_dir() -> &'static str {
        "Library/Application Support/disk-report"
    }
}

#[cfg(windows)]
mod windows {
    pub const NAME: &str = "Windows";

    pub fn data_dir() -> &'static str {
        "AppData\\Local\\disk-report"
    }
}

#[cfg(target_os = "macos")]
use macos as system;
#[cfg(windows)]
use windows as system;

#[cfg(not(any(target_os = "macos", windows)))]
compile_error!("目前只支援 macOS 與 Windows");

fn main() {
    println!("{}：{}", system::NAME, system::data_dir());
}
```

輸出是 `macOS：Library/Application Support/disk-report`。`use macos as system` 替模組取另一個名稱，後面的程式只寫 `system`，不需要任何條件。支援新的系統時，加一個模組與一行 `use`；少提供一個名稱時，在那個系統編譯就會指出缺少哪一個。

`compile_error!` 讓編譯停止並印出指定的訊息。沒有它時，在 Linux 編譯會得到一連串找不到 `system` 的錯誤，看不出原因是還沒有支援。

一支磁碟監控程式用這個方法支援 macOS 與 Windows。它有一個套件專門放各系統不同的部分，包括資料的位置、只限本人讀取的檔案、本機的連線與登入時啟動，兩個模組提供相同的名稱，其他套件從這個套件匯入，不直接使用 `std::os`。這裡沒有使用 trait：編譯時就知道是哪個系統，執行時不會更換。trait 用在執行時或測試時要替換實作的部分，例如把讀取磁碟換成假的資料。

## 只在特定系統使用的套件

`Cargo.toml` 用 `[target.'cfg(...)'.dependencies]` 列出只在某個系統需要的套件，條件的寫法與 `#[cfg]` 相同：

```toml
[target.'cfg(target_os = "macos")'.dependencies]
libc = "0.2"

[target.'cfg(windows)'.dependencies]
windows = "0.62"
```

在 macOS 編譯時不會編譯 `windows`。`Cargo.lock` 仍然記錄全部系統的套件，所以在任何系統更新它，內容都相同。

## 發現其他系統的編譯錯誤

在 macOS 上開發時，`#[cfg(windows)]` 的內容完全沒有編譯，寫錯也沒有任何訊息，`cargo test` 全部通過不代表 Windows 能編譯。發現它的方法依準備的成本排列：

- **指定目標平台檢查**：`rustup target add x86_64-pc-windows-msvc` 安裝那個平台的標準函式庫，再執行 `cargo check --target x86_64-pc-windows-msvc`。預設不包含測試的程式，要一起檢查時加上 `--all-targets`。它只檢查而不產生執行檔，不需要那個系統的連結工具；相依的套件會編譯 C 程式時，仍然可能需要那個系統的 C 編譯工具。
- **在 CI 用每個系統各編譯並測試一次**：能發現執行時的差異，例如路徑的分隔符號與檔案鎖定的行為，這是檢查指令看不到的。

只有指定目標平台的檢查時，執行時的行為仍然沒有測過，所以要發布的系統都應該在 CI 執行測試。

## 選擇判斷方式的依據

- **只有文字、數值或順序不同**：用 `cfg!`，兩個分支都會檢查。支援新的系統時，`else` 會直接套用到它而沒有任何提示，所以要自己找出每一處 `cfg!`。
- **用到只有某個系統才有的函式、型別或套件**：用 `#[cfg]`。只有一兩處時寫在函式上，超過時集中成每個系統一個模組。
- **差異要到執行時才知道**，例如作業系統的版本、有沒有安裝某個程式：條件編譯做不到，因為它在編譯時就決定了，要在執行時查詢。
- **測試時要換成另一種實作**：用 trait，做法在 [測試與假物件：控制外部條件、共用狀態與偶發失敗](/programming/rust/basic/05-testing/fakes-and-flaky-tests/)。
