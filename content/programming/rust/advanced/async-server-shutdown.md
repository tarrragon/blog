---
title: "async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入"
date: 2026-12-26
description: "說明用 axum 與 tokio 寫的伺服器怎麼接收結束訊號、停止接受連線並等待處理中的要求，時間上限為什麼無法中止 spawn_blocking 裡的寫入、怎麼準時結束並回傳結束碼，以及用戶端斷線時哪一種寫入會繼續、哪一種會中止"
weight: 10
tags: ["rust", "async", "tokio", "axum", "shutdown", "dart"]
---

部署新版本或重新啟動主機時，作業系統或 Docker 會送出結束訊號，要求伺服器結束。停止接受新工作、等待處理中的工作完成再結束，稱為正常關閉（見 [Graceful Shutdown](/backend/knowledge-cards/graceful-shutdown/) 卡）。本篇說明 `async` 伺服器怎麼接收這個訊號、停止接受連線並等待處理中的要求，沒有時間上限時關閉可能不會完成的原因，加上時間上限之後同步的寫入仍讓程式延後結束的案例，準時結束的兩種寫法，時間上限與容器等待時間的關係，以及用戶端斷線對寫入的影響。最後依要求的性質整理時間上限與結束方式的選擇依據。對照的對象是 Dart 的 `HttpServer`。

用執行緒處理連線的伺服器怎麼關閉，在 [多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒](/programming/rust/advanced/graceful-shutdown-condvar/)。`spawn_blocking` 的用法在 [在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消](/programming/rust/advanced/blocking-work-in-async/)。伺服器自己定期執行的工作怎麼一起停止，在 [async 伺服器的定期工作：停止通知、與關閉流程的銜接和不必等待的測試](/programming/rust/advanced/async-periodic-job/)。多台主機輪流更新時怎麼先把流量移走，不在本篇範圍。

案例取自一次伺服器選型的試驗：一個單人使用的伺服器，讓同一個人的幾台裝置保持相同的資料，收到裝置送來的變更之後寫入 SQLite。這支伺服器仍在試作，還沒有上線，本篇用到的是試驗程式的結果。範例使用 `axum` 這個 HTTP 伺服器套件，輸出取自 rustc 1.101.0、axum 0.8.9、tokio 1.55.0 與 macOS 15.3；結束訊號的寫法適用於 macOS 與 Linux，Windows 沒有 SIGTERM。

## 接收結束訊號並等待處理中的要求

SIGTERM 是 Unix 系統要求程式結束的訊號，按 Ctrl+C 送出的是另一種，稱為 SIGINT。程式沒有接收這兩種訊號時，作業系統直接中止它，處理中的要求沒有回應，`Drop` 也不會執行。在 Linux 容器裡以第一個程式的身分執行時（行程編號 1）是例外：沒有登記的 SIGTERM 會被忽略，程式繼續執行，直到容器的等待時間用完才被強制中止。以下的伺服器接收這兩種訊號，並把收到的要求內容「寫入」，寫入用等待兩秒代表。先建立專案：

```bash
cargo new upload-server
cd upload-server
cargo add axum@0.8
cargo add tokio@1 --features macros,rt-multi-thread,net,signal,sync,time
```

`tokio` 的功能裡，`signal` 接收訊號，`net` 提供非同步的網路連線，`macros` 提供 `#[tokio::main]` 與 `tokio::select!`，`rt-multi-thread` 是使用多個執行緒的執行環境（runtime，執行 `async` 工作的一方）；`sync` 與 `time` 提供之後的範例用到的 channel 與計時。把下面的程式貼進 `src/main.rs`：

```rust
use std::time::Duration;

use axum::{Router, body::Bytes, routing::post};
use tokio::net::TcpListener;
use tokio::signal::unix::{SignalKind, signal};
use tokio::task::spawn_blocking;

const SAVE_TIME: Duration = Duration::from_secs(2);

/// 代表同步的資料庫寫入。
fn save(body: &Bytes) {
    println!("開始寫入");
    std::thread::sleep(SAVE_TIME);
    println!("寫入完成，{} 位元組", body.len());
}

async fn upload(body: Bytes) -> &'static str {
    spawn_blocking(move || save(&body)).await.unwrap();
    "已儲存\n"
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let mut terminate = signal(SignalKind::terminate())?;
    let mut interrupt = signal(SignalKind::interrupt())?;
    let stop = async move {
        tokio::select! {
            _ = terminate.recv() => {}
            _ = interrupt.recv() => {}
        }
        println!("收到結束訊號");
    };

    let app = Router::new().route("/upload", post(upload));
    let listener = TcpListener::bind("127.0.0.1:8080").await?;
    axum::serve(listener, app)
        .with_graceful_shutdown(stop)
        .await?;
    println!("正常結束");
    Ok(())
}
```

用 `cargo run` 啟動之後，在另一個終端機送出要求，並在寫入完成之前送出 SIGTERM。`pkill` 依名稱尋找程式，`upload-server` 是專案的名稱：

```bash
curl --data abc http://127.0.0.1:8080/upload &
sleep 0.5
pkill -TERM upload-server
```

`curl` 收到 `已儲存`，伺服器印出：

```text
開始寫入
收到結束訊號
寫入完成，3 位元組
正常結束
```

`Router` 記錄網址與處理函式的對應，`Bytes` 是整個要求的內容，`axum::serve` 接受連線並執行 `upload`。`signal` 登記一種訊號，`recv().await` 等到訊號送達；`tokio::select!` 同時等待好幾個 `async` 工作，其中一個完成就執行對應的區塊，其他的取消。

`with_graceful_shutdown` 接受一個 `async` 區塊，這個區塊完成時就開始關閉：不再接受新的連線，關閉閒置的連線，等處理中的要求回應之後，`axum::serve` 的 `.await` 才返回。收到訊號之後再建立連線，得到的是連線遭拒。

登記訊號的兩行寫在 `main` 的最前面，登記失敗時程式就不會啟動。開始接受連線之前還有其他工作時，例如升級資料庫的結構，登記也要在它們之前。實測在一秒的準備工作期間送出 SIGTERM：準備之後才登記的程式直接被中止；先登記的程式做完準備，開始服務之後立刻正常結束，因為 `tokio` 保留了登記之後收到的訊號。在容器裡以行程編號 1 執行而晚登記時，結果又不同：系統忽略這段期間的訊號，試驗的伺服器照常啟動，停止容器時就會用完等待時間。準備工作需要很久時，先登記也不會讓它提早停下來，要在各步驟之間自己檢查有沒有收到要求。這項行為的測試方法在 [測試會結束自己行程的程式：子行程、結束碼、訊號與時間上限](/programming/rust/advanced/testing-process-exit/)。

`tokio` 登記之後，訊號原本「直接中止程式」的作用不會恢復，所以關閉進行中再按一次 Ctrl+C 不會有任何效果。關閉如果停在某一步，就只能用無法接收的 SIGKILL 強制中止。要讓第二次 Ctrl+C 立刻結束程式，做法與用執行緒的程式相同，就是再等待一次訊號，說明在 [用執行緒的程式接收 Ctrl+C 與 SIGTERM：交給主執行緒關閉、處理函式的限制與第二次 Ctrl+C](/programming/rust/advanced/stop-signals-in-threads/)。

## 沒有時間上限時停不下來的關閉

處理中的要求包括還沒收完內容的要求。用戶端宣告要傳送 100 位元組、只送出 3 位元組就停住時，`upload` 還沒開始執行，伺服器仍在等待剩下的內容：

```bash
(printf 'POST /upload HTTP/1.1\r\nHost: localhost\r\nContent-Length: 100\r\n\r\nabc'; sleep 60) | nc 127.0.0.1 8080
```

`nc` 建立連線並送出 `printf` 的內容，`sleep 60` 讓連線保持 60 秒。這時在第三個終端機執行 `pkill -TERM upload-server`，伺服器印出「收到結束訊號」之後，要等到 `nc` 在 60 秒後離開才會結束。手機在上傳途中失去網路時，也會留下這種連線。

標頭只送出一半的連線同樣會讓關閉一直等待，而且這時要求還沒有對應到任何處理函式。`axum::serve` 0.8.9 沒有替讀取標頭設定時限，也沒有提供設定的位置，在處理函式或 middleware 加上的時限都不涵蓋這一段。實測送出 `GET / HTTP/1.1` 與 `Host` 兩行、不送出結尾的空行，收到 SIGTERM 之後五秒仍未結束，用戶端中斷連線之後才結束；連上之後什麼都沒有送出的連線則會立刻關閉。平常執行時，這種連線也會一直占用資源，對外的伺服器通常由前面的反向代理限制讀取標頭的時間；用戶端直接連到伺服器時，改用 `hyper` 設定標頭時限的寫法在 [axum 伺服器的接收時限：上傳內容、標頭與不必等待的測試](/programming/rust/advanced/request-read-timeouts/)。

用戶端何時恢復不由伺服器決定，所以關閉要有自己的時間上限。

## 時間上限無法中止的同步寫入

加上時間上限時，容易想到的寫法是用 `tokio::select!` 同時等待「伺服器結束」與「收到訊號之後經過三秒」，執行先完成的那一個分支。把 `SAVE_TIME` 改成 8 秒，`main` 換成下面的內容。`oneshot` 是只傳送一次的 channel；為了簡短，之後的範例只接收 SIGTERM：

```rust
#[tokio::main]
async fn main() -> std::io::Result<()> {
    let mut terminate = signal(SignalKind::terminate())?;
    let (stopping, stopped) = tokio::sync::oneshot::channel();
    let stop = async move {
        terminate.recv().await;
        println!("收到結束訊號");
        // 接收端隨 main 結束，那時已經不需要通知
        let _ = stopping.send(());
    };
    let deadline = async {
        let _ = stopped.await;
        tokio::time::sleep(Duration::from_secs(3)).await;
    };

    let app = Router::new().route("/upload", post(upload));
    let listener = TcpListener::bind("127.0.0.1:8080").await?;
    let server = axum::serve(listener, app).with_graceful_shutdown(stop);
    tokio::select! {
        result = server => {
            result?;
            println!("正常結束");
        }
        _ = deadline => println!("超過時限"),
    }
    Ok(())
}
```

`stop` 收到訊號時經由 `stopping` 送出通知，`deadline` 從 `stopped` 收到通知之後才開始計算三秒，所以沒有收到訊號時不會計時。

用戶端的上傳停住時，這個時限有效：三秒之後印出「超過時限」，程式結束。寫入需要 8 秒時，結果不同：

```text
開始寫入
收到結束訊號
超過時限
寫入完成，3 位元組
```

程式在寫入開始約 8 秒之後才結束，而用戶端的連線在時限到時就中斷，沒有收到回應。伺服器結束之後，在同一個終端機執行 `echo $?` 可以看到結束碼，這裡是 0，與正常結束相同。成因是 `#[tokio::main]` 在 `main` 的最後釋放執行環境，執行環境預設會等待已經開始的 `spawn_blocking` 工作做完。`tokio::select!` 取消的是 `async` 工作，停在另一個執行緒裡的同步寫入無法取消。

「超過時限之後程式沒有結束」這種錯誤，編譯時沒有訊息，寫入很快的測試也不會發現，因為寫入在時限之前就完成了。只有同步的工作比時間上限更久時才看得到，例如資料庫被另一支程式鎖住，或磁碟很慢。

## 準時結束的兩種寫法

時間上限到了就要結束時，程式要明確放棄還在執行的同步工作。一種寫法是在時限到時呼叫 `std::process::exit(1)`，程式立刻中止，結束碼是 1。它的限制是所有的 `Drop` 都不執行，暫存檔與鎖定檔這類靠 `Drop` 清理的內容會留下來，後果與 [用 Drop 歸還資源：離開函式的路徑、不會執行的情形與歸還失敗](/programming/rust/advanced/returning-resources-with-drop/) 說明的相同。

另一種寫法是自己建立執行環境，用 `shutdown_timeout` 限制等待的時間。`run` 與被取消的 `async` 函式裡的值照常釋放，`Drop` 會執行，`main` 再依結果決定結束碼。`Runtime::new` 建立使用多個執行緒的執行環境，`block_on` 執行 `run` 直到它完成。以下是完整的程式：

```rust
use std::process::ExitCode;
use std::time::Duration;

use axum::{Router, body::Bytes, extract::State, routing::post};
use tokio::net::TcpListener;
use tokio::runtime::Runtime;
use tokio::signal::unix::{SignalKind, signal};
use tokio::sync::{mpsc, oneshot};
use tokio::task::spawn_blocking;

const SAVE_TIME: Duration = Duration::from_secs(8);
/// 收到訊號之後，等待處理中要求的上限。
const GRACE: Duration = Duration::from_secs(3);
/// 超過上限之後，再等待同步工作的時間。
const LAST_WAIT: Duration = Duration::from_millis(500);

/// 代表同步的資料庫寫入。
fn save(body: &Bytes) {
    println!("開始寫入");
    std::thread::sleep(SAVE_TIME);
    println!("寫入完成，{} 位元組", body.len());
}

async fn upload(State(working): State<mpsc::Sender<()>>, body: Bytes) -> &'static str {
    spawn_blocking(move || {
        // 寫入結束才釋放，用戶端斷線時也一樣
        let _working = working;
        save(&body);
    })
    .await
    .unwrap();
    "已儲存\n"
}

/// 全部的要求與寫入都在時限之內完成時，回傳 true。
async fn run() -> std::io::Result<bool> {
    let mut terminate = signal(SignalKind::terminate())?;
    let (stopping, stopped) = oneshot::channel();
    let stop = async move {
        terminate.recv().await;
        println!("收到結束訊號");
        // 接收端隨 run 結束，那時已經不需要通知
        let _ = stopping.send(());
    };
    let deadline = async {
        let _ = stopped.await;
        tokio::time::sleep(GRACE).await;
    };

    let (working, mut all_done) = mpsc::channel::<()>(1);
    let app = Router::new()
        .route("/upload", post(upload))
        .with_state(working);
    let listener = TcpListener::bind("127.0.0.1:8080").await?;
    let server = async {
        axum::serve(listener, app)
            .with_graceful_shutdown(stop)
            .await?;
        // 傳送端全部釋放時返回，代表沒有寫入還在執行
        all_done.recv().await;
        Ok(true)
    };
    tokio::select! {
        result = server => result,
        _ = deadline => Ok(false),
    }
}

fn main() -> ExitCode {
    let runtime = Runtime::new().unwrap();
    let result = runtime.block_on(run());
    runtime.shutdown_timeout(LAST_WAIT);
    match result {
        Ok(true) => {
            println!("正常結束");
            ExitCode::SUCCESS
        }
        Ok(false) => {
            println!("超過時限，不再等待");
            ExitCode::from(3)
        }
        Err(error) => {
            eprintln!("伺服器無法執行：{error}");
            ExitCode::FAILURE
        }
    }
}
```

寫入需要 8 秒時，程式在收到訊號約 3.5 秒之後結束，結束碼是 3：

```text
開始寫入
收到結束訊號
超過時限，不再等待
```

`shutdown_timeout` 最多等待 0.5 秒，時間到了就返回，寫入的執行緒還在執行；`main` 返回時整支程式結束，那個執行緒跟著中止，它持有的值不會執行 `Drop`。寫入剛好在這 0.5 秒內完成時，資料已經存好而結束碼仍然是 3，所以結束碼 3 只表示有要求超過時限，不表示資料沒有寫入。`SAVE_TIME` 改回 2 秒時，寫入在時限內完成，用戶端收到回應，結束碼是 0。

結束碼 3 是這個範例自己選的數字，用來與無法啟動時的 1（`ExitCode::FAILURE`）分開。

`working` 與 `all_done` 讓關閉流程等待用戶端已經斷線的寫入。`axum::serve` 只等待還連著的要求，用戶端離開之後，還在 `spawn_blocking` 裡的寫入不算在內。拿掉這兩個變數，在寫入途中先中斷 `curl` 再送出 SIGTERM，程式約 0.5 秒之後就印出「正常結束」，結束碼是 0，而寫入沒有做完。`with_state` 把 `working` 這個傳送端交給 `upload`，每個要求得到一份複製品，寫入的閉包持有它直到寫入結束；接收端的 `recv` 在全部的傳送端都釋放之後才返回，所以同一個時限也涵蓋這些寫入。這裡用 channel 只是為了知道傳送端何時全部釋放，沒有傳送任何內容；`tokio-util` 套件的 `TaskTracker` 是專門做這件事的型別。

採用 `exit(1)` 的寫法時，也要讓關閉流程這樣等待。否則寫入的用戶端已經斷線時，`main` 會在時限之前先返回，再由 `#[tokio::main]` 等到寫入做完，`exit` 沒有機會執行，時限也就沒有生效。

放棄寫入的前提是寫到一半的內容不會被當成完整的資料。資料庫的交易把一組變更當成一個單位，提交之前結束就全部撤銷（見 [Transaction（交易）](/backend/knowledge-cards/transaction/) 卡），所以 SQLite 的交易符合這項前提：試驗的伺服器在交易提交之前呼叫 `exit(1)` 結束，重新開啟資料庫之後，那次交易的資料一筆都沒有，資料庫的完整性檢查也通過。直接寫入一般的檔案時不符合，要先寫進暫存檔，完成之後再改名。這項試驗結束的是程式，作業系統仍在執行，結果不能推論到突然斷電的情形。怎麼用自動化的測試確認程式把全部的寫入放進同一個交易，在 [強制終止伺服器的測試：中斷時刻的證據、對照用的錯誤實作與測不到的範圍](/testing/05-test-design-judgment/crash-interruption-test/)。

## 時間上限與容器的等待時間

執行伺服器的一方也有自己的等待時間。`docker stop` 送出 SIGTERM，預設等待 10 秒，程式還沒結束就送出 SIGKILL，結束碼是 137；Docker Compose 用 `stop_grace_period` 設定這段時間，預設同樣是 10 秒。

伺服器的時間上限加上 `shutdown_timeout` 的等待，要短於容器的等待時間，結束的方式才由程式決定。兩者相等時，誰先到不一定，伺服器剛好用完時限的那一次，就可能在寫下日誌與歸還資源之前被中止。維持 `stop_grace_period` 的預設值，適合幾秒內就能結束的服務；選型試驗的伺服器是另一支程式，時限設為 10 秒，不是〈準時結束的兩種寫法〉範例的 3 秒，所以容器的等待時間改成 15 秒：

```yaml
services:
  api:
    build: .
    stop_grace_period: 15s
```

`api` 是服務的名稱，`build: .` 表示用目前資料夾的 Dockerfile 建置。試驗在 Apple M3 的 Linux arm64 容器執行一輪，時限到時的處理是呼叫 `exit(1)`，時間是 `docker compose stop` 這個指令的執行時間：

| 停止時的狀態         | 指令執行時間 | 結束碼 | 用戶端與資料                       |
| -------------------- | ------------ | ------ | ---------------------------------- |
| 交易還要約 2 秒完成  | 2.6 秒       | 0      | 收到回應，100 筆資料都在           |
| 交易還要約 30 秒完成 | 10.4 秒      | 1      | 連線中斷，那次交易的資料都沒有寫入 |

137 是 128 加上 SIGKILL 的編號 9。執行停止指令之後得到程式自己的結束碼，表示時限的處理有執行，日誌也已寫下；得到 137，表示程式用完容器的等待時間而被強制中止，日誌可能停在任何一行。沒有執行停止指令卻出現 137 時，成因可能是記憶體不足，見 [OOM Killer and Exit Code 137（OOM killer 與退出碼 137）](/linux/dotfile/knowledge-cards/oom-exit-code-137/) 卡。

容器裡的程式收不到 SIGTERM 時，每次停止都會用完等待時間。除了沒有登記訊號，另外的成因在 [Graceful shutdown](/devops/operations/04-service-health/graceful-shutdown/) 的〈信號收不到，收束就變硬砍〉，例如用 shell 啟動程式而 shell 沒有轉送訊號。

## 用戶端斷線時的寫入

用戶端在寫入途中斷線時，寫入會不會繼續，取決於它用哪一種方式執行。`upload` 把寫入交給 `spawn_blocking`，斷線之後伺服器仍印出「寫入完成」。把第一個範例的 `upload` 改成直接在 `async` 函式裡等待，`save` 因此沒有用到，編譯器的警告可以忽略：

```rust
async fn upload(body: Bytes) -> &'static str {
    println!("開始寫入");
    tokio::time::sleep(SAVE_TIME).await;
    println!("寫入完成，{} 位元組", body.len());
    "已儲存\n"
}
```

重新啟動伺服器，在另一個終端機執行 `curl --data abc http://127.0.0.1:8080/upload`，等待回應時按 Ctrl+C 中斷它，伺服器只印出「開始寫入」。`axum` 發現連線已經中斷，就取消處理這個要求的 `async` 函式，函式停在當時的 `.await`，後面的程式不再執行。所以在 `async` 函式裡依序更新兩個地方，例如先寫資料庫、再刪除暫存檔時，斷線可能讓它只做完前一半。兩步都要做完時，把它們放進同一個 `spawn_blocking` 的閉包，或用 `tokio::spawn` 交給另一個工作執行，斷線就不會取消它們。資料另外保存在記憶體時，更新記憶體與寫入資料庫的先後在 [SQLite 的批次寫入：每筆一個 SAVEPOINT、STRICT 的型別轉換與記憶體狀態的更新時機](/programming/rust/advanced/sqlite-batch-writes/)。伺服器關閉時，`axum::serve` 不等待這兩種工作：`tokio::spawn` 的工作會停在下一個 `.await`，`spawn_blocking` 的工作超過等待時間就中止。所以要像〈準時結束的兩種寫法〉的完整程式一樣，讓工作持有一份 `working`，關閉流程才會等待它們。超過時限時仍可能只做完一半，兩步都要能在下次啟動時重做。

不論寫入有沒有完成，用戶端看到的都是連線中斷，無法判斷資料的狀態。伺服器關閉時也一樣：超過時限時，已經在 `spawn_blocking` 裡開始的寫入，只用 `tokio::select!` 加上時限時會做完，用 `exit` 或 `shutdown_timeout` 時多半會放棄，用戶端都沒有收到回應。用戶端因此要重新送出，伺服器要認得重複的要求。試驗的伺服器讓每一筆變更帶著用戶端產生的識別碼，資料表對識別碼設定唯一的限制，已經存在的就略過；這種做法見 [Idempotency Key（冪等鍵）](/backend/knowledge-cards/idempotency-key/) 卡。

## Dart 的 HttpServer 與結束訊號

Dart 用 `ProcessSignal.sigterm.watch()` 取得訊號的 `Stream`，用 `HttpServer.close()` 停止接受連線。用 Dart 3.11.1 測試時，處理中的要求還要約 1.3 秒，`close()` 的 `Future` 不到一秒就完成，沒有等待它；要求在這之後仍然做完並回應，因為 Dart 的程式要等到沒有待處理的事件才結束。對訊號的訂閱也算在內，所以要呼叫 `cancel()` 取消它，否則要求都完成之後程式仍不會結束。呼叫 `close()` 之後接著呼叫 `exit(0)`，就會中斷處理中的要求，要保留它們時，程式要自己記錄還有幾個要求沒有完成。

`axum::serve` 的 `.await` 返回時，還連著的要求已經完成，程式只需要自己記錄用戶端已經斷線的寫入。兩者都沒有內建時間上限，也都要由程式決定時限到了之後怎麼處理。

## 時間上限與結束方式的選擇依據

選擇的依據是一個要求最久需要多少時間，以及中斷它的後果：

- **要求都在幾秒內完成，寫入由資料庫的交易保護**：時限取比最久的要求稍長的時間，包含排隊等待資料庫連線的時間，超過就放棄並以非 0 的結束碼結束。交易沒有提交的資料會撤銷；伺服器認得重複的要求時，用戶端重新送出即可。
- **同步的工作寫到一半會留下不完整的內容**：先改成可以放棄的寫法，例如寫進暫存檔再改名。改好之前，放棄會留下損壞的資料，等待則可能超過容器的等待時間而被強制中止，放棄與等待都不安全。
- **寫入分成好幾步，用戶端斷線時不能只做一半**：放進同一個 `spawn_blocking` 的閉包，其中有 `async` 的步驟時用 `tokio::spawn`，兩者都要讓關閉流程等待。都是資料庫的變更時，放進同一個交易，就會一起成功或一起撤銷。
- **`run` 或 `async` 函式持有靠 `Drop` 清理的資源**：用 `shutdown_timeout`，這些資源會照常清理。`exit` 比較簡短，適合沒有這類資源的程式。
- **`spawn_blocking` 的閉包持有靠 `Drop` 清理的資源**：超過時限時，`exit` 與 `shutdown_timeout` 都不會執行它的 `Drop`，例如寫到一半的暫存檔會留下來，所以要在下次啟動時清理。
- **要求需要十幾秒到一分鐘**：時限取比它稍長的時間，並把容器的等待時間改得比時限更長。每次部署最多會多等這段時間。
- **單一要求需要好幾分鐘**：時限拉長會讓部署可能等待同樣久。把工作拆成可以分段完成的步驟，並記錄進度，關閉時只需要等待目前這一段。
- **回應會一直保持，例如伺服器持續推送事件**：這種回應不會自己結束，收到訊號時要由程式結束它，否則每次關閉都會用完時限。

時限只決定程式何時結束，不能保證用戶端知道結果。會修改資料的要求能不能安全地重新送出，要在決定時限之前先處理，否則放棄與完成的差別只有伺服器知道。
