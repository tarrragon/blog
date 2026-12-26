---
title: "內部可變性：用 Cell 與 RefCell 在 &self 的方法裡修改欄位"
date: 2026-12-26
description: "說明只拿到共享參考時怎麼修改值的一部分、Cell 與 RefCell 的差別、借用的檢查改到執行時之後會在什麼情形 panic、只設定一次的 OnceLock 與 LazyLock，以及什麼時候該用它們、什麼時候改成 &mut self 比較好"
weight: 6
tags: ["rust", "ownership", "interior-mutability", "dart"]
---

只有共享參考 `&T` 時，原則上不能修改內容。標準函式庫提供幾種型別，讓程式經由共享參考修改放在裡面的值，這種設計稱為內部可變性（interior mutability）。本篇說明什麼情形會需要它、`Cell` 與 `RefCell` 的用法、`RefCell` 在執行時檢查借用而造成的 panic、只設定一次的 `OnceLock` 與 `LazyLock`（對照 Dart 的 `late final`）、跨執行緒時對應的型別，以及使用與不使用的依據。

兩種參考的規則在 [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)，`&self` 與 `&mut self` 的差別在 [&self、&mut self 與 self：方法對值的讀取、修改與取得](/programming/rust/basic/03-ownership/self-receivers/)。輸出取自 rustc 1.101.0。

## 方法只有 &self 卻需要修改欄位

`&self` 的方法直接修改欄位時，得到 `E0594`：

```rust
struct Report {
    reads: u32,
}

impl Report {
    fn text(&self) -> String {
        self.reads += 1;
        String::from("可用 4.8 GB")
    }
}

fn main() {
    println!("{}", Report { reads: 0 }.text());
}
```

```text
error[E0594]: cannot assign to `self.reads`, which is behind a `&` reference
 --> src/main.rs:7:9
  |
7 |         self.reads += 1;
  |         ^^^^^^^^^^^^^^^ `self` is a `&` reference, so it cannot be written to
  |
help: consider changing this to be a mutable reference
  |
6 |     fn text(&mut self) -> String {
  |              +++
```

照提示改成 `&mut self` 是一般的做法。以下的情形不適合：

- **對呼叫端來說只是讀取**：計數與暫存的結果是內部的細節，`text` 改成 `&mut self` 會要求呼叫端持有可變參考。
- **方法的宣告由 trait（一組規定好的方法）規定成 `&self`**：實作的一方不能更改，例如測試用的假物件要記錄自己被呼叫幾次。

## Cell 與 RefCell：經由 &self 修改欄位

`Cell` 適合整數、`bool` 這類實作了 `Copy` 的值，`RefCell` 適合需要取得參考的值。以下的 `Report` 用 `Cell` 計算讀取的次數，用 `RefCell` 暫存算好的文字：

```rust
use std::cell::{Cell, RefCell};

struct Report {
    name: String,
    reads: Cell<u32>,
    cached: RefCell<Option<String>>,
}

impl Report {
    fn text(&self) -> String {
        self.reads.set(self.reads.get() + 1);
        let mut cached = self.cached.borrow_mut();
        cached
            .get_or_insert_with(|| {
                println!("計算");
                format!("{} 可用 4.8 GB", self.name)
            })
            .clone()
    }
}

fn main() {
    let report = Report {
        name: String::from("Macintosh HD"),
        reads: Cell::new(0),
        cached: RefCell::new(None),
    };
    println!("{}", report.text());
    println!("{}", report.text());
    println!("讀取 {} 次", report.reads.get());
}
```

```text
計算
Macintosh HD 可用 4.8 GB
Macintosh HD 可用 4.8 GB
讀取 2 次
```

`report` 沒有宣告成 `mut`，`text` 也只有 `&self`，兩個欄位仍然改變了。`Cell` 用 `get` 複製一份出來，用 `set` 換成新的值，另有 `replace` 與 `take` 換掉並取回舊的值。經由共享參考拿不到指向內容的參考，所以不會有「有人正在讀取時內容改變」的情形，也不需要任何檢查。

`get_or_insert_with` 在 `Option` 是 `None` 時執行閉包並存入結果，再取得內容，所以「計算」只印出一次。這個範例的文字算好之後不再改變，也可以改用〈只設定一次的值：OnceLock 與 LazyLock〉提到的 `OnceCell`，方法就能回傳 `&str`，不必複製；之後需要清除或重算時才要用 `RefCell`。

## RefCell：借用的規則改在執行時檢查

`RefCell` 的 `borrow` 取得共享的借用，`borrow_mut` 取得可變的借用。可以同時存在的組合與 `&`、`&mut` 相同：好幾個共享的借用，或一個可變的借用。檢查的時機不同，違反時程式能編譯，執行到那一行才 panic：

```rust
use std::cell::RefCell;

fn main() {
    let names = RefCell::new(vec!["Xcode"]);
    let first = names.borrow();
    names.borrow_mut().push("Safari");
    println!("{first:?}");
}
```

```text
thread 'main' panicked at src/main.rs:6:11:
RefCell already borrowed
```

`first` 代表這次借用，借用持續到它離開作用範圍，或呼叫 `drop(first)` 為止。一般的參考在最後一次使用之後就結束，`first` 不是，所以把 `println!` 移到 `borrow_mut` 之前仍然會 panic。用一般的變數寫同樣的程式，會在編譯時得到 `E0502`。

兩次借用也可能分在不同的函式，從任何一處都看不出衝突。例如走訪清單時呼叫傳入的閉包，而閉包又回頭修改同一份清單，以下是片段，`impl FnMut(u32)` 表示接受一個以 `u32` 為參數的閉包：

```rust
fn each(&self, mut action: impl FnMut(u32)) {
    for item in self.items.borrow().iter() {
        action(*item);
    }
}
```

`self.items` 是 `RefCell<Vec<u32>>`。`action` 執行的期間，`borrow` 的結果還在，閉包若呼叫一個會 `borrow_mut` 的方法就會 panic。避免的方法是讓借用在呼叫外面的程式之前結束：先用單獨一行 `let items = self.items.borrow().clone();` 複製一份，再走訪 `items`。存進變數的要是複製出來的內容，寫成 `let items = self.items.borrow();` 時借用仍然存在。`for item in self.items.borrow().clone()` 也不行：`for` 那一行產生的暫時值要到迴圈結束才釋放，`borrow` 的結果就是其中之一。

`try_borrow_mut` 在無法借用時回傳 `Err` 而不 panic。它適合借用失敗有合理處理方式的情形；一般的程式不應該出現這種失敗，出現就是設計有誤，panic 能讓它在測試時被發現。

## 只設定一次的值：OnceLock 與 LazyLock

值只會設定一次、之後只讀取時，用 `OnceLock` 或 `LazyLock`。內容設定之後不再改變，讀取時就不必檢查借用。以下用 `static` 宣告整個程式共用的值，它從程式啟動到結束都存在：

```rust
use std::sync::{LazyLock, OnceLock};

static LIMIT: OnceLock<u64> = OnceLock::new();

static IGNORED: LazyLock<Vec<String>> = LazyLock::new(|| {
    println!("建立清單");
    vec![String::from("/tmp"), String::from("/dev")]
});

fn main() {
    println!("{:?}", LIMIT.set(100));
    println!("{:?}", LIMIT.set(200));
    println!("{:?}", LIMIT.get());
    println!("{}", IGNORED.len());
    println!("{}", IGNORED.len());
}
```

```text
Ok(())
Err(200)
Some(100)
建立清單
2
2
```

`OnceLock` 由程式決定何時設定，第二次設定得到 `Err`，並交還沒有存進去的值。`LazyLock` 在第一次使用時執行閉包，之後都使用同一個結果。兩者都能放在 `static`，也能由好幾個執行緒使用，好幾個執行緒同時第一次使用時，只有一個會執行。同一個執行檔裡的測試也共用 `static` 的內容，一個測試設定之後，其他測試就不能再設定成別的值，例子在 [測試有時收不到日誌：tracing 的接收端與全程式的快取](/programming/rust/basic/05-testing/log-capture/)。只在單一執行緒使用時，`std::cell` 有對應的 `OnceCell` 與 `LazyCell`。

一支磁碟監控程式用 `OnceLock` 保存「這個系統有沒有提供某個介面」的查詢結果。答案在程式執行期間不會改變，第一次使用時查詢，之後直接讀取。

Dart 的頂層變數，以及宣告時寫了初始值的 `late final` 欄位，也在第一次使用時才計算，`LazyLock` 的作用與它們相同，只是 Rust 要寫出來。沒有初始值的 `late final` 由程式設定一次，比較接近 `OnceLock`。

## 跨執行緒時對應的型別

`Cell` 與 `RefCell` 沒有任何同步的機制，好幾個執行緒共用時，編譯器回報 `` `Cell<u32>` cannot be shared between threads safely ``。跨執行緒時依用途換成對應的型別，其中原子型別是好幾個執行緒可以同時修改的整數或 `bool`：

| 單一執行緒 | 好幾個執行緒             | 無法立刻取得時                                                |
| ---------- | ------------------------ | ------------------------------------------------------------- |
| `Cell`     | `AtomicU32` 這類原子型別 | 不會發生                                                      |
| `RefCell`  | `Mutex` 或 `RwLock`      | `RefCell` panic；`Mutex` 與 `RwLock` 等待其他執行緒放開       |
| `OnceCell` | `OnceLock`               | `get_or_init` 等待正在設定的執行緒完成；`get` 立刻回傳 `None` |
| `LazyCell` | `LazyLock`               | 等待正在執行閉包的執行緒完成                                  |

計數改用原子型別時，用 `fetch_add` 一次完成。分成讀取與寫入兩步時，兩個執行緒會互相蓋掉對方的結果。

`Mutex` 的 `lock` 等待鎖，所以在同一個執行緒重複鎖定時，程式可能一直停住，不像 `RefCell` 那樣立刻 panic，說明在 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。

## 使用內部可變性的依據

內部可變性把編譯時的檢查換成執行時的檢查，或限制只能整個換掉。能用 `&mut self` 表達時就不需要它：

- **修改是方法的主要目的**，例如加入一筆資料：用 `&mut self`。呼叫端從宣告就知道值會改變，借用的錯誤也在編譯時發現。
- **對呼叫端來說是讀取，修改的只是內部的細節**，例如計數、暫存結果：整數與 `bool` 用 `Cell`，算一次就不再改變的結果用 `OnceCell`，需要清除、重算或逐步修改的用 `RefCell`。
- **方法的宣告由 trait 或套件規定成 `&self`**：用這些型別保存要改變的欄位。trait 要求這個型別能由好幾個執行緒同時參考時（條件寫成 `Sync`），改用原子型別或 `Mutex`。
- **好幾個擁有者要共用同一份可以修改的資料**：單一執行緒用 `Rc<RefCell<T>>`，`Rc` 讓好幾個變數共同擁有同一個值；跨執行緒用 `Arc<Mutex<T>>`，說明在 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。

為了讓借用的錯誤消失而改用 `RefCell`，錯誤多半只是延後到執行時。編譯器指出兩個借用重疊時，先看能不能縮短其中一個，或把要修改的部分分成另一個欄位。
