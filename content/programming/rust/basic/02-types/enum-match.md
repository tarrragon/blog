---
title: "enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result"
date: 2026-12-25
description: "用 Rust 的列舉表示一個值可能處於的幾種情形、用 match 取出各情形的資料，說明漏寫情形時的編譯錯誤、萬用比對式的代價，以及標準函式庫用同一套機制表示沒有值與失敗，並對照 Dart 的 sealed class"
weight: 2
tags: ["rust", "enum", "pattern-matching", "dart"]
---

一個值只會是幾種情形之一時，Rust 用 `enum` 表示。本篇依序說明宣告各種情形與它們帶的資料、用 `match` 依情形取出資料、漏寫一種情形時的編譯錯誤、替情形加上條件、只處理一種情形的 `if let`、標準函式庫用同一套機制定義的 `Option` 與 `Result`，以及一組值該用 `struct` 還是 `enum` 的選擇依據。對照的對象是 Dart 的 `enum`、`sealed class` 與 `switch`。`Option` 與 `Result` 在這裡只交代它們是什麼；取值與給預設值的方法在 [Option 與 let else：取值、預設值與提早離開](/programming/rust/basic/04-absence-and-failure/option-let-else/)，錯誤怎麼往外傳在 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/)。

範例都是完整的程式，可以整段貼進 `src/main.rs` 執行；例外是說明 `Option` 與 `Result` 的那一節，裡面簡化過的宣告，以及取自一支真實磁碟監控程式的函式，都不能單獨執行。錯誤訊息取自 rustc 1.101.0，只節錄指出錯誤位置與正文用到的部分。

## 每種情形帶不同的資料

`enum`（列舉）列出一個型別的全部情形，每一種情形可以各自帶不同的資料。Rust 的文件把一種情形稱為變體（variant），本篇一律寫「情形」。以下表示一次讀取磁碟容量的結果：

```rust
enum Sample {
    Available(u64),
    Unreadable { reason: String },
    Paused,
}

fn title(sample: Sample) -> String {
    match sample {
        Sample::Available(gigabytes) => format!("{gigabytes} GB"),
        Sample::Unreadable { reason } => format!("無法讀取：{reason}"),
        Sample::Paused => "暫停".to_string(),
    }
}

fn main() {
    println!("{}", title(Sample::Available(120)));
    println!("{}", title(Sample::Unreadable { reason: "權限不足".to_string() }));
    println!("{}", title(Sample::Paused));
}
```

```text
120 GB
無法讀取：權限不足
暫停
```

`Available` 帶一個沒有名稱的值，`Unreadable` 帶有名稱的欄位，`Paused` 不帶資料。一個 `Sample` 的值在任何時刻只會是其中一種，所以「讀取失敗，同時又有可用容量」這種互相矛盾的組合無法寫出來。

`format!` 產生一個 `String`，大括號裡可以直接寫變數名稱。直接寫在程式碼裡的文字型別是 `&str`，內容固定，與 `String` 不同，所以要用 `to_string()` 轉成 `String` 才能回傳，兩者的差別在 [String 與 &str：擁有的文字、借用的文字與位元組位置](/programming/rust/basic/03-ownership/string-and-str/)。

同樣的資料用一個 `struct` 表示時，要有可用容量、失敗原因與是否暫停三個欄位，其中哪幾個有意義由使用的人自己判斷。欄位的組合比實際的情形多，多出來的組合都是可能的錯誤來源。

Dart 的 `enum` 每個值都是編譯時就固定的常數，不能帶執行時才知道的資料，例如這一次讀到的容量或失敗原因；要做到同一件事，用 `sealed class` 加上每種情形一個子類別。列出固定的幾個值，以及讓每種情形帶不同的資料，在 Rust 都用 `enum`。

## match 依情形取出資料

`match` 比對一個值屬於哪一種情形，執行對應的比對分支（match arm）。一個比對分支由箭頭 `=>` 分成兩邊，左邊是比對式（pattern），右邊是結果。比對式確認情形，並把該情形帶的資料放進新的變數：`Sample::Available(gigabytes)` 比對成功時，裡面的數字就放進 `gigabytes`。

資料只能在確認情形之後取得。繞過 `match` 直接讀取時，編譯器回報沒有這個欄位：

```rust
enum Sample {
    Available(u64),
    Paused,
}

fn main() {
    let sample = Sample::Available(120);
    println!("{}", sample.0);
    let _ = Sample::Paused;
}
```

```text
error[E0609]: no field `0` on type `Sample`
 --> src/main.rs:8:27
  |
8 |     println!("{}", sample.0);
  |                           ^ unknown field
```

`sample.0` 是讀取第一個沒有名稱的欄位的寫法。這裡的 `sample` 雖然看得出是 `Available`，編譯器依據的是型別：`Sample` 也可能是 `Paused`，而 `Paused` 沒有數字可讀。`main` 的最後一行只是用到 `Paused`，避免編譯器另外提出警告，與這個錯誤無關。

`match` 是運算式（expression），整個 `match` 會得到被選中的比對分支的值，所以 `title` 函式直接把它當成回傳值。每個比對分支的結果型別必須相同；用 `return` 這類寫法直接離開的比對分支不產生結果，不受這個限制。

## match 的完整性檢查

`match` 必須涵蓋全部情形。把本篇第一個範例的 `title` 函式裡處理 `Paused` 的那一行刪掉：

```text
error[E0004]: non-exhaustive patterns: `Sample::Paused` not covered
  --> src/main.rs:8:11
   |
 8 |     match sample {
   |           ^^^^^^ pattern `Sample::Paused` not covered
```

這項檢查的用處在修改既有的型別時最明顯。替 `Sample` 新增一種情形之後，程式裡每一個還沒處理它的 `match` 都會變成編譯錯誤，編譯器列出的錯誤位置就是要修改的位置。Dart 對 `sealed class` 的 `switch` 也做同樣的檢查，漏寫時同樣是編譯錯誤。

底線 `_` 是萬用比對式（wildcard pattern），符合任何還沒列出的情形，角色等同 `switch` 的 `default`。寫了 `_` 之後，新增的情形會直接歸到那個比對分支，編譯器不再指出這個 `match`。逐一列出情形與使用 `_`，適合的條件不同：

- **逐一列出**：新增情形時，這個 `match` 很可能需要不同的處理，例如把狀態轉成畫面文字。代價是每次新增情形都要回來補一個比對分支。
- **使用 `_`**：只有少數幾種情形需要處理，其餘的情形，包括日後新增的，都用同一種處理方式也不會出錯，例如處理事件的 `match` 收到結束事件時離開程式，其他事件都忽略。代價是新情形需要處理時，編譯器不會提醒。

有些 `match` 無法逐一列出，需要 `_`。比對文字時，值列舉不完；比對整數而只列出個別數字時也是，不過整數可以用 `0..=9`（0 到 9）與 `10..`（10 以上）這類範圍涵蓋全部。別人的套件把 `enum` 標記成日後可能增加情形時，例如標準函式庫的 `io::ErrorKind`，編譯器同樣要求 `_`，因為套件升級之後會出現現在還不存在的情形。

## 替情形加上條件與 if let

比對式後面可以用 `if` 加上條件，稱為附加條件（match guard）。只需要處理一種情形時，`if let` 比完整的 `match` 簡短：

```rust
enum Sample {
    Available(u64),
    Paused,
}

fn level(sample: &Sample) -> &'static str {
    match sample {
        Sample::Available(gigabytes) if *gigabytes < 10 => "不足",
        Sample::Available(_) => "正常",
        Sample::Paused => "暫停",
    }
}

fn main() {
    println!("{}", level(&Sample::Available(5)));
    println!("{}", level(&Sample::Available(120)));
    println!("{}", level(&Sample::Paused));

    let sample = Sample::Available(120);
    if let Sample::Available(gigabytes) = sample {
        println!("可用 {gigabytes} GB");
    }
}
```

```text
不足
正常
暫停
可用 120 GB
```

`match` 由上往下比對，採用第一個符合的比對分支。帶附加條件的比對分支不算涵蓋了該情形，因為條件可能不成立，所以後面仍然需要一個沒有附加條件的 `Sample::Available(_)`；括號裡的底線表示有資料但用不到。

參數型別 `&Sample` 表示函式只借來讀取，呼叫時也要在值的前面寫 `&`。因此取出的 `gigabytes` 是指向數字的參考（reference），比較大小時用 `*` 取得它指向的值。借來使用的規則在 [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)。回傳型別 `&'static str` 是直接寫在程式碼裡的文字的型別，`'static` 表示它在整個執行期間都存在。

`if let` 的等號左邊是比對式，右邊是要比對的值，符合時執行大括號裡的內容，不符合時略過。它與 `_` 有同樣的代價：新增情形時，編譯器不會指出這個 `if let`。

## 標準函式庫的 Option 與 Result

`Option` 與 `Result` 是標準函式庫裡的兩個 `enum`，分別表示「可能沒有值」與「可能失敗」。簡化後的宣告如下，`T` 與 `E` 是使用時才決定的型別，與 Dart 的泛型相同：

```rust
enum Option<T> {
    None,
    Some(T),
}

enum Result<T, E> {
    Ok(T),
    Err(E),
}
```

它們是普通的列舉，所以用 `match` 取值時漏掉 `None` 或 `Err` 同樣不能編譯。`Some`、`None`、`Ok` 與 `Err` 很常用，寫的時候可以省略前面的 `Option::` 與 `Result::`。

Rust 用 `Option<String>` 表示可能沒有的字串，對應 Dart 的 `String?`；Rust 沒有 `null`。預期中的失敗則用回傳的 `Result` 表示，角色相當於 Dart 拋出的例外，差別是從函式的宣告就看得出它可能失敗。

以下取自一支磁碟監控程式，這個函式產生選單列上的文字。`DiskSpace` 是保存總容量與可用容量的 `struct`，`format_bytes` 把位元組數轉成 `4.8 GB` 這樣的文字：

```rust
/// 讀不到時顯示「無法讀取」，不顯示 0，以免看起來像磁碟已滿。
fn title(sample: &io::Result<DiskSpace>) -> String {
    match sample {
        Ok(space) => format_bytes(space.available_bytes),
        Err(_) => "無法讀取".to_owned(),
    }
}
```

`io::Result<DiskSpace>` 是錯誤型別固定為輸入輸出錯誤的 `Result`，`to_owned()` 用在文字上時與 `to_string()` 的結果相同。`space` 也是參考，用點號讀取欄位時，編譯器會自動找到它指向的值，不必寫 `*`。讀取函式若改用數字 0 表示失敗，畫面會顯示 0，與磁碟用完無法區分；用 `Result` 表示時，失敗是型別的一部分，寫 `match` 的人必須決定失敗要顯示什麼。

`Option` 與 `Result` 另有 `unwrap()` 與 `expect()` 方法，略過失敗的處理直接取值，代價是遇到 `None` 或 `Err` 時中止目前的執行緒，這種中止稱為 panic；發生在 `main` 所在的執行緒時，整支程式跟著結束。讀程式時看到它們，就知道寫的人認為那裡不會失敗，或還沒處理失敗。另一種常見的寫法是在運算式結尾加上 `?`：成功時取出值，失敗時讓目前的函式提早回傳那個錯誤，用法在 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/)。

## 選擇 struct 或 enum

選擇的依據是幾個值是否同時存在。總容量與可用容量同時存在，用 `struct`；讀到容量、讀取失敗與暫停只會發生其中一種，用 `enum`。`struct` 與 `enum` 可以互相包含：

- **`enum` 的情形裡放 `struct`**：某一種情形帶著一組同時存在的值，例如 `Result<DiskSpace, io::Error>` 成功時帶著一個 `DiskSpace`。
- **`struct` 的欄位是 `Option`**：某個值可能沒有，而它有沒有與其他欄位無關，例如使用者可以不填的電話。
- **`struct` 的欄位是自己宣告的 `enum`**：各種情形都有共用的資料，例如每次讀取都有讀取時間，時間放在 `struct`，另一個欄位表示這次是哪一種情形。

`struct` 裡出現「某個欄位只有在另一個欄位是特定值時才有意義」的約定時，代表這幾個欄位是幾種不同的情形，改用 `enum` 之後，這項約定由編譯器檢查，不再依靠註解與記憶。

本篇第一個範例的 `title` 直接接收 `Sample`，是為了先不談參考；它只讀取內容，實際的程式會像 `level` 一樣接收 `&Sample`。照第一個範例的寫法把變數傳給 `title` 之後，原本的變數就不能再使用，原因在 [所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數](/programming/rust/basic/03-ownership/move-copy-clone/)。
