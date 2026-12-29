---
title: "String 與 &str：擁有的文字、借用的文字與位元組位置"
date: 2026-12-26
description: "說明 String 與 &str 差在誰擁有內容、參數與欄位各該用哪一種、借用一個沒有存進變數的 String、到下一行才使用時為什麼會編譯失敗、文字的長度與切割以位元組計算、中文切在字元中間會 panic 的情形，以及 include_str! 讀入的檔案換行是 CRLF 時比對失敗的原因與改法"
weight: 4
tags: ["rust", "ownership", "string", "dart"]
---

Rust 有兩種常用的文字型別：`String` 擁有內容，`&str` 借用別處的內容。Dart 只有一種 `String`，所以第一次寫 Rust 時常遇到「需要 `String` 卻給了 `&str`」的錯誤。本篇說明兩者的差別與互相轉換、暫時產生的 `String` 借用之後為什麼不能留到下一行、怎麼組合文字、長度、取出一段與逐字處理時的單位、用 `include_str!` 讀入的檔案在 Windows 上換行不同的處理，以及參數、回傳值與欄位各該用哪一種。

借用的規則在 [借用：& 與 &mut 的用法、同時存在的限制與有效期間](/programming/rust/basic/03-ownership/borrowing/)。輸出取自 rustc 1.101.0，Dart 的行為用 3.11.1 執行過。

## String 與 &str 的內容由誰擁有

`String` 的內容放在另外配置的記憶體裡，變數負責釋放它，可以在結尾加上文字。`&str` 是一種參考，記錄一段文字從哪裡開始、有多長，內容由別人擁有：

```rust
fn shorten(path: &str) -> &str {
    path.strip_prefix("/Users/").unwrap_or(path)
}

fn main() {
    let path = String::from("/Users/amy/下載");
    let short = shorten(&path);
    println!("{short}");
    println!("{}", shorten("/tmp"));
}
```

```text
amy/下載
/tmp
```

`strip_prefix` 去掉開頭的文字，開頭不符時回傳 `None`，`unwrap_or` 改用原本的 `path`。`short` 指向 `path` 內容的後半段，沒有複製任何文字。

寫在程式裡的 `"/tmp"` 型別也是 `&str`，它的內容存在執行檔裡，整支程式執行期間都有效。`shorten` 因此可以接受兩種來源：固定的文字直接傳入，`String` 加上 `&` 傳入。`&path` 的型別是 `&String`，編譯器會自動轉成 `&str`。

## 需要 String 卻得到 &str

`struct` 的欄位宣告成 `String` 時，不能直接填入固定的文字：

```rust
struct Rule {
    name: String,
}

fn main() {
    let rule = Rule { name: "快取" };
    println!("{}", rule.name);
}
```

```text
error[E0308]: mismatched types
 --> src/main.rs:6:29
  |
6 |     let rule = Rule { name: "快取" };
  |                             ^^^^^^ expected `String`, found `&str`
  |
help: try using a conversion method
  |
6 |     let rule = Rule { name: "快取".to_string() };
  |                                   ++++++++++++
```

`String` 要擁有自己的一份內容，所以轉換時會複製文字，編譯器不會自動做這件事。`"快取".to_string()`、`String::from("快取")` 與 `"快取".to_owned()` 的結果相同，選一種在專案裡保持一致即可。

反方向從 `String` 得到 `&str` 不必複製，寫 `&name` 或 `name.as_str()`。

## 借用暫時產生的 String

函式回傳的 `String` 沒有存進變數時，會在那個敘述結束時釋放。對它呼叫 `as_str()` 這類方法取得 `&str`、再留到下一行使用時，編譯器會擋下：

```rust
fn system_path(path: &str) -> String {
    format!("/Volumes/Data{path}")
}

fn main() {
    let mounted = system_path("/a/new").as_str();
    println!("{mounted}");
}
```

```text
error[E0716]: temporary value dropped while borrowed
 --> src/main.rs:6:19
  |
6 |     let mounted = system_path("/a/new").as_str();
  |                   ^^^^^^^^^^^^^^^^^^^^^         - temporary value is freed at the end of this statement
  |                   |
  |                   creates a temporary value which is freed while still in use
7 |     println!("{mounted}");
  |                ------- borrow later used here
  |
help: consider using a `let` binding to create a longer lived value
```

`mounted` 只記錄位置，內容屬於 `system_path` 產生的 `String`。把 `String` 先存進變數，內容就會留到變數離開作用範圍：

```rust
let mounted = system_path("/a/new");
println!("{}", mounted.as_str());
```

在同一個敘述裡用完時沒有這個限制，`println!("{}", system_path("/a/new").as_str());` 可以編譯，因為釋放發生在整個敘述結束之後。直接寫 `let mounted = &system_path("/a/new");` 是例外，編譯器會把 `String` 留到 `mounted` 離開作用範圍。這個例外也適用於 `&` 直接寫在 `struct` 的欄位或 `Some(...)` 裡的情形；把 `&system_path(...)` 當成引數交給一般的函式、再保存那個函式的結果時，`String` 仍然在敘述結束時釋放。

一支磁碟監控程式的測試就遇到這個錯誤。測試原本寫 `Path::new("/a/new/mounted")`，`Path` 是檔案路徑的型別，與 `str` 一樣要經由參考使用；為了支援 Windows，改成 `Path::new(&system_path("/a/new/mounted"))`，下一行使用時就無法編譯。原本的固定文字一直有效，換成函式產生的 `String` 之後，才有釋放的時機要考慮。

Dart 的物件只要程式還能經由變數取得，就不會被回收，所以沒有這種錯誤。

## 組合文字

`String` 用 `push_str` 在結尾加上文字，用 `push` 加上一個字元，變數要宣告成 `mut`。把好幾段組成一個新的 `String` 時用 `format!`，寫法與 `println!` 相同：

```rust
fn main() {
    let mut title = String::from("可用 ");
    title.push_str("4.8 GB");
    let line = format!("{title}（{}）", "下載");
    println!("{line}");

    let names = ["Xcode", "Safari"];
    println!("{}", names.join("、"));
}
```

```text
可用 4.8 GB（下載）
Xcode、Safari
```

`&str` 沒有 `push_str`，因為它不擁有內容。需要修改時先轉成 `String`，或用 `replace`、`trim` 這類方法得到新的結果：`replace` 回傳新的 `String`，`trim` 只是縮小範圍，回傳仍然指向原本內容的 `&str`。

## 長度與位置的單位：位元組

Rust 的文字以 UTF-8 編碼儲存，一個英文字母占 1 個位元組，一個中文字多半占 3 個。`len` 回傳位元組數，不是字數：

```rust
fn main() {
    let name = "amy/下載";
    println!("{} 個位元組", name.len());
    println!("{} 個字元", name.chars().count());
    println!("{:?}", name.get(0..4));
    println!("{:?}", name.get(0..5));
    println!("{:?}", name.char_indices().nth(4));
}
```

```text
10 個位元組
6 個字元
Some("amy/")
None
Some((4, '下'))
```

`0..4` 是從位元組 0 到 4 之前的範圍。`get(0..5)` 的結尾落在「下」的三個位元組中間，得到 `None`。`char_indices` 逐一取出字元與它開始的位元組位置，`nth(4)` 是從 0 起算的第 4 個。

用方括號取一段時，開頭或結尾落在字元中間會讓程式 panic：

```rust
fn main() {
    let name = "下載";
    println!("{}", &name[0..1]);
}
```

```text
thread 'main' panicked at src/main.rs:3:25:
end byte index 1 is not a char boundary; it is inside '下' (bytes 0..3 of string)
```

這個錯誤只在執行時出現，用英文測試時不會發現。範圍來自計算或使用者的輸入時，用 `get` 處理 `None`。位置直接來自同一段文字的 `find` 或 `char_indices` 時，一定在字元的交界，可以用方括號；自己再加減之後就不保證。只是要依某個符號切開時，用 `split_once` 直接得到切好的兩段，不必處理位置。

取前幾個字顯示時，用 `name.chars().take(10).collect::<String>()`。`char` 是 Unicode 裡的一個編號（code point），部分表情符號由好幾個 `char` 組成，切開之後會顯示成別的樣子；要照使用者看到的一個字計算時，使用 `unicode-segmentation` 這類套件。

`name[0]` 這種用一個數字取出字元的寫法不能編譯，錯誤是 ``the type `str` cannot be indexed by `{integer}` ``，因為一個數字說不清楚要的是位元組還是字元。Dart 的 `'下載'.length` 是 2，它以 UTF-16 的單位計算，`'amy'[0]` 可以取出 `a`；表情符號在 Dart 也可能算成 2 以上，所以兩種語言都不能把長度當成看到的字數。

## 用 include_str! 讀入的文字與換行

`include_str!` 在編譯時把一個檔案的內容放進程式，型別是 `&'static str`，也就是整支程式執行期間都有效的 `&str`。檔案的位元組照原樣保留，包括換行。換行有兩種寫法：macOS 與 Linux 用一個位元組的 `\n`（LF），Windows 的文字檔常用兩個位元組的 `\r\n`（CRLF），在編輯器裡看起來相同。

一支磁碟監控程式的測試用它讀入說明文件，找出某個標題底下的內容，在 macOS 通過，在 Windows 失敗。以下是簡化的寫法，`doc.md` 與程式放在同一個資料夾：

```rust
const DOC: &str = include_str!("doc.md");

fn main() {
    let (_, section) = DOC.split_once("### 識別碼\n").unwrap();
    println!("{section}");
}
```

`doc.md` 的換行是 `\r\n` 時，編譯成功，執行時才 panic：

```text
thread 'main' panicked at src/main.rs:4:55:
called `Option::unwrap()` on a `None` value
```

標題後面接的是 `\r\n`，與要找的 `"### 識別碼\n"` 不同，`split_once` 因此回傳 `None`。兩台電腦取出的是同一個 commit，內容卻不同，原因是 Windows 那一台的 git 設定了 `core.autocrlf=true`，取出文字檔時會把 `\n` 換成 `\r\n`。直接寫在程式裡的多行文字不受影響：`.rs` 檔的換行是 `\r\n` 時，編譯器會把它當成 `\n`。

用 `lines` 逐行取出再比對，兩種換行就得到相同的結果：

```rust
fn names(doc: &str) -> Vec<&str> {
    doc.lines()
        .skip_while(|line| *line != "### 識別碼")
        .skip(1)
        .take_while(|line| !line.starts_with('#'))
        .filter(|line| !line.is_empty())
        .collect()
}
```

這個函式略過標題與它之前的每一行，取到下一個標題為止，再去掉空行。標題底下是「甲」與「乙」兩行時，兩種換行都得到 `["甲", "乙"]`。

另外兩種做法各有限制：

- **比對時不寫換行**：`split_once("### 識別碼")` 兩種換行都找得到，修改最少，磁碟監控程式用的是這一種。文件裡另有「識別碼的格式」這種開頭相同的標題、又排在前面時，會找到錯的位置。
- **用 `.gitattributes` 規定換行**：加上 `*.md text eol=lf`，之後取出的檔案都是 `\n`。工作目錄裡已經取出的檔案不會跟著改變，要刪除再取出，或重新 clone；檔案有還沒提交的修改時，刪除會失去那些修改。

`lines` 去掉的是 `\n` 與緊接在它前面的 `\r`。先用 `split_once("\n#")` 切出一段、再對那一段呼叫 `lines` 時，那一段的結尾已經沒有 `\n`，留下的 `\r` 不會去掉；「乙」與下一個標題之間沒有空行時，最後一行就是 `"乙\r"`。先逐行取出再比對，就沒有這種情形。

Dart 在執行時用 `File.readAsStringSync` 讀取檔案，同樣照原樣保留換行；`readAsLinesSync` 逐行讀取，兩種換行都接受。

## 參數、回傳值與欄位的選擇依據

選擇的依據是這個位置需不需要擁有內容：

- **參數，只讀取**：用 `&str`。固定的文字與 `String` 都能傳入，不必複製。
- **參數，要存起來**：用 `String`，由呼叫端決定交出已有的 `String` 還是複製一份。寫成 `&str` 再於函式內複製也能運作，但呼叫端已經有不再使用的 `String` 時，會多一次複製。
- **回傳值，是參數裡的一段**：用 `&str`，例如 `shorten`。一般函式有好幾個參考參數時，要寫明回傳值借用自哪一個，寫法在 [生命週期：回傳的參考借用自哪個參數](/programming/rust/basic/03-ownership/lifetimes/)。
- **回傳值，只會是寫在程式裡的固定文字**：用 `&'static str`，例如依條件回傳 `"不足"` 或 `"足夠"`。
- **回傳值，是函式裡新產生的內容**：用 `String`。只有一部分情形會產生新內容時，也回傳 `String`，沒有改變的那一種用 `to_string()` 複製。內容屬於函式裡的變數，函式結束就釋放，借用它的 `&str` 不能回傳，錯誤是 `E0515`，訊息是 `cannot return reference to local variable` 或 `cannot return value referencing local variable`。函式沒有任何參考參數時，先出現的是 `E0106`；內容是新產生的，所以提示裡的 `'static` 不能解決，同樣改成回傳 `String`。
- **`struct` 的欄位**：先用 `String`。欄位用 `&str` 時，型別的宣告要標示生命週期（lifetime，參考有效的期間），用到它的 `impl`、欄位與部分函式也要跟著標示，而且原本的文字要一直留著；欄位用 `&str` 只在一次處理中短暫使用、又不想複製時才值得。欄位只會放固定的文字時，用 `&'static str`，宣告與 `impl` 不必另外標示。

檔案路徑有相同的一組型別：`PathBuf` 擁有路徑，`&Path` 借用路徑，選擇的依據也相同，但文字不會自動轉成 `&Path`，要寫 `Path::new(...)`。
