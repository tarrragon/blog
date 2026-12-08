---
title: "SQLite 的每日備份與每週還原檢查寫成排程腳本：備份的驗證、送到另一台機器與輪替，以及從 Litestream replica 還原"
date: 2026-12-08
draft: true
slug: "scheduled-backup-and-restore-check"
description: "SQLite 資料庫的備份每天要做、還原久久才做一次，要把兩者寫成排程執行的腳本，讓來源路徑打錯、另一台機器連不上、誤刪之後的備份把舊備份輪替掉、備份排程停掉、副本損壞或 Litestream 停止複製，在需要還原之前就寄信通知時回來讀"
tags: ["backend", "database", "sqlite", "hands-on", "backup", "litestream", "cron", "cost"]
---

**事件說明**：2026-12-08 在 macOS 的 OrbStack 2.2.5 上，以兩台 Debian 12（bookworm，arm64）虛擬機實測：一台是跑記帳應用程式的主機，一台代表 NAS。SQLite CLI 是 Debian 套件的 3.40.1，rsync 是 3.5.0，Litestream 是 v0.5.17。

這篇把個人記帳這類 SQLite 資料庫的備份與還原寫成排程執行的腳本，起點是「記帳資料要能還原到昨天」這個需求。內容依序是：

- 每天的備份與久久一次的還原，各自是哪一種重複與遺忘成本。
- 實驗環境：記帳主機、NAS 與記帳資料庫。
- 每天執行的備份腳本 `ledger-backup.sh`：用 `.backup` 產生副本、驗證副本、送到另一台機器、本機只留最近幾份，以及來源路徑打錯、NAS 連不上、資料被大量刪除時它印出的 `FAIL`。
- NAS 上的備份依份數輪替（rotation）、不依修改時間輪替的理由。
- 每週執行的還原檢查腳本 `ledger-restore-check.sh`：從 NAS 取回最新的一份，以應用程式的使用者跑查詢與寫入，以及備份排程停了、NAS 上的副本損壞、以 root 執行時它印出的 `FAIL`。
- 已經用 Litestream 持續複製的資料庫，還原檢查改成從 replica（Litestream 持續送出資料庫變更的那一份複本）還原，以及 Litestream 停止複製時它印出的結果。
- 備份腳本與還原檢查裝進 cron 時的 `PATH`、失敗的信與心跳（heartbeat）。
- 備份腳本與還原檢查降低與帶進的成本。

手動做一次備份與隔離還原的步驟在 [SQLite Backup Restore Drill](/backend/01-database/vendors/sqlite/hands-on/backup-restore-drill/)，本篇把它們寫進腳本；把資料庫從舊主機搬到新主機、從 Litestream replica 還原與 UID 對齊在 [SQLite 換機搬遷演練：Litestream restore、UID 對齊與停用舊主機的複製](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/)，本篇的還原檢查收進其中的驗收項目。`.backup`、`VACUUM INTO`、檔案系統快照與 Litestream 各自的適用情境在 [SQLite file lifecycle 與 backup boundary](/backend/01-database/vendors/sqlite/file-lifecycle-backup-boundary/) 的〈Backup boundary：複製檔案與取得一致 snapshot 是兩件事〉。附件資料夾、加密備份、限制記帳主機在 NAS 上的權限、備份送到雲端的物件儲存與大型資料庫不在本篇的範圍，各自的去處寫在文末〈未涵蓋的範圍〉。腳本用到 GNU 版的 `head`、`date`、`stat` 與 `paste`（`paste` 不帶檔案引數時讀標準輸入，macOS 的 `paste` 要求檔案引數），在 macOS 上不能直接執行。

## 記帳資料每天的備份與久久一次的還原：兩種重複與遺忘成本

記帳資料要能還原到昨天，代表最多遺失一天的資料，也就是復原點目標（RPO）是一天，所以備份每天要做一次，而還原只在資料被誤刪、檔案損壞或主機壞掉時才做。[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈重複與遺忘成本：每次重做與重新查回步驟〉把這兩種工作的成本放在同一個面向，而兩者的成本來源不同：

- **每天的備份**：每一次都便宜，一條 `.backup` 就做完；累計的成本來自次數，手動做時哪一天漏掉了，那一天就沒有備份，而漏掉這件事本身不留任何紀錄。
- **久久一次的還原**：每一次都貴。步驟要從頭查回來，而且要等到需要還原時，才知道備份能不能還原出完整的資料；還原是在資料已經出錯的時候做，時間最少。

技術的成本面向那一篇的〈腳本：降低重複與遺忘成本〉寫的降低手段是腳本，也寫了腳本帶進的成本：不常執行的腳本，失效要等到下一次執行才被發現，還原腳本平時沒有跑，它的下一次執行就是出事要還原的那一次。所以備份與還原都排程執行：備份腳本每天跑，還原檢查每週跑一次，把最新的備份實際還原出來用。備份腳本與還原檢查每次各印一行 `OK` 或 `FAIL`，cron 只在 `FAIL` 時寄信。

手動照 Backup Restore Drill 做的那一次，有人在看每一步的輸出，失敗當場看得到；排進 cron 之後沒有人在看，下列失敗要靠腳本自己印出 `FAIL` 才會被發現：

- 來源路徑打錯，備份了一個空的資料庫。
- 另一台機器連不上。
- 資料被大量刪除，之後的備份把舊的好備份輪替掉。
- 備份排程整個停掉。
- 另一台機器上的副本損壞。
- Litestream 停止複製，而它的狀態指令仍顯示正常。

## 實驗環境：記帳主機、NAS 與記帳資料庫

兩台機器各有一個專用的使用者，備份與還原檢查都以記帳主機上應用程式的使用者 `ledger` 執行：

- **記帳主機 `ledger-host`**：應用程式以 `ledger` 執行，資料庫在 `/srv/ledger/ledger.db`，本機備份在 `/var/backups/ledger`，還原檢查用的隔離目錄是 `/srv/ledger-drill`。裝 `sqlite3`、`rsync`、`openssh-client` 與 `cron`。
- **NAS `nas`**：使用者 `backup-ledger` 只用來收備份，備份放在 `/srv/backup/ledger`。裝 `openssh-server` 與 `rsync`；rsync 經由 ssh 傳檔時兩端都要有 `rsync`。

記帳主機產生 `ledger` 的 ssh 金鑰，公鑰放進 NAS 上 `backup-ledger` 的 `authorized_keys`。這次兩台機器之間沒有名稱解析，`/etc/hosts` 加了一行把 `nas` 對到 NAS 的位址；自己的環境用 NAS 實際的主機名稱或位址：

```bash
# 記帳主機，以 root 執行
useradd -m -s /bin/bash ledger
install -d -o ledger -g ledger -m 750 /srv/ledger /var/backups/ledger /srv/ledger-drill
sudo -u ledger ssh-keygen -q -t ed25519 -N "" -f /home/ledger/.ssh/id_ed25519
# NAS，以 root 執行；公鑰那一行是記帳主機上 /home/ledger/.ssh/id_ed25519.pub 的內容
useradd -m -s /bin/bash backup-ledger
install -d -o backup-ledger -g backup-ledger -m 700 /srv/backup/ledger /home/backup-ledger/.ssh
echo '<記帳主機上 id_ed25519.pub 的內容>' > /home/backup-ledger/.ssh/authorized_keys
chown backup-ledger: /home/backup-ledger/.ssh/authorized_keys && chmod 600 /home/backup-ledger/.ssh/authorized_keys
# 記帳主機：第一次連線，記下 NAS 的 host key
sudo -u ledger ssh -o StrictHostKeyChecking=accept-new backup-ledger@nas id
```

`ssh-keygen` 預設會互動地詢問密語（passphrase），有密語的私鑰每次使用都要輸入一次；cron 底下沒有人輸入，所以這裡以 `-N ""` 讓 `ssh-keygen` 建出沒有密語的私鑰，代價是拿到這個檔案的人就能以 `backup-ledger` 登入 NAS（〈備份腳本與還原檢查降低與帶進的成本〉的故障面那一列）。`-t ed25519` 是這次選的金鑰類型，沒有比較其他類型。NAS 上的 sshd 預設開著 StrictModes，`.ssh` 目錄與 `authorized_keys` 能被擁有者以外的使用者寫入時，sshd 不採用這把公鑰；權限設成 `700` 與 `600` 時，其他使用者連讀都讀不到。記帳主機上的 `/srv/ledger`、`/var/backups/ledger` 與 `/srv/ledger-drill` 設成 `750` 時，`ledger` 以外的使用者只有同群組的讀得到。

最後一行用 `accept-new` 記下 NAS 的主機金鑰（host key），之後腳本裡的 `rsync` 與 `ssh` 不會停下來問要不要信任這台主機；cron 底下沒有人回答那個問題，沒記下時第一次排程執行就以 `Host key verification failed` 結束（這次以空的 `known_hosts`、標準輸入接 `/dev/null` 實測）。`StrictHostKeyChecking` 的預設值是 `ask`（ssh_config(5)）：第一次連線時列出指紋，由人核對之後才記下。`accept-new` 改成自動記下第一次看到的主機金鑰，代價是第一次連線時連到冒充 NAS 的主機，記下的就是冒充者的金鑰；要先核對時，這一行不加 `-o StrictHostKeyChecking=accept-new`，讓 ssh 列出指紋，跟在 NAS 主控台上查到的指紋比對之後再回答 `yes`（這次沒有實跑比對）。

記帳資料庫是 WAL 模式，金額以整數存最小貨幣單位，`user_version` 記應用程式的 schema 版本（這次是 3）。另一個 systemd 服務每 2 秒插入一筆，代表一直在寫入的應用程式：

```sql
PRAGMA journal_mode = WAL;
CREATE TABLE categories(id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE) STRICT;
CREATE TABLE entries(
  id INTEGER PRIMARY KEY,
  category_id INTEGER NOT NULL REFERENCES categories(id),
  amount_cents INTEGER NOT NULL,
  spent_on TEXT NOT NULL,
  note TEXT
) STRICT;
PRAGMA user_version = 3;
```

## 每天的備份腳本：用 .backup 產生副本、驗證、送到 NAS、本機只留最近幾份

`ledger-backup.sh` 從環境變數讀路徑與數量，這些變數寫在 `/etc/ledger-backup.env`，由 root 建立、權限 `640`、群組 `ledger`，還原檢查與 cron 讀同一份：

```bash
# /etc/ledger-backup.env
export LEDGER_DB=/srv/ledger/ledger.db BACKUP_DIR=/var/backups/ledger KEEP=7 MAX_DROP=50
export REMOTE=backup-ledger@nas:/srv/backup/ledger
export DRILL_DIR=/srv/ledger-drill MAX_AGE_HOURS=26
export BACKUP_HEARTBEAT_URL='<心跳服務給備份這一項的 ping 網址>'
export RESTORE_HEARTBEAT_URL='<心跳服務給還原檢查這一項的 ping 網址>'
```

- `LEDGER_DB`、`BACKUP_DIR`、`REMOTE`：資料庫、本機備份目錄與 NAS 上的目錄。`REMOTE` 寫成 `<使用者>@<主機>:<路徑>`，還原檢查從它拆出主機與路徑。
- `KEEP`：本機保留的份數。7 是這次取的值，每天一份時本機留一週，沒有比較其他值；本機的副本只用來在 NAS 連不上的那幾天補送，長期的保留交給 NAS（〈NAS 上的輪替：依份數保留與依修改時間刪除的差別〉）。
- `MAX_DROP`：這一份比上一份少掉超過幾筆時判成 `FAIL`。50 是這次取的值，前提是記帳資料平常只新增、一天裡只會刪掉記錯的幾筆；自己的資料一天會刪掉多少筆，取它的上限再加一點餘裕。
- `MAX_AGE_HOURS`、`DRILL_DIR`：還原檢查用，說明在〈每週的還原檢查：從 NAS 取回最新的一份，以應用程式的使用者查詢與寫入〉。
- 檔案權限 `640`、群組 `ledger`：設成這樣時，root 寫得進、`ledger` 群組讀得到、其他使用者讀不到。檔裡的心跳網址被別人拿到時，對方送得出假的心跳，排程停了也不會被通知。

```bash
#!/usr/bin/env bash
# ledger-backup.sh：用 SQLite 的 .backup 產生記帳資料庫的一致副本，驗證之後複製到另一台機器，
# 本機保留最近 KEEP 份，印一行 OK 或 FAIL。設定從環境變數讀（/etc/ledger-backup.env）。
set -euo pipefail
: "${LEDGER_DB:?}" "${BACKUP_DIR:?}" "${REMOTE:?}" "${KEEP:?}" "${MAX_DROP:?}"

fail() { echo "ledger-backup FAIL: $*"; exit 1; }

stamp=$(date -u +%Y%m%dT%H%M%SZ)
partial="$BACKUP_DIR/partial-$stamp.db"
out="$BACKUP_DIR/ledger-$stamp.db"

# -readonly：路徑打錯時回報開不了檔，不在那個路徑建一個空的資料庫
sqlite3 -readonly "$LEDGER_DB" ".backup '$partial'" || fail "backup of $LEDGER_DB"

# 檔案損壞到 integrity_check 自己出錯時 sqlite3 以非零結束，|| true 讓下一行印出那則錯誤
check=$(sqlite3 "$partial" "PRAGMA integrity_check;" 2>&1) || true
[ "$check" = ok ] || fail "integrity_check: $check"
rows=$(sqlite3 "$partial" "SELECT COUNT(*) FROM entries;") || fail "entries not readable in $partial"

# 跟上一份比筆數：一次少掉超過 MAX_DROP 筆時不輪替，留著舊的備份
prev=$(ls -1 "$BACKUP_DIR"/ledger-*.db 2>/dev/null | sort | tail -n 1 || true)
if [ -n "$prev" ]; then
  prev_rows=$(sqlite3 "$prev" "SELECT COUNT(*) FROM entries;")
  [ "$rows" -ge $((prev_rows - MAX_DROP)) ] ||
    fail "entries $prev_rows -> $rows (MAX_DROP=$MAX_DROP), kept $partial"
fi

mv "$partial" "$out"
# 本機留著的每一份都送：上一次沒送到的這一次補上，另一台機器已經有的 rsync 會略過
rsync -a --timeout=60 "$BACKUP_DIR"/ledger-*.db "$REMOTE/" || fail "copy to $REMOTE"

# 這一份驗證過、也送到另一台機器之後，才刪本機最舊的幾份
ls -1 "$BACKUP_DIR"/ledger-*.db | sort | head -n -"$KEEP" | while read -r old; do
  echo "ledger-backup: remove ${old:?}" >&2
  rm -- "${old:?}"
done
echo "ledger-backup OK: $out rows=$rows bytes=$(stat -c %s "$out")"
```

腳本的每一步各自擋下一種失敗，步驟的順序讓驗證沒過的副本不會被送出去，也不會讓舊的備份被輪替掉：

- **`.backup` 寫到 `partial-` 開頭的檔名**：`.backup` 經由 SQLite 的備份 API 產生一致的副本，應用程式在備份期間繼續寫入時，副本仍是同一個時間點的狀態（這次備份時寫入的服務一直在跑）；直接複製 WAL 模式的資料庫檔會漏掉還在 `-wal` 檔裡的寫入，原因在 [SQLite file lifecycle 與 backup boundary](/backend/01-database/vendors/sqlite/file-lifecycle-backup-boundary/) 的〈Backup boundary：複製檔案與取得一致 snapshot 是兩件事〉。驗證通過之前副本叫 `partial-`，後面找上一份、送到 NAS 與輪替都只認 `ledger-` 開頭的檔名，所以驗證沒過的副本不會被當成上一份、也不會被送出去。`.backup` 失敗或驗證沒過時 `partial-` 檔留在本機，查完原因之後手動刪掉；來源開不了時留下的是一個 0 位元組的 `partial-` 檔，因為 `sqlite3` 的 `.backup` 先建好目的檔才開來源（這一點以 macOS 的 SQLite 3.43.2 實跑，Debian 的 3.40.1 沒有驗）。
- **`-readonly`**：`sqlite3` 預設以讀寫模式開啟資料庫，檔案不存在時建出一個新的空資料庫；這個預設的效果是用 `sqlite3 <新檔名>` 就能建立新資料庫（從 SQLite 的 CLI 文件開頭以 `sqlite3 ex1.db` 建立 `ex1.db` 的示範推論，文件沒有說明這個預設值服務的情境）。備份腳本只讀來源，加上 `-readonly` 之後，來源路徑打錯時 `sqlite3` 回報開不了檔並以非零結束（〈備份腳本印出的 FAIL：路徑打錯、NAS 連不上、資料被大量刪除〉）。它不改變 `.backup` 的結果：這次對 WAL 模式的資料庫以 `-readonly` 備份，副本的筆數與日誌模式（journal mode，這裡是 WAL）跟不加時相同。
- **`integrity_check` 與 `entries` 的筆數**：`integrity_check` 確認副本的頁面結構完整；查 `entries` 確認副本裡有應用程式的表，因為一個空的資料庫也通過 `integrity_check`。
- **跟上一份比筆數**：記帳資料被誤刪了一大批時，`.backup` 照樣忠實地備份誤刪之後的資料，而本機只留 `KEEP` 份，誤刪之後連續備份 `KEEP` 天，誤刪之前的備份就全部輪替掉了。少掉超過 `MAX_DROP` 筆時腳本在輪替之前停下，舊的備份留著；確定是刻意刪除時，用 `MAX_DROP=<這次刪掉的筆數以上>` 手動跑一次，之後的備份照常比對。
- **送本機的全部備份，不只送這一份**：rsync 的 quick check 預設略過大小與修改時間都相同的檔案（rsync(1)），NAS 上已經有的不重傳（這次用 `rsync -ai --dry-run` 對照，沒有列出任何要傳的檔案）。略過的前提是 NAS 上那一份的修改時間跟本機相同：`-a` 包含 `-t`（保留修改時間），不帶 `-t` 時 NAS 上的檔案帶著傳輸當下的時間，quick check 每次都判成不同而重傳（rsync(1)，沒有實跑）。NAS 連不上的那一天，那一份只留在本機；下一次成功時它跟著被送出去，這次實測 NAS 停機那一次的備份，在 NAS 重新開機後的下一次備份補送到了 NAS。`rsync` 不帶 `--delete`，所以本機刪掉的舊備份不會連帶刪掉 NAS 上的。
- **`--timeout=60`**：傳輸中 60 秒沒有資料進出時 rsync 結束並以非零結束，預設是 0，也就是不逾時（rsync(1)，文件沒有說明這個預設值服務的情境）。不設時，連線還在而對方不再送資料的 rsync 不會自己結束，cron 隔天再啟動一支，兩支同時寫同一個目錄；對方整台消失時，要等 TCP keepalive 讓連線斷掉，Linux 預設約兩小時（從預設值推論，這次沒有實測傳輸卡住的情形）；60 秒是這次取的值，沒有比較其他值。
- **輪替排在最後**：只有驗證通過、也送到 NAS 之後才刪本機最舊的幾份。`head -n -"$KEEP"` 列出除了最後 `KEEP` 行以外的檔名，這是 GNU `head` 的寫法，macOS 的 `head` 回報 `illegal line count -- -7`（`KEEP=7` 時）；檔名的時間是 UTC、格式固定，所以字串排序就是時間順序。

以 root 安裝腳本與 env 檔，再以 `ledger` 手動跑一次：

```bash
install -m 755 ledger-backup.sh /usr/local/bin/
install -m 640 -g ledger ledger-backup.env /etc/ledger-backup.env
sudo -u ledger bash -c '. /etc/ledger-backup.env && /usr/local/bin/ledger-backup.sh'
# ledger-backup OK: /var/backups/ledger/ledger-20261208T101744Z.db rows=365 bytes=28672
```

`OK` 那一行的 `rows` 是副本的 `entries` 筆數，`bytes` 是副本的大小；記帳資料平常只新增時，兩者每天的變化幅度大致固定，某一天突然變小時，即使沒有超過 `MAX_DROP`，也值得打開那一份看一次。

## 備份腳本印出的 FAIL：路徑打錯、NAS 連不上、資料被大量刪除

備份腳本檢查的每一種失敗都印一行 `ledger-backup FAIL:`，讀 log 的人從後面接的訊息看得出是哪一步失敗。腳本沒有加 `|| fail` 的指令（讀上一份的筆數、`mv`、輪替、`stat`）失敗時，`set -e` 讓腳本直接結束、不印 `FAIL`，這時由 cron 那一行括號外的 `|| echo` 寄出一行（〈cron 的 PATH、失敗的信與心跳〉）。下面是這次在記帳主機實際製造出來的幾種。

**來源路徑打錯**：用不加 `-readonly`、也不查 `entries` 的寫法時，路徑打錯了每一步仍然成功結束。這次把 `ledger.db` 打成 `ledgr.db`：

```bash
sqlite3 /srv/ledger/ledgr.db ".backup '/tmp/exp1/typo-backup.db'"; echo "exit=$?"
# exit=0
sqlite3 /tmp/exp1/typo-backup.db "PRAGMA integrity_check;"
# ok
ls -la /srv/ledger/ledgr.db
# -rw-r--r-- 1 ledger ledger 0 Dec  8 18:15 /srv/ledger/ledgr.db
```

`sqlite3` 在打錯的路徑建了一個 0 位元組的檔，`.backup` 把這個空資料庫備份成一個 4096 位元組的副本，`integrity_check` 回 `ok`；只檢查結束狀態（exit status）與 `integrity_check` 的腳本，從此每天印 `OK`，而備份裡沒有任何資料。`ledger-backup.sh` 對一個不存在的路徑（這次打成 `ledgr2.db`，因為 `ledgr.db` 已經被上面那條指令建出來了）印出：

```text
Error: unable to open database "/srv/ledger/ledgr2.db": unable to open database file
ledger-backup FAIL: backup of /srv/ledger/ledgr2.db
```

路徑上已經有一個先前留下的 0 位元組檔時，`sqlite3 -readonly` 照樣開得了它（0 位元組的檔是合法的空資料庫），擋下它的是查 `entries` 那一步：

```text
Error: in prepare, no such table: entries
ledger-backup FAIL: entries not readable in /var/backups/ledger/partial-20261208T101800Z.db
```

**NAS 連不上**：這次把 NAS 關機再跑，兩次分別在約 22 秒與 14 秒之後 ssh 放棄連線；秒數依網路與 ssh 的連線逾時（`ConnectTimeout`，預設由作業系統的 TCP 連線逾時決定）而變：

```text
ssh: connect to host nas port 22: No route to host
rsync: connection unexpectedly closed (0 bytes received so far) [sender]
rsync error: unexplained error (code 255) at io.c(285) [sender=3.5.0]
ledger-backup FAIL: copy to backup-ledger@nas:/srv/backup/ledger
```

這一份已經改名成 `ledger-` 開頭、留在本機，下一次 NAS 連得上時跟著送出去。本機的輪替沒有執行，所以 NAS 連不上的天數超過 `KEEP` 時，本機的備份會多於 `KEEP` 份，直到下一次成功。

**資料被大量刪除**：這次在正式資料庫刪掉 2026-11-01 以前的 182 筆，下一次備份印出：

```text
ledger-backup FAIL: entries 395 -> 219 (MAX_DROP=50), kept /var/backups/ledger/partial-20261208T101858Z.db
```

本機的筆數檢查與 NAS 上較長的保留，是誤刪時兩道獨立的保護。在同樣的情形下把 `MAX_DROP` 調大到不會觸發、`KEEP=3`，連跑三次之後，本機留下的三份都是刪除之後的資料（219、220、221 筆），刪除之前的四份被輪替掉了；這時 NAS 上還有刪除之前的副本（最後一份 395 筆），因為本機的輪替不刪 NAS 上的檔案。筆數檢查讓本機的備份停在誤刪之前；刪掉的筆數不到 `MAX_DROP`、或有人用調大的 `MAX_DROP` 跑過而筆數檢查沒有擋下時，NAS 保留的份數比本機多，更早的副本還在 NAS 上。

## NAS 上的輪替：依份數保留與依修改時間刪除的差別

NAS 上的備份由 NAS 自己的排程輪替，保留最新的 60 份，裝在 `backup-ledger` 的 crontab：

```text
30 4 * * *  ls -1 /srv/backup/ledger/ledger-*.db | sort | head -n -60 | xargs -r rm --
```

60 份是每天一份時的兩個月，這次取的值。保留的份數換算成天數，要長過從資料出錯到發現出錯的時間：誤刪的一筆要等到月底對帳才發現時，保留不到一個月就找不回誤刪之前的那一份。這次把 60 換成 5 手動跑過一次（帶 `rm -v`），刪掉的是最舊的兩份；排程那一行沒有實跑。

改成依修改時間刪除（`find … -mtime +60 -delete`）時，備份排程停掉之後 NAS 上的備份會全部被刪掉：記帳主機的排程停了，NAS 上不再出現新的檔案，原有的每一份都會在某一天超過 60 天。這次把三份檔案的修改時間改成 9 月 20 日到 29 日，在 12 月 8 日跑 `find /home/backup-ledger/age-test -name 'ledger-*.db' -mtime +60`，三份全部被選中。依份數保留時，不論多久沒有新的備份，最新的 60 份都留著；備份排程停了這件事，交給還原檢查的備份年齡（〈每週的還原檢查：從 NAS 取回最新的一份，以應用程式的使用者查詢與寫入〉）與心跳（〈cron 的 PATH、失敗的信與心跳〉）發現。

## 每週的還原檢查：從 NAS 取回最新的一份，以應用程式的使用者查詢與寫入

`ledger-restore-check.sh` 取的是 NAS 上的副本，不是本機的：記帳主機壞掉時能用的只有 NAS 上那一份，所以要驗的是它。它把最新的一份放進隔離的 `DRILL_DIR`，跑應用程式的查詢與一筆寫入；換機搬遷演練那一篇驗收時看的 `integrity_check` 與 journal mode，以及它在 UID 那一節做的寫入測試，都收進了這支腳本：

```bash
#!/usr/bin/env bash
# ledger-restore-check.sh：從另一台機器取回最新的一份備份，放進隔離的目錄，
# 以應用程式的使用者跑應用程式的查詢與一筆寫入，印一行 OK 或 FAIL。
set -euo pipefail
: "${REMOTE:?}" "${DRILL_DIR:?}" "${MAX_AGE_HOURS:?}"

fail() { echo "ledger-restore-check FAIL: $*"; exit 1; }

[ "$(id -u)" != 0 ] || fail "run as the application's user, not root"

host=${REMOTE%%:*}
dir=${REMOTE#*:}
latest=$(ssh "$host" "ls -1 $dir/ledger-*.db | sort | tail -n 1") || fail "list $REMOTE"
[ -n "$latest" ] || fail "no backup in $REMOTE"

# 檔名裡的時間：備份的排程停了，最新的一份就越來越舊
stamp=$(basename "$latest" .db)
stamp=${stamp#ledger-}
taken=$(date -u -d "${stamp:0:4}-${stamp:4:2}-${stamp:6:2} ${stamp:9:2}:${stamp:11:2}:${stamp:13:2}" +%s)
age_h=$(( ($(date -u +%s) - taken) / 3600 ))
[ "$age_h" -le "$MAX_AGE_HOURS" ] || fail "latest backup $latest is ${age_h}h old"

target="$DRILL_DIR/ledger.db"
rm -f -- "${target:?}" "${target:?}-wal" "${target:?}-shm"
rsync -a --timeout=60 "$host:$latest" "$target" || fail "fetch $latest"

# 檔案損壞到 integrity_check 自己出錯時 sqlite3 以非零結束，|| true 讓下一行印出那則錯誤
check=$(sqlite3 "$target" "PRAGMA integrity_check;" 2>&1) || true
[ "$check" = ok ] || fail "integrity_check: $check"
# 應用程式的查詢：每個月各分類的支出
months=$(sqlite3 "$target" "SELECT COUNT(*) FROM (SELECT strftime('%Y-%m', spent_on), category_id, SUM(amount_cents) FROM entries GROUP BY 1, 2);") ||
  fail "monthly totals query"
# 寫入一筆：檔案或目錄不屬於這個使用者時，這裡回 attempt to write a readonly database
sqlite3 "$target" "INSERT INTO entries(category_id, amount_cents, spent_on, note) VALUES (1, 1, date('now'), 'restore-check');" ||
  fail "write to $target"
info=$(sqlite3 "$target" "SELECT 'user_version=' || user_version FROM pragma_user_version; PRAGMA journal_mode;" | paste -sd' ')
echo "ledger-restore-check OK: $latest age=${age_h}h groups=$months $info"
```

- **以應用程式的使用者執行**：真正還原時，放回資料目錄的檔案要屬於應用程式的使用者，SQLite 寫入時還要在同一個目錄建 `-wal` 與 `-shm` 檔。換機搬遷演練那一篇實測過，還原工具以 root 執行時檔案屬於 root，應用程式的第一筆寫入回 `attempt to write a readonly database (8)`（[SQLite 換機搬遷演練：Litestream restore、UID 對齊與停用舊主機的複製](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/) 的〈還原出來的檔案擁有者與應用程式容器的 UID〉）。這次在記帳主機上以 root 把一份備份複製進 `DRILL_DIR`，`ledger` 寫入時回同一個錯誤。root 寫得進任何檔案，以 root 跑還原檢查時寫入那一步一定通過，驗不到這件事，所以腳本開頭拒絕以 root 執行。
- **備份的年齡**：檔名裡的 UTC 時間換算成距今幾小時，超過 `MAX_AGE_HOURS` 時判成 `FAIL`。26 小時是每天一次的間隔加上兩小時的餘裕，涵蓋備份那一天執行得比較晚的情形；排程改成每 12 小時一次時改成 14。`date -d` 是 GNU `date` 的寫法。
- **應用程式的查詢與寫入**：每個月各分類的支出是記帳應用程式的主要查詢；`groups` 是那條查詢的結果分成幾組（月份與分類的組合），變成 0 代表副本裡沒有資料。寫入的那一筆只寫進隔離目錄裡的副本。
- **跟記帳的 schema 綁在一起的位置**：換成自己的應用程式時，下列幾處一起改。備份腳本比筆數用的 `entries`；還原檢查的主要查詢，換成自己應用程式最常用的那一條；寫入測試的 `INSERT`，換成自己應用程式一筆合法的寫入（寫成違反 `NOT NULL` 這類約束的一筆時，這一步回的是約束的錯誤，不是權限的錯誤；`sqlite3` 預設不檢查外鍵，所以 `category_id` 指到不存在的分類時這一筆照樣寫得進去）；Litestream 版比較的 `MAX(id)`，換成只增不減的欄位。
- **`OK` 那一行的 `user_version` 與 journal mode**：`user_version` 要等於應用程式目前的 schema 版本，或是應用程式啟動時會自己 migration 上來的舊版本；`.backup` 的副本保留來源的 WAL 模式，這次的副本印 `wal`；副本的 journal mode 跟正式資料庫不同時（這次另外用 `VACUUM INTO` 產生的副本是 `delete`），應用程式在還原之後的讀寫並行行為會跟著改變。

還原檢查從記帳主機執行，驗的是 NAS 上的副本能不能還原；記帳主機整台壞掉時，`ledger` 的 ssh 金鑰也一起不見了，新主機要從 NAS 取檔，得用 NAS 自己的登入方式，這條路徑腳本沒有驗。

以 root 安裝之後，同樣以 `ledger` 手動跑一次（這之前備份腳本又跑過，所以取回的最新一份是 `101745Z` 那一份，不是上面印出的 `101744Z`）：

```bash
install -m 755 ledger-restore-check.sh /usr/local/bin/
sudo -u ledger bash -c '. /etc/ledger-backup.env && /usr/local/bin/ledger-restore-check.sh'
# ledger-restore-check OK: /srv/backup/ledger/ledger-20261208T101745Z.db age=0h groups=12 user_version=3 wal
```

## 還原檢查印出的 FAIL：備份排程停了、NAS 上的副本損壞、以 root 執行

還原檢查偵測得到兩種備份腳本偵測不到的失敗：備份腳本沒有執行時什麼都不會印，NAS 上的檔案在送達之後損壞時，備份腳本也不會再讀它。這次在 NAS 上另外建了兩個目錄，把 `REMOTE` 指過去重現這兩種情形。

**備份排程停了**：目錄裡只有一份 12 月 1 日的備份，12 月 8 日跑還原檢查：

```text
ledger-restore-check FAIL: latest backup /srv/backup/ledger-stale/ledger-20261201T021500Z.db is 176h old
```

**NAS 上最新的一份損壞**：把最新的一份截成前 16384 位元組，代表寫到一半或磁碟損壞的檔案：

```text
ledger-restore-check FAIL: integrity_check: Error: in prepare, database disk image is malformed (11)
```

這一種的 `integrity_check` 本身執行失敗，`sqlite3` 以結束狀態 11 結束。`set -e` 底下，命令替換（command substitution）裡的指令以非零結束時，腳本在那一行就結束，不會執行到印 `FAIL` 的下一行，log 裡只剩 `sqlite3` 的錯誤訊息（這次沒加 `|| true` 的版本實跑時就是這樣，結束狀態 11、沒有 `FAIL` 那一行）；所以這一步寫成 `2>&1` 加 `|| true`，把錯誤訊息收進 `check`，由下一行印成 `FAIL`。備份腳本的同一步也照這樣寫。

**以 root 執行**：

```text
ledger-restore-check FAIL: run as the application's user, not root
```

## 已經用 Litestream 複製的資料庫：還原檢查改從 replica 還原

資料庫已經由 Litestream 持續複製時，還原的來源是 Litestream 的 replica，還原檢查要驗的也是它；Litestream 的持續複製跟 read replica、failover 的差別在 [SQLite Litestream / LiteFS Replication](/backend/01-database/vendors/sqlite/litestream-litefs-replication/)。這次讓 Litestream 經由 SFTP 複製到同一台 NAS：NAS 已經開著 ssh，不必另外架服務。Litestream 也接受 S3 相容的物件儲存與本機路徑這些 replica 類型（[Litestream 的設定文件](https://litestream.io/reference/config/)），換成物件儲存時 replica 放在另一個地點，付出的是儲存與請求的費用，存取憑證的交付方式在 [SQLite 換機搬遷演練](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/) 的〈實驗的形狀：兩個 Compose 專案代表兩台主機〉；這次沒有實跑其他類型。replica 放在 `/srv/backup/ledger-litestream`（先以 root 在 NAS 建好、擁有者是 `backup-ledger`）。`/etc/litestream.yml` 的權限同樣是 `640`、群組 `ledger`：

```yaml
dbs:
  - path: /srv/ledger/ledger.db
    replica:
      type: sftp
      host: nas:22
      user: backup-ledger
      key-path: /home/ledger/.ssh/id_ed25519
      host-key: ecdsa-sha2-nistp256 <記帳主機上 ssh-keyscan nas 印出的 ecdsa-sha2-nistp256 那一行的金鑰>
      path: /srv/backup/ledger-litestream
```

`host-key` 是 Litestream 用來確認連上的是這台 NAS 的 host key；不設時 Litestream 不驗證 host key（[Litestream 的設定文件](https://litestream.io/reference/config/) 的 SFTP replica 一節，文件沒有說明這個預設值服務的情境），連到冒充 NAS 的主機時也會照常把資料送過去，所以這裡設定它。v0.5.17 的原始碼在沒設 `host-key` 時改用不檢查主機金鑰的設定，並以 warn 等級記一行 `sftp host key not verified`（`sftp/replica_client.go`），Litestream 的 log 出現這一行，就代表 `host-key` 沒設。NAS 用 Debian 12 的 OpenSSH，`ssh-keyscan nas` 列出 ecdsa、ed25519 與 rsa 三把 host key；`host-key` 填 ed25519 那一把時，Litestream 0.5.17 啟動失敗：

```text
Error: cannot open store: initialize replica client for "/srv/ledger/ledger.db": ssh: handshake failed: ssh: host key mismatch
```

換成 `ecdsa-sha2-nistp256` 那一把之後連上，Litestream 的 log 出現 `snapshot complete`。設定文件的欄位說明舉的例子是 `ssh-ed25519`，而 Litestream 的 SFTP 用戶端只比對填進去的那一把，沒有指定要伺服器交出哪一種；它用的 Go `golang.org/x/crypto`（v0.52.0）預設的主機金鑰演算法順序把 ecdsa 排在 ed25519 之前（`ssh/common.go` 的 `defaultHostKeyAlgos`），所以伺服器同時有兩把時交出的是 ecdsa 那一把（從原始碼推論，跟這次的實測一致）。換一台 NAS 時，`host-key` 填哪一把用啟動時的 log 確認：出現 `snapshot complete` 代表連上了，出現 `host key mismatch` 就換另一把。

`key-path` 用的是 `ledger` 的金鑰，所以 Litestream 以 `ledger` 執行；這次用 `systemd-run --uid=ledger --unit=litestream /usr/local/bin/litestream replicate -config /etc/litestream.yml` 啟動，執行檔是從 `litestream/litestream:0.5.17` 映像取出的。常駐的寫法照 [Litestream 的 Linux 安裝文件](https://litestream.io/install/linux/) 的〈Installing as a service〉裝成 systemd 服務，服務的使用者設成 `ledger`；這次沒有實跑那種安裝。

Litestream 版的還原檢查 `ledger-litestream-check.sh` 改用 `litestream restore` 從 replica 取得副本，並把備份年齡的檢查換成 replica 是否追上了正式資料庫，其餘的驗收跟 `ledger-restore-check.sh` 相同。腳本先記下正式資料庫目前最大的 `id`，等 `REPLICA_WAIT` 秒之後才還原，還原出來的最大 `id` 比記下的小，就代表 replica 停在記下那一刻之前。`litestream restore` 在輸出路徑已經有檔案時拒絕還原，所以腳本先刪掉 `DRILL_DIR` 裡上一次的副本；這個行為與 `-if-db-not-exists`、`-force` 兩個旗標在 [SQLite 換機搬遷演練](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/) 的〈新主機：從 replica 還原〉：

```bash
#!/usr/bin/env bash
# ledger-litestream-check.sh：從 Litestream 的 replica 還原到隔離的目錄，
# 確認 replica 追上了正式資料庫，再跑應用程式的查詢與一筆寫入，印一行 OK 或 FAIL。
set -euo pipefail
: "${LEDGER_DB:?}" "${DRILL_DIR:?}" "${LITESTREAM_CONFIG:?}" "${REPLICA_WAIT:?}"

fail() { echo "ledger-litestream-check FAIL: $*"; exit 1; }

[ "$(id -u)" != 0 ] || fail "run as the application's user, not root"

# 先記下正式資料庫目前最大的 id，等超過 sync-interval 之後再還原
src_max=$(sqlite3 -readonly "$LEDGER_DB" "SELECT COALESCE(MAX(id), 0) FROM entries;") ||
  fail "read $LEDGER_DB"
sleep "$REPLICA_WAIT"

target="$DRILL_DIR/ledger.db"
rm -f -- "${target:?}" "${target:?}-wal" "${target:?}-shm"
litestream restore -config "$LITESTREAM_CONFIG" -o "$target" "$LEDGER_DB" ||
  fail "litestream restore"

check=$(sqlite3 "$target" "PRAGMA integrity_check;" 2>&1) || true
[ "$check" = ok ] || fail "integrity_check: $check"
got_max=$(sqlite3 "$target" "SELECT COALESCE(MAX(id), 0) FROM entries;") || fail "entries not readable"
# Litestream 停了或連不到 replica 時，replica 停在停下的那一刻，還原出來的會比剛才記下的舊
[ "$got_max" -ge "$src_max" ] || fail "replica behind: restored max id $got_max < $src_max"
months=$(sqlite3 "$target" "SELECT COUNT(*) FROM (SELECT strftime('%Y-%m', spent_on), category_id, SUM(amount_cents) FROM entries GROUP BY 1, 2);") ||
  fail "monthly totals query"
sqlite3 "$target" "INSERT INTO entries(category_id, amount_cents, spent_on, note) VALUES (1, 1, date('now'), 'restore-check');" ||
  fail "write to $target"
info=$(sqlite3 "$target" "SELECT 'user_version=' || user_version FROM pragma_user_version; PRAGMA journal_mode;" | paste -sd' ')
echo "ledger-litestream-check OK: max id $got_max >= $src_max groups=$months $info"
```

env 檔多兩個變數：`export LITESTREAM_CONFIG=/etc/litestream.yml REPLICA_WAIT=10`。`REPLICA_WAIT` 要比 Litestream 的 `sync-interval` 長，Litestream 0.5.17 的 `sync-interval` 預設是 1 秒，10 秒是這次取的值，留了幾次同步的餘裕。腳本比較最大 `id`、不比較時間，因為記帳資料可能好幾天沒有新的一筆：這段期間 replica 跟正式資料庫一樣停在同一個 `id`，檢查照樣通過，而這時確實沒有遺失任何資料。

這次正常執行時印 `ledger-litestream-check OK: max id 466 >= 461 groups=6 user_version=3 wal`，耗時 10.1 秒，幾乎全花在 `REPLICA_WAIT`。接著用 `systemctl stop litestream` 停掉複製、應用程式繼續寫入，再跑一次：

```text
ledger-litestream-check FAIL: replica behind: restored max id 466 < 469
```

同一個時候 `litestream status -config /etc/litestream.yml` 仍然印 `ok`，資料庫路徑與狀態以外的兩欄是本機的 `local txid` 與 `wal size`。`status` 只讀本機的資料，不連 Litestream 的常駐程序也不連 replica，它自己的說明寫著要看 replica 的同步狀態得看常駐程序的診斷或 log（`litestream status -h`），所以 Litestream 的程序沒有在跑時它照樣印 `ok`。`status` 的輸出在複製進行中與停止時相同，要判斷複製是否還在進行，得看還原出來的資料。

## cron 的 PATH、失敗的信與心跳

備份腳本與還原檢查都裝在 `ledger` 的 crontab：備份檔的擁有者因此跟應用程式相同，`ledger` 的 ssh 金鑰也只有 `ledger` 讀得到。每天 02:15 備份、每週日 03:45 還原檢查，這兩個時間是這次假設的離峰時段：

```text
PATH=/usr/local/bin:/usr/bin:/bin
MAILTO=<收失敗通知的信箱>
15 2 * * *  ( . /etc/ledger-backup.env && /usr/local/bin/ledger-backup.sh && touch "$BACKUP_DIR/last-ok" && curl -fsS -m 10 "$BACKUP_HEARTBEAT_URL" ) >>/var/log/ledger/backup.log 2>&1 || echo "ledger-backup FAIL: see /var/log/ledger/backup.log"
45 3 * * 0  ( . /etc/ledger-backup.env && /usr/local/bin/ledger-restore-check.sh && curl -fsS -m 10 "$RESTORE_HEARTBEAT_URL" ) >>/var/log/ledger/restore-check.log 2>&1 || echo "ledger-restore-check FAIL: see /var/log/ledger/restore-check.log"
```

資料庫用 Litestream 複製時，還原檢查那一行的 `ledger-restore-check.sh` 換成 `ledger-litestream-check.sh`。log 的目錄要先以 root 建好、擁有者是 `ledger`（`install -d -o ledger -g ledger -m 750 /var/log/ledger`）。這次把備份那一行的時間欄改成 `* * * * *` 在記帳主機實跑過，心跳網址指向 NAS 上一個代表心跳服務的 HTTP 端點；Litestream 版的那一行也照同樣的方式實跑過。兩行的實際時間欄與 `.backup` 版的還原檢查那一行沒有在 cron 底下實跑。

- **`PATH`**：Debian 12 的 cron 交給工作的 `PATH` 是 `/usr/bin:/bin`（這次從 cron 寄出的信的 `X-Cron-Env` 讀到；crontab(5) 沒有寫 `PATH` 的預設值，也沒有說明它服務的情境）。裝在 `/usr/local/bin` 的 `litestream` 不在裡面，這次沒加 `PATH` 那一行時，Litestream 版的還原檢查印出 `litestream: command not found` 與 `ledger-litestream-check FAIL: litestream restore`；加上之後印 `OK`。手動以 `sudo -u ledger bash -c …` 執行時，`PATH` 是 sudo 的 `secure_path`（Debian 12 的 sudo 套件附的 `/etc/sudoers` 設成含 `/usr/local/bin` 的一串），所以這個差別手動跑看不到。
- **失敗的信**：括號裡整串指令的輸出都寫進 log，括號以非零結束時 `||` 之後的 `echo` 印出一行，cron 把工作印到 stdout 與 stderr 的輸出寄給 `MAILTO`（不設時寄給 crontab 的擁有者，crontab(5)；文件沒有說明這個預設值服務的情境，效果是信留在這台主機的 `ledger` 信箱，有人登入這台主機才讀得到，所以這裡設成收得到通知的信箱）。所以只有失敗時會寄信：這次成功的那一分鐘沒有信，心跳端點停掉的下一分鐘，`ledger` 的本機信箱收到一封，內文只有 `ledger-backup FAIL: see /var/log/ledger/backup.log`。這次的信由 Debian 裝 cron 時一起裝的 exim4 投遞到本機信箱；寄到外部信箱要另外設定主機的寄信，這次沒有實跑；寄信的設定與推播到手機的做法在 [服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/) 的〈第二層：推去哪裡（關鍵是能離開這台機器）〉，改用 systemd timer 排程時以 `OnFailure=` 通知的寫法在同一篇的〈第一層：systemd 原生 `OnFailure` 鉤子（不裝額外服務）〉。
- **心跳**：備份與還原檢查都 `OK` 之後，各自向記帳主機以外的心跳服務送一次訊號，心跳服務在週期加寬限（grace period）之內沒收到就通知；這是 Dead Man's Switch（心跳監看），用來發現 cron 本身停掉、主機整台關機這類腳本沒有執行、因此不會印 `FAIL` 的情形。備份那一項的週期設 1 天，還原檢查那一項設 7 天，寬限依心跳服務的設法另設；這次的心跳端點是 NAS 上一個代表心跳服務的 HTTP 端點，沒有週期與寬限可設。`curl` 預設在伺服器回 404 或 500 時仍以 0 結束；加上 `-f` 時，`curl` 遇到這類回應以非零結束，心跳網址的路徑打錯（伺服器回 404）時這一行才會寄信。加上 `-m 10` 時，心跳服務沒有回應的話 `curl` 在 10 秒內放棄，不卡住 cron。`-sS` 只改變輸出，`curl` 不印進度、只印錯誤（curl(1)）。這次心跳端點停掉時，log 的最後一行是 `curl: (7) Failed to connect to nas port 8080`，前一行是備份的 `OK`：備份本身成功，信是 `curl` 送不出心跳而寄出的。心跳服務的挑選與週期、寬限的設法在 [第三方心跳監看與外部探測服務：挑選條件、healthchecks 的 ping 與 /fail、Alertmanager 的接法與演練](/backend/04-observability/vendors/prometheus/external-heartbeat-and-probe-services/) 的〈心跳監看服務的挑選條件〉與〈healthchecks 的 ping 網址、週期、寬限與 /fail〉；在主機本機用 `last-ok` 的修改時間檢查排程有沒有停的寫法，以及用 `-mmin` 而不用 `-mtime` 的理由（`-mtime` 把時間差換算成天數時，macOS 與 GNU 的進位方式不同），在 [PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade](/backend/01-database/vendors/postgresql/hands-on/scheduled-restore-and-upgrade-rehearsal/) 的〈每週排程還原演練與升級預演：失敗的通知與排程停掉的偵測〉，同樣的寫法套在 `$BACKUP_DIR/last-ok` 上，間隔換成每天一次。

## 備份腳本與還原檢查降低與帶進的成本

[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的每一個成本面向上，備份腳本與還原檢查降低或帶進的項目如下：

| 成本面向       | 每日備份與每週還原檢查帶來的變化                                                                                                                                                                                                                                                                                                                                             |
| -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 重複與遺忘成本 | 降低與帶進都有。降低：每天的備份不再靠人記得做；還原的步驟寫在還原檢查裡，每週實際執行一次，需要還原時照它的步驟把副本放回資料目錄。帶進：腳本自己要維護，用到的 GNU `head`、`date`、`stat` 與 `paste` 換到 macOS 或 BSD 就要改寫，Litestream 換版本時設定的欄位可能改變；每週的 `FAIL` 讓這些失效在平時就被發現，修腳本的工時仍然存在                                       |
| 可見性成本     | 降低：來源路徑打錯、NAS 連不上、資料被大量刪除、備份排程停了、NAS 上的副本損壞、Litestream 停止複製，原本要到還原那一天才看得到，現在各自印一行 `FAIL` 寄出，排程整個停掉時由心跳服務通知；`litestream status` 在 Litestream 停掉時仍印 `ok`，複製是否還在進行只能從還原檢查看出。帶進：`FAIL` 的信要有人讀，驗證沒過的 `partial-` 檔要有人查完再刪                          |
| 知識成本       | 降低與帶進都有。降低：`.backup` 的路徑打錯會建出空資料庫、本機輪替會把誤刪之後的備份輪替進來、cron 的 `PATH` 比手動以 sudo 執行時少、Litestream 的 `host-key` 要填哪一把，這些寫在腳本的註解與這篇的說明裡。帶進：讀懂腳本要懂 `set -e` 遇到命令替換失敗時的行為、cron 寄信的條件與 ssh 金鑰的權限                                                                           |
| 資源成本       | 帶進：本機留 `KEEP` 份、NAS 留 60 份資料庫大小的副本，`DRILL_DIR` 留一份還原出來的副本；用 Litestream 時另外有一個常駐的程序與 NAS 上的 replica                                                                                                                                                                                                                              |
| 財務成本       | 不適用：備份送到既有的 NAS，沒有新的帳單；送到雲端的物件儲存時，儲存量與請求數的費用要算進來，這篇沒有涵蓋                                                                                                                                                                                                                                                                   |
| 等待成本       | 不適用：備份腳本與還原檢查在離峰時段由 cron 執行，沒有人要等它的結果才能繼續工作，結果在收到信或查看 log 時讀                                                                                                                                                                                                                                                                |
| 協作成本       | 不適用：這篇的記帳資料由一個人寫入、腳本也由同一個人維護；資料庫有其他人在寫、或 NAS 由別人管理時，`MAX_DROP` 的值與 NAS 上 `backup-ledger` 的權限要跟他們講好                                                                                                                                                                                                               |
| 故障面與責任   | 降低與帶進都有。降低：每週從 NAS 還原過一次，記帳主機壞掉時能還原到前一天的那一份已經驗證過，`MAX_DROP` 讓誤刪之前的備份不被輪替掉。帶進：`ledger` 的 ssh 金鑰能以 `backup-ledger` 登入 NAS，記帳主機被入侵時，入侵者也能刪掉 NAS 上的備份；NAS 上的每一份都是完整的記帳資料，NAS 的存取權限與磁碟加密要算進來；Litestream 的 `host-key` 沒設時，資料可能送到冒充 NAS 的主機 |

整理起來，備份腳本與還原檢查降低的是可見性成本，重複與遺忘成本、知識成本與故障面與責任則是降低與帶進都有，帶進的是資源成本。

## 未涵蓋的範圍：附件、加密、限制 NAS 上的權限、雲端的物件儲存與大型資料庫

- **附件資料夾**：應用程式把附件存成檔案、資料庫只記路徑時，`.backup` 與 Litestream 都只複製資料庫，附件要另外備份，還原之後要比對資料庫裡的路徑與實際存在的檔案。
- **加密備份**：NAS 上的副本是明文的 SQLite 檔。用 restic 這類加密備份工具時，密碼與金鑰的保管在 [7.45 加密備份的密碼、key 檔與主金鑰：換密碼與換主金鑰的差別、密碼外洩與遺失的處置，以 restic 為例](/backend/07-security-data-protection/backup-encryption-password-and-master-key/)；sidecar 容器裡 restic 密碼的實際操作在 [restic sidecar 容器的密碼操作：啟動腳本依 exit code 判斷、換密碼、外洩後搬到新 repository 與唯讀還原演練](/backend/07-security-data-protection/hands-on/restic-sidecar-password-operations/)。
- **限制記帳主機在 NAS 上能做的事**：這次 `backup-ledger` 有完整的 shell，記帳主機被入侵時，入侵者能刪掉或覆寫 NAS 上的備份。只擋刪除擋不住覆寫：寫得進同名檔案的權限，用垃圾內容覆寫既有的備份，效果等同刪除。記帳主機只送出備份而 NAS 拉取（`authorized_keys` 的 `command=` 搭配 rsync 附的 `rrsync`）、以 append-only 的備份伺服器接收推送，這些做法各擋下什麼、付出什麼，在 [7.43 兩個網路之間的連線安全](/backend/07-security-data-protection/cross-network-connection-security/) 的〈雲端對雲端與異地備份：沒有共用私網時的接法〉；這幾種在記帳主機與 NAS 上這次都沒有實跑。
- **備份送到雲端的物件儲存**：Litestream 的 replica 放 S3 相容儲存時的設定與憑證的交付方式在 [SQLite 換機搬遷演練](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/) 的〈實驗的形狀：兩個 Compose 專案代表兩台主機〉，存取憑證外洩之後備份被覆寫的推演在 7.43 的同一段；儲存量與請求數的費用這篇沒有涵蓋。
- **大型資料庫**：這次的資料庫只有 28 到 40 KB，備份腳本一次 0.28 秒、還原檢查一次 0.37 秒；`.backup` 期間應用程式持續寫入時備份會花多久、`integrity_check` 對大檔案要跑多久，要拿自己的資料量量一次。
