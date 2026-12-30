---
title: "用只包一個欄位的型別區分單位"
date: 2026-12-26
description: "說明把位元組數與時間各包成自己的型別之後，傳錯參數為什麼會變成編譯錯誤、型別別名為什麼沒有這個效果、要替新的型別補上哪些運算、怎麼保證裡面的值一定合理、套件的型別缺少運算時怎麼改，以及哪些數字值得這樣做"
weight: 4
tags: ["rust", "newtype", "types", "dart"]
---

位元組數、毫秒與百分比在程式裡都是整數，傳錯位置時編譯器不會發現。把整數包進只有一個欄位的 `struct`，每種單位就有自己的型別，英文稱為 newtype。本篇說明單位混用造成的錯誤、包成型別之後的錯誤訊息、型別別名的差別、怎麼補上比較、加減與列印、怎麼用不公開的欄位保證內容合理、套件的型別不能用 `|` 合併時怎麼改、一支磁碟監控程式的時間型別，以及哪些數字值得包起來。對照的對象是 Dart 的 extension type 與 `extension`。

`struct` 的宣告與 `derive` 在 [struct 與 impl：欄位、方法與自動產生的行為](/programming/rust/basic/02-types/struct-impl/)。輸出取自 rustc 1.101.0。

## 單位不同而型別相同

以下的函式判斷一筆紀錄是否已經過期，三個參數都是 `i64`：

```rust
fn is_expired(now: i64, recorded_at: i64, keep: i64) -> bool {
    now - recorded_at > keep
}

fn main() {
    let now_millis = 1_060_000;
    let recorded_at_millis = 1_000_000;
    println!("{}", is_expired(now_millis, recorded_at_millis, 90));
    println!("{}", is_expired(recorded_at_millis, now_millis, 90_000));
}
```

```text
true
false
```

紀錄是 60 秒之前的，保留期限是 90 秒，兩次呼叫都應該得到「還沒過期」。第一次呼叫傳入以秒計算的 90，其他兩個引數卻是毫秒，結果錯誤；第二次把時間的順序寫反，相減得到負數，結果只是剛好正確。兩種寫法都能編譯，也沒有警告，變數名稱裡的 `millis` 只能提醒讀程式的人。

## 把每種單位包成型別

欄位沒有名稱的 `struct` 寫成 `struct Bytes(u64);`，用 `.0` 取出裡面的值。以下替位元組與時間各宣告一個型別：

```rust
#[derive(Debug, Clone, Copy)]
struct Bytes(u64);

#[derive(Debug, Clone, Copy)]
struct Millis(i64);

fn report(size: Bytes, at: Millis) {
    println!("{} 位元組，時間 {}", size.0, at.0);
}

fn main() {
    let size = Bytes(500);
    let at = Millis(1_000);
    report(at, size);
}
```

```text
error[E0308]: arguments to this function are incorrect
  --> src/main.rs:14:5
   |
14 |     report(at, size);
   |     ^^^^^^ --  ---- expected `Millis`, found `Bytes`
   |            |
   |            expected `Bytes`, found `Millis`
   ...
help: swap these arguments
```

順序寫反變成編譯錯誤，訊息還指出要交換。直接傳入整數也不行，呼叫端必須寫出 `Bytes(500)`，單位因此出現在呼叫的位置。包起來沒有額外的成本：`Bytes` 與 `u64` 一樣占 8 個位元組，執行時沒有差別。

這種寫法只分得出不同的種類。`is_expired` 的 `now` 與 `recorded_at` 都是時間點，都包成 `Millis` 之後，兩個寫反仍然能編譯；`keep` 是一段時間，改用標準函式庫的 `Duration`，或另外宣告一個表示時間長度的型別，才不會與時間點混用。

型別別名沒有這個效果。`type Bytes = u64;` 只是替 `u64` 取另一個名稱，`Bytes` 與 `Millis` 都是 `u64` 的別名時，順序寫反仍然能編譯。別名適合縮短很長的型別，不適合區分單位。

## 補上比較、運算與列印

新的型別預設沒有任何運算。兩個 `Bytes` 相加得到的錯誤是 `` cannot add `Bytes` to `Bytes` ``，要用到的才補上：

```rust
use std::fmt;
use std::ops::Add;

#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord)]
struct Bytes(u64);

impl Bytes {
    const fn from_gigabytes(value: u64) -> Self {
        Self(value * 1_000_000_000)
    }

    fn saturating_sub(self, other: Self) -> Self {
        Self(self.0.saturating_sub(other.0))
    }
}

impl Add for Bytes {
    type Output = Self;

    fn add(self, other: Self) -> Self {
        Self(self.0 + other.0)
    }
}

impl fmt::Display for Bytes {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{:.1} GB", self.0 as f64 / 1_000_000_000.0)
    }
}

fn main() {
    let cache = Bytes::from_gigabytes(4);
    let logs = Bytes(800_000_000);
    println!("{}", cache + logs);
    println!("{}", cache > logs);
    println!("{}", logs.saturating_sub(cache));
}
```

```text
4.8 GB
true
0.0 GB
```

比較與排序由 `derive` 產生，欄位有好幾個時依宣告的順序比較，規則在 [比較、排序與固定格式的文字：derive(Ord) 的欄位順序、max_by_key 與 parse 接受的內容](/programming/rust/basic/02-types/ordering-and-parsing/)。不能由 `derive` 產生的，用 `impl 行為 for 型別` 自己寫：每一種行為對應標準函式庫的一個 trait，也就是一組規定好名稱與參數的方法，說明在 [trait：讓不同的型別提供相同的方法](/programming/rust/basic/07-traits-and-closures/traits/)。加號對應 `Add`，`type Output = Self;` 指定結果的型別。`Display` 決定用 `{}` 印出的文字，它的 `fmt` 照這個寫法填寫即可；`write!` 的格式與 `println!` 相同，差別是把文字寫進 `f`。`Bytes` 實作了 `Copy`，所以方法直接寫 `self`，呼叫之後原本的值仍然能使用。`const fn` 的函式也能用來計算 `const` 的值。

只補上合理的運算，是這種寫法的另一項作用。兩個時間點相減得到一段時間，相加則沒有意義，不實作 `Add` 時，直接相加就無法編譯。`Bytes` 沒有實作一般的減法，寫減號無法編譯，要相減就使用 `saturating_sub`，相減時不會遇到 [變數與運算式：let、mut、遮蔽、區塊的值與整數型別](/programming/rust/basic/01-basics/variables-and-expressions/) 的〈超出範圍的運算〉說明的溢位。欄位沒有公開時，其他模組也不能取出 `.0` 自己計算。

## 用不公開的欄位保證內容合理

欄位沒有標示 `pub` 時，其他模組只能透過型別提供的函式建立值，檢查就可以集中在一處：

```rust
mod percent {
    #[derive(Debug, Clone, Copy)]
    pub struct Percent(u8);

    impl Percent {
        pub fn new(value: u8) -> Option<Self> {
            (value <= 100).then_some(Self(value))
        }

        pub fn get(self) -> u8 {
            self.0
        }
    }
}

use percent::Percent;

fn main() {
    println!("{:?}", Percent::new(80));
    println!("{:?}", Percent::new(180));
    println!("{}", Percent::new(5).map_or(0, Percent::get));
}
```

```text
Some(Percent(80))
None
5
```

`then_some` 在條件成立時得到 `Some`，`map_or` 在有值時把值交給 `Percent::get`，沒有值時用 0。在模組外面寫 `Percent(200)` 會得到 `E0423`，訊息說明欄位是私有的。接受 `Percent` 的函式因此不必再檢查範圍，因為拿得到 `Percent` 就表示已經檢查過。原本每個函式都要處理的錯誤，集中到資料進入程式的那一刻。

替它加上 `serde` 的 `Deserialize` 時要留意：`derive` 產生的程式直接填入欄位，不經過 `new`，讀到 200 也會成功。加上 `#[serde(try_from = "u8")]` 並實作 `TryFrom<u8>`，讀取時才會檢查。`serde` 的用法在 [serde 與一行一則訊息的連線：JSON 的讀寫、缺少的欄位與長度上限](/programming/rust/basic/08-system-and-data/serde-and-socket/)。

欄位標示 `pub` 時，任何地方都能直接建立這個型別的值，適合每個數值都合理、只想區分單位的型別。

## 套件的型別缺少運算：E0369

套件也用這種寫法區分設定，這些型別能做哪些運算，由套件的作者決定。呼叫 Windows API 的 `windows` 套件把每一組旗標（flag，每個位元代表一項設定的整數）各包成一個型別，合併旗標用的 `|` 對應標準函式庫的 trait `BitOr`，有的型別實作了它，有的沒有。以下用一個自己寫的套件 `files` 重現，`ShareMode` 有實作，`DeleteFlags` 沒有：

```rust
use std::ops::BitOr;

#[derive(Debug, Clone, Copy)]
pub struct ShareMode(pub u32);

impl BitOr for ShareMode {
    type Output = Self;

    fn bitor(self, other: Self) -> Self {
        Self(self.0 | other.0)
    }
}

pub const SHARE_READ: ShareMode = ShareMode(1);
pub const SHARE_WRITE: ShareMode = ShareMode(2);

#[derive(Debug, Clone, Copy)]
pub struct DeleteFlags(pub u32);

pub const DELETE: DeleteFlags = DeleteFlags(1);
pub const HIDE_NAME: DeleteFlags = DeleteFlags(2);
```

使用這個套件的程式用同樣的寫法，分別合併兩個 `ShareMode` 與兩個 `DeleteFlags`，只有 `DeleteFlags` 那一行不能編譯：

```rust
use files::{DELETE, HIDE_NAME, SHARE_READ, SHARE_WRITE};

fn main() {
    println!("{:?}", SHARE_READ | SHARE_WRITE);
    println!("{:?}", DELETE | HIDE_NAME);
}
```

```text
error[E0369]: no implementation for `DeleteFlags | DeleteFlags`
  --> app/src/main.rs:5:29
   |
 5 |     println!("{:?}", DELETE | HIDE_NAME);
   |                      ------ ^ --------- DeleteFlags
   |                      |
   |                      DeleteFlags
   |
note: `DeleteFlags` does not implement `BitOr`
  --> files/src/lib.rs:18:1
   |
18 | pub struct DeleteFlags(pub u32);
   | ^^^^^^^^^^^^^^^^^^^^^^ `DeleteFlags` is defined in another crate
```

`note` 指出缺少的 trait，最後一行指出型別來自另一個套件。`BitOr` 與 `DeleteFlags` 都不是自己的程式宣告的，所以也不能自己補上 `impl BitOr for DeleteFlags`，編譯器會回報 `E0117`。限制的理由在 [trait：讓不同的型別提供相同的方法](/programming/rust/basic/07-traits-and-closures/traits/) 的〈替別人的型別實作別人的 trait：孤兒規則〉。

欄位是公開的，所以可以取出整數合併，再包回原本的型別：

```rust
use files::{DELETE, DeleteFlags, HIDE_NAME};

fn delete_and_hide() -> DeleteFlags {
    DeleteFlags(DELETE.0 | HIDE_NAME.0)
}
```

取出 `.0` 之後只剩整數，編譯器不再檢查兩個旗標是不是同一組。`SHARE_READ | DELETE` 會得到 `E0308`，`DeleteFlags(DELETE.0 | SHARE_WRITE.0)` 則能編譯，結果同樣是 `DeleteFlags(3)`，看不出混入了另一組旗標。

自己宣告的 trait 可以替套件的型別實作，合併時就保留這項檢查：

```rust
use files::{DELETE, DeleteFlags, HIDE_NAME};

trait With {
    fn with(self, other: Self) -> Self;
}

impl With for DeleteFlags {
    fn with(self, other: Self) -> Self {
        Self(self.0 | other.0)
    }
}

fn main() {
    println!("{:?}", DELETE.with(HIDE_NAME));
}
```

```text
DeleteFlags(3)
```

`DELETE.with(SHARE_WRITE)` 會得到 `E0308`。代價是多一個 trait，呼叫的模組也要匯入它。選擇依合併的位置有幾處：只有一處時，把 `.0` 留在一個小函式裡，檢查那一個函式就能確認旗標沒有混用；分散在好幾處時，每一處都可能混用，用 trait 的方法才由編譯器檢查。一支磁碟監控程式在 Windows 刪除檔案時合併的就是這種旗標，合併只出現在一個函式，所以使用 `.0`。

Dart 的 `extension` 可以替別人的類別加上 `operator |`，原本沒有這個運算子的類別也能寫 `a | b`。Rust 的 trait 能替別人的型別加上自己命名的方法，兩個 `DeleteFlags` 之間的 `|` 則要由宣告它的套件提供。

## 案例：磁碟監控程式的時間型別

一支磁碟監控程式用 `Timestamp` 表示時間，裡面是從 1970 年起算的毫秒，以下節錄宣告與建立的部分：

```rust
/// UTC 時間，精確到毫秒。文字格式固定為 `2026-12-24T15:30:12.000Z`。
///
/// 只包一個整數，所以可以 `Copy`，也能直接比較先後。用獨立的型別而不是 `i64`，
/// 編譯器才會擋下「把 bytes 當成時間」這類錯誤。
#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub struct Timestamp(i64);

impl Timestamp {
    pub const fn from_unix_millis(millis: i64) -> Self {
        Self(millis)
    }

    pub const fn unix_millis(self) -> i64 {
        self.0
    }
}
```

欄位沒有公開，建立與取出的函式名稱都寫出單位，所以 `Timestamp::from_unix_millis(5)` 在呼叫的位置就看得出 5 是毫秒。這個型別另外決定了文字格式：它自己實作 `Display` 與讀取文字的 `FromStr`，寫進檔案與傳給其他程式時都使用同一種格式，不必在每個輸出的位置重複指定。讀取固定格式的文字時，`parse` 可能接受格式以外的寫法，檢查的方法在同一篇的〈先檢查格式再轉換〉。

同一支程式的容量則直接使用 `u64`，沒有包起來。欄位名稱寫成 `available_bytes`，而且程式從頭到尾只用位元組這一種單位，轉成 GB 只發生在顯示的時候。

## Dart 的 extension type

Dart 3.3 之後的 `extension type Bytes(int value) {}` 用途相近：把 `Millis` 或 `int` 傳給需要 `Bytes` 的參數時，編譯會失敗，執行時就是原本的 `int`。差別在轉成 `dynamic` 之後：`(Bytes(5) as dynamic) is Millis` 的結果是 `true`，兩種單位就分不出來。Rust 在不使用 `unsafe` 時沒有這種略過型別檢查的寫法，要轉成另一種單位一定要取出裡面的值重新包裝。用一般的 `class` 包起來時，Dart 執行時分得出來，但會多一個物件。

## 值得包成型別的數字

包成型別的代價是每次建立與取出都要多寫一層，用到的運算也要自己補上。依混用或超出範圍時能否被發現決定：

- **同一個函式有好幾個整數參數，而單位或種類不同**：值得，順序寫反會變成編譯錯誤。種類也相同的參數，例如開始與結束的時間，包成同一個型別沒有幫助，改成接收一個 `struct`，例如 `Period { start, end }`，呼叫端就必須寫出欄位名稱。
- **同一種資料在程式裡有兩種以上的單位**，例如秒與毫秒：值得，並在建立的函式名稱寫出單位。時間長度直接使用標準函式庫的 `Duration`，它的 `from_secs` 與 `from_millis` 就是這種設計。
- **數值有範圍或格式的限制**，例如百分比、使用者編號：值得，檢查集中在建立的函式。
- **只在一個函式裡計算的中間結果**，或整支程式只有一種單位、名稱已經寫明：不必，直接使用整數。

已經用整數寫好的程式，從最常傳錯的那一種開始改。把函式的參數改成新的型別之後，編譯器會列出每一處要跟著修改的位置。
