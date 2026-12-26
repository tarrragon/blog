---
title: "呼叫 C 函式時的結構與指標：repr(C)、對齊與借用的標示"
date: 2026-12-26
description: "說明把 struct 交給 C 函式填寫時為什麼要加 repr(C)、怎麼在編譯時檢查大小、怎麼用 MaybeUninit 接收結果、位址沒有對齊時為什麼開發版中止而發布版可能正常，以及怎麼用生命週期表示指標借用自哪一個值"
weight: 8
tags: ["rust", "unsafe", "ffi", "memory-layout"]
---

C 函式常用結構交換資料：呼叫的一方準備一塊記憶體，C 函式把結果填進去，或回傳一個指向既有內容的指標。這些做法的正確與否取決於記憶體的排列、位址與有效期間，編譯器大多無法檢查。本篇說明欄位的排列與 `repr(C)`、用 `MaybeUninit` 接收 C 函式填寫的結果、在編譯時檢查大小、位址對齊與 `read_unaligned`、用生命週期表示指標借用的來源，以及減少手寫宣告的方法。案例取自一支磁碟監控程式。

`unsafe` 允許的操作、`SAFETY` 註解與安全函式要負責的條件，在 [unsafe：把呼叫 C 函式的部分包在安全的函式裡](/programming/rust/basic/08-system-and-data/wrapping-unsafe/)，本篇以它為起點；`'a` 的寫法與省略的規則在 [生命週期：回傳的參考借用自哪個參數](/programming/rust/basic/03-ownership/lifetimes/)。輸出取自 rustc 1.101.0 與 64 位元的 macOS 15.3，範例也適用於 64 位元的 Linux。

## 欄位的排列與 repr(C)

`struct` 的欄位在記憶體裡的順序，Rust 沒有保證與宣告相同，編譯器可以調整順序來減少空隙。C 則依宣告的順序排列。加上編譯指示 `#[repr(C)]` 之後，Rust 使用 C 的規則：

```rust
use std::mem::offset_of;

#[allow(dead_code)]
struct Record {
    kind: u8,
    size: u64,
    is_deleted: u8,
}

#[allow(dead_code)]
#[repr(C)]
struct CRecord {
    kind: u8,
    size: u64,
    is_deleted: u8,
}

fn main() {
    println!(
        "Rust：{} 個位元組，size 在第 {} 個位置",
        size_of::<Record>(),
        offset_of!(Record, size)
    );
    println!(
        "C：{} 個位元組，size 在第 {} 個位置",
        size_of::<CRecord>(),
        offset_of!(CRecord, size)
    );
    println!("對齊 {}", align_of::<CRecord>());
}
```

```text
Rust：16 個位元組，size 在第 0 個位置
C：24 個位元組，size 在第 8 個位置
對齊 8
```

`offset_of!` 得到欄位從結構開頭算起的位置，從 0 開始；`size_of` 與 `align_of` 不必引入就能使用。`u64` 的位址要是 8 的倍數，這個限制稱為對齊（alignment），所以 C 的排列在 `kind` 之後留下 7 個位元組的空隙，結尾也補到 8 的倍數。Rust 把 `size` 移到最前面，空隙就少了。

把沒有 `repr(C)` 的 `struct` 交給 C 函式時，C 會把內容寫到錯的欄位；像上面的例子，C 的結構比較大，還會寫到結構之外，蓋掉別的資料。在 `extern "C"` 的宣告直接用到這種 `struct` 時，編譯器會警告 `not FFI-safe`；指標先轉成別的型別再傳入時，就沒有這個警告。程式仍然可以執行。Rust 選擇的順序碰巧與 C 相同時，結果還會正確，但編譯器改版之後順序就可能改變。

系統的結構也可能不遵守預設的規則。磁碟監控程式查詢磁碟分割區的用量時，系統填入一個 `u32` 之後緊接著 8 個位元組的整數，中間沒有空隙，要宣告成 `#[repr(C, packed(4))]`，表示最多只對齊到 4 的倍數。這類規則寫在系統的文件或標頭檔裡，不能從欄位的型別推斷。這種結構的 8 位元組欄位可能沒有對齊，`println!("{}", used.bytes)` 這類取參考的寫法會得到 `E0793`，要先複製到變數再使用。

## 讓 C 函式填寫結構

`gmtime_r` 把秒數轉成日期，寫進呼叫的一方提供的 `struct tm`：

```rust
use std::ffi::{c_char, c_int, c_long};
use std::io;
use std::mem::MaybeUninit;

/// 對照系統的 time.h 裡的 struct tm，64 位元的 macOS 與 Linux 相同。
#[repr(C)]
struct Tm {
    _time: [c_int; 3],
    day: c_int,
    /// 從 0 開始，0 是一月。
    month: c_int,
    /// 從 1900 年起算。
    year: c_int,
    _rest: [c_int; 3],
    _utc_offset: c_long,
    _zone: *const c_char,
}

const _: () = assert!(size_of::<Tm>() == 56);

unsafe extern "C" {
    /// 把 1970 年起算的秒數轉成日期，寫進 result。失敗時回傳空指標。
    fn gmtime_r(seconds: *const i64, result: *mut Tm) -> *mut Tm;
}

fn date(seconds: i64) -> io::Result<String> {
    let mut tm = MaybeUninit::uninit();
    // SAFETY: seconds 可以讀取；tm 可以寫入，大小與系統的定義相同。
    let result = unsafe { gmtime_r(&seconds, tm.as_mut_ptr()) };
    if result.is_null() {
        return Err(io::Error::last_os_error());
    }
    // SAFETY: gmtime_r 成功時會填入每一個欄位。
    let tm = unsafe { tm.assume_init() };
    Ok(format!("{}-{:02}-{:02}", tm.year + 1900, tm.month + 1, tm.day))
}

fn main() {
    println!("{:?}", date(0));
    println!("{:?}", date(1_782_000_000));
    println!("{}", date(i64::MAX).is_err());
}
```

```text
Ok("1970-01-01")
Ok("2026-06-21")
true
```

程式裡與記憶體有關的部分是：

- **用不到的欄位也要佔住位置**。`_time` 與 `_rest` 各代表三個整數，名稱以底線開頭，表示不讀取。少寫一個，後面的欄位全部錯位。
- **`const _: () = assert!(...)` 在編譯時檢查大小**，不相符就無法編譯。56 是從系統的標頭檔算出來的：九個 4 位元組的整數，補 4 個位元組對齊，再加上兩個 8 位元組的欄位。大小相同不代表每個欄位都對，但能發現少寫欄位或型別寫錯。
- **`MaybeUninit` 是還沒有內容的記憶體**。`uninit` 只準備空間，`assume_init` 由寫程式的人保證已經填好。Rust 的一般變數一定要先有值，寫成 `Tm { day: 0, ... }` 也可以，只是要替每個欄位填一個馬上被蓋掉的值。

程式先確認 `gmtime_r` 沒有回傳空指標，才呼叫 `assume_init`，因為 C 函式失敗時可能完全沒有填寫。有些欄位的型別不是任何內容都有效，例如 `bool` 只能是 0 或 1、參考不能是空的，所以 C 結構裡的欄位宣告成整數與原始指標，檢查過才轉成 Rust 的型別。

另一種介面由呼叫的一方傳入大小，由系統決定填到哪裡，並回報實際填了多少。macOS 的 `task_info` 就是這樣，磁碟監控程式用它讀取各程式的記憶體用量。這個結構只有整數，所以程式用 `Default` 建立一個全部是 0 的值，再交給系統填寫；填入的數量少於預期時回傳錯誤，因為後面的欄位仍然是 0，當成結果使用，畫面就會顯示用量是 0。

## 位址的對齊

把一個位址轉成參考（`&`）時，位址必須符合型別的對齊，否則是未定義行為，也就是結果沒有任何保證。自己宣告的變數一定對齊，從一塊位元組裡算出來的位址不一定。以下的程式模擬系統把好幾則通知接續寫進同一塊記憶體，每一則寫著下一則在多遠之後，檔名接在最後。`to_ne_bytes` 把整數轉成它在記憶體裡的位元組：

```rust
/// 一則通知的開頭，共 16 個位元組，檔名緊接在後，長度不固定。
#[repr(C)]
struct Notice {
    size: u64,
    next_offset: u32,
    name_length: u32,
}

/// 放進兩則通知，第二則從第 20 個位元組開始。
fn sample() -> [u64; 8] {
    let mut bytes = [0_u8; 64];
    for (start, size, next, name) in [(0, 500_u64, 20_u32, "logs"), (20, 80, 0, "cache")] {
        bytes[start..start + 8].copy_from_slice(&size.to_ne_bytes());
        bytes[start + 8..start + 12].copy_from_slice(&next.to_ne_bytes());
        bytes[start + 12..start + 16].copy_from_slice(&(name.len() as u32).to_ne_bytes());
        bytes[start + 16..start + 16 + name.len()].copy_from_slice(name.as_bytes());
    }
    // SAFETY: 兩者大小相同，整數的任何內容都有效。
    unsafe { std::mem::transmute(bytes) }
}

fn main() {
    let buffer = sample();
    let mut offset = 0;
    loop {
        // SAFETY: sample 寫入的每一則，開頭的 16 個位元組與檔名都在 buffer 裡。
        let (notice, name) = unsafe {
            let address = buffer.as_ptr().byte_add(offset).cast::<Notice>();
            let notice = address.read_unaligned();
            let name = address.cast::<u8>().add(size_of::<Notice>());
            let name = std::slice::from_raw_parts(name, notice.name_length as usize);
            (notice, name)
        };
        println!("{} {}", String::from_utf8_lossy(name), notice.size);
        if notice.next_offset == 0 {
            break;
        }
        offset += notice.next_offset as usize;
    }
}
```

```text
logs 500
cache 80
```

`sample` 用 `transmute` 把同一塊內容從 64 個位元組當成 8 個 `u64`，讓 `buffer` 的開頭對齊 8，所以第一則是對齊的。`Notice` 含有 `u64`，參考必須指向 8 的倍數；第二則從 20 開始，只是 4 的倍數。`read_unaligned` 逐位元組複製出一份，不要求對齊。把那一行換成 `let notice = &*address;`，程式仍然能編譯，沒有警告，讀到第二則時中止：

```text
logs 500
misaligned pointer dereference: address must be a multiple of 0x8 but is 0x16b93580c
```

這項檢查只在開發版執行。用 `cargo run --release` 執行同樣的程式時沒有這項檢查，實測照常印出兩行，結果看起來正確，但沒有保證：編譯器可以依「參考一定對齊」這個前提選擇指令，在其他處理器上可能中止或讀到錯的內容。

檔名的長度不固定，不在複製出來的 `notice` 裡，所以由原本的位址加上結構的大小，算出它在 `buffer` 裡的位置，再建立切片。指標的 `add(n)` 往後移動 n 個元素，`byte_add(n)` 移動 n 個位元組，所以計算之前先用 `cast::<u8>()` 把元素換成位元組。檔名的每個元素是一個位元組，任何位址都對齊。

已經有整塊內容的 `&[u8]`、只要讀出幾個整數時，不需要指標：`u64::from_ne_bytes(bytes[start..start + 8].try_into().unwrap())` 從切片複製出整數，不要求對齊，範圍超出時 panic，而不是讀到別的記憶體。`read_unaligned` 適合欄位很多，或結構由系統的套件宣告的情形，範圍要自己檢查。

有些系統的定義在結構的最後多宣告一個欄位，放檔名的第一個字元，例如 Windows 的 `FILE_NOTIFY_INFORMATION` 最後是 `FileName: [u16; 1]`，結構的大小就會超過開頭的長度。這時檔名的位置改用 `offset_of!` 計算，而且讀取整個結構之前，要先確認從這個位址到緩衝區結尾還有足夠的空間：最後一則的檔名很短時，`read_unaligned` 可能讀到緩衝區之外，開發版也不會提示。

磁碟監控程式在 Windows 讀取檔案變動時遇到這個錯誤。第一版的註解假設「開頭對齊，後面就都對齊」，而系統只保證每一則從 4 的倍數開始。測試在開發版執行，讀到沒有對齊的一則就中止，才發現假設錯誤；只在發布版測試時看不到它。

## 用生命週期表示指標借用的來源

指標沒有生命週期，由指標建立的參考有效多久，由函式的宣告決定。C 的 `strchr` 回傳的指標指向傳入文字的中間，包裝的函式要把這個關係寫出來：

```rust
use std::ffi::{CStr, c_char, c_int};

unsafe extern "C" {
    /// 回傳指向 text 裡第一個 wanted 的指標，沒有時回傳空指標。
    fn strchr(text: *const c_char, wanted: c_int) -> *const c_char;
}

fn from_first<'a>(text: &'a CStr, wanted: u8) -> Option<&'a CStr> {
    // SAFETY: text 以 0 結尾，strchr 只讀取它。
    let found = unsafe { strchr(text.as_ptr(), c_int::from(wanted)) };
    if found.is_null() {
        return None;
    }
    // SAFETY: found 指向 text 裡的位置，結尾同樣是 0；'a 讓結果不會比 text 活得久。
    Some(unsafe { CStr::from_ptr(found) })
}

fn main() {
    let path = c"photos.tar.gz";
    println!("{:?}", from_first(path, b'.'));
    println!("{:?}", from_first(path, b'/'));
}
```

```text
Some(".tar.gz")
None
```

`CStr::from_ptr` 回傳的參考可以配合任何生命週期，編譯器不會檢查寫得對不對。宣告寫成 `'a` 之後，在 `text` 釋放之後使用結果會得到 `E0597`。宣告誤寫成 `Option<&'static CStr>` 時也能編譯，編譯器就不會擋下釋放之後的使用，實測印出的不是原本的文字，因為那塊記憶體釋放之後已經挪作他用。`b'.'` 是字元 `.` 的位元組值，型別是 `u8`。這個例子只有一個參考參數，`'a` 可以省略，寫出來是為了讓 `SAFETY` 註解有名稱可以指。

生命週期也能表示兩個系統資源的先後。磁碟監控程式在 Windows 顯示通知時，圖示要指定屬於哪一個視窗，圖示移除之前視窗必須還在。以下是節錄，`HiddenWindow` 是包裝視窗的型別，內容省略：

```rust
/// 系統匣的圖示，離開作用範圍時移除。
///
/// 'a 表示借用視窗，所以編譯器保證視窗比圖示晚關閉。
struct Icon<'a> {
    window: &'a HiddenWindow,
}
```

`Icon` 的 `Drop` 用 `self.window` 通知系統移除圖示。它持有視窗的參考，先釋放視窗就無法編譯，這個先後就不必靠註解提醒。這種寫法要求兩者是同一個作用範圍的變數；要放進同一個 `struct` 時，欄位不能借用另一個欄位，改由欄位的順序決定先後，寫法在 [Rust 的釋放順序：變數、欄位、閉包捕捉的值與兩個案例](/programming/rust/advanced/release-order/)。`struct` 只保存原始指標、沒有欄位使用 `'a` 時，會得到 `E0392`；加上 `PhantomData<&'a HiddenWindow>` 型別的欄位，就能標示借用的關係，它不占空間。

## 手寫宣告與使用現成宣告的選擇依據

手寫的宣告抄錯欄位時，編譯器無法發現，所以先確認能不能不寫：

- **`libc` 或 `windows` 這類套件已經宣告**：使用套件的結構與函式，不自己抄寫。磁碟監控程式只自己宣告套件沒有提供的部分，並在註解寫出對照的標頭檔。本篇的 `Tm`、`gmtime_r` 與 `strchr` 在 `libc` 都有，自己宣告是為了說明每一步要確認什麼。
- **只要從一塊位元組讀出幾個整數**，例如檔案的標頭：用 `from_ne_bytes` 這類函式，不必宣告結構，也不需要 `unsafe`。檔案或網路的格式有規定位元組順序時，改用 `from_le_bytes` 或 `from_be_bytes`。
- **要用一整個 C 函式庫，結構與函式很多**：用 `bindgen` 從標頭檔產生宣告，避免抄寫的錯誤。產生時需要安裝 libclang；也可以先產生一次、把結果提交，之後建置就不需要。
- **只有一兩個結構**：手寫，加上大小的檢查，並用一個已知答案的呼叫測試，例如 `date(0)` 必須是 1970-01-01。大小正確而欄位錯位時，只有比對內容才會發現。

指標相關的測試要在開發版執行，因為對齊的檢查在發布版預設不存在；`v[i]` 這種索引的檢查則兩種版本都有。完全用 Rust 寫成、不呼叫 C 函式的 `unsafe` 程式，還可以用 Miri 執行測試，它是逐步執行 Rust 程式並檢查未定義行為的工具，涵蓋對齊、範圍與有效期間；呼叫系統函式的部分多半不受支援，所以把解析記憶體的程式與呼叫系統的程式分成兩個函式，前者就能單獨檢查。
