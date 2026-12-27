---
title: "測試有時收不到日誌：tracing 的接收端與全程式的快取"
date: 2026-12-26
description: "說明用 with_default 在測試裡收集 tracing 的日誌時，為什麼單獨執行會通過、與其他測試一起執行卻少了幾筆，怎麼用固定的順序重現它，以及單獨執行、共用接收端與改成檢查回傳值各適合什麼情形"
weight: 2
tags: ["rust", "testing", "tracing", "flaky-test", "dart"]
---

測試要檢查程式有沒有寫出某一行日誌時，常用的做法是在測試裡建立接收日誌的一方，執行程式，再檢查收到的內容。使用 `tracing` 套件時，這種測試可能有時少收到一筆。本篇說明收集日誌的寫法、少收到的成因、用固定的順序重現它、修正的方法、Dart 的測試為什麼沒有這種情形，以及檢查日誌的測試怎麼安排。案例取自一支磁碟監控程式。

同一個程式裡的測試平行執行、共用狀態造成偶發失敗的一般情形，在 [測試與假物件：控制外部條件、共用狀態與偶發失敗](/programming/rust/basic/05-testing/fakes-and-flaky-tests/)。輸出取自 rustc 1.101.0、tracing 0.1.45、tracing-core 0.1.37 與 tracing-subscriber 0.3.24。

## 在測試裡收集日誌

`tracing` 把日誌分成兩邊：程式用 `tracing::warn!` 這類巨集寫出事件，接收端（subscriber）決定要不要記錄、寫到哪裡。`with_default` 只在目前的執行緒、傳入的閉包執行期間使用指定的接收端，寫法是 `with_default(接收端, || { 要檢查的程式 })`，完整的程式在〈用固定的順序重現〉。別的測試在其他執行緒執行，不會用到這個接收端；會互相影響的是〈接收端與快取各自的共用範圍〉說明的快取。

磁碟監控程式有一項測試檢查「介面不能用時記一次日誌，恢復時再記一次」，就是用這個方法。它與同一個模組的另外 13 個測試一起執行 25 次，其中 8 次失敗，都是少了第一筆：

```text
assertion `left == right` failed
  left: ["writer_groups_recovered"]
 right: ["writer_groups_unavailable", "writer_groups_recovered"]
```

單獨執行這個測試時一直通過。

## 接收端與快取各自的共用範圍

每個 `tracing::warn!` 的位置在第一次執行時，`tracing` 會查詢接收端是否要記錄這一行，並把結果存進快取。之後執行到同一行時直接讀取快取，不必記錄的日誌因此幾乎不花時間。這份快取由整個程式共用，不分執行緒。

整個程式的接收端不超過一個時，`tracing-core` 0.1.37 只查詢目前執行緒的接收端。建立新的接收端時，它會重新查詢已經執行過的每一個位置，所以在建立之前由別的測試執行過，不會造成失敗。失敗的順序是：

1. 檢查日誌的測試在自己的執行緒建立接收端。
2. 另一個測試在別的執行緒第一次執行到那一行 `warn!`，那個執行緒沒有接收端，快取存下的結果是「不記錄」。
3. 檢查日誌的測試執行到這一行，讀取快取的結果，直接略過。

第二筆日誌沒有少過，因為只有這個測試會執行到那一行。

## 用固定的順序重現

知道順序之後，不必反覆執行也能重現。以下的程式在收集日誌的期間，讓另一個執行緒先執行到同一行：

```bash
cargo add tracing@0.1 tracing-subscriber@0.3
```

```rust
use std::io::{self, Write};
use std::sync::{Arc, Mutex};
use std::thread;

/// 把日誌寫進記憶體，讓測試讀取。
#[derive(Clone, Default)]
struct Memory(Arc<Mutex<Vec<u8>>>);

impl Write for Memory {
    fn write(&mut self, bytes: &[u8]) -> io::Result<usize> {
        self.0.lock().unwrap().extend_from_slice(bytes);
        Ok(bytes.len())
    }

    fn flush(&mut self) -> io::Result<()> {
        Ok(())
    }
}

fn warn_unavailable() {
    tracing::warn!("介面不能用");
}

fn logged_lines(run: impl FnOnce()) -> usize {
    let memory = Memory::default();
    let writer = memory.clone();
    let subscriber = tracing_subscriber::fmt()
        .with_writer(move || writer.clone())
        .finish();
    tracing::subscriber::with_default(subscriber, run);
    let bytes = memory.0.lock().unwrap();
    String::from_utf8_lossy(&bytes).lines().count()
}

fn main() {
    let is_other_first = std::env::args().len() > 1;
    let count = logged_lines(|| {
        if is_other_first {
            thread::spawn(warn_unavailable).join().unwrap();
        }
        warn_unavailable();
    });
    println!("收到 {count} 行");
}
```

執行 `cargo run` 印出 `收到 1 行`；執行 `cargo run -- other`，讓另一個執行緒先執行，印出 `收到 0 行`。兩次都在主執行緒執行了 `warn_unavailable`，差別只有哪一個執行緒先執行到那一行。

`Memory` 把寫入的位元組存進一份共用的清單，`Arc` 與 `Mutex` 讓接收端與測試使用同一份，說明在 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。`impl Write for Memory` 讓它可以代替檔案；`with_writer` 接受一個閉包，每次寫日誌時呼叫它取得寫入的對象。`logged_lines` 的參數 `impl FnOnce()` 是只呼叫一次的閉包。`thread::spawn(...).join()` 建立另一個執行緒並等它結束，說明在 [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/)。

這個結果取自 tracing-core 0.1.37，其他版本查詢接收端的方式可能不同，結果也可能不同。

## 修正：讓檢查日誌的測試單獨執行

磁碟監控程式把這個測試改成在另外啟動的程式裡單獨執行，檢查日誌的內容寫在 `if` 之後：

```rust
use std::{env, process::Command};

/// 目前的程式是否只執行 test 這一個測試。不是的話，另外啟動一個這樣的程式並檢查結果。
fn is_running_alone(test: &str) -> bool {
    const ALONE: &str = "TEST_ALONE";
    if env::var_os(ALONE).is_some() {
        return true;
    }
    let output = Command::new(env::current_exe().unwrap())
        .args([test, "--exact"])
        .env(ALONE, "1")
        .output()
        .unwrap();
    let report = String::from_utf8_lossy(&output.stdout);
    assert!(
        output.status.success() && report.contains("1 passed"),
        "{report}"
    );
    false
}

#[test]
fn unavailable_is_logged_once() {
    if !is_running_alone("tests::unavailable_is_logged_once") {
        return;
    }
    // 收集並檢查日誌
}
```

`current_exe` 取得測試的執行檔，`--exact` 讓它只執行名稱完全相同的測試，環境變數 `TEST_ALONE` 告訴新的程式自己已經是單獨執行。引數是測試的完整路徑，包含所在的模組。結束狀態之外還要確認輸出裡有 `1 passed`：測試改名之後，舊的名稱對不到任何測試，程式仍然以成功結束。同樣的寫法也能測試會結束自己的程式，或在途中送出訊號，見 [測試會結束自己行程的程式：子行程、結束碼、訊號與時間上限](/programming/rust/advanced/testing-process-exit/)。

新的程式裡沒有其他測試，就不會有別的執行緒先執行到同一行。修正之後，同樣的 14 個測試一起執行，重複 30 次；整個套件的測試重複 20 次，全部通過。

依修正前 25 次有 8 次失敗的比例，30 次都沒有失敗不太可能是碰巧；怎麼由失敗率與次數判斷，在 [測試與假物件：控制外部條件、共用狀態與偶發失敗](/programming/rust/basic/05-testing/fakes-and-flaky-tests/) 的〈由失敗率與執行次數判斷修正是否有效〉。

把測試單獨放進 `tests/` 底下的一個檔案也有同樣的效果，因為每個檔案各是一個執行檔；限制是只能測試函式庫公開的函式。這個測試要使用沒有公開的函式，所以沒有採用。

失敗時重新執行一次不是修正。程式真的少記一筆時，重新執行也可能通過。

## Dart 的測試

Dart 的每個測試檔在獨立的 isolate 執行，記憶體不共用，同一個檔案裡的測試也依序執行，所以套件內部的快取不會由別的測試先寫入。Rust 的測試預設由同一個程式的好幾個執行緒執行，任何全程式共用的狀態，包含第三方套件內部的，都由所有測試共用。

## 檢查日誌的測試怎麼安排

依要檢查的內容選擇，成本由低到高：

- **要檢查的是程式的決定，日誌只是輸出的方式**：讓函式回傳這個決定，例如回傳「剛剛變成不能用」，測試檢查回傳值。測試不需要接收日誌，也不受這個快取影響。
- **要檢查的那一行日誌，只有這個測試會執行到**：直接用 `with_default`。之後別的測試也執行到同一行時，就要改用後面的做法。
- **一個測試檔整個都在檢查日誌**：放在 `tests/` 底下的一個檔案，用 `tracing::subscriber::set_global_default` 設定整個程式共用的接收端。它在一個程式裡只能設定一次，第二次會得到錯誤，所以放進 `LazyLock`，每個測試開始時使用它；再用鎖讓測試輪流執行，並在開始時清空已經收到的內容。`LazyLock` 的用法在 [內部可變性：用 Cell 與 RefCell 在 &self 的方法裡修改欄位](/programming/rust/basic/03-ownership/interior-mutability/)。
- **少數測試要檢查日誌，而同一個執行檔還有其他測試會執行到同樣的位置**：讓它在另外的程式裡單獨執行。

測試單獨執行會通過、一起執行有時失敗時，成因不一定在自己的程式裡。套件的文件或原始碼裡，由整個程式共用而只設定一次的內容，都可能由另一個測試先設定。
