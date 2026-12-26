---
title: "把不同來源的錯誤合成一種型別：From、map_err 與 Box dyn Error"
date: 2026-12-25
description: "一個 Rust 函式的各個步驟產生不同型別的錯誤時，說明 ? 的轉換規則、怎麼宣告自己的錯誤型別、同一種來源要分成不同情形時的寫法、整批資料的錯誤怎麼帶上位置，以及用 Box<dyn Error> 表示各種錯誤的適用範圍"
weight: 3
tags: ["rust", "error-handling", "trait"]
---

一個函式的 `Result` 只有一種錯誤型別，而函式裡的各個步驟可能產生不同的錯誤。本篇說明步驟的錯誤型別與函式宣告的不同時會得到什麼錯誤、怎麼宣告自己的錯誤型別並讓 `?` 自動轉換、兩個步驟的錯誤來自同一種型別時怎麼用 `map_err` 分開、讀取整批資料時怎麼指出是哪一筆，以及不需要分辨原因時用 `Box<dyn Error>` 的寫法與限制。`?` 的基本用法在 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/)。`thiserror` 自動產生本篇手寫的 `Display`、`Error` 與 `From`，`anyhow` 提供與 `Box<dyn Error>` 用途相近的錯誤型別，用法在 [thiserror 與 anyhow：錯誤型別的產生與錯誤的說明](/programming/rust/basic/04-absence-and-failure/thiserror-and-anyhow/)。

範例都是完整的程式，可以整段貼進 `src/main.rs` 執行。錯誤訊息取自 rustc 1.101.0，只節錄指出錯誤位置與正文用到的部分。

## 步驟的錯誤型別與回傳型別不同

以下的函式讀取檔案，再把內容轉成整數。讀取失敗得到 `io::Error`，與回傳型別相同；轉換失敗得到 `ParseIntError`，與回傳型別不同：

```rust
use std::{fs, io};

fn read_limit(path: &str) -> Result<u64, io::Error> {
    let text = fs::read_to_string(path)?;
    let limit = text.trim().parse::<u64>()?;
    Ok(limit)
}

fn main() {
    println!("{:?}", read_limit("no-such-file.txt"));
}
```

```text
error[E0277]: `?` couldn't convert the error to `std::io::Error`
 --> src/main.rs:5:43
  |
3 | fn read_limit(path: &str) -> Result<u64, io::Error> {
  |                              ---------------------- expected `std::io::Error` because of this
4 |     let text = fs::read_to_string(path)?;
5 |     let limit = text.trim().parse::<u64>()?;
  |                             --------------^ the trait `From<ParseIntError>` is not implemented for `std::io::Error`
  |                             |
  |                             this can't be annotated with `?` because it has type `Result<_, ParseIntError>`
  |
  = note: the question mark operation (`?`) implicitly performs a conversion on the error value using the `From` trait
```

`parse::<u64>()` 直接寫明要轉成 `u64`。訊息的最後一行說明了 `?` 的另一項工作：往外傳之前，先把錯誤轉成函式宣告的錯誤型別。轉換的規則寫在 `From` 這個 trait，也就是一組由型別各自實作的方法。標準函式庫沒有規定怎麼把 `ParseIntError` 轉成 `io::Error`，所以無法編譯。

## 宣告自己的錯誤型別

自己宣告一個列舉，每種原因一個情形，再替每一種來源實作 `From`，`?` 就會自動轉換：

```rust
use std::{fmt, fs, io, num::ParseIntError};

#[derive(Debug)]
enum LimitError {
    Read(io::Error),
    Parse(ParseIntError),
}

impl From<io::Error> for LimitError {
    fn from(error: io::Error) -> Self {
        LimitError::Read(error)
    }
}

impl From<ParseIntError> for LimitError {
    fn from(error: ParseIntError) -> Self {
        LimitError::Parse(error)
    }
}

impl fmt::Display for LimitError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            LimitError::Read(error) => write!(f, "無法讀取設定檔：{error}"),
            LimitError::Parse(error) => write!(f, "設定檔的內容不是有效的上限：{error}"),
        }
    }
}

impl std::error::Error for LimitError {}

fn read_limit(path: &str) -> Result<u64, LimitError> {
    let text = fs::read_to_string(path)?;
    let limit = text.trim().parse()?;
    Ok(limit)
}

fn main() {
    match read_limit("no-such-file.txt") {
        Ok(limit) => println!("上限是 {limit}"),
        Err(error) => println!("{error}"),
    }
}
```

輸出是 `無法讀取設定檔：No such file or directory (os error 2)`。`LimitError` 的各段程式分別負責：

- **`impl From<io::Error> for LimitError`**：收到 `io::Error`，回傳包著它的 `LimitError::Read`。`read_limit` 裡的第一個 `?` 使用它，第二個 `?` 使用 `ParseIntError` 的那一份。
- **`impl fmt::Display for LimitError`**：決定印給使用者看的文字，`println!` 的 `{error}` 使用它。參數與回傳型別由 `Display` 規定，照這個寫法填寫即可；`write!` 的格式與 `println!` 相同，差別是把文字寫進 `f`。
- **`impl std::error::Error for LimitError {}`**：標示這個型別是一種錯誤，其他程式才能用共同的方式處理它。大括號是空的，因為它的方法都有預設的內容。它要求型別同時有 `Debug` 與 `Display`，所以宣告上方要列出 `#[derive(Debug)]`。

這些程式換到的是呼叫端可以用 `match` 分開處理讀取失敗與內容錯誤，而且漏掉一種原因時，編譯器會指出來。

## 同一種來源分成不同情形

`From` 只收到錯誤本身，轉換時看不出它來自哪個步驟。複製檔案時，讀取與寫入的失敗都是 `io::Error`，兩者要分成不同的情形，就不能靠 `From`。這時用 `map_err` 在呼叫的位置指定：

```rust
use std::{fmt, fs, io};

#[derive(Debug)]
enum CopyError {
    Read(io::Error),
    Write(io::Error),
}

impl fmt::Display for CopyError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            CopyError::Read(error) => write!(f, "無法讀取來源：{error}"),
            CopyError::Write(error) => write!(f, "無法寫入目的地：{error}"),
        }
    }
}

impl std::error::Error for CopyError {}

fn copy_text(from: &str, to: &str) -> Result<(), CopyError> {
    let text = fs::read_to_string(from).map_err(CopyError::Read)?;
    fs::write(to, text).map_err(CopyError::Write)?;
    Ok(())
}

fn main() {
    match copy_text("no-such-file.txt", "copy.txt") {
        Ok(()) => println!("完成"),
        Err(error) => println!("{error}"),
    }
}
```

輸出是 `無法讀取來源：No such file or directory (os error 2)`。`map_err` 只在失敗時轉換錯誤，成功的值不變；它的引數是一個函式，收到原本的錯誤，回傳新的錯誤。`CopyError::Read` 可以直接當成這個函式，因為它接受一個 `io::Error`，回傳一個 `CopyError`。

即使錯誤型別不同，也可以用 `map_err` 取代 `From`。`From` 讓每個呼叫的位置都只寫 `?`，適合同一種來源在整個程式裡代表同一個原因；`map_err` 每個位置寫一次，適合原因依位置而不同。

## 在整批資料的錯誤裡標出是哪一筆

一次讀取很多筆資料時，只說「大小不符合規定」不夠，呼叫端要知道是哪一筆，才能請對方修正。讀取一筆的函式不知道自己是第幾筆，所以由走訪清單的函式用 `map_err` 補上：

```rust
use std::fmt;

/// 一批資料裡不符合規定的一筆。
#[derive(Debug)]
struct InvalidRecord {
    index: usize,
    field: &'static str,
}

impl fmt::Display for InvalidRecord {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "第 {} 筆的{}不符合規定", self.index + 1, self.field)
    }
}

impl std::error::Error for InvalidRecord {}

/// 讀取一筆，失敗時只說明是哪一個欄位。
fn read_one(line: &str) -> Result<(&str, u64), &'static str> {
    let (name, size) = line.split_once('=').ok_or("分隔符號")?;
    let size = size.parse().map_err(|_| "大小")?;
    Ok((name, size))
}

fn read_all<'a>(lines: &[&'a str]) -> Result<Vec<(&'a str, u64)>, InvalidRecord> {
    lines
        .iter()
        .enumerate()
        .map(|(index, line)| read_one(line).map_err(|field| InvalidRecord { index, field }))
        .collect()
}

fn main() {
    match read_all(&["logs=120", "cache=many", "tmp"]) {
        Ok(records) => println!("{records:?}"),
        Err(error) => println!("{error}"),
    }
}
```

輸出是 `第 2 筆的大小不符合規定`。`enumerate` 替每個元素加上從 0 開始的位置，`ok_or` 把 `None` 轉成錯誤。回傳型別是 `Result<Vec<_>, _>` 時，`collect` 把成功的值收成一個清單，遇到第一個 `Err` 就停止並回傳它，所以沒有提到同樣不符合的第三筆；要一次列出全部時，把每一筆的 `Result` 留著，分別處理成功與失敗的部分。`read_all` 的 `'a` 表示結果裡的名稱借用自傳入的文字，說明在 [生命週期：回傳的參考借用自哪個參數](/programming/rust/basic/03-ownership/lifetimes/)。

`read_one` 的錯誤只是一段文字，因為它只由 `read_all` 呼叫，對外的錯誤型別是 `InvalidRecord`。欄位的讀取規則增加時，位置仍然只在 `read_all` 補一次。

## 用 Box dyn Error 表示各種錯誤

呼叫端不需要分辨原因、只要印出來時，錯誤型別可以寫成 `Box<dyn Error>`。實作了 `Error`、而且沒有借用其他資料的錯誤，都能用 `?` 轉成它，標準函式庫的錯誤型別大多符合：

```rust
use std::{error::Error, fs};

fn read_limit(path: &str) -> Result<u64, Box<dyn Error>> {
    let text = fs::read_to_string(path)?;
    let limit = text.trim().parse()?;
    Ok(limit)
}

fn main() -> Result<(), Box<dyn Error>> {
    let limit = read_limit("no-such-file.txt")?;
    println!("上限是 {limit}");
    Ok(())
}
```

```text
Error: Os { code: 2, kind: NotFound, message: "No such file or directory" }
```

`dyn Error` 表示「某一種實作了 `Error` 的型別，執行時才知道是哪一種」。不同的錯誤大小不同，`Box` 把它放在另外配置的記憶體裡，變數裡只放固定大小的指標，回傳型別的大小才能固定。錯誤要從另一條執行緒傳回來時，型別寫成 `Box<dyn Error + Send + Sync>`，多出的兩項要求錯誤能交給其他執行緒，並能由好幾個執行緒同時參考，見 [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/) 與 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。

`?` 只轉換型別，不會補上正在處理哪個檔案，所以上面的訊息沒有檔名。文字也能轉成 `Box<dyn Error>`，用 `map_err` 就能補上：

```rust
use std::{error::Error, fs};

fn read_text(path: &str) -> Result<String, Box<dyn Error>> {
    let text = fs::read_to_string(path).map_err(|error| format!("讀取 {path} 失敗：{error}"))?;
    Ok(text)
}

fn main() {
    match read_text("no-such-file.txt") {
        Ok(text) => println!("{text}"),
        Err(error) => println!("{error}"),
    }
}
```

```text
讀取 no-such-file.txt 失敗：No such file or directory (os error 2)
```

讓 `main` 直接回傳 `Err` 時，印出的是 `Debug` 格式，也就是給開發者看的內容，不是 `Display` 的文字。訊息要給使用者看時，在 `main` 裡用 `match` 取出錯誤，再用 `{error}` 印出。

## 依呼叫端要拿錯誤做什麼選擇型別

函式的錯誤型別是給呼叫端看的，呼叫端的用途決定了需要多少資訊：

| 呼叫端的用途                                                   | 錯誤型別                                      | 代價                                 |
| -------------------------------------------------------------- | --------------------------------------------- | ------------------------------------ |
| 只印出來或記錄，例如小工具與只執行一次的程式                   | `Box<dyn Error>`                              | 從宣告看不出可能發生哪些錯誤         |
| 分辨原因，而原本的錯誤帶著的種類已經足夠                       | 直接回傳它，例如 `io::Error` 用 `kind()` 分辨 | 之後加入別種來源時，回傳型別要改     |
| 分辨原因，而來源有好幾種、要分出是哪個步驟，或原因是自己定義的 | 自己宣告的 `enum`                             | 要寫 `Display`、`Error` 與轉換的程式 |

提供給其他專案使用的函式適合自己宣告的 `enum`，因為呼叫的人是誰、會怎麼處理都還不知道。HTTP 伺服器的錯誤最後由用戶端收到，所以錯誤型別還要轉成狀態碼與回應的內容，寫法在 [axum 的錯誤回應：兩層錯誤型別、IntoResponse、檢查的先後與日誌的內容](/programming/rust/advanced/axum-error-responses/)。
