---
title: "先規劃、再套用：把刪除的判斷寫成純函式"
date: 2026-12-27
description: "說明刪除一組有參照關係的資料時，怎麼先算出要刪除與要保留的清單再動資料庫；涵蓋用閉包傳入查詢與泛型的錯誤型別、規劃與套用為什麼要在同一個交易、不用資料庫的測試、套用時仍會失敗的情形，以及與 ON DELETE CASCADE 和單一 SQL 的選擇依據"
weight: 21
tags: ["rust", "sqlite", "rusqlite", "closure", "generics", "testing"]
---

刪除一組資料時，有些不能刪除，因為其他資料還在使用它們。本篇說明怎麼先用一個純函式算出要刪除與要保留的清單，再照清單刪除。純函式（pure function）的結果只依賴參數，執行時也不改變外部的狀態。內容包括資料之間有參照時直接刪除的結果、怎麼用閉包把查詢傳給規劃的函式、為什麼錯誤型別用泛型、規劃與套用為什麼要在同一個交易、不用資料庫的測試，以及套用時仍會失敗的情形。最後整理它與 `ON DELETE CASCADE`、單一 SQL 的選擇依據。

閉包與 `Fn` 的意思在 [閉包：捕捉變數、Fn 的三種條件與存進欄位](/programming/rust/basic/07-traits-and-closures/closures/)。每天執行一次刪除的排程與關閉，在 [async 伺服器的定期工作：停止通知、與關閉流程的銜接和不必等待的測試](/programming/rust/advanced/async-periodic-job/)。

案例取自一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，每天從資料庫刪除過期的資料；它仍在試作，還沒有上線。範例與資料表都是另外寫的。範例的資料夾先標記刪除的時間（見 [Soft Delete（軟刪除）](/backend/knowledge-cards/soft-delete/) 卡），過了保留的期限才從資料庫刪除。資料還要送到其他裝置時，裝置靠這個標記得知刪除，期限要比裝置最長的離線時間長，更久沒有連線的裝置怎麼處理，在 [SQLite Local-first Sync Boundary](/backend/01-database/vendors/sqlite/local-first-sync-boundary/) 的〈tombstone 的保留期限與全量重新同步〉。輸出取自 rustc 1.101.0、rusqlite 0.43.0（內附的 SQLite 是 3.54.1）與 macOS 15.3。

## 有上下層參照的資料直接刪除的結果

範例的資料夾有上一層，`parent` 是上一層資料夾的編號，`deleted_at` 是標記刪除的時間。時間用小的整數代表，早於 50 的算過期：

| 編號 | 上一層 | 標記刪除的時間 |
| ---- | ------ | -------------- |
| 1    | 沒有   | 10             |
| 2    | 1      | 10             |
| 3    | 2      | 10             |
| 4    | 沒有   | 10             |
| 5    | 4      | 10             |
| 6    | 5      | 90             |

1、2、3 都過期，可以全部刪除。4 與 5 也過期，但是 6 還沒有過期，它的上一層是 5，5 的上一層是 4，所以 4 與 5 都要保留。

`parent` 是外鍵（見 [Foreign Key（外鍵）](/backend/01-database/sql/knowledge-cards/foreign-key/) 卡）。外鍵的檢查開啟時，一筆資料還有其他資料參照，SQLite 就不接受刪除它。SQLite 本身預設不檢查，範例用的 `bundled` 功能讓它預設開啟；使用作業系統的 SQLite 時要自己開啟並讀回來確認，寫法在 [Rust 存取 SQLite 的套件：rusqlite 與 sqlx 的 SQL 檢查、migration 與選擇依據](/programming/rust/advanced/rusqlite-or-sqlx/) 的〈確認 PRAGMA 設定已經生效〉。

檢查開啟時，以下幾種直接刪除的寫法，結果都不符合需要：

- **用一個 `DELETE` 刪除全部過期的資料**：得到 `FOREIGN KEY constraint failed`，一筆都沒有刪除。6 還參照著 5，所以 5 不能刪除（以下稱 6 擋住 5），整個語句因此全部撤銷，1、2、3 也留著。
- **依編號逐筆刪除，失敗就略過**：只刪除了 3。1 與 2 在輪到它們的時候還有下一層，刪除 3 之後也沒有再試一次。
- **外鍵加上 `ON DELETE CASCADE`**：六筆全部刪除，包括還沒有過期的 6。

正確的結果取決於整組資料的關係，單看一筆判斷不出來，所以先讀取需要的資料、算出完整的清單，再開始刪除。

## 規劃：不修改資料的函式

`plan` 接受過期的編號，以及一個查詢「誰參照它」的閉包，回傳要刪除與要保留的清單。先加入套件，再把這一段與〈套用：在同一個交易裡讀取與刪除〉的程式依序貼進 `src/main.rs`：

```bash
cargo add rusqlite@0.43 --features bundled
```

```rust
use rusqlite::{Connection, Transaction, TransactionBehavior};

type Id = i64;

/// 保留的一筆，與擋住它的那一筆。
#[derive(Debug, PartialEq)]
struct Kept {
    id: Id,
    blocked_by: Id,
}

/// `delete` 可以照順序刪除：下一層排在上一層前面。
#[derive(Debug, PartialEq)]
struct Plan {
    delete: Vec<Id>,
    kept: Vec<Kept>,
}

/// 參照它的資料全部都會刪除時，這一筆才能刪除。
fn plan<E>(expired: &[Id], referrers: impl Fn(Id) -> Result<Vec<Id>, E>) -> Result<Plan, E> {
    let mut waiting = vec![];
    for &id in expired {
        waiting.push((id, referrers(id)?));
    }
    let mut delete = vec![];
    loop {
        let before = delete.len();
        waiting.retain(|(id, by)| {
            let is_free = by.iter().all(|other| delete.contains(other));
            if is_free {
                delete.push(*id);
            }
            !is_free
        });
        if delete.len() == before {
            break;
        }
    }
    let mut kept = vec![];
    for (id, by) in waiting {
        if let Some(&blocked_by) = by.iter().find(|other| !delete.contains(other)) {
            kept.push(Kept { id, blocked_by });
        }
    }
    Ok(Plan { delete, kept })
}
```

迴圈每一輪找出可以刪除的資料：參照它的都已經在 `delete` 裡，或沒有任何資料參照它。某一輪沒有增加時，`waiting` 剩下的就是要保留的，並記下擋住它的那一筆。先加入 `delete` 的先刪除，所以清單的順序同時符合外鍵的規定。兩筆資料互相參照，或一筆參照自己時，都不會加入，結果是保留；範例的資料沒有這種關係，資料允許這種關係時要另外處理。

查詢由 `referrers` 傳入，`plan` 的程式碼裡沒有 SQLite。閉包也是參數：查詢得到的內容相同，`plan` 的結果就相同，所以它是純函式。測試傳入固定的清單時，每次都得到同一個結果；`purge` 傳入讀取資料庫的閉包時，資料庫的內容改變，結果才會跟著改變。

參數要求 `Fn` 而不是能接受更多閉包的 `FnMut`，因為規劃時的查詢不該修改閉包捕捉的變數；閉包執行 `DELETE` 時仍然符合 `Fn`，所以「查詢不修改資料」要靠呼叫的一方遵守。

錯誤型別 `E` 也由呼叫的一方決定，`plan` 只用 `?` 把它傳回去，不需要寫出 `rusqlite::Error`，也不必替它定義一種新的錯誤。所有查詢都在第一個迴圈完成，查詢失敗時直接回傳錯誤，不會得到只算了一半的清單。

`delete.contains` 會從頭找到尾，資料有好幾千筆時，把已經加入的編號另外放進 `HashSet`。規劃在取得資料庫的寫入鎖之後執行，所以規劃的時間也是其他寫入等待的時間：實測 5000 筆上下相連的資料，以 `--release` 建置，查詢用記憶體裡的資料代替，`Vec` 需要約 1.5 秒，`HashSet` 是 0.06 秒。

## 套用：在同一個交易裡讀取與刪除

`purge` 查出過期的資料，呼叫 `plan`，再照清單刪除：

```rust
fn ids(transaction: &Transaction, sql: &str, value: i64) -> rusqlite::Result<Vec<Id>> {
    let mut statement = transaction.prepare_cached(sql)?;
    let rows = statement.query_map([value], |row| row.get(0))?;
    rows.collect()
}

/// 實體刪除在 `before` 之前標記刪除的資料夾。
fn purge(conn: &mut Connection, before: i64) -> rusqlite::Result<Plan> {
    let transaction = conn.transaction_with_behavior(TransactionBehavior::Immediate)?;
    let expired = ids(&transaction, "SELECT id FROM folders WHERE deleted_at < ?1", before)?;
    let plan = plan(&expired, |id| {
        ids(&transaction, "SELECT id FROM folders WHERE parent = ?1", id)
    })?;
    for id in &plan.delete {
        transaction.execute("DELETE FROM folders WHERE id = ?1", [id])?;
    }
    transaction.commit()?;
    Ok(plan)
}

fn main() -> rusqlite::Result<()> {
    let mut conn = Connection::open_in_memory()?;
    conn.execute_batch(
        "CREATE TABLE folders (
             id INTEGER PRIMARY KEY,
             parent INTEGER REFERENCES folders (id),
             deleted_at INTEGER
         ) STRICT;
         INSERT INTO folders VALUES
             (1, NULL, 10), (2, 1, 10), (3, 2, 10),
             (4, NULL, 10), (5, 4, 10), (6, 5, 90);",
    )?;
    let plan = purge(&mut conn, 50)?;
    println!("刪除 {:?}", plan.delete);
    for Kept { id, blocked_by } in &plan.kept {
        println!("保留 {id}，因為 {blocked_by} 還在使用它");
    }
    let left: i64 = conn.query_row("SELECT count(*) FROM folders", [], |row| row.get(0))?;
    println!("剩下 {left} 筆");
    Ok(())
}
```

```text
刪除 [3, 2, 1]
保留 4，因為 5 還在使用它
保留 5，因為 6 還在使用它
剩下 3 筆
```

清單只在讀取的那一刻正確。規劃之後、刪除之前，另一個連線可能在資料夾 1 底下新增一個資料夾，所以讀取與刪除要放在同一個交易（見 [Transaction（交易）](/backend/knowledge-cards/transaction/) 卡），從讀取到提交之間也不能有別的寫入。`TransactionBehavior::Immediate` 讓交易一開始就取得寫入鎖。

`conn.transaction()` 預設等到第一次寫入才取得鎖。在 WAL 模式（預寫日誌，見 [Write-Ahead Log](/backend/knowledge-cards/write-ahead-log/) 卡）實測，另一個連線在讀取之後寫入成功，輪到這個交易刪除時得到 `SQLITE_BUSY_SNAPSHOT`，錯誤文字是 `database is locked`：SQLite 不讓它根據舊的資料寫入，等待也不會改變結果，整個交易要重做。`Immediate` 讓等待發生在交易開始的時候；另一個連線在這段期間寫入則要等待，`rusqlite` 預設最多等 5 秒，仍取不到鎖才回傳 `database is locked`。

外鍵的欄位要有索引（見 [Index（索引）](/backend/01-database/sql/knowledge-cards/indexing/) 卡），這裡是 `parent`。`plan` 對每一筆過期的資料都查詢一次「誰參照它」，沒有索引時每次都會讀完整個資料表；SQLite 刪除每一筆時檢查外鍵，用的也是同一個索引。範例只有六筆，沒有建立；語法是 `CREATE INDEX folders_parent ON folders (parent);`。

## 不用資料庫的測試

`plan` 的測試把關係寫成清單，不必建立資料表。以下接在 `src/main.rs` 的最後：

```rust
#[cfg(test)]
mod tests {
    use std::convert::Infallible;

    use super::*;

    /// `links` 的每一項是（下一層，上一層）。
    fn from(links: &[(Id, Id)]) -> impl Fn(Id) -> Result<Vec<Id>, Infallible> {
        move |id| Ok(links.iter().filter(|(_, to)| *to == id).map(|(by, _)| *by).collect())
    }

    #[test]
    fn deletes_children_first() {
        let Ok(plan) = plan(&[1, 2, 3], from(&[(2, 1), (3, 2)]));
        assert_eq!(plan, Plan { delete: vec![3, 2, 1], kept: vec![] });
    }

    #[test]
    fn one_kept_row_keeps_everything_above_it() {
        let Ok(plan) = plan(&[4, 5], from(&[(5, 4), (6, 5)]));
        let kept = vec![Kept { id: 4, blocked_by: 5 }, Kept { id: 5, blocked_by: 6 }];
        assert_eq!(plan, Plan { delete: vec![], kept });
    }

    #[test]
    fn failed_query_leaves_no_plan() {
        let result = plan(&[1, 2], |id| if id == 2 { Err("讀取失敗") } else { Ok(vec![]) });
        assert_eq!(result, Err("讀取失敗"));
    }
}
```

泛型的 `E` 在這裡有兩種用法。前兩個測試的查詢不會失敗，錯誤型別用 `Infallible`，它沒有任何值，所以 `let Ok(plan) = …` 不必處理 `Err`，編譯器依型別判定那種情形不存在。第三個測試用字串當作錯誤，就能測試查詢失敗的情形；`E` 固定是 `rusqlite::Error` 時，要自己造出一個資料庫的錯誤。

這些測試檢查的是規則，不檢查 SQL。`WHERE parent = ?1` 寫錯欄位，或漏掉另一個也參照資料夾的資料表時，三個測試仍然通過，所以 `purge` 要另外用真的資料庫測試，資料至少包含一筆可以刪除的與一筆要保留的。

## 套用時仍會失敗的情形

`plan` 的判斷只依據 `referrers` 回傳的關係。之後新增一個也參照資料夾的資料表，而 `referrers` 沒有跟著改時，`plan` 會把還在使用的資料夾列入刪除，結果依新的外鍵怎麼宣告而不同：

- **沒有設定刪除時的動作**：`DELETE` 得到 `FOREIGN KEY constraint failed`。`purge` 用 `?` 回傳錯誤，整個交易撤銷，資料沒有損壞，但是每天的清理都會在同一筆失敗，過期的資料一直留著。外鍵宣告成 `DEFERRABLE INITIALLY DEFERRED` 時，錯誤到 `commit` 才出現，看不出是哪一筆。
- **設定了 `ON DELETE CASCADE` 或 `ON DELETE SET NULL`**：刪除成功，還在使用的資料一起刪除，或失去它的參照，而且沒有任何錯誤。

以上是外鍵的檢查開啟時的結果。沒有開啟時，兩種宣告都不起作用，刪除成功，沒有任何錯誤，留下參照不存在的資料。所以外鍵只有在開啟檢查、又沒有設定刪除時的動作時，才會發現 `referrers` 漏掉的關係。由 `referrers` 判斷的關係，外鍵就不要設定刪除時的動作。

得到錯誤時，處理方式依失敗的成因而不同：

- **程式漏寫了一種關係**：整批失敗並記錄錯誤，修正 `referrers`。參照來自另一個資料表時，編號要連同資料表一起表示，例如把 `Id` 換成 `enum Id { Folder(i64), File(i64) }`，並加上 `#[derive(Debug, Clone, Copy, PartialEq)]`。查詢的結果要包成對應的情形，刪除時用 `match` 選擇資料表，`plan` 不必修改。兩個資料表的編號各自從 1 開始，`Id` 只是 `i64` 時，`plan` 會把檔案 2 當成已經列入刪除的資料夾 2，清單仍然是錯的。
- **本來就要執行之後才知道結果**，例如規則寫在資料庫的觸發器（trigger）裡：只撤銷這一筆，記錄之後繼續下一筆。這一筆留下來之後，它的上一層也不能刪除，而刪除上一層得到的外鍵錯誤，與程式漏寫關係時的錯誤相同。要分得出來，就記下留下來的編號，刪除每一筆之前先檢查參照它的資料裡有沒有這些編號，有的話直接列為保留。一筆資料的刪除要執行好幾個語句時，替每一筆建立 SAVEPOINT，寫法在 [SQLite 的批次寫入：每筆一個 SAVEPOINT、STRICT 的型別轉換與記憶體狀態的更新時機](/programming/rust/advanced/sqlite-batch-writes/)。

只撤銷一筆的做法，前提是觸發器用 `RAISE(ABORT, …)` 拒絕。用 `RAISE(ROLLBACK, …)` 時整個交易已經撤銷，之後的刪除會各自直接存進資料庫，所以繼續之前要用 `is_autocommit()` 確認交易還在，回傳 `true` 就是已經撤銷。用 `RAISE(IGNORE)` 時沒有錯誤，資料也沒有刪除，要檢查 `execute` 回傳的筆數是不是 1。

試作的伺服器依這兩類分工：規劃時就看得出的參照，在修改資料庫之前已經列為保留，不需要撤銷；要套用之後才知道結果的情形，才用 SAVEPOINT 撤銷。

## 規劃再套用、ON DELETE CASCADE 與單一 SQL 的選擇依據

選擇的依據是參照它的資料（下一層）能不能一起刪除、需不需要知道保留的原因，以及規則有多複雜：

- **下一層的資料沒有上一層就沒有意義，例如訂單的明細**：用 `ON DELETE CASCADE`。刪除訂單時明細一定要一起刪除，不需要判斷。下一層有自己的保留期限時不適合，會刪除還沒有過期的資料。
- **只需要刪除，不需要知道哪些保留與原因，規則也只有一種**：用一個 SQL，不必逐筆查詢，SQL 在〈只用一個 SQL 的寫法〉。
- **要回報保留的原因、關係分布在好幾個資料表，或規則常常改變**：先規劃、再套用。規則寫成一般的函式，可以逐條測試；清單也能只印出來而不套用，先確認會刪除什麼。關係分布在好幾個資料表時，編號要分得出資料表。
- **資料多到清單放不進記憶體**：不適合一次規劃全部。改成分批，每一批自己規劃與套用，順序與重掃的條件在〈分批規劃的順序與重掃〉。

### 只用一個 SQL 的寫法

只用一個 SQL 時，以遞迴的 `WITH RECURSIVE` 找出未過期資料的所有上一層，刪除時排除它們。範例的資料會得到相同的結果，刪除 1、2、3：

```sql
WITH RECURSIVE used (id) AS (
    SELECT parent FROM folders
    WHERE parent IS NOT NULL AND (deleted_at IS NULL OR deleted_at >= ?1)
    UNION
    SELECT folders.parent FROM folders JOIN used ON folders.id = used.id
    WHERE folders.parent IS NOT NULL
)
DELETE FROM folders WHERE deleted_at < ?1 AND id NOT IN (SELECT id FROM used);
```

`?1` 與 `purge` 的 `before` 相同。兩個 `SELECT parent` 的 `IS NOT NULL` 都不能省略：最上層資料夾的 `parent` 是 `NULL`，省略任何一個，都可能讓 `used` 裡出現 `NULL`；只要有一個 `NULL`，`NOT IN` 就不會成立，結果是一筆都不刪除，也沒有錯誤。過期的資料參照自己時，兩種做法的結果不同：`plan` 保留，這個 SQL 會刪除。

### 分批規劃的順序與重掃

分批時，要保留的資料會留在資料庫。每一批都從頭取前幾筆時，它們會一直占住名額，後面可以刪除的永遠輪不到。所以每一批要從前一批結束的位置繼續：查詢加上 `ORDER BY id DESC LIMIT ?`，記下這一批查到的最小編號（包含要保留的），下一批用 `id < ?`。

由大到小，是因為下一層通常比上一層晚建立、編號較大，要先刪除它，上一層才能刪除。實測一條 1000 層、全部過期的關係，每批 100 筆，由大到小掃一次就刪完，由小到大要掃 10 次。資料夾搬移過時，編號不一定照這個順序，所以掃完之後要從頭再掃，直到有一次完全沒有刪除任何資料。

擋住一筆資料的，可能也是過期的資料，只是排在別的批次才刪除，所以要回報的保留原因以最後一次掃描為準。

### 第一次執行之前的檢查

從資料庫刪除之後無法復原，所以第一次在真實的資料上執行之前，適合先只規劃、不套用，把清單與預期對照。`purge` 把規劃與刪除寫在同一個函式，要只規劃時，把 `DELETE` 的迴圈與 `commit` 放在一個參數的判斷裡，沒有 `commit` 的交易在釋放時撤銷。
