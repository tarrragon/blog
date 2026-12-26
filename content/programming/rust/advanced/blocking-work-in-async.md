---
title: "在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消"
date: 2026-12-26
description: "說明同步的讀取為什麼會讓整個 async 程式停住、怎麼用 spawn_blocking 移到其他執行緒、怎麼用 Semaphore 限制同時執行的數量，以及呼叫的一方取消或程式結束時，已經開始的工作是否繼續執行、名額何時歸還，並說明什麼時候用執行緒、什麼時候用 async"
weight: 9
tags: ["rust", "async", "tokio", "concurrency", "dart"]
---

使用 `async` 的套件時，專案裡已經寫好的程式可能仍是同步的，例如用標準函式庫讀取檔案或連線。本篇說明同步的工作為什麼會讓其他 `async` 工作停住、Rust 的 `async` 函式什麼時候開始執行、用 `spawn_blocking` 移到其他執行緒、用 `Semaphore` 限制同時執行的數量、取消之後工作與名額的狀態、程式結束時如何處理未完成的工作，以及什麼時候用執行緒、什麼時候用 `async`。案例取自一支磁碟監控程式的查詢工具，對照的對象是 Dart 的 `Future` 與 isolate。

本篇假設讀者用過某一種語言的 `async`／`await`，例如 Dart，不說明 Rust 的 `Future` 怎麼實作。把資料移進另一個執行緒的條件在 [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/)。

Rust 的標準函式庫只定義 `async` 的語法與介面，執行 `async` 函式的執行環境（runtime）由套件提供，本篇使用 `tokio`。範例要先加入套件：

```bash
cargo add tokio --features macros,rt,sync,time
```

`tokio` 預設不啟用任何選用功能（說明在 [Cargo.toml 的相依設定：選用功能、測試專用的相依與要求的 Rust 版本](/programming/rust/basic/01-basics/cargo-dependencies/)），要用的以 `--features` 列出：`macros` 提供 `#[tokio::main]`，`rt` 是執行環境，`sync` 與 `time` 提供 `Semaphore` 與計時。除了標明取自磁碟監控程式的片段，範例都是完整的程式，可以整段貼進 `src/main.rs` 執行。輸出取自 rustc 1.101.0 與 tokio 1.55.0。

## 同步的工作對其他 async 工作的影響

`async` 函式只在 `.await` 的位置讓出執行緒，讓同一個執行緒上的其他工作執行。呼叫同步的函式時沒有 `.await`，等待期間執行緒就停在那裡，稱為阻塞（blocking）：

```rust
use std::time::Duration;
use tokio::time::sleep;

fn query() -> u32 {
    std::thread::sleep(Duration::from_millis(300));
    42
}

async fn answer() {
    let result = query();
    println!("查詢結果 {result}");
}

async fn other_messages() {
    for number in 1..=2 {
        sleep(Duration::from_millis(50)).await;
        println!("處理第 {number} 則訊息");
    }
}

#[tokio::main(flavor = "current_thread")]
async fn main() {
    tokio::join!(answer(), other_messages());
}
```

```text
查詢結果 42
處理第 1 則訊息
處理第 2 則訊息
```

`#[tokio::main(flavor = "current_thread")]` 讓 `main` 可以寫成 `async`，並用一個執行緒執行所有工作；`tokio::join!` 同時進行兩個 `async` 函式，等兩者都完成。`query` 用 `std::thread::sleep` 代表同步的讀取。兩則訊息本來在 50 與 100 毫秒時就能處理，卻等到查詢結束之後才開始。

Dart 的行為相同：在 `async` 函式裡呼叫 `readAsStringSync` 這類同步的方法時，同一個 isolate 的計時器與其他事件都要等它結束。差別在名稱：Dart 的檔案與連線預設是非同步的，同步的版本在名稱裡寫出 `Sync`；Rust 標準函式庫的 `std::fs`、`std::net` 與 `std::thread::sleep` 都是同步的，從名稱看不出來，編譯器也不會提醒。

`tokio` 也可以使用多個執行緒，做法是啟用 `rt-multi-thread` 功能並省略 `flavor`。這時用 `tokio::spawn` 分開建立的工作，一個停住時其他的還能在別的執行緒繼續，所以測試時不容易發現有同步的呼叫；同時停住的工作與執行緒一樣多時，其他工作仍然無法執行。`tokio::join!` 裡的函式屬於同一個工作，即使有多個執行緒，一個停住時另一個也要等。

## Rust 與 Dart 的 async 函式開始執行的時機

Dart 呼叫 `async` 函式時就開始執行。Rust 呼叫 `async` 函式只得到一個還沒開始的 `Future`，要用 `.await`、`tokio::join!` 或 `tokio::spawn` 才會執行：

```rust
use std::time::Duration;
use tokio::time::sleep;

async fn step(name: &str) {
    println!("{name} 開始");
    sleep(Duration::from_millis(50)).await;
    println!("{name} 完成");
}

#[tokio::main(flavor = "current_thread")]
async fn main() {
    let first = step("第一項");
    let second = step("第二項");
    println!("呼叫之後");
    first.await;
    second.await;
    let _ = step("第三項");
}
```

```text
呼叫之後
第一項 開始
第一項 完成
第二項 開始
第二項 完成
```

同樣的寫法在 Dart 會先印出兩項的「開始」，兩項同時進行；在 Rust 是第一項做完才開始第二項，要同時進行就用 `tokio::join!`。第三項沒有 `.await`，完全沒有執行，而且 `let _ =` 讓編譯器不提出警告。

## spawn_blocking：把同步的工作移到其他執行緒

`spawn_blocking` 把閉包交給另外一組執行緒，並回傳可以 `.await` 的 `JoinHandle`。把查詢範例的 `answer` 改成下面的寫法，其他部分不變：

```rust
async fn answer() {
    let result = tokio::task::spawn_blocking(query).await.unwrap();
    println!("查詢結果 {result}");
}
```

```text
處理第 1 則訊息
處理第 2 則訊息
查詢結果 42
```

等待查詢的是另一個執行緒，原本的執行緒在 `.await` 讓出，所以能繼續處理訊息。閉包 panic 時 `.await` 得到 `Err`，不會影響其他工作；`unwrap` 表示不預期它 panic。閉包要符合 `Send` 與 `'static`，理由與 `thread::spawn` 相同，所以要共用的資料用 `Arc` 交給它。

`spawn_blocking` 適合「大部分時間在等待」的工作。`tokio` 需要時會一直增加這一組執行緒，預設的上限是 512 個；長時間占用 CPU 的計算交給它時，同時執行的數量可能遠超過 CPU 的核心數，要另外限制數量，或使用專門分配計算工作的套件，例如 `rayon`。

## 用 Semaphore 限制同時執行的數量

合理的同時數量取決於被查詢的一方能接受多少，例如資料庫或另一支程式能接受的連線數，這個數量可能遠低於 `spawn_blocking` 的執行緒上限。`Semaphore` 保存固定數量的名額，取得名額之後才能執行：

```rust
use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::Duration;
use tokio::sync::Semaphore;
use tokio::task::{JoinSet, spawn_blocking};

#[derive(Default)]
struct Usage {
    now: AtomicUsize,
    most: AtomicUsize,
}

fn query(usage: &Usage) {
    let now = usage.now.fetch_add(1, Ordering::SeqCst) + 1;
    usage.most.fetch_max(now, Ordering::SeqCst);
    std::thread::sleep(Duration::from_millis(50));
    usage.now.fetch_sub(1, Ordering::SeqCst);
}

#[tokio::main(flavor = "current_thread")]
async fn main() {
    let usage = Arc::new(Usage::default());
    let slots = Arc::new(Semaphore::new(2));
    let mut calls = JoinSet::new();
    for _ in 0..6 {
        let usage = Arc::clone(&usage);
        let slots = Arc::clone(&slots);
        calls.spawn(async move {
            let _slot = slots.acquire().await.unwrap();
            spawn_blocking(move || query(&usage)).await.unwrap();
        });
    }
    calls.join_all().await;
    println!("最多同時 {} 個", usage.most.load(Ordering::SeqCst));
}
```

輸出是 `最多同時 2 個`。`Usage` 用兩個可以由好幾個執行緒同時修改的整數，記錄目前與最多同時執行幾個查詢，`Ordering::SeqCst` 讓所有執行緒看到相同的先後順序。`JoinSet` 保存一組 `async` 工作，`join_all` 等待全部完成。`acquire` 只在 `Semaphore` 被關閉時才失敗，這裡沒有關閉它，所以用 `unwrap`。

名額在 `spawn_blocking` 之前取得。`acquire().await` 等待時不占用執行緒，六個查詢同時最多占用兩個執行緒；先進入 `spawn_blocking` 再等待名額時，每個排隊的查詢都占住一個執行緒。

名額要由 `_slot` 這個變數持有。寫成 `let _ = slots.acquire().await.unwrap();` 時沒有變數持有它，名額當場歸還，同樣的程式輸出 `最多同時 6 個`，而且沒有警告。兩種寫法的差別在 [用 Drop 歸還資源：離開函式的路徑、不會執行的情形與歸還失敗](/programming/rust/advanced/returning-resources-with-drop/) 的〈let _ 造成的立刻釋放〉。

## 取消之後工作與名額的狀態

`async` 工作可以在 `.await` 的位置取消，例如 `timeout` 到時間就不再執行它，並釋放它的區域變數。Dart 的 `future.timeout` 只讓等待的一方得到 `TimeoutException`，原本的 `async` 函式仍會繼續執行。Rust 已經開始的 `spawn_blocking` 工作在另一個執行緒，不受影響，會繼續做完。名額留在 `async` 函式裡時，取消當下就歸還；移進閉包時，查詢做完才歸還：

```rust
use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::Duration;
use tokio::sync::Semaphore;
use tokio::task::spawn_blocking;
use tokio::time::{sleep, timeout};

static RUNNING: AtomicUsize = AtomicUsize::new(0);

fn query() {
    RUNNING.fetch_add(1, Ordering::SeqCst);
    std::thread::sleep(Duration::from_millis(300));
    RUNNING.fetch_sub(1, Ordering::SeqCst);
}

async fn slot_in_async(slots: Arc<Semaphore>) {
    let _slot = slots.acquire().await.unwrap();
    spawn_blocking(query).await.unwrap();
}

async fn slot_in_thread(slots: Arc<Semaphore>) {
    let slot = slots.acquire_owned().await.unwrap();
    spawn_blocking(move || {
        let _slot = slot;
        query();
    })
    .await
    .unwrap();
}

fn report(name: &str, slots: &Semaphore) {
    let running = RUNNING.load(Ordering::SeqCst);
    println!("{name}：執行中 {running}，剩餘名額 {}", slots.available_permits());
}

#[tokio::main(flavor = "current_thread")]
async fn main() {
    let limit = Duration::from_millis(100);
    let slots = Arc::new(Semaphore::new(1));

    let _ = timeout(limit, slot_in_async(Arc::clone(&slots))).await;
    report("名額在 async 函式", &slots);

    sleep(Duration::from_millis(400)).await;
    let _ = timeout(limit, slot_in_thread(Arc::clone(&slots))).await;
    report("名額在閉包", &slots);
}
```

```text
名額在 async 函式：執行中 1，剩餘名額 1
名額在閉包：執行中 1，剩餘名額 0
```

`slot_in_async` 在逾時的時候釋放 `_slot`，查詢還在執行，名額卻已經歸還，下一個查詢可以立刻開始，實際同時執行的數量就超過上限。`slot_in_thread` 用 `acquire_owned` 取得不借用 `Semaphore` 的名額，才符合 `'static`，可以移進閉包，查詢做完才歸還。`move` 只移動閉包裡用到的變數，所以閉包裡要寫 `let _slot = slot;`；少了這一行，程式仍然能編譯，名額卻留在 `async` 函式裡，取消當下就歸還。

替一組工作設逾時的時候，排隊中的工作要一起取消。`JoinSet` 釋放時會取消裡面還沒做完的 `async` 工作，所以替 `join_all` 加上 `timeout` 時，逾時之後排隊的查詢不會再開始；用 `tokio::spawn` 建立而只保存 `JoinHandle` 時，釋放 `JoinHandle` 不會取消工作，排隊的查詢仍會陸續開始。

逾時也只代表呼叫的一方不再等待。同步的工作要在時間內結束時，時間上限要設在工作本身，例如先決定截止時間，每次讀取之前把連線的讀取上限設成剩餘的時間。

## 程式結束時未完成的工作

執行環境釋放時，預設會等待已經開始的 `spawn_blocking` 工作做完。不想等待時呼叫 `shutdown_background`：

```rust
use std::time::{Duration, Instant};
use tokio::runtime::Builder;
use tokio::task::spawn_blocking;
use tokio::time::sleep;

fn run(is_background: bool) {
    let started = Instant::now();
    let runtime = Builder::new_current_thread().enable_all().build().unwrap();
    runtime.block_on(async {
        spawn_blocking(|| std::thread::sleep(Duration::from_millis(500)));
        sleep(Duration::from_millis(50)).await;
    });
    if is_background {
        runtime.shutdown_background();
    } else {
        drop(runtime);
    }
    println!("等了 500 毫秒以上：{}", started.elapsed() >= Duration::from_millis(500));
}

fn main() {
    run(false);
    run(true);
}
```

```text
等了 500 毫秒以上：true
等了 500 毫秒以上：false
```

程式用 `Builder` 建立執行環境，`enable_all` 啟用計時等功能，`block_on` 在一般的函式裡執行 `async` 工作，直到它完成；`#[tokio::main]` 產生的就是這兩步。使用 `#[tokio::main]` 時，執行環境在 `main` 的最後釋放，也會等待，所以一個一直沒有回應的同步讀取會讓程式無法結束。這與 `thread::spawn` 不同：`main` 結束時，`thread::spawn` 建立而還沒做完的執行緒直接中止。

結果是否還有用，是選擇等待與否的依據：發出查詢的一方已經離開時，做完也沒有人接收，可以不等；工作正在寫入檔案時，不等待就可能留下不完整的內容。介於兩者之間時，`shutdown_timeout` 等待一段指定的時間。`#[tokio::main]` 沒有提供執行環境的變數，要呼叫這兩個方法時，像這個範例一樣用 `Builder` 建立。伺服器收到結束訊號之後，怎麼搭配時間上限使用 `shutdown_timeout`，在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)。

## 案例：磁碟監控程式的查詢工具

磁碟監控程式附有一支查詢工具，讓 AI 工具向執行中的磁碟監控程式（以下稱監控）查詢資料。AI 工具與它之間使用 MCP（Model Context Protocol）這個協定，協定的官方 Rust 套件是 `async`；它向監控查詢的部分則是同步的寫法：建立連線、送出一行、等待一行回應。兩者在這個函式接起來：

```rust
/// 同時執行的查詢數。監控最多接受 8 條連線，留一半給使用者同時開啟的其他 AI 工具。
const MAX_CONCURRENT_CALLS: usize = 4;

async fn run(&self, request: CallToolRequestParams) -> CallToolResult {
    // 名額在離開函式時歸還。從不關閉 Semaphore，所以不會失敗
    let _slot = self.slots.acquire().await;
    let tools = Arc::clone(&self.tools);
    let answer = spawn_blocking(move || {
        tools.call(&request.name, request.arguments.unwrap_or_default())
    });
    // 執行緒 panic 時得到 Err，只影響這次呼叫，程式繼續執行
    let answer = answer
        .await
        .unwrap_or_else(|_| Err(Failure::internal("查詢時發生錯誤")));
    // 省略：轉成回應
}
```

`tools` 提供各種查詢，`request` 是這次呼叫的名稱與參數，`Failure` 是這支程式的錯誤型別。`acquire` 回傳 `Result`，`_slot` 持有整個 `Result`，裡面就是名額。`tools.call` 回傳查詢的 `Result`，`.await` 又包了一層表示執行緒有沒有 panic；`unwrap_or_else` 拆開外層，panic 時換成一個查詢失敗的 `Err`，之後只需要處理一層。

這支工具用一個執行緒處理全部訊息，所以同步的查詢若直接寫在 `run` 裡，監控沒有回應時，整支工具會停在那裡，連其他訊息也無法處理，直到查詢的時間上限；這個上限多數是 3 秒，最長的一種是 10 秒。

名額的數量 4 來自另一端的限制，不是量測的結果：監控最多接受 8 條連線，超過的會直接關閉。AI 工具一次送出十個查詢時，沒有名額限制的寫法會有一部分失敗；有名額時，多的查詢排隊等待。

這支工具把名額放在 `async` 函式裡，沒有移進閉包，所以呼叫中途取消時，同時執行的查詢可能短暫超過 4 個。目前沒有遇到因此發生的錯誤。超出的查詢會用到留給其他 AI 工具的連線，每個查詢有時間上限，所以不會一直占用；其他工具同時用滿時，仍然可能額滿。程式結束時它呼叫 `shutdown_background`，因為送出查詢的 AI 工具已經離開。

## Dart 的 Isolate.run 與 spawn_blocking

Dart 處理同步工作的方法是 `Isolate.run`，它在另一個 isolate 執行閉包，原本的 isolate 可以繼續處理事件，角色與 `spawn_blocking` 相近。差別在資料：交給 isolate 的一般物件通常會複製，`spawn_blocking` 的閉包可以用 `Arc` 使用同一份資料，條件是型別符合 `Send` 與 `Sync`。

兩者使用的場合也不同。Dart 的檔案與連線本來就有非同步的版本，`Isolate.run` 主要用在耗時的計算；Rust 的標準函式庫與許多套件只有同步的版本，在 `async` 程式裡使用它們時就需要 `spawn_blocking`。

## 執行緒與 async 的選擇依據

選擇的依據是同時等待的數量、使用的套件是同步還是 `async`，以及工作主要是等待還是計算：

- **同時等待的數量少，套件也是同步的**：用標準函式庫的執行緒。程式依序寫就能讀懂，也不需要執行環境。磁碟監控程式接受連線的部分用的就是執行緒，每個連線入口最多 8 條。
- **同時等待的數量很大**：用 `async`。每個執行緒都有自己的堆疊，也就是保存區域變數與呼叫紀錄的記憶體，標準函式庫預設替每個執行緒預留 2 MiB 的範圍，實際占用的記憶體隨使用量增加；等待中的 `async` 工作只保存自己的狀態。數量在兩者之間時，先用執行緒寫，再量測記憶體與回應時間。
- **主要的流程由只提供 `async` 的套件執行**，例如接收訊息的迴圈：整支程式用 `async`，同步的部分放進 `spawn_blocking`。要改寫的只有交界的函式，其餘的同步程式不必修改；前面的查詢工具屬於這一種。
- **主要的流程是同步的，只在少數位置呼叫 `async` 的套件**：主要的流程維持同步，用 `Builder` 建立執行環境，在那些位置呼叫 `block_on`，它回傳 `async` 函式的結果，例如 `let answer = runtime.block_on(fetch());`。`block_on` 在 `async` 函式裡面呼叫時會 panic，訊息開頭是 `Cannot start a runtime from within a runtime`；已經在 `async` 函式裡時改用 `.await`。
- **工作主要是計算**：計算期間沒有 `.await` 可以讓出執行緒，`async` 不會讓它變快。執行緒的數量接近 CPU 核心數時，計算能分到各個核心；超過之後只增加切換的成本。

網路連線有 `async` 的版本，例如用 `tokio::net` 取代 `std::net`。改用它就不必占用另外的執行緒，也能在等待時取消，代價是改寫呼叫它的每一層函式。對方能接受的連線數沒有改變，所以同時執行的數量仍然要限制。檔案不同：`tokio::fs` 在背後使用的就是 `spawn_blocking`，已經開始的讀取同樣不能取消。

查詢工具沒有寫 `async` 版本來比較，保留同步的理由是每條連線一次只送出一個查詢，依序寫就能讀懂。
