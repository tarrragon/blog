---
title: "變數與運算式：let、mut、遮蔽、區塊的值與整數型別"
date: 2026-12-26
description: "說明 Rust 的變數預設不能重新指定、同名變數的遮蔽與修改有什麼差別、if 與區塊怎麼產生值、結尾的分號為什麼改變函式的回傳值，以及整數型別不會自動轉換與超出範圍時的行為，並對照 Dart 的 final、三元運算子與 int"
weight: 2
tags: ["rust", "variables", "expression", "dart"]
---

本篇說明 Rust 程式裡最基本的寫法：用 `let` 與 `const` 宣告、用 `mut` 允許修改、先宣告而之後才指定的變數、再次宣告同名的變數、`if` 與區塊產生的值、函式結尾的分號、不同整數型別之間的轉換、運算結果超出範圍時的行為，以及依值的用途選擇宣告方式，並寫出與 Dart 相同或不同的地方。對照用 Dart 3.11.1 執行過，Rust 的輸出取自 rustc 1.101.0。

專案的建立與執行方式在 [Cargo 與專案結構：建立、執行、測試與加入套件](/programming/rust/basic/01-basics/cargo-project/)。範例都是完整的程式，可以整段貼進 `src/main.rs`；用來說明錯誤訊息的範例會編譯失敗，在程式碼之前標明。

## let 與 mut：變數的重新指定

`let` 宣告的變數預設不能重新指定，相當於 Dart 的 `final`。以下的程式會編譯失敗：

```rust
fn main() {
    let available = 120;
    available = 118;
    println!("{available}");
}
```

```text
error[E0384]: cannot assign twice to immutable variable `available`
 --> src/main.rs:3:5
  |
2 |     let available = 120;
  |         --------- first assignment to `available`
3 |     available = 118;
  |     ^^^^^^^^^^^^^^^ cannot assign twice to immutable variable
  |
help: consider making this binding mutable
  |
2 |     let mut available = 120;
  |         +++
```

宣告成 `let mut available` 之後就可以重新指定。Dart 的 `final` 只限制變數不能指向另一個物件，物件的內容仍然可以改，例如 `final list = [1]; list.add(2);`。Rust 的限制涵蓋整個值：沒有 `mut` 時，`Vec`（可以增減元素的清單，相當於 Dart 的 `List`）不能加入元素，`struct` 的欄位也不能修改，例子與例外在 [struct 與 impl：欄位、方法與自動產生的行為](/programming/rust/basic/02-types/struct-impl/)。

型別由編譯器從指定的值推斷，要自己寫明時加在名稱後面，例如 `let available: u64 = 120;`。`println!` 的大括號裡直接寫變數名稱，就會印出它的值。

`const` 宣告編譯時就固定的值，寫在函式外面時整個檔案都能使用，型別一定要寫明：`const LIMIT: u64 = 100;`。名稱習慣用大寫。

## 先宣告、之後才指定的變數

`let` 可以先不給值，在使用之前指定一次。編譯器會檢查每一條執行路徑，只要有一條沒有指定就拒絕編譯：

```rust
fn main() {
    let has_disk = std::env::args().count() > 0;
    let text;
    if has_disk {
        text = "找到磁碟";
    }
    println!("{text}");
}
```

```text
error[E0381]: used binding `text` is possibly-uninitialized
 --> src/main.rs:7:16
  |
3 |     let text;
  |         ---- binding declared here but left uninitialized
4 |     if has_disk {
  |        -------- if this `if` condition is `false`, `text` is not initialized
```

`std::env::args()` 是執行程式時的引數，第一個通常是程式本身的路徑，這裡只用來產生一個編譯器無法事先得知的條件。補上 `else` 並在裡面指定 `text`，就可以編譯。Dart 對沒有給值的 `final` 區域變數有同樣的檢查。由條件決定的值也可以直接用 `if` 產生，寫法在〈if 與區塊產生的值〉。

## 遮蔽：再次宣告同名的變數

同一個名稱可以再用一次 `let` 宣告，新的變數蓋過舊的，稱為遮蔽（shadowing）。Dart 在同一個區塊裡重複宣告會編譯失敗，Rust 允許，而且型別可以不同：

```rust
fn main() {
    let input = " 120 ";
    let input = input.trim();
    let input: u64 = input.parse().unwrap();
    println!("{}", input + 1);
}
```

輸出是 `121`。`input` 先是一段文字，`trim` 去掉前後的空白，`parse` 再轉成整數。遮蔽讓同一份資料在轉換過程中沿用同一個名稱，不必取 `input_text`、`trimmed_input` 這類名稱，後面的程式也不會誤用轉換之前的版本。`unwrap` 取出轉換後的數字；文字不是數字時，它讓程式中止，這種中止稱為 panic。這裡的文字是固定的，所以可以這樣寫，正式程式的處理方式在 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/)。

用 `mut` 做不到這件事。`mut` 允許換成另一個值，不允許換成另一種型別：先寫 `let mut input = " 120 ";`，再寫 `input = 120;`，得到的錯誤是 ``expected `&str`, found integer``。`&str` 是文字的一種型別，`input` 的型別在宣告時已經決定。

遮蔽建立的是新的變數，只在宣告它的區塊裡有效，離開之後恢復成原本的變數。要在迴圈裡累積結果時，多寫一個 `let` 就會得到錯誤的結果：

```rust
fn main() {
    let samples = [120, 118, 90];
    let lowest = samples[0];
    for sample in samples {
        if sample < lowest {
            let lowest = sample;
        }
    }
    println!("{lowest}");
}
```

輸出是 `120`，不是最小的 90。`if` 裡面的 `lowest` 是另一個變數，在右大括號就結束了。這個程式可以編譯，編譯器只給一則警告：

```text
warning: unused variable: `lowest`
 --> src/main.rs:6:17
  |
6 |             let lowest = sample;
  |                 ^^^^^^ help: if this is intentional, prefix it with an underscore: `_lowest`
```

警告說變數沒有用到，而名稱明明在下面使用時，就要檢查是不是遮蔽了外層的變數。修正的方法是把外層宣告成 `let mut lowest`，迴圈裡寫 `lowest = sample;`。

## if 與區塊產生的值

Rust 的 `if`、`match` 與大括號區塊都是運算式（expression），會產生一個值，可以直接指定給變數或當成回傳值。`match` 依值的情形選擇要執行的程式，用法在 [enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/)。區塊的值是最後一行沒有分號的運算式：

```rust
fn label(available: u64) -> &'static str {
    if available < 100 { "不足" } else { "足夠" }
}

fn main() {
    let used = {
        let total = 500;
        let available = 120;
        total - available
    };
    println!("已用 {used}，{}", label(120));

    let mut size = 1;
    let first_over_limit = loop {
        size *= 2;
        if size > 100 {
            break size;
        }
    };
    println!("{first_over_limit}");
}
```

```text
已用 380，足夠
128
```

`if` 就能選出一個值，所以 Rust 沒有 `條件 ? 甲 : 乙` 這種三元運算子。`used` 的區塊把只在計算時用到的 `total` 與 `available` 留在裡面，外面只看得到結果。`loop` 一直重複到 `break`，`break` 後面可以帶一個值，成為整個 `loop` 的結果；`while` 與 `for` 可能一次都不執行，所以不能這樣產生值。`&'static str` 是寫在程式裡的固定文字的型別。

當成值使用的 `if` 要有 `else`。少了 `else`，條件不成立時沒有值可用，編譯器回報 `E0317`，並說明沒有 `else` 的 `if` 得到 `()`。`()` 稱為單元型別（unit type），只有一種值，表示沒有資料，角色接近 Dart 的 `void`。

## 結尾的分號與回傳值

分號讓一個運算式變成陳述式（statement），它的值就丟掉了。函式的最後一行多寫一個分號，回傳的內容因此變成 `()`，以下的程式會編譯失敗：

```rust
fn used(total: u64, available: u64) -> u64 {
    total - available;
}

fn main() {
    println!("{}", used(500, 120));
}
```

```text
error[E0308]: mismatched types
 --> src/main.rs:1:40
  |
1 | fn used(total: u64, available: u64) -> u64 {
  |    ----                                ^^^ expected `u64`, found `()`
  |    |
  |    implicitly returns `()` as its body has no tail or `return` expression
2 |     total - available;
  |                      - help: remove this semicolon to return this value
```

拿掉分號就能編譯。看到 `found ()` 而預期的是另一種型別時，先檢查函式或區塊的最後一行有沒有多餘的分號。

`return` 用在提早離開函式的位置，例如檢查到不合理的參數時。函式最後的結果依慣例不寫 `return`。

## 整數型別之間的轉換

Rust 整數型別的名稱寫出位元數與能否表示負數：`u8`、`u32`、`u64` 沒有負數，`i32`、`i64` 有負數，數字是位元數；`usize` 用在長度與索引，大小依平台而定。沒有寫明、也無法從用法推斷時，整數是 `i32`。Dart 的整數只有 `int` 一種，所以不會遇到型別不同的問題；Rust 即使是範圍較小的型別，也不會自動轉成較大的，以下的程式會編譯失敗：

```rust
fn main() {
    let files: u32 = 3;
    let bytes: u64 = 1_000;
    println!("{}", files * bytes);
}
```

這個程式得到兩則錯誤，第一則是 `E0308`，訊息是 ``expected `u32`, found `u64` ``；另一則 `E0277` 說 `u32` 不能乘以 `u64`，是同一個原因。轉換要寫出來，目標型別放不下這個值時，各種寫法的行為不同：

```rust
fn main() {
    let files: u32 = 3;
    println!("{}", u64::from(files) * 1_000);

    let big: u64 = 5_000_000_000;
    println!("{:?}", u32::try_from(big));
    println!("{}", big as u32);
}
```

```text
3000
Err(TryFromIntError(PosOverflow))
705032704
```

- **`u64::from(files)`**：只提供一定放得下的轉換，例如 `u32` 轉 `u64`。反方向寫 `u32::from(big)` 會編譯失敗，所以用它不必擔心遺失資料。`usize` 的大小依平台而定，沒有提供 `u64::from`，要改用另外兩種。
- **`u32::try_from(big)`**：可能放不下的轉換，放得下時是 `Ok(數字)`，放不下時是 `Err`，由程式決定怎麼處理。範例用 `{:?}` 印出給開發者看的格式，所以看得到 `Err(...)`。
- **`big as u32`**：一定會得到一個數字，放不下時捨去超出的部分，開發版與發布版都沒有任何提示。負數用 `as u64` 會變成很大的正數。適合已經確定放得下，或轉成浮點數計算比例的情形。

整數相除得到整數，`7 / 2` 是 3，相當於 Dart 的 `7 ~/ 2`；Dart 的 `7 / 2` 是 3.5。要得到小數時，兩邊都要在相除之前轉成 `f64`，例如 `total as f64 / count as f64`；寫成 `(total / count) as f64` 時，小數在轉換之前就捨去了。負數的餘數也不同：`-7 % 2` 在 Rust 是 -1，在 Dart 是 1，要得到 Dart 的結果時用 `(-7_i32).rem_euclid(2)`。

## 超出範圍的運算

運算的結果超出型別的範圍，稱為溢位（overflow）。沒有負數的 `u64` 相減時最容易發生，例如用可用空間減去上限：

```rust
fn main() {
    let available = std::env::args().count() as u64;
    let limit: u64 = 100;
    println!("{:?}", available.checked_sub(limit));
    println!("{}", available.saturating_sub(limit));
    println!("{}", available - limit);
}
```

`available` 用執行時的引數數量產生，不帶引數時只有程式本身的路徑，所以是 1，編譯器不能事先算出結果。`cargo run` 的結果是（省略執行緒的編號）：

```text
None
0

thread 'main' panicked at src/main.rs:6:20:
attempt to subtract with overflow
```

用 `cargo run --release` 執行同一個程式，最後一行印出 `18446744073709551517`，沒有錯誤。開發版檢查溢位，超出範圍時 panic；發布版預設不檢查，數字從另一端繞回來。Dart 的 `int` 在原生平台也是這樣繞回來，兩種建置都不檢查。所以開發時沒有觸發的溢位，到了發布版會產生錯誤的數字，而程式繼續執行。要讓發布版也檢查時，在 `Cargo.toml` 的 `[profile.release]` 寫 `overflow-checks = true`。

結果可能超出範圍時，用方法寫出想要的行為，開發版與發布版就會相同：

- **`checked_sub`**：夠減時是 `Some(差)`，超出範圍時是 `None`，適合「不夠減」本身有意義、要另外處理的情形。取出數字的寫法在 [Option 與 let else：取值、預設值與提早離開](/programming/rust/basic/04-absence-and-failure/option-let-else/)。
- **`saturating_sub`**：停在型別的邊界，沒有負數的型別就是 0，適合「剩餘的量最少是 0」這類計算。

加法與乘法有同名的 `checked_add`、`saturating_mul` 等方法。兩個數字的大小關係已經在前面檢查過時，直接寫 `-` 就可以。

## 依值的用途選擇宣告方式

選擇的依據是這個值之後會不會改變，以及改變的是內容還是形式：

- **寫程式時就知道、好幾個函式都要用的固定值**，例如上限：用 `const`，寫在函式外面。
- **只在一個函式裡使用，之後不會改變**，不論寫程式時就知道或執行時才得到：用 `let`。大部分的變數屬於這一種，讀程式的人看到它就知道後面的值相同。
- **同一種資料會隨程式的進行而改變**，例如計數、累積的清單：用 `let mut`，範圍越小越容易看出誰修改了它。
- **同一份資料換一種形式**，例如文字轉成數字：用同名的 `let` 遮蔽，舊的形式之後就不會被誤用。兩種形式之後都要用到時，才各取一個名稱。
- **值由條件決定**：把 `if` 或 `match` 的結果直接指定給 `let`，不必先宣告 `mut` 再分別指定。漏寫一種條件時，編譯器會指出來。

變數的值交給另一個變數或函式之後，原本的變數能不能再使用，由所有權決定，說明在 [所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數](/programming/rust/basic/03-ownership/move-copy-clone/)。
