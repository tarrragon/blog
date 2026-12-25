---
title: "Option 與 let else：取值、預設值與提早離開"
date: 2026-12-25
description: "說明 Rust 用 Option 表示可能沒有的值時，怎麼取出內容、給預設值、unwrap 在沒有值時的行為、提早離開函式的寫法，以及取值對原變數所有權的影響，並對照 Dart 的 ?.、??、! 運算子"
weight: 1
tags: ["rust", "option", "dart"]
---

`Option` 表示一個值可能存在、也可能不存在。本篇說明拿到 `Option` 之後怎麼使用它：直接當成裡面的值會得到什麼錯誤、給預設值與轉換內容的方法、`unwrap` 與 `expect` 在沒有值時的行為、用 `?` 與 `let else` 提早離開函式、取值之後原本的變數是否還能使用、檢查事件編號格式的實例，以及依沒有值時要做的事選擇寫法。對照的對象是 Dart 的可空型別與 `?.`、`??`、`!`。`Option` 本身是怎麼宣告的，以及用 `match` 與 `if let` 取值的寫法，在 [enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/)。

範例都是完整的程式，可以整段貼進 `src/main.rs` 執行。錯誤訊息取自 rustc 1.101.0，只節錄指出錯誤位置與正文用到的部分。

## Option 的情形：Some 與 None

`Option<T>` 是一個列舉，`T` 代表任意型別。有值時是 `Some(值)`，沒有值時是 `None`。以下的函式在清單裡找一個名稱，找到時回傳它的位置：

```rust
fn find_volume(volumes: &[&str], name: &str) -> Option<usize> {
    for (index, volume) in volumes.iter().enumerate() {
        if *volume == name {
            return Some(index);
        }
    }
    None
}

fn main() {
    let volumes = ["Data", "Backup"];
    println!("{:?}", find_volume(&volumes, "Backup"));
    println!("{:?}", find_volume(&volumes, "Photos"));
}
```

```text
Some(1)
None
```

`&[&str]` 是借來讀取的一組文字。`iter()` 逐一借用裡面的元素，`enumerate` 替每個元素附上從 0 開始的位置，所以 `volume` 是參考，比較時用 `*` 取得它指向的文字。`usize` 是表示位置的整數型別，`{:?}` 印出給開發者看的格式。回傳型別寫成 `Option<usize>`，呼叫的人從函式的宣告就知道可能找不到；如果改用 `-1` 或 `0` 表示找不到，這項約定只能寫在註解裡。

`Option<u64>` 與 `u64` 是不同的型別，不能直接拿來計算：

```rust
fn main() {
    let available: Option<u64> = Some(120);
    let total = available + 10;
    println!("{total}");
}
```

```text
error[E0369]: cannot add `{integer}` to `Option<u64>`
 --> src/main.rs:3:27
  |
3 |     let total = available + 10;
  |                 --------- ^ -- {integer}
  |                 |
  |                 Option<u64>
```

直接呼叫裡面型別的方法時，錯誤是 E0599，例如 ``no method named `chars` found for enum `Option<T>` ``；傳給需要 `&str` 的參數時是 E0308。成因相同，都要先取出裡面的值。

Dart 的 `int?` 也不能直接相加，兩者的差別在檢查之後：Dart 確認一個區域變數不是 `null` 之後，同一個變數會自動當成 `int` 使用；Rust 的 `available` 始終是 `Option<u64>`，要把裡面的值取出來，放進另一個變數。

## 給預設值與轉換內容的方法

沒有值時有合理的替代內容，用 `unwrap_or` 給預設值；要對裡面的值做一次轉換，用 `map`：

```rust
fn main() {
    let named: Option<&str> = Some("備份碟");
    let unnamed: Option<&str> = None;

    println!("{}", named.unwrap_or("未命名"));
    println!("{}", unnamed.unwrap_or("未命名"));
    println!("{:?}", named.map(|name| name.chars().count()));
    println!("{:?}", unnamed.map(|name| name.chars().count()));
}
```

```text
備份碟
未命名
Some(3)
None
```

`|name| name.chars().count()` 是閉包（closure），也就是沒有名稱的函式，兩條直線之間是參數，後面是結果，寫法相當於 Dart 的 `(name) => name.length`。`chars().count()` 計算有幾個字元；`len()` 回傳的是位元組數，`"備份碟".len()` 是 9，不能用來計算字數。`map` 只在有值時執行閉包，所以結果仍然是 `Option`。

這些方法與 Dart 的運算子對應如下，表中 Rust 的 `label` 是 `Option<&str>`；型別是 `Option<String>` 時，先用 `as_deref()` 取得 `Option<&str>` 再接這些方法，原因在〈取值之後原本的變數〉：

| 需求                 | Dart                | Rust                                         |
| -------------------- | ------------------- | -------------------------------------------- |
| 沒有值時改用另一個值 | `label ?? '未命名'` | `label.unwrap_or("未命名")`                  |
| 有值時才呼叫         | `label?.length`     | `label.map(\|label\| label.chars().count())` |
| 認定一定有值         | `label!`            | `label.unwrap()`、`label.expect("理由")`     |
| 只想知道是否有值     | `label != null`     | `label.is_some()`                            |

`unwrap_or` 的引數不論有沒有值都會先算出來，這一點與 Dart 的 `??` 不同，`??` 只在左邊是 `null` 時才計算右邊。預設值需要計算或配置記憶體時，用 `unwrap_or_else` 傳入一個函式，沒有值時才會執行它。

## unwrap 與 expect 在沒有值時的行為

`unwrap` 直接取出裡面的值，遇到 `None` 時中止目前的執行緒，這種中止稱為 panic：

```rust
fn main() {
    let unnamed: Option<&str> = None;
    println!("{}", unnamed.unwrap());
}
```

```text
thread 'main' panicked at src/main.rs:3:28:
called `Option::unwrap()` on a `None` value
```

`expect` 的行為相同，差別是中止時印出自己寫的文字。寫 `unnamed.expect("每個磁碟都有名稱")` 時，訊息會變成「每個磁碟都有名稱」，讀到的人就知道是哪一項前提不成立。

`unwrap` 與 `expect` 都跟 Dart 的 `!` 一樣，是否有值到執行時才檢查。適合的位置是程式前面已經保證有值，而編譯器看不出來的地方，以及測試：測試裡遇到 `None` 就該失敗。值取決於使用者輸入、檔案或網路時，沒有值是預期中的情形，不適合用 panic 處理：它發生在 `main` 所在的執行緒時，整支程式跟著結束，發生在其他執行緒時，那個執行緒的工作就此停止。

## 用 ? 在沒有值時離開函式

`?` 寫在運算式結尾：有值時取出來繼續執行，沒有值時讓目前的函式立刻回傳 `None`。以下的函式取出檔名的副檔名：

```rust
fn extension(file_name: &str) -> Option<&str> {
    let (_, extension) = file_name.rsplit_once('.')?;
    if extension.is_empty() {
        return None;
    }
    Some(extension)
}

fn main() {
    println!("{:?}", extension("report.json"));
    println!("{:?}", extension("report"));
    println!("{:?}", extension("report."));
}
```

```text
Some("json")
None
None
```

`rsplit_once('.')` 從最後一個句點把文字切成前後兩段，沒有句點時是 `None`。`let (_, extension)` 把兩段分別放進變數，底線表示前一段用不到。

函式要能回傳 `None`，才能這樣使用 `?`，所以回傳型別必須是 `Option`。`?` 也能用在 `Result`，規則相同，差別是離開時回傳的是錯誤，見 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/)。

## 用 let else 在沒有值時執行其他動作

沒有值時要做的事不是回傳 `None`，例如回傳另一種內容或記錄訊息，用 `let else`：

```rust
fn describe(file_name: &str) -> String {
    let Some((name, extension)) = file_name.rsplit_once('.') else {
        return format!("{file_name} 沒有副檔名");
    };
    format!("{name} 的副檔名是 {extension}")
}

fn main() {
    println!("{}", describe("report.json"));
    println!("{}", describe("report"));
}
```

```text
report 的副檔名是 json
report 沒有副檔名
```

等號左邊是比對式（pattern），符合時把內容放進 `name` 與 `extension`，這兩個變數在後面都能使用；不符合時執行 `else` 的大括號。`else` 必須離開目前的流程，例如 `return`、迴圈裡的 `continue` 或 `break`。如果它執行完還會往下走，`name` 與 `extension` 就沒有內容，所以編譯器會拒絕。把 `return` 那一行換成只印出訊息：

```text
error[E0308]: `else` clause of `let...else` does not diverge
 --> src/main.rs:2:67
  |
2 |       let Some((name, extension)) = file_name.rsplit_once('.') else {
  |  ___________________________________________________________________^
3 | |         println!("{file_name} 沒有副檔名");
4 | |     };
  | |_____^ expected `!`, found `()`
```

訊息裡的 diverge 指的就是離開目前的流程，`!` 是「不會產生值」的型別。

`if let` 與 `let else` 都比對一種情形，差別是取出的變數能用在哪裡。`if let` 的變數只在它的大括號裡有效，適合有值時多做一件事、沒有值時略過；`let else` 的變數在後面整段都有效，適合沒有值就無法繼續的情況，正常流程也不必往右縮排一層。

## 取值之後原本的變數

`unwrap_or` 與 `map` 這類方法的第一個參數是 `self`，會取得整個 `Option` 的所有權（ownership），也就是改由那個方法負責釋放這個值，原本的變數不再擁有它。裡面是整數或 `&str` 這類會自動複製的型別時沒有影響；裡面是 `String` 時，原本的變數就不能再使用：

```rust
struct Volume {
    label: Option<String>,
}

fn main() {
    let volume = Volume {
        label: Some(String::from("備份碟")),
    };
    let label = volume.label.unwrap_or_default();
    println!("{label}");
    println!("{}", volume.label.is_some());
}
```

```text
error[E0382]: borrow of moved value: `volume.label`
  --> src/main.rs:11:20
   |
 9 |     let label = volume.label.unwrap_or_default();
   |                              ------------------- `volume.label` moved due to this method call
10 |     println!("{label}");
11 |     println!("{}", volume.label.is_some());
   |                    ^^^^^^^^^^^^ value borrowed here after move
```

`unwrap_or_default` 在沒有值時改用型別的預設值，`String` 的預設值是空字串。只想讀取內容時，先用 `as_deref` 取得借來的版本，它把 `Option<String>` 變成 `Option<&str>`，原本的欄位留在原處：

```rust
struct Volume {
    label: Option<String>,
}

fn main() {
    let volume = Volume {
        label: Some(String::from("備份碟")),
    };
    println!("{}", volume.label.as_deref().unwrap_or("未命名"));
    println!("{}", volume.label.is_some());
}
```

```text
備份碟
true
```

`as_deref` 用在裡面的型別有對應的借用形式時，例如 `String` 對應 `&str`、`Vec<T>` 對應 `&[T]`、`PathBuf` 對應 `&Path`；沒有對應形式的型別用 `as_ref`，它把 `Option<T>` 變成 `Option<&T>`。

`?`、`if let` 與 `let else` 取值時也一樣。`if let Some(label) = volume.label` 把 `String` 移進 `label`，之後不能再使用 `volume.label`；寫成 `if let Some(label) = &volume.label` 時只借用，`label` 是參考，原本的欄位可以繼續使用。所有權移動的完整規則在 [所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數](/programming/rust/basic/03-ownership/move-copy-clone/)。

## 實例：檢查事件編號的格式

一支磁碟監控程式用 `20261225T061258Z` 這種格式替事件編號：八位數的日期、`T`、六位數的時間、`Z`，後面可能再接 `-2` 這樣的序號。編號會用來組成檔名，所以要先確認整段文字都符合格式：

```rust
fn is_event_id(text: &str) -> bool {
    let is_number = |text: &str| !text.is_empty() && text.bytes().all(|b| b.is_ascii_digit());
    let Some((date, rest)) = text.split_once('T') else {
        return false;
    };
    let Some((time, suffix)) = rest.split_once('Z') else {
        return false;
    };
    let is_valid_suffix = suffix.is_empty() || suffix.strip_prefix('-').is_some_and(is_number);
    date.len() == 8 && is_number(date) && time.len() == 6 && is_number(time) && is_valid_suffix
}

fn main() {
    println!("{}", is_event_id("20261225T061258Z"));
    println!("{}", is_event_id("20261225T061258Z-2"));
    println!("{}", is_event_id("20261225"));
}
```

輸出依序是 `true`、`true`、`false`。`split_once` 從第一個符合的字元把文字切成前後兩段，`bytes().all(...)` 檢查每一個位元組是否都符合條件。這個函式回傳 `bool`，不是 `Option`，所以拆不出來時用 `let else` 回傳 `false`，不能用 `?`。`strip_prefix('-')` 去掉開頭的減號，沒有減號時是 `None`；`is_some_and` 表示「有值，而且值符合條件」，條件是一個函式。`is_number` 是存進變數的閉包，可以在 `is_number(date)` 直接呼叫，也可以當成引數交給 `is_some_and`。每一段拆出來之後就放在自己的變數裡，最後一行可以一次列出全部條件。

## 依沒有值時要做的事選擇寫法

沒有值時程式接著要做的事，決定了適合的寫法：

| 沒有值時要做的事                         | 寫法                                               | 例子                             |
| ---------------------------------------- | -------------------------------------------------- | -------------------------------- |
| 改用合理的替代內容                       | `unwrap_or`、`unwrap_or_else`、`unwrap_or_default` | 沒有名稱的磁碟顯示「未命名」     |
| 這個函式也跟著沒有結果                   | 回傳型別寫成 `Option`，用 `?`                      | 檔名沒有句點，所以沒有副檔名     |
| 先做別的事，再離開函式或略過迴圈的這一輪 | `let else`                                         | 格式不符時回傳 `false`           |
| 略過，只在有值時多做一件事               | `if let`                                           | 有設定通知對象時才通知           |
| 另有一段要執行的程式，之後繼續往下       | `match`，或 `if let` 加上 `else`                   | 有值與沒有值各印出不同的內容     |
| 停止執行，因為沒有值代表程式寫錯         | `expect`，寫出是哪一項前提                         | 剛加入元素的清單，取最後一個元素 |

替代內容會掩蓋真實狀況時，不適合用預設值：讀不到可用空間卻顯示 0，看起來像磁碟已滿。

呼叫的人需要知道「為什麼沒有」時，`Option` 就不夠用，因為 `None` 不帶任何說明。這時回傳型別改用 `Result`，把原因放進錯誤裡，見 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/)。
