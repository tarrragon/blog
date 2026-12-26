---
title: "比較、排序與固定格式的文字：derive(Ord) 的欄位順序、max_by_key 與 parse 接受的內容"
date: 2026-12-27
description: "說明 derive 產生的比較依什麼順序進行、數字轉成文字之後排序為什麼會不同、小數為什麼不能直接排序、max_by_key 遇到相同的鍵取哪一個，以及 parse 會接受哪些不符合固定格式的文字、怎麼先檢查再轉換"
weight: 5
tags: ["rust", "ordering", "parsing", "derive", "dart"]
---

程式要找出最新的一筆、把清單排好，或從文字讀回數字時，結果由比較與轉換的規則決定。本篇說明 `derive` 產生的比較依欄位的宣告順序進行、轉成文字之後怎麼保持同樣的順序、含有小數的型別為什麼不能直接排序、`max_by_key` 與 `min_by_key` 遇到相同的鍵時取哪一個、`parse` 接受哪些內容，以及讀取固定格式的文字時怎麼先檢查再轉換。最後整理選擇比較方式的依據，對照的對象是 Dart 的 `Comparable` 與 `int.parse`。

`derive` 的基本用法在 [struct 與 impl：欄位、方法與自動產生的行為](/programming/rust/basic/02-types/struct-impl/)，迭代器的用法在 [集合與走訪：Vec、VecDeque、HashMap 與迭代器](/programming/rust/basic/02-types/collections-iteration/)。含有 `fn main` 的範例可以整段貼進 `src/main.rs`；其餘的片段接在第一個範例的 `Stamp` 與 `stamps` 之後使用。輸出取自 rustc 1.101.0 與 Dart 3.11.1。

## derive 產生的比較順序

替型別加上 `PartialEq, Eq, PartialOrd, Ord` 之後，就能用 `<` 比較，也能用 `sort` 排序、用 `max` 找出最大的一筆。四個要一起寫，因為 `Ord` 以其他三個為前提。比較依欄位宣告的順序進行：先比第一個欄位，相同才比下一個。以下的 `Stamp` 標示一筆變更的先後：先看毫秒；同一毫秒產生好幾筆時看計數；兩台裝置的前兩項都相同時，用裝置的名稱分出固定的先後：

```rust
#[derive(Debug, Clone, PartialEq, Eq, PartialOrd, Ord)]
struct Stamp {
    millis: u64,
    counter: u16,
    device: String,
}

fn stamp(millis: u64, counter: u16, device: &str) -> Stamp {
    Stamp {
        millis,
        counter,
        device: device.to_string(),
    }
}

fn main() {
    let mut stamps = vec![
        stamp(1000, 10, "phone"),
        stamp(1000, 2, "tablet"),
        stamp(900, 50, "tablet"),
    ];
    stamps.sort();
    for stamp in &stamps {
        println!("{} {} {}", stamp.millis, stamp.counter, stamp.device);
    }
}
```

```text
900 50 tablet
1000 2 tablet
1000 10 phone
```

把 `device` 移到第一個欄位時，程式照樣編譯，結果變成先依裝置排序，較早的變更可能排在後面。編譯器不知道哪一種順序才對，所以欄位的順序有意義的型別，要用註解寫明，並用測試固定下來，否則之後整理欄位的人會在不知情的情況下改變排序。`enum` 依各種情形宣告的順序比較（用 `= 數值` 指定數字時改依數字），先宣告的較小，所以 `Option` 的 `None` 小於任何 `Some`，依期限排序時，沒有期限的會排在最前面。

這種由時間、計數與裝置組成的標記，常見的用途是替多台裝置的變更排出一致的先後，計數怎麼增加由混合邏輯時鐘（[Hybrid Logical Clock](/backend/knowledge-cards/hybrid-logical-clock/)）這類規則決定。

Dart 的類別沒有自動產生的比較，要自己實作 `Comparable` 的 `compareTo`，逐欄寫出順序。順序因此直接寫在程式裡，代價是新增欄位時可能忘記加進去。

## 轉成文字之後保持同樣的順序

文字的比較是從第一個字元開始逐一比較，與數字的大小無關。`"1000-2-tablet"` 與 `"1000-10-phone"` 比較時，比到 `2` 與 `1` 就有結果，所以計數 2 的那一筆排在計數 10 的後面，與 `Stamp` 的順序相反。把標記存進資料庫的文字欄位、再用 `ORDER BY` 排序時，就會遇到這種情形。

補上前導的 0，讓每個數字的位數固定，兩種順序才會相同：

```rust
fn text(stamp: &Stamp) -> String {
    format!("{:013}-{:05}-{}", stamp.millis, stamp.counter, stamp.device)
}
```

`{:013}` 表示至少 13 位，不足時在前面補 0。它不是上限：數字超過 13 位時會全部印出，順序又會不同。所以位數要能放進最大的值，`u16` 最大是 65535，計數取 5 位；從 1970 年起算的毫秒，13 位可以用到 2286 年。這個方法只適用於不是負數的整數：`-0005` 會排在 `-0010` 前面，與數字的大小相反。

兩種順序相同的條件還包括最後一段：Rust 的 `String` 比較位元組，資料庫也要這樣比，裝置名稱的先後才一致。SQLite 的文字欄位預設就是如此；MySQL 8 預設不分大小寫，PostgreSQL 依建立資料庫時的語言設定，兩者都要另外指定依位元組比較的排序規則。Dart 的字串比較 UTF-16 的單位，名稱含有表情符號時，先後可能與 Rust 不同；兩邊都要比較時，名稱改用英文與數字組成的識別碼。

## 含有小數的型別的排序方式

`f64` 沒有實作 `Ord`，因為它有一個特別的值 NaN（不是數字，例如 0.0 除以 0.0 的結果），NaN 與任何值比較大小或相等都不成立，排不出先後。型別裡有 `f64` 的欄位時，`derive` 加上 `Eq` 與 `Ord` 會得到兩個錯誤，其中一個是：

```text
error[E0277]: the trait bound `f64: Ord` is not satisfied
```

排序小數的清單時，用 `total_cmp` 指定比較的方法，它替每一個值規定了位置，NaN 也包括在內：

```rust
fn main() {
    let mut ratios = vec![0.4, f64::NAN, 0.1];
    ratios.sort_by(f64::total_cmp);
    println!("{ratios:?}");
}
```

輸出是 `[0.1, 0.4, NaN]`。`sort_by` 接受比較兩個元素的函式，`f64::total_cmp` 是 `f64` 的方法，直接當成函式傳入。

排序的是有小數欄位的型別時，在閉包裡比較那個欄位，寫成 `rows.sort_by(|a, b| a.ratio.total_cmp(&b.ratio))`，`a` 與 `b` 是要比較的兩個元素。找出最大的一筆用 `rows.iter().max_by(...)`，閉包相同；`max_by_key` 的鍵要能排出先後，不能直接用 `f64`。清單可能有 NaN 時要先排除，因為 `total_cmp` 把 `f64::NAN` 排在最大，找到的會是那一筆：在 `max_by` 之前加上 `.filter(|row| !row.ratio.is_nan())`。金額與容量這類需要精確比較的數值，改用整數與較小的單位儲存，就不必處理 NaN。

## max_by_key 遇到相同的鍵

`max_by_key` 依指定的鍵找出最大的元素。最大的鍵不只一個時，它回傳最後一個；`min_by_key` 回傳第一個：

```rust
use std::cmp::Reverse;

fn main() {
    let records = [(1, "先"), (1, "後")];
    println!("{:?}", records.iter().max_by_key(|record| record.0));
    println!("{:?}", records.iter().min_by_key(|record| record.0));
    println!("{:?}", records.iter().max_by_key(|record| Reverse(record.0)));
}
```

```text
Some((1, "後"))
Some((1, "先"))
Some((1, "後"))
```

`Reverse` 把比較的結果反過來，所以第三行找的是最小的鍵，同時保留 `max_by_key` 取最後一個的行為。需要「最早開始的一筆，相同時取後面那一筆」時，就用這個寫法。

依賴「最後一個」的前提是清單本身的順序固定。清單來自網路或 `HashMap` 時，同樣的資料每次可能以不同的順序出現，相同的鍵就會選到不同的元素。這時把能分出先後的欄位也放進鍵，例如 `stamps.iter().max_by_key(|stamp| (stamp.millis, &stamp.device))`，元組（tuple，用小括號把幾個值放在一起）同樣依序比較，結果就與清單的順序無關。收到順序不固定時的完整案例在 [合併多台裝置的變更：與接收順序無關的規則和找出測試盲點的方法](/programming/rust/advanced/order-independent-merge/)。

用同樣的鍵排序整份清單時，不能直接改用 `sort_by_key`：它的鍵不能借用元素，而 `&stamp.device` 是借用，編譯器會回報 `lifetime may not live long enough`。改用 `sort_by`，在閉包裡比較兩個元素的鍵：

```rust
stamps.sort_by(|a, b| (a.millis, &a.device).cmp(&(b.millis, &b.device)));
```

`cmp` 是 `Ord` 提供的方法，回傳小於、等於或大於，`sort_by` 依它決定先後。鍵只有數字這類實作了 `Copy` 的值時，`sort_by_key` 可以直接使用。鍵相同的元素，`sort`、`sort_by` 與 `sort_by_key` 都保留它們原本的先後，名稱有 `unstable` 的那幾個方法不保證。

## parse 接受的內容

`parse` 把文字轉成數字，它接受的範圍比「只有數字」寬一些。呼叫時寫明要轉成的型別，例如 `"003".parse::<u16>()`，結果是 `Result`。以下是轉成 `u16` 與 `i16` 的實測結果，`InvalidDigit` 等是 `Err` 裡的錯誤種類：

| 文字      | `u16`          | `i16`          |
| --------- | -------------- | -------------- |
| `"003"`   | `Ok(3)`        | `Ok(3)`        |
| `"+003"`  | `Ok(3)`        | `Ok(3)`        |
| `"-0"`    | `InvalidDigit` | `Ok(0)`        |
| `" 3"`    | `InvalidDigit` | `InvalidDigit` |
| `"0x3"`   | `InvalidDigit` | `InvalidDigit` |
| `"１"`    | `InvalidDigit` | `InvalidDigit` |
| `""`      | `Empty`        | `Empty`        |
| `"65536"` | `PosOverflow`  | `PosOverflow`  |

前後的空白不會略過，所以讀取檔案或輸入時要先呼叫 `trim`。開頭的正號與多餘的 0 則會接受。使用者輸入數字時，接受這些寫法不影響結果，因為轉出來的數字相同；讀取固定格式的文字時，它會讓不合規定的內容通過。`f64` 更寬鬆，`"inf"`、`"NaN"` 與 `"1e3"` 都會成功。

Dart 的 `int.parse` 接受得更多：`" 3"` 與 `"0x3"` 都得到 3。從 Dart 移植讀取的程式時，原本能讀的輸入可能在 Rust 得到錯誤。

## 先檢查格式再轉換

固定位數的格式要先確認位數與每個字元，再交給 `parse`。以下的 `read` 讀回 `text` 產生的文字，不符合時回傳 `None`。`splitn(3, '-')` 最多切成三段，所以裝置名稱裡的減號留在最後一段；`next` 取出下一段，沒有時是 `None`。`?` 寫在 `Option` 後面時，有值就取出來繼續，是 `None` 就讓函式立刻回傳 `None`，所以任何一段不符合時，`read` 的結果都是 `None`。`ok` 把 `Result` 轉成 `Option`，不保留錯誤的原因：

```rust
#[derive(Debug, Clone, PartialEq, Eq, PartialOrd, Ord)]
struct Stamp {
    millis: u64,
    counter: u16,
    device: String,
}

/// 剛好 width 個 ASCII 數字時，轉成整數。
fn digits(text: &str, width: usize) -> Option<u64> {
    if text.len() != width || !text.bytes().all(|byte| byte.is_ascii_digit()) {
        return None;
    }
    text.parse().ok()
}

fn read(text: &str) -> Option<Stamp> {
    let mut parts = text.splitn(3, '-');
    let millis = digits(parts.next()?, 13)?;
    let counter = digits(parts.next()?, 5)?;
    let counter = u16::try_from(counter).ok()?;
    let device = parts.next().filter(|name| !name.is_empty())?.to_string();
    Some(Stamp {
        millis,
        counter,
        device,
    })
}

fn main() {
    for text in [
        "0000000001000-00002-my-tablet",
        "0000000001000-+0002-my-tablet",
        "0000000001000-2-my-tablet",
        "0000000001000-99999-my-tablet",
        "0000000001000-00002-",
    ] {
        println!("{:?}", read(text));
    }
}
```

```text
Some(Stamp { millis: 1000, counter: 2, device: "my-tablet" })
None
None
None
None
```

`Option` 的 `filter` 在條件不成立時把 `Some` 變成 `None`，這裡用來排除空的裝置名稱。`?` 的完整用法在 [Option 與 let else：取值、預設值與提早離開](/programming/rust/basic/04-absence-and-failure/option-let-else/)。

`99999` 通過了位數檢查，由 `u16::try_from` 擋下，因為它超過 `u16` 的上限。檢查字元用 `is_ascii_digit`，不用 `char` 的 `is_numeric`：後者對全形的 `１` 也成立，而 `parse` 不接受它。

拒絕 `+0002` 的理由在於文字的比較。`+` 排在所有數字的前面，它與 `00002` 讀出來是同一個數字，文字卻不同，兩筆資料會被當成不同的標記，排序也不同。讀進來之後只使用轉換好的數字、不再比較原本的文字時，直接用 `parse` 就可以。

另一種檢查方法是把讀到的值再轉回文字，與原本的內容比對。`text(&stamp) == input` 成立時，表示輸入與程式自己產生的寫法相同，這項比對不必逐項列出規則。它的範圍也只到這裡：`{:013}` 不限制最多幾位，所以超過 13 位的數字與空的裝置名稱仍然會通過，要另外檢查。代價是多配置一次記憶體，而且出錯時看不出是哪一段不符合。

套件提供的讀取函式也可能接受好幾種寫法，這時同樣可以把結果轉回文字比對。UUID 是 128 位元的識別碼，常寫成 `0190f3a2-7b1c-7d3e-8f45-6a7b8c9d0e1f` 這種形式；`uuid` 1.30 的 `Uuid::try_parse` 還接受大寫、沒有連字號與加上大括號的寫法。之後以文字比較，或把文字存成資料庫的鍵時，同一個識別碼就會被當成好幾個。執行 `cargo add uuid@1.30` 加入套件之後，以下的 `device_id` 只接受第 7 版的一種寫法，不依賴前面的 `Stamp`：

```rust
use uuid::{Uuid, Variant};

fn device_id(text: &str) -> Option<Uuid> {
    let id = Uuid::try_parse(text).ok()?;
    let is_v7 = id.get_version_num() == 7 && id.get_variant() == Variant::RFC4122;
    (is_v7 && id.to_string() == text).then_some(id)
}
```

`to_string` 一律產生小寫、有連字號的寫法，所以只有這種寫法會通過。版本表示產生的方法，第 7 版以時間開頭，依文字排序就大致依產生的先後，需要這種順序時才要限定版本。variant 表示這 128 位元採用哪一種排列，`Variant::RFC4122` 是 RFC 規定的那一種。`get_version_num` 只讀取版本的位元，不檢查 variant：把前面例子第四段開頭的 `8` 換成 `0`，得到的 `0190f3a2-7b1c-7d3e-0f45-6a7b8c9d0e1f` 版本也是 7，卻不是 RFC 規定的排列。所以限定版本時兩者都要檢查。直接保存與比較 `Uuid` 這個型別、不比較文字時，就不必限制寫法。

## 選擇比較方式的依據

- **型別只有一種合理的順序，例如時間與版本**：用 `derive`，並用測試固定欄位的順序。
- **同一個型別在不同位置要用不同的順序**：不替型別規定順序，在呼叫的位置用 `sort_by_key`、`sort_by` 或 `max_by_key` 指定鍵。
- **順序由好幾個欄位決定，有些由大到小**：把鍵寫成元組，要反過來的欄位包上 `Reverse`，例如 `(Reverse(score), name)`。鍵裡有文字欄位時，排序清單用 `sort_by`。
- **依小數比較**：用 `sort_by` 或 `max_by` 搭配 `total_cmp`，可能有 NaN 時先排除。相同時再比其他欄位，用 `then_with` 接上，例如 `b.ratio.total_cmp(&a.ratio).then_with(|| a.name.cmp(&b.name))`，`a` 與 `b` 對調就是由大到小。需要精確比較的數值改存整數。
- **在程式外面排序，例如資料庫的文字欄位與檔名**：數字補到固定的位數，並確認資料庫或檔案系統的排序規則；能存成數字欄位時，分開儲存就不必處理位數。
- **相同的鍵可能出現，而清單的順序不固定**：在鍵裡加入能分出先後的欄位，直到不會再有相同的鍵。
