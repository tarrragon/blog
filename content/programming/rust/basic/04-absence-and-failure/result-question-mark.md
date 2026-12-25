---
title: "Result 與 ?：錯誤的傳遞與分類"
date: 2026-12-25
description: "說明 Rust 的函式怎麼回傳失敗、用 ? 把錯誤交給呼叫端、忽略失敗時的警告，以及依錯誤的種類分開處理，並用連線紀錄與權限提示的案例說明把不同失敗混成同一種的後果，對照 Dart 的例外"
weight: 2
tags: ["rust", "result", "error-handling", "dart"]
---

Rust 的函式用回傳值 `Result` 表示可能失敗。本篇說明怎麼回傳與取出成功的值和錯誤、用 `?` 把錯誤交給呼叫端、`?` 對函式回傳型別的要求、忽略 `Result` 時的警告，以及依種類分開處理錯誤。接著用一支磁碟監控程式的案例（讀取失敗被記成其他使用者、所有讀取失敗都說成需要權限），說明把不同的失敗混成同一種會造成什麼後果，最後是依呼叫端的需要選擇處理錯誤的位置。對照的對象是 Dart 的例外與 `try`／`catch`。一個函式要把好幾種錯誤合成一種時的寫法，在 [把不同來源的錯誤合成一種型別：From、map_err 與 Box dyn Error](/programming/rust/basic/04-absence-and-failure/custom-error-types/)。

範例都是完整的程式，可以整段貼進 `src/main.rs` 執行；例外是案例的片段，它們取自一支真實的磁碟監控程式，不能單獨執行。錯誤訊息取自 rustc 1.101.0，只節錄指出錯誤位置與正文用到的部分。

## 回傳成功的值或錯誤

`Result<T, E>` 是一個列舉，成功時是 `Ok(值)`，失敗時是 `Err(錯誤)`；`T` 是值的型別，`E` 是錯誤的型別。列舉與 `match` 的寫法在 [enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/)。以下的函式把文字轉成整數：

```rust
use std::num::ParseIntError;

fn parse_gigabytes(text: &str) -> Result<u64, ParseIntError> {
    text.trim().parse()
}

fn main() {
    println!("{:?}", parse_gigabytes("120"));
    println!("{:?}", parse_gigabytes("abc"));
}
```

```text
Ok(120)
Err(ParseIntError { kind: InvalidDigit })
```

`trim` 去掉前後的空白，`parse` 依回傳型別把文字轉成 `u64`，內容不是 `u64` 能表示的整數時，例如含有文字、是負數或超出範圍，得到 `ParseIntError`。`use` 匯入這個名稱，之後不必寫出完整路徑。

Dart 的 `int.parse('abc')` 拋出 `FormatException`，從 `int.parse` 的宣告看不出這一點。Rust 的失敗寫在回傳型別裡，呼叫的人要取得裡面的數字，就得先處理 `Err` 的情形。處理的方式可以是 `match`，也可以是與 `Option` 同名的方法，例如內容不正確時有合理的替代數字，就用 `unwrap_or(100)` 給預設值。

## 用 ? 把錯誤交給呼叫端

一個函式呼叫另一個可能失敗的函式，而自己沒有辦法處理失敗時，把錯誤原封不動交給呼叫端。以下兩個函式的行為相同，後一個用 `?` 取代整段 `match`：

```rust
use std::{fs, io};

fn read_limit(path: &str) -> Result<String, io::Error> {
    let text = match fs::read_to_string(path) {
        Ok(text) => text,
        Err(error) => return Err(error),
    };
    Ok(text.trim().to_string())
}

fn read_limit_short(path: &str) -> Result<String, io::Error> {
    let text = fs::read_to_string(path)?;
    Ok(text.trim().to_string())
}

fn main() {
    println!("{:?}", read_limit("no-such-file.txt"));
    println!("{:?}", read_limit_short("no-such-file.txt"));
}
```

兩行輸出都是 `Err(Os { code: 2, kind: NotFound, message: "No such file or directory" })`。`?` 遇到 `Ok` 時取出裡面的值，遇到 `Err` 時讓目前的函式立刻回傳這個錯誤。成功的結果仍然要自己包進 `Ok`。

Dart 的例外不必寫任何東西就會往外傳。把 `read_limit` 改寫成 Dart 時，讀程式的人從讀取檔案的那一行看不出函式可能在那裡離開。在 Rust，函式中途因為錯誤而離開的位置寫著 `?` 或 `return`，讀程式時找得到；最後一行直接寫出另一個函式的 `Result` 時，錯誤也會交給呼叫端，例如前面的 `parse_gigabytes`。

用 `?` 離開函式時，已經建立的值照常釋放，所以開啟的檔案不必在每個離開的位置各關一次。

## ? 對函式回傳型別的要求

`?` 會讓目前的函式回傳錯誤，所以函式的回傳型別也要能表示錯誤。在沒有回傳值的 `main` 裡使用時無法編譯：

```rust
use std::fs;

fn main() {
    let text = fs::read_to_string("limit.txt")?;
    println!("{text}");
}
```

```text
error[E0277]: the `?` operator can only be used in a function that returns `Result` or `Option` (or another type that implements `FromResidual`)
 --> src/main.rs:4:47
  |
3 | fn main() {
  | --------- this function should return `Result` or `Option` to accept `?`
4 |     let text = fs::read_to_string("limit.txt")?;
  |                                               ^ cannot use the `?` operator in a function that returns `()`
```

`()` 是「沒有內容」的型別，沒有寫回傳型別的函式回傳的就是它。`main` 也可以宣告成回傳 `Result`：結束時若是 `Err`，程式會把錯誤印到標準錯誤輸出，並以結束碼 1 結束。

回傳 `Option` 的函式不能直接對 `Result` 使用 `?`，反過來也一樣，因為 `None` 沒有錯誤可以帶，而 `Err` 的內容直接丟掉時，程式碼上看不出來。`Option` 用 `ok_or(錯誤)` 補上原因後變成 `Result`；`Result` 用 `ok()` 丟掉原因後變成 `Option`，寫出這個動作，讀的人就知道原因是刻意捨棄的。

`?` 往外傳之前，會先把錯誤轉成函式宣告的錯誤型別。步驟產生的錯誤與宣告的型別不同，而且沒有轉換的規則時，錯誤同樣是 E0277；怎麼讓好幾種錯誤合成一種，在 [把不同來源的錯誤合成一種型別：From、map_err 與 Box dyn Error](/programming/rust/basic/04-absence-and-failure/custom-error-types/)。

## 忽略 Result 時的警告

呼叫函式之後，沒有使用它回傳的 `Result` 時，編譯器提出警告：

```rust
use std::fs;

fn main() {
    fs::remove_file("no-such-file.txt");
    println!("完成");
}
```

```text
warning: unused `Result` that must be used
 --> src/main.rs:4:5
  |
4 |     fs::remove_file("no-such-file.txt");
  |     ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
  |
  = note: this `Result` may be an `Err` variant, which should be handled
```

程式仍然能執行，刪除失敗而畫面印出「完成」。確定不需要處理時，寫成 `let _ = fs::remove_file(...);`，警告就會消失，讀的人也知道這是決定過的；旁邊適合寫一句註解，說明失敗為什麼沒有關係。怎麼確認每一種失敗都不需要處理，在 [用 let _ 略過錯誤的條件：中斷連線失效的案例與控制先後的測試](/programming/rust/advanced/ignored-errors/)。

## 依錯誤的種類分開處理

`io::Error` 帶著一個種類 `io::ErrorKind`，用 `kind()` 取得，可以直接比對，不必檢查訊息的文字：

```rust
use std::{fs, io};

fn label_message(path: &str) -> String {
    match fs::read_to_string(path) {
        Ok(text) => text,
        Err(error) if error.kind() == io::ErrorKind::NotFound => "沒有設定名稱".to_string(),
        Err(error) if error.kind() == io::ErrorKind::PermissionDenied => "沒有權限讀取".to_string(),
        Err(error) => format!("讀取失敗：{error}"),
    }
}

fn main() {
    println!("{}", label_message("no-such-file.txt"));
    println!("{}", label_message("/"));
}
```

```text
沒有設定名稱
讀取失敗：Is a directory (os error 21)
```

比對式後面的 `if` 是附加條件，兩者都符合時才採用這個分支。讀取 `/` 的結果取自 macOS，其他系統的訊息可能不同。檔案不存在在這裡是正常情形，沒有權限要由使用者處理，其餘的失敗則保留原本的錯誤。這個函式回傳的是直接顯示在畫面上的文字，所以把失敗也寫成文字；呼叫端還要使用名稱本身時，應該回傳 `Result`。這與 Dart 寫好幾個 `on PathNotFoundException`、`on FileSystemException` 的用途相同。

## 案例：讀取失敗被記成其他使用者

這個案例與下一個案例都取自一支磁碟監控程式。兩處的第一版都能編譯，測試也通過，錯誤是合併之前審查程式碼時發現的。

這支程式的背景服務只接受同一位使用者的連線。`is_same_user` 有三種結果：`Ok(true)` 是本人，`Ok(false)` 確定是別人，`Err` 是讀不到對方的身分。第一版這樣處理：

```rust
match is_same_user(&stream) {
    Ok(true) => start_connection(stream, connections, handler),
    // 無法確定是誰時也拒絕
    Ok(false) | Err(_) => {
        connections.log_rejected("other_user");
        Ok(())
    }
}
```

比對式中間的 `|` 表示符合任一種都執行同一段，`_` 表示不使用錯誤的內容。無法確定身分時拒絕連線是對的，差錯在紀錄：讀取失敗也寫成 `other_user`，看日誌的人會以為有別的使用者想連線，真正的錯誤則被丟掉，無從查起。

修正後的函式用 `?` 把讀取失敗交給呼叫端，由呼叫端記下實際的錯誤，仍然不接受連線：

```rust
fn admit(
    stream: UnixStream,
    is_same_user: PeerCheck,
    connections: &Arc<Connections>,
    handler: &Handler,
) -> io::Result<()> {
    // 讀不到使用者編號時由 ? 回傳錯誤：一樣不接受，但不能說是別的使用者
    if is_same_user(&stream)? {
        start_connection(stream, connections, handler)
    } else {
        connections.log_rejected("other_user");
        Ok(())
    }
}
```

`UnixStream` 是這條連線；`PeerCheck` 是這支程式替一種函式取的型別名稱，所以參數 `is_same_user` 可以呼叫；`Connections` 與 `Handler` 是這支程式自己的型別，`Arc` 讓多個執行緒共用同一個值；這裡只需要看 `is_same_user(&stream)?` 那一行。`io::Result<()>` 是 `Result<(), io::Error>` 的簡寫。`is_same_user(&stream)?` 取出來的是 `bool`，所以 `if` 只需要處理知道答案的情形。

## 案例：所有讀取失敗都說成需要權限

同一支程式要讀取 App 的設定檔，才能把資料夾對應到 App 的名稱。第一版把讀不到的情形全部歸成沒有權限：

```rust
match read(&container) {
    Ok(id) if is_bundle_id(&id) => Ok(Some(id)),
    // 讀取失敗，或讀到的不是 bundle ID：都不可當成名稱
    _ => Err(IdentifyError::PermissionDenied),
}
```

檔案不存在、內容不正確、系統不支援，都會顯示「無法辨識，需要權限」。使用者照著開啟權限之後，畫面仍然會顯示無法辨識。修正後依種類分開：

```rust
let reason = match read(&container) {
    Ok(id) if is_bundle_id(&id) => return Ok(Some(id)),
    // 讀到的不是 bundle ID，可能是錯誤訊息，不可當成名稱
    Ok(_) => UnavailableReason::ReadFailed,
    // 只取錯誤的種類，錯誤內容不往外傳
    Err(error) => match error.kind() {
        io::ErrorKind::PermissionDenied => UnavailableReason::PermissionDenied,
        io::ErrorKind::Unsupported => UnavailableReason::NotSupported,
        _ => UnavailableReason::ReadFailed,
    },
};
Err(IdentifyError::BundleIdUnavailable(reason))
```

第一個比對分支用 `return` 直接離開函式，其餘的分支各產生一個原因放進 `reason`。內容不正確也歸在 `ReadFailed`，不再說成權限不足。錯誤的內容可能含有路徑，所以這裡刻意只留下種類，不往外傳。

兩版的最後一個分支都用了 `_`，意思卻不同。第一版用 `_` 把其餘的失敗全部當成權限不足；修正後用 `_` 把沒有列出的失敗記成讀取失敗，這對每一種原因都成立。

連線紀錄與權限提示的案例有同一個判斷依據：用 `_` 或 `Err(_)` 合併處理好幾種失敗時，後面寫的紀錄或訊息要對其中每一種都成立。只對其中一種成立時，看紀錄的人會照著錯的原因去查。

## 依呼叫端的需要選擇錯誤的處理位置

處理錯誤的位置取決於哪裡有足夠的資訊決定下一步：

- **替代做法在目前的函式裡就能決定**：就地處理，例如設定檔不存在時使用預設值。
- **下一步要由呼叫端決定**：用 `?` 往外傳。讀取檔案的函式沒有畫面與重試規則的資訊，顯示訊息或重試由呼叫它的程式決定。
- **失敗代表程式寫錯，繼續執行沒有意義**：`expect`，或不附理由的 `unwrap`。遇到 `Err` 時會 panic，也就是中止目前的執行緒，`unwrap` 的訊息是 ``called `Result::unwrap()` on an `Err` value``，後面接著錯誤的內容。它們的行為與適合的位置在 [Option 與 let else：取值、預設值與提早離開](/programming/rust/basic/04-absence-and-failure/option-let-else/)。

錯誤往外傳時，要用哪一種錯誤型別取決於呼叫端拿它做什麼，選擇的方式在 [把不同來源的錯誤合成一種型別：From、map_err 與 Box dyn Error](/programming/rust/basic/04-absence-and-failure/custom-error-types/)。沒有值而且不需要說明原因時，用 `Option` 就夠了，例如在清單裡找不到一個名稱。
