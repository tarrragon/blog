---
title: "Cargo 與專案結構：建立、執行、測試與加入套件"
date: 2026-12-25
description: "說明 Cargo 專案的組成：設定檔與鎖定檔、原始碼的入口與拆檔、檢查與建置的差別、測試的位置，以及套件版本的寫法，並對照 pubspec.yaml、import 與 Dart 的 test 資料夾"
weight: 1
tags: ["rust", "cargo", "dart"]
---

這篇說明一個 Rust 專案由哪些檔案組成，以及 Cargo 用哪些指令操作它：建立專案、執行程式、只檢查不產生執行檔、建置發布用的版本、把程式拆成多個檔案、執行測試、加入別人寫的套件，以及打開陌生的專案時，從檔案的有無判斷它產生什麼、入口在哪裡。對照的對象是 Dart 的 `pubspec.yaml`、`import` 與 `test/`。範例的輸出取自 Cargo 1.101.0；安裝 Rust 的步驟在 [Rust 官方的安裝頁](https://www.rust-lang.org/tools/install)。

## 新專案的檔案與入口函式

Cargo 是 Rust 官方的專案工具，負責呼叫編譯器 `rustc`、下載套件與執行測試。`cargo new` 建立一個新專案，後面的引數是專案名稱，也是新資料夾的名稱：

```bash
cargo new disk_report
```

新資料夾裡有設定檔 `Cargo.toml` 與程式的入口 `src/main.rs`。所在位置還不屬於任何 Git 儲存庫時，Cargo 會一併建立儲存庫與 `.gitignore`；在既有的儲存庫裡建立時兩者都不會產生，要自己把編譯產物的資料夾 `target/` 加進 `.gitignore`。`Cargo.toml` 的內容如下：

```toml
[package]
name = "disk_report"
version = "0.1.0"
edition = "2024"

[dependencies]
```

`Cargo.toml` 的角色等同 `pubspec.yaml`：`[package]` 寫專案本身的資料，`[dependencies]` 列出用到的套件。`edition` 是 Rust 語言規則的版次。Rust 每隔幾年推出一個新的版次，會影響舊程式的調整都集中在新版次裡；編譯器依這個欄位決定用哪一版的規則讀這個專案，所以升級編譯器之後，寫著舊版次的專案仍然能編譯。`cargo new` 填入的是當時最新的版次，新專案維持這個值即可；接手舊專案時，從這個欄位看得出它的程式碼為什麼有些寫法跟新教材不同。

`src/main.rs` 是程式的入口，`fn main()` 是執行時第一個被呼叫的函式：

```rust
fn main() {
    println!("Hello, world!");
}
```

`fn` 宣告函式，`println!` 印出一行文字。名稱結尾的驚嘆號代表它是巨集（macro）：編譯時會先展開成一段程式碼，因此編譯器能檢查格式字串與後面的引數是否對得上。使用時把它當成函式即可。

## 執行、檢查與建置

`cargo run` 先編譯再執行。在專案資料夾裡執行它，輸出分成 Cargo 的進度與程式自己印的內容：

```text
   Compiling disk_report v0.1.0 (...)
    Finished `dev` profile [unoptimized + debuginfo] target(s) in 0.17s
     Running `target/debug/disk_report`
Hello, world!
```

`Running` 那一行是編譯出來的執行檔的路徑。Rust 編譯成目標平台的機器碼，執行檔可以直接執行，執行的電腦不需要安裝 Rust。編譯的產物都放在 `target/`，這個資料夾不必提交。Cargo 依檔案的修改時間判斷要不要重新編譯，好幾份原始碼共用一個 `target/`，或在 Docker 裡保留它時，可能建置成功而執行檔是舊的，成因與避免的寫法在 [共用 target 資料夾時的舊執行檔：Cargo 依修改時間判斷、Docker 的快取與避免的寫法](/programming/rust/advanced/stale-binary-shared-target/)。

`cargo check` 與 `cargo build` 都會讓編譯器讀過一遍程式碼，差別是產出：

| 指令                    | 產出                                       | 適合的時機                 |
| ----------------------- | ------------------------------------------ | -------------------------- |
| `cargo check`           | 只有錯誤與警告，沒有執行檔                 | 寫程式的途中，快速找出錯誤 |
| `cargo build`           | `target/debug/` 底下的執行檔，沒有做最佳化 | 開發時要執行或除錯         |
| `cargo build --release` | `target/release/` 底下做過最佳化的執行檔   | 發布，或量測效能           |

`cargo check` 省略產生機器碼的步驟，程式越大，省下的時間越明顯。Rust 的編譯器在編譯時指出許多錯誤，寫程式的人改完一段就執行 `cargo check`，不必等執行檔產生就看得到這些錯誤。少數錯誤要到產生機器碼時才會發現，所以能否編譯仍以 `cargo build` 的結果為準。

`cargo run` 與 `cargo build` 產生的開發版沒有最佳化，換來較短的編譯時間與完整的除錯資訊。這也表示在開發版量到的速度不能代表程式發布後的速度；要比較效能時，兩邊都用 `--release` 建置。Flutter 的 debug 與 release 模式有同樣的分別。

## 把程式拆成多個檔案

除了入口檔 `src/main.rs`，Rust 的原始檔要在另一個檔案裡用 `mod` 宣告，才會成為程式的一部分。以下把換算容量的函式放進 `src/disk_space.rs`：

```rust
pub fn format_gigabytes(bytes: u64) -> String {
    format!("{:.1} GB", bytes as f64 / 1_000_000_000.0)
}
```

參數寫成 `名稱: 型別`，順序與 Dart 相反；`->` 後面是回傳型別。`u64` 是不帶正負號的 64 位元整數，`bytes as f64` 把它轉成浮點數再做除法。`format!` 的格式與 `println!` 相同，結果是一個 `String`；大括號是引數填入的位置，`{:.1}` 表示保留一位小數。函式最後一行沒有分號時，那一行的值就是回傳值；多寫分號時的錯誤在 [變數與運算式：let、mut、遮蔽、區塊的值與整數型別](/programming/rust/basic/01-basics/variables-and-expressions/)。

`src/main.rs` 宣告這個模組（module），再用 `::` 取用裡面的函式：

```rust
mod disk_space;

fn main() {
    println!("{}", disk_space::format_gigabytes(4_800_000_000));
}
```

執行結果是 `4.8 GB`。拿掉 `mod disk_space;` 這一行時，檔案雖然還在 `src/` 裡，編譯器卻找不到它：

```text
error[E0433]: cannot find module or crate `disk_space` in this scope
 --> src/main.rs:4:20
  |
4 |     println!("{}", disk_space::format_gigabytes(4_800_000_000));
  |                    ^^^^^^^^^^ use of unresolved module or unlinked crate `disk_space`
  |
help: to make use of source file src/disk_space.rs, use `mod disk_space` in this file to declare the module
```

方括號裡的 `E0433` 是錯誤代碼，同一類錯誤共用一個代碼。執行 `rustc --explain E0433` 會印出這一類錯誤的說明與範例，換成其他代碼也一樣。

Dart 用 `import` 指出檔案的路徑，每個要用到它的檔案各寫一次。Rust 的 `mod` 只宣告一次，本例寫在 `main.rs`，整個程式因此組成一棵以 `main.rs` 為根的樹。其他檔案要使用這個模組時不再寫 `mod`，用從根開始的路徑 `crate::disk_space::format_gigabytes` 取用。沒有被宣告的檔案不會編譯，裡面有錯誤也不會被指出來。

函式前面的 `pub` 表示模組外面可以使用它。沒有寫 `pub` 的函式與型別，只有同一個模組與它底下的模組能用。這個角色接近 Dart 以底線開頭的名稱，差別是 Rust 以模組為界，而且預設就是不公開。

錯誤訊息裡的 crate 是 Rust 一次編譯的單位：一支程式是一個 crate，一個套件提供的函式庫也是一個 crate。`mod` 分出來的檔案都屬於同一個 crate。模組底下再分模組、公開範圍的其他寫法，以及拆成多個套件，在 [模組與 workspace：檔案的層級、公開範圍與拆成多個套件](/programming/rust/basic/01-basics/modules-and-workspace/)。

## 測試的位置與執行方式

Rust 的單元測試通常寫在被測程式的同一個檔案。以下接在 `src/disk_space.rs` 的函式後面：

```rust
#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn shows_one_decimal() {
        assert_eq!(format_gigabytes(4_800_000_000), "4.8 GB");
    }
}
```

`#[...]` 是編譯指示（attribute），寫在函式、型別或模組的宣告前面，指定編譯器怎麼處理那個宣告，寫的位置與 Dart 的 `@override` 相同。`#[test]` 標記一個函式是測試；`#[cfg(test)]` 表示只有執行測試時才編譯這個模組，因此測試的程式碼不會進入發布的執行檔。`use super::*;` 匯入上一層模組的全部名稱，也就是這個檔案裡被測的函式。`mod` 後面接大括號時，模組的內容直接寫在同一個檔案裡。`assert_eq!` 比較兩個引數，不相等時測試失敗，角色等同 Dart 的 `expect`。

`cargo test` 編譯並執行所有測試，節錄如下：

```text
running 1 test
test disk_space::tests::shows_one_decimal ... ok

test result: ok. 1 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.00s
```

測試模組位於被測程式的底下，所以也能呼叫沒有寫 `pub` 的函式。只透過公開的函式與型別測試時，測試放在專案根目錄的 `tests/`，位置與 Dart 的 `test/` 相近。放在 `tests/` 的測試能呼叫的函式，只有函式庫的入口檔 `src/lib.rs` 公開的那些。這個範例只有 `src/main.rs`，`tests/` 裡的測試只能啟動整支執行檔、檢查它的輸出；被測的函式位於 `src/lib.rs` 時，`tests/` 裡的測試才能呼叫它。結果取決於時間或磁碟的程式怎麼測試，在 [測試與假物件：控制外部條件、共用狀態與偶發失敗](/programming/rust/basic/05-testing/fakes-and-flaky-tests/)。

## 加入套件與版本範圍

`cargo add` 把套件寫進 `Cargo.toml`，下一次編譯時下載。引數是套件在 [crates.io](https://crates.io/) 上的名稱，這裡用處理日期時間的 `time` 示範：

```bash
cargo add time
```

`crates.io` 是 Rust 的公開套件庫，角色等同 pub.dev。加入之後，`[dependencies]` 多一行套件名稱與當時的版本。版本寫的是可以接受的範圍：`time = "0.3"` 接受 0.3 系列裡的任何版本，不接受 0.4，與 Dart 的 `^0.3.0` 相同，只是 Cargo 把 `^` 當成預設，所以省略不寫。`cargo add` 寫入的版本比較完整，例如 `"0.3.5"` 表示 0.3.5 以上、未滿 0.4。

程式裡用套件名稱開頭的路徑取用它的內容，例如 `time::Duration`；檔案開頭寫了 `use time::Duration;` 之後，可以只寫 `Duration`。加入的套件不需要 `mod` 宣告，`mod` 只用來宣告自己專案裡的檔案。套件裝了卻找不到某個模組或函式時，原因多半是選用功能沒有開啟，見 [Cargo.toml 的相依設定：選用功能、測試專用的相依與要求的 Rust 版本](/programming/rust/basic/01-basics/cargo-dependencies/)。

`Cargo.lock` 記錄這一次實際選用的版本，角色等同 `pubspec.lock`，由 Cargo 產生與更新。開發應用程式時，`Cargo.lock` 要一起提交，其他人與 CI 編譯時才會用到相同的版本。`cargo update` 在 `Cargo.toml` 允許的範圍內重新選定版本，並改寫 `Cargo.lock`。

## 從檔案判斷專案的種類與入口

打開一個陌生的 Rust 專案時，從檔案的有無看得出它產生什麼、該從哪裡讀起：

| 看到的內容                         | 代表的意思                                                                                                                                |
| ---------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| `src/main.rs`                      | 專案會產生執行檔，從這個檔案的 `main` 開始讀                                                                                              |
| `src/bin/` 底下的 `.rs` 檔         | 每個檔案各產生一個執行檔，用 `cargo run --bin 檔名` 指定要執行哪一個，檔名不含 `.rs`                                                      |
| `src/lib.rs`                       | 專案會產生給其他程式使用的函式庫，從這個檔案開始讀                                                                                        |
| 兩個檔案都有                       | 專案同時產生執行檔與函式庫，常見的做法是功能寫在函式庫，`main.rs` 只負責啟動                                                              |
| `Cargo.toml` 裡有 `[workspace]` 段 | 一個資料夾裡有好幾個套件，共用 `Cargo.lock` 與 `target/`；`members` 列出各套件的資料夾，每個資料夾再依有無 `main.rs` 與 `lib.rs` 判斷入口 |

怎麼把幾個相關的值組成一個型別，並替它加上方法，寫在 [struct 與 impl：欄位、方法與自動產生的行為](/programming/rust/basic/02-types/struct-impl/)。
