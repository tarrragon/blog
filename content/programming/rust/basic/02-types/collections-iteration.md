---
title: "集合與走訪：Vec、VecDeque、HashMap 與迭代器"
date: 2026-12-25
description: "說明 Rust 常用的集合各適合什麼存取方式、走訪時借用與取走元素的差別、迭代器方法的串接與執行時機、累計每個鍵的數值，以及先計數再移除過期元素的寫法，並對照 Dart 的 List、Map 與 Iterable"
weight: 3
tags: ["rust", "collections", "iterator", "dart"]
---

本篇說明 Rust 怎麼保存與走訪一組值：可增長的清單 `Vec`、兩端都能加入與移除的 `VecDeque`、以鍵查詢的 `HashMap`、超出範圍時的取值方式、`for` 迴圈裡借用與取走元素的差別、用 `filter` 與 `map` 串接處理步驟、怎麼累計每個鍵的數值、一份只保留最近一段時間的取樣紀錄的實例，以及依存取方式選擇集合的依據。對照的對象是 Dart 的 `List`、`Map` 與 `Iterable`。

走訪的規則建立在所有權與借用上，本篇只說明用到的部分；完整的規則在 [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)。範例都是完整的程式，可以整段貼進 `src/main.rs` 執行。錯誤訊息取自 rustc 1.101.0，只節錄指出錯誤位置與正文用到的部分。

## Vec、VecDeque 與 HashMap 的存取方式

標準函式庫的集合依存取方式選擇。以下的程式各用一次，`{samples:?}` 印出給開發者看的格式：

```rust
use std::collections::{HashMap, VecDeque};

fn main() {
    let mut samples = vec![120, 118, 90];
    samples.push(85);
    println!("{samples:?}，共 {} 筆", samples.len());

    let mut recent = VecDeque::new();
    for sample in [120, 118, 90, 85] {
        recent.push_back(sample);
        if recent.len() > 3 {
            recent.pop_front();
        }
    }
    println!("{recent:?}");

    let mut written = HashMap::new();
    written.insert("Xcode", 300);
    written.insert("Safari", 20);
    println!("{:?}", written.get("Xcode"));
    println!("{:?}", written.get("Mail"));
}
```

```text
[120, 118, 90, 85]，共 4 筆
[118, 90, 85]
Some(300)
None
```

- **`Vec`**：依加入的順序存放，從尾端加入與移除。元素在記憶體裡相鄰，從開頭移除一個元素時，後面的全部要往前搬。它的角色等同 Dart 的 `List`，沒有特別需求時選它。
- **`VecDeque`**：從開頭與尾端加入、移除都不必搬動其他元素，適合只保留最近幾筆的紀錄，或先進先出的佇列。
- **`HashMap`**：以鍵查詢對應的值，走訪的順序不固定，兩次執行的順序可能不同。Dart 的 `Map` 預設依加入的順序走訪，依賴這個順序的程式改寫成 Rust 時，要另外處理。`BTreeMap` 依鍵的大小排序，不保留加入的順序；要同時依鍵查詢與保留加入順序時，用一個 `Vec` 依序存放鍵，再用 `HashMap` 查詢值，或使用 `indexmap` 這類套件。

`get` 回傳 `Option`：找到時是 `Some(值)`，找不到時是 `None`，用法在 [Option 與 let else：取值、預設值與提早離開](/programming/rust/basic/04-absence-and-failure/option-let-else/)。集合的元素型別由編譯器從加入的內容推斷，一個集合只能放同一種型別。變數要宣告成 `let mut`，才能加入或移除元素。

## 超出範圍與找不到時的取值

依位置或鍵取值可以用 `get` 或方括號。範圍內兩者取到同一個元素，`get` 把指向它的參考包在 `Some` 裡，方括號直接取用元素。超出範圍時，兩者的行為不同：

```rust
fn main() {
    let samples = vec![120, 118, 90];
    println!("{:?}", samples.get(5));
    println!("{}", samples[5]);
}
```

```text
None

thread 'main' panicked at src/main.rs:4:27:
index out of bounds: the len is 3 but the index is 5
```

方括號遇到超出範圍的位置時會 panic，也就是中止目前的執行緒；發生在 `main` 所在的執行緒時，整支程式跟著結束。`HashMap` 用方括號查詢不存在的鍵時也一樣。Dart 的 `List` 會拋出 `RangeError`，`Map` 則回傳 `null`，所以習慣寫 `map[key]` 再檢查 `null` 的人，在 Rust 要改用 `get`。位置由程式自己計算、前面已經確認在範圍內時，方括號比較簡短；鍵或位置來自外部時用 `get`，再處理 `None`。元素是 `String` 這類不會自動複製的型別時，用方括號取值要寫成 `&names[0]`，只借用它；寫成 `let first = names[0];` 會得到 E0507。

## 走訪時借用或取走元素

所有權（ownership）指由哪個變數負責釋放一個值；參考（reference）指向一個值而不擁有它，用 `&` 建立，這個動作稱為借用（borrow）。走訪之後集合能否使用，依 `for` 迴圈的 `in` 後面寫的是集合本身或它的參考而定。以下寫的是集合本身：

```rust
fn main() {
    let names = vec![String::from("Xcode"), String::from("Safari")];
    for name in names {
        println!("{name}");
    }
    println!("{}", names.len());
}
```

```text
error[E0382]: borrow of moved value: `names`
 --> src/main.rs:6:20
  |
2 |     let names = vec![String::from("Xcode"), String::from("Safari")];
  |         ----- move occurs because `names` has type `Vec<String>`, which does not implement the `Copy` trait
3 |     for name in names {
  |                 ----- `names` moved due to this implicit call to `.into_iter()`
...
6 |     println!("{}", names.len());
  |                    ^^^^^ value borrowed here after move
  |
help: consider iterating over a slice of the `Vec<String>`'s content to avoid moving into the `for` loop
  |
3 |     for name in &names {
  |                 +
```

寫成 `for name in names` 時，整個清單的所有權移到迴圈，元素一個一個移進 `name`，走訪完清單就不存在了。訊息裡的 `Copy` 是能自動複製的型別的標記，整數有而 `Vec` 沒有，所以清單交出去時是移動。`in` 後面的寫法與結果如下，每一種也有對應的方法，表中的 `T` 代表元素的型別：

| 寫法                         | 對應的方法    | 迴圈變數的型別   | 走訪之後的集合         |
| ---------------------------- | ------------- | ---------------- | ---------------------- |
| `for sample in &samples`     | `iter()`      | `&T`，只能讀取   | 可以使用               |
| `for sample in &mut samples` | `iter_mut()`  | `&mut T`，可修改 | 可以使用，內容可能改變 |
| `for sample in samples`      | `into_iter()` | `T`，元素本身    | 不能使用               |

走訪之後能否使用的規則，對 `Vec`、`VecDeque` 與 `HashMap` 都成立，不論元素是文字或整數。固定長度的整數陣列 `[120, 118, 90]` 是例外：它整個會自動複製，走訪之後仍然可以使用；`vec![120, 118, 90]` 建立的是 `Vec`，不在例外之列。以下依表中的順序各用一次：

```rust
fn main() {
    let mut samples = vec![120, 118, 90];
    for sample in &samples {
        println!("{sample}");
    }
    for sample in &mut samples {
        *sample += 1;
    }
    println!("{samples:?}");
    for sample in samples {
        println!("{sample}");
    }
}
```

```text
120
118
90
[121, 119, 91]
121
119
91
```

`&mut T` 稱為可變參考，可以經由它修改指向的值。`*sample` 是參考所指向的元素，`*sample += 1` 改的是清單裡的內容。只需要讀取時寫 `&samples`；元素之後要交給別的地方保存、而原本的清單不再需要時，才寫 `samples`，這樣 `String` 之類的元素可以直接移走，不必複製。

Dart 的 `for (final name in names)` 取得的是物件的參考，清單隨時可以再次走訪，對應到 Rust 的 `&names`。

`HashMap` 每次給出一對鍵與值，所以迴圈變數寫成一對。經由 `&mut` 走訪時可以修改值，鍵只能讀取：

```rust
use std::collections::HashMap;

fn main() {
    let mut totals = HashMap::from([("Xcode", 300)]);
    for (_, bytes) in &mut totals {
        *bytes += 1;
    }
    for (name, bytes) in &totals {
        println!("{name} {bytes}");
    }
}
```

輸出是 `Xcode 301`。`HashMap::from` 用一組鍵與值建立集合，底線表示這個位置的鍵用不到。

## 用迭代器方法串接處理步驟

`iter()` 回傳迭代器（iterator）。迭代器是一種值，每次向它取用時產生下一個元素。它的方法可以接在後面，逐步篩選與轉換：

```rust
fn main() {
    let samples = vec![120, 118, 90, 85];
    let low: Vec<i32> = samples
        .iter()
        .filter(|sample| **sample < 100)
        .map(|sample| sample * 1000)
        .collect();
    println!("{low:?}");
    println!("{:?}", samples.iter().min());
    println!("{}", samples.iter().sum::<i32>());
}
```

```text
[90000, 85000]
Some(85)
413
```

`|sample| ...` 是閉包（closure），也就是沒有名稱的函式，直線之間是參數，怎麼使用外面的變數在 [閉包：捕捉變數、Fn 的三種條件與存進欄位](/programming/rust/basic/07-traits-and-closures/closures/)。`filter` 留下符合條件的元素，`map` 轉換每個元素，`collect` 把結果收成一個集合。`min` 回傳 `Option`，因為空的清單沒有最小值。`i32` 是帶正負號的 32 位元整數，`sum::<i32>()` 寫明總和的型別。

`filter` 的閉包收到的是「指向元素的參考」的參考：`iter()` 給出 `&i32`，`filter` 只借用它來判斷，所以是 `&&i32`，比較時要寫兩個 `*`。`map` 直接收到 `&i32`，乘法可以用在數字的參考上，不必寫 `*`。`filter` 裡只寫一個 `*` 時得到 E0308，`map` 裡寫兩個 `*` 時得到 E0614；直接對 `Vec` 呼叫 `map` 而漏掉 `iter()` 時是 E0599，訊息說 `Vec` 不是迭代器。

`filter`、`map`、`collect` 依序對應 Dart 的 `where`、`map`、`toList`，執行時機也相同：`filter` 與 `map` 只記下要做的事，到 `collect`、`sum` 或 `for` 開始取元素時才執行。差別是 Dart 的 `Iterable` 可以走訪很多次，每次重新執行；Rust 的迭代器取用完就沒有元素了，要再走訪就重新呼叫 `iter()`。

因為延後執行，只寫 `map` 而沒有取用結果時，裡面的程式不會執行：

```rust
fn main() {
    let samples = vec![120, 118, 90, 85];
    samples.iter().map(|sample| println!("{sample}"));
}
```

這支程式沒有任何輸出，編譯器提出警告，節錄如下：

```text
warning: unused `Map` that must be used
 --> src/main.rs:3:5
  |
3 |     samples.iter().map(|sample| println!("{sample}"));
  |     ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
  |
  = note: iterators are lazy and do nothing unless consumed
```

要對每個元素執行一個動作時，用 `for` 迴圈。

`collect` 可以收成不同的集合，目標型別要寫在編譯器推斷得到的位置：可以寫在變數的型別，也可以由函式的回傳型別決定。以下這一行只篩選，沒有寫出 `low` 的型別，也沒有其他線索：

```text
error[E0283]: type annotations needed
 --> src/main.rs:3:9
  |
3 |     let low = samples.iter().filter(|sample| **sample < 100).collect();
  |         ^^^                                                  ------- type must be known at this point
  |
help: consider giving `low` an explicit type
  |
3 |     let low: Vec<_> = samples.iter().filter(|sample| **sample < 100).collect();
  |            ++++++++
```

`Vec<_>` 的底線表示元素的型別由編譯器推斷。這裡推斷出來的是 `Vec<&i32>`，元素仍是參考；要得到 `Vec<i32>`，在 `collect` 之前加上 `copied()`，它把每個參考換成複製出來的值。元素是 `String` 時用 `cloned()`。

## 累計每個鍵的數值

累計時，鍵可能已經存在、也可能是第一次出現。`HashMap` 的 `entry` 處理這兩種情形：

```rust
use std::collections::HashMap;

fn main() {
    let writes = [("Xcode", 200), ("Safari", 20), ("Xcode", 100)];
    let mut totals = HashMap::new();
    for (name, bytes) in writes {
        *totals.entry(name).or_insert(0) += bytes;
    }
    println!("{}", totals["Xcode"]);
    println!("{}", totals["Safari"]);
}
```

輸出是 `300` 與 `20`。`entry(name)` 找出這個鍵的位置，`or_insert(0)` 在鍵不存在時先放進 0，再回傳指向那個值的可變參考，所以前面用 `*` 取得它指向的數字再加上去。

`entry` 需要取得鍵的所有權。鍵是 `String`、手上只有借來的 `&str`，而同樣的鍵會重複出現很多次時，每次呼叫 `entry` 都要複製出一個新的 `String`，即使鍵早就在集合裡。以下先用 `get_mut` 查詢，它只需要借用 `&str`；找不到時才建立 `String` 並加入：

```rust
use std::collections::HashMap;

fn add_write(totals: &mut HashMap<String, u64>, name: &str, bytes: u64) {
    if let Some(total) = totals.get_mut(name) {
        *total += bytes;
    } else {
        totals.insert(name.to_string(), bytes);
    }
}

fn main() {
    let mut totals = HashMap::new();
    add_write(&mut totals, "Xcode", 200);
    add_write(&mut totals, "Safari", 20);
    add_write(&mut totals, "Xcode", 100);
    println!("{}", totals["Xcode"]);
    println!("{}", totals["Safari"]);
}
```

輸出相同。`if let Some(total) = ...` 在有值時把內容放進 `total` 並執行大括號，沒有值時執行 `else`。鍵的型別是整數或 `&str`，或手上的 `String` 之後用不到時，沒有這項複製的成本，用 `entry` 比較簡短。

## 實例：只保留最近 60 秒的取樣

一支磁碟監控程式每秒記錄一次可用空間，只保留最近一段時間的取樣。每加入一筆，就移除過期的，並把移除的交給呼叫端累計。以下依它的做法縮寫成可以單獨執行的程式，保留時間改成 60 秒：

```rust
use std::collections::VecDeque;

struct Sample {
    second: u64,
    available: u64,
}

struct History {
    samples: VecDeque<Sample>,
}

impl History {
    fn push(&mut self, sample: Sample) -> Vec<Sample> {
        let now = sample.second;
        self.samples.push_back(sample);

        let expired_count = self
            .samples
            .iter()
            .take_while(|sample| now - sample.second > 60)
            .count();
        self.samples.drain(..expired_count).collect()
    }
}

fn main() {
    let mut history = History {
        samples: VecDeque::new(),
    };
    for (second, available) in [(0, 120), (30, 118), (60, 90), (90, 95)] {
        for expired in history.push(Sample { second, available }) {
            println!("第 {second} 秒移除第 {} 秒的取樣", expired.second);
        }
    }
    let lowest = history.samples.iter().map(|sample| sample.available).min();
    println!("保留 {} 筆，最低 {lowest:?}", history.samples.len());
}
```

```text
第 90 秒移除第 0 秒的取樣
保留 3 筆，最低 Some(90)
```

取樣依時間先後加入，過期的一定集中在開頭。`take_while` 從開頭取到第一個不符合條件的元素為止，`count` 算出有幾筆；`..expired_count` 是從開頭到第 `expired_count` 個元素之前的範圍，`drain` 把這個範圍移出清單，`collect` 收成 `Vec` 回傳。`push` 的第一個參數寫成 `&mut self`，表示這個方法會修改呼叫它的值，所以 `main` 裡的 `history` 要宣告成 `let mut`。

先計數、算完再移除，是因為 `iter()` 借用清單來讀取，`drain` 要修改清單，兩者不能同時進行。`count()` 得到的是一個整數，算完就不再借用清單，接著才能修改它。元素從清單移到 `Vec`，過程中沒有複製任何取樣。

要移除的元素分散在各處時用 `retain`，例如 `samples.retain(|sample| *sample <= 60)` 只留下符合條件的元素，用途接近 Dart 的 `retainWhere`；它不會交回移除的元素。

`let now = sample.second;` 排在 `push_back(sample)` 之前，也是所有權的緣故：`push_back` 之後，`sample` 已經屬於清單。

## 依存取方式選擇集合

程式怎麼取用這些值，對應到不同的集合：

- **依序處理，從尾端加入**：`Vec`。
- **從開頭移除，或只保留最近幾筆**：`VecDeque`。用 `Vec` 也能得到相同的結果，但每次從開頭移除都要搬動後面的全部元素，元素越多成本越高。
- **依名稱或編號查詢**：`HashMap`。資料只有幾筆時，在 `Vec` 裡逐一比對也可以。
- **只需要知道某個值是否出現過，或要去除重複**：`HashSet`，用途等同 Dart 的 `Set`，但走訪的順序不固定，而 Dart 的 `Set` 預設依加入的順序。`insert` 加入一個值，已經有時回傳 `false`。
- **依鍵的大小順序走訪，或要求每次執行的順序相同**：`BTreeMap`，例如把統計寫進檔案，而兩次的內容要能互相比對。
- **元素的數量在寫程式時就固定**：陣列，例如 `[120, 118, 90]`，它不能增減元素。

函式只讀取一組值時，參數寫成 `&[T]`，它表示借來讀取的一段連續元素，`Vec` 與陣列的參考都能直接傳入。`VecDeque` 的元素在記憶體裡不一定連續，不能直接傳給 `&[T]`；函式只處理 `VecDeque` 時，參數寫成 `&VecDeque<T>`。
