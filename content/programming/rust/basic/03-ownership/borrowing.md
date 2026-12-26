---
title: "借用：& 與 &mut 的用法、同時存在的限制與有效期間"
date: 2026-12-25
description: "說明 Rust 函式怎麼讀取或修改一個值而不取得所有權、共享參考與可變參考能否同時存在、借用在哪一行結束，以及參考的存在時間受到的限制，並對照 Dart 在執行期才發現的同類錯誤"
weight: 2
tags: ["rust", "borrowing", "reference", "dart"]
---

這篇說明怎麼使用一個值而不取得它的所有權（ownership）：用 `&` 借來讀取、用 `&mut` 借來修改、兩種借用能否同時存在、一次借用持續到哪一行、參考的存在時間受到什麼限制，以及函式的參數該選哪一種型別。每一項限制都附上違反時的編譯錯誤，並對照 Dart 裡同類的錯誤什麼時候出現。這些寫法處理的是所有權移動帶來的限制：把 `String` 傳進函式之後，呼叫端就不能再使用它。移動的規則在 [所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數](/programming/rust/basic/03-ownership/move-copy-clone/)。

範例都是完整的程式，可以整段貼進 `src/main.rs` 執行。錯誤訊息取自 rustc 1.101.0，只節錄指出錯誤位置與正文用到的部分。

## 用 & 借來讀取

參考（reference）指向一個值，但不擁有它。`&title` 建立一個指向 `title` 的參考，這個動作稱為借用（borrow）；參數型別 `&String` 表示函式接受的是參考：

```rust
fn title_length(title: &String) -> usize {
    title.chars().count()
}

fn main() {
    let title = String::from("4.8 GB");
    println!("{}", title_length(&title));
    println!("{title}");
}
```

輸出是 `6` 與 `4.8 GB`。值在擁有它的變數離開作用範圍時釋放，作用範圍通常到變數所在的大括號結尾為止。`title_length` 結束時離開作用範圍的只有參考，`String` 仍然由 `main` 裡的 `title` 擁有，所以最後一行可以繼續使用它。`usize` 是用來表示長度與位置的整數型別，位元數依目標平台而定。

從宣告處與呼叫處都看得出這是借用：宣告處的 `&String` 表示函式只借用，呼叫處的 `&title` 表示值沒有交出去。Dart 傳遞物件時一律共用同一個物件，從呼叫處看不出函式會不會保留或修改它。

實際的程式多半把這種參數寫成 `&str`，它接受 `String` 的參考，也接受直接寫在程式碼裡的文字，適用範圍較廣，說明在 [String 與 &str：擁有的文字、借用的文字與位元組位置](/programming/rust/basic/03-ownership/string-and-str/)。這裡寫 `&String`，是為了讓參考與被借用的型別直接對應。

## 用 &mut 借來修改

經由 `&` 建立的參考修改 `String` 的內容，無法編譯：

```rust
fn add_unit(title: &String) {
    title.push_str(" GB");
}

fn main() {
    let title = String::from("4.8");
    add_unit(&title);
    println!("{title}");
}
```

```text
error[E0596]: cannot borrow `*title` as mutable, as it is behind a `&` reference
 --> src/main.rs:2:5
  |
2 |     title.push_str(" GB");
  |     ^^^^^ `title` is a `&` reference, so it cannot be borrowed as mutable
  |
help: consider changing this to be a mutable reference
  |
1 | fn add_unit(title: &mut String) {
  |                     +++
```

訊息裡的 `*title` 是「`title` 這個參考所指向的值」，`*` 用來從參考取得它指向的值。用點號呼叫方法或讀取欄位時，編譯器會自動經由參考找到那個值，所以程式裡寫 `title.push_str(...)` 即可。拿參考指向的數字跟另一個數字比較，或經由可變參考改寫數字時，要自己寫 `*`，例如 `*sample < 100` 與 `*count += 1`。

要讓函式修改呼叫端的值，參數的型別、呼叫時的借用與變數的宣告都要寫出 `mut`：

```rust
fn add_unit(title: &mut String) {
    title.push_str(" GB");
}

fn main() {
    let mut title = String::from("4.8");
    add_unit(&mut title);
    println!("{title}");
}
```

輸出是 `4.8 GB`。讀 `main` 的人不必打開 `add_unit`，從 `&mut title` 就知道這次呼叫可能改變 `title`。變數的宣告漏寫 `mut` 時，錯誤代碼同樣是 E0596，訊息改成 ``cannot borrow `title` as mutable, as it is not declared as mutable``，在宣告處加上 `mut` 就能編譯。

`&` 建立的稱為共享參考（shared reference），`&mut` 建立的稱為可變參考（mutable reference）。編譯器的錯誤訊息把前者的借用寫成 immutable borrow，後者寫成 mutable borrow。

## 共享參考與可變參考同時存在的規則

同一個值的兩種參考能否同時存在，規則如下：

- 共享參考可以同時有任意多個。
- 可變參考還在使用的期間，不能經由另一個參考使用同一個值，共享或可變的都不行。

以下先借用清單的第一個元素，再加入新元素，最後才使用借來的參考。`Vec` 是可增長的清單，`vec![...]` 建立一個 `Vec`，`push` 在結尾加入元素：

```rust
fn main() {
    let mut samples = vec![120, 118, 90];
    let first = &samples[0];
    samples.push(85);
    println!("{first}");
}
```

```text
error[E0502]: cannot borrow `samples` as mutable because it is also borrowed as immutable
 --> src/main.rs:4:5
  |
3 |     let first = &samples[0];
  |                  ------- immutable borrow occurs here
4 |     samples.push(85);
  |     ^^^^^^^^^^^^^^^^ mutable borrow occurs here
5 |     println!("{first}");
  |                ----- immutable borrow later used here
```

`push` 會修改清單，所以呼叫 `samples.push(85)` 時，編譯器自動建立一個指向 `samples` 的可變參考，而 `first` 這個共享參考在下一行還要使用。如果允許這段程式執行，原本的記憶體放不下新元素時，`push` 會配置更大的一塊、搬移全部元素並釋放舊的那一塊，`first` 就指向已經釋放的記憶體。C++ 的同類程式可以編譯，執行時讀到什麼內容沒有保證。

同時使用兩個可變參考也不行：

```rust
fn main() {
    let mut title = String::from("4.8");
    let first = &mut title;
    let second = &mut title;
    first.push_str(" GB");
    second.push_str(" 可用");
}
```

```text
error[E0499]: cannot borrow `title` as mutable more than once at a time
 --> src/main.rs:4:18
  |
3 |     let first = &mut title;
  |                 ---------- first mutable borrow occurs here
4 |     let second = &mut title;
  |                  ^^^^^^^^^^ second mutable borrow occurs here
5 |     first.push_str(" GB");
  |     ----- first borrow later used here
```

一邊走訪清單、一邊修改它，同樣違反這組規則：

```rust
fn main() {
    let mut samples = vec![120, 118, 90];
    for sample in &samples {
        if *sample < 100 {
            samples.push(0);
        }
    }
}
```

走訪 `&samples` 時，`sample` 是指向元素的共享參考，所以比較大小時寫成 `*sample`。這段程式得到 E0502，訊息指出 `for` 迴圈從開始到結束都借用著 `samples`。

Dart 用 `for-in` 走訪清單時也不允許加入元素，但要到執行時才會發現：迴圈裡用 `samples.add(0)` 加入元素之後，取下一個元素時拋出 `Concurrent modification during iteration`。測試資料裡沒有小於 100 的值時，測試不會執行到加入元素的那一行，這個錯誤就會留到正式環境。

可變參考不與其他參考同時使用，函式的作者因此可以確定，手上有 `&mut` 的期間，沒有別處正在讀或寫同一個值。兩個執行緒未經協調就同時存取同一個值、其中至少一個寫入，稱為資料競爭（data race）；可變參考的這項限制加上編譯器對哪些型別能跨執行緒的檢查，讓一般的 Rust 程式在編譯時就排除資料競爭，檢查的內容在 [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/)。

## 一次借用的有效期間

一次借用從建立參考開始，到最後一次使用那個參考為止，不必等到大括號結束。把 `push` 移到最後一次使用 `first` 之後，兩者就不再衝突：

```rust
fn main() {
    let mut samples = vec![120, 118, 90];
    let first = &samples[0];
    println!("{first}");
    samples.push(85);
    println!("{}", samples.len());
}
```

輸出是 `120` 與 `4`。`first` 在 `println!` 之後沒有再使用，執行到 `push` 時已經沒有其他參考。

參考存放在另一個值裡，而那個值的型別自己實作了 `Drop` 時是例外。`Drop` 是讓型別在值釋放之前執行收尾動作的 trait，收尾動作可能還會用到那個參考，所以借用持續到這個值釋放為止；`Vec` 這類標準函式庫的容器不受影響。標準函式庫的 `Mutex` 讓多個執行緒輪流使用同一份資料，鎖住它的時候取得一個代表這次鎖定的值，這個值釋放時才解鎖，用法在 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。這個值還留在變數裡時移動那個 `Mutex`，即使之後沒有再使用這個值，編譯器仍然回報錯誤；先呼叫 `drop(變數)` 釋放它，就能移動。

E0502 的訊息標示了借用開始、發生衝突的動作，以及參考最後一次使用的位置。可行的改法依修改之後是否還需要那個值而不同：

- **參考可以提早用完**：最後一次使用排在修改之前時，修改發生的時候借用已經結束，如同先印出 `first` 再呼叫 `push` 的範例。
- **修改之後仍需要那個值，而且可以複製**：變數裡放一份獨立的值，借用在取得它的那一行就結束。整數這類實作了 `Copy` 的型別在指定時自動複製，所以 `let first = samples[0];` 取得的是獨立的整數，清單之後怎麼修改都不影響它；其他型別呼叫 `clone` 取得，成本隨內容的大小增加。
- **走訪途中才知道要修改什麼**：依修改的對象而不同。只改元素的內容時，走訪 `&mut samples`，用 `*sample = 0` 這樣的寫法修改；只刪除不要的元素時，清單的 `retain` 方法接受一個判斷要不要保留的函式。要加入元素時，走訪期間先把內容記在另一個清單，走訪結束、借用也結束之後再加入。

## 參考的存在時間與原本的值

參考指向的值必須在參考使用期間一直存在。以下的 `title` 宣告在內層的大括號裡，離開時就釋放。`let shown;` 先宣告變數，之後第一次指定不算修改，所以不必寫 `mut`：

```rust
fn main() {
    let shown;
    {
        let title = String::from("4.8 GB");
        shown = &title;
    }
    println!("{shown}");
}
```

```text
error[E0597]: `title` does not live long enough
 --> src/main.rs:5:17
  |
4 |         let title = String::from("4.8 GB");
  |             ----- binding `title` declared here
5 |         shown = &title;
  |                 ^^^^^^ borrowed value does not live long enough
6 |     }
  |     - `title` dropped here while still borrowed
7 |     println!("{shown}");
  |                ----- borrow later used here
```

Dart 沒有對應的錯誤，因為只要程式還能經由變數取得物件，垃圾回收就不會釋放它。Rust 的值在擁有者離開作用範圍時釋放，參考無法延長它的存在時間，所以編譯器要求參考先結束。需要讓值活得更久時，交出所有權：把 `shown = &title;` 改成 `shown = title;`，值移動到外層的變數，就不會在內層結束時釋放。

借用期間移動原本的值，屬於同一類限制。`let shown = &title;` 之後寫 `let moved = title;`，而後面還使用 `shown` 時，錯誤是 E0505，訊息是 ``cannot move out of `title` because it is borrowed``。

函式回傳參考時，編譯器依函式的宣告判斷它借用自哪個參數，寫法在 [生命週期：回傳的參考借用自哪個參數](/programming/rust/basic/03-ownership/lifetimes/)。

## 依函式對參數的操作選擇參數型別

函式對參數做的事，決定了參數的寫法。表中的 `T` 代表任意型別；`Copy` 型別指整數、`bool` 這類傳參數時會自動複製的型別：

| 函式的需要                                                                       | 參數寫法                               | 呼叫之後，呼叫端的變數       |
| -------------------------------------------------------------------------------- | -------------------------------------- | ---------------------------- |
| 只讀取內容                                                                       | `&T`，文字寫成 `&str`，清單寫成 `&[T]` | 可以使用                     |
| 修改呼叫端的值                                                                   | `&mut T`                               | 可以使用，內容可能改變       |
| 在函式結束後繼續保存，例如存進欄位或交給另一個執行緒；或把內容移出來轉成另一個值 | `T`                                    | 不能使用，除非是 `Copy` 型別 |
| 只讀取，而且型別是整數這類小型的 `Copy` 型別                                     | `T`                                    | 可以使用                     |

`&[T]` 接受 `Vec` 的參考，也接受固定長度的陣列的參考，適用範圍比 `&Vec<T>` 廣。小型的 `Copy` 型別直接傳值，是因為複製一個整數與傳遞一個參考的成本相近，寫起來也比較簡單。

`&T` 對呼叫端的限制最少，所以還不確定函式需要讀取、修改還是取得所有權時，它是代價最小的起點：不夠用時，編譯器會指出哪一行需要修改或取得所有權。編譯器指出某一行需要所有權，而函式只需要其中一部分內容時，借用或複製那一部分就足夠，參數不必改成 `T`。參數一開始寫成 `T` 時函式同樣能編譯，但 `Copy` 型別以外的值傳進去之後，呼叫函式的程式就不能再使用它，除非先複製一份。

方法的 `self` 參數遵守同一組規則，只是寫法較短，見 [&self、&mut self 與 self：方法對值的讀取、修改與取得](/programming/rust/basic/03-ownership/self-receivers/)。
