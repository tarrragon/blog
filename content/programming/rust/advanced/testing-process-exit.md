---
title: "測試會結束自己行程的程式：子行程、結束碼、訊號與時間上限"
date: 2026-12-27
description: "說明呼叫 process::exit 或靠訊號停止的程式怎麼測試：讓測試的執行檔把自己當成子行程執行、等待指定的輸出再送出訊號、檢查結束碼、不靠量測耗時確認時間上限有效，以及故意改壞程式之後各項測試的結果"
weight: 14
tags: ["rust", "testing", "signals", "shutdown", "process"]
---

常駐程式關閉之後，服務管理工具從結束碼判斷結果；設有時間上限的程式，時限到時可能直接呼叫 `process::exit`。這種程式不能在測試裡直接呼叫，因為結束的是整個測試程式。本篇說明怎麼把它放進子行程執行：讓測試的執行檔再執行自己一次、用環境變數傳入設定、等到指定的輸出才送出訊號、檢查結束碼與被訊號中止的差別、確認時間上限有效而不量測耗時，以及測試失敗時不留下子行程。接著逐一改壞登記的時機、時間上限與啟動的引數，看各項測試的結果，最後是選擇測試方式的依據。

關閉流程本身的寫法在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/) 與 [用執行緒的程式接收 Ctrl+C 與 SIGTERM：交給主執行緒關閉、處理函式的限制與第二次 Ctrl+C](/programming/rust/advanced/stop-signals-in-threads/)。本篇的做法取自一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，仍在試作，還沒有上線；範例是另外寫的小程式。輸出取自 rustc 1.101.0、signal-hook 0.4.6 與 macOS 15.3，寫法適用於 macOS 與 Linux。

## 要測試的程式

範例模擬一個伺服器：登記 SIGTERM、準備資料、開始服務，收到訊號之後最多等待工作兩秒。工作做完時結束碼是 0，超過時限是 3。`!` 是不會返回的函式的回傳型別。先用 `cargo new stop-demo` 建立專案，執行 `cargo add signal-hook@0.4`，再把以下的內容貼進 `src/main.rs`：

```rust
use std::sync::mpsc;
use std::time::Duration;
use std::{process, thread};

use signal_hook::consts::SIGTERM;
use signal_hook::iterator::Signals;

/// 收到訊號之後，等待工作完成的上限。
const LIMIT: Duration = Duration::from_secs(2);

/// 執行到收到 SIGTERM 為止，再等待需要 work 這段時間的工作。
fn serve(prepare: Duration, work: Duration) -> ! {
    let mut signals = Signals::new([SIGTERM]).unwrap();
    println!("開始準備資料");
    thread::sleep(prepare);
    println!("開始服務");
    signals.forever().next();

    let (done, finished) = mpsc::channel();
    thread::spawn(move || {
        thread::sleep(work);
        // 接收端不在時，程式已經要結束
        let _ = done.send(());
    });
    if finished.recv_timeout(LIMIT).is_ok() {
        println!("正常結束");
        process::exit(0);
    }
    println!("超過時限");
    process::exit(3);
}

fn main() {
    serve(Duration::from_secs(1), Duration::from_secs(1));
}
```

`prepare` 代表啟動時的準備，例如升級資料庫的結構；`work` 代表收到訊號時還沒做完的工作。兩者由參數傳入，測試才能指定「準備到一半」與「工作不會完成」這兩種平常很難遇到的情形。

## 用測試的執行檔當子行程

測試會編譯成一個執行檔，`env::current_exe()` 取得它的路徑。測試再執行它一次，並指定只執行 `child_process` 這一項，那個行程就成為要測試的伺服器。`Server::start` 啟動子行程，並把它的輸出逐行送進 channel；`wait_for` 等待指定的文字；`stop` 送出 SIGTERM 並等待結束；最後三項是測試。以下接在 `src/main.rs` 的最後：

```rust
#[cfg(test)]
mod tests {
    use std::io::{BufRead, BufReader};
    use std::process::{Child, Command, ExitStatus, Stdio};
    use std::time::Instant;
    use std::{env, io};

    use super::*;

    /// 等待子行程的上限，遠大於正常所需的時間。
    const WAIT: Duration = Duration::from_secs(20);
    /// 不會在測試期間完成的工作，單位是秒。
    const STUCK: u64 = 120;

    /// 不是測試，由 Server::start 在另一個行程執行。
    #[test]
    fn child_process() {
        let seconds = |name| Some(Duration::from_secs(env::var(name).ok()?.parse().unwrap()));
        if let (Some(prepare), Some(work)) = (seconds("PREPARE"), seconds("WORK")) {
            serve(prepare, work);
        }
    }

    struct Server {
        child: Child,
        lines: mpsc::Receiver<String>,
    }

    impl Server {
        fn start(prepare: u64, work: u64) -> Self {
            let mut child = Command::new(env::current_exe().unwrap())
                .args(["tests::child_process", "--exact", "--nocapture"])
                .env("PREPARE", prepare.to_string())
                .env("WORK", work.to_string())
                .stdout(Stdio::piped())
                .spawn()
                .unwrap();
            let output = BufReader::new(child.stdout.take().unwrap());
            let (sender, lines) = mpsc::channel();
            thread::spawn(move || {
                for line in output.lines().map_while(io::Result::ok) {
                    let _ = sender.send(line);
                }
            });
            Self { child, lines }
        }

        fn wait_for(&self, text: &str) {
            let started = Instant::now();
            loop {
                let left = WAIT.saturating_sub(started.elapsed());
                if self.lines.recv_timeout(left).expect(text).contains(text) {
                    return;
                }
            }
        }

        fn stop(&mut self) -> ExitStatus {
            let id = self.child.id().to_string();
            assert!(Command::new("kill").args(["-TERM", &id]).status().unwrap().success());
            let started = Instant::now();
            while started.elapsed() < WAIT {
                if let Some(status) = self.child.try_wait().unwrap() {
                    return status;
                }
                thread::sleep(Duration::from_millis(20));
            }
            panic!("等待 {WAIT:?} 之後仍未結束");
        }
    }

    impl Drop for Server {
        fn drop(&mut self) {
            // 測試失敗時也不留下子行程；已經結束時 kill 不做任何事
            let _ = self.child.kill();
            let _ = self.child.wait();
        }
    }

    #[test]
    fn finishes_work_before_exit() {
        let mut server = Server::start(0, 1);
        server.wait_for("開始服務");
        assert_eq!(server.stop().code(), Some(0));
    }

    #[test]
    fn gives_up_stuck_work() {
        let mut server = Server::start(0, STUCK);
        server.wait_for("開始服務");
        assert_eq!(server.stop().code(), Some(3));
    }

    #[test]
    fn signal_during_preparation_is_not_lost() {
        let mut server = Server::start(1, 0);
        server.wait_for("開始準備資料");
        assert_eq!(server.stop().code(), Some(0));
    }
}
```

```text
running 4 tests
test tests::child_process ... ok
test tests::finishes_work_before_exit ... ok
test tests::signal_during_preparation_is_not_lost ... ok
test tests::gives_up_stuck_work ... ok

test result: ok. 4 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 2.04s
```

`child_process` 雖然標示 `#[test]`，用途是提供子行程的入口。一般的 `cargo test` 也會執行它，那時沒有設定兩個環境變數，`env::var` 讀不到，`seconds` 回傳 `None`，`if let` 不成立，所以它什麼都不做就通過。只有 `Server::start` 啟動的行程才會呼叫 `serve`。

`stdout.take()` 取走子行程輸出的讀取端，交給另一個執行緒；`map_while` 讀到錯誤就停止；`try_wait` 不等待，子行程還在執行時回傳 `None`。

啟動子行程的引數各有作用：

- **`tests::child_process` 與 `--exact`**：只執行名稱完全相同的一項。沒有 `--exact` 時，名稱包含這段文字的測試都會執行。
- **`--nocapture`**：測試的輸出預設先收集起來，等那一項結束才印出。`serve` 呼叫 `process::exit` 結束行程，收集的內容就遺失了，上層的測試也等不到「開始服務」。加上它之後，輸出立刻寫出。

測試改了名稱或搬到別的模組時，`--exact` 對不到任何測試，子行程會直接成功結束。這裡的 `wait_for` 等不到指定的輸出，因此會失敗；只檢查結束碼是 0 的測試則會照樣通過，要另外確認有執行到。

## 等到指定的輸出再送出訊號

送出訊號的時機由子行程的輸出決定。啟動之後固定等待一段時間再送出時，電腦忙碌就可能在登記之前送達，測試偶爾失敗。`wait_for` 逐行讀取，直到出現指定的文字；比對用 `contains`，不比對整行，因為測試工具只用一個執行緒時（例如設定了 `RUST_TEST_THREADS=1`），會在同一行的前面印出測試的名稱。

讀取輸出放在另一個執行緒，經由 channel 交給測試，是為了替等待加上上限。直接讀取子行程的輸出時，子行程停住就會一直等下去，測試也不會結束。上限從開始等待時算起，不是每一行各算一次，否則伺服器定期印出日誌時，等待不會結束。

等待哪一行，決定了測試檢查什麼。`signal_during_preparation_is_not_lost` 要確認準備資料的期間收到訊號也能正常結束，所以等的是準備開始時印出的那一行。如果等的是「已登記訊號」這種緊接在登記之後的輸出，之後有人把登記與這一行一起移到準備之後，測試仍然會通過。

送出訊號用系統的 `kill` 指令，不必為了測試加入另一個套件。執行測試的環境要有這個指令，精簡的容器映像可能沒有。

## 結束碼與被訊號中止的差別

`ExitStatus` 的 `code()` 回傳 `Option<i32>`：程式自己結束時是 `Some`，被訊號中止時是 `None`。所以測試比對 `Some(0)`，就能同時排除「沒有登記訊號而被直接中止」的情形。要知道是哪一個訊號時，引入 `std::os::unix::process::ExitStatusExt`，再呼叫 `signal()`，SIGTERM 是 `Some(15)`。

在 shell 裡用 `echo $?` 看到的是 143，也就是 128 加上 15，這是 shell 的換算方式，Rust 的 `code()` 不會得到這個數字。

## 不量測耗時的時間上限測試

測試時間上限時，讓工作需要 120 秒，測試最多等待 20 秒。上限有效時，子行程約 2 秒就以結束碼 3 結束；上限失效時，工作在 20 秒內不可能完成，測試一定失敗。

另一種寫法是量測經過的時間，要求它小於 3 秒。忙碌的 CI 可能讓啟動與排程多花幾秒，這時程式正確，測試卻會失敗。把允許的時間放寬，又可能放過沒有上限的程式。三個時間拉開差距之後，就不需要精確的界線：正常只要幾秒，等待的上限是它的好幾倍，卡住的工作又比等待的上限長好幾倍。

等待的上限只在測試失敗時才會用完，所以設得寬鬆不會拖慢平常的執行。

## 測試失敗時中止子行程

`assert_eq!` 失敗時測試提早離開，子行程還在執行。`Server` 的 `Drop` 強制中止它並等待它結束，否則每次失敗都會留下一個行程，占住連接埠或檔案，讓下一次測試也失敗。`Drop` 在 panic 時也會執行，說明在 [用 Drop 歸還資源：離開函式的路徑、不會執行的情形與歸還失敗](/programming/rust/advanced/returning-resources-with-drop/)。測試程式本身被強制中止時，`Drop` 沒有機會執行，子行程會留下來，要自己停止它。

好幾項測試同時執行時，每一項各啟動一個子行程。伺服器監聽固定的連接埠時會互相衝突，所以改成監聽連接埠 0，由系統選一個沒有使用的，再把實際的號碼印在輸出裡，讓測試讀取。

## 故意改壞程式之後各項測試的結果

測試都通過之後，改壞程式才看得出每一項測試有沒有作用。這種檢查方法的說明在 [測試與假物件：控制外部條件、共用狀態與偶發失敗](/programming/rust/basic/05-testing/fakes-and-flaky-tests/) 的〈故意改壞程式來確認測試有用〉。以下是各改一處的實測結果：

| 改變                                     | 失敗的測試                              | 訊息                              |
| ---------------------------------------- | --------------------------------------- | --------------------------------- |
| 登記訊號移到準備資料之後                 | `signal_during_preparation_is_not_lost` | `left: None`、`right: Some(0)`    |
| 拿掉時間上限，`recv_timeout` 改成 `recv` | `gives_up_stuck_work`                   | `等待 20s 之後仍未結束`           |
| 時間上限改成 100 毫秒                    | `finishes_work_before_exit`             | `left: Some(3)`、`right: Some(0)` |
| 啟動子行程時拿掉 `--nocapture`           | 三項都失敗                              | `開始服務: Timeout` 等            |

登記移到準備之後的那一次，`None` 表示子行程被 SIGTERM 直接中止，也就是還沒有登記就收到訊號。`finishes_work_before_exit` 的工作設成一秒，才檢查得到程式有沒有等待；設成 0 時，時間上限太短也會通過。

試作的伺服器在自己的測試全部通過之後，另外進行的審查又改壞三處而沒有測試失敗：把程式的時間上限改得比容器的等待時間更長、讓健康檢查在資料庫失敗時仍然回傳 200，以及拿掉把 panic 轉成錯誤的處理。這三處各補了一項測試。程式的時間上限與容器的等待時間分別寫在程式與容器的設定檔，單獨看都合理，要有一項測試同時讀取兩邊並比較。

## 選擇測試方式的依據

- **關閉的步驟寫成會返回的函式**：直接在測試裡呼叫，檢查回傳值，不會完成的工作也由測試直接傳入。只有最外層的 `main` 呼叫 `process::exit` 時，大部分的行為都能這樣測試，子行程的測試只留幾項。
- **要測試的是正式的執行檔，設定都能由引數或環境變數傳入**：把測試放在 `tests/` 資料夾，用 `env!("CARGO_BIN_EXE_stop-demo")` 取得執行檔的路徑，最後一段是執行檔的名稱。這種測試不需要 `child_process` 這樣的入口，執行的也是實際的 `main`。
- **函式會結束行程，又要放進正式程式沒有的條件，例如不會完成的工作，或套件只有函式庫而沒有執行檔**：用本篇的寫法，在測試的模組裡準備。把「故意卡住」做成正式程式的設定時，正式環境誤設就會讓每次關閉都用完時限，所以不會完成的工作只在測試的模組裡建立。
- **只在容器裡才有的行為**：行程編號是 1 時，沒有登記的 SIGTERM 會被忽略，本篇的子行程不會重現，要在容器裡另外確認。
