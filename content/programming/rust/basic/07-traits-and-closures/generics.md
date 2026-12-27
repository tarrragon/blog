---
title: "泛型：型別參數、條件與推斷"
date: 2026-12-26
description: "說明函式與 struct 的型別參數怎麼寫、為什麼比較或列印之前要先寫出條件、編譯器回報無法推斷型別時要補在哪裡、怎麼讓參數同時接受 &str、String 與 PathBuf，並對照 Dart 的泛型在推斷不出來時的行為"
weight: 2
tags: ["rust", "generics", "trait", "dart"]
---

泛型讓函式或型別使用「之後才決定的型別」，`Vec<T>` 與 `Option<T>` 都是泛型。本篇說明怎麼替函式宣告型別參數、對參數的操作為什麼要先寫出條件、泛型的 `struct` 與只給某種型別的方法、編譯器無法推斷型別時的錯誤與補法、`impl AsRef<Path>` 這種接受多種型別的參數，以及什麼時候不需要泛型。

條件用 trait 表達，trait 的宣告與 `E0277` 的讀法在 [trait：讓不同的型別提供相同的方法](/programming/rust/basic/07-traits-and-closures/traits/)。輸出取自 rustc 1.101.0，Dart 的行為用 3.11.1 執行過。

## 型別參數與它的條件

型別參數寫在名稱之後的尖括號裡，習慣用 `T`。以下的函式從一串值裡找出最大的，還不能編譯：

```rust
fn largest<T>(items: &[T]) -> Option<&T> {
    let mut items = items.iter();
    let mut best = items.next()?;
    for item in items {
        if item > best {
            best = item;
        }
    }
    Some(best)
}

fn main() {
    println!("{:?}", largest(&[1, 5, 2]));
}
```

```text
error[E0369]: binary operation `>` cannot be applied to type `&T`
 --> src/main.rs:5:17
  |
5 |         if item > best {
  |            ---- ^ ---- &T
  |            |
  |            &T
  |
help: consider restricting type parameter `T` with trait `PartialOrd`
  |
1 | fn largest<T: std::cmp::PartialOrd>(items: &[T]) -> Option<&T> {
  |             ++++++++++++++++++++++
```

`next` 取出下一個元素，清單是空的時得到 `None`，`?` 讓函式直接回傳 `None`。錯誤出在比較的那一行：`T` 可以是任何型別，其中有些不能比較大小，所以函式裡能對 `T` 做的事，只有宣告裡寫明的條件允許的那些。把宣告改成 `fn largest<T: PartialOrd>(...)`，表示 `T` 必須能比較，程式就能編譯，`largest(&["b", "c", "a"])` 也能使用，得到 `Some("c")`。

條件寫在宣告上，錯誤因此出現在正確的位置：函式內部用了沒有寫明的操作時，錯誤在函式裡；呼叫端傳入不符合的型別時，錯誤在呼叫的那一行。

好幾個條件用 `+` 連接，例如 `T: PartialOrd + Debug`。條件較長時寫在 `where` 後面，意思相同。`Debug` 與 `Display` 要先從 `std::fmt` 匯入，`PartialOrd` 與 `Clone` 由標準函式庫自動匯入：

```rust
use std::fmt::Display;

fn report<K, V>(key: K, value: V) -> String
where
    K: Display,
    V: Display + PartialOrd<u64>,
{
    let mark = if value > 100 { "！" } else { "" };
    format!("{key} {value}{mark}")
}
```

`&impl Describe` 這種參數也是泛型，只是沒有替型別取名。需要在兩個位置使用同一種型別時，才要寫出名稱，例如 `fn pick<T>(first: T, second: T) -> T` 要求兩個參數與回傳值是同一種型別。

Dart 的 `T extends Comparable<T>` 用途相同，條件是一個上層型別；Rust 的條件是型別實作了哪些 trait。

## 泛型的 struct 與限定型別的方法

`struct` 也可以有型別參數。以下的 `Recent` 只保留最近的幾筆資料：

```rust
use std::collections::VecDeque;

struct Recent<T> {
    items: VecDeque<T>,
    limit: usize,
}

impl<T> Recent<T> {
    fn new(limit: usize) -> Self {
        Self {
            items: VecDeque::new(),
            limit,
        }
    }

    fn add(&mut self, item: T) {
        if self.items.len() >= self.limit {
            self.items.pop_front();
        }
        self.items.push_back(item);
    }
}

impl Recent<u64> {
    fn total(&self) -> u64 {
        self.items.iter().sum()
    }
}

fn main() {
    let mut recent = Recent::new(2);
    for size in [1u64, 2, 3] {
        recent.add(size);
    }
    println!("{}", recent.total());
}
```

輸出是 `5`，因為只留下 2 與 3。`impl<T> Recent<T>` 的方法適用每一種 `T`，`impl` 後面的 `<T>` 先宣告這個名稱。`impl Recent<u64>` 的方法只給存放 `u64` 的 `Recent`，存放文字時呼叫 `total` 會得到 `E0599`，並註明 ``the method was found for `Recent<u64>` ``。

`Recent::new(2)` 沒有寫明 `T`，編譯器從後面的 `add(size)` 得知是 `u64`。

## 編譯器無法推斷型別時的錯誤與補法

編譯器會替每一種實際使用的型別各產生一份程式碼，所以每次呼叫都要能決定 `T` 是什麼。以下的 `retry` 執行一個動作，失敗時再試一次。它只用來說明型別的推斷，什麼錯誤適合重試、什麼動作可以重複，在 [用泛型函式包住重試：FnMut、可以重複的動作與磁碟已滿的案例](/programming/rust/advanced/retry-with-fnmut/)。呼叫時傳入的動作一定失敗，沒有任何地方說明成功時是什麼型別：

```rust
fn retry<T>(mut action: impl FnMut() -> Result<T, String>) -> Result<T, String> {
    action().or_else(|_| action())
}

fn main() {
    let result = retry(|| Err("磁碟已滿".to_string()));
    println!("{}", result.is_err());
}
```

```text
error[E0282]: type annotations needed for `Result<_, String>`
 --> src/main.rs:6:9
  |
6 |     let result = retry(|| Err("磁碟已滿".to_string()));
  |         ^^^^^^            --------------------------- type must be known at this point
```

`or_else` 在結果是 `Err` 時執行傳入的閉包。`impl FnMut() -> ...` 表示接受一個可以重複呼叫、也允許修改外面變數的閉包，說明在 [閉包：捕捉變數、Fn 的三種條件與存進欄位](/programming/rust/basic/07-traits-and-closures/closures/)。`Result<_, String>` 的底線就是推斷不出來的部分。補上型別常用的位置是：

- **寫在變數上**：`let result: Result<(), String> = retry(...);`，`()` 表示成功時沒有內容。
- **寫在呼叫的名稱後面**：`retry::<()>(...)`，`::<...>` 直接指定型別參數。結果沒有存進變數，或型別參數不出現在回傳值時，不能寫在變數上，可以用這一種。

編譯器提示裡的 `T` 只是代表要填的位置，照抄會得到 `E0425`，要換成實際的型別。例如結果沒有存進變數時，提示是 `Err::<T, String>(...)`，寫成 `Err::<(), String>(...)` 就能編譯，效果與 `retry::<()>` 相同。

`collect` 與 `parse` 最常遇到同一類錯誤，代碼可能是 `E0283` 或 `E0284`，第一行同樣是 `type annotations needed`，因為兩者的結果型別由使用結果的程式決定。只需要指定外層時，內層用底線交給編譯器推斷：`collect::<Vec<_>>()`。

`sum` 的結果型別也由使用結果的程式決定，放在比較裡時，另一邊的型別不一定足以決定它。`total` 是 `u64` 時，`assert_eq!(total, (1..=3).sum())` 通常能編譯；同一個程式用到 `serde_json` 之後，就得到 `E0283`，訊息的其中一段說明成因：

```text
  = note: multiple `impl`s satisfying `u64: PartialEq<_>` found in the following crates: `core`, `serde_json`:
          - impl PartialEq for u64;
          - impl PartialEq<Value> for u64;
```

`PartialEq` 是 `==` 使用的 trait，`serde_json` 讓 `u64` 也能與 JSON 的 `Value` 比較，右邊因此有兩種可能。寫成 `(1..=3).sum::<u64>()` 就能編譯。測試的程式碼沒有修改，只是開始使用一個套件，也可能出現這個錯誤，所以要看 `note` 列出的是哪些套件，不必懷疑自己的算式。實測用的是 `serde_json` 1.0.157，只寫在 `Cargo.toml` 而程式沒有用到時，錯誤不會出現。

一支磁碟監控程式把一個只用來寫檔的函式改成泛型時，原本能編譯的測試就出現這個錯誤：舊的宣告寫明成功時是 `()`，改成 `T` 之後，只回傳 `Err` 的測試就沒有線索。函式改成泛型之後，要預期一部分的呼叫端必須補上型別。

Dart 的 `T? retry<T>(T Function() action)` 遇到一定失敗的動作不會有錯誤。Dart 用例外表示失敗，`() => throw 'x'` 的型別是 `Never`，`T` 就推斷成 `Never`，程式繼續執行。Rust 的失敗是回傳值，`Err(...)` 只說明錯誤的型別，成功的型別沒有線索，編譯器不會替它選一個，所以要求寫清楚。

## 讓參數接受多種型別：AsRef 與 Into

參數寫成 `fn depth(path: &Path)` 時，呼叫端手上是 `PathBuf` 就要自己加上 `&`。直接寫 `depth(PathBuf::from("/a").join("b"))` 得到：

```text
error[E0308]: mismatched types
...
  |     ^^^^^^^^^^^^^^^^^^^^^^^^^ expected `&Path`, found `PathBuf`
...
help: consider borrowing here
```

標準函式庫的 `File::open` 卻能直接接受 `"a.txt"`、`String` 與 `PathBuf`，因為它的參數是「任何能當成 `&Path` 使用的型別」：

```rust
use std::path::{Path, PathBuf};

fn depth(path: impl AsRef<Path>) -> usize {
    path.as_ref().components().count()
}

fn main() {
    println!("{}", depth("/a/b"));
    println!("{}", depth(String::from("/a")));
    println!("{}", depth(PathBuf::from("/a").join("b/c")));
}
```

```text
3
2
4
```

`components` 把路徑拆成一層一層，開頭的 `/` 也算一層。`AsRef<Path>` 是標準函式庫的 trait，`as_ref()` 取得 `&Path`。另一個類似的 trait 是 `Into<String>`，用在函式要擁有內容的參數：`fn rename(name: impl Into<String>)` 可以接受 `&str` 與 `String`，傳入 `String` 時不必再複製。

這種寫法讓呼叫的位置比較短，代價是宣告比較難讀。給很多地方使用的函式庫函式值得這樣寫；只在自己的程式裡使用幾次時，寫 `&Path` 就夠了：呼叫端的 `PathBuf` 加上 `&`，文字則用 `Path::new("/a")` 或 `Path::new(&name)` 轉成 `&Path`。磁碟監控程式在 Windows 自己寫了一個與標準函式庫同名的連線型別，它的連線函式 `connect` 的參數寫成 `impl AsRef<Path>`，因為要讓原本呼叫標準函式庫的程式完全不必修改。

直接傳入 `PathBuf` 而不是 `&PathBuf` 時，所有權會交給函式，之後不能再使用。呼叫端還要用到它時，仍然要傳入參考。

## 使用泛型的依據

泛型的好處是同一段程式只寫一次，而且在編譯時檢查型別；代價是宣告較長、錯誤訊息較複雜，每一種型別各產生一份程式碼也會增加編譯時間。依實際的需要決定：

- **目前只有一種型別會使用**：寫具體的型別，例如 `&[u64]`。之後需要第二種時再改成泛型，編譯器會指出要補上的條件。
- **同一段邏輯已經替兩種型別各寫了一份**：改成泛型，條件只寫函式內部真的用到的 trait。多寫的條件會排除本來能用的型別。
- **型別要到執行時才知道，或要把不同的型別放進同一個集合**：泛型做不到，因為型別在編譯時就決定了，改用 `dyn Trait`，選擇的方式在 [trait：讓不同的型別提供相同的方法](/programming/rust/basic/07-traits-and-closures/traits/) 的〈impl Trait、dyn Trait 與 enum 的選擇依據〉。
