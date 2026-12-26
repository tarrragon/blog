---
title: "用 Drop 歸還資源：離開函式的路徑、不會執行的情形與歸還失敗"
date: 2026-12-26
description: "說明 Rust 怎麼用 Drop 讓檔案、名額與鎖在函式的每一條離開路徑上都歸還，panic、Ctrl+C 與直接結束程式時會不會執行，let _ 為什麼會立刻釋放，以及歸還失敗時怎麼讓呼叫端知道"
weight: 1
tags: ["rust", "ownership", "resource-management", "dart"]
---

程式取得的檔案、連線名額與鎖，用完都要歸還，而函式可能提早 `return`、用 `?` 回傳錯誤，或在執行到一半時 panic。本篇說明怎麼用 `Drop` 讓函式不論從哪一條路徑離開都歸還資源、`panic` 與直接結束程式時 `Drop` 會不會執行、`let _` 造成的立刻釋放、`drop` 不能回報錯誤時的做法，以及依歸還動作的性質選擇寫法。對照的對象是 Dart 的 `try`／`finally` 與 `Finalizer`。好幾項資源之間的歸還順序，在 [Rust 的釋放順序：變數、欄位、閉包捕捉的值與兩個案例](/programming/rust/advanced/release-order/)。

擁有者離開作用範圍時釋放值，是本篇的前提，基礎的說明在 [所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數](/programming/rust/basic/03-ownership/move-copy-clone/)。範例都是完整的程式，可以整段貼進 `src/main.rs` 執行。輸出取自 rustc 1.101.0，省略 panic 寫到標準錯誤輸出的訊息。

## 把歸還寫進 Drop

`Drop` 是標準函式庫的 trait。型別實作它之後，編譯器會在值釋放的位置安排呼叫它的 `drop` 方法。把一項資源包進自己的型別，並把歸還的動作寫在 `drop` 裡，取得資源的函式就不必在每一條離開的路徑各寫一次。這種由值的存在期間管理資源的做法稱為 RAII（resource acquisition is initialization）：

```rust
use std::fs;
use std::io;
use std::path::PathBuf;

struct TempFile(PathBuf);

impl TempFile {
    fn create(path: PathBuf) -> io::Result<Self> {
        fs::write(&path, "")?;
        Ok(Self(path))
    }
}

impl Drop for TempFile {
    fn drop(&mut self) {
        // drop 不能回傳錯誤，刪除失敗時只能忽略或記錄
        let _ = fs::remove_file(&self.0);
        println!("刪除暫存檔");
    }
}

fn export(source: &str) -> io::Result<u64> {
    let temp = TempFile::create(std::env::temp_dir().join("export-demo.tmp"))?;
    println!("暫存檔存在：{}", temp.0.exists());
    let copied = fs::copy(source, &temp.0)?;
    println!("複製完成");
    Ok(copied)
}

fn main() {
    println!("失敗：{}", export("/no/such/file").is_err());
    println!("暫存檔存在：{}", std::env::temp_dir().join("export-demo.tmp").exists());
}
```

```text
暫存檔存在：true
刪除暫存檔
失敗：true
暫存檔存在：false
```

`struct TempFile(PathBuf)` 的欄位沒有名稱，用 `.0` 讀取第一個欄位。來源檔案不存在，`fs::copy(...)?` 讓 `export` 提早回傳錯誤，沒有印出「複製完成」，暫存檔仍然刪除了。之後在 `export` 裡增加另一個可能失敗的步驟時，也不必修改歸還的程式。

資源要在取得之後立刻包起來。`create` 先建立檔案再包成 `TempFile`，兩者之間沒有其他可能失敗的步驟；中間若還有一步會用 `?` 離開，那一步失敗時檔案已經存在，卻還沒有任何值負責刪除它。

## panic 與直接結束程式時的 Drop

執行緒 panic 時，預設會依序釋放它已經建立的值，`Drop` 照常執行。直接結束程式時則不會：

```rust
use std::thread;

struct Slot;

impl Drop for Slot {
    fn drop(&mut self) {
        println!("歸還名額");
    }
}

fn main() {
    let worker = thread::spawn(|| {
        let _slot = Slot;
        panic!("處理失敗");
    });
    println!("執行緒失敗：{}", worker.join().is_err());

    let _slot = Slot;
    println!("直接結束程式");
    std::process::exit(0);
}
```

```text
歸還名額
執行緒失敗：true
直接結束程式
```

執行緒裡的 `_slot` 在 panic 之後歸還名額，`main` 裡的 `_slot` 沒有。`std::process::exit` 立刻結束程式，不釋放任何值。其他不執行 `Drop` 的情形如下：

- **程式收到結束訊號而沒有處理**：在終端機按 Ctrl+C，或系統要求程式結束而送出 SIGTERM 時，預設都會直接結束程式。用執行緒的程式怎麼接收，在 [用執行緒的程式接收 Ctrl+C 與 SIGTERM：交給主執行緒關閉、處理函式的限制與第二次 Ctrl+C](/programming/rust/advanced/stop-signals-in-threads/)；`async` 程式的寫法與容器裡的例外，在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)。
- **程式被系統強制結束**，例如記憶體不足時。
- **`main` 結束時還在執行的其他執行緒**：它們直接中止，手上的值不會釋放。
- **專案設定檔 `Cargo.toml` 指定 `panic = "abort"`**：panic 會直接結束程式。

`Drop` 因此適合歸還程式執行期間使用的資源，不能當成一定會執行的收尾。程式結束之後會留在磁碟上的檔案，由程式在下次啟動時檢查並清除。

## let _ 造成的立刻釋放

有些值取得之後不會再讀取，只需要它存在，例如代表「已經鎖定」的值。變數名稱以底線開頭，編譯器就不會警告沒有使用；只寫一個底線時，意思不同：

```rust
struct Named(&'static str);

impl Drop for Named {
    fn drop(&mut self) {
        println!("釋放 {}", self.0);
    }
}

fn acquire() -> Named {
    println!("取得鎖");
    Named("鎖")
}

fn main() {
    {
        let _lock = acquire();
        println!("工作一");
    }
    {
        let _ = acquire();
        println!("工作二");
    }
}
```

```text
取得鎖
工作一
釋放 鎖
取得鎖
釋放 鎖
工作二
```

`_lock` 是一個變數，持有值直到大括號結尾。`_` 不是變數，不持有值，所以 `acquire()` 的結果在那一行就釋放，工作二執行時已經沒有鎖。標準函式庫的 `Mutex` 鎖定之後寫成 `let _ =` 時，編譯器會回報錯誤；自己宣告的型別、檔案與其他套件的型別預設沒有這項檢查，程式能編譯而且沒有警告。在 `src/main.rs` 開頭加上 `#![warn(let_underscore_drop)]`，編譯器就會對實作了 `Drop` 的型別提出警告。

## drop 不能回報錯誤時的做法

`drop` 沒有回傳值，歸還失敗時不能用 `?` 交給呼叫端。在 `drop` 裡 panic 也不合適：值若是因為另一個 panic 而釋放，第二次 panic 會直接結束整支程式。

歸還失敗需要處理時，另外提供一個取得 `self`、會回傳 `Result` 的方法，由呼叫端在成功的路徑上呼叫。以下的 `Draft` 先把內容寫進暫存檔，`save` 全部成功才改名成正式的檔案：

```rust
use std::fs::{self, File};
use std::io::{self, BufWriter, Write};
use std::path::{Path, PathBuf};

struct Draft {
    temp: PathBuf,
    writer: BufWriter<File>,
    is_saved: bool,
}

impl Draft {
    fn create(temp: PathBuf) -> io::Result<Self> {
        let writer = BufWriter::new(File::create(&temp)?);
        Ok(Self {
            temp,
            writer,
            is_saved: false,
        })
    }

    fn save(mut self, target: &Path) -> io::Result<()> {
        self.writer.flush()?;
        fs::rename(&self.temp, target)?;
        self.is_saved = true;
        Ok(())
    }
}

impl Drop for Draft {
    fn drop(&mut self) {
        // save 成功之後 drop 仍然會執行，這時暫存檔已經改名
        if self.is_saved {
            return;
        }
        if let Err(error) = fs::remove_file(&self.temp) {
            eprintln!("暫存檔刪除失敗：{error}");
        }
    }
}

fn main() -> io::Result<()> {
    let folder = std::env::temp_dir();
    let temp = folder.join("draft-demo.tmp");
    let target = folder.join("draft-demo.txt");

    let mut draft = Draft::create(temp.clone())?;
    draft.writer.write_all(b"new")?;
    draft.save(&target)?;
    println!("正式檔案：{}", fs::read_to_string(&target)?);

    let draft = Draft::create(temp.clone())?;
    let result = draft.save(Path::new("/no/such/folder/file"));
    println!("改名失敗：{}", result.is_err());
    println!("暫存檔存在：{}", temp.exists());
    Ok(())
}
```

```text
正式檔案：new
改名失敗：true
暫存檔存在：false
```

`save` 取得 `self`，回傳之前 `self` 離開作用範圍，所以不論成功或失敗，`drop` 都會接著執行。`drop` 要分得出資源是否已經處理過，這裡用 `is_saved` 記錄；沒有這項記錄時，成功之後 `drop` 會再刪除一次已經不存在的暫存檔。沒有呼叫 `save`、`save` 失敗，或寫入途中 panic 時，`is_saved` 是 `false`，暫存檔就會刪除。

`BufWriter` 把內容累積在記憶體裡，釋放時才寫出剩下的部分，而這時的寫入錯誤會被略過。`save` 因此先呼叫 `flush` 並檢查結果；少了這一步，磁碟已滿時 `save` 仍然會成功，正式的檔案卻不完整。

型別實作了 `Drop` 之後，程式不能把它的欄位移出來，`save` 裡直接取走 `self.writer` 會得到 E0509，因為 `drop` 還要使用這個值。需要取走時，欄位寫成 `Option`，再用 `take` 取出；`drop` 看到 `None` 就知道已經處理過，不必另外記錄。

## Dart 的 finally 與 Finalizer

Dart 用 `try`／`finally` 確保函式離開時執行歸還的程式，或由使用這個物件的程式自己呼叫 `close`、`dispose`。`finally` 寫在使用資源的每一個位置，漏寫時程式能編譯也能執行；`Drop` 寫在資源的型別上，使用這個型別的程式不必另外呼叫。

`Finalizer` 可以在物件被回收之後執行一段程式，看起來接近 `Drop`，但執行的時機由垃圾回收決定，也不保證會執行，不適合歸還名額或鎖。Rust 的值在哪一行釋放是固定的，所以程式可以用 `Drop` 歸還名額與鎖。

## 依歸還動作的性質選擇寫法

選擇的依據是資源是否已經有型別負責歸還、歸還是否可能失敗，以及歸還是否要等待其他執行緒：

- **資源已經有型別負責歸還**：欄位釋放時那個型別自己會歸還，例如 `File` 與 `MutexGuard`，外層的型別不必另外實作 `Drop`。
- **歸還不會失敗，或失敗時沒有可做的事**：寫在 `Drop` 就涵蓋每一條離開的路徑。名額、鎖、暫存檔屬於這一類；暫存檔刪除失敗時檔案會留在磁碟上，在 `drop` 裡寫進日誌，之後才查得到。
- **歸還失敗代表工作沒有完成**：只寫在 `Drop` 時呼叫端收不到錯誤，會把失敗當成成功，所以要另外提供回傳 `Result` 的方法。把內容寫進檔案屬於這一類。
- **歸還要等待其他執行緒**：`drop` 可以等待，但呼叫的人從程式碼看不出那裡會停下來。寫成明確的方法並設時間上限比較清楚，做法在 [多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒](/programming/rust/advanced/graceful-shutdown-condvar/)。
