---
title: "trait：讓不同的型別提供相同的方法"
date: 2026-12-26
description: "說明 trait 的宣告、預設內容與實作，為什麼方法存在卻回報找不到、E0277 的訊息怎麼讀、哪些型別不能自己實作，以及參數與集合該用 impl Trait 還是 dyn Trait，並對照 Dart 的抽象類別與 extension"
weight: 1
tags: ["rust", "trait", "dart"]
---

trait 宣告一組方法，由不同的型別各自實作，角色接近 Dart 用 `implements` 實作的抽象類別。`Clone`、`Debug`、`Display` 與 `Drop` 都是標準函式庫的 trait。本篇說明怎麼宣告與實作 trait、替既有的型別加上方法、使用方法之前要匯入 trait 的規則、型別不符合條件時的錯誤訊息怎麼讀、替別人的型別實作別人的 trait 時的限制，以及 `impl Trait` 與 `dyn Trait` 的差別和選擇依據。

用 trait 把外部資料換成測試用的假物件，在 [測試與假物件：控制外部條件、共用狀態與偶發失敗](/programming/rust/basic/05-testing/fakes-and-flaky-tests/)。輸出取自 rustc 1.101.0。

## 宣告、預設內容與實作

以下的 `Describe` 有兩個方法。`title` 只有宣告，每個型別都要自己寫；`line` 有預設的內容，型別可以不寫：

```rust
trait Describe {
    fn title(&self) -> String;

    fn line(&self) -> String {
        format!("[{}]", self.title())
    }
}

struct Disk {
    available: u64,
}

impl Describe for Disk {
    fn title(&self) -> String {
        format!("可用 {}", self.available)
    }
}

impl Describe for u64 {
    fn title(&self) -> String {
        format!("數字 {self}")
    }
}

fn show(item: &impl Describe) {
    println!("{}", item.line());
}

fn main() {
    show(&Disk { available: 120 });
    show(&7u64);
}
```

```text
[可用 120]
[數字 7]
```

`impl Describe for Disk` 替 `Disk` 實作這個 trait。漏寫 `title` 時，錯誤是 `E0046`，訊息會列出缺少的方法。`show` 的參數 `&impl Describe` 表示接受任何實作了 `Describe` 的型別。`7u64` 是寫明型別的數字。

實作寫在型別的宣告之外，所以連標準函式庫的 `u64` 都能加上 `title`。Dart 的 `implements` 要寫在類別的宣告裡，不能替既有的類別補上；最接近的是 extension，但 extension 加上的方法不能讓類別符合一個介面。trait 沒有欄位，預設的方法只能透過其他方法取得資料，例如 `line` 呼叫 `title`。

`Clone`、`Debug` 這類內容可以由欄位推得的 trait，用 `#[derive(...)]` 讓編譯器產生實作，說明在 [struct 與 impl：欄位、方法與自動產生的行為](/programming/rust/basic/02-types/struct-impl/)。

## 方法存在卻找不到：匯入 trait

trait 提供的方法，要先匯入那個 trait 才能使用。`BufReader` 可以一行一行讀取，以下的程式卻回報沒有 `lines` 這個方法：

```rust
use std::io::BufReader;

fn main() {
    let text: &[u8] = b"120\n118\n";
    for line in BufReader::new(text).lines() {
        println!("{}", line.unwrap());
    }
}
```

```text
error[E0599]: no method named `lines` found for struct `BufReader<R>` in the current scope
 --> src/main.rs:5:38
  |
5 |     for line in BufReader::new(text).lines() {
  |                                      ^^^^^ method not found in `BufReader<&[u8]>`
  ...
  = help: items from traits can only be used if the trait is in scope
help: trait `BufRead` which provides `lines` is implemented but not in scope; perhaps you want to import it
  |
1 + use std::io::BufRead;
  |
```

`b"..."` 是一串位元組，用來代替檔案。`lines` 屬於 `BufRead` 這個 trait，加上 `use std::io::BufRead;` 就能編譯，即使程式裡沒有再寫到 `BufRead` 這個名稱。訊息有 `implemented but not in scope` 時，型別已經有這個方法，只缺一行 `use`。沒有這句話時，看訊息的其他說明：`its trait bounds were not satisfied` 表示尖括號裡的型別缺少需要的 trait，`the method was found for ...` 表示方法只給尖括號裡是另一種型別的情形；都沒有時，再檢查方法名稱，或這個型別是否還沒有實作那個 trait。

要求匯入，是因為任何套件都能替同一個型別加上方法，兩個套件可能取了同樣的名稱。看檔案開頭的 `use`，就知道用的是哪一個。`Clone`、`Iterator` 這類最常用的 trait 由標準函式庫自動匯入，所以不必寫。Dart 的 extension 也有同樣的規則，定義在別的檔案時要先 `import`。

## 型別不符合條件：E0277 的讀法

把沒有實作 `Describe` 的值交給 `show` 時，得到 `E0277`：

```rust
trait Describe {
    fn title(&self) -> String;
}

struct Disk;

impl Describe for Disk {
    fn title(&self) -> String {
        String::from("磁碟")
    }
}

fn show(item: &impl Describe) {
    println!("{}", item.title());
}

fn main() {
    show(&Disk);
    show(&"文字");
}
```

```text
error[E0277]: the trait bound `&str: Describe` is not satisfied
...
help: the trait `Describe` is implemented for `Disk`
...
note: required by a bound in `show`
```

這個代碼在很多情形出現：用 `{}` 印出沒有 `Display` 的型別、`?` 轉換不了錯誤、把 `Rc` 交給執行緒，都是 `E0277`。訊息的結構相近，從第一行開始找以下的資訊，後兩種不一定都有：

- **哪個型別缺少哪個 trait**：第一行的 `&str: Describe`，冒號前是型別，後面是需要的 trait。常用的 trait 有自己的說法，例如 `` `Disk` doesn't implement `std::fmt::Display` ``。
- **誰提出這項要求**：`required by a bound in ...` 指出函式與那個條件寫在哪裡。
- **哪些型別符合**：`is implemented for ...` 或 `the following other types implement trait ...` 列出已經實作的型別，常能看出該轉成哪一種。

改法依哪一方可以改而不同：型別是自己的，就替它實作或加上 `derive`；傳錯了值，就換成符合的型別，例如多一層參考時去掉 `&`；條件是自己的函式寫的而且太嚴格，就放寬條件；trait 屬於第三方套件、缺少的是 `usize` 這類常見的型別時，實作可能放在沒有開啟的選用功能裡，查法在 [Cargo.toml 的相依設定：選用功能、測試專用的相依與要求的 Rust 版本](/programming/rust/basic/01-basics/cargo-dependencies/) 的〈選用功能裡的 trait 實作〉。

第三方套件的條件比較複雜時，訊息可能列出程式裡沒有用過的型別，代碼也可能是 `E0275`，表示編譯器尋找實作時試到上限還沒有結果。一支磁碟監控程式把 `Arc<Mutex<Vec<u8>>>` 交給日誌套件 `tracing-subscriber` 的 `with_writer` 時，訊息列出的是一個系統介面套件的型別，還建議調高嘗試的上限（`recursion_limit`）。

真正的原因是 `with_writer` 要求的 trait `MakeWriter` 替 `Mutex<...>` 與 `Arc<...>` 各寫了不同的條件：`Mutex<Vec<u8>>` 可以直接使用，包上 `Arc` 之後，改成要求裡面的 `&Mutex<Vec<u8>>` 能寫入，而 `&Mutex<Vec<u8>>` 沒有實作寫入的 trait。編譯器在尋找實作的途中試到別的套件的規則，達到上限才停下來，並回報最後試的型別。開發者改成傳入一個檔案，`File` 本身就符合條件。所以線索在呼叫的函式要求哪個 trait，以及套件的文件寫它替哪些型別、在什麼條件下實作，不在訊息列出的型別。

## 替別人的型別實作別人的 trait：孤兒規則

trait 與型別至少要有一個是自己的 crate 宣告的，才能寫 `impl`。`Display` 與 `Vec` 都來自標準函式庫，所以以下的程式不能編譯：

```rust
use std::fmt;

impl fmt::Display for Vec<u64> {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{} 筆", self.len())
    }
}
```

```text
error[E0117]: only traits defined in the current crate can be implemented for types defined outside of the crate
```

這項限制稱為孤兒規則（orphan rule）。沒有它，兩個套件可能各自替 `Vec<u64>` 實作 `Display`，同時使用兩者的程式就無法決定用哪一份。需要時，用自己的 `struct` 把 `Vec<u64>` 包起來，再替那個 `struct` 實作，寫法與 [用只包一個欄位的型別區分單位](/programming/rust/basic/02-types/newtype-units/) 相同。trait 帶有型別參數時，參數是自己的型別也可以，例如把自己的 `Mine` 轉成清單的 `impl From<Mine> for Vec<u64>`。

## impl Trait 與 dyn Trait：何時決定是哪一種型別

`impl Trait` 與 `dyn Trait` 都表示「某個實作了這個 trait 的型別」，差別在什麼時候決定是哪一種。

`fn show(item: &impl Describe)` 在編譯時決定。編譯器替每一種傳入的型別各產生一份函式，呼叫 `title` 時直接知道執行哪一段。寫在回傳型別時，只能代表一種型別，兩個分支回傳不同的型別會得到錯誤：

```rust
fn make(is_disk: bool) -> impl Describe {
    if is_disk { Disk { available: 5 } } else { 7u64 }
}
```

```text
error[E0308]: `if` and `else` have incompatible types
```

`dyn Trait` 在執行時才決定，它的值在編譯器訊息與英文文件裡稱為 trait object。同一個 `Vec` 要放不同的型別時，需要這一種：

```rust
trait Describe {
    fn title(&self) -> String;
}

struct Disk {
    available: u64,
}

impl Describe for Disk {
    fn title(&self) -> String {
        format!("可用 {}", self.available)
    }
}

impl Describe for u64 {
    fn title(&self) -> String {
        format!("數字 {self}")
    }
}

fn main() {
    let items: Vec<Box<dyn Describe>> = vec![Box::new(Disk { available: 5 }), Box::new(9u64)];
    for item in &items {
        println!("{}", item.title());
    }
}
```

```text
可用 5
數字 9
```

不同的型別大小不同，`Vec` 的每一格要一樣大，所以用 `Box` 把內容放在另外配置的記憶體，`Vec` 裡只存放指標。每次呼叫方法要先查出是哪一種型別，成本是一次間接的呼叫，只有在大量重複的計算裡才量得到差別。

不是每個 trait 都能寫成 `dyn`。方法回傳 `Self`、本身是泛型（有呼叫時才決定的型別），或沒有 `self` 參數時，編譯器無法在執行時決定，錯誤是 `E0038`，訊息會寫 `is not dyn compatible` 與原因。`Clone` 就不能寫成 `dyn Clone`。

Dart 的變數宣告成抽象類別時，一律在執行時決定，寫法與行為接近 `dyn Trait`，只是不必寫 `Box`。

## impl Trait、dyn Trait 與 enum 的選擇依據

依兩件事選擇：是否有好幾種型別要同時存在，以及種類由自己固定還是由其他程式增加。要同時存放好幾種型別時先看後者，都由自己定義而且不常增加時，`enum` 優先：

- **函式的參數，每次呼叫只有一種型別**：用 `&impl Trait`。函式要修改它時用 `&mut impl Trait`，要取得所有權、存起來時用 `impl Trait`。值可能來自 `Box<dyn Trait>` 時，參數改寫成 `&dyn Trait`，呼叫時傳 `item.as_ref()`。
- **種類固定，而且都由自己定義**：考慮用 `enum`。新增一種情形時，編譯器會指出每一處還沒處理它、也沒有用 `_` 概括的 `match`，說明在 [enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/)。
- **種類可能由其他程式增加，同一個集合或同一個欄位要放不同的型別**，例如測試時換成假的實作：用 `Box<dyn Trait>`；要由好幾個執行緒共用時用 `Arc<dyn Trait + Send + Sync>`。
- **種類可能由其他程式增加，函式的不同分支回傳不同的型別**：用 `Box<dyn Trait>`。

只有一個型別會實作時，先不要宣告 trait，直接寫成型別的方法。之後出現第二種型別，或測試需要替換時再抽出來。呼叫方法的寫法不變，但其他模組要補上匯入這個 trait 的 `use`。

條件要用在好幾個參數，或要求兩個參數是同一種型別時，用型別參數表達，寫法在 [泛型：型別參數、條件與推斷](/programming/rust/basic/07-traits-and-closures/generics/)。
