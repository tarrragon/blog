---
title: "把資料交給執行緒：spawn、move、Send 與 'static"
date: 2026-12-25
description: "說明 Rust 怎麼建立與等待執行緒、閉包為什麼要寫 move、什麼時候可以借用區域變數，以及編譯器用 'static 與 Send 排除哪些不能交給另一個執行緒的資料，並以一支磁碟監控程式的背景取樣函式說明泛型函式的條件怎麼寫"
weight: 1
tags: ["rust", "concurrency", "ownership", "dart"]
---

一項工作要在背景執行時，Rust 程式可以把它連同需要的資料交給另一個執行緒。本篇說明用 `thread::spawn` 建立執行緒、用 `join` 等待它結束並取得結果、用 `move` 讓執行緒取得資料的所有權、`'static` 對借用的限制、用 `thread::scope` 借用區域變數的做法、`Send` 排除的型別、泛型函式建立執行緒時要寫的條件，以及依錯誤代碼判斷哪一項條件不符合。泛型函式的案例取自一支磁碟監控程式，對照的對象是 Dart 的 isolate。執行緒開始之後怎麼繼續傳送資料，在 [用 channel 在執行緒之間傳送資料：mpsc、接收結束的條件與等待上限](/programming/rust/basic/06-threads/channel/)。

什麼時候用執行緒、什麼時候用 `async`，在 [在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消](/programming/rust/advanced/blocking-work-in-async/)。除了標明取自磁碟監控程式的片段，範例都是完整的程式，可以整段貼進 `src/main.rs`；示範編譯錯誤的範例，貼上之後得到的是文中列出的錯誤。錯誤訊息取自 rustc 1.101.0，只節錄指出錯誤位置與正文用到的部分。

## 執行緒的建立與等待

執行緒（thread）是同一支程式裡可以同時進行的一條執行流程，所有執行緒使用同一份記憶體。`thread::spawn` 建立一個作業系統的執行緒，執行傳進去的閉包：

```rust
use std::thread;

fn main() {
    let worker = thread::spawn(|| {
        let samples = [120, 118, 90];
        samples.iter().sum::<u64>()
    });
    println!("main 繼續執行");
    let total = worker.join().unwrap();
    println!("總和 {total}");
}
```

```text
main 繼續執行
總和 328
```

`|| { ... }` 是閉包（closure），也就是沒有名稱的函式；兩條直線之間寫參數，這裡沒有參數。`spawn` 不等閉包執行完就回傳一個 `JoinHandle`，呼叫它的 `join` 才會停下來等待，並取得閉包的結果。執行緒裡發生 panic（中止目前的執行緒）時，`join` 回傳 `Err`；範例呼叫 `unwrap`，表示不預期這個執行緒發生 panic。其他執行緒不會因為它 panic 而停止，只有標準錯誤輸出會印出訊息；程式要等到呼叫 `join` 才會得知。

`main` 結束時整支程式跟著結束，還沒做完的執行緒也會中止。程式沒有呼叫 `join` 就釋放 `JoinHandle` 時，執行緒繼續在背景執行，之後沒有辦法再等待它。執行緒負責的工作必須在程式結束前完成時，例如把資料寫進檔案，程式要保留 `JoinHandle` 並呼叫 `join`。

## move：讓閉包取得變數的所有權

閉包可以使用它外面的變數。沒有寫 `move` 時，編譯器依閉包怎麼使用變數決定取得的方式：只讀取或修改的變數用借用，需要所有權的才移動，例如把變數傳給取得所有權的函式。下面的閉包只讀取 `path`，所以是借用，把它交給執行緒時不能編譯：

```rust
use std::thread;

fn main() {
    let path = String::from("/data");
    let worker = thread::spawn(|| {
        println!("掃描 {path}");
    });
    worker.join().unwrap();
}
```

```text
error[E0373]: closure may outlive the current function, but it borrows `path`, which is owned by the current function
 --> src/main.rs:5:32
  |
5 |     let worker = thread::spawn(|| {
  |                                ^^ may outlive borrowed value `path`
6 |         println!("掃描 {path}");
  |                         ---- `path` is borrowed here
  |
help: to force the closure to take ownership of `path` (and any other referenced variables), use the `move` keyword
  |
5 |     let worker = thread::spawn(move || {
  |                                ++++
```

訊息指出閉包可能比目前的函式活得久。建立執行緒的函式結束時，它的區域變數就釋放，執行緒卻可能還在執行，之後讀到的就是已經歸還的記憶體。編譯器對每個函式都這樣檢查，`main` 也不例外。這段程式雖然在 `main` 結束之前呼叫了 `join`，但 `spawn` 的宣告沒有表達「呼叫端一定會等待」，編譯器只依宣告檢查。

照提示在閉包前面加上 `move`，程式就能編譯，印出 `掃描 /data`。`move` 讓閉包取得它用到的每個變數的所有權，`path` 的釋放改由執行緒負責。規則與指定、傳參數相同：移動之後 `main` 不能再使用 `path`，否則得到 E0382；實作了 `Copy` 的型別則是複製一份，原本的變數仍然可以使用，見 [所有權的移動、Copy 與 Clone：指定與傳參數之後的原變數](/programming/rust/basic/03-ownership/move-copy-clone/)。

## 'static：不借用區域變數

`move` 移動的是變數本身。變數的內容是參考時，移動的就是參考，它指向的值仍然留在原處：

```rust
use std::thread;

fn main() {
    let path = String::from("/data");
    let shown = &path;
    let worker = thread::spawn(move || {
        println!("掃描 {shown}");
    });
    worker.join().unwrap();
}
```

```text
error[E0597]: `path` does not live long enough
  --> src/main.rs:5:17
   |
 4 |       let path = String::from("/data");
   |           ---- binding `path` declared here
 5 |       let shown = &path;
   |                   ^^^^^ borrowed value does not live long enough
 6 |       let worker = thread::spawn(move || {
   |  __________________-
 7 | |         println!("掃描 {shown}");
 8 | |     });
   | |______- argument requires that `path` is borrowed for `'static`
 9 |       worker.join().unwrap();
10 |   }
   |   - `path` dropped here while still borrowed
```

`'static` 是一種生命週期（lifetime，參考有效的期間）標示，開頭的單引號表示它是生命週期的名稱。`spawn` 的宣告對閉包的型別 `F` 寫了 `F: Send + 'static` 這樣的條件，`'static` 寫在這個位置時，意思是這個型別不含「只在一段時間內有效」的參考。符合這項要求的型別如下：

- **自己擁有全部內容的值**，例如 `String`、`Vec<u64>` 與欄位都是這類型別的 `struct`。值什麼時候釋放由擁有者決定，不受這項要求限制，執行緒一結束就能釋放。
- **指向的內容在整支程式執行期間都有效的參考**，例如程式碼裡的固定文字 `"/data"`，它的型別是 `&'static str`。

所以 `'static` 排除的是借用自區域變數的參考；擁有內容的值不必留到程式結束。要把 `path` 交給執行緒，而 `main` 之後還要使用它時，先 `clone` 一份再移動；內容很大、或兩邊要看到同一份內容時，用 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/) 的做法。

## thread::scope：在固定範圍內借用區域變數

工作會在目前的函式裡做完時，`thread::scope` 讓執行緒可以借用區域變數：

```rust
use std::thread;

fn main() {
    let paths = vec![String::from("/data"), String::from("/home")];
    thread::scope(|scope| {
        for path in &paths {
            scope.spawn(move || {
                println!("{path} 有 {} 個位元組", path.len());
            });
        }
    });
    println!("共 {} 個資料夾", paths.len());
}
```

```text
/data 有 5 個位元組
/home 有 5 個位元組
共 2 個資料夾
```

`thread::scope` 會等到裡面建立的執行緒全部結束才回傳，這個保證寫在它的宣告裡，所以編譯器知道 `paths` 在執行緒執行期間一直有效。前兩行來自不同的執行緒，先後順序不固定。迴圈變數 `path` 宣告在 `scope` 的閉包裡面，每一輪結束就釋放，執行緒不能借用它，所以仍然要寫 `move`；移動的是 `path` 這個參考，它指向的 `String` 留在 `paths` 裡。

`move` 會移動閉包用到的每一個變數。迴圈裡的閉包還用到 `scope` 外面的值時，例如用來彙總的 `total`，第一輪就會把它移走，第二輪得到 E0382。先在外面寫 `let shared = &total;`，閉包裡改用 `shared`，移動的就只是參考。執行緒要交回結果時，`scope.spawn` 回傳的值也可以呼叫 `join` 取得，`thread::scope` 則回傳它自己的閉包的結果。

一次分給幾個執行緒、做完再繼續的計算，適合用 `thread::scope`。持續到程式結束的背景工作不適合，因為呼叫 `scope` 的函式會一直停在那裡。

## Send：可以交給另一個執行緒的型別

`spawn` 的另一項要求是 `Send`。它是一個沒有方法的 trait，只表示「這個型別的值可以交給另一個執行緒」。標準函式庫有些型別沒有實作它，`Rc` 是其中之一：

```rust
use std::rc::Rc;
use std::thread;

fn main() {
    let path = Rc::new(String::from("/data"));
    let worker = thread::spawn(move || {
        println!("掃描 {path}");
    });
    worker.join().unwrap();
}
```

```text
error[E0277]: `Rc<String>` cannot be sent between threads safely
 --> src/main.rs:6:32
  |
  = help: within `{closure@src/main.rs:6:32: 6:39}`, the trait `Send` is not implemented for `Rc<String>`
note: required because `path` is used within this closure
 --> src/main.rs:7:23
  |
7 |         println!("掃描 {path}");
  |                         ^^^^
```

好幾個 `Rc` 可以指向同一個值，每一個 `Rc` 稱為這個值的一個持有者。`Rc` 用一個計數記錄目前有幾個持有者，計數歸零時釋放那個值。它的計數是一般的整數，兩個執行緒同時複製或釋放 `Rc` 時，計數可能出錯，值會太早釋放或一直沒有釋放。要跨執行緒共用時改用 `Arc`：它的計數是可以讓好幾個執行緒同時修改的整數，處理器每次增減它都要與其他核心協調，所以比 `Rc` 慢一些。

`Send` 由編譯器自動判斷：所有欄位都實作了 `Send`，這個 `struct` 就實作了 `Send`。整數、`String`、`Vec<String>` 與大多數自己宣告的型別因此都符合，不必寫任何程式碼；其中一個欄位含有 `Rc` 時，整個型別就不符合。錯誤訊息的 `required because` 會指出是哪個變數造成的。閉包的回傳值也要符合 `Send` 與 `'static`，因為 `join` 會把它交給原本的執行緒。

欄位的型別是 `Box<dyn Collector>` 時，編譯器只知道裡面的值實作了 `Collector` 這個 trait，不知道是哪一種型別，所以不當成符合 `Send`，訊息是 `` `dyn Collector` cannot be sent between threads safely ``。型別寫成 `Box<dyn Collector + Send>`，或把 trait 宣告成 `trait Collector: Send`，就能交給另一個執行緒；後一種寫法要求每一個實作它的型別都符合 `Send`。

只借用而不移動資料時，交給執行緒的是參考，參考也要符合 `Send`。`&T` 符合 `Send` 的條件是 `T` 符合另一個 trait `Sync`，它表示好幾個執行緒可以同時參考同一個值。`Cell` 讓程式經由 `&self` 修改內容，又沒有同步的機制，所以不符合 `Sync`，含有它的型別用 `thread::scope` 借用也會失敗：

```rust
use std::cell::Cell;
use std::thread;

struct Scanner {
    path: String,
    reads: Cell<u32>,
}

impl Scanner {
    fn describe(&self) -> usize {
        self.path.len()
    }
}

fn main() {
    let scanner = Scanner { path: "/data".to_string(), reads: Cell::new(0) };
    thread::scope(|scope| {
        scope.spawn(|| println!("路徑 {} 個位元組", scanner.describe()));
    });
    println!("讀取 {} 次", scanner.reads.get());
}
```

```text
error[E0277]: `Cell<u32>` cannot be shared between threads safely
   |
   = help: within `Scanner`, the trait `Sync` is not implemented for `Cell<u32>`
note: required because it appears within the type `Scanner`
   |
 6 |     reads: Cell<u32>,
   |     ^^^^^^^^^^^^^^^^ required by this field
   = note: required for `&Scanner` to implement `Send`
```

`describe` 沒有用到 `reads`，錯誤仍然出現，因為呼叫方法時借用的是整個 `scanner`，編譯器不看方法裡面用到哪些欄位。閉包直接寫 `scanner.path.len()` 時只借用 `path` 這一個欄位，就能編譯。

## 泛型函式的條件：以磁碟監控程式的取樣函式為例

一支磁碟監控程式在背景執行緒定時讀取可用空間，再把結果交給呼叫端提供的函式。讀取的型別與接收結果的函式都寫成泛型，測試時就能換成假的。以下是簡化後可以執行的版本：

```rust
use std::thread;
use std::time::Duration;

trait Collector {
    fn available(&mut self) -> u64;
}

struct FakeCollector {
    next: u64,
}

impl Collector for FakeCollector {
    fn available(&mut self) -> u64 {
        self.next -= 10;
        self.next
    }
}

fn spawn_sampler<C, F>(mut collector: C, deliver: F) -> thread::JoinHandle<()>
where
    C: Collector + Send + 'static,
    F: Fn(u64) -> bool + Send + 'static,
{
    thread::spawn(move || {
        while deliver(collector.available()) {
            thread::sleep(Duration::from_millis(10));
        }
    })
}

fn main() {
    let worker = spawn_sampler(FakeCollector { next: 120 }, |available| {
        println!("可用 {available}");
        available > 100
    });
    worker.join().unwrap();
}
```

```text
可用 110
可用 100
```

`<C, F>` 是呼叫時才決定的型別，`where` 列出它們必須符合的條件。`C: Collector` 要求 `C` 實作 `Collector` 這個 trait，也就是有 `available` 方法；`F: Fn(u64) -> bool` 要求 `F` 是接受 `u64`、回傳 `bool` 而且可以重複呼叫的函式或閉包；只會呼叫一次的閉包，條件寫成 `FnOnce`，這樣也能接受把捕捉到的變數交出去的閉包。閉包每次呼叫要修改捕捉的內容時，條件改成 `FnMut`，參數寫成 `mut deliver: F`；三種條件的差別在 [閉包：捕捉變數、Fn 的三種條件與存進欄位](/programming/rust/basic/07-traits-and-closures/closures/)。`deliver` 回傳 `false` 時迴圈結束。`JoinHandle<()>` 的尖括號裡是執行緒結果的型別，`()` 表示沒有結果。

正式程式最初的條件只有 `C: Collector` 與 `F: Fn(...) -> bool`，`Send` 與 `'static` 是依編譯錯誤加上的。把上面範例的條件減成 `C: Collector` 與 `F: Fn(u64) -> bool` 時，`C` 與 `F` 各得到一次同一種錯誤，以下是 `C` 的部分：

```text
error[E0277]: `C` cannot be sent between threads safely
  --> src/main.rs:24:19
   |
help: consider further restricting type parameter `C` with trait `Send`
   |
21 |     C: Collector + std::marker::Send,
   |                  +++++++++++++++++++
```

兩者都加上 `Send` 之後，出現先前沒有的錯誤：

```text
error[E0310]: the parameter type `C` may not live long enough
  --> src/main.rs:24:5
   |
   | |______the parameter type `C` must be valid for the static lifetime...
   |        ...so that the type `C` will meet its required lifetime bounds
   |
help: consider adding an explicit lifetime bound
   |
21 |     C: Collector + Send + 'static,
   |                         +++++++++
```

編譯器分階段檢查，前一個階段有錯誤時，後面的可能還沒執行，所以修正之後出現新的錯誤，不代表修正的方向錯了。

`FakeCollector` 本來就符合這兩項條件，`spawn_sampler` 仍然要寫出來，因為編譯器檢查泛型函式時只看宣告的條件，不看目前有哪些呼叫。條件寫在宣告上，錯誤出現的位置也跟著改變：有人傳入含有 `Rc` 的型別時，編譯器指出的是那一次呼叫不符合條件。

正式的程式後來不再傳入泛型的 `collector`，改成把整個 `Daemon`（保存監控狀態的 `struct`，讀取的方式放在它裡面）移進執行緒。`Daemon` 不是型別參數，編譯器直接檢查它的欄位，所以函式的宣告不必寫條件；它有一個欄位是 `Box<dyn AlertSender>`，能通過檢查是因為那個 trait 宣告成 `AlertSender: Send`。`deliver` 仍然是泛型，條件也還在。以下只列函式的宣告：

```rust
pub fn spawn<F>(
    mut daemon: Daemon,
    clock: Clock,
    stop: Receiver<StopReason>,
    deliver: F,
) -> thread::JoinHandle<()>
where
    F: Fn(Notice) + Send + 'static,
```

`clock` 提供目前時間，`Notice` 是執行緒交給主執行緒的通知。執行緒改由 `stop` 得知該停止了，所以 `deliver` 不再回傳 `bool`；`Receiver` 是接收要求的一端，停止的流程在 [停止背景執行緒並完成收尾：停止要求、recv_timeout 與 join](/programming/rust/basic/06-threads/stopping-threads/)。

## Dart 的 isolate 與 Rust 執行緒的差異

Dart 的 isolate 各有自己的記憶體，交給另一個 isolate 的 `List` 通常會複製一份。把一個 `List` 傳進 `Isolate.spawn`，在新的 isolate 裡加入元素，原本的 `List` 長度不變。Rust 的執行緒使用同一份記憶體，移動一個 `Vec` 只搬動位址、長度與容量，內容留在原處，所以交出很大的清單也不必複製；代價是編譯時要符合 `Send` 與 `'static`。

資料不能傳送時，Dart 在執行時才回報，Rust 在編譯時就回報。Dart 把 `ReceivePort` 傳給另一個 isolate 時，程式能編譯，執行到那一行才拋出 `ArgumentError`，訊息是 `Illegal argument in isolate message: object is unsendable`。Rust 傳送 `Rc` 時不能編譯。

## 依錯誤代碼判斷不符合的條件

下列錯誤各自指出一種不能交給執行緒的情形，適合的改法取決於資料之後由誰使用：

- **E0373，閉包借用了區域變數**：執行緒可能比函式活得久。`move` 把所有權交給執行緒，代價是原本的函式不能再使用這份資料；`clone` 讓兩邊各有一份，代價是複製；`Arc` 讓兩邊指向同一份內容。
- **E0597，資料裡含有借用自區域變數的參考**：`'static` 不成立，加上 `move` 也不會改變，因為移動的只是參考。擁有內容的值符合條件；工作在函式裡就會做完時，`thread::scope` 允許借用。
- **E0521，參考來自函式的參數或 `&self`**：原因與 E0597 相同。函式不知道呼叫端的值能活多久，所以參數要改成接收擁有內容的值，例如 `&str` 改成 `String`，或在 `spawn` 之前先 `clone` 需要的欄位。
- **E0382，變數移進執行緒之後又使用**：在建立執行緒之前先 `clone` 一份，移進去的是那一份；在迴圈裡建立好幾個執行緒時，每一輪各 `clone` 一次。值是 `Arc` 時，`clone` 不複製內容。
- **E0310，泛型的條件沒有排除參考**：呼叫端傳入的型別可能含有短期的參考。條件加上 `'static` 之後，這類型別改在呼叫的位置被拒絕。
- **E0277，訊息是 `cannot be sent between threads safely`**：型別沒有實作 `Send`。訊息指出 `Rc<String>` 這類具體型別時，它只能留在原本的執行緒，跨執行緒要用對應的型別，`Rc` 對應 `Arc`。訊息指出 `dyn` 開頭的型別時，缺少的是 `dyn Collector + Send` 裡的 `Send`，或 trait 宣告裡的 `Send`。訊息指出型別參數時，缺少的是泛型條件裡的 `Send`。
- **E0277，訊息是 `cannot be shared between threads safely`**：缺少的是另一項條件 `Sync`，也就是值可以由好幾個執行緒同時參考。`Arc` 裡面放了只為單一執行緒設計的型別，或執行緒借用含有這種型別的值時會出現。好幾個執行緒真的要共用它時，換成 `Mutex` 或原子型別，改法在 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。執行緒只需要其中幾個欄位時，只借用那些欄位。開執行緒只是為了等待另一支程式回應、期間要做別的事時，可以不開執行緒：先送出要求，做完別的事，再讀取回應。磁碟監控程式的一項測試用的就是這種做法，測試工具裡的 `Cell` 因此不必更換。
