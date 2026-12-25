---
title: "用 channel 在執行緒之間傳送資料：mpsc、接收結束的條件與等待上限"
date: 2026-12-25
description: "說明 Rust 的執行緒怎麼用標準函式庫的 channel 傳送資料、送出的值由誰擁有、傳送端全部釋放之後接收端得到什麼，以及怎麼替等待另一個執行緒的時間設上限，並比較各種接收方法適合的條件"
weight: 2
tags: ["rust", "concurrency", "channel", "dart"]
---

執行緒開始執行之後，還可以經由 channel 收送資料。本篇說明標準函式庫 `mpsc` 的傳送與接收、`send` 移交值的所有權、多個傳送端與接收結束的條件、`recv_timeout` 怎麼區分逾時與傳送端已經釋放、限制等待另一個執行緒的時間，以及接收方法的選擇依據。對照的對象是 Dart 的 `SendPort` 與 `ReceivePort`。建立執行緒與 `move` 的用法在 [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/)，用 channel 要求背景執行緒停止的寫法在 [停止背景執行緒並完成收尾：停止要求、recv_timeout 與 join](/programming/rust/basic/06-threads/stopping-threads/)。

`crossbeam-channel` 這類套件與 `async` 的 channel 不在本篇範圍。範例都是完整的程式，可以整段貼進 `src/main.rs`；示範編譯錯誤的範例，貼上之後得到的是文中列出的錯誤。輸出取自 rustc 1.101.0，錯誤訊息只節錄正文用到的部分。

## channel 的傳送與接收

channel 是一個佇列（queue），一端放入資料，另一端依放入的順序取出。`mpsc::channel` 建立一個 channel，回傳傳送端 `Sender` 與接收端 `Receiver`：

```rust
use std::sync::mpsc;
use std::thread;

fn main() {
    let (sender, receiver) = mpsc::channel();
    let worker = thread::spawn(move || {
        for available in [120, 118, 90] {
            sender.send(available).unwrap();
        }
    });
    for available in receiver {
        println!("可用 {available}");
    }
    worker.join().unwrap();
    println!("傳送端已經釋放");
}
```

```text
可用 120
可用 118
可用 90
傳送端已經釋放
```

`mpsc` 是 multiple producer, single consumer 的縮寫：傳送端可以有很多個，接收端只有一個。用途相近的是 Dart 的 `SendPort` 與 `ReceivePort`。`for available in receiver` 每次取出一筆，沒有資料時停下來等待。`sender` 隨閉包移進執行緒，執行緒結束時釋放，迴圈取完剩下的資料之後就結束。

`send` 放入資料就回傳，不等接收端取出。`mpsc::channel` 沒有數量上限，傳送一直比接收快時，還沒取出的資料會持續占用記憶體。`mpsc::sync_channel(上限)` 建立有上限的 channel，放滿之後 `send` 會等到有空位才回傳。

## send 移交值的所有權

`send` 取得值的所有權，傳送之後原本的執行緒不能再使用它：

```rust
use std::sync::mpsc;
use std::thread;

fn main() {
    let (sender, receiver) = mpsc::channel();
    let worker = thread::spawn(move || {
        let path = String::from("/data");
        sender.send(path).unwrap();
        println!("已送出 {path}");
    });
    println!("收到 {}", receiver.recv().unwrap());
    worker.join().unwrap();
}
```

```text
error[E0382]: borrow of moved value: `path`
 --> src/main.rs:9:24
  |
7 |         let path = String::from("/data");
  |             ---- move occurs because `path` has type `String`, which does not implement the `Copy` trait
8 |         sender.send(path).unwrap();
  |                     ---- value moved here
9 |         println!("已送出 {path}");
  |                           ^^^^ value borrowed here after move
```

送出的值只屬於收到它的執行緒，兩個執行緒不會同時修改它，所以不需要鎖，也就是讓執行緒輪流使用同一份資料的機制。移交所有權也不複製內容；Dart 經由 `SendPort` 送出的 `List` 通常會複製一份。範例裡的 `recv` 取出一筆資料，沒有資料時等待。

## 多個傳送端與接收結束的條件

`Sender` 可以用 `clone` 產生另一個，讓好幾個執行緒送到同一個接收端：

```rust
use std::sync::mpsc;
use std::thread;

fn main() {
    let (sender, receiver) = mpsc::channel();
    for path in ["/data", "/home"] {
        let sender = sender.clone();
        thread::spawn(move || {
            sender.send(path.len()).unwrap();
        });
    }
    drop(sender);
    let total: usize = receiver.iter().sum();
    println!("總長度 {total}");
}
```

輸出是 `總長度 10`。`receiver.iter()` 逐筆取出資料，與 `for value in receiver` 相同，在所有傳送端都釋放、剩下的資料也取完之後才會結束。迴圈裡的兩個 `sender` 隨執行緒結束而釋放，最初的 `sender` 還留在 `main`，所以要用 `drop(sender)` 提早釋放。拿掉這一行時程式能編譯，執行時卻不會結束：`main` 在等待資料，而它自己仍然持有一個傳送端，編譯器不檢查這種情形。

接收端在另一個執行緒時也一樣。背景執行緒用 `for value in receiver` 處理資料，而 `main` 持有傳送端時，`main` 要先 `drop(sender)` 再呼叫 `join`。順序相反時，`main` 等待執行緒結束，執行緒等待下一筆資料，程式就停在那裡。

接收端先釋放時，`send` 回傳 `Err`，裡面是沒有送出的值。接收端可能已經釋放、而這是預期中的情形時，寫成 `let _ = sender.send(value);` 略過結果；`let _ =` 表示刻意不使用它，沒有寫時編譯器會對未處理的 `Result` 提出警告。什麼時候可以略過，在 [用 let _ 略過錯誤的條件：中斷連線失效的案例與控制先後的測試](/programming/rust/advanced/ignored-errors/)。

Dart 的 `ReceivePort` 不會得知傳送的一方已經結束：傳送的 isolate 結束之後，`ReceivePort` 仍然開著，要自己呼叫 `close`，否則程式不會結束。

## recv_timeout 的時間上限與兩種 Err

`recv_timeout` 等待下一筆資料，最多等到指定的時間。等滿上限時回傳 `Timeout`；傳送端都釋放、剩下的資料也取完時，則立刻回傳 `Disconnected`：

```rust
use std::sync::mpsc;
use std::time::{Duration, Instant};

fn main() {
    let (sender, receiver) = mpsc::channel::<u32>();
    let started = Instant::now();
    println!("{:?}", receiver.recv_timeout(Duration::from_millis(200)));
    println!("等了 200 毫秒以上：{}", started.elapsed() >= Duration::from_millis(200));

    drop(sender);
    let started = Instant::now();
    println!("{:?}", receiver.recv_timeout(Duration::from_millis(200)));
    println!("等了 200 毫秒以上：{}", started.elapsed() >= Duration::from_millis(200));
}
```

```text
Err(Timeout)
等了 200 毫秒以上：true
Err(Disconnected)
等了 200 毫秒以上：false
```

這個範例沒有傳送任何資料，編譯器無法推斷內容的型別，所以用 `::<u32>` 寫明。

`recv` 與 `recv_timeout` 會讓整個執行緒停下來等待，這個執行緒在等待期間不能做別的事。監聽 Dart 的 `ReceivePort` 時，isolate 在等待期間仍然可以處理其他事件。

## 限制等待另一個執行緒的時間

`join` 沒有時間上限。呼叫的函式可能花很久，而等待的時間要有上限時，可以讓執行緒把結果送進 channel，再用 `recv_timeout` 接收：

```rust
use std::sync::mpsc::{self, RecvTimeoutError};
use std::thread;
use std::time::Duration;

fn count_files(delay: Duration) -> u32 {
    thread::sleep(delay);
    42
}

fn count_within(delay: Duration, limit: Duration) -> Result<u32, RecvTimeoutError> {
    let (sender, receiver) = mpsc::channel();
    thread::spawn(move || {
        // 逾時之後沒有人接收，傳送失敗是預期中的情形
        let _ = sender.send(count_files(delay));
    });
    receiver.recv_timeout(limit)
}

fn main() {
    let limit = Duration::from_millis(200);
    println!("{:?}", count_within(Duration::from_millis(10), limit));
    println!("{:?}", count_within(Duration::from_secs(5), limit));
}
```

```text
Ok(42)
Err(Timeout)
```

`count_files` 用 `sleep` 代表花費的時間；`use` 的大括號裡寫 `self`，表示連 `mpsc` 這個模組本身也一起引入。執行緒 panic 時傳送端沒有送出就釋放，結果是 `Err(Disconnected)`，呼叫端因此分得出逾時與失敗。

逾時只結束等待，那個執行緒仍然繼續執行到它自己結束，因為標準函式庫沒有從外面中止執行緒的方法。重複呼叫而每次都逾時時，還沒結束的執行緒會越來越多，所以那項工作本身也要有辦法結束。一支磁碟監控程式用這種寫法讀取外部程式的輸出：超過時間時先結束那支外部程式，負責讀取的執行緒讀到輸出的結尾，也就跟著結束。

## 依傳送端釋放與等待上限選擇接收方法

接收的方法依「沒有資料時要不要等」與「傳送端都釋放時要做什麼」選擇：

- **處理到傳送端全部釋放為止**：`for value in receiver`。任何一個傳送端還沒釋放時，迴圈就不會結束。
- **需要下一筆資料，沒有時就一直等待**：`recv`。傳送端都釋放而且沒有剩下的資料時回傳 `Err`。
- **等待期間還有定時的工作，或等待要有上限**：`recv_timeout`，並分開處理 `Timeout` 與 `Disconnected`。
- **有資料就處理，沒有就繼續做別的事**：`try_recv`，它立刻回傳。放在沒有其他等待的迴圈裡會占滿 CPU。
- **一個執行緒要等待好幾種訊息**：把訊息寫成同一個 `enum` 的各種情形，送進同一個 channel。其中一種來源是會停下來等待的函式時，例如讀取鍵盤輸入，由另一個執行緒呼叫它，再把結果送進來。標準函式庫的 `mpsc` 不能同時等待好幾個接收端；Go 用 `select` 等待好幾個 channel，寫法在 [4.3 select：同時等待多種事件](/programming/go/basic/04-concurrency/select/)。

channel 適合資料可以整份交出去、之後由收到的一方獨自使用的情形。好幾個執行緒要隨時讀取或修改同一份最新的內容時，用 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。
