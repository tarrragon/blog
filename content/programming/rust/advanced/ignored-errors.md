---
title: "用 let _ 略過錯誤的條件：中斷連線失效的案例與控制先後的測試"
date: 2026-12-26
description: "說明用 let _ 略過錯誤在什麼條件下成立，並以一支磁碟監控程式中斷連線沒有生效、錯誤卻被丟掉的案例，說明原有的測試為什麼都通過、怎麼用 channel 控制先後寫出修正前會失敗的測試"
weight: 5
tags: ["rust", "error-handling", "testing", "shutdown"]
---

呼叫失敗而它的目的已經達到，或已經沒有人需要它的結果時，可以用 `let _ =` 略過，例如把計算結果送給已經離開的接收端。本篇說明 `let _ =` 丟掉了哪些資訊、一次中斷連線失效而錯誤被 `let _ =` 丟掉的案例、原有的測試為什麼沒有發現、怎麼寫出修正前會失敗的測試，以及略過錯誤的條件。案例取自一支磁碟監控程式關閉連線的步驟，完整的關閉流程在 [多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒](/programming/rust/advanced/graceful-shutdown-condvar/)。

需要處理的錯誤怎麼傳遞與分類，在 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/)。標明取自磁碟監控程式的片段不能單獨執行；其餘的範例是完整的程式，可以整段貼進 `src/main.rs`。輸出取自 rustc 1.101.0 與 macOS 15.3，範例用到的 `UnixStream` 在 Windows 沒有提供。

## let _ 丟掉的資訊

呼叫 `fs::remove_file(path);` 而沒有使用它回傳的 `Result` 時，編譯器會提出警告，這項檢查的名稱是 `unused_must_use`。寫成 `let _ = fs::remove_file(path);` 時警告就消失：寫程式的人用這個寫法表示知道有結果而不使用。

消失的不只是警告。執行時也沒有任何訊息，檔案是否刪除、沒有刪除的原因，都不會留下紀錄。略過的判斷如果漏掉一種失敗，編譯器之後不會再提醒。右邊的值需要保留時，例如鎖或名額，`let _ =` 還會讓它立刻釋放，見 [用 Drop 歸還資源：離開函式的路徑、不會執行的情形與歸還失敗](/programming/rust/advanced/returning-resources-with-drop/)。

## 案例：中斷連線沒有生效

一支磁碟監控程式關閉時，最多等待處理中的要求 1 秒，時間到了就中斷剩下的連線，之後的回應不應該再送到對方。關閉分成兩步：先關閉每條連線的讀取方向，不再接受新的要求；時間到了，再關閉讀取與寫入兩個方向。以下是這支程式第一版的第二步：

```rust
fn disconnect_all(&self) {
    let mut state = locked(&self.state);
    state.is_closed = true;
    shut_down(&state, Shutdown::Both);
}

fn shut_down(state: &State, how: Shutdown) {
    for stream in state.streams.values() {
        // 對方已經離開時會失敗，結果相同
        let _ = stream.shutdown(how);
    }
}
```

`locked` 鎖定並取得共用的狀態，`streams` 是目前的連線，`Shutdown::Both` 表示同時關閉兩個方向。註解寫了略過錯誤的理由：對方已經離開時，沒有要中斷的對象。

這個理由只涵蓋一種失敗。以下的程式依序呼叫 `shutdown`，再寫入一段內容，模擬時間到了之後才完成的回應：

```rust
use std::io::{Read, Write};
use std::net::Shutdown;
use std::os::unix::net::UnixStream;

fn close_in_order(steps: &[Shutdown]) -> std::io::Result<String> {
    let (mut client, mut server) = UnixStream::pair()?;
    for step in steps {
        let result = server.shutdown(*step).map_err(|error| error.kind());
        println!("{step:?}：{result:?}");
    }
    // 模擬還在執行的處理程式，之後才送出回應。寫入失敗時，對方收到的是空的內容
    let _ = server.write_all(b"late");
    drop(server);

    let mut received = String::new();
    client.read_to_string(&mut received)?;
    Ok(received)
}

fn main() -> std::io::Result<()> {
    let received = close_in_order(&[Shutdown::Read, Shutdown::Both])?;
    println!("對方收到 {received:?}");

    println!("---");
    let received = close_in_order(&[Shutdown::Read, Shutdown::Write])?;
    println!("對方收到 {received:?}");
    Ok(())
}
```

```text
Read：Ok(())
Both：Err(NotConnected)
對方收到 "late"
---
Read：Ok(())
Write：Ok(())
對方收到 ""
```

`UnixStream::pair` 建立一條兩端都在同一支程式裡的連線。在 macOS 15.3 上，讀取方向已經關閉時再呼叫 `Shutdown::Both` 會失敗，寫入方向也沒有關閉，回應仍然送到對方；其他作業系統的結果可能不同，可以執行同一支程式確認。系統回傳了 `NotConnected`，但 `let _ =` 把它丟掉，程式看起來照預期執行。對方已經離開時回傳的也是 `NotConnected`，所以只看錯誤的種類，分不出寫入方向是否還開著。

修正的方式是把 `disconnect_all` 裡的 `shut_down(&state, Shutdown::Both)` 換成分別關閉兩個方向，以下同樣取自這支程式：

```rust
shut_down(&state, Shutdown::Read);
shut_down(&state, Shutdown::Write);
```

伺服器沒有經過正常的關閉步驟就釋放時，讀取方向還開著，所以這裡兩個方向都要關閉。經過正常步驟時讀取方向已經關閉，第二次關閉會失敗，但不影響接著關閉寫入方向。

`shut_down` 裡的 `let _ =` 沒有改，註解則改寫成「對方已經離開，或這個方向已經關閉時會失敗，都不必再處理」，並註明只適用於單一方向。每次只關閉一個方向時，兩種失敗發生之後，那個方向都已經不能使用，略過錯誤的理由才成立。

## 原有的測試沒有發現中斷失效的原因

磁碟監控程式原本有兩個關閉的測試，都通過：

| 測試的情形                       | 執行過的步驟                                          |
| -------------------------------- | ----------------------------------------------------- |
| 關閉時等待處理中的回應送完       | 關閉讀取方向，回應在時間內完成；中斷時已經沒有連線    |
| 沒有正常關閉，直接釋放伺服器的值 | 只呼叫 `Shutdown::Both`；讀取方向沒有先關閉，所以成功 |

錯誤只在「先關閉讀取方向，而且超過等待時間」時出現。第一個測試關閉了讀取方向，但沒有超過等待時間；第二個測試沒有先關閉讀取方向，也沒有等待。關閉讀取方向與 `Shutdown::Both` 各自都有測試執行過，依實際順序接在一起的情形則沒有。

## 用 channel 控制先後的測試

缺少的測試需要一個超過等待時間的要求。用 `sleep` 讓處理的時間比上限長也能做到，但電腦忙碌時先後可能改變，測試就會偶發失敗，這類失敗的成因在 [測試與假物件：控制外部條件、共用狀態與偶發失敗](/programming/rust/basic/05-testing/fakes-and-flaky-tests/)。磁碟監控程式新增的測試改用兩個 channel，由測試決定每一步什麼時候發生：

```rust
let (started, wait_started) = mpsc::channel();
let (release, wait_release) = mpsc::channel::<()>();
let wait_release = Mutex::new(wait_release);
let handler: Handler = Arc::new(move |_| {
    started.send(()).unwrap();
    // 測試提早失敗時 release 已經釋放，這裡會立刻返回，不會卡住
    let _ = locked(&wait_release).recv();
    b"late\n".to_vec()
});
// 省略：用 handler 啟動伺服器 listener，建立連線 client 並送出要求
wait_started.recv_timeout(WAIT).unwrap();
listener.close(Duration::from_millis(1));
release.send(()).unwrap();
let mut received = String::new();
client.read_to_string(&mut received).unwrap();
assert_eq!(received, "", "關閉之後不可收到回應");
```

`handler` 是伺服器收到要求時呼叫的閉包。它的型別 `Handler` 要求閉包能由好幾個執行緒同時呼叫，而 `Receiver` 不能同時使用，所以放進 `Mutex`。`WAIT` 是測試自己的等待上限，用來避免 `handler` 沒有被呼叫時測試一直卡住，與關閉的等待時間無關。

先後由兩個 channel 保證。`handler` 先經由 `started` 通知測試「已經開始處理」，再停在 `wait_release` 等待放行。測試收到通知之後才呼叫 `close`，所以關閉時一定有一個處理中的要求；`close` 回傳之後才放行，所以這個要求一定超過等待時間。等待時間因此可以設成 1 毫秒，測試也很快完成。

這個測試在修正之前執行，結果是失敗：

```text
assertion `left == right` failed: 關閉之後不可收到回應
  left: "late\n"
 right: ""
```

修正之後重複執行 20 次都通過。測試在修正之前因為這個錯誤而失敗，可以確認它檢查的是這個錯誤；修正之後才寫的測試，要暫時還原修正再執行一次，才能確認。

## 略過錯誤的條件

略過一個錯誤是否成立，依據是這個呼叫有哪些失敗的成因，以及每一種成因發生之後，呼叫的目的是否已經達到：

- **每一種失敗之後，目的都已經達到，或已經沒有人需要這個結果**：略過不會遺漏任何事。關閉單一方向時它已經關閉，或把結果送給已經離開的接收端，屬於這一類。送出的是要對方做的工作時不在此列，接收端離開代表工作沒有人做。
- **有一種失敗代表目的沒有達到，而程式有別的做法**：全部略過時，程式不會執行那個做法。讀取設定檔失敗時，檔案不存在可以使用預設值，沒有權限則要告訴使用者，兩者要分開處理。
- **有一種失敗代表目的沒有達到，而程式沒有別的做法**：略過之後不會留下線索，寫進日誌才查得到失敗的原因。刪除暫存檔屬於這一類：檔案已經不存在時目的已經達到，沒有權限時檔案會一直留在磁碟上。用 `error.kind()` 可以只略過 `NotFound`，其餘寫進日誌，寫法在 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/) 的〈依錯誤的種類分開處理〉。失敗的就是寫日誌本身時，改寫到標準錯誤輸出，例如 `eprintln!`。
- **失敗的成因還不清楚**：略過的理由只涵蓋想到的那幾種。在開發時印出錯誤可以看到實際發生的失敗，但只限於執行過的路徑：這個案例要讓一個要求超過等待時間，才會執行到 `Shutdown::Both` 並印出 `NotConnected`。

註解的內容影響這個判斷日後能不能重新檢查。註解寫出會發生的每一種失敗，以及各自不必處理的理由時，之後的人把關閉單一方向改成兩個方向，看得出理由不再成立；只寫想到的那一種時，看不出來。

`match` 裡的 `Err(_)`、`ok()` 與 `unwrap_or_default()` 也會丟掉錯誤的內容，適用同樣的條件。
