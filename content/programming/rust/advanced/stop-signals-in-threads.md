---
title: "用執行緒的程式接收 Ctrl+C 與 SIGTERM：交給主執行緒關閉、處理函式的限制與第二次 Ctrl+C"
date: 2026-12-26
description: "說明沒有使用 async 的 Rust 程式怎麼用 signal-hook 接收結束訊號並交給主執行緒關閉、訊號處理函式為什麼不能直接做關閉的工作、關閉停住時怎麼讓第二次 Ctrl+C 生效、子行程會不會收到訊號，以及測試的方法與 Windows 的差別"
weight: 4
tags: ["rust", "concurrency", "shutdown", "signals", "dart"]
---

在終端機按 Ctrl+C 時，系統送出 SIGINT；`kill` 指令、系統關機，以及 systemd、launchd 這類服務管理工具送出 SIGTERM。程式沒有接收這兩種訊號時，系統直接中止它，`Drop` 與關閉的步驟都不會執行；在 Linux 容器裡以第一個程式的身分執行時是例外，沒有登記的 SIGTERM 會被忽略。本篇說明用執行緒的程式怎麼接收訊號並交給主執行緒關閉、訊號處理函式的限制、關閉停住時怎麼處理第二次 Ctrl+C、子行程收到訊號的差別、測試的方法、Windows 的差別，以及套件的選擇依據。案例取自一支磁碟監控程式，對照的對象是 Dart 的 `ProcessSignal`。

收到要求之後怎麼關閉連線與背景執行緒，在 [多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒](/programming/rust/advanced/graceful-shutdown-condvar/)；使用 `tokio` 的程式直接用它提供的訊號功能，寫法在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)。輸出取自 rustc 1.101.0、signal-hook 0.4.6 與 macOS 15.3。標準函式庫沒有接收訊號的功能，先加入套件：

```bash
cargo add signal-hook@0.4
```

## 把訊號轉成主執行緒收得到的要求

`signal-hook` 的 `Signals` 登記要接收的訊號，`forever` 是一個迭代器，收到訊號時交出它的編號，沒有訊號時就等待。所以用一個執行緒專門等待訊號，收到之後經由 channel 通知主執行緒：

```rust
use std::sync::mpsc::{self, RecvTimeoutError};
use std::time::Duration;
use std::{io, thread};

use signal_hook::consts::{SIGINT, SIGTERM};
use signal_hook::iterator::Signals;

/// 收到第一個 SIGINT 或 SIGTERM 時，在另一個執行緒呼叫 on_stop。
fn listen_for_stop(on_stop: impl FnOnce() + Send + 'static) -> io::Result<()> {
    let mut signals = Signals::new([SIGINT, SIGTERM])?;
    thread::Builder::new().spawn(move || {
        if signals.forever().next().is_some() {
            on_stop();
        }
    })?;
    Ok(())
}

struct WorkFile;

impl Drop for WorkFile {
    fn drop(&mut self) {
        println!("刪除暫存檔");
    }
}

fn main() -> io::Result<()> {
    let (stop, stopped) = mpsc::channel();
    listen_for_stop(move || {
        // 傳送失敗表示主執行緒已經在結束
        let _ = stop.send(());
    })?;
    let _file = WorkFile;
    println!("開始");
    while stopped.recv_timeout(Duration::from_secs(1)) == Err(RecvTimeoutError::Timeout) {
        println!("取樣一次");
    }
    println!("正常關閉");
    Ok(())
}
```

執行之後按 Ctrl+C，或在另一個終端機執行 `pkill -TERM <專案名稱>` 送出 SIGTERM，結尾都是以下兩行。`<專案名稱>` 是 `Cargo.toml` 裡的 `name`，也就是執行檔的名稱：

```text
正常關閉
刪除暫存檔
```

刪掉 `main` 裡呼叫 `listen_for_stop` 的那一段，並把 channel 那一行改成 `let (_stop, stopped) = mpsc::channel::<()>();`，再試一次，程式在收到訊號時就中止，「刪除暫存檔」不會出現。

`thread::Builder::new().spawn` 與 `thread::spawn` 一樣建立執行緒，差別是建立失敗時回傳 `io::Error`，後者則直接 panic。

主迴圈原本要用 `thread::sleep` 等待下一次工作，這裡換成 `recv_timeout`：一秒內沒有要求就取樣一次，收到要求就立刻離開。用 `sleep` 時，要等到睡眠結束才會檢查是否該停止。`Signals::new` 寫在建立暫存檔之前，因為登記之前送達的訊號仍然會直接中止程式。

在終端機執行的程式還會遇到 SIGHUP：關閉終端機視窗或 SSH 連線中斷時由系統送出，沒有登記時同樣直接中止，實測上面的範例收到它時不會刪除暫存檔。這時也要清理，就把 `SIGHUP` 加進 `use` 與 `Signals::new` 的清單。

磁碟監控程式的 `listen_for_stop` 與上面的寫法相同，差別是主執行緒在處理系統匣（選單列圖示）的事件，所以 `on_stop` 把「收到結束要求」送進那裡的事件清單，與使用者按下選單的「結束」經過同一段關閉程式。登記失敗時，它記錄錯誤並繼續執行，因為沒有訊號時仍然可以從選單正常結束；只能由訊號結束的程式，登記失敗時應該停止啟動。

## 訊號處理函式的限制

作業系統送達訊號時，會打斷某一個執行緒正在執行的程式，轉去執行登記的處理函式，結束之後再回到原處。打斷可能發生在任何位置，包括配置記憶體的途中，或正持有某個 `Mutex` 的時候。處理函式再配置記憶體或鎖定同一個 `Mutex` 時，要等待的正是被它打斷的程式，兩邊都無法繼續。`println!`、建立 `String` 與傳送 channel 訊息都不能保證安全：可能像這樣停住，也可能直接中止，實測在處理函式裡用 `println!`，得到 `RefCell already borrowed` 而中止。處理函式裡只有少數系統函式可以安全使用，查文件時找的詞是 async-signal-safe。

直接登記處理函式的 `signal_hook::low_level::register` 因此標示為 `unsafe`。`Signals` 不需要 `unsafe`：它登記的處理函式只留下收到訊號的記錄，再叫醒停在 `forever` 的執行緒。`on_stop` 在那個一般的執行緒裡執行，沒有這些限制。

## 關閉停住時的第二次 Ctrl+C

登記之後，訊號「直接中止程式」的作用不會恢復，`Signals` 釋放之後也一樣。範例只處理第一個訊號，之後的 Ctrl+C 不會有任何效果，實測在關閉期間再送出 SIGINT 與 SIGTERM，程式都照原本的步驟執行到結束。關閉如果停在某一步，使用者按 Ctrl+C 就停不下來，只剩下強制中止的 `kill -9`。

要讓第二次要求立刻結束，就讓執行緒繼續等待下一個訊號，以下的片段取代 `listen_for_stop` 裡的 `spawn`，並在檔案開頭的 `use` 加上 `std::process`：

```rust
thread::Builder::new().spawn(move || {
    let mut received = signals.forever();
    if received.next().is_some() {
        on_stop();
    }
    if received.next().is_some() {
        eprintln!("第二次要求，直接結束");
        process::exit(1);
    }
})?;
```

`Signals` 只記錄收到過哪一種訊號，不記錄次數，兩次 Ctrl+C 幾乎同時送達時只算第一次，程式照常關閉；之後再按一次，才算第二次而直接結束。

`process::exit` 的引數是結束碼，不是 0 表示沒有正常結束。它不執行 `Drop`，暫存檔會留下來，所以程式下次啟動時要能處理殘留的檔案。`on_stop` 只能送出要求、立刻返回；把關閉的工作直接寫在 `on_stop` 裡，執行緒就停在那裡，收不到第二個訊號。

另一種做法是替關閉設時間上限，到時間就結束，不需要使用者再按一次，寫法是 [多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒](/programming/rust/advanced/graceful-shutdown-condvar/) 裡 `close` 的 `grace`。兩者處理的情形不同：由服務管理工具停止時沒有人會再按 Ctrl+C，要靠時間上限；由使用者在終端機執行時，第二次 Ctrl+C 讓他決定要不要繼續等。

SIGKILL，也就是 `kill -9` 送出的訊號，不能登記，程式無法在它送達時做任何事。必須保留的資料要在平時就寫進檔案，不能只在關閉時寫入。

## 子行程與終端機的 Ctrl+C

程式啟動了其他程式時，誰會收到訊號由送出的一方決定。在終端機按 Ctrl+C，系統把 SIGINT 送給前景的整組程式，包含子行程，所以子行程可能比主程式更早結束，主程式讀取它的輸出時會讀到結尾（EOF）。用 `kill` 對主程式送出訊號時，只有主程式收到，主程式結束後子行程可能繼續執行。服務管理工具可能送給整組，例如 systemd 的預設設定。

所以關閉流程要自己結束子行程，再用 `wait` 等待它，同時把「子行程已經結束」當成正常的情形。`Child::kill` 在 macOS 與 Linux 送出的是 SIGKILL，子行程沒有機會收尾，只適合沒有資料要保存的子行程，例如只讀取它輸出的查詢指令。子行程有檔案要寫完時，先送出 SIGTERM 要求它自己結束，例如用 `libc` 套件的 `kill`，等待一段時間還沒結束才呼叫 `Child::kill`。

## 測試

`signal_hook::low_level::raise` 對目前的程式送出訊號，測試可以用它確認登記生效：

```rust
#[test]
fn both_signals_are_reported() {
    for signal in [SIGTERM, SIGINT] {
        let (sender, receiver) = mpsc::channel();
        listen_for_stop(move || sender.send(()).unwrap()).unwrap();
        signal_hook::low_level::raise(signal).unwrap();
        receiver.recv_timeout(Duration::from_secs(5)).unwrap();
    }
}
```

同一支程式還沒有登記過這種訊號時，登記沒有生效會讓整個測試程式被中止，而不是這一項測試失敗，從輸出不容易看出原因。訊號由整個程式共用，同一個執行檔裡的其他測試若也登記了訊號，同樣會收到。所以換成〈關閉停住時的第二次 Ctrl+C〉的寫法之後，第一輪的執行緒還在等待下一個訊號，第二輪送出的訊號會讓它呼叫 `process::exit`，整個測試程式以結束碼 1 結束，不印出測試結果。使用那種寫法時，整個測試程式只送出一次訊號，把迴圈的清單改成 `[SIGTERM]`。這項測試只確認要求送得到；關閉的步驟要另外測試，直接呼叫關閉的函式就可以，不必經過訊號；會呼叫 `process::exit` 的部分要放進子行程，寫法在 [測試會結束自己行程的程式：子行程、結束碼、訊號與時間上限](/programming/rust/advanced/testing-process-exit/)。

## Windows 的差別

Windows 沒有 SIGTERM，`signal-hook` 的 `Signals` 也不支援 Windows。主控台的 Ctrl+C 用 `SetConsoleCtrlHandler` 登記，系統在另一個執行緒呼叫登記的函式，所以沒有「打斷到一半」的限制。關閉主控台視窗也由同一個函式通知，登出與關機的通知則送給視窗，沒有視窗的程式要另外建立一個隱藏的視窗來接收。處理完 Ctrl+C 之後，系統不會做其他事；處理完另外幾種通知之後，系統很快就強制結束程式。

磁碟監控程式的 Windows 版本因此分成兩種寫法。收到 Ctrl+C 時，送出關閉的要求就返回。收到關閉視窗與登出的通知時，送出要求之後一直等待，不返回，直到主執行緒完成關閉、整支程式結束；沿用「送出要求就返回」的寫法時，關閉可能只做到一半。等待也有時限：關閉主控台視窗時預設是 5 秒，超過仍然會被強制結束，所以關閉的步驟要在時限內完成。兩個系統各寫一個 `listen_for_stop`、讓其他程式使用同一個名稱的做法，在 [條件編譯：讓同一支程式支援不同的作業系統](/programming/rust/basic/08-system-and-data/conditional-compilation/)。

## Dart 的 ProcessSignal

Dart 用 `ProcessSignal.sigterm.watch()` 取得一個 `Stream`，沒有處理函式的限制，因為事件由 isolate 依序處理。停止監聽之後的行為不同：用 `.first` 等待第一個訊號時，收到之後監聽就取消，訊號恢復成直接中止程式，用 Dart 3.11.1 實測，在關閉期間再送出一次 SIGTERM，程式立刻結束。Rust 用 `signal-hook` 時要自己寫出這個行為。

## 接收方式的選擇依據

- **已經使用 `tokio`**：用 `tokio::signal`，不需要另外的執行緒。
- **用執行緒的程式，只在 macOS 與 Linux 執行**：用 `signal-hook` 的 `Signals`，可以分辨收到的是哪一種訊號，例如常駐程式收到 SIGHUP 時重新讀取設定，而不是結束。
- **同一份程式也要在 Windows 接收 Ctrl+C**：`ctrlc` 套件用同一個函式登記，也在另一個執行緒執行傳入的閉包，每次收到都會呼叫一次。它在 macOS 與 Linux 預設只接收 SIGINT，要加上 `termination` 功能才會接收 SIGTERM 與 SIGHUP。它在 Windows 通知閉包之後立刻返回，所以只適合 Ctrl+C；關閉主控台視窗、登出與關機要等關閉完成才能返回，仍然要自己處理。
- **短時間就結束、沒有暫存檔也沒有寫到一半的資料**：不必接收，直接中止沒有損失。

接收的方式決定之後，還要確認每一種等待都能在收到要求時結束：主迴圈、讀取連線的執行緒與子行程各自等待不同的事，漏掉其中一種，程式就會停在關閉的途中。
