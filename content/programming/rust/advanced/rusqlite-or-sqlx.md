---
title: "Rust 存取 SQLite 的套件：rusqlite 與 sqlx 的 SQL 檢查、migration 與選擇依據"
date: 2026-12-26
description: "比較 rusqlite 與 sqlx 存取 SQLite 的方式：同步與 async 的差別、設定是否生效的確認方法、SQL 寫錯時在編譯、測試或執行的哪一步發現、migration 工具在已套用的版本被修改、套用失敗與重建資料表時的行為、rusqlite 與它的 migration 套件要求不同版本時的衝突，以及依程式的結構與 SQL 的寫法選擇的依據"
weight: 11
tags: ["rust", "sqlite", "rusqlite", "sqlx", "database"]
---

Rust 程式存取 SQLite 時，常見的兩個套件是 `rusqlite` 與 `sqlx`。`rusqlite` 是同步的，直接包裝 SQLite 的 C 函式庫；`sqlx` 是 `async` 的，也支援 PostgreSQL 與 MySQL，並能在編譯時檢查 SQL。本篇說明兩者怎麼執行查詢與在 `async` 程式裡使用、文字的長度在 SQLite 與 Rust 為什麼可能不同、怎麼確認 SQLite 的設定已經生效、SQL 的欄位寫錯時各在什麼時候發現、由程式組合的 SQL 怎麼檢查、兩者的 migration（資料庫結構的版本變更）工具在已套用的版本被修改、套用失敗與重建資料表時的行為、`rusqlite` 與 `rusqlite_migration` 要求不同版本而無法一起使用的錯誤，以及選擇的依據。

案例取自一次伺服器選型的試驗：一個單人使用的伺服器，讓同一個人的幾台裝置保持相同的資料，資料存在 SQLite。這支伺服器仍在試作，還沒有上線，本篇只用到試驗的結果與設計時的考量。ORM 與 Query Builder（用方法呼叫組出 SQL 的工具，例如 `diesel` 與 `sea-orm`）不在比較範圍，各類工具的分工在 [1.17 應用程式存取資料庫的工具分層：驅動、結果對映、從 SQL 產生程式碼、Query Builder 與 ORM](/backend/01-database/data-access-layers/)；那一篇寫到的 `sqlx` 是 Go 的同名套件。SQLite 的寫入鎖與等待時間在 [SQLite WAL Concurrency and Locking](/backend/01-database/vendors/sqlite/wal-concurrency-locking/)。

除了標明是片段的程式碼，範例都是完整的程式，可以整段貼進 `src/main.rs`；`rusqlite` 與 `sqlx` 的範例各用 `cargo new` 建立一個專案。輸出取自 rustc 1.101.0、rusqlite 0.43.0、rusqlite_migration 2.9.0 與 sqlx 0.9.1。

## rusqlite：同步的查詢與交易

`rusqlite` 的每個呼叫都等到 SQLite 完成才返回。先加入套件：

```bash
cargo add rusqlite@0.43 --features bundled
```

`bundled` 功能會編譯套件附帶的 SQLite 原始碼，放進執行檔裡。沒有這個功能時，程式使用作業系統安裝的 SQLite，適合要與系統共用同一個版本的情形；伺服器放進沒有安裝 SQLite 的精簡容器時，就要啟用它。

以下的程式建立資料表、在一個交易（見 [Transaction（交易）](/backend/knowledge-cards/transaction/) 卡）裡新增兩筆資料，再讀出來：

```rust
use rusqlite::{Connection, params};

fn add_all(db: &mut Connection, titles: &[&str]) -> rusqlite::Result<()> {
    let transaction = db.transaction()?;
    for title in titles {
        transaction.execute("INSERT INTO notes (title) VALUES (?1)", params![title])?;
    }
    transaction.commit()
}

fn titles(db: &Connection) -> rusqlite::Result<Vec<String>> {
    let mut statement = db.prepare("SELECT title FROM notes ORDER BY id")?;
    let rows = statement.query_map([], |row| row.get(0))?;
    rows.collect()
}

fn main() -> rusqlite::Result<()> {
    let mut db = Connection::open_in_memory()?;
    db.execute_batch(
        "CREATE TABLE notes (id INTEGER PRIMARY KEY, title TEXT NOT NULL CHECK (title <> '')) STRICT;",
    )?;
    add_all(&mut db, &["買牛奶", "寄信"])?;
    println!("{:?}", titles(&db)?);

    let result = add_all(&mut db, &["繳費", ""]);
    println!("{}", result.unwrap_err());
    println!("{:?}", titles(&db)?);
    Ok(())
}
```

```text
["買牛奶", "寄信"]
CHECK constraint failed: title <> ''
["買牛奶", "寄信"]
```

SQL 裡的 `STRICT` 讓 SQLite 拒絕型別不符的值，能轉換的值則先轉換再存入，例如文字 `"5"` 存成整數 5，細節在 [SQLite 的批次寫入：每筆一個 SAVEPOINT、STRICT 的型別轉換與記憶體狀態的更新時機](/programming/rust/advanced/sqlite-batch-writes/)。`CHECK` 是寫入時檢查的條件，這裡要求標題不是空的。`params!` 把值交給 `?1`，值不會被當成 SQL 的一部分。`query_map` 的閉包把一列轉成 Rust 的值，`collect` 把每一列的 `Result` 合成一個，寫法與 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/) 相同。第二次呼叫 `add_all` 時，空的標題違反 `CHECK`，`?` 提早離開，`transaction` 在釋放時撤銷整個交易，所以「繳費」也沒有留下；只撤銷不符合的那一筆的寫法，在同一篇的〈只撤銷一筆的 SAVEPOINT〉。

`transaction` 需要 `&mut Connection`，借用期間不能再用同一條連線開始另一個交易，編譯器會擋下。

用 `CHECK` 限制文字的長度時，SQLite 與 Rust 算出的長度可能不同。SQLite 的 `length()` 只算到第一個 NUL 字元（`'\0'`，值為 0 的字元）之前，而 Rust 的文字可以包含 NUL，`chars().count()` 會把它算進去。實測限制 `length(name) BETWEEN 1 AND 20` 的欄位：只有一個 NUL 的名稱，在 Rust 是 1 個字元，寫入時違反 `CHECK`；`a` 後面接 NUL 再接 100 個 `x`，`length()` 是 1，寫入成功，上限沒有作用。所以接受外部的文字時，先在 Rust 拒絕包含 NUL 的內容，`CHECK` 也加上 `instr(name, char(0)) = 0`。`instr` 回傳 NUL 第一次出現的位置，沒有時是 0；寫在 `CHECK` 裡，不經過這支程式的寫入才同樣會被拒絕。

SQLite 的整數有正負號，範圍與 `i64` 相同，所以 `row.get` 預設不能取得 `u64` 與 `usize`，寫成 `let count: usize = row.get(0)?` 會得到 ``the trait bound `usize: FromSql` is not satisfied``。筆數不會很大時讀成 `u32`，再用 `usize::try_from` 轉換；數值可能超過 `u32` 的上限（約 43 億）時，例如檔案的位元組數，讀成 `i64` 再用 `u64::try_from` 轉換；很多位置都需要時，開啟 `fallible_uint` 功能，讀到負數時得到 `IntegralValueOutOfRange`，寫入超過 `i64` 上限的值也會得到錯誤。錯誤訊息為什麼沒有提到這項功能，在 [Cargo.toml 的相依設定：選用功能、測試專用的相依與要求的 Rust 版本](/programming/rust/basic/01-basics/cargo-dependencies/) 的〈選用功能裡的 trait 實作〉。

### 確認 PRAGMA 設定已經生效

`PRAGMA` 是 SQLite 的設定指令，用 `pragma_update` 執行，第一個引數是資料庫的名稱，`None` 表示不指定。以 `journal_mode` 為例，它決定 SQLite 怎麼記錄還沒完成的寫入，設成 `wal`（Write-Ahead Log）時，讀取與一個寫入可以同時進行。

`pragma_update` 回傳 `Ok(())` 只表示指令執行完，不表示設定已經改變。實測以下的呼叫都回傳 `Ok(())`：對記憶體裡的資料庫設定 `journal_mode` 為 `wal`，讀回來仍然是 `memory`；把 `journal_mode` 拼成 `jurnal_mode`，SQLite 略過不認得的名稱。

有些設定沒有生效時程式照常執行，後果之後才出現：外鍵檢查沒有開啟，會存進參照不到的資料；WAL 模式沒有開啟，讀取會擋住寫入。這類設定在開啟連線之後要讀回來比對。`pragma_query_value` 讀出目前的設定，閉包的用法與 `query_map` 相同。以下是片段，放在回傳 `Result<_, Box<dyn std::error::Error>>` 的函式裡，`.into()` 把文字轉成那種錯誤：

```rust
db.pragma_update(None, "journal_mode", "wal")?;
let mode: String = db.pragma_query_value(None, "journal_mode", |row| row.get(0))?;
if mode != "wal" {
    return Err(format!("無法使用 WAL 模式，目前是 {mode}").into());
}
```

讀回來的內容不一定與寫入的文字相同：`foreign_keys` 設成 `true`，讀到的是整數 1，所以要用 `i64` 接收，再與 1 比較。`journal_mode` 的 `wal` 寫進資料庫檔案，之後的連線都會沿用；`foreign_keys` 與 `synchronous`（等待資料寫進磁碟的程度）只對執行它的那一條連線有效，所以每開一條連線都要設定並比對一次，各項設定的範圍在 [SQLite PRAGMA Tuning and Performance](/backend/01-database/vendors/sqlite/pragma-tuning-performance/)。測試使用記憶體裡的資料庫時不支援 WAL，這項比對只放在開啟檔案的函式裡。

## rusqlite 與 sqlx 在 async 程式裡的用法

`rusqlite` 的呼叫會占住執行緒，讓同一個執行緒上的其他 `async` 工作停住。所以在 `async` 程式裡，要用 `tokio` 的 `spawn_blocking` 把它移到另外一組執行緒執行，用法在 [在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消](/programming/rust/advanced/blocking-work-in-async/)。

`Connection` 可以移到另一個執行緒，但不能由好幾個執行緒同時參考，也就是沒有實作 `Sync`。把 `Arc<Connection>` 交給執行緒時，編譯錯誤的說明裡有這一行：

```text
= help: within `Connection`, the trait `Sync` is not implemented for `RefCell<rusqlite::inner_connection::InnerConnection>`
```

共用一條連線時，用 `Mutex` 讓執行緒輪流使用它，寫成 `Arc<Mutex<Connection>>`，理由在 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。整個交易在同一次 `spawn_blocking` 裡完成。SQLite 同一時間只允許一個寫入，寫入共用一條連線時，排隊的寫入在程式的 `Mutex` 等待；只要沒有其他連線使用這個資料庫，就不會得到資料庫忙碌的錯誤。每個排隊的寫入都占住一個 `spawn_blocking` 的執行緒，數量多時先用 `Semaphore` 取得名額並移進閉包，寫入做完才歸還；沒有移進閉包時，用戶端一斷線就會歸還，而寫入還在執行。

讀取很多而互相等待時，再另外開啟讀取用的連線。先執行 `db.pragma_update(None, "journal_mode", "wal")?` 把資料庫改成 WAL 模式，再照〈確認 PRAGMA 設定已經生效〉讀回來比對。在 SQLite 預設的模式下，讀取進行中會擋住寫入，`rusqlite` 等待 5 秒之後回傳 `database is locked`；WAL 模式讓讀取與一個寫入同時進行。

`sqlx` 的查詢用 `.await` 等待，不必自己寫 `spawn_blocking`。SQLite 的 C 函式庫本身仍是同步的，`sqlx` 替每條連線準備一個執行緒執行它。伺服器通常用連線池 `SqlitePool`，好幾條連線可能同時寫入。交易先讀取再寫入時，如果另一條連線先提交，寫入會立刻得到 `database is locked`，不會等待；這類交易改用 `begin_with("BEGIN IMMEDIATE")` 開始，或另外建立只有一條連線的寫入用連線池。成因在 [SQLite WAL Concurrency and Locking](/backend/01-database/vendors/sqlite/wal-concurrency-locking/) 的〈先讀後寫的交易〉。`rusqlite` 有好幾條連線時也一樣，寫法是 `transaction_with_behavior(TransactionBehavior::Immediate)`，範例在 [先規劃、再套用：把刪除的判斷寫成純函式](/programming/rust/advanced/plan-then-apply/)。

兩者的差別在取消時看得到。`sqlx` 的交易跨過好幾個 `.await`，用戶端斷線或逾時讓函式停在其中一個 `.await`，交易還沒提交就釋放，內容撤銷；`spawn_blocking` 裡的 `rusqlite` 交易不受影響，會做完並提交。兩種結果怎麼處理，在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/) 的〈用戶端斷線時的寫入〉。

## SQL 寫錯時發現的時機

編譯器把 SQL 當成一般的文字，`rusqlite` 的查詢寫錯欄位時，執行到那一行才得到錯誤。`sqlx` 的 `query!` 巨集在編譯時連到開發用的資料庫，請 SQLite 檢查這句 SQL，並取得每一欄的型別。用法如下：

```bash
cargo add sqlx@0.9 --no-default-features --features runtime-tokio,sqlite,macros
cargo add tokio@1 --features rt,macros
sqlite3 dev.db "CREATE TABLE notes (id INTEGER PRIMARY KEY NOT NULL, title TEXT NOT NULL) STRICT;"
export DATABASE_URL=sqlite:dev.db
```

`--no-default-features` 關閉預設功能，只啟用列出的：`runtime-tokio` 用 `tokio` 執行，`sqlite` 支援 SQLite，`macros` 提供 `query!`。`DATABASE_URL` 是編譯時檢查用的資料庫，它的資料表要與正式的相同；`dev.db` 是這個資料庫的檔名，放在專案的資料夾。`export` 只在目前的終端機有效，要讓編輯器也讀得到時，把 `DATABASE_URL=sqlite:dev.db` 寫進專案資料夾的 `.env` 檔案。以下的程式為了簡短，執行時也使用同一個檔案：

```rust
use sqlx::{Connection, SqliteConnection};

#[tokio::main(flavor = "current_thread")]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let mut db = SqliteConnection::connect("sqlite:dev.db").await?;
    let id = 1;
    let note = sqlx::query!("SELECT id, title FROM notes WHERE id = ?", id)
        .fetch_optional(&mut db)
        .await?;
    match note {
        Some(note) => println!("{}：{}", note.id, note.title),
        None => println!("沒有這一筆"),
    }
    Ok(())
}
```

`dev.db` 還沒有資料，所以輸出是 `沒有這一筆`。`query!` 巨集依查詢的結果產生 `note` 的型別，欄位就是 `id` 與 `title`。把 `title` 寫成 `titel` 時，編譯失敗：

```text
error: error returned from database: (code: 1) no such column: titel
```

把整數的 `id` 指定給 `String` 時，得到一般的型別錯誤 `E0308`，訊息是 ``expected `String`, found `i64` ``。`rusqlite` 的 `row.get` 遇到同樣的錯誤時，在執行時回傳 `InvalidColumnType`。

檢查只在重新編譯時執行，而 `cargo` 依原始碼檔案的修改時間決定要不要重新編譯，說明在 [共用 target 資料夾時的舊執行檔：Cargo 依修改時間判斷、Docker 的快取與避免的寫法](/programming/rust/advanced/stale-binary-shared-target/)。實測只把 `dev.db` 的 `title` 改名、沒有改程式時，`cargo build` 直接成功，沒有發現查詢已經不符；執行 `cargo clean -p <套件名稱>` 清除這個專案的編譯結果之後再建置，才得到錯誤。`<套件名稱>` 是 `Cargo.toml` 裡的 `name`。

這項檢查的代價在建置：沒有設定 `DATABASE_URL`、也沒有查詢的快取時，使用 `query!` 的程式不能編譯。快取由 `cargo sqlx prepare` 產生，這個指令來自另外安裝的 `sqlx-cli`；快取要跟程式一起提交，建置的主機與容器才不需要資料庫。依 `sqlx` 的原始碼，只用快取建置時不會連到資料庫，所以資料表改了而快取沒有更新時，建置仍然會成功。`cargo sqlx prepare --check` 用來檢查快取是否過期，要對套用過 migration 的資料庫執行；本篇沒有實跑這兩個指令。

`rusqlite` 沒有編譯時的檢查，可以用測試補上大部分。`prepare` 會請 SQLite 解析 SQL 而不執行，所以把固定的 SQL 集中成常數，測試建立資料表之後逐句 `prepare`：

```rust
use rusqlite::{Connection, OptionalExtension};

const SCHEMA: &str = "CREATE TABLE notes (id INTEGER PRIMARY KEY, title TEXT NOT NULL) STRICT;";
const FIND: &str = "SELECT title FROM notes WHERE id = ?1";
const RENAME: &str = "UPDATE notes SET titel = ?2 WHERE id = ?1";

fn main() -> rusqlite::Result<()> {
    let db = Connection::open_in_memory()?;
    db.execute_batch(SCHEMA)?;
    let title: Option<String> = db.query_row(FIND, [1], |row| row.get(0)).optional()?;
    println!("{title:?}");
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn every_statement_matches_the_schema() {
        let db = Connection::open_in_memory().unwrap();
        db.execute_batch(SCHEMA).unwrap();
        for sql in [FIND, RENAME] {
            if let Err(error) = db.prepare(sql) {
                panic!("{error}：{sql}");
            }
        }
    }
}
```

`RENAME` 故意寫錯欄位，`main` 沒有用到它，所以編譯器會警告這個常數沒有使用，但不會指出欄位寫錯。`cargo test` 的結果是：

```text
no such column: titel：UPDATE notes SET titel = ?2 WHERE id = ?1
```

`optional` 把「沒有符合的資料」轉成 `None`，其他錯誤仍然是 `Err`。

這個測試檢查得到欄位、資料表與語法，檢查不到 `row.get` 的型別與參數的數量，也不會發現忘記加進清單的 SQL。型別由實際執行查詢的測試檢查。

## 由程式組合的 SQL

欄位在執行時才決定的 SQL，兩個套件都無法在編譯時檢查。例如只更新使用者改過的欄位時，`UPDATE` 的內容依每次的修改而不同。`query!` 只接受寫在程式裡的固定文字，這類 SQL 要改用 `sqlx::query`。`sqlx` 0.9 的 `query` 直接接受的也只有固定的文字，組合出來的 `String` 要包進 `AssertSqlSafe`，由寫程式的人保證其中沒有未檢查的輸入。以下是片段，`changes` 是欄位名稱與新值的清單：

```rust
let columns: Vec<String> = changes.iter().map(|(name, _)| format!("{name} = ?")).collect();
let sql = format!("UPDATE notes SET {} WHERE id = ?", columns.join(", "));
let mut query = sqlx::query(sqlx::AssertSqlSafe(sql));
for (_, value) in &changes {
    query = query.bind(value);
}
query.bind(id).execute(&mut db).await?;
```

`sqlx` 另外提供 `QueryBuilder`，逐段加入文字與參數，它接受任何 `String`，不需要 `AssertSqlSafe`。審查程式的人搜尋這兩個名字，就能找到由程式組合的 SQL。`rusqlite` 沒有這種標記，任何文字都能執行。`AssertSqlSafe`、`QueryBuilder` 與 `rusqlite` 都不會檢查內容，所以要遵守同一項限制：欄位與資料表的名稱只從程式裡的清單選出，值一律用參數傳入。

## migration 工具的行為差異

資料庫結構的版本變更（[Schema Migration](/backend/knowledge-cards/schema-migration/)）由工具依序執行還沒套用的 SQL，並記錄套用到哪裡。`sqlx` 內建這項功能，要啟用 `migrate`：SQL 放在專案的 `migrations/` 資料夾，檔名以版本編號開頭，例如 `0001_init.sql`，由程式呼叫 `sqlx::migrate!().run(&mut db).await?` 套用。`rusqlite` 搭配另一個套件 `rusqlite_migration`：SQL 用 `Migrations::new` 列在程式裡，由 `to_latest` 套用。

已經套用的 SQL 之後又被修改時，兩者的結果不同，因為記錄的內容不同：

- **`rusqlite_migration`** 只在 `user_version` 記錄套用到第幾個，它是 SQLite 在資料庫檔案裡留給程式使用的一個整數。修改已經套用的 SQL 之後再執行，結果是 `Ok(())`，修改的內容沒有套用，也沒有任何提示。
- **`sqlx`** 在資料表裡記錄每一個 migration 的檢查碼（checksum，由內容算出的固定長度的值），發現內容不同時回傳錯誤：`migration 1 was previously applied but has been modified`。

`rusqlite_migration` 沒有提示時，新建立的資料庫與既有的資料庫結構會不同，而程式不會發現。使用它時要另外寫測試：把每個已經發布的 migration 的檢查碼寫成常數，測試重新計算並比對。檢查碼可以用 `sha2` 這類套件計算；不想增加依賴時，把已經發布的 SQL 另存一份，測試直接比對文字。

一次套用好幾個 migration 而其中一個失敗時，撤銷的範圍也不同。`rusqlite_migration` 把這次要套用的全部放在同一個交易，任何一個失敗就全部撤銷，資料庫停在執行之前的版本。`sqlx` 替每個 migration 各開一個交易，只撤銷失敗的那一個，之前成功的留在資料庫裡，修正之後從失敗的那一個繼續。

`rusqlite_migration` 要改成各自一個交易時，用 `to_version` 從目前的版本逐一往上套用。以下是片段，`count` 是 migration 的數量，在建立 `Migrations` 之前從清單的長度取得；`.into()` 把 `current_version` 回傳的版本轉成已套用的數量：

```rust
let applied: usize = (&migrations.current_version(&db)?).into();
for version in applied + 1..=count {
    migrations.to_version(&mut db, version)?;
}
migrations.to_latest(&mut db)?;
```

實測三個 migration 的最後一個有語法錯誤時，前兩個留在資料庫裡，再執行一次仍然停在同一個位置。迴圈要從目前的版本開始，因為 `to_version` 收到比目前小的版本時，會改為執行還原用的 SQL（用 `down` 另外提供）退回那一版；像本篇只用 `M::up` 時沒有還原用的 SQL，得到的是 `DownNotDefined` 錯誤。

兩個程序同時啟動時也會往回退：一個讀到舊的版本之後，另一個先套用完，前一個的 `to_version` 收到的版本就比目前小。提供了 `down` 時不會得到錯誤，還原用的 SQL 如果刪除資料表，裡面的資料就遺失了。所以只讓一個程序套用 migration，做法的比較在 [1.20 Schema 變更由誰寫出、何時套用：應用程式啟動時依 model 改 schema、從 model 差異產生 migration 檔、宣告目標 schema 與手寫版本化 migration](/backend/01-database/schema-change-management/) 的〈套用的時機：應用程式啟動時與獨立的部署步驟〉。

迴圈跑完之後，結尾的 `to_latest` 已經沒有要套用的 migration，用途是檢查：資料庫的版本比程式認得的還新，例如執行了舊版的程式時，它會回傳錯誤；只寫迴圈時，迴圈一次都不執行，程式就不會發現版本不符。

整批放在同一個交易適合資料庫不大、希望升級失敗時完全回到原狀的程式。各自一個交易時，每次占用寫入鎖的時間較短，代價是失敗後停在中間的版本。

停在中間的版本時，不能靠換回舊版的程式恢復服務：只要有一個新的 migration 已經套用，舊版啟動時呼叫 `to_latest` 就會因為資料庫的版本較新而得到錯誤，即使它的 SQL 在新的結構上仍能執行。所以要修正失敗的 migration 再執行一次，或還原升級之前的備份。升級期間仍在執行的舊程式不會再檢查版本，所以每一個中間的結構都要讓舊程式的 SQL 能繼續執行。

### 重建被參照的資料表

SQLite 的 `ALTER TABLE` 能做的修改依版本而不同。3.53.0 起可以新增與移除 `CHECK` 與 `NOT NULL`，但修改欄位的型別，或替既有的欄位加上外鍵，仍然要重建：建立新的資料表、複製資料、刪除舊的、改名，再重新建立舊資料表的索引與觸發器，因為它們會跟著舊資料表一起刪除。只要加上不允許重複值的約束時，用 `CREATE UNIQUE INDEX` 就能做到，不必重建。`rusqlite` 0.43 的 `bundled` 附帶 3.54.1；使用作業系統的 SQLite 時，版本可能較舊。重建的完整步驟在 [SQLite Schema Migration and Versioning](/backend/01-database/vendors/sqlite/schema-migration-versioning/) 的〈Table rebuild migration〉。

要重建的資料表可能被另一張資料表的 [Foreign Key（外鍵）](/backend/01-database/sql/knowledge-cards/foreign-key/) 參照。外鍵檢查開啟時，刪除舊資料表等於刪除裡面的每一列，結果依外鍵的設定而定：

- **外鍵沒有設定刪除時的動作**：刪除失敗，錯誤是 `FOREIGN KEY constraint failed`。
- **外鍵設定了 `ON DELETE CASCADE`**：刪除成功，參照它的資料也一起刪除，沒有任何訊息。設定 `ON DELETE SET NULL` 時，參照的欄位變成 `NULL`。

所以重建之前一定要關閉外鍵檢查，完成之後比對參照它的資料有沒有減少。SQLite 本身預設不檢查外鍵，而 `sqlx` 與啟用 `bundled` 的 `rusqlite` 改成預設開啟；`rusqlite` 使用作業系統的 SQLite 時，依那個 SQLite 的設定。把 `PRAGMA foreign_keys = OFF` 寫進一般的 migration 沒有作用：這項設定在交易進行中會被忽略，而兩個工具預設都在交易裡執行 migration。關閉檢查的位置因此不同：

- **`rusqlite_migration`**：在開始套用之前，用連線關閉外鍵檢查，不論成功或失敗，結束之後都再開啟。用 `to_version` 逐一套用時，要在迴圈之前關閉，因為重建在迴圈裡執行；等到結尾的 `to_latest` 之前才關閉，參照它的資料可能已經刪除。這段期間執行的 migration 都沒有檢查，所以替重建的那一個加上 `foreign_key_check()`，它在提交之前檢查全部的外鍵。
- **`sqlx`**：SQL 檔案的第一行寫 `-- no-transaction`，工具就不替它建立交易。檔案裡自己依序寫出關閉檢查、`BEGIN`、重建的步驟、`COMMIT` 與開啟檢查。這種檔案中途失敗時，工具不會撤銷，連線停在未完成的交易，外鍵檢查也還關著，要關閉這條連線，重新連線再處理。`sqlx` 也不會在提交前檢查外鍵，套用之後要由程式執行 `PRAGMA foreign_key_check` 並讀取結果，有輸出就表示有資料參照到不存在的列。

`rusqlite_migration` 的寫法如下，先用 `cargo add rusqlite_migration@2.9` 加入套件。`REBUILD` 把 `created_at` 從文字改成整數的時間：

```rust
use rusqlite::Connection;
use rusqlite_migration::{M, Migrations};

const CREATE: &str = "
CREATE TABLE notes (id INTEGER PRIMARY KEY, created_at TEXT NOT NULL) STRICT;
CREATE TABLE tags (note_id INTEGER NOT NULL REFERENCES notes(id), name TEXT NOT NULL) STRICT;
INSERT INTO notes VALUES (1, '2026-12-26 08:00:00');
INSERT INTO tags VALUES (1, '家事');
";
const REBUILD: &str = "
CREATE TABLE notes_new (id INTEGER PRIMARY KEY, created_at INTEGER NOT NULL) STRICT;
INSERT INTO notes_new SELECT id, unixepoch(created_at) FROM notes;
DROP TABLE notes;
ALTER TABLE notes_new RENAME TO notes;
";

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let migrations = Migrations::new(vec![
        M::up(CREATE),
        M::up(REBUILD).foreign_key_check(),
    ]);
    let mut db = Connection::open_in_memory()?;

    db.pragma_update(None, "foreign_keys", false)?;
    let result = migrations.to_latest(&mut db);
    db.pragma_update(None, "foreign_keys", true)?;
    result?;

    let created_at: i64 = db.query_row("SELECT created_at FROM notes", [], |row| row.get(0))?;
    let tags: i64 = db.query_row("SELECT count(*) FROM tags", [], |row| row.get(0))?;
    println!("建立時間 {created_at}，標籤 {tags} 筆");
    Ok(())
}
```

輸出是 `建立時間 1798272000，標籤 1 筆`。`to_latest` 的結果先保存在 `result`，重新開啟檢查之後才用 `?` 處理；直接寫 `migrations.to_latest(&mut db)?` 時，失敗會提早離開，如果呼叫的一方繼續使用這條連線，外鍵檢查就一直是關閉的。用 `to_version` 逐一套用時，把迴圈與結尾的 `to_latest` 放進一個回傳 `Result` 的函式，再用同樣的方式保存它的結果。

連線已經在交易裡時，關閉外鍵檢查的指令會被忽略，也不回傳錯誤。所以重建正式的資料之前，照〈確認 PRAGMA 設定已經生效〉讀回來，確認是 0。

## libsqlite3-sys 的版本衝突：專案與 rusqlite_migration 要求不同版本的 rusqlite

`rusqlite` 有新版本時，不一定能立刻升級。試驗時把 `rusqlite` 設為當時最新的 0.44，加上 `rusqlite_migration` 2.9，`cargo` 無法選出版本。訊息較長，關鍵的部分是：

```text
error: failed to select a version for `libsqlite3-sys`.
    ... required by package `rusqlite v0.43.0`
    ... which satisfies dependency `rusqlite = "^0.43.0"` of package `rusqlite_migration v2.9.0`

package `libsqlite3-sys` links to the native library `sqlite3`, but it conflicts with a previous package which links to `sqlite3` as well:
package `libsqlite3-sys v0.41.0`
    ... which satisfies dependency `libsqlite3-sys = "^0.41.0"` of package `rusqlite v0.44.0`
```

`rusqlite_migration` 依賴 `rusqlite` 0.43，專案直接使用 0.44。一般的 Rust 套件可以讓兩個版本同時存在，連結 C 函式庫的套件不行：`libsqlite3-sys` 在設定裡宣告它連結 `sqlite3`，同一支程式只能有一個套件宣告同一個名稱，否則 C 的同名函式會重複。

讀這種訊息時，找出兩個 `rusqlite` 版本各由誰要求，這裡一個是 `rusqlite_migration`，另一個是專案自己。能改的是專案的版本，把 `rusqlite` 固定在 0.43，等 `rusqlite_migration` 支援新版本再一起升級。`sqlx` 也透過 `libsqlite3-sys` 連結 SQLite，所以同時使用 `rusqlite` 與 `sqlx` 時也受這項限制：sqlx 0.9.1 能與 `rusqlite` 0.43 一起使用，不能與 0.44 一起使用。

## rusqlite 與 sqlx 的選擇依據

先看程式的其他部分是同步還是 `async`，再看 SQL 有多少是固定的：

- **命令列工具、桌面程式這類同步的程式**：用 `rusqlite`，不必為了資料庫加入執行環境。固定的 SQL 用 `prepare` 測試檢查。
- **`async` 的程式，查詢大多固定**：用 `sqlx`。`query!` 在編譯時檢查查詢，修改資料表並重新編譯之後，編譯錯誤會列出要改的位置，資料表越常調整，這項檢查越有用。代價是維護開發用的資料庫與查詢快取；不想維護時，`query!` 無法編譯，改用 `sqlx::query` 就失去這項檢查。交易開始之後一定要做完時，用 `tokio::spawn` 執行整個交易，並讓關閉流程等待。
- **`async` 的程式，SQL 大多由程式組合**：`query!` 用不上，`sqlx` 在 SQL 檢查上的優勢就不存在。兩者都可以用，依其他差別選擇：希望用戶端斷線時交易撤銷，或希望工具發現已套用的 migration 被修改，選 `sqlx`；希望交易開始之後就做完，或希望套件較少，選 `rusqlite`。
- **確定會換成 PostgreSQL 或 MySQL**：用 `sqlx`，它的介面可以沿用，SQL 與 migration 仍要依新的資料庫改寫。只是可能會換、還沒有計畫時，這一項不足以決定選擇。

依賴的套件數也不同。以本篇使用的功能計算，`rusqlite` 加 `rusqlite_migration` 是 11 個套件，`sqlx` 是 104 個，其中包含 `tokio`。套件多時，首次編譯較久，要追蹤的安全公告也較多；程式本來就使用 `tokio` 時，有些套件已經在依賴裡，實際增加的數量較少。用 `cargo tree -e normal` 可以列出自己專案的套件。

開場提到的伺服器在試作時選用 `rusqlite`。那支伺服器是 `async` 的程式，但依設計，收到的變更要套用到很多張資料表，預計由程式依資料表與欄位的清單組合 SQL，`query!` 能檢查的查詢不多，套件數又比較少。選 `rusqlite` 就沒有編譯時的檢查，要靠逐句 `prepare` 的測試與 migration 檢查碼的比對來補。試驗的程式還沒有實作組合 SQL 的部分，這個選擇是否合適，要等試作完成才能確認。
