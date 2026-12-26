---
title: "thiserror 與 anyhow：錯誤型別的產生與錯誤的說明"
date: 2026-12-26
description: "說明 thiserror 替自己宣告的錯誤型別產生哪些程式、anyhow 怎麼替錯誤加上正在做什麼的說明並印出成因、兩者的訊息要怎麼寫才不會重複，以及函式庫與執行檔各自適合哪一種"
weight: 4
tags: ["rust", "error-handling", "thiserror", "anyhow"]
---

自己宣告錯誤型別時，`Display`、`Error` 與 `From` 的實作大多是固定的寫法；用 `Box<dyn Error>` 時，要自己補上正在處理什麼。`thiserror` 產生這三項實作，`anyhow` 提供替錯誤加上說明的方法。本篇說明兩個套件各取代哪些手寫的程式、同一種來源只能有一個 `From` 的限制、錯誤的成因怎麼保留與印出、訊息重複的情形、從 `anyhow` 的錯誤分辨種類的方法，以及選擇的依據。

手寫的做法與 `From`、`map_err`、`Box<dyn Error>` 的作用在 [把不同來源的錯誤合成一種型別：From、map_err 與 Box dyn Error](/programming/rust/basic/04-absence-and-failure/custom-error-types/)，本篇以它為起點。範例需要加入套件，輸出取自 rustc 1.101.0、thiserror 2.0.24 與 anyhow 1.0.105：

```bash
cargo add thiserror@2 anyhow@1
```

## thiserror：產生 Display、Error 與 From

`thiserror` 用編譯指示描述每一種錯誤的訊息與來源，編譯時產生對應的實作。以下的程式讀取一個寫著上限的檔案：

```rust
use std::error::Error as _;
use std::{fs, io, num::ParseIntError};

use thiserror::Error;

#[derive(Debug, Error)]
enum LimitError {
    #[error("無法讀取 {path}")]
    Read {
        path: String,
        source: io::Error,
    },
    #[error("上限不是數字")]
    Parse(#[from] ParseIntError),
}

fn read_limit(path: &str) -> Result<u64, LimitError> {
    let text = fs::read_to_string(path).map_err(|source| LimitError::Read {
        path: path.to_string(),
        source,
    })?;
    Ok(text.trim().parse()?)
}

fn main() {
    let path = std::env::temp_dir().join("limit.txt");
    fs::write(&path, "很多").unwrap();
    for path in ["/no/limit.txt", path.to_str().unwrap()] {
        if let Err(error) = read_limit(path) {
            println!("{error}");
            if let Some(source) = error.source() {
                println!("  成因：{source}");
            }
        }
    }
}
```

```text
無法讀取 /no/limit.txt
  成因：No such file or directory (os error 2)
上限不是數字
  成因：invalid digit found in string
```

各個編譯指示取代手寫的一段程式：

- **`#[error("...")]`** 產生 `Display`。大括號裡可以寫欄位名稱，沒有名稱的欄位用 `{0}`。
- **`#[derive(Error)]`** 產生 `std::error::Error`，並提供 `source` 方法回傳造成它的錯誤。名稱是 `source` 的欄位自動當成成因，其他名稱要加上 `#[source]`。這兩種寫法只標出成因，不產生 `From`。
- **`#[from]`** 產生 `From<ParseIntError>`，`?` 就能自動轉換，同時把這個欄位當成成因。

產生的是一般的 `Display`、`Error` 與 `From` 實作，`LimitError` 仍然是一般的 `enum`，使用它的程式照樣用 `match` 分辨情形，不需要知道它由 `thiserror` 產生。與上一篇手寫的版本有一處不同：上一篇把成因寫進 `Display` 的文字，`Error` 的實作是空的；這裡的訊息不含成因，成因由 `source` 取得，兩種寫法的差別在〈訊息裡重複出現的成因〉。第一行的 `use std::error::Error as _;` 引入 `source` 所屬的 trait 而不佔用名稱，因為 `Error` 這個名稱已經給了 `thiserror` 的 `derive`；為什麼要引入 trait，在 [trait：讓不同的型別提供相同的方法](/programming/rust/basic/07-traits-and-closures/traits/)。

`Read` 沒有使用 `#[from]`，因為轉換時只收到 `io::Error`，沒有檔案路徑。需要額外資訊的情形，仍然在呼叫的位置用 `map_err` 組成。

## 同一種來源的 From 限制

讀取與寫入的錯誤都是 `io::Error`，兩種情形都加上 `#[from]` 時無法編譯，以下是片段：

```rust
#[derive(Debug, Error)]
enum CopyError {
    #[error("無法讀取來源")]
    Read(#[from] io::Error),
    #[error("無法寫入目的地")]
    Write(#[from] io::Error),
}
```

```text
error[E0119]: conflicting implementations of trait `From<std::io::Error>` for type `CopyError`
```

`?` 收到 `io::Error` 時，無法決定要轉成 `Read` 還是 `Write`，這項限制與手寫 `From` 相同。兩者都改用 `#[source]`，再以 `map_err(CopyError::Read)` 指定。即使目前只有一種情形使用 `io::Error`，`#[from]` 也會讓每一個 `?` 都轉成那一種；之後在同一個函式加入另一個檔案操作時，它的錯誤會被當成原本的情形而沒有任何提示。所以 `#[from]` 適合這種來源在整個 `enum` 裡只代表一種情形、而且不需要另外記錄路徑或欄位名稱的錯誤。`LimitError` 的 `Parse` 只有一個數字要解析，才適合；檔案裡有兩個數字時，就要改用 `map_err` 指出是哪一個。

## anyhow：說明正在做什麼並保留成因

不需要讓呼叫端分辨情形時，`anyhow::Result<T>` 可以接受實作了 `Error`、能交給其他執行緒、而且沒有借用其他資料的錯誤，標準函式庫的錯誤型別大多符合。它的用途與 `Result<T, Box<dyn Error>>` 相同，另外提供加上說明的方法：

```rust
use std::fs;

use anyhow::{Context, Result, ensure};

fn read_limit(path: &str) -> Result<u64> {
    let text = fs::read_to_string(path).with_context(|| format!("無法讀取 {path}"))?;
    let limit: u64 = text.trim().parse().context("上限不是數字")?;
    ensure!(limit > 0, "上限不能是 0");
    Ok(limit)
}

fn main() -> Result<()> {
    if let Err(error) = read_limit("/no/limit.txt") {
        println!("只有說明：{error}");
        println!("包含成因：{error:#}");
    }
    let limit = read_limit("/no/limit.txt")?;
    println!("{limit}");
    Ok(())
}
```

```text
只有說明：無法讀取 /no/limit.txt
包含成因：無法讀取 /no/limit.txt: No such file or directory (os error 2)
Error: 無法讀取 /no/limit.txt

Caused by:
    No such file or directory (os error 2)
```

`context` 替失敗加上一層說明，原本的錯誤保留為成因；`with_context` 接受閉包，只在失敗時才組成文字。`ensure!` 在條件不成立時回傳錯誤，`bail!("...")` 直接回傳錯誤，兩者都不必先宣告型別。

`{error}` 只印出最外層的說明，`{error:#}` 用冒號連接每一層。日誌要用 `{error:#}`，否則「無法讀取」之後沒有成因，看日誌的人不知道是檔案不存在還是沒有權限。`main` 回傳 `Err` 時印出最後那幾行，格式比 `Box<dyn Error>` 的 `Debug` 內容容易閱讀，成因也逐層列出。

## 訊息裡重複出現的成因

說明的文字與成因分開保存時，訊息只要寫這一層發生了什麼。常見的寫法是把成因也寫進訊息：

```rust
#[error("上限不是數字：{0}")]
Parse(#[from] ParseIntError),
```

單獨印出這個錯誤時很完整。用 `{error:#}` 或自己逐層印出 `source` 時，成因會出現兩次：`上限不是數字：invalid digit found in string: invalid digit found in string`。

兩種寫法擇一，在同一個專案裡保持一致。錯誤會經過 `anyhow` 或會逐層印出成因的日誌套件時，訊息不包含成因；確定只會用 `{error}` 印出、不想要求使用者自己讀取 `source` 時，才寫進訊息，並且不要標示成因，上一篇手寫的 `LimitError` 就是這樣。`#[from]` 會標示成因，所以把成因寫進訊息時，要手寫轉換。訊息完全沿用原本的錯誤時，用 `#[error(transparent)]` 搭配 `#[from]`，不會重複。

## 從 anyhow 的錯誤分辨種類

`anyhow::Error` 的宣告看不出裡面是哪一種錯誤。只有一兩種情形要另外處理時，用 `downcast_ref` 嘗試取出：

```rust
use std::io;

use anyhow::Context;

fn main() {
    let result = std::fs::read_to_string("/no/limit.txt").context("無法讀取設定");
    if let Err(error) = result {
        let kind = error.downcast_ref::<io::Error>().map(io::Error::kind);
        if kind == Some(io::ErrorKind::NotFound) {
            println!("沒有設定檔，使用預設值");
        } else {
            println!("{error:#}");
        }
    }
}
```

輸出是 `沒有設定檔，使用預設值`。`downcast_ref` 在型別相符時回傳 `Some`，加過 `context` 也找得到。它不會往 `source` 裡找：`io::Error` 包在 `LimitError::Read` 裡面時，`downcast_ref::<io::Error>()` 得到 `None`，要改成 `downcast_ref::<LimitError>()` 再用 `match` 分辨，或用 `error.chain()` 逐層嘗試。編譯器不會檢查要分辨的型別是否真的可能出現，錯誤的型別改變之後，這段程式仍然能編譯，只是不再符合。呼叫端需要分辨好幾種情形時，改用自己宣告的 `enum`，漏寫時編譯器才會指出來。

## thiserror 與 anyhow 的選擇依據

依呼叫端拿錯誤做什麼選擇，與選擇手寫的錯誤型別時相同：

- **給其他程式使用的函式庫**：用自己宣告的 `enum`，加上 `thiserror`。使用者能分辨情形，也看得到有哪些情形。公開函式回傳 `anyhow::Error` 時，使用它的程式只能用 `downcast_ref` 逐一嘗試。
- **執行檔，錯誤只印給使用者或寫進日誌**：用 `anyhow`，在每一層用 `context` 寫出正在做什麼。
- **執行檔裡，部分錯誤要分開處理**，例如依情形回傳不同的 HTTP 狀態碼：那一部分宣告 `enum`，其餘用 `anyhow`。`thiserror` 產生的錯誤實作了 `Error`，可以用 `?` 轉成 `anyhow::Error`。把錯誤轉成狀態碼與回應內容的寫法在 [axum 的錯誤回應：兩層錯誤型別、IntoResponse、檢查的先後與日誌的內容](/programming/rust/advanced/axum-error-responses/)。
- **錯誤的情形只有兩三種，專案不想增加套件**：手寫。`thiserror` 只影響編譯，會帶入處理程式碼用的 `syn` 等套件；專案已經使用 `serde` 的 `derive` 時，多半已經有同類的套件。

兩者可以在同一個專案使用，常見的分工是函式庫的套件用 `thiserror`，啟動程式的 `main.rs` 用 `anyhow`。
