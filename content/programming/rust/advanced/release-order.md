---
title: "Rust 的釋放順序：變數、欄位、閉包捕捉的值與兩個案例"
date: 2026-12-26
description: "說明 Rust 的變數、struct 欄位與閉包捕捉的值依什麼順序釋放、哪些順序沒有規定，以及怎麼指定順序，並以連線與名額、socket 檔案與檔案鎖兩個案例說明順序錯誤時會發生什麼"
weight: 2
tags: ["rust", "ownership", "resource-management", "concurrency"]
---

兩項資源的歸還有先後關係時，釋放的順序錯誤會造成很難重現的失敗。本篇說明變數與 `struct` 欄位的釋放順序、閉包捕捉的值在什麼時候釋放、怎麼指定順序，並用一支磁碟監控程式的兩個案例說明：連線與名額的歸還順序影響對方重新連線，socket 檔案與檔案鎖的歸還順序影響新啟動的程式。把歸還寫進 `Drop` 的做法，在 [用 Drop 歸還資源：離開函式的路徑、不會執行的情形與歸還失敗](/programming/rust/advanced/returning-resources-with-drop/)。

除了標明取自磁碟監控程式的片段，範例都是完整的程式，可以整段貼進 `src/main.rs` 執行。輸出取自 rustc 1.101.0。

## 變數與欄位的釋放順序

同一個作用範圍的變數，後宣告的先釋放。`struct` 則先執行自己的 `drop`，再依宣告的順序釋放欄位：

```rust
struct Named(&'static str);

impl Drop for Named {
    fn drop(&mut self) {
        println!("釋放 {}", self.0);
    }
}

struct Service {
    _socket: Named,
    _lock: Named,
}

impl Drop for Service {
    fn drop(&mut self) {
        println!("Service 自己的 drop");
    }
}

fn main() {
    let _first = Named("先宣告的變數");
    let _second = Named("後宣告的變數");
    let service = Service {
        _socket: Named("欄位 _socket"),
        _lock: Named("欄位 _lock"),
    };
    drop(service);
    println!("main 結束前");
}
```

```text
Service 自己的 drop
釋放 欄位 _socket
釋放 欄位 _lock
main 結束前
釋放 後宣告的變數
釋放 先宣告的變數
```

`Named` 的欄位沒有名稱，用 `.0` 讀取。變數的順序與宣告相反，因為後宣告的變數可能借用先宣告的，借用的一方要先結束。欄位的順序與宣告相同，依據是 `struct` 宣告的順序，不是建立值時書寫的順序，所以調整欄位的排列也會改變釋放的先後。`drop(service)` 把值移進標準函式庫的 `drop` 函式，值在那裡立刻釋放，用來在作用範圍結束之前提早歸還。

## 閉包捕捉的值的釋放順序

閉包使用外面的變數，稱為捕捉（capture）。`move` 閉包捕捉的值屬於閉包本身，在閉包的內容執行完、區域變數都釋放之後才釋放：

```rust
use std::thread;

struct Named(&'static str);

impl Drop for Named {
    fn drop(&mut self) {
        println!("釋放 {}", self.0);
    }
}

fn serve(stream: &Named, slot: &Named) {
    println!("使用 {} 與 {}", stream.0, slot.0);
}

fn main() {
    let stream = Named("連線");
    let slot = Named("名額");
    let worker = thread::spawn(move || {
        let _local = Named("區域變數");
        serve(&stream, &slot);
    });
    worker.join().unwrap();

    println!("---");
    let stream = Named("連線");
    let slot = Named("名額");
    let worker = thread::spawn(move || {
        let slot = slot;
        serve(&stream, &slot);
    });
    worker.join().unwrap();
}
```

```text
使用 連線 與 名額
釋放 區域變數
釋放 連線
釋放 名額
---
使用 連線 與 名額
釋放 名額
釋放 連線
```

第一段先釋放連線、再釋放名額，是這次執行的結果，與變數宣告的順序無關。[Rust 的語言參考](https://doc.rust-lang.org/reference/destructors.html)沒有規定 `move` 閉包捕捉的值彼此的釋放順序，程式不能依賴它。

第二段的 `let slot = slot;` 把 `slot` 從捕捉的值變成區域變數。區域變數比捕捉的值先釋放，所以名額在連線之前歸還。兩項資源的歸還有先後要求時，這樣寫就能指定順序。

閉包只捕捉它用到的部分。閉包裡完全沒有用到的變數不會移進去；若只寫 `stream.0`，而這個欄位的型別實作了 `Copy`，捕捉到的就是欄位的複本，`stream` 本身留在 `main`，到 `main` 結束才釋放。要讓執行緒負責歸還一個值時，閉包裡要用到整個值，例如範例的 `&stream`，或寫 `let stream = stream;`。

## 案例：連線與名額的歸還順序

一支磁碟監控程式讓其他程式連線查詢資料，每個連線入口最多同時接受 8 條連線，每條連線用一個執行緒處理，結束時歸還名額。`Slot` 代表一個名額，歸還寫在 `Drop` 裡，所以處理要求的執行緒 panic 時，名額也不會遺失：

```rust
impl Drop for Slot {
    fn drop(&mut self) {
        locked(&self.connections.state).streams.remove(&self.id);
        self.connections.one_left.notify_all();
    }
}
```

`locked` 是這支程式自己的函式，鎖定 `Mutex` 並取得內容，先前有執行緒持有鎖時 panic 也照常取得，所以這個 `drop` 不會 panic；`streams` 記錄目前的連線，移除一筆就空出一個名額；`notify_all` 通知正在等待連線結束的執行緒，用法在 [多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒](/programming/rust/advanced/graceful-shutdown-condvar/)。

連線與名額由同一個閉包捕捉時，歸還的先後會影響連線另一端的程式（以下稱對方）。連線先關閉時，對方看到連線結束就可能立刻重新連線，而名額還沒歸還，新的連線會被當成額滿而拒絕。以下用一支小程式在 macOS 上模擬，兩端用 `UnixStream` 連接，對方讀到連線結束的當下檢查名額，重複 2,000 次，記錄名額還沒歸還的次數：

| 寫法                                      | 名額還沒歸還的次數             |
| ----------------------------------------- | ------------------------------ |
| 連線先釋放                                | 三次執行分別是 222、56、271 次 |
| 連線先釋放，並讓歸還名額的動作慢 0.2 毫秒 | 約 2,000 次                    |
| 用 `let slot = slot;` 讓名額先釋放        | 0 次                           |

歸還名額的動作慢 0.2 毫秒之後，幾乎每一次都發生，表示次數取決於連線關閉到名額歸還之間的時間。這段時間很短時，錯誤只在對方剛好在其中重新連線才看得到，而且每次執行的次數都不同，很難從測試的失敗訊息找到原因。

磁碟監控程式的名額先於連線歸還，由 `streams` 裡保存的另一份連線保證。程式為了從其他執行緒中斷連線，用 `try_clone` 產生同一條連線的另一份，放在 `streams` 裡，歸還名額時才移除。沒有呼叫 `shutdown` 中斷時，同一條連線的每一份都關閉之後，對方才會看到結束，所以只要 `streams` 裡還有一份，也就是名額還沒歸還，對方就看不到結束。

這支程式同時寫了 `let slot = slot;`。有了 `streams` 裡的那一份，拿掉這一行不會改變結果：在小程式裡照樣多保存一份，再讓連線先釋放，次數仍然是 0。這一行在日後不再保存另一份時才有作用。判斷歸還的順序時，因此要找出同一條連線的每一份各在哪裡釋放，只看一個閉包不夠。

## 案例：socket 檔案與檔案鎖的歸還順序

同一支程式用 socket 檔案接受連線。socket 檔案是同一台電腦的程式互相連線時使用的位址，以檔案路徑表示，建立它的程式結束時不會自動刪除。程式另外用 `File` 的 `try_lock` 鎖定一個檔案，確保同一時間只有一個程序（process）在執行。兩項資源的歸還方式不同：

```rust
struct SocketFile(PathBuf);

impl Drop for SocketFile {
    fn drop(&mut self) {
        // 可能已被使用者刪除；其他情況留下的檔案，下次啟動時會清除
        let _ = fs::remove_file(&self.0);
    }
}

pub struct Daemon {
    // 省略：其他欄位
    ui_listener: Option<Listener>,
    // 省略：其他欄位
    /// 只是持有它：檔案關閉時系統才會解除鎖定。
    _lock: File,
}
```

`File` 釋放時關閉檔案，系統隨之解除鎖定，所以檔案鎖不需要自己寫 `Drop`，只要讓 `_lock` 欄位存在。

`Daemon` 保存程式執行期間的狀態，`Listener` 負責接受連線，並持有 `SocketFile`。`Daemon` 自己的 `drop` 用 `take` 從 `Option` 欄位取出 `Listener` 並關閉，所以它比其他欄位先釋放，socket 檔案也在這時刪除。`_lock` 是 `Daemon` 的最後一個欄位，在這之後才釋放，所以解除鎖定時 socket 檔案已經刪除。順序相反時，新啟動的程序可能在舊程序刪除 socket 檔案之前就取得鎖，並建立自己的 socket 檔案，這個新檔案接著被舊程序刪掉，其他程式就找不到位址，連不上新的程序。

程式被強制結束時，兩者的結果不同：檔案鎖由系統管理，程式消失時就解除；socket 檔案留在磁碟上。所以這支程式啟動時先取得鎖，再刪除上次留下的 socket 檔案；取得鎖代表沒有其他程序在執行，刪除的檔案就不會是別的程序正在使用的。

## 依資源所在的位置指定歸還順序

指定順序的方法取決於兩項資源放在哪裡：

- **同一個作用範圍的變數**：要後歸還的先宣告，或對要先歸還的呼叫 `drop(變數)`。後一種寫法讀的人看得出順序是刻意的。
- **同一個 `struct` 的欄位**：要先歸還的放在前面。日後整理欄位的人看不出順序有作用，所以理由要寫在註解；放進自己的 `drop` 用 `take` 取出時，順序寫在程式碼裡，不受欄位排列影響。
- **同一個閉包捕捉的值**：彼此的順序沒有規定，要先歸還的用 `let` 改成區域變數。
- **同一項資源有好幾份**，例如 `try_clone` 產生的連線：最後一份釋放才算歸還，順序由那一份的位置決定。
