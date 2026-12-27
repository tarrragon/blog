---
title: "async 伺服器的定期工作：停止通知、與關閉流程的銜接和不必等待的測試"
date: 2026-12-27
description: "說明用 tokio 寫的伺服器怎麼每隔一段時間執行同步的清理工作、為什麼定期工作要自己接收停止通知、select! 的 biased 改變了什麼、怎麼與 axum 的關閉一起等待，以及怎麼用暫停的時鐘測試每天一次的排程"
weight: 20
tags: ["rust", "async", "tokio", "axum", "shutdown", "testing"]
---

伺服器除了回應要求，常有自己要定期執行的工作，例如每天刪除過期的資料。本篇說明在 `tokio` 的程式裡怎麼每隔一段時間執行一次同步的清理、伺服器關閉時定期工作怎麼收到停止通知、只靠伺服器結束來取消定期工作會發生什麼、停止通知與下一次的時刻同時到達時怎麼先處理停止通知、怎麼讓 `axum` 的伺服器與定期工作一起結束、已經開始的清理怎麼影響關閉的時間，以及怎麼在幾毫秒內測完「每 24 小時一次」。最後整理定期工作放在伺服器裡或交給外部排程的選擇依據。

用執行緒寫的定時工作在 [停止背景執行緒並完成收尾：停止要求、recv_timeout 與 join](/programming/rust/basic/06-threads/stopping-threads/)。接收 SIGTERM、關閉的時間上限與結束碼在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)。怎麼決定哪些過期的資料可以刪除，在 [先規劃、再套用：把刪除的判斷寫成純函式](/programming/rust/advanced/plan-then-apply/)。

案例取自一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，每天從資料庫刪除過期的資料；它仍在試作，還沒有上線。範例是另外寫的，輸出取自 rustc 1.101.0、tokio 1.55.0、axum 0.8.9 與 macOS 15.3。

## 每隔一段時間執行一次，並接收停止通知

定期工作是一個迴圈：等到下一次的時刻，執行一次，再繼續等待。等待期間要能收到停止通知，否則間隔是一天時，關閉最久要等一天。以下的範例用 `serve` 代表 HTTP 伺服器，每 500 毫秒清理一次，0.7 秒之後送出停止通知。先加入套件，`axum` 在後面的範例才用到：

```bash
cargo add tokio@1 --features macros,rt-multi-thread,net,signal,sync,time
cargo add axum@0.8
```

```rust
use std::time::Duration;

use tokio::sync::watch;
use tokio::task::spawn_blocking;
use tokio::time::{MissedTickBehavior, interval, sleep};

const EVERY: Duration = Duration::from_millis(500);

/// 代表刪除過期資料的交易。
fn clean() {
    println!("開始清理");
    std::thread::sleep(Duration::from_millis(100));
    println!("清理完成");
}

/// 立刻執行一次，之後每隔 `every` 執行一次，直到收到停止通知。
async fn repeat(every: Duration, mut stop: watch::Receiver<bool>, work: fn()) {
    let mut ticks = interval(every);
    ticks.set_missed_tick_behavior(MissedTickBehavior::Delay);
    loop {
        tokio::select! {
            biased;
            // 傳送端已經釋放時得到 Err，同樣結束
            _ = stop.wait_for(|stopping| *stopping) => return,
            _ = ticks.tick() => {}
        }
        if let Err(error) = spawn_blocking(work).await {
            eprintln!("清理失敗，下次再試：{error}");
        }
    }
}

/// 代表 HTTP 伺服器：收到停止通知之後，還要 1.2 秒才處理完慢的要求。
async fn serve(mut stop: watch::Receiver<bool>) {
    let _ = stop.wait_for(|stopping| *stopping).await;
    println!("收到停止通知，等待處理中的要求");
    sleep(Duration::from_millis(1200)).await;
    println!("要求都處理完");
}

#[tokio::main]
async fn main() {
    let (stopping, stop) = watch::channel(false);
    let ask_to_stop = async {
        sleep(Duration::from_millis(700)).await;
        stopping.send_replace(true);
    };
    tokio::join!(ask_to_stop, serve(stop.clone()), repeat(EVERY, stop, clean));
    println!("結束");
}
```

```text
開始清理
清理完成
開始清理
清理完成
收到停止通知，等待處理中的要求
要求都處理完
結束
```

`watch` 是只保留最新一個值的 channel，每個接收端都看得到同一個值，所以伺服器與定期工作可以各拿一份 `stop.clone()`。`wait_for` 等到值符合條件才返回；呼叫時已經符合就立刻返回，所以清理期間送出的停止通知不會漏掉，下一圈就會看到。`send_replace` 換掉目前的值；`send` 在接收端全部釋放之後會回傳錯誤，而且不更新值，`send_replace` 沒有這個限制。

`tokio-util` 套件的 `CancellationToken` 是專門傳送停止通知的型別，`cancelled().await` 對應這裡的 `wait_for`。只有一個通知時用 `watch` 就夠，不必多加套件；定期工作有好幾個、數量不固定時，用同一個套件的 `TaskTracker` 等待它們結束，取代 `join!`。

`interval` 的第一次 `tick` 立刻完成，所以伺服器一啟動就清理一次。這對每天一次的工作有用處：只在啟動滿 24 小時之後才執行時，如果伺服器每天重新部署，就永遠輪不到清理。代價是反覆重新啟動時每次都會清理，所以清理要能重複執行，沒有過期的資料時很快就結束。

清理的時間超過間隔時，會錯過下一次的時刻。`interval` 預設（`MissedTickBehavior::Burst`）把錯過的次數立刻補上，適合次數本身有意義的工作，例如每秒累加一次的計數；清理一次就處理完全部的過期資料，補做沒有用處，所以改成 `Delay`，從實際執行的時刻重新計算間隔。實測間隔是 100 毫秒、第一次之後停頓 350 毫秒時，`Burst` 在第 351 毫秒連續完成三次，`Delay` 在同一時刻只完成一次，再過約 100 毫秒才有下一次。

清理是同步的工作，所以用 `spawn_blocking` 移到其他執行緒，否則資料庫的查詢會讓同一個執行緒上的要求停住。清理 `panic` 時，`spawn_blocking` 的 `.await` 得到 `Err`，範例印出訊息，下一次照常執行。這裡如果寫 `unwrap`，一次失敗就會讓整個 `main` 結束。實際的清理會回傳 `Result`，例如把 `work` 的型別改成 `fn() -> Result<(), String>`。這時 `.await` 得到兩層結果：外層表示有沒有 `panic`，內層是清理本身的結果。範例的 `if let Err` 只接得到外層，內層的錯誤不會印出，編譯器也沒有警告，所以兩層都要處理：

```rust
match spawn_blocking(work).await {
    Ok(Ok(())) => {}
    Ok(Err(error)) => eprintln!("清理失敗，下次再試：{error}"),
    Err(error) => eprintln!("清理時 panic，下次再試：{error}"),
}
```

`fn()` 只接受沒有捕捉變數的閉包與一般的函式。清理需要資料庫連線時，參數改成 `impl Fn() + Clone + Send + 'static`，每次執行前 `clone` 一份，連線放進 `Arc<Mutex<Connection>>`。

清理與要求共用 `Mutex` 裡的連線時，一次 `panic` 會影響之後每次取得鎖。清理在持有鎖的期間 `panic`，`Mutex` 會標記為中毒（poisoned），之後每次 `lock().unwrap()` 都會 `panic`，共用這個連線的要求也一樣。鎖裡只有連線時，可以用 `lock().unwrap_or_else(|poisoned| poisoned.into_inner())` 取回連線繼續使用，沒有提交的交易在 `panic` 的過程已經撤銷；鎖裡還有記憶體的資料時，資料可能只改了一半，要從資料庫重新讀取，或讓程式結束。

## 不傳停止通知、只靠伺服器結束來取消定期工作的後果

另一種寫法不傳停止通知：讓 `repeat` 永遠執行，與伺服器一起放進 `tokio::select!`，伺服器結束時就取消它。以第一個範例為底，`repeat` 換成下面第一段，`main` 裡 `tokio::join!` 那一行換成第二段。這個版本沒有設定 `MissedTickBehavior`，編譯時會提示它的 `use` 沒有用到，不影響結果：

```rust
use std::convert::Infallible;

async fn repeat(every: Duration, work: fn()) -> Infallible {
    let mut ticks = interval(every);
    loop {
        ticks.tick().await;
        if let Err(error) = spawn_blocking(work).await {
            eprintln!("清理失敗，下次再試：{error}");
        }
    }
}
```

```rust
let server = async { tokio::join!(ask_to_stop, serve(stop)) };
tokio::select! {
    _ = server => {}
    never = repeat(EVERY, clean) => match never {},
}
```

`Infallible` 是沒有任何值的型別，回傳它的函式不會返回。`match never {}` 不需要任何分支，因為沒有值要處理；之後有人在 `repeat` 裡加上 `return`，編譯器就會指出型別不符，可以避免定期工作一結束，整支伺服器就跟著結束。

換成這種寫法之後，停止通知送出之後仍然開始了兩次清理：

```text
開始清理
清理完成
開始清理
清理完成
收到停止通知，等待處理中的要求
開始清理
清理完成
開始清理
清理完成
要求都處理完
結束
```

伺服器在等待慢的要求時還沒有結束，所以定期工作照常執行。間隔是一天時，很少會剛好在這段期間開始，遇到時的影響是：清理的交易（見 [Transaction（交易）](/backend/knowledge-cards/transaction/) 卡）占用資料庫的寫入鎖，正在等待回應的要求要排在它後面，關閉的時間上限可能因此用完。

取消也不會中斷已經開始的清理。`spawn_blocking` 的工作在另一個執行緒，等待它的一方取消之後，它照樣做完。這裡的伺服器接著就結束，`#[tokio::main]` 會等已經開始的清理做完，所以沒有影響；替清理加上時間上限時就不同，時限到了只會取消等待，程式與清理都繼續執行。更新記憶體的程式寫在 `.await` 之後就不會執行，資料庫刪除了資料，記憶體裡卻還在。更新要放在 `spawn_blocking` 的閉包裡，寫法在 [SQLite 的批次寫入：每筆一個 SAVEPOINT、STRICT 的型別轉換與記憶體狀態的更新時機](/programming/rust/advanced/sqlite-batch-writes/)。

## biased：兩個分支同時完成時的選擇

`tokio::select!` 每次從隨機的分支開始檢查，好幾個分支都已經完成時，執行哪一個不固定。停止通知與下一次的時刻同時到達時，例如清理的時間超過間隔、期間又收到停止通知，就有大約一半的機會再清理一次。

`biased` 讓它依照寫下的順序檢查，停止通知寫在第一個，所以只要已經收到，就不會再開始清理。拿掉 `biased`，用已經收到停止通知的狀態呼叫 `repeat` 100 次，其中 45 次仍然開始了清理（次數每次執行都不同，在一半上下）；加上 `biased` 是 0 次。

依順序檢查的代價是排在前面的分支可能讓後面的一直輪不到，例如第一個分支持續有訊息時。停止通知只會發生一次，沒有這個疑慮。

## 與 axum 的關閉一起等待

`axum::serve` 的 `with_graceful_shutdown` 接受一個 `async` 區塊，區塊完成時開始關閉。讓它等待同一個停止通知，再用 `join!` 等待伺服器與定期工作都結束。以下從第一個範例改起，`repeat` 用接收停止通知的版本：`repeat`、`clean` 與 `EVERY` 不變，刪掉 `serve`，加入下面的 `use`，並換掉 `main`。

```rust
use axum::{Router, routing::get};
use tokio::net::TcpListener;
use tokio::signal::unix::{SignalKind, signal};

async fn slow() -> &'static str {
    sleep(Duration::from_secs(3)).await;
    "完成\n"
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let mut terminate = signal(SignalKind::terminate())?;
    let (stopping, stop) = watch::channel(false);
    tokio::spawn(async move {
        terminate.recv().await;
        println!("收到結束訊號");
        stopping.send_replace(true);
    });

    let mut server_stop = stop.clone();
    let app = Router::new().route("/slow", get(slow));
    let listener = TcpListener::bind("127.0.0.1:8080").await?;
    let server = axum::serve(listener, app).with_graceful_shutdown(async move {
        let _ = server_stop.wait_for(|stopping| *stopping).await;
    });
    let (result, ()) = tokio::join!(server, repeat(EVERY, stop, clean));
    println!("結束");
    result
}
```

`tokio::signal::unix` 只適用於 macOS 與 Linux。啟動之後，在另一個終端機執行 `curl http://127.0.0.1:8080/slow`，一秒之後執行 `pkill -TERM -x <專案名稱>` 送出 SIGTERM；`-x` 只比對完整的名稱，否則名稱裡含有這段文字的其他程式也會收到訊號。名稱超過 15 個字元時，Linux 的 `pkill` 比對不到，改用 `kill -TERM <行程編號>`。`curl` 收到 `完成`，伺服器印出「收到結束訊號」之後沒有再開始清理，處理完要求就結束。

`join!` 等待兩邊都完成，`select!` 只等待先完成的一邊。定期工作改成會自己結束之後，如果仍然與伺服器放在同一個 `select!`，定期工作收到停止通知就結束，通常比處理中的要求早，整個 `select!` 跟著結束，處理中的要求被中斷。實測把 `join!` 那一行換成下面的寫法，`curl` 得到 `Empty reply from server`，而程式的結束碼是 0：

```rust
let result = tokio::select! {
    result = server => result,
    () = repeat(EVERY, stop, clean) => Ok(()),
};
```

## 清理途中收到停止通知

停止通知只能阻止下一次清理。已經開始的清理會做完，`join!` 等到它做完才返回。範例的清理改成 4.5 秒，啟動之後立刻送出慢的要求、一秒之後送出 SIGTERM 時，要求先回應，程式等到清理完成才結束。

清理比關閉的時間上限更久時，要在上限到了之後放棄它。做法是把 `join!` 放進 `async` 區塊，與計時的分支一起交給 `select!`，再用 `shutdown_timeout` 結束執行環境，完整的寫法在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/) 的〈準時結束的兩種寫法〉。放棄的前提是清理在資料庫的交易裡，沒有提交就全部撤銷，下次啟動時重做。

資料很多時，另一種做法是分批：每一批一個交易，批與批之間檢查停止通知。同步的程式用 `borrow` 讀取目前的值，不需要 `.await`。閉包捕捉了 `stop.clone()`，所以 `repeat` 的參數要用前面的泛型寫法；下面的程式用到 `?`，所以閉包要回傳 `Result`，條件寫成 `impl Fn() -> Result<…> + Clone + Send + 'static`：

```rust
let mut last = i64::MAX;
while !*stop.borrow() {
    let Some(smallest) = clean_batch_before(last)? else { break };
    last = smallest;
    std::thread::sleep(PAUSE);
}
```

`clean_batch_before` 代表處理一批的函式：取出編號小於 `last` 的一批過期資料，刪除可以刪除的，回傳這一批查到的最小編號；沒有下一批時回傳 `None`。編號包含要保留的資料，因為有些過期的資料還在使用，不能刪除。結束的條件不能用「刪除了 0 筆」，一整批都要保留時就會太早結束；也不能用「資料庫裡沒有過期的資料」，要保留的資料一直都在，迴圈不會結束。由大到小處理的理由，在 [先規劃、再套用：把刪除的判斷寫成純函式](/programming/rust/advanced/plan-then-apply/) 的〈分批規劃的順序與重掃〉。

`PAUSE` 是批與批之間停頓的時間，讓其他要求的寫入有機會排進來。每一批各自取得與放開鎖還不夠：沒有停頓時，清理放開鎖之後立刻再取得，等待的一方多半搶不到，因為 SQLite 等待鎖的方式是隔一段時間再試一次。實測每批 50 毫秒、連續 120 批，另一條連線的寫入等待約 5 秒之後得到 `database is locked`；每批之後停頓 30 毫秒時，最多等待 67 毫秒。清理與要求共用一個 `Mutex` 裡的連線時也要停頓，停頓期間不能持有鎖。

收到停止通知之後，關閉最多等待一批與一次停頓的時間，已經完成的批次會保留。分批的前提是每一批提交之後，資料本身都是正確的，停在任何一批都可以，下次再繼續。

## 用暫停的時鐘測試每天一次的排程

`tokio` 的測試可以暫停時鐘，所有工作都在等待時，時鐘直接跳到最近的時刻，用法在 [axum 伺服器的接收時限：上傳內容、標頭與不必等待的測試](/programming/rust/advanced/request-read-timeouts/) 的〈不必等待的時限測試〉。`repeat` 的間隔與工作都由參數傳入，測試就能用真正的 24 小時，並用計數代替清理。先加入 `test-util` 功能，再把測試接在第一個範例的 `src/main.rs` 最後：

```bash
cargo add tokio@1 --dev --features test-util
```

```rust
#[cfg(test)]
mod tests {
    use std::sync::atomic::{AtomicUsize, Ordering};

    use tokio::time::Instant;

    use super::*;

    const DAY: Duration = Duration::from_secs(24 * 60 * 60);

    #[tokio::test(start_paused = true)]
    async fn runs_at_start_and_every_day() {
        static COUNT: AtomicUsize = AtomicUsize::new(0);
        let (stopping, stop) = watch::channel(false);
        let job = tokio::spawn(repeat(DAY, stop, || {
            COUNT.fetch_add(1, Ordering::SeqCst);
        }));
        sleep(DAY * 3 + Duration::from_secs(1)).await;
        assert_eq!(COUNT.load(Ordering::SeqCst), 4);

        let asked = Instant::now();
        stopping.send_replace(true);
        job.await.unwrap();
        assert_eq!(asked.elapsed(), Duration::ZERO);
        assert_eq!(COUNT.load(Ordering::SeqCst), 4);
    }

    #[tokio::test(start_paused = true)]
    async fn does_not_start_after_stop() {
        static COUNT: AtomicUsize = AtomicUsize::new(0);
        for _ in 0..100 {
            let (_stopping, stop) = watch::channel(true);
            repeat(DAY, stop, || {
                COUNT.fetch_add(1, Ordering::SeqCst);
            })
            .await;
        }
        assert_eq!(COUNT.load(Ordering::SeqCst), 0);
    }
}
```

第一個測試經過三天又一秒，次數是 4：啟動時一次，之後每天一次。多加一秒，是因為測試醒來與第三天的清理落在同一個時刻時，誰先執行沒有保證。`asked.elapsed()` 是 0，表示收到停止通知之後立刻結束，沒有等到下一天；`Instant` 要用 `tokio::time` 的，標準函式庫的 `Instant` 不受暫停影響。

第二個測試檢查 `biased`。同一個檢查重複 100 次，是因為拿掉 `biased` 之後每次只有大約一半的機會出錯，只檢查一次時，錯誤的程式有一半的機會通過。

這兩個測試不涵蓋清理本身的規則，也不涵蓋與 `axum` 的銜接：`join!` 誤寫成 `select!` 時兩個測試仍然通過，要另外啟動整支程式、送出訊號來檢查，做法在 [測試會結束自己行程的程式：子行程、結束碼、訊號與時間上限](/programming/rust/advanced/testing-process-exit/)。

## 放在伺服器裡或交給外部排程

選擇的依據是伺服器會不會一直執行、同時有幾份在執行、執行的時刻是否固定，以及工作與伺服器共用哪些狀態：

- **伺服器不會一直執行，例如平台在沒有要求時暫停它，或減到零份**：交給外部排程。`interval` 只在伺服器執行時才會觸發，暫停期間沒有清理，也沒有錯誤。主機會休眠時也要留意：在 Linux 上，休眠的時間不計入間隔，每天一次可能變成隔好幾天。
- **只有一份伺服器，工作要更新它記憶體裡的資料**：放在伺服器裡。外部的程式改不到這份記憶體，只刪除資料庫的內容會讓兩邊不同。試作的伺服器屬於這一種。
- **只有一份伺服器，只修改資料庫，很快就做完，時刻也不必固定**：兩種都可行。放在伺服器裡不必另外部署排程與第二支程式，關閉時也能一起等待；已經有排程的工具、又想單獨重跑或查看每次的結果時，交給外部排程比較方便。
- **同一份程式同時執行好幾份**：每一份都會執行自己的定期工作。清理可以重複執行時，結果仍然正確，只是多做；工作不能重複時，例如寄送通知，要交給外部排程，或在資料庫記錄這一期（例如日期）已經執行，用唯一的限制讓只有一份能寫入成功。用資料庫的鎖讓同一時間只有一份執行並不夠：各份啟動的時刻不同，第一份做完、釋放鎖之後，另一份到了自己的時刻仍會再做一次。先記錄再寄送，程式在兩者之間結束時，這一期不會寄出；先寄送再記錄，則可能寄兩次。外部排程也可能重複或漏掉一次，所以不論用哪一種，接收的一方都要能辨認重複。
- **要在固定的時刻執行，例如每天凌晨三點**：`interval` 從啟動的時刻開始計算，每次部署都會改變時刻。用 [cron](/devops/infra/knowledge-cards/cron/) 或 [systemd timer](/linux/dotfile/knowledge-cards/systemd-timer/) 這類依時鐘排程的工具，就不必自己計算到下一個三點還有多久。工作同時要更新伺服器記憶體裡的資料時，讓排程的工具呼叫伺服器，時刻由外部決定，工作仍在伺服器裡執行。接收這個呼叫的部分另外開一個連接埠，只綁定 `127.0.0.1`，反向代理也不轉送到它。不能在原本的連接埠用連線的來源位址判斷：反向代理在同一台主機時，外部的要求看起來也來自本機。伺服器在容器裡時，主機連不到容器的 `127.0.0.1`，改在容器裡執行呼叫的指令，例如用 `docker exec`。
- **工作需要很久，或占用很多記憶體與 CPU**：交給另一支程式。放在伺服器裡會與要求競爭資源，每次部署也會中斷它。同時要更新伺服器的記憶體時仍放在伺服器裡，改用分批，並在批與批之間停頓。

放在伺服器裡時，還要記錄每次清理的結果與時間。定期工作停止執行時沒有任何要求會失敗，沒有紀錄就不會有人發現。只留下紀錄還不夠，要由外部在太久沒有收到成功的紀錄時通知，見 [Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/) 卡。
