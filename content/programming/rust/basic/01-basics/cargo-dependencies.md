---
title: "Cargo.toml 的相依設定：選用功能、測試專用的相依與要求的 Rust 版本"
date: 2026-12-26
description: "說明套件裝了卻找不到內容、或型別「沒有實作」某個 trait 的原因與選用功能的開啟方式、怎麼替自己的套件加上選用功能與選用的相依、怎麼只在測試時開啟，以及 rust-version 怎麼影響 Cargo 選擇的套件版本、哪些工具會檢查程式用到太新的功能、怎麼讓團隊使用同一個 Rust 版本"
weight: 4
tags: ["rust", "cargo", "dependencies", "features", "dart"]
---

本篇說明 `Cargo.toml` 裡影響「能不能編譯、編譯了哪些內容」的設定：第三方套件的選用功能，以及沒有開啟時找不到內容、型別沒有實作 trait 這兩種錯誤，怎麼查出一個套件有哪些功能、替自己的套件加上選用功能與選用的相依、只在測試時使用的相依、宣告專案要求的最低 Rust 版本與檢查它的方法。另外說明用 `rust-toolchain.toml` 指定開發使用的 Rust 版本。對照的對象是 Dart 的 `pubspec.yaml`。

加入套件與版本範圍的寫法在 [Cargo 與專案結構：建立、執行、測試與加入套件](/programming/rust/basic/01-basics/cargo-project/) 的〈加入套件與版本範圍〉，多個套件共用設定的寫法在 [模組與 workspace：檔案的層級、公開範圍與拆成多個套件](/programming/rust/basic/01-basics/modules-and-workspace/)。輸出取自 Cargo 1.101.0、`time` 0.3.55 與 `rusqlite` 0.43.0。

## 選用功能：套件裝了卻找不到內容

選用功能（feature）是套件作者標示為「要用的人才編譯」的部分。Dart 的套件寫進 `pubspec.yaml` 就能使用全部內容，Rust 的套件可能只編譯了一部分。以下的程式用 `time` 套件把時間轉成固定格式的文字，`Cargo.toml` 只開啟了 `formatting`：

```toml
[dependencies]
time = { version = "0.3", features = ["formatting"] }
```

```rust
use time::OffsetDateTime;
use time::macros::format_description;

fn main() {
    let format = format_description!("[year]-[month]-[day]");
    println!("{}", OffsetDateTime::UNIX_EPOCH.format(&format).unwrap());
}
```

`format_description!` 在編譯時檢查格式，格式寫錯就無法編譯。它除了 `formatting`，還要開啟 `macros` 功能，所以得到：

```text
error[E0432]: unresolved import `time::macros`
   --> src/main.rs:2:11
    |
  2 | use time::macros::format_description;
    |           ^^^^^^ could not find `macros` in `time`
    |
note: found an item that was configured out
   --> .../time-0.3.55/src/lib.rs:113:9
    |
112 | #[cfg(feature = "macros")]
    |       ------------------ the item is gated behind the `macros` feature
113 | pub mod macros;
    |         ^^^^^^
```

第一行只說找不到，原因寫在 `note`：這個模組存在，但它要開啟 `macros` 功能才會編譯。看到 `configured out` 與 `gated behind`，要改的是 `Cargo.toml`，不是 `use` 的路徑。

`cargo add` 可以替已經加入的套件補上功能，並列出這個套件的功能，`+` 是已經開啟的，`-` 是沒有開啟的：

```bash
cargo add time --features macros
```

以下節錄輸出：

```text
      Adding time v0.3 to dependencies
             Features as of v0.3.0:
             + formatting
             + macros
             + std
             - local-offset
             - parsing
             - serde
```

`Cargo.toml` 變成 `features = ["formatting", "macros"]`，程式就能編譯，印出 `1970-01-01`。只想查看有哪些功能時加上 `--dry-run`，`cargo add time --dry-run` 列出同樣的清單，不修改 `Cargo.toml`。

### 選用功能裡的 trait 實作

沒有編譯的部分也可能是 trait 的實作。trait 列出一組方法，角色接近 Dart 的抽象類別；套件用 `impl` 替某個型別寫出這些方法，稱為替它實作這個 trait，那個型別才能用在要求這個 trait 的位置，寫法在 [trait：讓不同的型別提供相同的方法](/programming/rust/basic/07-traits-and-closures/traits/)。實作沒有編譯時，型別本身找得到，用在那個位置卻會得到錯誤，而訊息可能完全沒有提到選用功能。

以下的程式用 `rusqlite` 查詢 SQLite 資料庫裡有幾張資料表，存進 `usize`。`sqlite_schema` 是 SQLite 內建的清單，記錄資料庫裡的資料表；新的資料庫還沒有資料表，所以筆數是 0。`@0.43` 指定版本；`bundled` 功能會編譯套件附帶的 SQLite，沒有開啟時使用作業系統安裝的那一份：

```bash
cargo add rusqlite@0.43 --features bundled
```

```rust
use rusqlite::Connection;

fn main() -> rusqlite::Result<()> {
    let db = Connection::open_in_memory()?;
    let count: usize = db.query_row("SELECT count(*) FROM sqlite_schema", [], |row| row.get(0))?;
    println!("{count}");
    Ok(())
}
```

`|row| row.get(0)` 是交給 `query_row` 的函式，相當於 Dart 的 `(row) => row.get(0)`，取出結果的第一欄，並依 `count` 的型別轉成 `usize`。行尾的 `?` 表示失敗時結束 `main` 並回傳錯誤，所以 `main` 寫出回傳型別，最後一行的 `Ok(())` 表示成功，說明在 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/)。編譯時出錯的是轉成 `usize` 這一步：

```text
error[E0277]: the trait bound `usize: FromSql` is not satisfied
...
    = help: the following other types implement trait `FromSql`:
              f32
              f64
              i16
              i32
              i64
              i8
              isize
              u16
            and 2 others
```

`usize: FromSql` 的冒號前面是型別，後面是它缺少的 trait；`FromSql` 是 `rusqlite` 用來把查詢結果轉成 Rust 型別的 trait。看起來像是套件不支援 `usize`，而 `rusqlite` 的原始碼裡有這個實作，只在開啟 `fallible_uint` 功能時才編譯。執行 `cargo add rusqlite --features fallible_uint` 之後就能編譯，印出 `0`。`usize` 與 `u64` 另外放在這項功能裡，它們與清單上的 `u16` 等型別不同的地方，是能表示超過 SQLite 整數上限（與 `i64` 相同）的數字，寫入時可能失敗。

編譯器只在模組裡找不到子模組、函式或型別時，才附上 `configured out` 的說明。缺少的是 `impl`，或找不到的是型別底下的函式與方法（`no associated function ...`、`no method named ...`）時，沒有這項提示。

所以訊息說常見的型別沒有實作第三方套件的 trait，或找不到型別底下的函式與方法時，先查那個套件的功能清單。功能很多時，`cargo add` 只列出已經開啟的，其餘合成一行，例如 `45 deactivated features`。`rusqlite` 就是這樣，執行 `cargo info rusqlite --verbose` 才會列出全部的名稱。

清單只有名稱，看不出作用時，先看套件的 README，`rusqlite` 的 README 就寫了 `fallible_uint` 用在 `u64` 與 `usize`。README 沒有說明時，在 docs.rs 上那個套件的頁面打開定義那個 trait 或型別的原始碼檔案，搜尋 `feature =`，看缺少的型別附近是否有 `#[cfg(feature = "...")]`。不一定找得到 `impl` 這個字，因為它可能由巨集產生：`rusqlite` 的寫法是 `#[cfg(feature = "fallible_uint")]`，下一行接 `from_sql_integral!(usize);`。這幾處都沒有對應的功能時，就是套件沒有提供，要改用訊息列出的型別。有些套件會自己補上提示，例如把第三方套件的型別轉成 JSON 時常用的 `serde`，訊息裡有一行 `` check whether the crate offers a `serde` feature flag ``。

找到之後，不一定要開啟那項功能。上面的例子也可以改成讀取 `u32`，再用 `usize::try_from` 轉換。一支磁碟監控程式用 `for` 走訪 macOS 回傳的陣列時，也因為走訪用的實作放在沒有開啟的功能裡而無法編譯。開發者改用這個陣列原本就有的 `to_vec`，先轉成 Rust 的 `Vec` 再走訪；陣列最多只有幾個元素，多一次複製沒有影響，不必為了一個迴圈多開一項功能。

Dart 的類別實作哪些介面，由類別的宣告決定，裝了套件就能使用。Rust 的同一個型別在兩個專案裡實作的 trait 可能不同，因為兩個專案開啟的功能不同。

## 預設功能與編譯的內容

套件可以指定預設功能（default features）。`features` 列出的是另外加上的功能，沒有寫 `default-features = false` 時，預設功能一律開啟。只需要其中一部分時，關閉預設功能，再列出需要的：

```toml
time = { version = "0.3", default-features = false, features = ["formatting", "macros"] }
```

列出的要包含程式用到的每一項功能，少了 `formatting`，前面的範例就無法編譯。一項功能也可能帶起另一項：`time` 的預設功能是 `std`，而 `formatting` 本身需要 `std`，所以這個例子關閉預設功能之後，`std` 仍然會開啟。

關閉預設功能減少的是編譯的程式碼與間接的相依，適合在意編譯時間、執行檔大小，或某個間接的相依無法在目標平台編譯的情形。沒有這些需要時維持預設值，因為套件的說明文件多半以預設功能為前提，關閉之後會多遇到「找不到」的錯誤。

有些功能關閉之後沒有編譯錯誤，只是少了行為。HTTP 伺服器套件 `axum` 0.8.9 的預設功能包含 `tracing`，它負責寫出接受連線失敗的日誌。實測關閉預設功能、只列出 `http1` 與 `tokio`，再讓程式用完可以開啟的檔案數量：新的連線無法處理，日誌裡卻什麼都沒有；加回 `tracing` 之後，才印出 `accept error: Too many open files (os error 24)`。所以關閉預設功能時，要逐項查看原本開啟了哪些（列在套件的 `Cargo.toml` 裡 `[features]` 的 `default`），不能只以編譯成功為準。

同一個套件被好幾個相依使用時，Cargo 通常只編譯一份，開啟的功能是所有要求的聯集。所以自己的設定沒有列出某項功能，它仍然可能因為別的套件而開啟；程式用到了它，等那個套件不再要求時才編譯失敗。用得到的功能都寫進自己的 `Cargo.toml`，就不會依賴別人的設定。查詢是誰開啟的：

```bash
cargo tree -e features -i time
```

`-e features` 顯示功能，`-i` 後面是要追查的套件，輸出從這個套件往回列出要求它的套件。輸出裡有 `time feature "default"`，表示預設功能仍然開啟，它底下的套件就是開啟它的；`feature "std"` 底下出現 `feature "formatting"`，表示 `std` 是由 `formatting` 帶起的。

## 替自己的套件加上選用功能

自己的套件用 `[features]` 宣告選用功能。以下用 `cargo new disk-reader --lib` 建立一個函式庫，`--lib` 讓它產生 `src/lib.rs` 而不是 `src/main.rs`。`disk-reader` 讀取可用空間（為了簡短直接回傳固定的數字），另外提供一份給測試使用的假資料，放在 `fake` 功能裡：

```toml
[features]
fake = []
```

中括號裡可以列出要一起開啟的其他功能，這裡沒有。程式用 `#[cfg(feature = "fake")]` 標示只有開啟時才編譯的內容：

```rust
pub fn available_bytes() -> u64 {
    120
}

#[cfg(feature = "fake")]
pub fn fake_available_bytes() -> u64 {
    500
}
```

功能只用來增加內容，像這裡的假資料用另一個函式名稱。不要讓 `fake` 開啟時換掉 `available_bytes` 的行為：同一次建置裡只要有一個套件開啟它，每個使用 `disk-reader` 的套件得到的都是假的數字，而編譯器不會提示。

`cfg` 後面的名稱寫錯時，那一段永遠不會編譯。編譯器會與 `[features]` 的清單比對並警告：

```text
warning: unexpected `cfg` condition value: `fakee`
 --> src/lib.rs:5:7
  |
5 | #[cfg(feature = "fakee")]
  |       ^^^^^^^^^^-------
  |                 |
  |                 help: there is a expected value with a similar name: `"fake"`
```

這只是警告，程式照樣編譯，所以加上選用功能之後要確認沒有這一類警告。沒有開啟的功能，裡面的程式不會編譯，錯誤也不會被指出來；測試 `disk-reader` 自己時執行 `cargo test --all-features`，才會包含 `fake` 裡的程式。

假資料沒有寫成 `#[cfg(test)]`，因為這個編譯指示只在測試 `disk-reader` 自己時成立。另一個套件的測試要使用它時，`disk-reader` 是以一般的相依編譯的，`#[cfg(test)]` 的內容不存在。

### 選用的相依：optional 與 dep: 的寫法

某個相依只有一項功能需要時，加上 `optional = true`，沒有開啟那項功能的人就不必下載與編譯它。以下的套件只有開啟 `json` 時才使用 `serde`。`serde` 是把型別轉成 JSON 等格式時共用的套件，它的 `derive` 功能讓編譯器依欄位產生轉換用的程式：

```toml
[dependencies]
serde = { version = "1", features = ["derive"], optional = true }

[features]
json = ["dep:serde"]
```

```rust
#[cfg_attr(feature = "json", derive(serde::Serialize))]
pub struct Status {
    pub available_bytes: u64,
}
```

`dep:serde` 表示開啟 `json` 時加入 `serde` 這個相依。`cfg_attr` 在條件成立時才加上後面的編譯指示，所以沒有開啟 `json` 時，`Status` 仍然存在，只是沒有 `serde` 的轉換程式。實際輸出 JSON 還要另一個套件 `serde_json`，用法在 [serde 與一行一則訊息的連線：JSON 的讀寫、缺少的欄位與長度上限](/programming/rust/basic/08-system-and-data/serde-and-socket/)。`cargo tree` 列出目前的相依，可以確認效果：直接執行時只有套件自己，`cargo tree --features json` 才列出 `serde`。

使用 `serde` 的程式都要放在 `#[cfg(feature = "json")]` 或 `cfg_attr` 裡。漏掉一處時，只有沒開啟功能的人會得到錯誤。例如函式的參數條件直接寫 `serde::Serialize` 時，訊息還會建議加入一個已經寫在 `Cargo.toml` 的套件；漏在 `derive` 時沒有這項建議，只有第一行的錯誤：

```text
error[E0433]: cannot find module or crate `serde` in this scope
...
  = help: if you wanted to use a crate named `serde`, use `cargo add serde` to add it to your `Cargo.toml`
```

`cargo test --all-features` 開啟了全部的功能，看不到這種錯誤，所以 CI 還要執行一次 `cargo check --no-default-features`，連預設功能也關閉。

`[features]` 裡完全沒有出現 `dep:serde` 時，Cargo 會自動建立一項與相依同名的功能，使用這個套件的人要在 `features` 列出 `serde` 才會加入它。用 `dep:` 之後就沒有這項功能，使用的人只看得到 `json`，日後把 `serde` 換成別的套件時，功能的名稱不必改。

## 只在測試時使用的相依

`[dev-dependencies]` 列出測試、範例與效能量測才需要的套件，角色等同 `pubspec.yaml` 的 `dev_dependencies`。同一個套件可以在兩個段落各寫一次，測試時多開啟一些功能。以下是使用 `disk-reader` 的另一個套件，`path` 是 `disk-reader` 的資料夾，從這份 `Cargo.toml` 所在的資料夾算起：

```toml
[dependencies]
disk-reader = { path = "../disk-reader" }

[dev-dependencies]
disk-reader = { path = "../disk-reader", features = ["fake"] }
```

相依寫在 `[workspace.dependencies]` 時，測試用的那一行寫成 `disk-reader = { workspace = true, features = ["fake"] }`。

這個套件的測試可以呼叫 `disk_reader::fake_available_bytes()`。`src/main.rs` 的 `main` 誤用它時，`cargo build` 會拒絕：

```text
error[E0425]: cannot find function `fake_available_bytes` in crate `disk_reader`
...
note: found an item that was configured out
```

`cargo build` 能擋下誤用，前提是 `resolver`（Cargo 選擇相依版本、合併選用功能的規則）為 `"2"` 以上；設成 `"1"` 時，測試專用的功能在 `cargo build` 時也會開啟。2021 之後的版次，單一套件預設就符合；最外層沒有 `[package]` 的 workspace 要自己寫，見 [模組與 workspace：檔案的層級、公開範圍與拆成多個套件](/programming/rust/basic/01-basics/modules-and-workspace/)。在 workspace 的最外層建置時，另一個套件的 `[dependencies]` 開啟了 `fake`，功能一樣會合併，誤用就不會被擋下；用 `cargo build -p <套件名稱>` 分別建置每一個要發布的程式，就不會受影響。

`cargo test` 編譯測試時，`fake` 已經開啟，正式程式的誤用在這時不會被發現。所以只執行 `cargo test` 的 CI 會通過，要到建置要發布的執行檔時才失敗。`cargo build` 與 `cargo check` 不編譯測試，`fake` 不會開啟，CI 另外執行其中一個就能及早看到。執行時不要加上 `--all-targets`，它會連測試一起編譯，`fake` 又會開啟。

一支磁碟監控程式用這個方法安排測試：讀取磁碟的套件把假的實作放在 `fake` 功能，監控程式只在測試時開啟，發布的執行檔裡沒有假資料。假的實作怎麼寫，在 [測試與假物件：控制外部條件、共用狀態與偶發失敗](/programming/rust/basic/05-testing/fakes-and-flaky-tests/)。

## 宣告要求的最低 Rust 版本

`rust-version` 寫在 `[package]`，表示專案要求的最低 Rust 版本，其他資料裡常寫作 MSRV（Minimum Supported Rust Version）：

```toml
[package]
name = "disk-monitor"
version = "0.1.0"
edition = "2024"
rust-version = "1.92"
```

它有兩項作用。第一是用太舊的 Rust 編譯時，直接說明原因，而不是出現一連串找不到函式的錯誤。把它寫成目前還不存在的 1.200 來示範：

```text
error: rustc 1.101.0 is not supported by the following package:
  disk-monitor@0.1.0 requires rustc 1.200
```

第二是影響 Cargo 選擇的套件版本。套件也會宣告自己要求的 Rust 版本，2024 版次的專案會優先選擇符合的版本。這項行為需要 `resolver` 為 `"3"`，2024 版次的單一套件預設就是；最外層沒有 `[package]` 的 workspace 要自己寫，寫成 `"2"` 時不會依 `rust-version` 選擇。在 `[dependencies]` 有 `time = "0.3"` 的專案宣告 `rust-version = "1.85"`，再執行 `cargo generate-lockfile` 重新產生 `Cargo.lock`：

```text
     Locking 11 packages to highest Rust 1.85 compatible versions
      Adding time v0.3.45 (available: v0.3.55, requires Rust 1.88.0)
```

`time` 0.3.55 要求 Rust 1.88，所以選到較舊的 0.3.45。拿掉 `rust-version` 再執行一次，選到的是 0.3.55。已經存在的 `Cargo.lock` 不會因為改了 `rust-version` 就重新選擇，要執行這個指令或 `cargo update`。套件沒有選到最新版的原因會寫在這段輸出裡。`Cargo.toml` 要求的範圍裡沒有符合的版本時，例如寫 `time = "0.3.50"`，Cargo 仍然會選 0.3.55，並在輸出標出它需要的 Rust 版本。

`rust-version` 不能低於 `edition` 需要的版本。2024 版次需要 1.85，寫得更低時 Cargo 拒絕讀取 `Cargo.toml`。

## 檢查程式使用的功能是否超出宣告的版本

`rust-version` 只是宣告，編譯器不會檢查程式是否真的符合。以下的程式從開頭移除小於 10 的數字，宣告的是 1.92，使用的 `pop_front_if` 從 1.93 才有，它在開頭的元素符合條件時才取出。`while let Some(old) = ...` 表示取得到值就執行一次大括號的內容，取不到就結束；`|sample| *sample < 10` 是交給方法的條件，相當於 Dart 的 `(sample) => sample < 10`，`sample` 是指向元素的參考，前面的 `*` 取出它指向的數字。`VecDeque` 是可以從兩端增減的清單：

```rust
use std::collections::VecDeque;

fn main() {
    let mut samples = VecDeque::from([1, 2, 30]);
    while let Some(old) = samples.pop_front_if(|sample| *sample < 10) {
        println!("移除 {old}");
    }
    println!("{samples:?}");
}
```

開發機是 1.101.0，所以 `cargo run` 正常執行，`cargo test` 也會通過。發現它的是 `cargo clippy`，Rust 官方的程式碼檢查工具：

```text
warning: current MSRV (Minimum Supported Rust Version) is `1.92.0` but this item is stable since `1.93.0`
 --> src/main.rs:5:35
  |
5 |     while let Some(old) = samples.pop_front_if(|sample| *sample < 10) {
  |                                   ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
```

這是警告，CI 要因此失敗時，執行 `cargo clippy -- -D warnings`；`--` 後面的選項交給 clippy，`-D warnings` 把警告當成錯誤。clippy 檢查標準函式庫的項目，不能涵蓋全部的差異；要確定舊版真的能編譯，就在 CI 安裝那個版本，用 `cargo +1.92.0 check` 指定它再編譯一次。不要省略 `+1.92.0`：專案有〈指定開發使用的 Rust 版本：rust-toolchain.toml〉介紹的檔案時，沒有指定就會使用檔案裡的版本，檢查照樣通過，卻沒有用到 1.92。

磁碟監控程式就遇到這個情形。開發者改寫成先數出要移除的筆數，再用 `drain` 一次取出，沒有把要求提高到 1.93，因為不值得只為了一個方法提高整個專案的要求。改寫後的程式在 [集合與走訪：Vec、VecDeque、HashMap 與迭代器](/programming/rust/basic/02-types/collections-iteration/)。

Dart 在 `pubspec.yaml` 的 `environment: sdk:` 宣告最低版本，使用太新的 SDK 內容時，由分析工具以 `sdk_version_since` 提醒，分工與 `rust-version` 加上 clippy 相同。

## 決定 rust-version 的依據

`rust-version` 寫多少，取決於誰會編譯這個專案：

- **只有自己或團隊編譯的應用程式**：寫團隊成員與 CI 裡最舊的那個版本。使用者拿到的是執行檔，不需要安裝 Rust，寫得更低只會限制能使用的功能與套件版本。已經宣告較低的版本，而較新的功能有別的寫法可以取代時，維持原值也可以，磁碟監控程式就是這樣決定。
- **給別人使用的函式庫，或讓使用者以 `cargo install` 自行編譯的程式**：寫得越低，能使用它的專案越多，代價是不能使用較新的功能，也會選到較舊的相依。提高它會讓使用舊版 Rust 的人無法升級這個套件，所以當成對外的變更，寫進更新說明。
- **由固定版本的環境編譯**，例如 Linux 發行版附帶的 Rust：寫那個環境的版本，並在 CI 用它編譯。

平常由提交的 `Cargo.lock` 固定套件的版本，`rust-version` 影響的是產生與更新它的時候。沒有寫時，Cargo 依更新的人目前使用的 Rust 選擇套件；團隊成員使用不同的 Rust 時，寫出來能讓每個人更新時依同一個標準，也讓版本太舊的人立刻看到原因。

## 指定開發使用的 Rust 版本：rust-toolchain.toml

`rust-version` 說明最低要多新，不決定實際用哪一個版本編譯。要讓團隊與 CI 使用同一個版本時，在專案最外層放另一個檔案 `rust-toolchain.toml`，`channel` 填版本號：

```toml
[toolchain]
channel = "1.101.0"
```

讀取它的是 rustup，也就是安裝與切換 Rust 版本的工具。在這個資料夾或底下的資料夾執行 `cargo` 時，rustup 改用指定的版本，還沒安裝就先下載。沒有這個檔案時，使用 `rustup default` 設定的版本，每個人可能不同。團隊都用這個檔案時，`rust-version` 寫同一個版本或更低；它仍然影響 Cargo 選擇的套件版本。rustup 設成只安裝最少的元件（`minimal`）時，下載的版本不含 clippy；CI 用這種設定時，在 `[toolchain]` 加上 `components = ["clippy", "rustfmt"]`，才能執行 `cargo clippy` 與 `cargo fmt`。

`cargo +版本` 與環境變數 `RUSTUP_TOOLCHAIN` 會蓋過這個檔案。`rustup override set` 替某個資料夾指定版本，設在這個檔案所在的資料夾時也會蓋過它，設在上一層時則以檔案為準。CI 用這些方式指定了別的版本，或 Rust 不是由 rustup 安裝時，這個檔案沒有作用；用 `rustup show` 確認目前使用的版本與原因。

rustup 從目前所在的資料夾往上尋找這個檔案，與 `Cargo.toml` 的位置無關。實測把版本寫成不存在的 1.200.0：在專案的資料夾裡，連 `cargo --version` 都會嘗試下載而失敗；在上一層用 `--manifest-path` 指定 `Cargo.toml` 的路徑，執行 `cargo check --manifest-path <專案的資料夾>/Cargo.toml`，則使用 `rustup default` 設定的 1.101.0 編譯成功，沒有任何提示。CI 或腳本從別的資料夾建置時，要先切換到專案的資料夾，才會用到指定的版本。

指定的版本也要有人更新，否則專案會一直停在舊的版本，收不到編譯器的修正。只有自己開發、想隨時使用新版本時，不需要這個檔案。
