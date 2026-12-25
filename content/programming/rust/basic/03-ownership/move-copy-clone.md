---
title: "所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數"
date: 2026-12-25
description: "說明 Rust 的值由哪個變數負責釋放、指定與傳參數為什麼會讓原本的變數失效、哪些型別改為自動複製，以及明確複製的成本，並對照 Dart 共用參考與垃圾回收的做法"
weight: 1
tags: ["rust", "ownership", "memory", "dart"]
---

把一個值指定給另一個變數、或傳進函式之後，原本的變數是否還能使用，由 Rust 的所有權（ownership）規則決定。本篇依序說明值被移動（move）之後的編譯錯誤、值在什麼時候釋放、實作 `Copy` 的型別為什麼不受影響、用 `clone` 明確複製的成本，以及什麼條件下替自己的型別實作 `Copy`。對照的對象是 Dart 的物件參考與垃圾回收。使用一個值而不取得所有權的做法在 [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)。

範例都是完整的程式，可以整段貼進 `src/main.rs` 執行；例外是說明實作 `Copy` 的條件的那一節，那段宣告取自一支真實的磁碟監控程式，不能單獨執行。錯誤訊息取自 rustc 1.101.0，只節錄指出錯誤位置與正文用到的部分。

## 指定造成的所有權移動

Rust 的每個值都有一個擁有者（owner），通常是一個變數。把值指定給另一個變數時，所有權跟著轉移，原本的變數就不能再使用：

```rust
fn main() {
    let title = String::from("4.8 GB");
    let shown = title;
    println!("{title}");
    println!("{shown}");
}
```

```text
error[E0382]: borrow of moved value: `title`
 --> src/main.rs:4:16
  |
2 |     let title = String::from("4.8 GB");
  |         ----- move occurs because `title` has type `String`, which does not implement the `Copy` trait
3 |     let shown = title;
  |                 ----- value moved here
4 |     println!("{title}");
  |                ^^^^^ value borrowed here after move
  |
help: consider cloning the value if the performance cost is acceptable
  |
3 |     let shown = title.clone();
  |                      ++++++++
```

`String::from` 從程式碼裡的固定文字建立一個 `String`，它的內容存放在執行時配置的記憶體裡，可以增長。錯誤訊息依序指出：`title` 的型別會發生移動、第 3 行移動了它、第 4 行在移動之後使用它；訊息裡的 borrow（借用）指 `println!` 要讀取 `title`。結尾的 `help` 是編譯器建議的改法，什麼時候適合採用，寫在〈用 clone 明確複製〉。

同樣的寫法在 Dart 沒有錯誤，兩個變數指向同一個物件，經由其中一個修改內容，從另一個也看得到。Rust 的移動則讓任何時刻都只有一個變數負責釋放這個值。

## 擁有者與記憶體釋放的時機

所有權規則的目的是決定記憶體由誰、在什麼時候釋放。Dart 由垃圾回收（garbage collection）處理：執行時找出程式已經無法取得的物件，再回收它們的記憶體。Rust 沒有垃圾回收，編譯器在擁有者離開作用範圍的位置，直接加上釋放的程式碼。作用範圍（scope）是變數有效的區間，通常到它所在的大括號結尾為止。

釋放的時機可以觀察得到。標準函式庫的 `Drop` 是一個 trait，也就是一組由型別各自實作的方法；`impl Drop for Watch` 表示替 `Watch` 實作 `Drop`，裡面的 `drop` 方法會在值釋放之前自動執行。它的參數 `&mut self` 表示這個方法可以修改值本身，這是 `Drop` 規定的寫法：

```rust
struct Watch {
    name: String,
}

impl Drop for Watch {
    fn drop(&mut self) {
        println!("釋放 {}", self.name);
    }
}

fn finish(watch: Watch) {
    println!("收到 {}", watch.name);
}

fn main() {
    let first = Watch { name: String::from("第一個") };
    let _second = Watch { name: String::from("第二個") };
    finish(first);
    println!("main 結束前");
}
```

```text
收到 第一個
釋放 第一個
main 結束前
釋放 第二個
```

`first` 傳進 `finish` 之後，擁有者變成參數 `watch`，所以在 `finish` 結束時釋放，早於 `main` 印出最後一行。`_second` 一直由 `main` 擁有，到 `main` 結束才釋放。變數名稱開頭的底線表示刻意不使用它，編譯器就不會提出警告。

指定之後若兩個變數都算擁有者，兩者離開作用範圍時會各釋放一次，第二次釋放的是已經歸還的記憶體，這種錯誤稱為重複釋放（double free）。移動讓原本的變數失效，同一個值就不會釋放兩次。

同一套機制也用在記憶體以外的資源：檔案在擁有者離開作用範圍時關閉，鎖在同樣的時機解開；自己的資源怎麼這樣歸還，在 [用 Drop 歸還資源：離開函式的路徑、不會執行的情形與歸還失敗](/programming/rust/advanced/returning-resources-with-drop/)。在 Dart，寫程式的人要自己對檔案呼叫 `close`、對訂閱呼叫 `cancel`，垃圾回收不保證替它們收尾。

## 傳參數與回傳值時的移動

傳參數與指定遵守相同的規則。函式的參數型別寫成 `String` 時，呼叫會把所有權交給函式：

```rust
fn print_title(title: String) {
    println!("{title}");
}

fn main() {
    let title = String::from("4.8 GB");
    print_title(title);
    print_title(title);
}
```

```text
error[E0382]: use of moved value: `title`
 --> src/main.rs:8:17
  |
6 |     let title = String::from("4.8 GB");
  |         ----- move occurs because `title` has type `String`, which does not implement the `Copy` trait
7 |     print_title(title);
  |                 ----- value moved here
8 |     print_title(title);
  |                 ^^^^^ value used here after move
  |
note: consider changing this parameter type in function `print_title` to borrow instead if owning the value isn't necessary
```

第一次呼叫結束時，`print_title` 的參數離開作用範圍，那個 `String` 已經釋放，所以第二次呼叫時，`title` 沒有值可以傳。

移動只搬動變數本身的內容。`String` 的變數裡只有文字的位址、目前長度與已配置的容量，移動時複製這三個數字，文字留在原處，所以移動一段很長的文字與移動一個短字串的成本相同。內容直接存在變數裡的型別則會整個搬動，例如含有上千個數字的陣列。

函式的回傳值也會移動，方向是從函式交給呼叫端。因此函式可以建立一個 `String` 再回傳，它不會在函式結束時被釋放。

## Copy：指定時自動複製的型別

整數不受移動的限制，指定之後兩個變數都能使用：

```rust
fn main() {
    let available = 120;
    let shown = available;
    println!("{available} {shown}");
}
```

輸出是 `120 120`。整數與 `String` 的差別是有沒有實作 `Copy` 這個 trait：實作了 `Copy` 的型別，指定與傳參數時複製一份，原本的變數保持有效。整數、浮點數、`bool` 與 `char` 都實作了 `Copy`。它們的全部內容就在變數裡，沒有另外配置的記憶體需要釋放，複製之後各自獨立，不會發生重複釋放。

自己宣告的 `struct` 預設會移動，在宣告上方加上 `#[derive(Clone, Copy)]`，編譯器就會產生這兩個 trait 的實作，讓它改成自動複製：

```rust
#[derive(Clone, Copy)]
struct DiskSpace {
    total_bytes: u64,
    available_bytes: u64,
}

fn used_bytes(space: DiskSpace) -> u64 {
    space.total_bytes - space.available_bytes
}

fn main() {
    let space = DiskSpace {
        total_bytes: 500,
        available_bytes: 120,
    };
    println!("{}", used_bytes(space));
    println!("{}", space.available_bytes);
}
```

輸出是 `380` 與 `120`。拿掉 `#[derive(Clone, Copy)]` 之後，最後一行會出現 E0382，因為 `space` 在呼叫 `used_bytes` 時已經移動。`Copy` 必須與 `Clone` 一起列出：標準函式庫規定，實作 `Copy` 的型別必須同時實作 `Clone`。

型別能否實作 `Copy` 由它的欄位決定。只要有一個欄位沒有實作 `Copy`，整個型別就不能實作：

```rust
#[derive(Clone, Copy)]
struct Volume {
    name: String,
    available_bytes: u64,
}

fn main() {
    let volume = Volume { name: String::from("Data"), available_bytes: 120 };
    println!("{} {}", volume.name, volume.available_bytes);
}
```

```text
error[E0204]: the trait `Copy` cannot be implemented for this type
 --> src/main.rs:2:8
  |
1 | #[derive(Clone, Copy)]
  |                 ---- in this derive macro expansion
2 | struct Volume {
  |        ^^^^^^
3 |     name: String,
  |     ------------ this field does not implement `Copy`
```

`String` 擁有另外配置的記憶體。自動複製只會複製變數裡的位址，兩份 `Volume` 就會指向同一塊記憶體，離開作用範圍時重複釋放。實作了 `Drop` 的型別同樣不能實作 `Copy`，因為它的每個值都有自己的收尾動作。

## 用 clone 明確複製

需要兩份獨立的內容時，呼叫 `clone`：

```rust
fn main() {
    let title = String::from("4.8 GB");
    let mut copied = title.clone();
    copied.push_str(" 可用");
    println!("{title}");
    println!("{copied}");
}
```

```text
4.8 GB
4.8 GB 可用
```

`let mut` 宣告可以修改的變數，沒有寫 `mut` 時不能修改；`push_str` 在結尾加上文字。`String` 的 `clone` 會配置一塊新的記憶體，再複製全部文字，所以修改 `copied` 不影響 `title`，成本則隨內容的長度增加。複製寫成看得見的方法呼叫，讀程式的人因此找得到它發生的位置。

E0382 的 `help` 建議加上 `.clone()`，加上之後也能編譯。它是否合適，取決於兩份內容之後的用途：

- **兩邊都要各自保留或修改**：需要的就是兩份內容，例如把設定交給另一個元件保存，自己也繼續使用。
- **函式只讀取內容**：不需要第二份。函式的參數改成借用時，呼叫端能繼續使用原本的值，也沒有配置與複製的成本；重複呼叫 `print_title` 的那段錯誤訊息，結尾的 `note` 建議的就是這種改法。函式來自別人的套件、參數型別不能修改，而呼叫之後還要使用這個值時，`clone` 就是必要的成本。
- **移動之後還有一處讀取，而那一處可以提前**：不需要第二份。讀取排在移動之前時，移動之後沒有程式再使用原本的變數，錯誤就不會發生。

## 替型別實作 Copy 的條件：以磁碟監控程式的 DiskSpace 為例

欄位都實作了 `Copy` 時，是否替型別加上 `Copy` 仍然是一項選擇。一支磁碟監控程式用下面的型別保存一次讀取的結果，註解寫出了選擇 `Copy` 的理由：

```rust
/// 某個時間點的磁碟容量。
///
/// 只有兩個整數，複製的成本等於搬動 16 bytes，因此實作 `Copy`：
/// 傳給別的函式時自動複製，不會轉移所有權。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct DiskSpace {
    pub total_bytes: u64,
    /// 一般使用者可用的空間，不含系統保留的部分。
    pub available_bytes: u64,
}
```

兩個 `u64` 各佔 8 bytes，合計 16 bytes。`Debug`、`PartialEq` 與 `Eq` 提供列印與相等比較，與所有權無關。欄位是否都實作 `Copy` 由編譯器檢查，下面幾項由宣告型別的人判斷：

- **值會不會在原處持續修改**：`DiskSpace` 是一次讀取的結果，建立之後不再改變，多一份也代表同一次讀取，適合自動複製。計數器這類會累積變化的型別則不適合：實作 `Copy` 之後，把它傳進函式再增加計數，改到的是複製出來的那一份，原本的計數沒有變。這種程式能編譯：函式直接修改欄位、之後沒有讀取時，編譯器會提出警告；經由方法修改，或修改之後又讀取時，連警告也沒有。
- **內容的大小**：幾個整數的複製成本很低。含有上千個數字的陣列也能實作 `Copy`，但每次傳參數都會多出一份完整的內容，而且從程式碼看不出來；只實作 `Clone` 時，多出一份的位置必須寫出 `.clone()`。大型的陣列即使只是移動，也要搬動全部內容；傳給函式時改用借用，或把內容放進 `Vec`，就不必搬動，因為 `Vec` 移動時與 `String` 一樣只複製位址、長度與容量。
- **日後會不會加上不能自動複製的欄位**：加上 `String` 欄位時必須拿掉 `Copy`，原本依賴自動複製的程式會因此無法編譯。

[標準函式庫的文件](https://doc.rust-lang.org/std/marker/trait.Copy.html)建議，能實作 `Copy` 的型別通常就實作，日後可能不再符合條件的型別則先省略。無法確定會不會加上這類欄位時，只實作 `Clone` 的代價比較小：日後補上 `Copy`，使用這個型別的程式通常仍然能編譯，反過來拿掉 `Copy` 則會讓依賴自動複製的程式無法編譯。

## 依型別判斷原本的變數能否使用

看到 `let b = a;` 或 `f(a)` 時，`a` 之後能否使用由它的型別決定：

| `a` 的型別                                                   | 發生的動作                                               | `a` 之後的狀態                         |
| ------------------------------------------------------------ | -------------------------------------------------------- | -------------------------------------- |
| 整數、浮點數、`bool`、`char`                                 | 複製                                                     | 可以使用                               |
| 列出 `Copy` 的 `struct` 或 `enum`                            | 複製                                                     | 可以使用                               |
| 內容都實作 `Copy` 的陣列與 `Option`                          | 複製                                                     | 可以使用                               |
| `&T`（`T` 代表任意型別），也就是指向另一個值、只能讀取的參考 | 複製參考，不複製它指向的值                               | 可以使用                               |
| `&mut T`，也就是可以修改另一個值的參考                       | 指定時移動；傳給參數型別寫明 `&mut` 的函式時只是暫時借出 | 指定之後不能使用，傳給函式之後可以使用 |
| `String`、`Vec`（可增長的清單）                              | 移動                                                     | 不能使用                               |
| 沒有列出 `Copy` 的 `struct`、`enum`                          | 移動，即使欄位全部是整數                                 | 不能使用                               |
| 實作了 `Clone` 的型別，寫成 `a.clone()` 時                   | 依型別的 `Clone` 產生另一份                              | 可以使用                               |

`for item in a` 走訪 `Vec` 時同樣會移動 `a`，迴圈之後不能再使用它；寫成 `for item in &a` 時只借用，迴圈之後仍然可以使用。各種寫法的對照在 [集合與走訪：Vec、VecDeque、HashMap 與迭代器](/programming/rust/basic/02-types/collections-iteration/)。

變數宣告成 `let mut` 時，移動之後可以指定一個新的值給它，指定之後又能使用。

每次呼叫函式都交出所有權時，呼叫端若還要使用那個值，就得讓函式把它回傳，寫起來很繁瑣。讓函式暫時使用一個值、所有權留在原處的做法是 [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)。
