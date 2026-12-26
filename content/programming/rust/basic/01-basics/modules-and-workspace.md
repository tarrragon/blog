---
title: "模組與 workspace：檔案的層級、公開範圍與拆成多個套件"
date: 2026-12-26
description: "說明模組怎麼對應資料夾與檔案、use 與路徑怎麼寫、pub、pub(crate) 與 pub(super) 各讓誰使用、怎麼用 pub use 決定對外的名稱、匯入的名稱為什麼不能從別的模組取用，以及什麼時候把一個套件拆成 workspace 裡的好幾個套件、套件之間能共用與限制什麼"
weight: 3
tags: ["rust", "cargo", "modules", "workspace", "dart"]
---

程式變大之後，要決定程式碼放在哪個檔案、哪些函式可以給外面使用，以及要不要拆成好幾個套件。本篇說明模組與資料夾的對應、取用其他模組的路徑、公開範圍的幾種寫法、函式庫對外提供的名稱、匯入的名稱為什麼不能從別的模組取用、workspace 的組成、跨套件時的限制，以及一支磁碟監控程式怎麼劃分套件，最後是選擇模組或套件的依據。對照的對象是 Dart 的資料夾、`export` 與 pub workspace。

`mod` 的基本用法、一個檔案要宣告才會編譯，在 [Cargo 與專案結構：建立、執行、測試與加入套件](/programming/rust/basic/01-basics/cargo-project/) 的〈把程式拆成多個檔案〉。輸出取自 Cargo 1.101.0。

## 模組與檔案的對應

模組可以放在另一個模組底下，檔案的位置依模組的層級決定。以下的專案把換算容量放在 `size`，把產生報告的文字放在 `report`，`report` 底下再分出 `title`：

```text
src/
├── main.rs
├── lib.rs
├── size.rs
├── report.rs
└── report/
    └── title.rs
```

`src/lib.rs` 是函式庫的入口，宣告第一層的模組：

```rust
mod report;
mod size;

pub use report::summary;
```

`src/size.rs`：

```rust
pub(crate) fn gigabytes(bytes: u64) -> f64 {
    bytes as f64 / 1_000_000_000.0
}
```

`src/report.rs` 宣告它底下的 `title`，所以編譯器到 `src/report/` 尋找檔案：

```rust
mod title;

use crate::size::gigabytes;

pub fn summary(available: u64) -> String {
    format!("{}：{:.1} GB", title::text(), gigabytes(available))
}
```

`src/report/title.rs`：

```rust
pub(super) fn text() -> &'static str {
    "可用空間"
}
```

`src/main.rs` 使用同一個專案的函式庫，開頭的 `disk_report` 是 `Cargo.toml` 裡的套件名稱：

```rust
use disk_report::summary;

fn main() {
    println!("{}", summary(4_800_000_000));
}
```

執行結果是 `可用空間：4.8 GB`。`main.rs` 沒有寫 `mod size;`，因為模組已經由 `lib.rs` 宣告。兩邊都宣告時，同一個檔案會各編譯一次，`main.rs` 沒有用到的函式還會得到「沒有使用」的警告。

宣告了模組而找不到檔案時，錯誤訊息會寫出它找的位置：

```text
error[E0583]: file not found for module `missing`
 --> src/report.rs:2:1
  |
2 | mod missing;
  | ^^^^^^^^^^^^
  |
  = help: to create the module `missing`, create file "src/report/missing.rs" or "src/report/missing/mod.rs"
```

訊息裡的兩個位置都可以使用。`report` 本身也有兩種寫法：`src/report.rs`，或 `src/report/mod.rs`。後者把同一個模組的檔案都放在一個資料夾裡，缺點是編輯器會同時開啟好幾個都叫 `mod.rs` 的分頁。同一個模組只能選一種。

Dart 的資料夾只是存放檔案的位置，每個檔案各自是一個函式庫，用路徑互相 `import`。Rust 的資料夾對應模組的層級，搬動檔案就要改 `mod` 的宣告位置與使用它的路徑。

## 取用其他模組的路徑

同一個套件裡的名稱用 `::` 連接的路徑取用，開頭決定從哪裡開始找：

- **`crate::`**：從這個 crate 的根開始，也就是 `lib.rs` 或 `main.rs`。crate 是一次編譯的單位；一個套件有這兩個檔案時，它們各是一個 crate。
- **`super::`**：從上一層模組開始，測試模組的 `use super::*;` 就是這個用法。
- **其他名稱**：從目前的模組開始找，或是套件的名稱，例如 `title::text()` 與 `time::Duration`。

`use` 讓後面的程式省略路徑，只在寫了它的模組裡有效，不會帶到底下的模組。慣例是函式只引入到模組，例如寫 `use crate::size;` 再呼叫 `size::gigabytes(...)`，讀的人看得出它來自哪裡；型別則引入到名稱本身，例如 `use std::collections::HashMap;`。名稱在專案裡不會混淆時，也可以直接引入函式，例如範例的 `gigabytes` 與 `summary`。

## 公開範圍：pub、pub(crate) 與 pub(super)

沒有標示的函式、型別與模組，只有同一個模組與它底下的模組能使用。要給其他位置使用時，標示範圍：

| 寫法         | 誰能使用                                       | 範例裡的位置                |
| ------------ | ---------------------------------------------- | --------------------------- |
| 沒有標示     | 同一個模組與它底下的模組                       | `report.rs` 的 `mod title;` |
| `pub(super)` | 上一層模組與它底下的全部模組                   | `title.rs` 的 `text`        |
| `pub(crate)` | 同一個 crate 的任何位置                        | `size.rs` 的 `gigabytes`    |
| `pub`        | 任何能用路徑取用這個模組的程式，包含其他 crate | `report.rs` 的 `summary`    |

`pub` 的範圍受到路徑限制。函式寫了 `pub`，但從 crate 的根到它的路徑上有任何一層模組沒有公開時，其他 crate 仍然不能用這條路徑取用它。範例的 `summary` 是 `pub`，而 `report` 沒有公開，`main.rs` 能使用它，是因為 `lib.rs` 用 `pub use` 另外提供了一條路徑。直接取用沒有公開的模組時：

```text
error[E0603]: module `size` is private
 --> src/main.rs:2:33
  |
2 |     println!("{}", disk_report::size::gigabytes(1));
  |                                 ^^^^  --------- function `gigabytes` is not publicly re-exported
  |                                 |
  |                                 private module
```

`main.rs` 與 `lib.rs` 雖然在同一個套件，卻是兩個 crate，所以 `main.rs` 只能使用函式庫公開的內容，與其他人使用這個套件時相同。

`pub(crate)` 適合套件內部共用、不打算給外面使用的函式。日後修改它的參數時，需要檢查的只有這個 crate；改動 `pub` 的函式則可能影響使用這個套件的其他程式。沒有程式使用 `pub(crate)` 的函式時，編譯器會警告；其他 crate 用得到的公開函式沒有這項警告，因為編譯器不知道其他 crate 有沒有使用它。

Dart 的可見範圍只有兩種，底線開頭的名稱限於同一個檔案，其他都公開；套件內部的檔案依慣例放在 `lib/src/`，由分析工具提醒不要從外面引用。在 Rust，其他 crate 使用 `pub(crate)` 的函式時，編譯器回報錯誤。

## 用 pub use 決定對外的名稱

`pub use` 把別處的名稱在目前的位置再公開一次，稱為重新匯出（re-export）。範例的使用者寫 `disk_report::summary`，不必知道它放在 `report` 裡；之後把 `summary` 移到別的檔案，只要改 `lib.rs` 的這一行，使用者的程式不受影響。這與 Dart 在 `lib/套件名稱.dart` 寫 `export 'src/...';` 的用途相同。

所以從 `lib.rs` 看得出這個函式庫的組成：`mod` 列出內部有哪些模組，`pub mod` 與 `pub use` 列出外面能使用的內容。讀一個陌生的函式庫時，先看這個檔案。

### 匯入的名稱預設是私有的

`use` 匯入的名稱也有公開範圍，沒有寫 `pub` 時與沒有標示的函式相同：同一個模組可以直接使用，底下的模組要從 `super::` 開始寫路徑，其他模組不能使用。以下的 `event` 匯入 `WriteTotals`（累計寫入量的型別）給自己用，`main` 想從 `event` 一起取得兩個型別。`struct` 宣告有欄位的型別，`WriteTotals { bytes: 500 }` 建立一個值，`use event::{...}` 的大括號一次匯入好幾個名稱：

```rust
mod writes {
    pub struct WriteTotals {
        pub bytes: u64,
    }
}

mod event {
    use crate::writes::WriteTotals;

    pub struct Sample {
        pub writes: WriteTotals,
    }
}

use event::{Sample, WriteTotals};

fn main() {
    let sample = Sample {
        writes: WriteTotals { bytes: 500 },
    };
    println!("{}", sample.writes.bytes);
}
```

```text
error[E0603]: struct import `WriteTotals` is private
  --> src/main.rs:15:21
   |
15 | use event::{Sample, WriteTotals};
   |                     ^^^^^^^^^^^ private struct import
   |
note: the struct import `WriteTotals` is defined here...
  --> src/main.rs:8:9
   |
 8 |     use crate::writes::WriteTotals;
   |         ^^^^^^^^^^^^^^^^^^^^^^^^^^
note: ...and refers to the struct `WriteTotals` which is defined here
  --> src/main.rs:2:5
   |
 2 |     pub struct WriteTotals {
   |     ^^^^^^^^^^^^^^^^^^^^^^ you could import this directly
```

私有的是第 8 行的匯入，訊息裡的 `struct import` 就是這個意思；型別本身標示了 `pub`，所以最後一行提示可以直接匯入它。來源在另一個 crate 時，訊息可能只寫 ``struct `WriteTotals` is private``，看起來像型別沒有公開，這時看 `note` 指的位置：指到 `use` 那一行，就是同一種情形。

改法依使用它的程式能否取用定義型別的模組而定：

- **直接從定義型別的模組匯入**：把 `use event::{Sample, WriteTotals};` 換成 `use event::Sample;` 與 `use writes::WriteTotals;` 兩行。使用它的程式取用得到那個模組時用這個改法，`event` 不必改。範例屬於這一種：`writes` 沒有寫 `pub`，但 `main` 就在宣告它的那一層，所以取用得到。
- **把 `event` 裡的匯入改成 `pub use`**：外面就能從 `event` 取得它。使用它的程式取用不到定義型別的模組，例如它在另一個 crate，而那個模組沒有公開，或使用 `event` 的程式幾乎都需要這個型別時，用這個改法。只有同一個 crate 要用時，寫成 `pub(crate) use` 就夠；型別本身只標示 `pub(crate)` 時也只能這樣寫，寫成 `pub use` 會得到 `E0364`。`event` 屬於第三方套件時改不了它，要從套件的說明文件找這個型別公開的路徑。`pub use` 的代價是多一條公開的路徑，日後把型別搬到別的模組時，這一行也要跟著改。

一支磁碟監控程式的測試遇到這個錯誤時，改成直接從定義型別的模組匯入，因為只有一項測試需要它。

在 Dart，檔案 `import` 的名稱，引用這個檔案的程式同樣不能使用，要寫 `export` 才可以。差別在訊息：`dart run` 回報 `Method not found: 'WriteTotals'`，當成名稱不存在；Rust 的訊息指出這個名稱存在，以及它由哪一行匯入。

## workspace：一個資料夾裡的多個套件

workspace 是由好幾個套件組成的專案，共用一份 `Cargo.lock` 與一個 `target/` 資料夾。以下把換算容量的函式放進 `disk-core`，把命令列程式放進 `disk-cli`：

```text
Cargo.toml
crates/
├── core/
│   ├── Cargo.toml
│   └── src/lib.rs
└── cli/
    ├── Cargo.toml
    └── src/main.rs
```

最外層的 `Cargo.toml` 沒有 `[package]`，只寫 workspace 的設定：

```toml
[workspace]
resolver = "3"
members = ["crates/*"]

[workspace.package]
version = "0.1.0"
edition = "2024"

[workspace.dependencies]
disk-core = { path = "crates/core" }
```

`members` 列出套件的資料夾，`crates/*` 表示底下的每一個。`path` 是套件的資料夾，從最外層的 `Cargo.toml` 算起。`resolver` 是 Cargo 選擇相依版本、合併選用功能（套件裡要另外開啟才會編譯的部分）的規則，單一套件會依 `edition` 決定；最外層沒有 `[package]`，所以要自己寫，`"3"` 是 2024 版次對應的值。省略時 Cargo 顯示警告並使用 `"1"`，只在測試時開啟的功能也會進入一般的建置，選擇套件版本時也不會考慮專案要求的 Rust 版本，影響在 [Cargo.toml 的相依設定：選用功能、測試專用的相依與要求的 Rust 版本](/programming/rust/basic/01-basics/cargo-dependencies/)。

`[workspace.package]` 與 `[workspace.dependencies]` 放各套件共用的設定，套件用 `workspace = true` 引用。`crates/cli/Cargo.toml` 是：

```toml
[package]
name = "disk-cli"
version.workspace = true
edition.workspace = true

[dependencies]
disk-core.workspace = true
```

`crates/core/Cargo.toml` 相同，只是名稱是 `disk-core`，也沒有相依。`crates/core/src/lib.rs` 只有換算容量的函式。它現在由另一個套件使用，所以前面的 `pub(crate)` 要改成 `pub`：

```rust
pub fn gigabytes(bytes: u64) -> f64 {
    bytes as f64 / 1_000_000_000.0
}
```

套件名稱裡的減號在程式裡寫成底線，所以 `crates/cli/src/main.rs` 是：

```rust
use disk_core::gigabytes;

fn main() {
    println!("{:.1} GB", gigabytes(4_800_000_000));
}
```

在最外層執行 `cargo run` 會執行唯一的執行檔，輸出 `4.8 GB`；有好幾個執行檔時，用 `-p` 指定套件，例如 `cargo run -p disk-cli`。加入相依時也要指定，例如 `cargo add time -p disk-cli`。在最外層執行 `cargo test` 會測試每個套件，加上 `-p disk-core` 就只測試那一個。

共用 `Cargo.lock` 時，各套件要求的版本範圍相容，選到的就是同一個版本；一個要求 0.4、另一個要求 1.0 時，兩個版本會同時存在。版本寫在 `[workspace.dependencies]`、各套件都引用它，自家套件之間就不會出現這種情形，升級時也只改一處；第三方套件各自要求的版本仍然可能不同，用 `cargo tree -d` 列出重複的套件。共用 `target/` 讓同一個版本、同樣設定的第三方套件只編譯一次。Dart 的 pub workspace 也共用一份鎖定檔，做法是在最外層的 `pubspec.yaml` 用 `workspace:` 列出套件，各套件寫 `resolution: workspace`。

## 套件之間的限制

拆成套件之後，Cargo 與編譯器會檢查相依與公開範圍，這是模組之間沒有的限制。

除了標準函式庫，套件只能使用 `[dependencies]` 列出的套件，以及它們公開的內容。`pub(crate)` 的函式在另一個套件裡不能使用，得到的錯誤與沒有公開相同。同一個套件裡的模組則可以互相使用，不必宣告。

`[dependencies]` 裡的相依不能繞成一圈，只在測試時使用的 `[dev-dependencies]` 不受這項限制。在 `crates/core/Cargo.toml` 的 `[dependencies]` 加上 `disk-cli = { path = "../cli" }`，讓 `disk-core` 也依賴 `disk-cli` 時，Cargo 在編譯之前就拒絕：

```text
error: cyclic package dependency: package `disk-cli v0.1.0 (...)` depends on itself. Cycle:
```

同一個 crate 裡的模組可以互相使用，`report` 使用 `size`、`size` 也使用 `report`，都能編譯。所以「核心的判斷不能依賴畫面」這類規則，寫成模組時要靠審查程式的人維持，寫成套件時由工具維持。

## 案例：磁碟監控程式的套件劃分

一支磁碟監控程式的 workspace 依「是否呼叫作業系統」與「由哪一支程式使用」劃分套件：

| 套件        | 內容                                                     | 相依的自家套件                  |
| ----------- | -------------------------------------------------------- | ------------------------------- |
| `core`      | 資料型別與判斷邏輯，不呼叫任何系統介面                   | 無                              |
| `collector` | 讀取磁碟與程式的資料，每個作業系統一份實作               | `core`                          |
| `platform`  | 幾支程式共用、各系統不同的部分，例如資料夾位置與本機連線 | `core`                          |
| `daemon`    | 長時間執行的監控程式                                     | `core`、`collector`、`platform` |
| `mcp`       | 讓 AI 工具查詢資料的程式                                 | `core`、`platform`              |

`core` 不依賴系統介面，它的測試只需要假資料，在每個作業系統上結果都相同。`mcp` 沒有列出 `collector`，所以查詢程式不能呼叫取樣的函式，只能向監控程式查詢，或讀取它寫好的檔案。這項限制從 `Cargo.toml` 就看得出來。`Cargo.toml` 限制不了標準函式庫，每個套件都能用它讀寫檔案，所以「`core` 不呼叫系統介面」仍然要由寫程式的人維持。

劃分成套件之後，各套件可以套用不同的編譯器檢查規則。`unsafe` 標示的程式區塊可以做編譯器無法檢查記憶體安全的操作，例如呼叫 C 寫的函式，正確與否由寫程式的人負責，用法在 [unsafe：把呼叫 C 函式的部分包在安全的函式裡](/programming/rust/basic/08-system-and-data/wrapping-unsafe/)。這個專案在最外層寫 `[workspace.lints.rust]` 與 `unsafe_code = "forbid"`，要套用的套件在自己的 `Cargo.toml` 寫 `[lints]` 與 `workspace = true`；只有必須呼叫 C 介面的 `collector` 與 `platform` 不套用。其他套件寫了 `unsafe` 就無法編譯，審查時要逐行檢查的範圍因此縮小到這兩個套件。

`platform` 是後來才拆出來的。原本各系統不同的程式分散在 `daemon`、`mcp` 與 `collector`，資料夾位置與日誌的設定在兩支程式各有一份。要支援 Windows 時，這些部分都要換成另一種實作，所以先集中到一個套件，只在一個地方替換。

## 選擇模組或套件的依據

新的程式先寫在同一個套件，用模組分開。出現下列其中一種需要時，才拆成 workspace 裡的套件：

- **另一個專案要使用同一段程式碼，或幾支程式需要的第三方套件不同**：放進函式庫套件，各自依賴它。同一個套件裡的幾支程式，也就是 `src/main.rs` 與 `src/bin/` 底下的檔案，本來就能共用 `src/lib.rs`，不必為此拆開。
- **某一部分不可以依賴另一部分**：拆開之後，相依寫在 `Cargo.toml`，違反時無法編譯。
- **某一部分需要不同的編譯規則**：例如只有一部分可以使用 `unsafe`。
- **好幾個套件都用到各作業系統不同的實作**：集中到一個套件，換系統時只改一個地方，各系統的寫法在 [條件編譯：讓同一支程式支援不同的作業系統](/programming/rust/basic/08-system-and-data/conditional-compilation/)。只有一個套件用到時，放在一個模組裡就可以。
- **編譯時間變長**：crate 是編譯的單位，改了一個套件，要重新編譯的是它與依賴它的套件。所以把很少修改的部分拆出來才有幫助，拆出每天都在改、其他套件都依賴的部分則沒有。先用 `cargo build --timings` 找出時間花在哪裡再決定。

拆成套件的代價是每個套件多一份設定，跨套件使用的函式、型別與需要直接讀取的欄位都要公開，原本 `pub(crate)` 就夠的範圍因此放寬。只為了把檔案分類時，用模組就可以。
