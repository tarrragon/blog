---
title: "unsafe：把呼叫 C 函式的部分包在安全的函式裡"
date: 2026-12-26
description: "說明 unsafe 允許哪些操作、為什麼它不會關閉其他檢查、怎麼把 C 函式包成一般的 Rust 函式並用型別保證它需要的條件、條件只寫在註解時會出什麼錯，以及什麼時候該把函式標成 unsafe fn"
weight: 2
tags: ["rust", "unsafe", "ffi", "dart"]
---

呼叫 C 寫的函式時，Rust 的編譯器看不到它的內容，無法確認記憶體的使用是否正確，所以要寫在 `unsafe` 區塊裡，由寫程式的人保證。本篇說明 `unsafe` 允許的操作、它不影響的檢查、把 C 函式包成安全函式的步驟、指標指向已經釋放的內容、安全的函式要負責什麼、`unsafe fn` 的用途，以及一支磁碟監控程式把只寫在註解的條件收進函式的案例。對照的對象是 Dart 的 `dart:ffi`。

輸出取自 rustc 1.101.0 與 macOS 15.3，範例可以在 macOS 與 Linux 執行。需要大量系統函式的程式通常使用 `libc` 套件，它已經宣告好常用的函式；本篇自己宣告，是為了看到完整的步驟。

## unsafe 允許的操作與不影響的檢查

`unsafe` 區塊裡可以多做幾種操作，最常用的是呼叫標示為 `unsafe` 的函式，以及讀寫原始指標（raw pointer，寫成 `*const T` 或 `*mut T`，只是一個位址，編譯器不檢查它指向的內容是否還在）。不寫 `unsafe` 就呼叫 C 函式時：

```rust
use std::ffi::{c_char, c_int};

unsafe extern "C" {
    fn access(path: *const c_char, mode: c_int) -> c_int;
}

fn main() {
    let result = access(c"/tmp".as_ptr(), 0);
    println!("{result}");
}
```

```text
error[E0133]: call to unsafe function `access` is unsafe and requires unsafe block
 --> src/main.rs:8:18
```

`unsafe extern "C"` 宣告別處用 C 的方式提供的函式，`access` 由作業系統提供，檢查路徑能不能用指定的方式存取，第二個引數 0 表示只檢查路徑是否存在。`c"/tmp"` 是以 0 結尾的文字，也就是 C 使用的格式。宣告的內容由寫程式的人對照文件填寫，編譯器無法確認是否正確，所以宣告本身也要標示 `unsafe`。

其他的檢查在 `unsafe` 區塊裡照常進行。同時建立兩個可變參考，在 `unsafe` 裡一樣得到 `E0499`。所以它不能用來略過借用的錯誤，作用是標出「這裡的操作要由人確認條件成立」。條件往往由區塊外面的程式建立，例如指標從哪裡取得、位置有沒有先檢查，所以審查時從 `unsafe` 那幾行開始，再往回看它用到的值。

## 把 C 函式包成安全的函式

直接在各處呼叫 `access` 時，每個呼叫的人都要記得文字以 0 結尾、失敗時去哪裡找原因。包成一個 Rust 函式之後，這些事只處理一次：

```rust
use std::ffi::{CString, c_char, c_int};
use std::io;

unsafe extern "C" {
    /// 檢查目前的使用者能不能用 mode 指定的方式存取路徑。
    fn access(path: *const c_char, mode: c_int) -> c_int;
}

/// access 的 mode：只檢查路徑是否存在。
const F_OK: c_int = 0;

fn check_exists(path: &str) -> io::Result<()> {
    let path = CString::new(path)?;
    // SAFETY: path 是以 0 結尾的文字，在呼叫期間一直有效；access 只讀取它。
    let result = unsafe { access(path.as_ptr(), F_OK) };
    if result == 0 {
        Ok(())
    } else {
        Err(io::Error::last_os_error())
    }
}

fn main() {
    println!("{:?}", check_exists("/tmp"));
    println!("{:?}", check_exists("/no/such/path"));
    println!("{:?}", check_exists("a\0b").map_err(|error| error.kind()));
}
```

```text
Ok(())
Err(Os { code: 2, kind: NotFound, message: "No such file or directory" })
Err(InvalidInput)
```

`check_exists` 對外是一般的函式，呼叫時不必寫 `unsafe`。呼叫 C 函式要處理的事都在它的內部完成：

- **文字以 0 結尾**：`CString::new` 加上結尾的 0，內容中間已經有 0 時回傳錯誤。C 函式讀到 0 就停止，沒有這項檢查時，`"a\0b"` 會被當成路徑 `a`。
- **指標在呼叫期間有效**：`path` 存在變數裡，到函式結束才釋放。
- **失敗的原因**：C 函式用回傳值表示失敗，原因存在 `errno`。`last_os_error` 讀取它並轉成 `io::Error`，要在呼叫之後立刻讀取，中間執行其他系統函式會蓋掉它。

`SAFETY` 註解寫出為什麼這裡符合條件，是 Rust 專案的慣例。審查的人對照 C 函式的文件，就能逐項確認。clippy 的 `undocumented_unsafe_blocks` 可以要求每個區塊都有這則註解。

`unsafe` 區塊包住的程式越少，越容易看出哪些操作需要確認，所以範例只包住呼叫的那一行。處理回傳值與轉換錯誤都是一般的程式，放在外面。

## 指標指向已經釋放的內容

指標不受生命週期的檢查。把建立文字與取得指標寫在同一行時，文字在那一行結束就釋放，以下是片段，`access` 與 `F_OK` 的宣告同前一節：

```rust
let pointer = CString::new("/tmp").unwrap().as_ptr();
let result = unsafe { access(pointer, F_OK) };
```

這個程式可以編譯，編譯器對這種常見的寫法給出警告：

```text
warning: this creates a dangling pointer because temporary `CString` is dropped at end of statement
```

`/tmp` 明明存在，實測卻得到 -1，因為 `access` 讀到的已經不是原本的文字。結果依當時記憶體的內容而定，換一個時間執行可能剛好正確，這種結果沒有任何保證的情形稱為未定義行為（undefined behavior）。同樣的寫法用 `&str` 會得到 `E0716`，說明在 [String 與 &str：擁有的文字、借用的文字與位元組位置](/programming/rust/basic/03-ownership/string-and-str/)；換成指標之後，編譯器只能對認得的寫法提出警告。

## 安全的函式要負責的條件

函式沒有標示 `unsafe`，就表示呼叫端傳入任何符合型別的值都不會破壞記憶體。以下的函式把條件只寫在註解：

```rust
/// 只能傳入清單範圍內的位置。
fn item(items: &[u32], index: usize) -> u32 {
    unsafe { *items.get_unchecked(index) }
}

fn main() {
    let items = [1, 2, 3];
    println!("{}", item(&items, 1));
    println!("{}", item(&items, 10));
}
```

`get_unchecked` 不檢查位置就讀取。這個程式能編譯，`item(&items, 10)` 看起來也只是一般的呼叫。開發版會中止並印出 `unsafe precondition(s) violated`，訊息也提醒，程式不能依賴開發版的這項檢查。發布版沒有它，結果就沒有任何保證：可能讀到清單之外的內容，也可能像這個範例的實測，印出 `2` 之後沒有任何訊息就異常結束。

要改的是 `item`，不是呼叫它的人。做法有兩種：

- **在函式裡滿足條件**：先檢查 `index < items.len()`，或直接用會檢查的 `items[index]`。函式維持一般的函式。
- **把條件交給呼叫端**：宣告成 `unsafe fn item(...)`，並在文件的 `# Safety` 段落寫出條件。呼叫時就要寫 `unsafe`，忘記寫會得到 `E0133`。

能在函式裡滿足時用第一種。第二種適合檢查的成本太高，或函式內部無法得知條件是否成立的情形。

## 案例：條件只寫在註解的型別轉換

一支磁碟監控程式讀取 macOS 的設定檔，系統回傳的是「某一種系統物件」，要先轉成字典才能查詢。套件提供兩種轉換：檢查過的 `downcast` 在種類不符時回傳錯誤；不檢查的 `cast_unchecked` 要寫在 `unsafe` 裡。`downcast` 能確認它是字典，但不能確認字典裡放的是什麼，指定內容的型別時仍然要用不檢查的轉換。

第一版把讀取與轉換分成兩個函式，轉換的函式註明「只能傳入讀取函式的結果」，本身沒有標示 `unsafe`。編譯與測試都通過，因為當時唯一的呼叫者傳入的值符合條件。之後如果有人傳入別處建立的字典，裡面放的不是系統物件，讀取時就會出錯，而編譯器不會提出任何訊息。

開發者重讀時把兩個函式合成一個，參數改為設定檔的內容。字典一定是剛讀取出來的，`unsafe` 需要的條件在同一個函式裡就成立，呼叫端傳入什麼都安全。這項修改沒有改變當時的行為，改變的是之後的程式不會再因為傳入別的字典而出錯。

## Dart 的 dart:ffi

Dart 用 `dart:ffi` 呼叫 C 函式時，同樣要自己宣告型別、配置與釋放記憶體，指標指向已釋放的內容也沒有檢查。差別在標示：Dart 只能從 `import 'dart:ffi'` 看出這個檔案用到 C 的介面，Rust 標出是哪幾行，搜尋 `unsafe` 就能找到要從哪裡開始檢查。

## 使用 unsafe 的依據

- **標準函式庫或套件已經有安全的版本**：直接使用。檢查路徑是否存在有 `std::fs::exists`，本篇的 `check_exists` 只是示範。
- **套件宣告了 C 函式而沒有包裝**，例如 `libc`：自己包一層，讓專案的其他部分只使用安全的函式。函式要填寫結構，或回傳指向既有內容的指標時，寫法在 [呼叫 C 函式時的結構與指標：repr(C)、對齊與借用的標示](/programming/rust/advanced/ffi-structs-and-pointers/)。
- **為了速度略過檢查**：先量測，確認檢查占用的時間明顯，再考慮。編譯器在很多情形會自己去掉多餘的檢查。
- **編譯器不接受目前的借用寫法**：`unsafe` 不能解決，要改變程式的結構。

由好幾個套件組成的專案，可以在最外層 `Cargo.toml` 的 `[workspace.lints.rust]` 寫 `unsafe_code = "forbid"`，不需要 `unsafe` 的套件引用這組設定，之後寫了 `unsafe` 就無法編譯；負責系統介面的套件不引用。設定的方式在 [模組與 workspace：檔案的層級、公開範圍與拆成多個套件](/programming/rust/basic/01-basics/modules-and-workspace/) 的案例。
