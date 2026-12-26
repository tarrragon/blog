---
title: "Litestream 還原內容的驗證演練：交易中強制中止、寫入後立刻遺失主機與逐筆比對"
date: 2026-12-26
description: "SQLite 已經由 Litestream 持續備份，要確認程式在交易途中被強制中止、或整台主機在寫入之後立刻壞掉時，還原出來的資料少了哪些、怎麼逐筆比對，以及 PRAGMA wal_autocheckpoint 要不要改成 0 時"
tags: ["backend", "database", "sqlite", "hands-on", "litestream", "backup", "rust"]
---

**事件說明**：2026-12-26 在 macOS 15.3 上實測，Litestream 是 0.5.17 的執行檔，寫入資料庫的是用 rusqlite 0.43.0 寫的小程式，它附帶 SQLite 3.54.1。操作是在寫入途中強制中止程式或 Litestream，再從 replica（Litestream 持續寫入的備份）還原並比對內容。

這篇記錄怎麼驗證 Litestream 還原出來的內容：準備一支能停在交易途中的寫入程式、啟動持續備份、在交易提交之前強制中止程式、還原之後逐筆比對、在持續寫入時同時失去資料庫與 Litestream 並量出少了幾筆，以及 `wal_autocheckpoint` 設成 0 的作用與代價。Litestream 適合哪些情境在 [SQLite Litestream / LiteFS Replication](/backend/01-database/vendors/sqlite/litestream-litefs-replication/)；換到另一台主機的步驟與檔案擁有者在 [SQLite 換機搬遷演練：Litestream restore、UID 對齊與停用舊主機的複製](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/)；每週自動執行的還原檢查在 [SQLite 的每日備份與每週還原檢查寫成排程腳本：備份的驗證、送到另一台機器與輪替，以及從 Litestream replica 還原](/backend/01-database/vendors/sqlite/hands-on/scheduled-backup-and-restore-check/)。

## 準備：寫入程式與 Litestream

寫入程式要能停在「已經執行 `INSERT`、還沒有提交」的位置，才能在那一刻強制中止它。建立專案並加入套件，需要先安裝 Rust，方式在 [Cargo 與專案結構：建立、執行、測試與加入套件](/programming/rust/basic/01-basics/cargo-project/)。`bundled` 會編譯套件附帶的 SQLite，不使用系統安裝的版本：

```bash
mkdir -p ~/litestream-crash-lab && cd ~/litestream-crash-lab
cargo new writer
(cd writer && cargo add rusqlite@0.43 --features bundled)
```

把以下內容存成 `writer/src/main.rs`：

```rust
use std::{env, thread, time::Duration};

use rusqlite::{Connection, params};

type Failure = Box<dyn std::error::Error>;

fn open(path: &str) -> Result<Connection, Failure> {
    let connection = Connection::open(path)?;
    connection.execute_batch(
        "PRAGMA journal_mode = WAL;
         PRAGMA busy_timeout = 5000;
         PRAGMA synchronous = NORMAL;
         PRAGMA wal_autocheckpoint = 0;
         CREATE TABLE IF NOT EXISTS changes(
             seq INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE) STRICT;",
    )?;
    Ok(connection)
}

/// 在同一個交易寫入 count 筆，等待 hold 毫秒之後才提交。
fn write(connection: &mut Connection, prefix: &str, count: u32, hold: u64) -> rusqlite::Result<()> {
    let transaction = connection.transaction()?;
    for number in 0..count {
        let name = format!("{prefix}-{number}");
        transaction.execute("INSERT INTO changes(name) VALUES (?1)", params![name])?;
    }
    println!("{prefix}：已寫入，等待提交");
    thread::sleep(Duration::from_millis(hold));
    transaction.commit()?;
    println!("{prefix}：已提交");
    Ok(())
}

fn main() -> Result<(), Failure> {
    let args: Vec<String> = env::args().skip(1).collect();
    let mut connection = open(&args[0])?;
    match args.get(1).map(String::as_str) {
        Some("write") => write(&mut connection, &args[2], args[3].parse()?, args[4].parse()?)?,
        Some("list") => {
            let mut query = connection.prepare("SELECT name FROM changes ORDER BY seq")?;
            for name in query.query_map([], |row| row.get::<_, String>(0))? {
                println!("{}", name?);
            }
        }
        _ => {
            let count: i64 =
                connection.query_row("SELECT count(*) FROM changes", [], |row| row.get(0))?;
            let check: String =
                connection.query_row("PRAGMA integrity_check", [], |row| row.get(0))?;
            println!("{count} 筆，integrity_check {check}");
        }
    }
    Ok(())
}
```

`changes` 的 `name` 由批次的名稱與編號組成，還原之後看名稱就知道是哪一次寫入的。程式的第一個引數是資料庫檔案，後面接受三種用法：`write <名稱> <筆數> <等待毫秒>` 寫入一批，`list` 逐行列出名稱，`check` 印出筆數與 `integrity_check`。

開啟資料庫時設定的 `PRAGMA` 都屬於這條連線，`journal_mode` 除外，它寫進資料庫檔案：

- **`journal_mode = WAL`**：Litestream 需要這個模式，寫入先附加到 `-wal` 檔。預設是 `delete`。
- **`busy_timeout = 5000`**：寫入遇到鎖時最多等待 5 秒。SQLite 的預設是 0，不等待就回傳錯誤；Litestream 合併 `-wal` 時會短暫取得寫入鎖，所以要設定。
- **`synchronous = NORMAL`**：預設是 `FULL`，每次提交都等待寫進磁碟。改成 `NORMAL` 之後提交比較快，斷電時的差別在〈未涵蓋的範圍：斷電、物件儲存與長時間執行〉。
- **`wal_autocheckpoint = 0`**：寫入的連線不再自動合併 `-wal`，交給 Litestream 處理。這次的寫入量很小，並不需要它，寫在這裡是為了觀察它的作用；自己的程式先維持預設，不要照抄這一行，理由在〈wal_autocheckpoint 設成 0 的作用與代價〉。

建置程式，並寫好 Litestream 的設定。`W` 是寫入程式的絕對路徑，之後的指令都用它。設定裡的 `path` 是資料庫的絕對路徑，`replica` 底下是備份送到哪裡；這次用同一台電腦的資料夾，正式環境要換成另一台機器或物件儲存，否則主機壞掉時備份也一起遺失：

```bash
(cd writer && cargo build --release)
W=$PWD/writer/target/release/writer
cat > litestream.yml <<EOF
dbs:
  - path: $PWD/app.db
    replica:
      type: file
      path: $PWD/replica
EOF
```

Litestream 的執行檔從它的 [GitHub releases](https://github.com/benbjohnson/litestream/releases) 下載對應作業系統的壓縮檔，解開之後把 `litestream` 放進 `PATH` 找得到的資料夾。

## 交易途中強制中止程式

先寫入 1000 筆建立資料庫，再啟動 Litestream，讓它在背景持續備份：

```bash
$W app.db write first 1000 0
litestream replicate -config litestream.yml > litestream.log 2>&1 &
sleep 3
cat litestream.log
```

看到含有 `replicating to` 的那一行，表示備份已經開始。輸出導進了檔案，所以 Litestream 沒有啟動成功時，例如 `PATH` 裡找不到它，原因也在這個檔案裡。

接著開始一個寫入 100 筆、停 5 秒才提交的交易，在 1 秒之後用 `kill -9` 強制中止。程式收到這個訊號時沒有機會做任何處理，效果與系統因記憶體不足而中止它相同：

```bash
$W app.db write killed 100 5000 &
sleep 1; kill -9 $!
$W app.db check
```

```text
killed：已寫入，等待提交
1000 筆，integrity_check ok
```

重新開啟資料庫之後仍然是 1000 筆，`killed` 那一批完全不存在。[Transaction（交易）](/backend/knowledge-cards/transaction/) 的內容在提交時才成為有效的資料，沒有提交的部分在下次開啟時被忽略，不需要另外修復。再寫入 500 筆，確認中止之後資料庫與備份都能繼續：

```bash
$W app.db write after 500 0
sleep 3
```

等待 3 秒，是因為 Litestream 預設每秒把變更送出一次（`sync-interval`），剛寫入的內容可能還沒送達。

## 還原並逐筆比對

還原到另一個檔名，不要蓋掉正在使用的資料庫。`-o` 是還原出來的檔名，最後的 `file://` 位址是 replica 的位置，要與設定檔裡 `replica` 底下的 `path` 相同。`list` 列出每一筆的名稱，兩邊逐行比對：

```bash
litestream restore -o restored.db file://$PWD/replica
$W app.db list > original.txt
$W restored.db list > restored.txt
wc -l original.txt restored.txt
cmp original.txt restored.txt && echo 相同
grep -c '^killed-' original.txt restored.txt
$W restored.db check
```

```text
    1500 original.txt
    1500 restored.txt
    3000 total
相同
original.txt:0
restored.txt:0
1500 筆，integrity_check ok
```

三種檢查各自涵蓋不同的錯誤：

- **`integrity_check`** 檢查檔案的結構是否完整。它看不出少了幾筆，還原到較早的時間點時，結果同樣是 `ok`。
- **筆數** 能發現少了資料。少一筆又多一筆時，筆數仍然相同。
- **逐行比對** 能發現筆數相同而內容不同。資料量大時，改成比對每一筆的編號與內容的雜湊。

還原失敗時也可能看到 `ok`。位址寫錯，或 Litestream 沒有啟動成功而沒有任何備份時，`litestream restore` 印出 `Error: no matching backup files available`，`restored.db` 沒有產生；接著執行 `$W restored.db check`，寫入程式會建立一個空的資料庫，印出 `0 筆，integrity_check ok`。所以先確認 `restore` 沒有印出 `Error`，再看筆數；已經產生空檔時，刪除 `restored.db` 才能重新還原，因為 `restore` 不覆蓋既有的檔案。

驗證時也要用平常使用的程式開啟還原出來的資料庫，這裡的 `writer` 就是。只用 `sqlite3` 指令查詢，不會發現程式需要的資料表版本或檔案權限不對。

原本的資料庫仍在寫入時，兩邊本來就會不同，所以比對之前要先停止寫入並等待送出；做不到時，只比對兩邊到還原出來的最後一筆為止的內容，指令在〈寫入之後立刻遺失主機〉。

## 寫入之後立刻遺失主機

前一個演練在寫入之後等了 3 秒。主機在寫入當下壞掉時，最後送出之後的變更還沒有進入備份。以下在另一個資料夾持續寫入，每次一筆，寫完立刻用 `kill -9` 中止 Litestream，模擬整台主機消失，再從 replica 還原。`$OLDPWD` 是執行 `cd` 之前的資料夾，`sed` 那一行把設定檔的路徑換成目前的資料夾：

```bash
mkdir lost && cd lost
sed "s#$OLDPWD#$PWD#g" ../litestream.yml > litestream.yml
$W app.db write base 100 0
litestream replicate -config litestream.yml > litestream.log 2>&1 &
L=$!
sleep 3
for i in $(seq 1 60); do $W app.db write n$i 1 0 > /dev/null; sleep 0.05; done
kill -9 $L
litestream restore -o restored.db file://$PWD/replica
$W app.db check
$W restored.db check
$W app.db list > original.txt
$W restored.db list > restored.txt
head -n "$(wc -l < restored.txt)" original.txt | cmp - restored.txt && echo 前段相同
```

最後一行只取原本資料庫的前幾筆，筆數與還原出來的相同，再與還原的內容比對；印出「前段相同」，表示少掉的都在結尾。重跑時先 `cd ..`，再把 `lost` 換成另一個名稱。這次在五個資料夾各跑一次，原本都是 160 筆（先寫入的 100 筆加上逐筆寫入的 60 筆），還原之後三次是 133 筆、兩次是 149 筆，分別少了 27 筆與 11 筆。

少掉的都是最後寫入的那一段，還原出來的檔案 `integrity_check` 都是 `ok`。少幾筆由中止的時刻離上一次送出多久、以及那段時間寫了幾筆決定，換一台電腦或換一種寫入速度，數字就不同。每次寫入之間等待 0.05 秒，所以少 27 筆表示至少 1.35 秒的寫入沒有送出，超過 1 秒的 `sync-interval`，所以 `sync-interval` 不能當成遺失範圍的上限。這次的 replica 在同一台電腦上；送到遠端時還要加上傳送的時間，網路中斷期間則會一直累積。

所以「資料庫已經用 Litestream 備份」不等於「不會遺失已經提交的資料」：程式已經回覆使用者成功，那一筆仍然可能在還原之後消失。一兩秒的資料可以重新輸入，或用戶端會重送時，這個差距可以接受。每一筆都不能遺失時，要在回覆之前確認資料已經寫到另一台機器。一種做法是提交之後執行 [`litestream sync -wait`](https://litestream.io/reference/sync/)，等它送達 replica 才回覆，需要在設定裡啟用預設關閉的 `socket`，每次寫入也多等一次傳送的時間；這種做法這次沒有測試。另一種是改用支援同步複製的資料庫。

用戶端自己保存資料、分批送到伺服器時還有一個後果：用戶端記得「這一筆已經送達」，而還原之後的伺服器沒有它。只比較最大編號不夠：還原之後別的裝置繼續寫入，會重新用到相同的編號，最大編號很快又超過用戶端記得的值，兩邊就一直不一致而沒有任何提示。

做法是在伺服器保存一個識別碼，每次從備份還原之後、開放連線之前換成新的，並隨每次回應送出。用戶端發現識別碼不同時，把自己保存的資料重新送出，並從頭取得伺服器的內容。重新送出的資料要用用戶端自己產生的編號辨認，伺服器才不會重複新增。這種做法這次沒有測試。

## wal_autocheckpoint 設成 0 的作用與代價

WAL 模式的寫入先附加到 `-wal` 檔，再由 checkpoint 合併回主檔。`PRAGMA wal_autocheckpoint` 設定 `-wal` 累積到幾頁時由寫入的連線自動合併，預設是 1000 頁，一頁預設是 4 KB，所以大約是 4 MB。這個預設讓沒有其他程式負責合併時，`-wal` 檔不會一直變大（從機制推論，SQLite 的 PRAGMA 文件沒有說明用途）。

使用 Litestream 時，由它負責合併：依它的 [How it works 文件](https://litestream.io/how-it-works/)，它要在內容合併之前讀到 `-wal`，並持有一個讀取的交易，避免其他連線搶先把 `-wal` 重設。[Litestream 的建議](https://litestream.io/tips/)是寫入量很大時把 `wal_autocheckpoint` 設成 0，它舉的例子是每秒數萬筆小交易，因為兩邊同時嘗試合併時，Litestream 可能錯過一段而必須重新建立完整的備份；同一頁也註明 0.5.0 起這種情形已經減少。寫入量小的程式維持預設即可；介於中間時也先維持預設，從 `litestream.log` 看到經常重新建立完整的備份（`snapshot complete`；啟動時的那一次是正常的）時再改。

設成 0 的代價在 Litestream 沒有執行時出現：沒有任何程式負責合併，`-wal` 會一直增長，占用磁碟，讀取也變慢。全部的連線都關閉時，最後一條連線仍然會合併並刪除 `-wal`，這項行為不受 `wal_autocheckpoint` 影響，所以只有長時間保持連線的伺服器會遇到。以下的指令不執行 Litestream，用 `sqlite3` 開著一條讀取過的連線，再分 20 次各寫入 10000 筆：

```bash
$W wal.db write init 1 0
(echo 'SELECT count(*) FROM changes;'; sleep 30) | sqlite3 wal.db &
sleep 1
for i in $(seq 1 20); do $W wal.db write b$i 10000 0 > /dev/null; done
ls -l wal.db*
```

每次的筆數改成 2000，或把程式裡的 `wal_autocheckpoint` 改成 1000 重新建置，得到的大小如下：

| 寫入的筆數 | `wal_autocheckpoint` | 主檔   | `-wal` |
| ---------- | -------------------- | ------ | ------ |
| 40000      | 0                    | 12 KB  | 1.9 MB |
| 40000      | 1000（預設）         | 12 KB  | 1.9 MB |
| 200000     | 0                    | 12 KB  | 7.7 MB |
| 200000     | 1000（預設）         | 4.1 MB | 4.5 MB |

寫入 40000 筆時還沒有累積到 1000 頁，兩種設定沒有差別；超過之後，預設值開始把內容合併回主檔，設成 0 時全部留在 `-wal`。

所以設成 0 時，同時要監控 `-wal` 檔的大小與 Litestream 是否在執行。這個設定屬於連線，不寫進資料庫檔案，程式的每一條連線都要設定；設定的範圍在 [SQLite PRAGMA Tuning and Performance](/backend/01-database/vendors/sqlite/pragma-tuning-performance/)。

希望關閉時的內容也由 Litestream 讀取並合併時，才需要停用最後一條連線關閉時的合併，其他情形維持預設。Litestream 正在執行時，它自己也開著連線，程式關閉時不會合併，所以這項設定影響的是 Litestream 先停止，或還沒啟動的情形。它由另一項設定控制，也就是 SQLite C 介面的 `SQLITE_DBCONFIG_NO_CKPT_ON_CLOSE`；預設是照常合併，適合關閉之後會直接複製或搬移主檔的情形（從機制推論，SQLite 的 C 介面文件沒有說明用途）。

`rusqlite` 的寫法是 `db.set_db_config(DbConfig::SQLITE_DBCONFIG_NO_CKPT_ON_CLOSE, true)?`，`DbConfig` 在 `rusqlite::config`，設定的範圍同樣是單一連線。停用之後，程式停止時的內容會留在 `-wal`。用 rusqlite 0.43 實測，同時把 `wal_autocheckpoint` 設成 0，寫入 5000 筆再關閉：

| 關閉時的合併 | 關閉後的主檔 | 關閉後的 `-wal` | 只複製主檔再開啟          |
| ------------ | ------------ | --------------- | ------------------------- |
| 預設         | 444 KB       | 已刪除          | 5000 筆                   |
| 停用         | 4 KB         | 455 KB          | `no such table`，沒有資料 |

在原來的位置重新開啟時，兩種都讀得到 5000 筆。所以停用之後，複製資料庫要連同 `-wal` 一起，或改用 `sqlite3` 的 `.backup` 與 Litestream 的還原。

## 清理

停止背景的 Litestream：

```bash
jobs
kill %1
```

`jobs` 列出目前的終端機在背景執行的工作，確認編號 1 是第一次啟動的 `litestream`。資料夾 `~/litestream-crash-lab` 裡只有這次實驗的檔案，確認之後刪除。

## 未涵蓋的範圍：斷電、物件儲存與長時間執行

`kill -9` 只中止程式，作業系統仍然會把已經交給它的內容寫進磁碟，所以這次的結果不能推論到斷電。`synchronous = NORMAL` 在 WAL 模式下，斷電可能遺失最後幾筆已經提交的交易，但不會損壞檔案；要涵蓋這種情形時設成 `FULL`，代價是每次提交都等待寫進磁碟。macOS 上另外要設定 `PRAGMA fullfsync = ON`，因為它預設關閉，這時系統只保證內容交給了磁碟，不保證離開磁碟自己的快取。

這次也沒有測試送到物件儲存時的延遲與憑證失效、好幾 GB 的資料庫還原需要多久，以及長時間執行之後的還原。程式關閉時怎麼等待進行中的交易，在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)。
