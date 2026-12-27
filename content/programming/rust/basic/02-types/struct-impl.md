---
title: "struct 與 impl：欄位、方法與自動產生的行為"
date: 2026-12-25
description: "從 Dart 的 class 對照 Rust 怎麼組成一個型別：欄位宣告、方法區塊、建立函式、可變的變數、欄位的公開範圍，以及用 derive 取得列印與比較"
weight: 1
tags: ["rust", "struct", "dart"]
---

這篇說明 Rust 怎麼把幾個相關的值組成一個型別：用 `struct` 宣告欄位、用 `impl` 加上方法、建立一個值、變數是否可變對欄位的影響、欄位的公開範圍，以及用 `derive` 取得列印與相等比較。對照的對象是 Dart 的 `class`。方法的第一個參數 `&self` 在這裡只說明最基本的用法，它與 `&mut self`、`self` 的差別在 [&self、&mut self 與 self：方法對值的讀取、修改與取得](/programming/rust/basic/03-ownership/self-receivers/)。

範例都是完整的程式，可以整段貼進 `cargo new` 產生的 `src/main.rs`，再用 `cargo run` 執行；例外是最後一段，它取自一支真實的磁碟監控程式，不能單獨執行。錯誤訊息取自 rustc 1.101.0，只節錄指出錯誤位置與正文用到的部分。

## 欄位與方法分開宣告

`struct` 只宣告資料有哪些欄位，方法寫在另一個 `impl` 區塊。以下的型別保存一顆磁碟的總容量與可用容量：

```rust
struct DiskSpace {
    total_bytes: u64,
    available_bytes: u64,
}

impl DiskSpace {
    fn new(total_bytes: u64, available_bytes: u64) -> Self {
        Self {
            total_bytes,
            available_bytes,
        }
    }

    fn used_bytes(&self) -> u64 {
        self.total_bytes - self.available_bytes
    }
}

fn main() {
    let space = DiskSpace::new(500, 120);
    println!("已用 {}，可用 {}", space.used_bytes(), space.available_bytes);
}
```

輸出是 `已用 380，可用 120`。`let` 宣告變數，型別由編譯器推斷；`u64` 是不帶正負號的 64 位元整數。函式的 `->` 後面是回傳型別，最後一行沒有分號時，那一行的值就是回傳值。`impl` 區塊裡的函式依第一個參數分成方法與關聯函式：

- **方法**：第一個參數是 `self` 的某一種寫法，例如 `used_bytes(&self)`，用 `space.used_bytes()` 呼叫。`&self` 表示方法讀取這個值，讀完之後呼叫端仍然可以使用它。方法裡存取欄位一律寫出 `self.`，Dart 可以省略的 `this.` 在 Rust 不能省略。
- **關聯函式（associated function）**：沒有 `self` 參數，例如 `new`，用型別名稱加 `::` 呼叫，等同 Dart 的 `static` 方法。

`Self` 是目前這個型別的別名，在這裡就是 `DiskSpace`。欄位名稱與變數名稱相同時，`total_bytes: total_bytes` 可以簡寫成 `total_bytes`。

`struct` 之間沒有繼承關係。Dart 用 `extends` 讓幾個類別共用行為；在 Rust，一個 `struct` 可以把另一個當成欄位並使用它的功能，也可以用 trait 宣告一組方法，讓不同的型別各自實作，角色接近 Dart 的 `implements`，寫法在 [trait：讓不同的型別提供相同的方法](/programming/rust/basic/07-traits-and-closures/traits/)。

## 建立值的時候填滿每個欄位

建立一個 `struct` 的值時，寫出型別名稱，並讓每一個欄位都得到內容。Rust 沒有建構子語法，`new` 是普通的函式，名稱只是慣例。少填一個欄位時，編譯器指出缺少的名稱：

```rust
struct DiskSpace {
    total_bytes: u64,
    available_bytes: u64,
}

fn main() {
    let space = DiskSpace { total_bytes: 500 };
    println!("{}", space.total_bytes);
}
```

```text
error[E0063]: missing field `available_bytes` in initializer of `DiskSpace`
 --> src/main.rs:7:17
  |
7 |     let space = DiskSpace { total_bytes: 500 };
  |                 ^^^^^^^^^ missing `available_bytes`
```

欄位很多時，結尾可以寫 `..另一個值`，沒有列出的欄位從那個值取得，每個欄位仍然都有內容。

Dart 的欄位可以宣告成 `late`，先建立物件、之後才給值，太早讀取時在執行期拋出錯誤。Rust 的值從建立的那一刻起每個欄位都有內容，所以方法裡讀取欄位時不必確認它是否已經初始化。欄位可能沒有值時，要在型別裡寫明，做法是用 `Option` 表示「有」與「沒有」兩種情形，見 [enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/)。

## 變數的可變性對欄位的影響

Rust 的變數預設不可變，要修改時在宣告處加上 `mut`。這個規定也套用到欄位，因此下面的程式無法編譯：

```rust
struct DiskSpace {
    total_bytes: u64,
    available_bytes: u64,
}

fn main() {
    let space = DiskSpace {
        total_bytes: 500,
        available_bytes: 120,
    };
    space.available_bytes = 100;
    println!("{} {}", space.total_bytes, space.available_bytes);
}
```

```text
error[E0594]: cannot assign to `space.available_bytes`, as `space` is not declared as mutable
  --> src/main.rs:11:5
   |
11 |     space.available_bytes = 100;
   |     ^^^^^^^^^^^^^^^^^^^^^^^^^^^ cannot assign
   |
help: consider changing this to be mutable
   |
 7 |     let mut space = DiskSpace {
   |         +++
```

改成 `let mut space` 之後可以編譯。決定可變與否的位置，兩種語言不一樣：

- **Dart 由欄位決定**：`final` 欄位不能重新指定，沒有寫 `final` 的欄位可以。變數宣告成 `final space` 只限制這個名稱不能改指向另一個物件，仍然可以寫 `space.availableBytes = 100`。
- **Rust 由變數決定**：`struct` 的宣告裡沒有標示可變的寫法。同一個型別的值，放在 `let` 宣告的變數裡時整個都不能改，放在 `let mut` 宣告的變數裡時每個欄位都能改。

因此讀 Rust 程式時，看到一個 `struct` 的值直接放在 `let` 宣告的變數裡，就知道後面不會經由這個變數重新指定它的欄位。下面兩種情形不在此列：

- **變數放的是可變參考**：變數裡是指向另一個值的 `&mut` 參考時，可以經由它修改被指向的值，見 [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)。
- **欄位用到 `Cell`、`Mutex` 這類型別**：程式可以在變數沒有宣告 `mut` 時修改它們的內容，這種設計稱為內部可變性（interior mutability），用法在 [內部可變性：用 Cell 與 RefCell 在 &self 的方法裡修改欄位](/programming/rust/basic/03-ownership/interior-mutability/)。

## 欄位的公開範圍

`struct` 的欄位預設只有同一個模組與它底下的模組能存取。以下用 `mod` 在同一個檔案裡建立一個模組，再從外面讀取欄位：

```rust
mod disk {
    pub struct DiskSpace {
        total_bytes: u64,
    }
    impl DiskSpace {
        pub fn new(total_bytes: u64) -> Self {
            Self { total_bytes }
        }
    }
}

fn main() {
    let space = disk::DiskSpace::new(500);
    println!("{}", space.total_bytes);
}
```

```text
error[E0616]: field `total_bytes` of struct `DiskSpace` is private
  --> src/main.rs:14:26
   |
14 |     println!("{}", space.total_bytes);
   |                          ^^^^^^^^^^^ private field
```

型別的 `pub` 與欄位的 `pub` 各自決定。只公開型別時，模組外面無法直接填寫欄位，只能經由 `new` 這類公開的函式建立值，型別的作者就可以把檢查欄位內容的程式集中寫在這些函式裡，例子在 [用只包一個欄位的型別區分單位](/programming/rust/basic/02-types/newtype-units/)。模組外面需要讀取時，由型別提供 `pub` 的方法回傳內容，外面讀得到而不能直接修改。每個欄位的任何值都合理、欄位之間也沒有需要維持的規則時，直接公開欄位比較簡單。Dart 以檔案（library）為界，用名稱開頭的底線表示不公開；Rust 以模組為界，用是否寫出 `pub` 表示。

型別有私有欄位時，模組外面也不能用 `..另一個值` 換掉公開的欄位。替上面的 `DiskSpace` 加上公開的 `label: String`，再從外面這樣寫：

```rust
let space = disk::DiskSpace {
    label: String::from("資料"),
    ..disk::DiskSpace::new(500)
};
```

```text
error[E0451]: field `total_bytes` of struct `DiskSpace` is private
   |
14 |     let space = disk::DiskSpace {
   |                 --------------- in this type
15 |         label: String::from("資料"),
16 |         ..disk::DiskSpace::new(500)
   |           ^^^^^^^^^^^^^^^^^^^^^^^^^ field `total_bytes` is private
```

這種寫法是建立一個新的值，沒有列出的欄位從後面的值取得，不是修改後面的值。建立時要填滿每一個欄位，所以每一個都要看得到，包含沒有列出的私有欄位。改成先取得值，再指定公開的欄位：

```rust
let mut space = disk::DiskSpace::new(500);
space.label = String::from("資料");
```

測試寫在哪裡，也決定看得到哪些欄位：`tests/` 資料夾裡的測試是另一個 crate，只能使用公開的部分，會遇到同樣的錯誤；放在同一個檔案的 `mod tests` 在型別所屬的模組底下，看得到私有欄位。不要為了測試把欄位改成公開，否則其他程式也能略過 `new` 裡的檢查。Dart 換掉部分欄位的習慣是由類別提供 `copyWith`，方法寫在類別裡，看得到私有欄位，所以沒有這項限制。

## 用 derive 取得列印與比較

`derive` 讓編譯器替型別產生列印、比較這類行為的實作。每一種行為對應一個 trait，在宣告上方用 `#[derive(...)]` 列出名稱，編譯器就會依欄位產生內容；沒有列出時，`struct` 只有欄位與自己寫的方法：

```rust
#[derive(Debug, PartialEq)]
struct DiskSpace {
    total_bytes: u64,
    available_bytes: u64,
}

fn main() {
    let first = DiskSpace { total_bytes: 500, available_bytes: 120 };
    let second = DiskSpace { total_bytes: 500, available_bytes: 120 };
    println!("{first:?}");
    println!("{}", first == second);
}
```

```text
DiskSpace { total_bytes: 500, available_bytes: 120 }
true
```

`Debug` 提供給開發者看的列印格式，在 `println!` 裡用 `{:?}` 或 `{變數:?}` 取用；`PartialEq` 提供 `==`，逐一比較每個欄位。要用 `<` 比較或排序時，另外需要 `PartialOrd` 與 `Ord`，先後由欄位的宣告順序決定，說明在 [比較、排序與固定格式的文字：derive(Ord) 的欄位順序、max_by_key 與 parse 接受的內容](/programming/rust/basic/02-types/ordering-and-parsing/)。沒有列出 `Debug` 就列印時，錯誤是 E0277。這個代碼泛指型別沒有實作某處需要的 trait，訊息會寫出缺少的是哪一個；缺少 `Debug` 時，訊息建議加上 `#[derive(Debug)]`。

Dart 的每個物件都有 `toString` 與 `==`，預設行為是印出 `Instance of 'DiskSpace'`，以及比較兩者是不是同一個物件。忘記覆寫時程式照常執行，只是結果與預期不同：兩個內容相同的 `DiskSpace` 比較結果是 `false`。Rust 的型別沒有預設的 `==`，忘記加上時是編譯錯誤。

## 磁碟監控程式的 DiskSpace

以下取自一支磁碟監控程式，它每秒讀取一次磁碟容量，把可用空間顯示在 macOS 的選單列。這個型別代表一次讀取的結果，這裡省略了說明 `Copy` 的註解：

```rust
/// 某個時間點的磁碟容量。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct DiskSpace {
    pub total_bytes: u64,
    /// 一般使用者可用的空間，不含系統保留的部分。
    pub available_bytes: u64,
}
```

三條斜線開頭的是文件註解（doc comment），編輯器會在使用處顯示它的內容，與 Dart 相同。兩個欄位都公開，因為這個型別只用來保存系統回報的總容量與可用容量，供顯示的程式讀取，程式沒有拿兩者相減。型別若要像本篇第一個範例的 `used_bytes` 那樣用總容量減去可用容量，「可用容量不大於總容量」就是需要維持的規則，違反時相減的結果會小於零，而 `u64` 不能表示負數，開發版會 panic，發布版得到錯誤的數字（見 [變數與運算式：let、mut、遮蔽、區塊的值與整數型別](/programming/rust/basic/01-basics/variables-and-expressions/)）；這時欄位適合不公開，由 `new` 檢查。`Eq` 補充宣告這個型別的每個值都等於自己；浮點數的「非數字」（NaN）不等於自己，所以含有浮點數的型別只能列 `PartialEq`。把型別當成標準函式庫 `HashMap` 的鍵時就需要 `Eq`，因為查找依靠相等比較，同時還要列出 `Hash`。

`Copy` 決定把這個值交給別的函式之後，原本的變數是否還能使用；`Clone` 提供 `clone` 方法，需要第二份內容時自己呼叫，實作 `Copy` 的型別也必須實作它。這兩個 trait 都跟所有權（ownership）有關，也就是由哪個變數負責釋放一個值，在 [所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數](/programming/rust/basic/03-ownership/move-copy-clone/) 說明。

`struct` 的欄位同時都有內容。一個值只會是幾種情形之一時，例如讀到容量或讀取失敗，由 `enum` 表示，宣告與取值的寫法在 [enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/)。
