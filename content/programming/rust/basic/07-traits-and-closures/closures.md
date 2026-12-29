---
title: "閉包：捕捉變數、Fn 的三種條件與存進欄位"
date: 2026-12-26
description: "說明閉包怎麼使用外面的變數、什麼時候要加 move、Fn、FnMut 與 FnOnce 各允許什麼、傳入方法名稱時的 not general enough 錯誤、回傳閉包與把不同的閉包放進同一個欄位或集合時的寫法，並用一個選單處理函式的案例說明 Arc<dyn Fn> 為什麼需要 Arc"
weight: 3
tags: ["rust", "closure", "trait", "dart"]
---

閉包（closure）是可以存進變數、當成參數傳遞的一段程式，能使用宣告它的位置看得到的變數，相當於 Dart 的匿名函式。本篇說明閉包怎麼使用外面的變數、`move` 的作用、`Fn`、`FnMut` 與 `FnOnce` 三種條件的差別、參數該要求哪一種、用方法名稱代替閉包時的 `not general enough` 錯誤、怎麼回傳閉包，以及怎麼把閉包存進 `struct` 與集合，並用選單的處理函式說明 `Arc<dyn Fn>`。

所有權的規則在 [所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數](/programming/rust/basic/03-ownership/move-copy-clone/)，借用的規則在 [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)，trait 與 `dyn` 在 [trait：讓不同的型別提供相同的方法](/programming/rust/basic/07-traits-and-closures/traits/)。把閉包交給執行緒的條件在 [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/)。輸出取自 rustc 1.101.0。

## 閉包怎麼使用外面的變數

閉包的參數寫在兩條直線之間，後面接一個運算式或大括號區塊。使用外面的變數稱為捕捉（capture），編譯器依閉包裡的操作，選擇限制最少的捕捉方式：

```rust
fn main() {
    let limit = 100;
    let is_low = |available: u64| available < limit;
    println!("{} {}", is_low(90), is_low(120));

    let mut alerts = 0;
    let mut record = |available: u64| {
        if available < limit {
            alerts += 1;
        }
    };
    record(90);
    record(80);
    println!("{alerts}");

    let name = String::from("報告");
    let finish = || name;
    println!("{}", finish());
}
```

```text
true false
2
報告
```

- **`is_low` 只讀取 `limit`**：用共享參考（`&`）捕捉，外面仍然可以讀取。
- **`record` 修改 `alerts`**：用可變參考（`&mut`）捕捉，閉包本身要宣告成 `let mut`。`record` 還會再使用的期間，外面不能讀取 `alerts`。
- **`finish` 把 `name` 交出去**：取得 `name` 的所有權，之後外面不能再使用 `name`。

參數的型別通常由編譯器推斷，這裡寫出來是為了容易讀。Dart 的閉包一律持有變數本身，何時釋放由垃圾回收決定，沒有這三種分別。

## move：把變數移進閉包

閉包會活得比目前的函式更久時，用參考捕捉就不夠。以下的函式回傳一個閉包：

```rust
fn below(limit: u64) -> impl Fn(u64) -> bool {
    |available| available < limit
}

fn main() {
    let is_low = below(100);
    println!("{}", is_low(90));
}
```

```text
error[E0373]: closure may outlive the current function, but it borrows `limit`, which is owned by the current function
 --> src/main.rs:2:5
  |
2 |     |available| available < limit
  |     ^^^^^^^^^^^             ----- `limit` is borrowed here
  |     |
  |     may outlive borrowed value `limit`
  ...
help: to force the closure to take ownership of `limit` (and any other referenced variables), use the `move` keyword
```

`limit` 在 `below` 結束時消失，而閉包還要使用它。寫成 `move |available| available < limit`，`limit` 就移進閉包，程式可以編譯。`move` 對閉包裡用到的每一個外面的變數都有效；實作了 `Copy` 的整數會複製一份，外面的變數仍然可以使用；`String` 會移動，外面的變數不能再使用。

外面還要用到 `String` 時，先 `clone` 一份再移進去，或改用 `Arc` 共用同一份。

## Fn、FnMut 與 FnOnce

每個閉包都有自己的型別，沒有名稱可以寫，所以參數用 trait 描述能接受哪一種閉包。三種 trait 依「呼叫時對捕捉的變數做什麼」區分：

| 條件     | 呼叫的次數       | 閉包可以對捕捉的變數做什麼 | 範例裡的閉包 |
| -------- | ---------------- | -------------------------- | ------------ |
| `Fn`     | 任意次，可以同時 | 只讀取                     | `is_low`     |
| `FnMut`  | 任意次，一次一個 | 讀取與修改                 | `record`     |
| `FnOnce` | 一次             | 讀取、修改與交出所有權     | `finish`     |

符合 `Fn` 的閉包也符合 `FnMut` 與 `FnOnce`，符合 `FnMut` 的也符合 `FnOnce`，反過來不成立：`is_low` 可以交給要求 `Fn`、`FnMut` 或 `FnOnce` 的參數，`finish` 只能交給要求 `FnOnce` 的參數。第二次呼叫 `finish` 會得到 `E0382`，訊息說明閉包把 `name` 移出去了，所以不能再呼叫。

參數要求 `Fn` 而閉包修改了變數時：

```rust
fn call_twice(action: impl Fn()) {
    action();
    action();
}

fn main() {
    let mut count = 0;
    call_twice(|| count += 1);
    println!("{count}");
}
```

```text
error[E0594]: cannot assign to `count`, as it is a captured variable in a `Fn` closure
 --> src/main.rs:8:19
  |
1 | fn call_twice(action: impl Fn()) {
  |                       --------- change this to accept `FnMut` instead of `Fn`
```

函式是自己寫的，就照提示改成 `mut action: impl FnMut()`。參數要加上 `mut`，因為呼叫 `FnMut` 可能修改閉包捕捉的內容。

`move` 與這三種條件是兩件事。`move` 決定變數怎麼進入閉包，條件決定呼叫時做了什麼；`move` 進去之後只讀取的閉包仍然符合 `Fn`。

## 參數該要求哪一種條件

寫接受閉包的函式時，依函式怎麼呼叫它來決定，要求越少，能傳入的閉包越多：

- **只呼叫一次**：要求 `FnOnce`，每一種閉包都能傳入。標準函式庫的 `unwrap_or_else` 屬於這一種。
- **呼叫好幾次，一次一個**：要求 `FnMut`，例如 `for_each`、`retain` 與失敗時重試的函式。
- **要在呼叫的途中再次呼叫它**：要求 `Fn`。
- **存起來由好幾個執行緒呼叫**：要求 `Fn`，並加上 `Send + Sync`。需要修改的內容放進 `Mutex`，閉包本身就只讀取。

沒有捕捉任何變數的閉包與一般的函式，型別可以寫成 `fn(u64) -> bool`，小寫的 `fn` 是函式指標。用一般函式的名稱傳給要求 `impl Fn(u64) -> bool` 的參數也可以，例如 `.map(String::from)`。

## 傳入方法名稱時的錯誤：not general enough

方法也能用名稱傳入，寫成 `型別::方法`。型別帶有生命週期、參數又寫成 `&Report<'_>` 這種形式時，這個寫法會編譯失敗。以下的 `Report` 借用一份名稱清單，`with_report` 在函式裡建立 `Report`，再交給傳入的動作：

```rust
struct Report<'a> {
    names: &'a [String],
}

impl<'a> Report<'a> {
    fn count(&self) -> usize {
        self.names.len()
    }
}

fn with_report(action: impl FnOnce(&Report<'_>) -> usize) -> usize {
    let names = vec![String::from("磁碟"), String::from("記憶體")];
    action(&Report { names: &names })
}

fn main() {
    println!("{}", with_report(Report::count));
}
```

```text
error: implementation of `FnOnce` is not general enough
  --> src/main.rs:17:20
   |
17 |     println!("{}", with_report(Report::count));
   |                    ^^^^^^^^^^^^^^^^^^^^^^^^^^
   |
note: `for<'a> fn(&'a Report<'2>) -> usize {Report::<'2>::count}` must implement `FnOnce<(&Report<'1>,)>`, for any lifetime `'1`...
   = note: ...but it actually implements `FnOnce<(&Report<'2>,)>`, for some specific lifetime `'2`
```

兩行 `note` 寫出了要求與實際的差別。`FnOnce(&Report<'_>)` 要求傳入的動作接受任何生命週期的 `Report`（`for any lifetime`），因為 `names` 是 `with_report` 的區域變數，呼叫端寫不出它的生命週期。`count` 定義在 `impl<'a> Report<'a>` 裡，`'a` 屬於 `Report` 這個型別，寫出 `Report::count` 時就要選定一個，得到的函式只接受那一種 `Report`（`for some specific lifetime`）。

改成在傳入的位置寫閉包，就能編譯，輸出 `2`：

```rust
println!("{}", with_report(|report| report.count()));
```

閉包直接寫在引數的位置時，編譯器依 `with_report` 要求的條件決定參數的型別，所以閉包接受任何生命週期。先存進變數再傳入時，編譯器在宣告的那一行看不到這項條件，`let count = |report| Report::count(report);` 會得到同樣的錯誤；提示要求替參數寫上型別，改成 `|report: &Report<'_>|` 就能編譯。

傳入一般函式 `fn count(report: &Report<'_>) -> usize` 的名稱也可以，因為這裡的生命週期屬於函式，每次呼叫時才決定。型別沒有生命週期時，`型別::方法` 可以直接傳入。生命週期的標示在 [生命週期：回傳的參考借用自哪個參數](/programming/rust/basic/03-ownership/lifetimes/)。

## 把閉包存進集合與欄位

每個閉包的型別都不同，即使內容相同。捕捉了變數的兩個閉包因此不能直接放進同一個 `Vec`，例如 `vec![move |x: u64| x < limit, move |x: u64| x > limit]`：

```text
error[E0308]: mismatched types
  = note: no two closures, even if identical, have the same type
  = help: consider boxing your closure and/or using it as a trait object
```

沒有捕捉變數的閉包會自動轉成函式指標 `fn(u64) -> bool`，可以直接放在一起。捕捉了變數時，用 `Box<dyn Fn(...)>` 包起來，型別就相同：

```rust
fn main() {
    let limit = 100;
    let checks: Vec<Box<dyn Fn(u64) -> bool>> = vec![
        Box::new(move |available| available < limit),
        Box::new(|available| available % 2 == 1),
    ];
    println!("{}", checks.iter().filter(|check| check(91)).count());
}
```

輸出是 `2`，91 符合兩項檢查。`struct` 的欄位也用同樣的寫法：

```rust
struct Button {
    on_click: Box<dyn Fn(u64)>,
}

impl Button {
    fn click(&self) {
        (self.on_click)(3);
    }
}

fn main() {
    let name = String::from("重新整理");
    let button = Button {
        on_click: Box::new(move |times| println!("{name} {times}")),
    };
    button.click();
}
```

輸出是 `重新整理 3`。呼叫欄位裡的閉包要加括號；寫成 `self.on_click(3)` 時，編譯器會去找名為 `on_click` 的方法，得到 `E0599`。存進欄位的閉包捕捉了區域變數時要加 `move`，因為欄位的型別寫成 `Box<dyn Fn(...)>` 時，裡面的閉包預設不能借用區域變數。直接寫 `on_click: Fn(u64)` 會得到 `E0782`，因為 `Fn` 是 trait，不是型別。

欄位永遠只放一種閉包時，可以用型別參數 `struct Button<F: Fn(u64)>`，省去 `Box`，代價是每個使用 `Button` 的位置都要帶著 `F`。多數情形用 `Box<dyn Fn>` 比較簡單。

## 案例：選單處理函式的型別 Arc<dyn Fn>

一支磁碟監控程式使用一個系統匣選單的套件，套件讓程式登記一個處理函式，使用者點選單時呼叫。直接傳入閉包得到的錯誤是：

```text
error[E0308]: mismatched types
   = note: expected struct `Arc<dyn std::ops::Fn(MenuEvent) + Send + Sync>`
             found closure `{closure@crates/daemon/src/main.rs:32:39: 32:51}`
```

用 `Arc::new(...)` 把閉包包起來就能編譯。這個型別由外往內讀：

- **`Arc`**：由好幾個地方共同持有的指標，`clone` 只增加計數，不複製閉包。
- **`dyn Fn(MenuEvent)`**：任何接受 `MenuEvent`、可以重複呼叫的閉包。
- **`Send + Sync`**：可以交給其他執行緒，也可以由好幾個執行緒同時使用。

套件在呼叫處理函式之前要先 `clone` 一份，`Box<dyn Fn>` 做不到，所以用 `Arc`。以下是簡化的寫法：

```rust
use std::sync::{Arc, Mutex};

type Handler = Arc<dyn Fn(&str) + Send + Sync>;

#[derive(Default)]
struct Menu {
    handler: Mutex<Option<Handler>>,
}

impl Menu {
    fn set_handler(&self, handler: Handler) {
        *self.handler.lock().unwrap() = Some(handler);
    }

    fn click(&self, item: &str) {
        // 先複製一份並放開鎖，處理函式才能再設定新的處理函式
        let handler = self.handler.lock().unwrap().clone();
        if let Some(handler) = handler {
            handler(item);
        }
    }
}

fn main() {
    let menu = Arc::new(Menu::default());
    let shared = Arc::clone(&menu);
    menu.set_handler(Arc::new(move |item| {
        println!("第一次選了{item}");
        shared.set_handler(Arc::new(|item| println!("之後選了{item}")));
    }));
    menu.click("離開");
    menu.click("設定");
}
```

```text
第一次選了離開
之後選了設定
```

`type Handler = ...` 替較長的型別取一個名稱。`#[derive(Default)]` 產生 `Menu::default()`，每個欄位用各自的預設值，`Option` 的預設值是 `None`。處理函式執行的途中又設定了新的處理函式，`set_handler` 需要取得鎖；`click` 若持有鎖直到處理函式結束，`set_handler` 就會一直等待同一個執行緒還沒放開的鎖，程式停住。`click` 因此先 `clone` 一份、放開鎖再呼叫，而 `Box<dyn Fn>` 不能 `clone`。

登記的處理函式只有一個持有者、呼叫時也不會再修改登記的內容時，用 `Box<dyn Fn>` 就夠了。

## Dart 的函式型別

Dart 寫 `void Function(String)` 就能當成參數、欄位與集合的元素，記憶體由垃圾回收處理。Rust 把三件事寫進型別：呼叫時會不會修改捕捉的內容（`Fn`、`FnMut`、`FnOnce`）、由誰持有（`impl`、`Box`、`Arc`），以及能不能交給其他執行緒（`Send`、`Sync`）。型別比較長，換來的是編譯器能檢查：只能呼叫一次的閉包不會被呼叫兩次，使用 `Rc` 的閉包不會被交給另一個執行緒。

## 傳遞與保存閉包的選擇依據

- **當成參數，在函式裡用完**：`impl FnOnce`、`impl FnMut` 或 `impl Fn`，依呼叫的方式選擇。用閉包傳入查詢、讓函式不依賴資料庫的例子，在 [先規劃、再套用：把刪除的判斷寫成純函式](/programming/rust/advanced/plan-then-apply/)。
- **回傳一個閉包**：`impl Fn(...) -> ...` 加上 `move`；不同的分支回傳不同的閉包時用 `Box<dyn Fn>`。
- **存進欄位或集合，只有一個持有者**：`Box<dyn Fn>`；呼叫時要修改捕捉的內容用 `Box<dyn FnMut>`。要交給另一個執行緒時加上 `Send`，寫成 `Box<dyn Fn(...) + Send>`。每個閉包只執行一次時，例如排隊等待執行的工作，用 `Box<dyn FnOnce()>`，呼叫時要把它從集合或欄位取出來。
- **由好幾個地方或執行緒共用同一個閉包**：`Arc<dyn Fn(...) + Send + Sync>`；只在同一個執行緒裡共用時，用 `Rc<dyn Fn(...)>`。
