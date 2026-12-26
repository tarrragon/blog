---
title: "逐列讀取的 SQLite 分頁：一頁結束的位置、重複的查詢參數與測試資料"
date: 2026-12-27
description: "說明一頁不能切在一次修改的中間時，怎麼用 rusqlite 逐列讀取決定一頁在哪裡結束、什麼條件下這樣做不會隨資料量變慢、axum 的查詢參數可以重複時怎麼接收，以及分頁的測試怎麼避免一直跑不完、用整齊的資料測試時為什麼會漏掉錯誤"
weight: 19
tags: ["rust", "sqlite", "rusqlite", "axum", "pagination", "testing"]
---

用戶端分好幾次讀取資料時，每一頁通常用 `LIMIT` 限制筆數。好幾筆資料屬於同一次修改時，固定的筆數可能把它們分到兩頁。本篇用一份變更紀錄說明：怎麼逐列讀取、讀到兩次修改之間才結束一頁，什麼條件下它的時間不隨資料量增加，查詢參數可以重複時 `axum` 這個 HTTP 伺服器套件怎麼接收，分頁的測試怎麼避免一直跑不完，以及用整齊的資料測試時為什麼會漏掉錯誤。最後整理選擇寫法的依據。

下一頁從哪裡開始、排序的欄位為什麼不能重複，以及 `OFFSET` 的代價，在 [SQL.12 分頁的排序鍵與接續標記：同分的列、全序與 OFFSET 的代價](/backend/01-database/sql/pagination-needs-a-total-order/)。本篇用編號記錄讀到哪裡，也就是那一篇的接續標記。

做法取自一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，仍在試作，還沒有上線；範例是另外寫的，資料表經過簡化。輸出取自 rustc 1.101.0、rusqlite 0.43.0、axum 0.8.9 與 macOS 15.3。

## 固定筆數切開一次修改的情形

範例的資料表記錄每一次修改改變了哪些欄位。使用者一次修改標題與內文時，產生兩筆變更，`edit` 相同，`seq` 是依寫入先後遞增的編號。用戶端以上次讀到的 `seq` 要求之後的變更，再套用到自己的資料。

一頁固定三筆時，可能只包含一次修改的前一半。用戶端套用這一頁之後、讀取下一頁之前，會顯示新的標題與舊的內文；這時失去網路，就一直停在這個狀態。所以一頁要在兩次修改之間結束，內容改成「至少 `size` 筆，並包含最後一次修改的全部變更」。

## 逐列讀到邊界的寫法

先加入套件，`bundled` 表示使用套件附帶的 SQLite：

```bash
cargo add rusqlite@0.43 --features bundled
```

`rusqlite` 的 `query` 回傳 `Rows`，每次呼叫 `next` 才從 SQLite 取出下一列，不會先讀出全部的結果。所以 SQL 不寫 `LIMIT`，由程式決定什麼時候停。把以下的程式貼進 `src/main.rs`：

```rust
use rusqlite::{Connection, params};

#[derive(Debug, PartialEq)]
struct Change {
    seq: i64,
    edit: i64,
    field: String,
}

#[derive(Debug, PartialEq)]
struct Page {
    changes: Vec<Change>,
    /// 下一頁從這個編號之後開始。
    next: i64,
    has_more: bool,
}

/// 讀取編號在 `after` 之後的變更。滿 `size` 筆之後，讀完最後一次修改才結束。
fn read_page(conn: &Connection, after: i64, size: usize) -> rusqlite::Result<Page> {
    let mut statement =
        conn.prepare_cached("SELECT seq, edit, field FROM changes WHERE seq > ?1 ORDER BY seq")?;
    let mut rows = statement.query([after])?;
    let mut page = Page { changes: vec![], next: after, has_more: false };
    while let Some(row) = rows.next()? {
        let change = Change { seq: row.get(0)?, edit: row.get(1)?, field: row.get(2)? };
        let is_new_edit = page.changes.last().is_some_and(|last| last.edit != change.edit);
        if page.changes.len() >= size && is_new_edit {
            page.has_more = true;
            break;
        }
        page.next = change.seq;
        page.changes.push(change);
    }
    Ok(page)
}

fn open(changes: &[(i64, i64, &str)]) -> rusqlite::Result<Connection> {
    let conn = Connection::open_in_memory()?;
    conn.execute_batch(
        "CREATE TABLE changes (
             seq INTEGER PRIMARY KEY,
             edit INTEGER NOT NULL,
             field TEXT NOT NULL
         ) STRICT;",
    )?;
    for (seq, edit, field) in changes {
        conn.execute("INSERT INTO changes VALUES (?1, ?2, ?3)", params![seq, edit, field])?;
    }
    Ok(conn)
}

fn main() -> rusqlite::Result<()> {
    let conn = open(&[
        (1, 1, "title"),
        (2, 1, "body"),
        (3, 2, "title"),
        (4, 2, "body"),
        (5, 2, "color"),
        (6, 3, "title"),
    ])?;
    let mut after = 0;
    loop {
        let page = read_page(&conn, after, 3)?;
        let seqs: Vec<i64> = page.changes.iter().map(|change| change.seq).collect();
        println!("{after} 之後：{seqs:?}，還有資料：{}", page.has_more);
        if !page.has_more {
            return Ok(());
        }
        after = page.next;
    }
}
```

```text
0 之後：[1, 2, 3, 4, 5]，還有資料：true
5 之後：[6]，還有資料：false
```

第一頁在第 3 筆時已經滿了，因為第 4、5 筆與它是同一次修改，所以讀完這次修改才結束。迴圈多讀了第 6 筆，發現它屬於另一次修改，這一頁就在它之前結束；同時也知道後面還有資料，不必另外執行一次查詢。`prepare_cached` 保留解析過的 SQL，讀下一頁時不必重新解析。

這個寫法的前提如下：

- **同一次修改的變更排在一起**：範例只比較前一筆的 `edit`，所以兩筆之間不能夾著別次修改的變更，編號有空缺沒有關係。SQLite 同一時間只有一個連線能寫入，一次修改在同一個交易（見 [Transaction（交易）](/backend/knowledge-cards/transaction/) 卡）裡寫入時，就符合這個條件。
- **一次修改的筆數有上限**：一次修改有十萬筆時，一頁也會有十萬筆。範例的筆數不超過欄位的數量；沒有這種上限時，寫入時就要限制，或讓用戶端能處理不完整的修改。
- **排序能使用索引**（見 [Index（索引）](/backend/01-database/sql/knowledge-cards/indexing/) 卡）：`ORDER BY` 的欄位沒有索引時，SQLite 要先排序全部符合的列，才能交出第一列，逐列讀取就沒有節省。
- **篩選條件不會略過大量的列**：SQL 另外加上 `AND folder = ?2` 這類條件時，SQLite 沿著 `seq` 逐列檢查，符合的列很少時，要走過很多列才湊滿一頁。實測每 1000 筆只有 1 筆符合時，10 萬筆的資料表要 1.4 毫秒，40 萬筆要 5.6 毫秒，時間隨資料量增加；建立 `(folder, seq)` 的索引之後，SQLite 直接找到那個資料夾的下一筆，兩者都不到 0.1 毫秒。一次要求好幾個資料夾（`folder IN (...)`）時，SQLite 還要把符合的列依 `seq` 排序，時間隨符合的列數增加。

## 逐列讀取的耗時

以下在 10 萬筆的資料表量測讀取一頁 500 筆的時間，資料庫是檔案，以 `--release` 建置，各執行 100 次取中位數，只包含查詢與轉成 Rust 的值。每次修改有 3 筆，滿 500 筆之後，最後一次修改最多還有 2 筆，再加 1 筆用來判斷後面有沒有資料，所以 `LIMIT` 寫 503：

| 查詢                       | 從開頭 | 從第 50,000 筆 | 從第 99,000 筆 |
| -------------------------- | ------ | -------------- | -------------- |
| 逐列讀取，`WHERE seq > ?1` | 40 µs  | 38 µs          | 38 µs          |
| `LIMIT 503 OFFSET ?1`      | 36 µs  | 198 µs         | 578 µs         |

逐列讀取的時間與位置無關，因為 `seq` 是主鍵，SQLite 直接找到起點，讀滿一頁就停。`OFFSET` 要先走過前面的列。改成依沒有索引的欄位排序時，逐列讀取從 40 微秒變成 18 毫秒，加上 `LIMIT 503` 則是 3.7 毫秒：SQLite 知道只需要 503 列時，排序時只保留最前面的 503 列。所以沒有索引時，不寫 `LIMIT` 的代價更大。

試作的伺服器包含路由、交易與轉成 JSON 之後，同樣 10 萬筆、每頁 500 筆，開頭、中間與結尾都約 2.0 毫秒，沒有新資料時是 0.33 毫秒。時間同樣不隨位置改變。

## 查詢參數可以重複時的接收方式

用戶端可能只要求幾個資料夾的變更，寫成 `?after=10&folder=home&folder=work`。篩選加進 SQL 之後對耗時的影響，在〈逐列讀到邊界的寫法〉的前提清單；這一節只說明怎麼接收參數。`axum` 的 `Query<T>` 不支援這種寫法：欄位宣告成 `Vec<String>` 時，即使只有一個 `folder`，也會得到狀態碼 400 與 `invalid type: string "home", expected a sequence`。

有兩種替代的寫法。`axum-extra` 的 `Query` 用法相同，而且把重複的參數收成 `Vec`，要執行 `cargo add axum-extra@0.12 --features query`。參數可能一個都沒有時，欄位要加上 `#[serde(default)]`，否則得到狀態碼 400 與 ``missing field `folder` ``。

另一種是用 `RawQuery` 取得原本的文字，再用 `form_urlencoded` 逐項讀取，錯誤的內容由自己決定。以下是這種寫法的片段，要執行 `cargo add axum@0.8` 與 `cargo add form_urlencoded@1`：

```rust
use axum::extract::RawQuery;
use axum::http::StatusCode;

#[derive(Debug, Default)]
struct Filter {
    after: Option<i64>,
    folders: Vec<String>,
}

fn parse(query: &str) -> Result<Filter, String> {
    let mut filter = Filter::default();
    for (name, value) in form_urlencoded::parse(query.as_bytes()) {
        match name.as_ref() {
            "after" => {
                let after = value.parse().map_err(|_| "after 不是整數")?;
                if filter.after.replace(after).is_some() {
                    return Err("after 重複".to_string());
                }
            }
            "folder" => filter.folders.push(value.into_owned()),
            _ => return Err(format!("不認得的參數 {name}")),
        }
    }
    Ok(filter)
}

async fn changes(RawQuery(query): RawQuery) -> Result<String, (StatusCode, String)> {
    let filter = parse(&query.unwrap_or_default())
        .map_err(|error| (StatusCode::BAD_REQUEST, error))?;
    Ok(format!("{filter:?}"))
}
```

`form_urlencoded::parse` 會還原網址的編碼，`%3A` 變成 `:`，`+` 變成空白；`%FF` 這種不是 UTF-8 的內容會換成 `�`，不會得到錯誤。`replace` 放入新的值並回傳舊的值，舊的值存在就表示重複。

全部的參數要在同一個迴圈讀完。試作的伺服器有一個參數必須比其他參數先檢查，第一版在迴圈之前另外讀取這個參數，取到第一個值就停。迴圈裡「不可以重複」的檢查因此漏掉這個參數，用戶端送出兩個不同的值也會通過。要先檢查某一項時，先讀完全部的參數，再依需要的順序檢查讀到的值。

## 分頁測試的迴圈與測試資料

以下的測試逐頁讀完全部的資料，檢查每一頁的編號。接在 `src/main.rs` 的最後：

```rust
#[cfg(test)]
mod tests {
    use super::*;

    /// 從頭逐頁讀完，回傳每一頁的編號。
    fn read_all(conn: &Connection, size: usize) -> Vec<Vec<i64>> {
        let mut pages = vec![];
        let mut after = 0;
        loop {
            let page = read_page(conn, after, size).unwrap();
            pages.push(page.changes.iter().map(|change| change.seq).collect());
            if !page.has_more {
                return pages;
            }
            assert!(page.next > after, "沒有前進：{after} 的下一頁從 {} 開始", page.next);
            after = page.next;
        }
    }

    #[test]
    fn pages_end_between_edits() {
        // 編號有空缺，每次修改的筆數不同
        let conn = open(&[
            (2, 7, "title"),
            (3, 7, "body"),
            (5, 8, "title"),
            (9, 8, "body"),
            (10, 8, "color"),
            (14, 9, "title"),
        ])
        .unwrap();
        assert_eq!(read_all(&conn, 1), [vec![2, 3], vec![5, 9, 10], vec![14]]);
        assert_eq!(read_all(&conn, 2), [vec![2, 3], vec![5, 9, 10], vec![14]]);
        assert_eq!(read_all(&conn, 3), [vec![2, 3, 5, 9, 10], vec![14]]);
    }

    #[test]
    fn no_new_changes() {
        let conn = open(&[(2, 7, "title")]).unwrap();
        let page = read_page(&conn, 2, 3).unwrap();
        assert_eq!(page, Page { changes: vec![], next: 2, has_more: false });
    }
}
```

`read_all` 的 `assert!` 檢查每一頁都有前進。把 SQL 的 `>` 誤寫成 `>=` 時，每頁 1 筆的測試讀到編號 3 之後，下一頁又從編號 3 開始，而且還有資料，永遠不會結束。有這項檢查時，測試立刻失敗，並印出 `沒有前進：3 的下一頁從 3 開始`。試作的伺服器原本沒有檢查，同樣的錯誤讓測試跑了 11 分鐘還沒結束，看不出是失敗還是執行得慢。實際的用戶端也有同樣的迴圈，伺服器出錯時會不停送出相同的要求，所以用戶端也要檢查。

測試資料的編號有空缺，每次修改的筆數也不同。換成整齊的資料，也就是編號從 1 連續到 6、每次修改剛好兩筆、每頁 2 筆，再故意改壞 `read_page`，結果如下：

| 改變                                           | 有空缺的資料 | 整齊的資料   |
| ---------------------------------------------- | ------------ | ------------ |
| `seq > ?1` 改成 `seq >= ?1`                    | 失敗         | 失敗         |
| `page.next = change.seq` 改成 `page.next += 1` | 失敗         | **仍然通過** |
| 拿掉 `&& is_new_edit`，滿了就停                | 失敗         | **仍然通過** |
| `len() >= size` 改成 `len() > size`            | 失敗         | 失敗         |
| `len() >= size` 改成 `len() + 1 >= size`       | 失敗         | **仍然通過** |
| `has_more` 固定是 `false`                      | 失敗         | 失敗         |

整齊的資料讓不同的寫法得到相同的結果。編號連續時，「最後一筆的編號」等於「起點加上筆數」；每次修改的筆數剛好等於一頁時，滿一頁的位置就是修改的邊界，看不出程式有沒有等到邊界。準備資料時，讓原本相等的數值不相等：編號留下空缺，每組的筆數不同，每頁的筆數也多試幾種。同一類的盲點在 [合併多台裝置的變更：與接收順序無關的規則和找出測試盲點的方法](/programming/rust/advanced/order-independent-merge/) 的〈分不出兩種寫法的測試資料：一起增加的欄位、單一的識別碼與固定的準備方式〉，例子是兩個欄位一起增加、只用到一個識別碼，以及準備資料的方式一直相同。

## 分頁寫法的選擇依據

- **每一筆可以單獨處理**：用 `LIMIT`，寫成 `size + 1` 筆，多出來的一筆用來判斷後面還有沒有資料，不放進這一頁。
- **一組資料不能切開，而且排序與篩選能使用索引**：不寫 `LIMIT`，逐列讀到邊界。一頁的筆數會超過 `size`，最多超過一組的上限減 1 筆。
- **一組資料不能切開，但排序沒有索引**：逐列讀取要等 SQLite 排序全部符合的列，資料愈多愈慢，建立索引才能避免。不能建立時，仍然逐列讀到邊界，加上 `LIMIT` 讓 SQLite 只保留最前面的列，數量是 `size` 加上一組的上限。
- **一組資料的筆數沒有上限**：讓每一筆帶著組別與是否為最後一筆，由用戶端收齊一組之後才套用，一頁可以在任何位置結束。伺服器多讀一筆，與下一筆的組別不同就是最後一筆。代價是用戶端要暫存還沒收齊的資料，而且收齊之後才能儲存新的讀取位置，否則重新啟動之後，暫存的部分不會再送來。
- **查詢參數會重複**：`axum-extra` 的 `Query` 程式最短，錯誤的文字由套件決定。要回應自己的錯誤格式時，用 `RawQuery` 自己讀取，代價是每個參數都要自己處理。
