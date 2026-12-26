---
title: "生命週期：回傳的參考借用自哪個參數"
date: 2026-12-26
description: "說明函式宣告裡的 'a 表示什麼、什麼情形可以省略、編譯器要求標示時怎麼判斷該標在哪個參數、標得太寬會讓呼叫端多出哪些限制，以及 struct 的欄位存放參考時的寫法與代價"
weight: 5
tags: ["rust", "ownership", "lifetime", "dart"]
---

函式回傳參考時，編譯器要知道它借用自哪個參數，才能確認原本的內容還在。這個關係用生命週期（lifetime，參考有效的期間）標示，寫成 `'a` 這樣以單引號開頭的名稱。本篇說明編譯器什麼時候要求標示、`'a` 表達的意思、可以省略的情形、`&self` 的預設與實際不符時的錯誤、標示的範圍對呼叫端的影響、`struct` 存放參考的寫法，以及什麼時候改用擁有內容的型別比較省事。

借用的規則在 [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)，`&str` 與 `String` 的差別在 [String 與 &str：擁有的文字、借用的文字與位元組位置](/programming/rust/basic/03-ownership/string-and-str/)。輸出取自 rustc 1.101.0。

## 編譯器要求標示的情形

以下的函式回傳兩段文字裡比較長的一段：

```rust
fn longer(first: &str, second: &str) -> &str {
    if first.len() > second.len() { first } else { second }
}

fn main() {
    println!("{}", longer("a", "bb"));
}
```

```text
error[E0106]: missing lifetime specifier
 --> src/main.rs:1:41
  |
1 | fn longer(first: &str, second: &str) -> &str {
  |                  ----          ----     ^ expected named lifetime parameter
  |
  = help: this function's return type contains a borrowed value, but the signature does not say whether it is borrowed from `first` or `second`
help: consider introducing a named lifetime parameter
  |
1 | fn longer<'a>(first: &'a str, second: &'a str) -> &'a str {
  |          ++++         ++               ++          ++
```

呼叫端拿到結果之後，要知道 `first` 與 `second` 哪一個必須繼續留著。編譯器只看函式的宣告，不看裡面的程式，所以這個關係要寫在宣告上。照提示修改之後可以編譯。

`<'a>` 宣告一個生命週期的名稱，寫在函式名稱之後，代表一段期間；`&'a str` 表示這個參考在 `'a` 這段期間內有效。參數與回傳值寫同一個名稱，就表示回傳值可能借用自那個參數。整個宣告讀成：結果可能借用自 `first`，也可能借用自 `second`，使用結果的期間，兩者的內容都要還在。名稱可以自己取，習慣用 `'a`、`'b`。

標示不會延長任何內容存在的時間，只是說明關係，讓編譯器檢查。呼叫端違反時，錯誤出現在呼叫的位置。以下的 `split('/')` 依 `/` 逐段切開，`next()` 取出第一段，沒有時是 `None`，`unwrap_or` 改用 `path`：

```rust
fn first_part<'a>(path: &'a str) -> &'a str {
    path.split('/').next().unwrap_or(path)
}

fn main() {
    let part;
    {
        let path = String::from("Library/Caches");
        part = first_part(&path);
    }
    println!("{part}");
}
```

```text
error[E0597]: `path` does not live long enough
  --> src/main.rs:9:27
   |
 8 |         let path = String::from("Library/Caches");
   |             ---- binding `path` declared here
 9 |         part = first_part(&path);
   |                           ^^^^^ borrowed value does not live long enough
10 |     }
   |     - `path` dropped here while still borrowed
11 |     println!("{part}");
   |                ---- borrow later used here
```

`part` 指向 `path` 的內容，`path` 在內層的右大括號釋放，之後就不能再使用 `part`。Dart 的物件只要程式還能經由變數取得，就不會被回收，所以函式的宣告不必說明這個關係。

## 可以省略標示的情形

`first_part` 的 `'a` 可以省略，寫成 `fn first_part(path: &str) -> &str`。編譯器依固定的規則補上，常見的函式因此看不到 `'a`：

- **參數裡只有一個生命週期**：回傳的參考借用自它。最常見的是只有一個參數是參考。
- **方法的第一個參數是 `&self` 或 `&mut self`**：回傳的參考借用自 `self`，不論還有沒有其他參考參數。
- **其他情形**：要自己標示，`longer` 有兩個參考而沒有 `self`，所以得到 `E0106`。

規則只看宣告的形式，不看實際回傳什麼。回傳的內容與規則不同時，也要自己標示。

## 方法回傳的內容不是來自 self

一支磁碟監控程式用路徑的樣式比對實際的路徑，例如樣式 `Library/Caches/*`，並回傳 `*` 對到的那一層名稱。名稱是實際路徑的一部分，不在樣式裡。`Rule` 保存一個樣式，`parts` 是拆開的每一層。省略標示的寫法無法編譯：

```rust
struct Rule {
    parts: Vec<String>,
}

impl Rule {
    fn wildcard_name(&self, location: &[String]) -> Option<&str> {
        let index = self.parts.iter().position(|part| part == "*")?;
        location.get(index).map(String::as_str)
    }
}
```

`position` 找出 `*` 是樣式的第幾層，找不到時得到 `None`，結尾的 `?` 讓函式直接回傳 `None`。`location.get(index)` 取出實際路徑裡同一層的名稱，`map(String::as_str)` 在有值時把它從 `&String` 轉成 `&str`。所以回傳的文字來自 `location`，`self` 只用來決定位置。編譯的結果是：

```text
error: lifetime may not live long enough
 --> src/main.rs:8:9
  |
6 |     fn wildcard_name(&self, location: &[String]) -> Option<&str> {
  |                      -                - let's call the lifetime of this reference `'1`
  |                      |
  |                      let's call the lifetime of this reference `'2`
7 |         let index = self.parts.iter().position(|part| part == "*")?;
8 |         location.get(index).map(String::as_str)
  |         ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^ method was supposed to return data with lifetime `'2` but it is returning data with lifetime `'1`
```

訊息把沒有名稱的生命週期暫時叫作 `'1` 與 `'2`。依省略的規則，回傳值借用自 `&self`，也就是 `'2`；實際回傳的來自 `location`，也就是 `'1`。這個錯誤代表回傳的內容來自 `self` 以外的參數。`'a` 標在那個參數與回傳值上，宣告就與內容一致：

```rust
struct Rule {
    parts: Vec<String>,
}

impl Rule {
    fn wildcard_name<'a>(&self, location: &'a [String]) -> Option<&'a str> {
        let index = self.parts.iter().position(|part| part == "*")?;
        location.get(index).map(String::as_str)
    }
}

fn split(path: &str) -> Vec<String> {
    path.split('/').map(String::from).collect()
}

fn main() {
    let location = split("Library/Caches/Xcode");
    let name = {
        let rule = Rule {
            parts: split("Library/Caches/*"),
        };
        rule.wildcard_name(&location)
    };
    println!("{name:?}");
}
```

輸出是 `Some("Xcode")`。`&[String]` 是一串 `String` 的借用，`Vec<String>` 加上 `&` 就能傳入。`split` 函式把每一段轉成 `String` 再收成清單。`rule` 在內層的區塊結束時釋放，`name` 仍然可以使用，因為宣告寫明它只借用自 `location`。

## 標示的範圍對呼叫端的影響

`&self` 也標上 `'a` 時，`wildcard_name` 同樣能編譯，但上面的 `main` 不行：

```rust
fn wildcard_name<'a>(&'a self, location: &'a [String]) -> Option<&'a str> {
```

```text
error[E0597]: `rule` does not live long enough
```

宣告說結果可能借用自 `rule`，所以使用 `name` 的期間 `rule` 也要留著，即使實際上不需要。標示得太寬時，錯誤出現在呼叫端，而原因在函式的宣告，寫呼叫端的人從那一行看不出來。所以只標示回傳值真的可能借用的參數；`longer` 的兩個參數都可能被回傳，兩個都要標示。

編譯器的提示不一定是最合適的標法。`E0106` 的提示會在每個候選的參考加上同一個名稱：`fn find(names: &[String], key: &str) -> Option<&str>` 只回傳 `names` 裡的文字，提示仍然把 `key` 也標上 `'a`，照著改能編譯，但 `key` 也受到限制。`method was supposed to return data` 這種訊息的提示則只標實際回傳的參數，可以照著改。訊息是 `assignment requires that` 時，原因是把參數存進欄位，參數要標示成與欄位相同的生命週期。

## struct 的欄位存放參考

`struct` 的欄位是參考時，型別的宣告一定要寫出生命週期，沒有省略的規則。以下把每一行拆成名稱與大小，名稱直接指向原本的文字：

```rust
struct Entry<'a> {
    name: &'a str,
    size: u64,
}

fn parse(line: &str) -> Option<Entry<'_>> {
    let (name, size) = line.split_once('=')?;
    Some(Entry {
        name,
        size: size.parse().ok()?,
    })
}

fn main() {
    let text = String::from("Xcode=300\nSafari=120");
    let entries: Vec<Entry> = text.lines().filter_map(parse).collect();
    for entry in &entries {
        println!("{} {}", entry.name, entry.size);
    }
}
```

```text
Xcode 300
Safari 120
```

`split_once('=')` 在第一個等號把文字分成前後兩段；`size.parse()` 把文字轉成數字，`ok()` 把轉換失敗變成 `None`，`?` 遇到 `None` 就提早回傳。`lines` 逐行取出文字，`filter_map` 對每一行呼叫 `parse`，略過得到 `None` 的行。

`Entry<'a>` 表示這個值借用了別處的內容，原本的內容要比它留得更久。`Entry<'_>` 的底線表示由省略的規則決定，這裡是借用自 `line`；寫出 `<'_>` 是提醒讀的人這個型別含有參考。參數寫成 `entry: &Entry` 時有兩個生命週期，一個是參考本身，一個是裡面的 `name`，所以回傳 `&str` 要自己標示：`fn name<'a>(entry: &Entry<'a>) -> &'a str`。方法寫在 `impl<'a> Entry<'a> { ... }` 裡，回傳 `name` 的方法寫成 `fn name(&self) -> &'a str`。寫成 `-> &str` 也能編譯，但依省略的規則借用自 `self`，`Entry` 釋放之後就不能再使用取出的名稱。

這種寫法不必複製名稱，代價是 `text` 釋放之後就不能再使用 `Entry`。把讀取檔案與拆解放在同一個函式、再回傳 `Vec<Entry>` 時，錯誤是 ``cannot return value referencing local variable `text` ``，因為 `text` 在函式結束時釋放。這時不論怎麼標示都無法通過，要把 `name` 改成 `String`，或由呼叫端保存 `text`。

## 'static：整支程式執行期間都有效

`'static` 是固定的名稱，表示內容在整支程式執行期間都有效。寫在程式裡的文字型別就是 `&'static str`，函式只回傳這類文字時可以這樣宣告，不需要任何參考參數。

編譯器找不到回傳值可以借用的參數時，提示裡會出現 `'static`，例如 `fn title(available: u64) -> &str`。回傳的是函式裡用 `format!` 產生的內容時，加上 `'static` 仍然無法編譯，因為內容在函式結束時釋放；要改成回傳 `String`。`'static` 用在執行緒的條件時意思稍有不同，說明在 [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/)。

## 標示生命週期或改用擁有內容的型別

編譯器要求標示時，依回傳值與欄位的使用方式決定：

- **回傳參數裡已經有的一段內容**：標示借用自哪個參數。不必複製，呼叫端需要長期保存時再自己轉成 `String`。
- **回傳函式裡新產生的內容**：回傳 `String`、`Vec` 這類擁有內容的型別，標示無法解決。
- **型別只在一次處理中使用**，例如拆解文字、逐行檢查：欄位可以存放參考。
- **型別要留得比原本的內容久**，例如從讀取檔案的函式回傳、存進長期使用的 `struct`，或交給 `thread::spawn` 的執行緒：欄位用擁有內容的型別。只是在同一個函式裡收成 `Vec`，而原本的文字還在時，仍然可以存放參考。存放參考時，存放它的型別與部分函式都要跟著標示，原本的內容也要一直留著。

不確定時先用擁有內容的型別，程式能運作之後，量測到複製占用明顯的時間，再改成借用。
