---
title: "停止背景執行緒並完成收尾：停止要求、recv_timeout 與 join"
date: 2026-12-25
description: "說明 Rust 的背景執行緒怎麼收到停止要求、為什麼用 recv_timeout 取代 sleep、怎麼用 struct 保存執行緒並提供停止的方法，並以一支磁碟監控程式說明多種停止來源怎麼走同一個收尾流程"
weight: 3
tags: ["rust", "concurrency", "channel", "dart"]
---

定時執行的背景工作要能停止，而且停止之前可能還有資料要寫完。本篇說明用 channel 送出停止要求、用 `recv_timeout` 讓定時工作在等待期間也能停止、`join` 等待收尾完成、用 `struct` 保存執行緒並提供停止的方法，以及依工作有沒有等待選擇停止的寫法。停止流程的案例取自一支磁碟監控程式，對照的對象是 Dart 的 isolate。channel 的傳送、接收與 `recv_timeout` 的回傳值，在 [用 channel 在執行緒之間傳送資料：mpsc、接收結束的條件與等待上限](/programming/rust/basic/06-threads/channel/)。

伺服器等待處理中的要求完成再關閉，在 [多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒](/programming/rust/advanced/graceful-shutdown-condvar/)；取消 `async` 工作之後的狀態，在 [在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消](/programming/rust/advanced/blocking-work-in-async/)；用 `async` 寫的定時工作怎麼停止，在 [async 伺服器的定期工作：停止通知、與關閉流程的銜接和不必等待的測試](/programming/rust/advanced/async-periodic-job/)。除了標明取自磁碟監控程式的片段，範例都是完整的程式，可以整段貼進 `src/main.rs` 執行，輸出取自 rustc 1.101.0。

## 用 recv_timeout 停止定時工作

Rust 的標準函式庫沒有從外面中止執行緒的方法，所以執行緒要自己得知該停止了，再離開迴圈。Dart 則可以用 `Isolate.kill` 從外面結束另一個 isolate。

背景工作在兩次執行之間用 `thread::sleep` 等待時，其他執行緒無法提早叫醒它。改成等待停止的訊息，並以間隔當作等待的上限，同一次等待就能維持間隔，也能接收停止的要求：

```rust
use std::sync::mpsc::{self, RecvTimeoutError};
use std::thread;
use std::time::Duration;

#[derive(Debug)]
enum StopReason {
    Menu,
    Disconnected,
}

fn main() {
    let (sample_sender, samples) = mpsc::channel();
    let (stop_sender, stop) = mpsc::channel();

    let worker = thread::spawn(move || {
        let mut available = 120;
        let reason = loop {
            available -= 10;
            // 主執行緒不再接收時，傳送失敗也不影響收尾
            let _ = sample_sender.send(available);
            match stop.recv_timeout(Duration::from_millis(200)) {
                Ok(reason) => break reason,
                Err(RecvTimeoutError::Timeout) => {}
                Err(RecvTimeoutError::Disconnected) => break StopReason::Disconnected,
            }
        };
        println!("收尾，原因 {reason:?}");
    });

    for available in samples.iter().take(3) {
        println!("可用 {available}");
    }
    stop_sender.send(StopReason::Menu).unwrap();
    worker.join().unwrap();
    println!("main 結束");
}
```

```text
可用 110
可用 100
可用 90
收尾，原因 Menu
main 結束
```

這裡用了兩個方向相反的 channel：一個把取樣的結果送給 `main`，另一個把停止的要求送給背景執行緒。`main` 收到三筆之後送出停止的原因，再用 `join` 等待收尾完成。沒有 `join` 時，`main` 可能先結束，收尾就會中斷。`loop` 是沒有條件的迴圈，`break reason` 離開迴圈，並讓 `reason` 成為整個 `loop` 的結果。

`recv_timeout` 的回傳值在這裡分別代表：

- **`Ok(reason)`**：收到停止的要求，離開迴圈並帶著原因。
- **`Err(Timeout)`**：到了下一次執行的時間，沒有收到訊息。它的型別是錯誤，在這裡是正常的情形。
- **`Err(Disconnected)`**：所有傳送端都已經釋放，之後不會再有停止的要求。迴圈若把它也當成「時間到了」而繼續執行，其他執行緒已經沒有方法要求它停止；`recv_timeout` 又會立刻回傳，迴圈失去間隔，不停地重複執行，占滿一個 CPU 核心。

## 用 struct 保存 JoinHandle

背景執行緒可以由一個 `struct` 保存，並由它提供停止的方法。`join` 會取得 `JoinHandle` 的所有權，而方法只有 `&self` 或 `&mut self` 時不能把欄位移走，直接寫 `self.worker.join()` 會得到 E0507。把欄位的型別寫成 `Option<JoinHandle<()>>`，就能用 `take` 取走內容，並在原處留下 `None`：

```rust
use std::sync::mpsc::{self, RecvTimeoutError, Sender};
use std::thread::{self, JoinHandle};
use std::time::Duration;

struct Sampler {
    stop_sender: Sender<()>,
    worker: Option<JoinHandle<()>>,
}

impl Sampler {
    fn start() -> Self {
        let (stop_sender, stop) = mpsc::channel();
        let worker = thread::spawn(move || {
            loop {
                println!("取樣");
                if stop.recv_timeout(Duration::from_millis(200)) != Err(RecvTimeoutError::Timeout) {
                    break;
                }
            }
            println!("收尾");
        });
        Self {
            stop_sender,
            worker: Some(worker),
        }
    }

    fn stop(&mut self) {
        if let Some(worker) = self.worker.take() {
            // 執行緒已經結束時傳送會失敗，不影響後面的等待
            let _ = self.stop_sender.send(());
            worker.join().unwrap();
        }
    }
}

fn main() {
    let mut sampler = Sampler::start();
    sampler.stop();
    sampler.stop();
    println!("main 結束");
}
```

```text
取樣
收尾
main 結束
```

這裡不需要停止的原因，所以傳送的內容是 `()`；結果不是 `Timeout` 時，代表收到要求或傳送端已經釋放，兩者都離開迴圈。第二次呼叫 `stop` 時欄位已經是 `None`，不會再等待一次。停止之後不再使用這個值時，方法也可以寫成 `fn stop(self)`，欄位就不需要 `Option`。

`send` 要在 `join` 之前。`Sampler` 還持有傳送端，沒有送出要求就呼叫 `join` 時，執行緒不會離開迴圈，兩邊就一直等待。

## 案例：磁碟監控程式的停止流程

一支磁碟監控程式有兩個主要的執行緒：主執行緒負責選單列的圖示，取樣執行緒每秒讀取一次磁碟。它的停止方式改過一次，兩版都是真實的程式碼。

### 第一版：依回傳值判斷是否繼續

`deliver` 把取樣的結果交給主執行緒，主執行緒不再接收時回傳 `false`，迴圈就結束：

```rust
thread::spawn(move || {
    while deliver(collector.disk_space()) {
        thread::sleep(SAMPLE_INTERVAL);
    }
    tracing::info!("取樣停止");
})
```

`SAMPLE_INTERVAL` 是一秒，`tracing::info!` 寫入一筆日誌。這一版只顯示可用空間，結束時沒有需要保存的資料，也沒有發生過停不下來的情形。

### channel 版：等待停止的要求

之後的版本會記錄事件，結束前要把進行中的事件寫進檔案，停止的方式也同時改成 channel。片段裡的 `daemon` 保存監控的狀態，`clock` 提供目前時間，`stop` 是停止要求的接收端。`deliver` 改成只把通知交給主執行緒，不再回傳是否繼續：

```rust
let reason = loop {
    let started = Instant::now();
    daemon.sample(clock.now());
    deliver(Notice::Sampled(daemon.disk_space()));
    // 省略：檢查監控盤有沒有要求停止

    // 扣掉取樣花的時間，讓間隔維持一秒。等待時收到停止要求會立刻醒來
    let wait = SAMPLE_INTERVAL.saturating_sub(started.elapsed());
    match stop.recv_timeout(wait) {
        Ok(reason) => break reason,
        Err(RecvTimeoutError::Timeout) => {}
        // 主執行緒已經不在，沒有人能再要求停止
        Err(RecvTimeoutError::Disconnected) => break StopReason::Signal,
    }
};
daemon.stop(reason, clock.now());
```

`saturating_sub` 在結果小於零時回傳零，取樣花的時間超過一秒時就不再等待。`daemon.stop` 把進行中的事件寫進檔案，並把停止的原因寫進日誌。這支程式的 `StopReason` 有 `Menu`、`Signal` 與 `Request`，分別代表選單、系統的結束訊號與監控盤（另一支顯示資料的程式）。它把 `Disconnected` 也記成 `Signal`，看日誌的人因此分不出這兩種情形；要分辨時，像前面的範例一樣另外宣告一種原因。

兩版程式碼的差異如下：

- **停止前的等待**：第一版的取樣執行緒在 `sleep` 期間收不到通知，最多要一秒才會發現該停止；channel 版的取樣執行緒在等待中收到主執行緒的要求就醒來。
- **停止的原因**：第一版的取樣執行緒從 `false` 只能得知主執行緒不再接收；channel 版的取樣執行緒收到的是 `StopReason`。
- **收尾的完成**：第一版的主執行緒沒有保留 `JoinHandle`，不會等待；channel 版的主執行緒送出要求之後呼叫 `join`，事件寫完才結束程式。

### 三種停止來源的收尾流程

選單的事件與系統的結束訊號都送進主執行緒的事件清單，其中訊號由另一個執行緒接收再轉交，寫法在 [用執行緒的程式接收 Ctrl+C 與 SIGTERM：交給主執行緒關閉、處理函式的限制與第二次 Ctrl+C](/programming/rust/advanced/stop-signals-in-threads/)。監控盤的要求則經由連線送來：處理連線的執行緒把它記在一個 `AtomicBool`（好幾個執行緒可以同時讀寫的是非值）裡，取樣執行緒在每次取樣之後檢查，所以最多約一秒才會發現。取樣執行緒發現之後不自己停下來，而是送出 `StopRequested` 通知主執行緒：

```rust
pub enum Notice {
    Sampled(io::Result<DiskSpace>),
    /// 監控盤要求結束。由主執行緒決定停止，與選單列的「結束」走相同的流程。
    StopRequested,
}
```

主執行緒收到任一種來源的要求時，都呼叫同一個停止函式，由它把原因送進 `stop` 那個 channel，再呼叫 `join`。收尾的步驟因此只寫一次。主執行緒本來就在等待視窗的事件，所以 `Notice` 經由事件迴圈交給它，不經由 `mpsc`。

`daemon` 整個移進取樣執行緒之後，其他執行緒無法直接使用它，迴圈裡因此可以直接修改它的欄位，不需要鎖。主執行緒需要的內容由 `Notice` 送過去；處理連線的執行緒要讀取的最近一次結果，則另外用 `Arc` 與 `Mutex` 共用，用法在 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。

## 依工作有沒有等待選擇停止的寫法

執行緒在哪裡得知停止的要求，取決於它平常停在哪裡：

- **兩次執行之間有間隔**：用 `recv_timeout` 取代 `sleep`，等待期間收到要求就會醒來。
- **等待資料，收到才處理**：把停止的要求寫成同一個 `enum` 的一種情形，送進同一個 channel；處理完剩下的資料就能結束時，釋放全部傳送端，`for value in receiver` 會自己結束。
- **一直在計算，中間沒有等待**：每處理完一批之後呼叫 `try_recv`，它沒有資料時立刻回傳。一批的長度決定了最久要多久才會停止。
- **停在讀取檔案、連線或外部程式的輸出**：上面幾種寫法都叫不醒它。要讓那次讀取自己結束，例如替連線設定讀取的時間上限，或結束那支外部程式。

停止之後還有資料要保存時，要求停止的一方在送出要求或釋放傳送端之後呼叫 `join`，等到收尾完成才結束程式。
