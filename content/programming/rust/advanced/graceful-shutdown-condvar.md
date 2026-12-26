---
title: "多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒"
date: 2026-12-26
description: "說明一個執行緒怎麼用 Condvar 等待其他執行緒完成、等待為什麼要檢查條件並設上限，以及伺服器關閉時停止接受連線、等待處理中的要求、中斷剩下的連線這幾步的順序與理由"
weight: 3
tags: ["rust", "concurrency", "shutdown", "dart"]
---

每條連線用一個執行緒處理的伺服器要關閉時，執行緒可能正停在等待：等新的連線，或等對方送資料。Rust 的標準函式庫沒有從外面中止執行緒的方法，所以負責關閉的程式要針對每一種等待，讓停在那裡的執行緒醒來並自己結束。停止接受新工作、等待處理中的工作完成再結束的關閉方式，稱為正常關閉（graceful shutdown）。本篇說明用 `Condvar` 等待其他執行緒完成、等待時檢查條件的理由、時間上限、一個可以執行的伺服器怎麼依序關閉、各步驟的順序與理由，以及依要等待的工作選擇寫法。案例取自一支磁碟監控程式，對照的對象是 Dart 的 `ServerSocket`。

只有一個背景執行緒要停止時，用 channel 送出要求就夠，寫法在 [停止背景執行緒並完成收尾：停止要求、recv_timeout 與 join](/programming/rust/basic/06-threads/stopping-threads/)。`Mutex` 的用法在 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。`async` 伺服器的關閉在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)。正式的程式還要接收作業系統的結束訊號，收到之後由主執行緒呼叫本篇的 `close`；沒有接收時，按 Ctrl+C 會直接結束程式，本篇的關閉步驟與 `Drop` 都不會執行。寫法在 [用執行緒的程式接收 Ctrl+C 與 SIGTERM：交給主執行緒關閉、處理函式的限制與第二次 Ctrl+C](/programming/rust/advanced/stop-signals-in-threads/)。

除了標明取自磁碟監控程式的片段，範例都是完整的程式，可以整段貼進 `src/main.rs` 執行。輸出取自 rustc 1.101.0 與 macOS 15.3。

## Condvar：等待其他執行緒改變資料

一個執行緒要等到共用的資料符合某個條件時，例如剩下的工作數是 0，可以反覆鎖定、檢查、解鎖，但這會占用 CPU，或因為兩次檢查之間的睡眠而延遲。`Condvar`（condition variable，條件變數）讓執行緒睡著，直到其他執行緒通知它：

```rust
use std::sync::{Arc, Condvar, Mutex};
use std::thread;
use std::time::Duration;

struct Active {
    count: Mutex<u32>,
    one_left: Condvar,
}

fn main() {
    let active = Arc::new(Active {
        count: Mutex::new(3),
        one_left: Condvar::new(),
    });
    for number in 1..=3 {
        let active = Arc::clone(&active);
        thread::spawn(move || {
            thread::sleep(Duration::from_millis(100 * number));
            let mut count = active.count.lock().unwrap();
            *count -= 1;
            println!("第 {number} 項做完，剩 {count}");
            active.one_left.notify_all();
        });
    }

    let mut count = active.count.lock().unwrap();
    while *count > 0 {
        count = active.one_left.wait(count).unwrap();
    }
    println!("全部做完");
}
```

```text
第 1 項做完，剩 2
第 2 項做完，剩 1
第 3 項做完，剩 0
全部做完
```

`Condvar` 與一個 `Mutex` 搭配使用，`Mutex` 保護判斷條件時要讀的資料，這裡是 `count`。`wait` 取走 `count` 這個 `MutexGuard`，解鎖並睡著，這兩件事之間不會有其他執行緒插入；收到通知之後重新鎖定，再把 `MutexGuard` 交回來。如果睡著時仍然持有鎖，做完工作的執行緒拿不到鎖、無法修改 `count`，等待的執行緒也就等不到通知，兩邊都會一直停住。

`notify_all` 叫醒所有等待的執行緒，`notify_one` 只叫醒其中一個。等待的執行緒各自檢查不同的條件時，用 `notify_one` 可能叫醒條件不成立的那一個，其他的繼續睡，所以不確定時用 `notify_all`。

這個例子只等待固定的三項工作，用三個 `JoinHandle` 各呼叫一次 `join` 也能做到。`Condvar` 適合數量會變動、或等待要有時間上限的情形，伺服器的連線兩者都符合。

## 等待時檢查條件的理由

等待三項工作的範例把 `wait` 放在 `while` 裡，每次醒來都重新檢查 `count`，因為收到通知不代表條件已經成立：三項工作只做完一項時也會通知，系統也可能在沒有通知時叫醒執行緒，稱為虛假喚醒（spurious wakeup）。反過來，條件可能在開始等待之前就已經成立，這時不會再有通知：

```rust
use std::sync::{Condvar, Mutex};
use std::time::Duration;

fn main() {
    let is_done = Mutex::new(false);
    let changed = Condvar::new();

    // 在開始等待之前就已經完成並通知
    *is_done.lock().unwrap() = true;
    changed.notify_all();

    let limit = Duration::from_millis(200);
    let state = is_done.lock().unwrap();
    let (state, result) = changed.wait_timeout(state, limit).unwrap();
    println!("不檢查條件，逾時 {}", result.timed_out());

    let (_state, result) = changed
        .wait_timeout_while(state, limit, |is_done| !*is_done)
        .unwrap();
    println!("檢查條件，逾時 {}", result.timed_out());
}
```

```text
不檢查條件，逾時 true
檢查條件，逾時 false
```

通知不會保留下來，沒有人在等待時送出的通知就消失了。`wait_timeout_while` 在睡著之前先檢查條件，條件已經成立時立刻回傳，醒來之後也會自己重新檢查。它的閉包回傳 `true` 表示「還要繼續等」，方向與「完成了沒有」相反，寫錯時會立刻回傳或等到逾時。

`wait_timeout_while` 另外接受時間上限，並回傳一個值，用 `timed_out()` 判斷是不是因為逾時才結束。關閉程式時需要這個上限：等待的對象包含別人的程式時，對方可能一直不回應，沒有上限時關閉就不會完成。

## 伺服器依序關閉的完整範例

以下的伺服器替每條連線建立一個執行緒，每收到一行就花 200 毫秒處理，再回應一行。`main` 建立一條閒置的連線與一條正在處理的連線，再關閉伺服器。位址裡的連接埠寫 0，由系統分配一個沒有使用的連接埠，再用 `local_addr` 取得實際的位址：

```rust
use std::collections::HashMap;
use std::io::{BufRead, BufReader, Read, Write};
use std::net::{Shutdown, SocketAddr, TcpListener, TcpStream};
use std::sync::{Arc, Condvar, Mutex, PoisonError};
use std::thread::{self, JoinHandle};
use std::time::Duration;

#[derive(Default)]
struct State {
    is_closed: bool,
    next_id: u64,
    streams: HashMap<u64, TcpStream>,
}

#[derive(Default)]
struct Connections {
    state: Mutex<State>,
    one_left: Condvar,
}

struct Slot {
    connections: Arc<Connections>,
    id: u64,
}

impl Drop for Slot {
    fn drop(&mut self) {
        // drop 裡不可以再 panic，所以先前有執行緒持有鎖時 panic 也照常使用
        let state = self.connections.state.lock();
        let mut state = state.unwrap_or_else(PoisonError::into_inner);
        state.streams.remove(&self.id);
        self.connections.one_left.notify_all();
    }
}

struct Server {
    address: SocketAddr,
    connections: Arc<Connections>,
    accepting: JoinHandle<()>,
}

impl Server {
    fn start() -> std::io::Result<Self> {
        let listener = TcpListener::bind("127.0.0.1:0")?;
        let address = listener.local_addr()?;
        let connections = Arc::new(Connections::default());
        let shared = Arc::clone(&connections);
        let accepting = thread::spawn(move || accept_all(&listener, &shared));
        Ok(Self {
            address,
            connections,
            accepting,
        })
    }

    fn close(self, grace: Duration) {
        // 不再讀取新的要求，已經讀進程式的仍可回應
        self.connections.shut_down(Shutdown::Read);

        // 等待處理中的要求，最多等 grace
        let state = self.connections.state.lock().unwrap();
        let (state, result) = self
            .connections
            .one_left
            .wait_timeout_while(state, grace, |state| !state.streams.is_empty())
            .unwrap();
        let left = state.streams.len();
        println!("逾時 {}，剩下 {left} 條連線", result.timed_out());
        drop(state);

        // 中斷還沒結束的連線。讀取方向已經關閉，所以只關寫入方向
        self.connections.shut_down(Shutdown::Write);

        // 自己連一次，叫醒停在等待新連線的執行緒。連不上時它不會醒來，所以不等待
        if TcpStream::connect(self.address).is_ok() {
            self.accepting.join().unwrap();
            println!("不再接受連線");
        }
    }
}

impl Connections {
    fn add(self: &Arc<Self>, stream: &TcpStream) -> std::io::Result<Option<Slot>> {
        let stream = stream.try_clone()?;
        let mut state = self.state.lock().unwrap();
        if state.is_closed {
            return Ok(None);
        }
        let id = state.next_id;
        state.next_id += 1;
        state.streams.insert(id, stream);
        Ok(Some(Slot {
            connections: Arc::clone(self),
            id,
        }))
    }

    fn shut_down(&self, how: Shutdown) {
        let mut state = self.state.lock().unwrap();
        state.is_closed = true;
        for stream in state.streams.values() {
            // 對方已經離開，或這個方向已經關閉時會失敗，都不必再處理
            let _ = stream.shutdown(how);
        }
    }
}

fn accept_all(listener: &TcpListener, connections: &Arc<Connections>) {
    for stream in listener.incoming() {
        if connections.state.lock().unwrap().is_closed {
            return;
        }
        let Ok(stream) = stream else { continue };
        let Ok(Some(slot)) = connections.add(&stream) else {
            continue;
        };
        thread::spawn(move || {
            let _slot = slot;
            answer(&stream);
        });
    }
}

fn answer(mut stream: &TcpStream) {
    for line in BufReader::new(stream).lines() {
        let Ok(line) = line else { return };
        thread::sleep(Duration::from_millis(200));
        if writeln!(stream, "{line} 的回應").is_err() {
            return;
        }
    }
}

fn main() -> std::io::Result<()> {
    let server = Server::start()?;
    let _idle = TcpStream::connect(server.address)?;
    let mut busy = TcpStream::connect(server.address)?;
    writeln!(busy, "查詢")?;
    thread::sleep(Duration::from_millis(50));

    server.close(Duration::from_secs(1));

    let mut response = String::new();
    busy.read_to_string(&mut response)?;
    println!("收到：{:?}", response.trim_end());
    Ok(())
}
```

```text
逾時 false，剩下 0 條連線
不再接受連線
收到："查詢 的回應"
```

`Connections` 保存目前的連線，`add` 登記一條並回傳 `Slot`，`Slot` 釋放時移除那一條並通知；這種用 `Drop` 歸還的寫法在 [用 Drop 歸還資源：離開函式的路徑、不會執行的情形與歸還失敗](/programming/rust/advanced/returning-resources-with-drop/)。`streams` 裡放的是用 `try_clone` 產生的另一份連線，與處理它的執行緒使用同一條連線，所以 `close` 可以從別的執行緒關閉它。`self: &Arc<Self>` 表示這個方法要經由 `Arc` 呼叫，才能再 `clone` 一份交給 `Slot`。

處理連線的閉包裡要寫 `let _slot = slot;`。閉包只捕捉用到的變數，少了這一行，`slot` 不會移進執行緒，迴圈那一輪結束時就歸還，`close` 便等不到處理中的要求。`close` 取得 `self` 的所有權，呼叫之後 `server` 就不能再使用，編譯器因此會擋下「關閉之後又使用」與「關閉兩次」。

把 `main` 裡的上限從 1 秒改成 50 毫秒，處理中的要求來不及完成，連線被中斷，用戶端收到空的內容：

```text
逾時 true，剩下 1 條連線
不再接受連線
收到：""
```

這個範例省略了幾件正式的伺服器要處理的事：連線數的上限、每一行的長度上限，以及 `incoming` 連續回傳錯誤時的等待。`incoming` 的每一輪呼叫 `accept` 等待一條新連線，錯誤持續出現而迴圈沒有等待時，會不停重試並占滿 CPU。

## 關閉步驟的順序與理由

`close` 的步驟之間有依賴。下表寫出每一步讓哪一種等待結束，以及它排在這個位置的理由：

| 步驟                       | 讓哪一種等待結束                                             | 排在這個位置的理由                                                                                             |
| -------------------------- | ------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------- |
| 標記已關閉，並關閉讀取方向 | 停在讀取的執行緒讀到結尾，離開迴圈                           | 標記之後不再登記新的連線，連線數只會減少，下一步的等待才有結束的時候。寫入方向還開著，處理中的回應仍然送得出去 |
| 等待連線數歸零，設時間上限 | `close` 自己的等待，由 `Slot` 釋放時的通知叫醒，或到上限結束 | 排在中斷之前，處理中的要求才有時間完成                                                                         |
| 關閉寫入方向               | 停在寫入的執行緒得到錯誤，離開迴圈                           | 排在等待之後，只影響超過上限的連線                                                                             |
| 自己連線一次               | 停在等待新連線的執行緒醒來，檢查標記之後結束                 | 標準函式庫不能取消等待中的 `incoming`。排在標記之後，執行緒醒來時才知道要結束                                  |

關閉讀取方向時，已經送達而程式還沒讀取的要求也會丟掉（macOS 的測試結果），對方要能重新送出。正在計算、沒有停在讀取或寫入的執行緒，不受這幾步影響，要等到它下一次讀取或寫入才會結束。`close` 不等待它，程式結束時它跟著中止。

中斷連線時只關閉寫入方向，沒有寫成同時關閉兩個方向的 `Shutdown::Both`，因為在 macOS 上，讀取方向已經關閉的連線再呼叫它會得到錯誤，寫入方向也不會關閉。磁碟監控程式的第一版就這樣寫，結果中斷沒有生效而且沒有任何訊息，原因與測試的方法在 [用 let _ 略過錯誤的條件：中斷連線失效的案例與控制先後的測試](/programming/rust/advanced/ignored-errors/)。

設計執行緒的程式時，每加入一種等待，就要同時決定關閉時怎麼讓停在那裡的執行緒醒來：讀取與寫入用 `shutdown`，等待新連線用一次連線，等待資料符合條件用 `Condvar`，等待 channel 的訊息則釋放全部傳送端，或送出停止的要求。

好幾個執行緒共用同一個接收端時，一則停止的要求只會停止其中一個，要送出與執行緒相同的數量，或釋放全部傳送端。兩種做法都會先處理 channel 裡還沒開始的工作；只想等進行中的工作時，另外用一個 `AtomicBool` 記錄已經關閉，執行緒取出工作之後先檢查它，作用與範例的 `is_closed` 相同。

## 案例：磁碟監控程式的關閉流程

一支磁碟監控程式用同樣的步驟關閉它的連線。它有兩個連線入口，一個給顯示資料的畫面，一個給 AI 工具，各由一個 `Listener` 管理，最多各 8 條連線。`Listener` 的角色相當於範例的 `Server`，`stop_reading`、`wait_until_empty` 與 `disconnect_all` 對應範例的關閉讀取、等待與中斷。與範例不同的是，中斷與叫醒寫在 `Listener` 的 `Drop`：

```rust
pub fn close(self, grace: Duration) {
    self.connections.stop_reading();
    self.connections.wait_until_empty(grace);
    // self 在這裡離開作用範圍，由 drop 完成其餘的工作
}

impl Drop for Listener {
    fn drop(&mut self) {
        self.connections.disconnect_all();
        // 標準程式庫不能取消等待中的 accept，所以自己連一次把它叫醒，它會發現已經關閉。
        // 連不上時那個執行緒留著也不處理連線，不影響其他部分
        let _ = UnixStream::connect(&self.file.0);
        // 省略：寫日誌
    }
}
```

這樣安排時，擁有 `Listener` 的執行緒 panic、沒有呼叫 `close`，連線仍然會中斷，只是不等待處理中的要求。這時讀取方向還沒關閉，所以 `disconnect_all` 分別關閉讀取與寫入兩個方向；經由 `close` 進來時讀取方向已經關閉，再關一次會得到錯誤，略過它不影響接著關閉寫入方向。

`file` 欄位是 socket 檔案，也就是同一台電腦的程式互相連線時使用的位址，釋放時會刪除。欄位在 `drop` 執行完之後才釋放，所以自己連線的那一步在刪除檔案之前，連線才找得到位址。

關閉整支程式時，磁碟監控程式先把進行中的事件寫進檔案，才依序關閉兩個連線入口，因為事件紀錄比回應查詢重要：事件沒有寫進檔案就遺失，查詢中斷之後可以重新送出。

## Dart 關閉 ServerSocket 的做法

Dart 的連線處理在同一個 isolate 裡以非同步的方式執行，等待期間不占住執行緒。呼叫 `ServerSocket.close()` 之後，監聽新連線的迴圈就會結束，不必自己連線一次；等待處理中的要求可以寫成 `Future.wait(...)` 加上 `.timeout(...)`，不需要鎖與通知。Rust 的執行緒等待時停在一個呼叫裡，所以每一種等待都要準備讓那個呼叫返回的方法。

## 依要等待的工作選擇等待的寫法

負責關閉的一方怎麼等待其他工作完成，從工作的數量與是否需要上限可以判斷：

- **數量固定的執行緒，而且確定會結束**：逐一呼叫 `JoinHandle` 的 `join`。`join` 沒有時間上限，所以前提是每一個都會結束。
- **一個執行緒的一項結果，等待要有上限**：channel 的 `recv_timeout` 同時交付結果與時間上限，寫法在 [用 channel 在執行緒之間傳送資料：mpsc、接收結束的條件與等待上限](/programming/rust/basic/06-threads/channel/)。
- **數量會變動的工作，或數量固定但等待要有上限**：用 `Mutex` 保存目前的數量，搭配 `Condvar` 的 `wait_timeout_while`，等待的一方只需要檢查數量，不必保存每一個 `JoinHandle`。
- **連線數很多，或已經使用 `async` 的套件**：執行環境可以取消停在 `.await` 的工作，不必逐一叫醒；要讓處理中的要求做完，用套件提供的關閉功能等待，並自己設時間上限，寫法在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)。同步的程式怎麼接上 `async`，在 [在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消](/programming/rust/advanced/blocking-work-in-async/)。

時間上限取決於中斷的代價與使用者願意等多久。磁碟監控程式的每個連線入口最多等 1 秒；查詢中斷之後可以重新送出，所以上限可以短。要求會修改資料、中斷之後無法判斷有沒有完成時，需要更長的上限，或讓對方能查詢上次的結果。
