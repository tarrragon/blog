---
title: "多個執行緒共用同一份資料：Arc 與 Mutex"
date: 2026-12-25
description: "說明 Rust 用 Arc 讓多個執行緒共同持有一份資料、用 Mutex 讓它們輪流修改，以及鎖在什麼時候解開、什麼情形會造成死結、持有鎖的執行緒 panic 之後怎麼處理，並比較共用資料與 channel 各自適合的條件"
weight: 4
tags: ["rust", "concurrency", "mutex", "dart"]
---

好幾個執行緒要讀取或修改同一份資料時，Rust 把「誰持有」與「誰可以修改」分成兩個型別處理。本篇說明 `Arc` 的共同持有與讀取限制、`Mutex` 的輪流修改、`Sync` 排除的型別、鎖解開的時機、重複鎖定與死結、持有鎖時發生 panic 的後果、縮短持有時間的寫法與界線，以及共用資料與 channel 的選擇依據。案例取自一支磁碟監控程式接收檔案變動通知的程式碼，對照的對象是 Dart 的 isolate。資料交給執行緒的條件 `Send` 與 `'static` 在 [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/)。

讀多寫少時使用的 `RwLock` 與 `async` 的鎖不在本篇範圍；等待資料符合某個條件的 `Condvar` 在 [多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒](/programming/rust/advanced/graceful-shutdown-condvar/)。除了標明取自磁碟監控程式的片段，範例都是完整的程式，可以整段貼進 `src/main.rs`；示範編譯錯誤的範例，貼上之後得到的是文中列出的錯誤。輸出取自 rustc 1.101.0，錯誤訊息只節錄正文用到的部分。

## Arc：讓多個執行緒共同持有一個值

一個值只有一個擁有者，移進執行緒之後，原本的執行緒就不能再使用它。`Arc`（atomically reference counted）讓好幾個執行緒各自擁有一個 `Arc`，這些 `Arc` 指向同一個值。每一個 `Arc` 稱為這個值的一個持有者，同一個執行緒有兩個 `Arc` 時也算兩個。`Arc` 用一個計數記錄目前有幾個持有者，好幾個執行緒可以同時修改這個計數：

```rust
use std::sync::Arc;
use std::thread;

fn main() {
    let ignored = Arc::new(vec![String::from("/tmp"), String::from("/dev")]);
    let shared = Arc::clone(&ignored);
    println!("持有者 {}", Arc::strong_count(&ignored));
    let worker = thread::spawn(move || shared.contains(&String::from("/tmp")));
    println!("略過 /tmp：{}", worker.join().unwrap());
    println!("持有者 {}", Arc::strong_count(&ignored));
    println!("{ignored:?}");
}
```

```text
持有者 2
略過 /tmp：true
持有者 1
["/tmp", "/dev"]
```

`Arc::clone` 只把計數加一，並產生另一個指向同一份內容的 `Arc`，清單本身沒有複製，所以成本與清單的長度無關。執行緒結束時釋放它的 `shared`，計數減一；計數歸零時才釋放內容。`Arc<Vec<String>>` 可以直接呼叫 `Vec` 的方法，寫法與持有 `Vec` 時相同。

`ignored.clone()` 的結果與 `Arc::clone(&ignored)` 相同。寫成後一種時，讀程式的人不必查 `ignored` 的型別，就知道這裡沒有複製內容。

## Arc 的讀取限制

持有者可能不只一個，所以程式經由 `Arc` 取得的是共享參考 `&T`，不能用它修改內容：

```rust
use std::sync::Arc;
use std::thread;

fn main() {
    let changed = Arc::new(Vec::new());
    let received = Arc::clone(&changed);
    let worker = thread::spawn(move || {
        received.push(String::from("/data/a"));
    });
    worker.join().unwrap();
    println!("{changed:?}");
}
```

```text
error[E0596]: cannot borrow data in an `Arc` as mutable
 --> src/main.rs:8:9
  |
8 |         received.push(String::from("/data/a"));
  |         ^^^^^^^^ cannot borrow as mutable
```

`push` 需要 `&mut`，而可變參考存在時不能有其他參考同時使用。編譯器無法從程式碼看出兩個執行緒什麼時候讀寫，這項限制因此要在執行時由鎖來維持。內容建立之後不再改變時，例如啟動時讀入的設定，只用 `Arc` 就夠了。

## Mutex：一次只讓一個執行緒使用

`Mutex`（mutual exclusion，互斥鎖）把資料包在裡面，使用之前要先鎖定，同一時間只有一個執行緒鎖得到：

```rust
use std::sync::{Arc, Mutex};
use std::thread;

fn main() {
    let changed = Arc::new(Mutex::new(Vec::new()));
    let received = Arc::clone(&changed);
    let worker = thread::spawn(move || {
        received.lock().unwrap().push(String::from("/data/a"));
    });
    changed.lock().unwrap().push(String::from("/data/b"));
    worker.join().unwrap();
    println!("共 {} 筆", changed.lock().unwrap().len());
}
```

輸出是 `共 2 筆`。`lock` 在其他執行緒持有鎖時等待，取得之後回傳 `Result`，`unwrap` 取出裡面的 `MutexGuard`。`MutexGuard` 代表這一次鎖定，可以像 `&mut Vec<String>` 一樣使用。先前有執行緒持有鎖時 panic，`lock` 才會回傳 `Err`，處理方式在〈持有鎖時發生 panic 的處理〉。

`Arc` 讓兩個執行緒都持有同一個 `Mutex`，`Mutex` 讓它們輪流使用裡面的清單。`changed` 沒有宣告成 `mut` 也能修改內容，這種經由共享參考修改內容的設計稱為內部可變性（interior mutability）。使用 `Mutex` 時，執行緒取得鎖之後才可以修改。

資料放在 `Mutex` 裡面，沒有鎖定就拿不到，所以不會漏掉鎖定。Go 的 `sync.Mutex` 與它保護的資料則是兩個分開的變數，忘記先鎖定就讀寫資料時，程式照樣能編譯。

## Sync：可以由多個執行緒同時參考的型別

`Sync` 表示好幾個執行緒可以同時持有同一個值的共享參考。`RefCell` 沒有實作它：`RefCell` 也讓程式經由共享參考修改內容，但只為單一執行緒設計，用法在 [內部可變性：用 Cell 與 RefCell 在 &self 的方法裡修改欄位](/programming/rust/basic/03-ownership/interior-mutability/)。把前一個範例的 `Mutex` 換成 `RefCell` 時，程式不能編譯：

```rust
use std::cell::RefCell;
use std::sync::Arc;
use std::thread;

fn main() {
    let changed = Arc::new(RefCell::new(Vec::new()));
    let received = Arc::clone(&changed);
    let worker = thread::spawn(move || {
        received.borrow_mut().push(String::from("/data/a"));
    });
    worker.join().unwrap();
    println!("{changed:?}");
}
```

```text
error[E0277]: `RefCell<Vec<String>>` cannot be shared between threads safely
   |
   = help: the trait `Sync` is not implemented for `RefCell<Vec<String>>`
   = note: if you want to do aliasing and mutation between multiple threads, use `std::sync::RwLock` instead
   = note: required for `Arc<RefCell<Vec<String>>>` to implement `Send`
```

把 `RefCell` 換回 `Mutex`、`borrow_mut()` 換回 `lock().unwrap()`，就能編譯。編譯器提示的 `RwLock` 也可以，它允許好幾個執行緒同時讀取。

`Sync` 與 `Send` 一樣，由編譯器依欄位自動判斷。`Arc` 讓好幾個執行緒指向同一個值，所以裡面的型別要同時符合 `Send` 與 `Sync`，`Arc` 才能交給另一個執行緒。訊息寫 `cannot be shared` 時，不符合的是 `Sync`；`Send` 不符合時，訊息寫的是 `cannot be sent`。`Mutex` 保證一次只有一個執行緒使用內容，因此內容只要符合 `Send`，`Mutex` 就符合 `Sync`。

## 鎖解開的時機

`MutexGuard` 釋放時自動解鎖，`Mutex` 沒有另外的解鎖方法。`MutexGuard` 存進變數時，鎖持續到變數離開作用範圍；一般的敘述裡沒有存進變數時，鎖在那一行結束就解開：

```rust
use std::sync::Mutex;

fn main() {
    let changed = Mutex::new(vec![String::from("/data/a")]);

    let mut list = changed.lock().unwrap();
    list.push(String::from("/data/b"));
    println!("持有鎖時 {}", changed.try_lock().is_err());
    drop(list);
    println!("解鎖之後 {}", changed.try_lock().is_ok());

    changed.lock().unwrap().push(String::from("/data/c"));
    println!("這一行結束就解鎖 {}", changed.try_lock().is_ok());
}
```

```text
持有鎖時 true
解鎖之後 true
這一行結束就解鎖 true
```

`try_lock` 嘗試鎖定，鎖不到時立刻回傳 `Err`，不等待，所以這裡用它檢查鎖的狀態。`drop(list)` 提早釋放，之後的程式就不再持有鎖。提早 `return` 或用 `?` 離開函式時同樣會釋放，不會漏掉解鎖。

直接在 `match`、`if let`、`while let` 或 `for` 的開頭鎖定時，鎖會持續得比較久，因為開頭產生而沒有存進變數的 `MutexGuard`，要到分支或迴圈的內容做完才釋放。`match changed.lock().unwrap().pop() { ... }` 在每個分支裡都仍然持有鎖，即使分支已經用不到清單。先寫 `let last = changed.lock().unwrap().pop();`，再對 `last` 使用 `match`，鎖在第一行結束就解開。

## 重複鎖定與死結

同一個執行緒持有鎖時又對同一個 `Mutex` 呼叫 `lock`，[標準函式庫的文件](https://doc.rust-lang.org/std/sync/struct.Mutex.html#method.lock)保證第二次呼叫不會回傳，但沒有規定是一直等待還是 panic。以下的寫法都會重複鎖定：

- **同一個敘述裡寫兩次 `lock`**：`println!("{} {}", list.lock().unwrap().len(), list.lock().unwrap().capacity());` 的第一個 `MutexGuard` 要到整個敘述結束才釋放。
- **在 `match` 或 `for` 的內容裡再鎖定一次**：開頭取得的鎖還沒解開。
- **持有鎖時呼叫另一個也會鎖定它的函式**：從呼叫的那一行看不出來。

先把需要的值存進變數，解鎖之後再做下一步，或在同一次鎖定裡做完，就不會重複鎖定。

兩個執行緒以相反的順序鎖定兩個 `Mutex` 時，也可能互相等待對方解鎖，這種情形稱為死結（deadlock）；所有執行緒都依相同的順序鎖定時，就不會因此互相等待。編譯器排除了資料競爭，也就是未經協調的同時讀寫，不檢查死結。

## 持有鎖時發生 panic 的處理

執行緒在持有鎖的期間 panic 時，資料可能只改到一半。`Mutex` 會留下記號，之後的 `lock` 都回傳 `Err`，直到程式呼叫 `clear_poison` 清除記號。標準函式庫把這種狀態稱為 poisoned：

```rust
use std::sync::{Arc, Mutex, PoisonError};
use std::thread;

fn main() {
    let changed = Arc::new(Mutex::new(vec![String::from("/data/a")]));
    let received = Arc::clone(&changed);
    let worker = thread::spawn(move || {
        let _list = received.lock().unwrap();
        panic!("處理失敗");
    });
    println!("執行緒失敗：{}", worker.join().is_err());
    println!("鎖住時得到錯誤：{}", changed.lock().is_err());
    let list = changed.lock().unwrap_or_else(PoisonError::into_inner);
    println!("內容仍可取得 {list:?}");
}
```

```text
執行緒失敗：true
鎖住時得到錯誤：true
內容仍可取得 ["/data/a"]
```

範例裡的 `_list` 仍然是變數，會持有鎖直到離開作用範圍；名稱開頭的底線只讓編譯器不警告它沒有使用。

`lock().unwrap()` 在這種狀態下讓目前的執行緒也 panic，錯誤會擴散到每一個使用這份資料的執行緒；這時的訊息含有 `PoisonError`，起因是更早 panic 的那個執行緒。這個 `Err` 裡仍然帶著 `MutexGuard`，`unwrap_or_else(PoisonError::into_inner)` 把它取出來，略過記號照常使用內容。選擇的依據是資料改到一半時還能不能使用：好幾個欄位必須一起更新、只更新一部分就互相矛盾時，用 `unwrap` 讓目前的執行緒停下來；每次修改都是完整的一步，例如在清單加入一筆，照常使用不會讀到矛盾的內容。

## 縮短持有鎖的時間

持有鎖的期間，要使用同一份資料的其他執行緒都在等待，所以讀取檔案、傳送網路要求這類耗時的工作放在解鎖之後。要處理全部內容時，可以先把整份資料取走，在原處留下一份空的，解鎖之後再處理：

```rust
use std::collections::HashMap;
use std::sync::{Arc, Mutex};
use std::thread;

fn main() {
    let pending = Arc::new(Mutex::new(HashMap::new()));
    let received = Arc::clone(&pending);
    let worker = thread::spawn(move || {
        for (path, kind) in [("/a", "建立"), ("/b", "修改"), ("/a", "修改")] {
            received.lock().unwrap().insert(path, kind);
        }
    });
    worker.join().unwrap();

    let taken = std::mem::take(&mut *pending.lock().unwrap());
    println!("取走 {} 筆", taken.len());
    println!("/a 是{}", taken["/a"]);
    println!("剩下 {} 筆", pending.lock().unwrap().len());
}
```

```text
取走 2 筆
/a 是修改
剩下 0 筆
```

`std::mem::take` 取走參考指向的值，並在原處放回預設值，`HashMap` 的預設值是空的。`&mut *` 把 `MutexGuard` 轉成指向內容的可變參考。這一行只搬動 `HashMap` 本身的幾個欄位，不複製裡面的資料，鎖在這一行結束就解開，之後處理 `taken` 不影響其他執行緒。

縮短的界線是讀取與依據它的修改要放在同一次鎖定裡。先鎖定讀出數值、解鎖，再鎖定寫回計算的結果時，其他執行緒可能在兩次鎖定之間修改過，寫回的結果就蓋掉那次修改。

只讀取時也有同樣的界線。幾個欄位必須互相一致時，例如警告與停止的上限，要用 `let current = limits.lock().unwrap();` 鎖定一次，再從 `current` 讀出全部欄位。分兩次鎖定時，另一個執行緒可能在中間更新，讀到的就是一個舊值與一個新值。

## 案例：磁碟監控程式接收檔案變動

一支磁碟監控程式要知道哪些檔案有變動。它使用的 `notify` 套件在自己的執行緒呼叫程式提供的閉包，取樣執行緒（每秒讀取一次磁碟的背景執行緒）則每秒取走一次累積的結果，兩邊使用同一份清單。以下的 `start` 屬於保存監看狀態的 `struct`，`Self` 就是那個 `struct`；`lock(&received)` 呼叫這支程式自己的函式，內容在後面；`into_io_error` 把 `notify` 的錯誤轉成 `io::Error`：

```rust
fn start(path: &Path) -> io::Result<Self> {
    let pending = Arc::<Mutex<PendingChanges>>::default();
    // 通知由另一個執行緒送來，因此兩邊各持有一個 Arc，指向同一份資料
    let received = Arc::clone(&pending);
    let mut watcher = notify::recommended_watcher(move |event| lock(&received).add(event))
        .map_err(into_io_error)?;
    // 省略：指定要監看的資料夾
    Ok(Self {
        pending,
        _watcher: watcher,
    })
}
```

`PendingChanges` 是保存變動的 `struct`，`Arc::<Mutex<PendingChanges>>::default()` 相當於 `Arc::new(Mutex::new(PendingChanges::default()))`，裡面是一份空的清單。閉包在 `start` 回傳之後還會繼續被呼叫，不能借用 `start` 的區域變數，所以移進去的是另一個 `Arc`。`_watcher` 沒有其他程式讀取，但必須保留：它釋放時，`notify` 就停止監看。名稱以底線開頭，編譯器才不會對沒有使用的欄位提出警告。

`lock` 是這支程式自己的函式，略過 poisoned 的記號，註解寫出了理由：

```rust
/// 其他執行緒在持有鎖時當掉，也照常使用：內容只是清單，沒有做到一半的狀態。
fn lock<T>(mutex: &Mutex<T>) -> MutexGuard<'_, T> {
    mutex.lock().unwrap_or_else(PoisonError::into_inner)
}
```

`MutexGuard<'_, T>` 的 `'_` 表示它借用自參數 `mutex`，不能活得比那個 `Mutex` 久。

這裡選擇共用而不用 channel，理由是要在收到通知時就合併同一個路徑的多次變動，並限制最多保留 20,000 個路徑，超過時記下有遺漏；這兩件事由 `add` 處理。用沒有上限的 channel 傳送時，合併要等到取樣執行緒接收之後才能做，取樣停頓的期間通知會一直累積。

## Dart 不需要鎖的原因，與 await 之後的過期資料

Dart 的 isolate 不共用可以修改的物件，同一個 isolate 裡一次只執行一段程式，所以收集通知用一般的 `List` 就夠。Rust 的執行緒可以同時執行，而且使用同一份記憶體，所以需要鎖。

Dart 仍然可能讀到過期的資料：一個函式在 `await` 之前讀取變數，等待期間另一個函式修改了它，`await` 之後使用的就是舊的值。成因與〈縮短持有鎖的時間〉說的分成兩次鎖定相同，都是讀取與修改之間讓別的程式先執行了。

## 依資料的使用方式選擇 channel 或共用

選擇的依據是資料能不能交給一方獨自使用，以及收到資料時要做什麼：

- **資料交出之後，原本的一方不再使用**：用 channel。內容只屬於收到的一方，不需要鎖；兩個執行緒都在等對方先送出時，仍然會互相等待。停止要求與工作結果屬於這一類。
- **一份資料只由一個執行緒修改，其他執行緒只要求它做事**：把資料移進那個執行緒，用 channel 傳送要求。資料只有一個執行緒使用，所以不需要鎖。
- **好幾個執行緒要隨時讀取最新的內容**：用 `Arc<Mutex<T>>`。用 channel 時，每個讀取的執行緒都要保存一份，並處理更新還沒送到的期間；讀取的一方還會修改自己那一份時，移除的內容可能再次出現，處理方式在 [執行緒各自持有一份清單時的過期資料：移除的項目再次出現的成因與處理方式](/programming/rust/advanced/stale-shared-copies/)。
- **收到時就要合併、或要限制累積的數量**：用 `Arc<Mutex<T>>`，在同一次鎖定裡檢查並修改。只需要限制數量、可以讓傳送的一方等待時，有上限的 `mpsc::sync_channel` 也符合。
- **內容建立之後不再改變**：只用 `Arc`，不需要鎖。
- **只共用一個整數或是非值**：用 `AtomicU64`、`AtomicBool` 這類型別，好幾個執行緒可以同時修改，不需要鎖。`AtomicU32` 的例子在 [測試與假物件：控制外部條件、共用狀態與偶發失敗](/programming/rust/basic/05-testing/fakes-and-flaky-tests/)。
- **執行緒會在目前的函式裡結束**：用 `thread::scope` 借用，不需要 `Arc`。好幾個執行緒要修改同一份內容時仍然需要 `Mutex`；只有一個執行緒使用它時，借用 `&mut` 就能修改。迴圈裡的執行緒共用同一個 `Mutex` 時，寫法在 [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/)。

同一支程式可以並用：磁碟監控程式的停止要求用 channel，檔案變動用 `Arc<Mutex<T>>`。channel 的用法在 [用 channel 在執行緒之間傳送資料：mpsc、接收結束的條件與等待上限](/programming/rust/basic/06-threads/channel/)。
