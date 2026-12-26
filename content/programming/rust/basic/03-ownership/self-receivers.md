---
title: "&self、&mut self 與 self：方法對值的讀取、修改與取得"
date: 2026-12-25
description: "說明 Rust 方法用 &self、&mut self 與 self 各能做什麼、改變寫法之後呼叫端要跟著改的位置，並以選單列文字更新的實例說明從讀取改成修改的過程，對照 Dart 的方法與 final"
weight: 3
tags: ["rust", "borrowing", "method", "dart"]
---

Rust 方法的第一個參數最常見的寫法是 `&self`、`&mut self` 與 `self`：`&self` 讀取一個值，`&mut self` 修改它，`self` 取得它的所有權（ownership），也就是改由方法負責釋放這個值。本篇說明每一種寫法允許做的事、呼叫端的變數要怎麼宣告、寫錯時的編譯錯誤、一支磁碟監控程式把 `&self` 改成 `&mut self` 時呼叫端跟著修改的過程，以及依方法對欄位的操作選擇寫法。對照的對象是 Dart 的方法與 `final`。共享參考與可變參考的規則在 [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)，這裡把同一組規則用在方法上。

範例都是完整的程式，可以整段貼進 `src/main.rs` 執行；例外是磁碟監控程式的實例，那些片段不能單獨執行。錯誤訊息取自 rustc 1.101.0，只節錄指出錯誤位置與正文用到的部分。

## self 參數的寫法與對應的型別

方法的 `self` 是呼叫時點號左邊的那個值，大寫開頭的 `Self` 是目前這個型別的別名。`&self`、`&mut self` 與 `self` 各是一種參數型別的縮寫：

| 寫法        | 完整的型別        | 方法可以做的事           | 呼叫之後，原本的變數            |
| ----------- | ----------------- | ------------------------ | ------------------------------- |
| `&self`     | `self: &Self`     | 讀取欄位                 | 可以使用                        |
| `&mut self` | `self: &mut Self` | 讀取與修改欄位           | 可以使用，內容可能改變          |
| `self`      | `self: Self`      | 取得整個值，包括移出欄位 | 不能使用，除非型別實作了 `Copy` |

`Copy` 型別指整數這類傳遞時會自動複製的型別，交出去之後原本的變數仍然可以使用；沒有實作 `Copy` 的型別則會移走所有權。

方法寫在型別的 `impl` 區塊裡。以下的型別保存目前顯示的文字與更新次數，`show` 只在文字改變時更新這兩個欄位。`updates`、`show` 與 `into_title` 各用一種寫法：

```rust
struct Display {
    shown_title: String,
    updates: u32,
}

impl Display {
    fn new() -> Self {
        Self {
            shown_title: String::new(),
            updates: 0,
        }
    }

    fn updates(&self) -> u32 {
        self.updates
    }

    fn show(&mut self, title: String) {
        if title != self.shown_title {
            self.updates += 1;
            self.shown_title = title;
        }
    }

    fn into_title(self) -> String {
        self.shown_title
    }
}

fn main() {
    let mut display = Display::new();
    display.show(String::from("4.8 GB"));
    display.show(String::from("4.8 GB"));
    display.show(String::from("4.7 GB"));
    println!("更新 {} 次", display.updates());
    println!("最後顯示 {}", display.into_title());
}
```

```text
更新 2 次
最後顯示 4.7 GB
```

呼叫時一律寫成 `display.show(...)`，不必寫成 `(&mut display).show(...)`。編譯器依方法的宣告自動加上 `&` 或 `&mut`，一般函式的參數則要自己寫出來。

## 用 &mut self 修改欄位

方法要修改欄位時，第一個參數寫成 `&mut self`。把 `show` 改成 `&self`，方法裡每一處修改欄位的地方都會出現錯誤，以下是第一處：

```text
error[E0594]: cannot assign to `self.updates`, which is behind a `&` reference
  --> src/main.rs:20:13
   |
20 |             self.updates += 1;
   |             ^^^^^^^^^^^^^^^^^ `self` is a `&` reference, so it cannot be written to
   |
help: consider changing this to be a mutable reference
   |
18 |     fn show(&mut self, title: String) {
   |              +++
```

這項檢查讓方法的宣告成為可靠的說明：看到 `&self`，就知道這個方法不會重新指定欄位，不必讀它的內容。例外是欄位用到 `Cell`、`Mutex` 這類型別時，程式可以經由共享參考修改它們的內容，這種設計稱為內部可變性（interior mutability）。Dart 的方法可以隨時修改沒有宣告成 `final` 的欄位，要知道一個名稱像是查詢的方法有沒有順便更新快取或計數，得讀它的內容或文件。

## 呼叫 &mut self 方法時的變數宣告

呼叫 `&mut self` 的方法等於建立一個可變參考，所以擁有這個值的變數必須宣告成 `mut`。把 `main` 裡的 `let mut display` 改成 `let display`：

```text
error[E0596]: cannot borrow `display` as mutable, as it is not declared as mutable
  --> src/main.rs:31:9
   |
31 |     let display = Display::new();
   |         ^^^^^^^ not mutable
32 |     display.show(String::from("4.8 GB"));
   |     ------- cannot borrow as mutable
```

變數或參數本身已經是可變參考時，直接呼叫即可，不必再加 `mut`。例如函式的參數寫成 `display: &mut Display` 時，函式裡可以呼叫 `display.show(...)`；這時 `mut` 寫在擁有那個值的變數上。

Dart 的 `final display = Display();` 仍然可以呼叫會修改欄位的方法，因為 `final` 只限制變數不能改指向別的物件。Rust 用 `let` 宣告的變數擁有一個值時，變數不能重新指定，值的欄位也不能修改，所以宣告處沒有 `mut` 時，就知道後面不會對它呼叫 `&mut self` 的方法。

可變參考不能與其他參考同時使用，這項限制也適用於方法：指向某個欄位的參考之後還要使用時，中間不能呼叫 `&mut self` 的方法。

## 用 self 取得整個值

`into_title(self)` 取得整個 `Display`，再把 `shown_title` 移出來回傳。呼叫之後，原本的變數不能再使用。把 `main` 的最後兩行對調，先呼叫 `into_title` 再呼叫 `updates`：

```text
error[E0382]: borrow of moved value: `display`
  --> src/main.rs:36:25
   |
31 |     let mut display = Display::new();
   |         ----------- move occurs because `display` has type `Display`, which does not implement the `Copy` trait
...
35 |     println!("最後顯示 {}", display.into_title());
   |                                     ------------ `display` moved due to this method call
36 |     println!("更新 {} 次", display.updates());
   |                            ^^^^^^^ value borrowed here after move
```

這種寫法適合呼叫之後原本的值就不該再使用的方法，例如把一個值轉成另一種型別，或結束一個連線。在 Dart 寫出同樣的限制時，可以在物件裡記錄是否已經關閉，誤用時在執行期拋出錯誤；Rust 的呼叫端在編譯時就會得到錯誤。

方法名稱也有慣例：`into_` 開頭的方法通常取得所有權並轉成別的型別，`as_` 開頭的通常只借用，`to_` 開頭的通常會產生一份新的內容。

## 實例：選單列文字從每次更新改成有變才更新

一支磁碟監控程式每秒讀取一次可用空間，並把文字顯示在 macOS 的選單列。下面的 `show` 是代表選單列圖示的型別的方法：`sample` 是讀取的結果，`title(sample)` 把它轉成要顯示的文字，`self.icon` 是圖示。`set_title` 的參數寫成 `Some(文字)` 時顯示那段文字，它接受 `String`，也接受 `String` 的參考。原本的方法每次都把文字交給系統，沒有修改自己的欄位，所以宣告成 `&self`：

```rust
pub fn show(&self, sample: &io::Result<DiskSpace>) {
    self.icon.set_title(Some(title(sample)));
}
```

`show` 宣告成 `&self` 仍然能改變畫面，屬於欄位用到 `Cell` 這類型別的例外：`self.icon` 的型別來自外部套件，套件內部用同一類型別保存圖示的狀態，所以 `set_title` 只要求 `&self`。

在開發用的機器上量測，每秒更新這段文字時，整支程式約使用 0.8% 的 CPU，而大多數時候文字並沒有變。改善的方式是記住上次的文字，有變才更新，因此型別多了 `shown_title` 欄位，方法需要修改它：

```rust
pub fn show(&mut self, sample: &io::Result<DiskSpace>) {
    let title = title(sample);
    if title != self.shown_title {
        self.icon.set_title(Some(&title));
        self.shown_title = title;
    }
}
```

`let title = title(sample);` 之後，`title` 指的是轉好的文字，不再是同名的函式。`if` 裡兩行的順序由所有權決定。`Some(&title)` 只借用文字，`self.shown_title = title;` 則把所有權移進欄位，移動之後不能再使用 `title`，所以排在最後。

方法改好之後，錯誤出現在呼叫端。程式啟動時圖示還沒建立，所以變數 `tray` 的型別是 `Option`：沒有圖示時是 `None`，有圖示時是 `Some(圖示)`。呼叫前用 `if let` 比對，符合 `Some` 時把裡面的內容放進大括號內另一個也叫 `tray` 的變數，不符合時略過。`Option` 與 `if let` 的用法在 [enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/)：

```rust
if let Some(tray) = &tray {
    tray.show(&sample);
}
```

```text
error[E0596]: cannot borrow `*tray` as mutable, as it is behind a `&` reference
  --> crates/daemon/src/main.rs:56:21
   |
56 |                     tray.show(&sample);
   |                     ^^^^ `tray` is a `&` reference, so it cannot be borrowed as mutable
```

`if let` 比對的是 `&tray`，取出來的內容也就是共享參考，無法呼叫 `&mut self` 的方法。把借用改成可變的就能編譯：

```rust
if let Some(tray) = &mut tray {
    tray.show(&sample);
}
```

外層的 `tray` 擁有這個值，所以要宣告成 `let mut tray`；這支程式原本就這樣宣告，因為 `tray` 的內容要從 `None` 換成 `Some`。大括號裡的 `tray` 是取出來的可變參考，不必寫 `mut`。修改之後在同一台機器量測 30 秒，整支程式平均約使用 0.17% 的 CPU。修改前後的兩個數字都取自這支程式的早期版本，當時它只讀取可用空間；後來的版本加入其他監控項目，平時的用量也隨之提高，所以這兩個數字只用來比較這一次修改的效果。

`self` 的寫法是方法對外約定的一部分。從 `&self` 改成 `&mut self` 時，方法名稱與其他參數都沒有變，呼叫端仍然要修改。呼叫端都在同一個專案裡時，編譯器會列出要修改的位置，如同這個實例。方法公開給別的專案使用時，這項改變會讓那些專案無法編譯，所以預期會修改欄位的公開方法，一開始就寫成 `&mut self`。已經公開成 `&self` 的方法之後要加上計數或快取時，新增的欄位可以放進 `Cell`、`Mutex` 這類型別，方法的寫法不必改，做法在 [內部可變性：用 Cell 與 RefCell 在 &self 的方法裡修改欄位](/programming/rust/basic/03-ownership/interior-mutability/)。

## 依方法對欄位的操作選擇 self 的寫法

方法對欄位做的事決定了寫法，每一種寫法對呼叫端的要求不同：

- **只讀取欄位**：`&self`。呼叫端的變數不必可變，同一時間也能有其他共享參考。小型的 `Copy` 型別寫成 `self` 也可以，呼叫時自動複製，原本的變數仍然能使用。
- **把欄位的內容交給呼叫端，而這個值之後還要使用**：仍然是 `&self`。直接回傳 `self.shown_title` 會把欄位移出來，編譯器回報 E0507，訊息是 ``cannot move out of `self.shown_title` which is behind a shared reference``。回傳型別寫成 `&str`、內容寫成 `&self.shown_title` 時，呼叫端借用這段文字；寫成 `self.shown_title.clone()` 時，呼叫端得到獨立的一份，代價是一次複製。
- **修改欄位，之後還要繼續使用這個值**：`&mut self`。呼叫端要能取得可變參考，也就是擁有這個值的變數宣告成 `mut`，或手上已經有 `&mut`；呼叫期間不能使用其他參考。
- **呼叫之後這個值不再使用，例如把欄位移出來轉成另一種型別**：`self`。呼叫端交出所有權。

呼叫端都在自己的專案裡，而還不確定方法會不會修改欄位時，`&self` 是代價最小的起點，理由與一般函式的參數相同：方法需要修改欄位時，編譯器會在那一行指出來。反過來，一開始就寫成 `&mut self` 時，編譯器不會提醒這個方法沒有修改欄位，而每個呼叫端都得取得可變參考。
