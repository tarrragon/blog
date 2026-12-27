---
title: "SQLite 的批次寫入：每筆一個 SAVEPOINT、STRICT 的型別轉換與記憶體狀態的更新時機"
date: 2026-12-27
description: "說明一批資料裡有幾筆違反約束時，怎麼用 rusqlite 的 SAVEPOINT 只撤銷那幾筆、為什麼由資料庫判斷哪一筆不符合、哪些錯誤不能當成單筆被拒絕、與整批重做的耗時差別、STRICT 的資料表仍會轉換哪些值，以及記憶體裡的資料為什麼要在交易的閉包裡、COMMIT 之後更新"
weight: 17
tags: ["rust", "sqlite", "rusqlite", "transaction", "tokio"]
---

用戶端一次送來很多筆資料，其中幾筆不符合資料庫的規定時，伺服器常要寫入其餘的，並逐筆回報結果。本篇說明一筆資料要寫入好幾個資料表時，怎麼用 SAVEPOINT 只撤銷不符合的那一筆、為什麼由資料庫判斷哪一筆不符合、哪些錯誤要讓整批失敗、它與整批重做的耗時差別、`STRICT` 的資料表仍然會轉換哪些值，以及記憶體裡另外保存一份資料時，什麼時候更新才不會與資料庫不同。最後整理選擇寫法的依據。

`rusqlite` 的交易與查詢的基本寫法在 [Rust 存取 SQLite 的套件：rusqlite 與 sqlx 的 SQL 檢查、migration 與選擇依據](/programming/rust/advanced/rusqlite-or-sqlx/)，同步的查詢怎麼放進 `async` 程式在 [在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消](/programming/rust/advanced/blocking-work-in-async/)。整批失敗、逐筆回報與遇到錯誤就停各適合什麼情形，屬於 API 的設計，在 [11.7 集合介面設計](/backend/11-api-design/collection-interface-design/) 的〈批次操作：部分失敗是預設、不是例外〉。

案例取自一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，仍在試作，還沒有上線；範例是另外寫的，都可以整段貼進 `src/main.rs`。輸出取自 rustc 1.101.0、rusqlite 0.43.0（內附的 SQLite 是 3.54.1）、tokio 1.55.0 與 macOS 15.3。

## 只撤銷一筆的 SAVEPOINT

一筆資料寫入好幾個資料表時，後面的寫入失敗，前面的已經留在交易（見 [Transaction（交易）](/backend/knowledge-cards/transaction/) 卡）裡。SAVEPOINT 是交易裡的標記，程式可以只撤銷標記之後的寫入，交易繼續進行。以下的範例替每一則筆記建立一個 SAVEPOINT。先加入套件：

```bash
cargo add rusqlite@0.43 --features bundled
```

```rust
use rusqlite::{Connection, Error, ErrorCode, params};

struct Note {
    title: &'static str,
    folder: i64,
}

/// 一則筆記寫入兩個資料表。
fn write_note(conn: &Connection, note: &Note) -> rusqlite::Result<()> {
    conn.execute("INSERT INTO history (title) VALUES (?1)", [note.title])?;
    conn.execute(
        "INSERT INTO notes (title, folder) VALUES (?1, ?2)",
        params![note.title, note.folder],
    )?;
    Ok(())
}

/// 違反約束只影響這一筆，其他錯誤影響整批。
fn is_rejected(error: &Error) -> bool {
    error.sqlite_error_code() == Some(ErrorCode::ConstraintViolation)
}

/// 每一筆的結果：`None` 是已寫入，`Some` 是被拒絕的原因。
fn write_batch(conn: &mut Connection, notes: &[Note]) -> rusqlite::Result<Vec<Option<String>>> {
    let mut transaction = conn.transaction()?;
    let mut results = vec![];
    for note in notes {
        let savepoint = transaction.savepoint()?;
        match write_note(&savepoint, note) {
            Ok(()) => {
                savepoint.commit()?;
                results.push(None);
            }
            Err(error) if is_rejected(&error) => {
                savepoint.finish()?;
                results.push(Some(error.to_string()));
            }
            Err(error) => return Err(error),
        }
    }
    transaction.commit()?;
    Ok(results)
}

fn main() -> rusqlite::Result<()> {
    let mut conn = Connection::open_in_memory()?;
    conn.execute_batch(
        "CREATE TABLE folders (id INTEGER PRIMARY KEY) STRICT;
         CREATE TABLE notes (
             title TEXT NOT NULL UNIQUE CHECK (title <> ''),
             folder INTEGER NOT NULL REFERENCES folders (id)
         ) STRICT;
         CREATE TABLE history (title TEXT NOT NULL) STRICT;
         INSERT INTO folders VALUES (1);",
    )?;
    let note = |title, folder| Note { title, folder };
    let notes = [note("購物", 1), note("購物", 1), note("", 1), note("繳費", 9), note("旅行", 1)];
    for (note, result) in notes.iter().zip(write_batch(&mut conn, &notes)?) {
        println!("{:?}：{}", note.title, result.unwrap_or("已寫入".to_string()));
    }
    let count: i64 = conn.query_row("SELECT count(*) FROM history", [], |row| row.get(0))?;
    println!("history 有 {count} 筆");
    Ok(())
}
```

```text
"購物"：已寫入
"購物"：UNIQUE constraint failed: notes.title
""：CHECK constraint failed: title <> ''
"繳費"：FOREIGN KEY constraint failed
"旅行"：已寫入
history 有 2 筆
```

`transaction.savepoint()` 建立標記，`commit` 保留標記之後的寫入。`finish` 照預設的方式結束，也就是撤銷；沒有呼叫 `commit` 就釋放時同樣會撤銷，寫出 `finish` 是為了讓撤銷本身失敗時得到錯誤。SAVEPOINT 的 `commit` 只是移除標記，資料要到整個交易 `commit` 才留在資料庫。`write_note` 的參數是 `&Connection`，`&savepoint` 與 `&transaction` 都能傳給它，所以同一個函式也能用在沒有 SAVEPOINT 的寫法。

三則不符合的筆記都是先寫入 `history`，才在 `notes` 失敗。拿掉 SAVEPOINT、遇到錯誤就繼續下一筆時，`history` 會有 5 筆，多出來的 3 筆沒有對應的筆記。

一筆資料只執行一個 `INSERT` 時，不需要 SAVEPOINT。一個 SQL 語句（statement）違反約束時，SQLite 預設只撤銷這個語句的寫入，交易裡其他的寫入不受影響，可以直接執行下一筆。

## 由資料庫判斷哪一筆不符合，以及要讓整批失敗的錯誤

範例沒有在寫入之前檢查標題是否重複或資料夾是否存在，而是執行寫入，由資料庫的約束（見 [Constraint（約束）](/backend/01-database/sql/knowledge-cards/constraint/) 卡）決定。規則只有資料表裡的一份；在程式裡另外寫一份時，兩份可能不同，而且同一批的前一筆會影響後一筆，例如兩則相同的標題，檢查時還要把這一批已經接受的筆記算進去。刪除一組有參照關係的資料時相反，能不能刪除取決於整組的關係，要先算出完整的清單再執行，寫法在 [先規劃、再套用：把刪除的判斷寫成純函式](/programming/rust/advanced/plan-then-apply/)。

順序也由資料庫判斷：資料夾與筆記在同一批時，資料夾要排在前面，否則筆記寫入時資料夾還不存在。

外鍵（見 [Foreign Key（外鍵）](/backend/01-database/sql/knowledge-cards/foreign-key/) 卡）要開啟檢查才會拒絕資料。SQLite 本身預設不檢查；`bundled` 功能編譯套件附帶的 SQLite，並讓它預設開啟，所以範例沒有另外設定。使用作業系統的 SQLite 時，要自己開啟並讀回來確認，寫法在 [Rust 存取 SQLite 的套件：rusqlite 與 sqlx 的 SQL 檢查、migration 與選擇依據](/programming/rust/advanced/rusqlite-or-sqlx/) 的〈確認 PRAGMA 設定已經生效〉。

外鍵宣告成 `DEFERRABLE INITIALLY DEFERRED` 時，檢查延後到整個交易 `commit` 才進行，SAVEPOINT 的 `commit` 不會發現錯誤。實測寫入一筆參照不存在的資料，SAVEPOINT 成功，交易的 `commit` 得到 `FOREIGN KEY constraint failed`，整批都沒有寫入，而且看不出是哪一筆。要逐筆回報時，外鍵使用預設的立即檢查。

`is_rejected` 只把違反約束當成單筆的結果。磁碟已滿、資料庫被另一個連線鎖住或檔案損壞時，下一筆多半同樣失敗。而且磁碟已滿或讀寫失敗時，SQLite 可能已經自動撤銷整個交易，前面寫入的幾筆也不在了；交易撤銷之後才執行的寫入不屬於任何交易，會各自直接存進資料庫。所以 `write_batch` 直接回傳錯誤，`transaction` 釋放時撤銷整批，用戶端之後重送整批。

有些錯誤由資料的內容造成，卻不算違反約束，例如文字 `"x"` 寫入 `INTEGER PRIMARY KEY` 時得到 `datatype mismatch`。這種資料會讓整批每次都失敗，重送也沒有用，所以型別與長度要在寫入之前檢查。範例的欄位用 `i64`，不會遇到這一種。

範例回傳資料庫的錯誤文字是為了看得到原因。實際的伺服器用 `sqlite_extended_error_code()` 分辨是哪一種約束，例如 2067 是 `UNIQUE`，再轉成自己的錯誤碼，因為錯誤文字包含資料表與欄位的名稱。錯誤碼怎麼轉成回應，在 [axum 的錯誤回應：兩層錯誤型別、IntoResponse、檢查的先後與日誌的內容](/programming/rust/advanced/axum-error-responses/)。

## 整批重做與 SAVEPOINT 的耗時

另一種寫法不使用 SAVEPOINT：遇到不符合的一筆時撤銷整個交易，記下這一筆，再從頭寫入其他的。每多一筆不符合，就多重做一次。試作的伺服器第一版遇到同一批的資料互相衝突時這樣做，1000 筆刻意安排的資料，最壞的情形花了 8.14 秒；改成每筆一個 SAVEPOINT 之後是 0.15 到 0.18 秒。

以下用兩個相似的資料表另外量測，每批 1000 筆，資料庫是 WAL 模式的檔案，SQL 用 `prepare_cached` 保留解析的結果，以 `--release` 建置，先執行五次不計時，再執行二十次取中位數。資料表與檢查都比試作的伺服器少，所以秒數不能與前一段比較，看的是兩種寫法的差別：

| 資料                         | 每筆一個 SAVEPOINT | 整批重做 | 重做的次數 |
| ---------------------------- | ------------------ | -------- | ---------- |
| 全部符合                     | 1.5 ms             | 0.8 ms   | 0          |
| 平均分散的 10 筆重複         | 1.5 ms             | 3.3 ms   | 10         |
| 前 500 筆符合，後 500 筆重複 | 1.7 ms             | 120 ms   | 500        |

全部符合時，每筆一個 SAVEPOINT 需要兩倍左右的時間，在這組資料相差不到 1 毫秒；有 10 筆不符合時，整批重做就已經比較慢。整批重做的時間隨不符合的筆數增加，而且愈晚才遇到不符合的資料，每次要重寫的愈多。用戶端送來的內容不受伺服器控制，所以量測時要刻意準備這種資料，只用符合的資料量測，會得到整批重做比較快的結論。

## STRICT 的資料表仍會轉換的值

`STRICT` 讓 SQLite 拒絕型別不符的值，但在拒絕之前會先照欄位的型別轉換（規則見 [Type Affinity](/backend/knowledge-cards/type-affinity/) 卡），轉換得了就接受。以下是用 `rusqlite` 寫入再讀回的實測結果：

| 欄位的型別 | 寫入的值                                | 結果                                                 |
| ---------- | --------------------------------------- | ---------------------------------------------------- |
| `INTEGER`  | 文字 `"5"`、`"5.0"`、`" 5"`，小數 `5.0` | 整數 5                                               |
| `INTEGER`  | 文字 `"x"`，小數 `5.5`                  | `cannot store TEXT value in INTEGER column` 這類錯誤 |
| `TEXT`     | 整數 5、小數 `5.5`                      | 文字 `"5"`、`"5.5"`                                  |
| `REAL`     | 整數 9007199254740993                   | 小數 9007199254740992.0，數值改變了                  |
| `ANY`      | 以上各種                                | 保持原本的型別與內容                                 |

`cannot store TEXT value in INTEGER column` 屬於違反約束，`is_rejected` 把它當成單筆的結果；前面提到的 `INTEGER PRIMARY KEY` 與 `datatype mismatch` 則不是。

`REAL` 的例子改變了數值，SQLite 仍然接受：`f64` 能精確表示的連續整數只到 2 的 53 次方，超過的整數存成小數時會取接近的值。`CHECK (typeof(n) = 'integer')`（`n` 是欄位名稱）也擋不下 `"5"`，因為 `CHECK` 執行時值已經轉換過。

資料只存在這一個欄位時，轉換通常沒有影響。伺服器另外保存用戶端送來的原始 JSON，或要把收到的值原樣送給其他裝置時，兩邊就會不同：JSON 是 `"5"`，欄位是 5。所以型別要在寫入之前檢查。用 `serde` 解析成欄位是 `i64` 的 `struct` 時，`"5"` 與 `5.0` 都會得到錯誤；從 `serde_json::Value` 取出內容當參數寫入時，沒有經過這項檢查，要自己用 `value.is_i64()` 這類方法判斷。`serde` 的錯誤與用法在 [serde 與一行一則訊息的連線：JSON 的讀寫、缺少的欄位與長度上限](/programming/rust/basic/08-system-and-data/serde-and-socket/)。

## 記憶體狀態的更新時機

伺服器把常用的資料另外放在記憶體，讀取時就不必查詢資料庫。寫入時兩份都要更新，更新記憶體的程式寫在哪裡，會影響兩份能否保持相同。`rusqlite` 是同步的，所以 `async` 的伺服器用 `spawn_blocking` 把寫入交給另一條執行緒，要執行的內容寫成閉包。

以下的程式比較寫在閉包裡與寫在 `.await` 之後。寫入用等待 200 毫秒代表，`timeout` 在途中取消等待，代表用戶端斷線之後，`axum` 這類 HTTP 伺服器套件不再執行處理函式的情形。先加入 `tokio`：

```bash
cargo add tokio@1 --features macros,rt-multi-thread,time
```

```rust
use std::sync::{Arc, Mutex};
use std::time::Duration;

use rusqlite::Connection;
use tokio::task::spawn_blocking;
use tokio::time::{sleep, timeout};

const WRITE_TIME: Duration = Duration::from_millis(200);

struct Store {
    conn: Connection,
    /// 與資料表相同的清單，讀取時不必查詢
    titles: Vec<String>,
}

/// 在同一次取得鎖的期間寫入資料庫，並換上新的清單。
fn add(store: &Mutex<Store>, title: &str) -> rusqlite::Result<()> {
    let mut store = store.lock().unwrap();
    let mut titles = store.titles.clone();
    let transaction = store.conn.transaction()?;
    transaction.execute("INSERT INTO notes VALUES (?1)", [title])?;
    titles.push(title.to_string());
    std::thread::sleep(WRITE_TIME);
    transaction.commit()?;
    store.titles = titles;
    Ok(())
}

async fn update_in_closure(store: Arc<Mutex<Store>>) {
    spawn_blocking(move || add(&store, "購物")).await.unwrap().unwrap();
}

async fn update_after_await(store: Arc<Mutex<Store>>) {
    let writer = Arc::clone(&store);
    let write = move || {
        let store = writer.lock().unwrap();
        store.conn.execute("INSERT INTO notes VALUES ('購物')", []).unwrap();
        std::thread::sleep(WRITE_TIME);
    };
    spawn_blocking(write).await.unwrap();
    store.lock().unwrap().titles.push("購物".to_string());
}

fn open() -> Arc<Mutex<Store>> {
    let conn = Connection::open_in_memory().unwrap();
    conn.execute_batch("CREATE TABLE notes (title TEXT NOT NULL UNIQUE) STRICT").unwrap();
    Arc::new(Mutex::new(Store { conn, titles: vec![] }))
}

async fn report(name: &str, store: &Mutex<Store>) {
    // 等已經開始的寫入做完
    sleep(WRITE_TIME * 2).await;
    let store = store.lock().unwrap();
    let count = "SELECT count(*) FROM notes";
    let count: i64 = store.conn.query_row(count, [], |row| row.get(0)).unwrap();
    println!("{name}：資料庫 {count} 筆，記憶體 {} 筆", store.titles.len());
}

#[tokio::main]
async fn main() {
    let store = open();
    let _ = timeout(WRITE_TIME / 4, update_after_await(Arc::clone(&store))).await;
    report("在 await 之後更新", &store).await;

    let store = open();
    let _ = timeout(WRITE_TIME / 4, update_in_closure(Arc::clone(&store))).await;
    report("在閉包裡更新", &store).await;
}
```

```text
在 await 之後更新：資料庫 1 筆，記憶體 0 筆
在閉包裡更新：資料庫 1 筆，記憶體 1 筆
```

`spawn_blocking` 的閉包開始之後會做完，不受取消影響；`.await` 之後的程式在取消之後不再執行。所以寫在 `.await` 之後的更新可能沒有執行，而資料已經寫入，兩份從此不同，要到重新啟動、從資料庫重新讀取時才恢復。用戶端斷線時哪些程式會繼續執行，在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/) 的〈用戶端斷線時的寫入〉。

用戶端沒有收到回應，不知道資料已經寫入，會重新送出同一批。照〈只撤銷一筆的 SAVEPOINT〉的寫法，已經寫入的每一筆都會得到 `UNIQUE constraint failed`，用戶端會以為被拒絕。所以每一筆要帶著用戶端產生的識別碼，識別碼已經存在、內容也相同時回報成功，做法見 [Idempotency Key（冪等鍵）](/backend/knowledge-cards/idempotency-key/) 卡。

`add` 的順序依據如下：

- **先改複本，`commit` 之後才換上**：寫入或 `commit` 失敗時，`?` 提早離開，複本直接丟掉，`store.titles` 沒有改變。直接修改 `store.titles` 時，失敗之後還要自己改回來。
- **放開鎖之前換上**：`lock` 的結果保留到函式結束，其他執行緒看不到「資料庫已經更新，記憶體還沒有」的狀態。先放開鎖再換上時，兩次寫入可能以相反的先後換上，後寫入的清單被先寫入的蓋掉。代價是寫入期間，讀取清單的程式也要等同一個鎖。

清單很大時，每次複製的成本會變高。改成在交易期間只收集要新增的項目，`commit` 之後加進原本的清單，也能維持同樣的順序。

寫入失敗的日誌也要寫在閉包裡。用戶端斷線之後，`.await` 後面的程式不再執行，`commit` 失敗的錯誤交回去時已經沒有人接收，寫在那裡的日誌就不會留下。閉包 panic 時也一樣，`JoinHandle` 帶著的錯誤沒有人讀取，只剩標準錯誤輸出的 panic 訊息；日誌另外送往別處時，要在閉包裡用 `std::panic::catch_unwind` 攔下並記錄。攔下只是為了留下紀錄：持有鎖的期間 panic 時，`Mutex` 會留下記號，之後 `lock().unwrap()` 每次都會 panic，處理方式在 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。

試作的伺服器原本把日誌寫在 `.await` 之後，用戶端斷線時，`commit` 失敗就沒有紀錄，後來才移進閉包。

## 批次寫入與記憶體狀態的選擇依據

- **一筆資料只有一個 SQL 語句**：不用 SAVEPOINT，違反約束時只撤銷那個語句。其他錯誤仍然要讓整批失敗。
- **一筆資料有好幾個語句，要逐筆回報結果**：每筆一個 SAVEPOINT，代價是全部符合時需要兩倍左右的寫入時間。
- **整批必須全部成功或全部失敗，例如互相依賴的資料**：只用交易，遇到第一個錯誤就回傳，不會留下不完整的一批。
- **幾乎沒有不符合的資料，而且來源由自己控制，例如匯入自己產生的檔案**：整批重做也可以，全部符合時比較快。來源是外部的用戶端時，仍然選每筆一個 SAVEPOINT，因為整批重做的時間會隨對方送來的內容增加。
- **直接查詢就夠快**：不在記憶體另外保存，只有資料庫一份就不會出現兩份內容不同的情形。SQLite 與伺服器在同一台電腦，先量測查詢的時間再決定。
- **記憶體要另外保存一份**：更新寫在執行交易的閉包裡，在 `commit` 之後、放開鎖之前。用戶端在途中斷線時，記憶體與資料庫的內容仍然相同。
