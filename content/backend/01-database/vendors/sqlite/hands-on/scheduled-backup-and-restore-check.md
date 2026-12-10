---
title: "SQLite 的每日備份與每週還原檢查寫成排程腳本：備份的驗證、送到另一台機器與輪替，以及從 Litestream replica 還原"
date: 2026-12-08
slug: "scheduled-backup-and-restore-check"
description: "SQLite 資料庫的備份每天要做、還原久久才做一次，要把兩者寫成排程執行的腳本，在來源路徑打錯、另一台機器連不上、誤刪之後的舊備份被輪替掉、備份排程停掉、副本損壞或 Litestream 停止複製時，於需要還原之前收到 cron 寄出的信，並想知道這些腳本降低與帶進哪些成本時回來讀"
tags: ["backend", "database", "sqlite", "hands-on", "backup", "litestream", "cron", "cost"]
---

**事件說明**：2026-12-08 在 macOS 的 OrbStack 2.2.5 上，以兩台 Debian 12（bookworm，arm64）虛擬機實測：一台是跑記帳應用程式的主機，一台代表 NAS。SQLite CLI 是 Debian 套件的 3.40.1，rsync 是 3.5.0，Litestream 是 v0.5.17。2026-12-09 在同樣的環境重建兩台虛擬機，照本篇的步驟重跑實驗環境的建立、Litestream 的下載與設定，以及兩支還原檢查並存的排程。

這篇把個人記帳這類 SQLite 資料庫的備份與還原寫成排程執行的腳本，起點是「記帳資料要能還原到昨天」這個需求。內容依序是：

- 每天的備份與久久一次的還原，成本各自來自哪裡：備份的成本來自次數、漏做不留紀錄；還原的成本來自步驟要重查、備份能不能還原要到需要時才知道。
- 實驗環境：記帳主機、NAS 與記帳資料庫。
- 每天執行的備份腳本 `ledger-backup.sh`：用 `.backup` 產生副本、驗證副本、送到另一台機器、本機只留最近幾份，以及來源路徑打錯、NAS 連不上、資料被大量刪除時它印出的 `FAIL`。
- NAS 上的備份依份數輪替（rotation）、不依修改時間輪替的理由。
- 每週執行的還原檢查腳本 `ledger-restore-check.sh`：從 NAS 取回最新的一份，以應用程式的使用者跑查詢與寫入，以及備份排程停了、NAS 上的副本損壞、以 root 執行時它印出的 `FAIL`。
- 已經用 Litestream 持續複製的資料庫，另加一支從 replica（Litestream 持續送出資料庫變更的那一份複本）還原的還原檢查 `ledger-litestream-check.sh`，跟上一項的 `ledger-restore-check.sh`（下文稱 `.backup` 版）並存的理由，Litestream 停止複製時它印出的結果，以及更早發現複製停掉的做法（Litestream 自己的 `heartbeat-url` 心跳、systemd 的 `OnFailure=`）。
- 備份腳本與兩支還原檢查裝進 [cron](/devops/infra/knowledge-cards/cron/) 時：裝在哪個使用者的 crontab、Litestream 版在 cron 底下找不到 `litestream` 的實測與 `PATH` 那一行、只在失敗時寄一行的信與 `MAILTO`、兩支還原檢查在 crontab 裡錯開時間與分開 log 的理由，以及備份與兩種還原檢查各自的心跳（heartbeat）。
- 備份腳本與還原檢查在重複與遺忘、可見性、知識、資源與故障面上降低與增加的成本。

手動做一次備份與隔離還原的步驟在 [SQLite Backup Restore Drill](/backend/01-database/vendors/sqlite/hands-on/backup-restore-drill/)，本篇把它們寫進腳本；把資料庫從舊主機搬到新主機、從 Litestream replica 還原與 UID 對齊在 [SQLite 換機搬遷演練：Litestream restore、UID 對齊與停用舊主機的複製](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/)，那一篇驗收還原結果時看的項目，本篇的還原檢查每週都跑一次。備份為什麼要另外存放、為什麼沒測過還原的備份不算數，在 [備份與還原的地基](/devops/going-live/backup-restore-basics/) 的〈為什麼「沒測過還原的備份等於沒有」〉與〈幾條地基原則〉。`.backup`、`VACUUM INTO`、檔案系統快照與 Litestream 各自的適用情境在 [SQLite file lifecycle 與 backup boundary](/backend/01-database/vendors/sqlite/file-lifecycle-backup-boundary/) 的〈Backup boundary：複製檔案與取得一致 snapshot 是兩件事〉。cron 依工作有沒有輸出決定寄不寄信、主機寄不出信時信的去向，以及只在失敗時寄一行與送心跳的 `curl -fsS -m 10` 這些通用的寫法與在 Debian 12 上的實測，在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)；cron 交給工作的 `PATH` 跟手動執行的差別，在 [cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/)；本篇只寫套到備份與還原檢查上時的取值。附件資料夾、加密備份、限制記帳主機在 NAS 上的權限、備份送到雲端的物件儲存與大型資料庫不在本篇的範圍，各自的去處寫在文末〈未涵蓋的範圍〉。腳本用到 GNU 版的 `head`、`date`、`stat` 與 `paste`（`paste` 不帶檔案引數時讀標準輸入，macOS 的 `paste` 要求檔案引數），在 macOS 上不能直接執行。

## 記帳資料每天的備份與久久一次的還原：兩種重複與遺忘成本

記帳資料要能還原到昨天，代表最多遺失一天的資料，也就是復原點目標（RPO）是一天，所以備份每天要做一次，而還原只在資料被誤刪、檔案損壞或主機壞掉時才做。[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈重複與遺忘成本：每次重做與重新查回步驟〉把這兩種工作的成本放在同一個面向，而兩者的成本來源不同：

- **每天的備份**：每一次都便宜，一條 `.backup` 就做完；累計的成本來自次數，手動做時哪一天漏掉了，那一天就沒有備份，而漏掉這件事本身不留任何紀錄。
- **久久一次的還原**：每一次都貴。步驟要從頭查回來，而且要等到需要還原時，才知道備份能不能還原出完整的資料；還原是在資料已經出錯的時候做，時間最少。

技術的成本面向那一篇的〈腳本：降低重複與遺忘成本〉寫的降低手段是腳本，也寫了腳本帶進的成本：不常執行的腳本，失效要等到下一次執行才被發現，還原腳本平時沒有跑，它的下一次執行就是出事要還原的那一次。所以備份與還原都排程執行：備份腳本每天跑，還原檢查每週跑一次，把最新的備份實際還原出來用。備份腳本與還原檢查成功時印一行 `OK`，失敗時印一行 `FAIL` 並以非零結束；crontab 那一行在指令以非零結束時才另外印出一行，cron 把它寄出，所以成功時不會收到信（〈cron 的 PATH、失敗的信與心跳〉）。

照 Backup Restore Drill 手動備份與還原時，有人在看每一步的輸出，失敗當場看得到；排進 cron 之後沒有人在看，下列失敗要靠腳本自己印出 `FAIL` 才會被發現：

- 來源路徑打錯，備份了一個空的資料庫。
- 另一台機器連不上。
- 資料被大量刪除，腳本之後每天輪替時把誤刪之前的備份刪掉。
- 備份排程整個停掉。
- 另一台機器上的副本損壞。
- Litestream 停止複製，而它的狀態指令仍顯示正常。

## 實驗環境：記帳主機、NAS 與記帳資料庫

兩台機器各有一個專用的使用者，備份與還原檢查都以記帳主機上應用程式的使用者 `ledger` 執行：

- **記帳主機 `ledger-host`**：應用程式以 `ledger` 執行，資料庫在 `/srv/ledger/ledger.db`，本機備份在 `/var/backups/ledger`，還原檢查用的隔離目錄是 `/srv/ledger-drill`。要有 `sqlite3`、`rsync`、`openssh-client`、`cron`，以及備份與還原檢查的指令用到的 `sudo` 與 `curl`。
- **NAS `nas`**：使用者 `backup-ledger` 只用來收備份，備份放在 `/srv/backup/ledger`。要有 `openssh-server`、`rsync` 與輪替用的 `cron`；rsync 經由 ssh 傳檔時兩端都要有 `rsync`。

套件以 apt 安裝。這次的 OrbStack 映像已經帶著 `sudo` 與 `curl`；全新安裝的 Debian 12 不一定有，一起列進去（這兩行的套件清單照本篇用到的指令整理，沒有在全新的機器上整行實跑）：

```bash
# 記帳主機，以 root 執行
apt-get install -y sqlite3 rsync openssh-client cron sudo curl
# NAS，以 root 執行
apt-get install -y openssh-server rsync cron
```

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

`ssh-keygen` 預設會互動地詢問密語（passphrase），有密語的私鑰每次使用都要輸入一次；cron 底下沒有人輸入，所以這裡以 `-N ""` 讓 `ssh-keygen` 建出沒有密語的私鑰，代價是拿到這個檔案的人就能以 `backup-ledger` 登入 NAS（〈備份腳本與還原檢查降低與帶進的成本〉的故障面那一列）。`-t ed25519` 是這次選的金鑰類型，沒有比較其他類型。`-f` 給的是 ed25519 金鑰的預設路徑；腳本裡的 `ssh` 與 `rsync` 都沒有帶 `-i`，連線時用的就是這個預設路徑，換成別的路徑時，備份腳本、還原檢查與 Litestream 設定的 `key-path` 都要跟著改。金鑰與 `authorized_keys` 的儲放與權限在 [SSH Key Storage（SSH 金鑰儲放與 authorized_keys）](/linux/dotfile/knowledge-cards/ssh-key-storage/)；這裡用到的是：NAS 上的 sshd 預設開著 StrictModes，`.ssh` 目錄與 `authorized_keys` 能被擁有者以外的使用者寫入時，sshd 不採用這把公鑰；權限設成 `700` 與 `600` 時，其他使用者連讀都讀不到。記帳主機上的 `/srv/ledger`、`/var/backups/ledger` 與 `/srv/ledger-drill` 設成 `750` 時，`ledger` 以外的使用者只有同群組的讀得到。

程式碼區塊最後一行的 ssh 以 `accept-new` 把 NAS 的主機金鑰（host key，見 [SSH Host Key 與 known_hosts（主機金鑰）](/devops/infra/knowledge-cards/ssh-host-key/) 卡）寫進 `ledger` 的 `known_hosts`，之後腳本裡的 `rsync` 與 `ssh` 不會停下來問要不要信任這台主機；cron 底下沒有人回答那個問題，沒記下時第一次排程執行就以 `Host key verification failed` 結束（這次以空的 `known_hosts`、標準輸入接 `/dev/null` 實測）。`StrictHostKeyChecking` 的預設值是 `ask`（ssh_config(5)）：第一次連線時列出指紋，由人核對之後才記下。設成 `accept-new` 時，ssh 自動記下第一次看到的主機金鑰，代價是第一次連線如果連到冒充 NAS 的主機，記下的就是冒充者的金鑰。要先核對時，執行這一行時不加 `-o StrictHostKeyChecking=accept-new`，ssh 會列出指紋，跟在 NAS 主控台上以 `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`（另外兩把換成對應的檔名）印出的指紋比對之後再回答 `yes`（這次沒有實跑比對）。

記帳資料庫是 WAL 模式，金額以整數存最小貨幣單位，`user_version` 記應用程式的 schema 版本（這次是 3）。資料庫要以 `ledger` 建立，檔案才屬於應用程式的使用者：把下面的 SQL 存成 `schema.sql`，以 `sudo -u ledger sqlite3 /srv/ledger/ledger.db < schema.sql` 建立。這次另有一個 systemd 服務每 2 秒以 `ledger` 插入一筆，代表一直在寫入的應用程式；〈備份腳本印出的 FAIL〉的大量刪除與〈已經用 Litestream 複製的資料庫〉停掉複製的實驗都要靠它持續寫入。這次的資料跨了幾個月，不是寫入服務產生的，所以文中的筆數與 `groups` 換成自己的資料時都會不同。

```sql
-- schema.sql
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
INSERT INTO categories(name) VALUES ('food'), ('transport'), ('rent');
```

代表應用程式的寫入服務可以寫成下面這樣（第一次實驗用的服務內容沒有收進本篇；2026-12-09 重建實驗環境時照這一條實跑，`entries` 的筆數每 2 秒多一筆）：

```bash
# 記帳主機，以 root 執行；--uid 讓寫入以 ledger 進行
systemd-run --uid=ledger --unit=ledger-writer bash -c \
  'while :; do sqlite3 /srv/ledger/ledger.db "INSERT INTO entries(category_id, amount_cents, spent_on) VALUES (1, 100, date('\''now'\''));"; sleep 2; done'
```

實驗做完以 `systemctl stop ledger-writer` 停掉。它跑著的時候每天多出四萬多筆，排程執行的備份比不出〈備份腳本印出的 FAIL〉的大量刪除那一種；它只用在實驗的資料庫，不接到真正的記帳資料庫。

## 每天的備份腳本：用 .backup 產生副本、驗證、送到 NAS、本機只留最近幾份

`ledger-backup.sh` 從環境變數讀路徑與數量，這些變數寫在 `/etc/ledger-backup.env`，由 root 建立、權限 `640`、群組 `ledger`，還原檢查與 cron 讀同一份。下面的內容先存成目前目錄的 `ledger-backup.env`，跟腳本一起以 `install` 放到 `/etc`（本節末的安裝指令）：

```bash
# ledger-backup.env，安裝成 /etc/ledger-backup.env
export LEDGER_DB=/srv/ledger/ledger.db BACKUP_DIR=/var/backups/ledger KEEP=7 MAX_DROP=50
export REMOTE=backup-ledger@nas:/srv/backup/ledger
export DRILL_DIR=/srv/ledger-drill MAX_AGE_HOURS=26
export BACKUP_HEARTBEAT_URL='<心跳服務給備份這一項的 ping 網址>'
export RESTORE_HEARTBEAT_URL='<心跳服務給還原檢查這一項的 ping 網址>'
```

- `LEDGER_DB`、`BACKUP_DIR`、`REMOTE`：資料庫、本機備份目錄與 NAS 上的目錄。`REMOTE` 寫成 `<使用者>@<主機>:<路徑>`，還原檢查從它拆出主機與路徑。
- `KEEP`：本機保留的份數，至少 1。跟上一份比筆數時，上一份取自本機留著的最新一份；設成 0 時輪替連剛送出的那一份也刪掉，下一次找不到上一份而跳過比對、照樣印 `OK`（GNU `head -n -0` 列出全部檔名）。NAS 連不上的那幾天腳本在輪替之前就結束，補送不受 `KEEP` 影響；`KEEP` 決定的是誤刪之後本機還留幾天誤刪之前的副本。7 是這次取的值，每天一份時本機留一週，沒有比較其他值；長期的保留交給 NAS（〈NAS 上的輪替：依份數保留與依修改時間刪除的差別〉）。
- `MAX_DROP`：這一份備份的 `entries` 筆數比上一份少掉超過 `MAX_DROP` 筆時，腳本判成 `FAIL`。50 是這次取的值，前提是記帳資料平常只新增、一天裡只會刪掉記錯的幾筆；腳本比的是兩次備份之間的淨減少（刪掉的減去新增的），所以取自己的資料在兩次備份之間最多會淨減少多少筆，再加上願意多容忍的筆數。取得太小時，正常的刪除也判成 `FAIL`，要照〈跟上一份比筆數〉那一項手動重跑；取得太大時，一次刪不到這個數的誤刪照樣被備份、被輪替，剩下的保護是 NAS 上較長的保留（〈備份腳本印出的 FAIL：路徑打錯、NAS 連不上、資料被大量刪除〉）。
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

腳本裡的檢查各自擋下一種失敗，步驟的順序讓驗證沒過的副本不會被送出去，也不會讓舊的備份被輪替掉：

- **`.backup` 寫到 `partial-` 開頭的檔名**：`sqlite3` 執行 `.backup` 時經由 SQLite 的備份 API 產生一致的副本，應用程式在備份期間繼續寫入時，副本仍是同一個時間點的狀態（這次備份時寫入的服務一直在跑）；直接複製 WAL 模式的資料庫檔會漏掉還在 `-wal` 檔裡的寫入，原因在 [SQLite file lifecycle 與 backup boundary](/backend/01-database/vendors/sqlite/file-lifecycle-backup-boundary/) 的〈Backup boundary：複製檔案與取得一致 snapshot 是兩件事〉。驗證通過之前副本叫 `partial-`，後面找上一份、送到 NAS 與輪替都只認 `ledger-` 開頭的檔名，所以驗證沒過的副本不會被當成上一份、也不會被送出去。`.backup` 失敗或驗證沒過時 `partial-` 檔留在本機，查完原因之後手動刪掉；來源開不了時留下的是一個 0 位元組的 `partial-` 檔，因為 `sqlite3` 的 `.backup` 先建好目的檔才開來源（這一點以 macOS 的 SQLite 3.43.2 實跑，Debian 的 3.40.1 沒有驗）。
- **`-readonly`**：`sqlite3` 預設以讀寫模式開啟資料庫，檔案不存在時建出一個新的空資料庫；這個預設的效果是用 `sqlite3 <新檔名>` 就能建立新資料庫（從 SQLite 的 CLI 文件開頭以 `sqlite3 ex1.db` 建立 `ex1.db` 的示範推論，文件沒有說明這個預設值服務的情境）。備份腳本只讀來源，加上 `-readonly` 之後，來源路徑打錯時 `sqlite3` 回報開不了檔並以非零結束（〈備份腳本印出的 FAIL：路徑打錯、NAS 連不上、資料被大量刪除〉）。加上 `-readonly` 不改變 `.backup` 產生的副本：這次對 WAL 模式的資料庫以 `-readonly` 備份，副本的筆數，以及 SQLite 寫入 [Transaction（交易）](/backend/knowledge-cards/transaction/) 時怎麼使用日誌檔的設定（journal mode，這裡是 WAL），都跟不加時相同。
- **`integrity_check` 與 `entries` 的筆數**：`integrity_check` 確認副本的頁面結構完整；查 `entries` 確認副本裡有應用程式的表，因為一個空的資料庫也通過 `integrity_check`。
- **跟上一份比筆數**：記帳資料被誤刪了一大批時，`.backup` 照樣備份誤刪之後的資料，而本機只留 `KEEP` 份，誤刪之後連續備份 `KEEP` 天，誤刪之前的備份就全部輪替掉了。少掉超過 `MAX_DROP` 筆時腳本在輪替之前停下，舊的備份留著。筆數只反映刪除；整批資料被改壞（例如金額被改成 0）時筆數不變，擋下它的只剩 NAS 上較長的保留。確定是刻意刪除時，在讀完 env 檔之後覆寫 `MAX_DROP`，手動跑一次，之後的備份照常比對：`sudo -u ledger bash -c '. /etc/ledger-backup.env && MAX_DROP=<這次刪掉的筆數以上> /usr/local/bin/ledger-backup.sh'`。覆寫寫在 `sudo` 前面時，sudo 預設的 `env_reset` 把它丟掉；寫在 `. /etc/ledger-backup.env` 之前時，env 檔的 `export MAX_DROP=50` 把它蓋回去，兩種都照樣印同一行 `FAIL`（覆寫的位置在 macOS 的 bash 上試過，`sudo` 那一種依 Debian 預設的 sudoers 推論）。
- **送本機的全部備份，不只送這一份**：rsync 的 quick check 預設略過大小與修改時間都相同的檔案（rsync(1)），NAS 上已經有的不重傳（這次用 `rsync -ai --dry-run` 對照，沒有列出任何要傳的檔案）。略過的前提是 NAS 上那一份的修改時間跟本機相同：`-a` 包含 `-t`（保留修改時間），不帶 `-t` 時 NAS 上那一份的修改時間是傳輸當下的時間，rsync 的 quick check 每次都判成不同，rsync 每次都把兩端的每一份整份讀過、算一次檢查碼，只送出不同的區塊（經由 ssh 傳輸時預設是差異傳輸，rsync(1) 的 `--whole-file`；沒有實跑）。NAS 連不上的那一天，那一份只留在本機；下一次成功時它跟著被送出去，這次實測 NAS 停機那一次的備份，在 NAS 重新開機後的下一次備份補送到了 NAS。`rsync` 不帶 `--delete`，所以本機刪掉的舊備份不會連帶刪掉 NAS 上的。
- **`--timeout=60`**：傳輸中 60 秒沒有資料進出時 rsync 結束並以非零結束，預設是 0，也就是不逾時（rsync(1)，文件沒有說明這個預設值服務的情境）。不設時，連線還在而對方不再送資料的 rsync 不會自己結束，cron 隔天再啟動一支，兩支同時寫同一個目錄；對方整台消失時，傳輸中有資料還沒被確認的連線，約 15 分鐘後由 TCP 的重送逾時斷掉（Linux 的 `tcp_retries2` 預設 15），閒置的連線要等 TCP keepalive，Linux 預設約兩小時（從預設值推論，這次沒有實測傳輸卡住的情形）；60 秒是這次取的值，沒有比較其他值。
- **輪替排在最後**：只有驗證通過、也送到 NAS 之後才刪本機最舊的幾份。輪替那一行用 GNU `head` 的 `-n -"$KEEP"` 印出除了最後 `KEEP` 行以外的檔名，這是 GNU 的寫法，macOS 的 `head` 回報 `illegal line count -- -7`（`KEEP=7` 時）；檔名的時間是 UTC、格式固定，所以字串排序就是時間順序。

以 root 安裝腳本與 env 檔，再以 `ledger` 手動跑一次：

```bash
install -m 755 ledger-backup.sh /usr/local/bin/
install -m 640 -g ledger ledger-backup.env /etc/ledger-backup.env
sudo -u ledger bash -c '. /etc/ledger-backup.env && /usr/local/bin/ledger-backup.sh'
# ledger-backup OK: /var/backups/ledger/ledger-20261208T101744Z.db rows=365 bytes=28672
```

`OK` 那一行的 `rows` 是副本的 `entries` 筆數，`bytes` 是副本的大小。這一行在排程執行時只寫進 `/var/log/ledger/backup.log`，不會寄信，所以它是事後回頭查的材料：收到 `MAX_DROP` 的 `FAIL`，或發現資料少了一批時，從 log 裡每天的 `rows` 看得出是哪一天開始變少；少掉的筆數沒超過 `MAX_DROP` 的那幾天，腳本照樣印 `OK`。

## 備份腳本印出的 FAIL：路徑打錯、NAS 連不上、資料被大量刪除

備份腳本檢查的每一種失敗都印一行 `ledger-backup FAIL:`，讀 log 的人從後面接的訊息看得出是哪一步失敗。腳本沒有加 `|| fail` 的指令（讀上一份的筆數、`mv`、輪替、`stat`）失敗時，bash 因為 `set -e` 直接結束腳本、不印 `FAIL`；這時 crontab 那一行括號裡的指令串以非零結束，括號外的 `|| echo` 印出一行，cron 把這一行寄出（〈cron 的 PATH、失敗的信與心跳〉）。下面是這次在記帳主機實際製造出來的幾種。

**來源路徑打錯**：用不加 `-readonly`、也不查 `entries` 的寫法時，路徑打錯了每一步仍然成功結束。這次把 `ledger.db` 打成 `ledgr.db`：

```bash
# 以 ledger 執行；/tmp/exp1 要先建好（mkdir -p /tmp/exp1），不存在時 .backup 回報 cannot open
sqlite3 /srv/ledger/ledgr.db ".backup '/tmp/exp1/typo-backup.db'"; echo "exit=$?"
# exit=0
sqlite3 /tmp/exp1/typo-backup.db "PRAGMA integrity_check;"
# ok
ls -la /srv/ledger/ledgr.db
# -rw-r--r-- 1 ledger ledger 0 Dec  8 18:15 /srv/ledger/ledgr.db
# 實驗完以 rm /srv/ledger/ledgr.db 刪掉這個空檔，否則它一直留在正式的資料目錄
```

`sqlite3` 在打錯的路徑建了一個 0 位元組的檔，`.backup` 把這個空資料庫備份成一個 4096 位元組的副本，`integrity_check` 回 `ok`；只檢查結束狀態（exit status）與 `integrity_check` 的腳本，從此每天印 `OK`，而備份裡沒有任何資料。`ledger-backup.sh` 對一個不存在的路徑（這次打成 `ledgr2.db`，因為 `ledgr.db` 已經被上面那條指令建出來了；以 `sudo -u ledger bash -c '. /etc/ledger-backup.env && LEDGER_DB=/srv/ledger/ledgr2.db /usr/local/bin/ledger-backup.sh'` 覆寫路徑）印出：

```text
Error: unable to open database "/srv/ledger/ledgr2.db": unable to open database file
ledger-backup FAIL: backup of /srv/ledger/ledgr2.db
```

路徑上已經有一個先前留下的 0 位元組檔時，`sqlite3 -readonly` 照樣開得了它（0 位元組的檔是合法的空資料庫），擋下它的是查 `entries` 那一步：

```text
Error: in prepare, no such table: entries
ledger-backup FAIL: entries not readable in /var/backups/ledger/partial-20261208T101800Z.db
```

**NAS 連不上**：這次把 NAS 關機再跑，兩次分別在約 22 秒與 14 秒之後 ssh 放棄連線；秒數依網路與 ssh 的連線逾時（`ConnectTimeout`，預設值是作業系統的 TCP 連線逾時）而變：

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

筆數檢查擋下之後，到有人處理之前，每天的備份都印同一行 `FAIL`、各留一個 `partial-` 檔，新的備份也不會送到 NAS。這段期間 NAS 上最新的一份停在擋下的那一天，記帳主機這時壞掉，遺失的就不只一天；開場「還原到昨天」的需求，要靠 `FAIL` 的信當天有人處理才成立。

本機的筆數檢查與 NAS 上較長的保留（NAS 自己的排程保留最新的 60 份，〈NAS 上的輪替：依份數保留與依修改時間刪除的差別〉），是誤刪時兩道互不依賴的保護。同樣刪掉 182 筆之後，在讀完 env 檔之後覆寫 `MAX_DROP`（調大到不會觸發）與 `KEEP=3`，連跑三次。本機原本留著刪除之前的四份，跑完之後只剩刪除之後的三份（219、220、221 筆）；這時 NAS 上還有刪除之前的副本（刪除之前最新的一份是 395 筆），因為本機的輪替不刪 NAS 上的檔案。沒有調大 `MAX_DROP` 時，筆數檢查讓本機最新的備份停在誤刪之前那一份；刪掉的筆數不到 `MAX_DROP`、或有人用調大的 `MAX_DROP` 跑過而筆數檢查沒有擋下時，NAS 保留的份數比本機多，更早的副本還在 NAS 上。

## NAS 上的輪替：依份數保留與依修改時間刪除的差別

NAS 上的備份由 NAS 自己的排程輪替，保留最新的 60 份，裝在 `backup-ledger` 的 crontab：

```text
30 4 * * *  ls -1 /srv/backup/ledger/ledger-*.db | sort | head -n -60 | xargs -r rm --
```

60 份是每天一份時的兩個月，這次取的值。保留的份數換算成天數，要長過從資料出錯到發現出錯的時間：誤刪的一筆要等到月底對帳才發現時，保留不到一個月就找不回誤刪之前的那一份。每週的還原檢查只取最新的一份；較舊的副本在本機產生時通過了 `integrity_check`，送到 NAS 之後就沒有再被讀過，要用到誤刪之前的那一份時，它是不是完好，到那時才知道。這次把 60 換成 5 手動跑過一次（帶 `rm -v`），刪掉的是最舊的兩份；排程那一行沒有實跑。04:30 這個時間不必跟記帳主機的備份對齊：輪替只看份數，比送達早跑時，NAS 上多出一份，留到下一次輪替。這一行以 root 用 `crontab -u backup-ledger -e` 裝進 `backup-ledger` 的 crontab。

依份數保留的代價在另一頭：短時間內送來很多份時，最新的 60 份可能全是同一天的，誤刪之前的副本一樣被擠掉。這次為了驗證 cron 把時間欄改成每分鐘（〈cron 的 PATH、失敗的信與心跳〉），在正式的 `REMOTE` 上跑滿一小時，隔天 04:30 的輪替就會把每天的歷史副本全部刪掉；手動重跑備份腳本，每一次也佔一份。所以驗證排程時，在讀完 env 檔之後把 `REMOTE` 覆寫成 NAS 上另一個目錄。兩種情形都要擋時，刪除條件寫成兩個都成立才刪：不在最新的 60 份裡，而且修改時間超過 60 天（沒有實跑）。

改成依修改時間刪除（`find … -mtime +60 -delete`）時，備份排程停掉之後 NAS 上的備份會全部被刪掉：記帳主機的排程停了，NAS 上不再出現新的檔案，原有的每一份都會在某一天超過 60 天。這次把三份檔案的修改時間改成 9 月 20 日到 29 日，在 12 月 8 日跑 `find /home/backup-ledger/age-test -name 'ledger-*.db' -mtime +60`，三份全部被選中。依份數保留時，不論多久沒有新的備份，最新的 60 份都留著；備份排程停了這件事，由還原檢查比對最新一份的年齡（〈每週的還原檢查：從 NAS 取回最新的一份，以應用程式的使用者查詢與寫入〉），以及心跳服務在收不到訊號時通知（〈cron 的 PATH、失敗的信與心跳〉）。

## 每週的還原檢查：從 NAS 取回最新的一份，以應用程式的使用者查詢與寫入

`ledger-restore-check.sh` 取的是 NAS 上的副本，不是本機的：記帳主機壞掉時能用的只有 NAS 上那一份，所以要驗的是它。它把最新的一份放進隔離的 `DRILL_DIR`，檢查 `integrity_check`，以應用程式的使用者跑應用程式的查詢與一筆寫入，最後印出 `user_version` 與 journal mode；這幾項跟換機搬遷演練驗收還原結果時看的項目相同。[SQLite file lifecycle 與 backup boundary](/backend/01-database/vendors/sqlite/file-lifecycle-backup-boundary/) 的〈Restore drill：SQLite production readiness 看還原，不只看備份成功〉列的檢查點裡，這支腳本做了隔離的副本、查詢與筆數、檔案擁有者與 schema 版本；以應用程式本身啟動的 [Smoke Test（冒煙測試）](/testing/knowledge-cards/smoke-test/) 與還原耗時的紀錄沒有收進腳本。腳本內容存成目前目錄的 `ledger-restore-check.sh`：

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

- **以應用程式的使用者執行**：真正還原時，放回資料目錄的檔案要屬於應用程式的使用者，SQLite 寫入時還要在同一個目錄建 `-wal` 與 `-shm` 檔。換機搬遷演練那一篇實測過，還原工具以 root 執行時檔案屬於 root，應用程式的第一筆寫入回 `attempt to write a readonly database (8)`（[SQLite 換機搬遷演練：Litestream restore、UID 對齊與停用舊主機的複製](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/) 的〈還原出來的檔案擁有者與應用程式容器的 UID〉）。這次在記帳主機上以 root 把一份備份複製進 `DRILL_DIR`，`ledger` 寫入時回同一個錯誤；腳本裡寫入那一行的註解寫的就是這次實驗。照腳本的流程，以 `ledger` 執行時 `rsync` 取回的副本一定屬於 `ledger`，所以這支腳本驗不到真正還原時副本放回資料目錄的擁有者，那一步在成本表重複與遺忘那一列，要手動確認。以 `ledger` 執行驗的是：`ledger` 的金鑰連得上 NAS、`DRILL_DIR` 寫得進去、副本接受一筆應用程式的寫入；以 root 執行時，root 寫得進任何檔案、讀得到任何金鑰，前兩項的權限問題都被蓋掉，所以腳本開頭拒絕以 root 執行。
- **備份的年齡**：檔名裡的 UTC 時間換算成距今幾小時，超過 `MAX_AGE_HOURS` 時判成 `FAIL`。它比的是最新一份的檔名時間與還原檢查執行當下的差（以整數小時計，無條件捨去）。這次的還原檢查排在備份之後 1.5 小時（02:15 與 03:45），平常量到的是 1 小時；26 小時是每天一次的間隔加上兩小時的餘裕，它容許漏掉一次備份：當天的備份沒有送到 NAS 時，最新一份是前一天的，量到 25 小時，仍然判成 `OK`，連續兩天沒送到才判成 `FAIL`。漏掉一次就要判成 `FAIL` 時，取備份與還原檢查的間隔加上備份可能延後的時間（這次的排程是 1.5 小時加上餘裕，例如 6）；取得比這個小，備份晚一點跑就判成 `FAIL`；取得比 24 加上間隔還大，要漏掉更多次才會被這一步發現。漏掉的那一次另外有備份腳本的 `FAIL` 信與備份的心跳。還原檢查一週才跑一次，所以這一步發現排程停掉，最晚是一週之後。`date -d` 是 GNU `date` 的寫法。
- **應用程式的查詢與寫入**：每個月各分類的支出是記帳應用程式的主要查詢；`groups` 是那條查詢的結果分成幾組（月份與分類的組合），變成 0 代表副本裡沒有資料。寫入的那一筆只寫進隔離目錄裡的副本。
- **跟記帳的 schema 綁在一起的位置**：換成自己的應用程式時，下列幾處一起改。備份腳本比筆數用的 `entries`；還原檢查的主要查詢，換成自己應用程式最常用的那一條；寫入測試的 `INSERT`，換成自己應用程式一筆合法的寫入（寫成違反 `NOT NULL` 這類 [Constraint（約束）](/backend/01-database/sql/knowledge-cards/constraint/) 的一筆時，這一步回的是約束的錯誤，不是權限的錯誤；`sqlite3` 預設不檢查 [Foreign Key（外鍵）](/backend/01-database/sql/knowledge-cards/foreign-key/)，所以 `category_id` 指到不存在的分類時這一筆照樣寫得進去）；〈已經用 Litestream 複製的資料庫〉那一節的 `ledger-litestream-check.sh` 比較的 `MAX(id)`，換成只增不減的欄位。記帳的 `entries.id` 是沒有 `AUTOINCREMENT` 的 `INTEGER PRIMARY KEY`，刪掉最大的那一筆之後下一筆會重用同一個 id，所以它只在不刪最新一筆時只增不減；要嚴格只增不減時，schema 寫成 `INTEGER PRIMARY KEY AUTOINCREMENT`（id 重用在 macOS 的 sqlite3 3.43.2 上試過）。
- **`OK` 那一行的 `user_version` 與 journal mode**：`user_version` 要等於應用程式目前的 schema 版本，或是應用程式啟動時會自己 migration 上來的舊版本；`.backup` 的副本保留來源的 WAL 模式，還原檢查對這次的副本印出 `wal`；副本的 journal mode 跟正式資料庫不同時（這次另外用 `VACUUM INTO` 產生的副本是 `delete`），應用程式在還原之後的讀寫並行行為會跟著改變。

還原檢查從記帳主機執行，驗的是 NAS 上的副本能不能還原；記帳主機整台壞掉時，`ledger` 的 ssh 金鑰也一起不見了，新主機要從 NAS 取檔，得用 NAS 自己的登入方式，這條路徑腳本沒有驗。

以 root 安裝之後，同樣以 `ledger` 手動跑一次（這之前備份腳本又跑過，所以取回的最新一份是 `101745Z` 那一份，不是上面印出的 `101744Z`）：

```bash
install -m 755 ledger-restore-check.sh /usr/local/bin/
sudo -u ledger bash -c '. /etc/ledger-backup.env && /usr/local/bin/ledger-restore-check.sh'
# ledger-restore-check OK: /srv/backup/ledger/ledger-20261208T101745Z.db age=0h groups=12 user_version=3 wal
```

## 還原檢查印出的 FAIL：備份排程停了、NAS 上的副本損壞、以 root 執行

還原檢查偵測得到兩種備份腳本偵測不到的失敗：備份腳本沒有執行時什麼都不會印，NAS 上的檔案在送達之後損壞時，備份腳本也不會再讀它。這次在 NAS 上另外建了兩個目錄，在讀完 env 檔之後覆寫 `REMOTE` 指過去（`sudo -u ledger bash -c '. /etc/ledger-backup.env && REMOTE=backup-ledger@nas:/srv/backup/ledger-stale /usr/local/bin/ledger-restore-check.sh'`），重現這兩種情形。

**備份排程停了**：目錄裡只有一份 12 月 1 日的備份（重現時從 NAS 上的備份複製一份、檔名改成 `ledger-20261201T021500Z.db` 就有同樣的效果），12 月 8 日跑還原檢查：

```text
ledger-restore-check FAIL: latest backup /srv/backup/ledger-stale/ledger-20261201T021500Z.db is 176h old
```

**NAS 上最新的一份損壞**：在另一個目錄放一份副本，截成前 16384 位元組（重現時用 `truncate -s 16384 <那一份>`），代表寫到一半或磁碟損壞的檔案：

```text
ledger-restore-check FAIL: integrity_check: Error: in prepare, database disk image is malformed (11)
```

這一種的 `integrity_check` 本身執行失敗，`sqlite3` 以結束狀態 11 結束。`set -e` 底下，命令替換（command substitution）裡的指令以非零結束時，腳本在那一行就結束，不會執行到印 `FAIL` 的下一行，log 裡只剩 `sqlite3` 的錯誤訊息（這次沒加 `|| true` 的版本實跑時就是這樣，結束狀態 11、沒有 `FAIL` 那一行）；所以這一步寫成 `2>&1` 加 `|| true`，把錯誤訊息收進 `check`，腳本在下一行把它印成 `FAIL`。備份腳本的同一步也照這樣寫。

**以 root 執行**：

```text
ledger-restore-check FAIL: run as the application's user, not root
```

## 已經用 Litestream 複製的資料庫：另加一支從 replica 還原的還原檢查

資料庫已經由 Litestream 持續複製時，Litestream 的 replica 是 NAS 上 `.backup` 副本（〈每天的備份腳本〉每天送到 NAS 的那幾份）以外的另一份還原來源，要每週還原一次的除了 `.backup` 的副本，還有這一份。這一節另加的 Litestream 版還原檢查跟 `.backup` 版並存，不取代它，因為兩支驗的是不同的副本，兩份副本能回溯的期間也不同。`litestream restore` 可以帶 `-timestamp` 還原到 replica 保留期間內的一個時刻，v0.5.17 的保留期間（`snapshot.retention`）預設 24 小時（從 v0.5.17 原始碼 `cmd/litestream/main.go` 的預設值推論，這次沒有實跑時間點還原）；超過保留期間才發現的誤刪，只剩 NAS 上依份數保留的 `.backup` 副本（本篇取 60 份，每天一份）找得回。這一節的還原檢查只還原 replica 最新的狀態，時間點還原不在檢查裡。只跑 Litestream 版時，`.backup` 的副本不再被還原過：備份排程停掉時只剩心跳服務發現得到，NAS 上的副本損壞要到真正要還原的那一天才發現，〈還原檢查印出的 FAIL〉那兩種 `FAIL`（最新一份超過 `MAX_AGE_HOURS`、`integrity_check` 沒過）也不再印出。兩支在 crontab 裡怎麼並排，在〈cron 的 PATH、失敗的信與心跳〉。Litestream 的持續複製跟 read replica、failover 的差別在 [SQLite Litestream / LiteFS Replication](/backend/01-database/vendors/sqlite/litestream-litefs-replication/)。這次讓 Litestream 經由 SFTP 複製到同一台 NAS：NAS 已經開著 ssh，不必另外架服務。Litestream 也接受 S3 相容的物件儲存與本機路徑這些 replica 類型（[Litestream 的設定文件](https://litestream.io/reference/config/)），換成物件儲存時 replica 放在另一個地點，付出的是儲存與請求的費用，存取憑證的交付方式在 [SQLite 換機搬遷演練](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/) 的〈實驗的形狀：兩個 Compose 專案代表兩台主機〉；這次沒有實跑其他類型。

Litestream 的執行檔取自 GitHub release 頁的 `litestream-0.5.17-linux-arm64.tar.gz`（x86_64 的主機換成 `litestream-0.5.17-linux-x86_64.tar.gz`），放在 `/usr/local/bin/litestream`；2026-12-08 的實驗是從 `litestream/litestream:0.5.17` 映像取出同一個版本。以 root 直接把壓縮檔解到 `/usr/local/bin` 時，GNU tar 保留壓縮檔裡記的擁有者（這份壓縮檔記的是 `runner`、uid 1001），主機上沒有 `runner` 時改用 uid；2026-12-09 這樣解完之後，`ls -l` 顯示 `litestream` 的擁有者是應用程式的使用者 `ledger`，`ledger` 就改寫得了這個執行檔；所以先解到目前目錄，再以 `install` 放進去，擁有者是 root。放在別的路徑時，下面 `systemd-run` 那一條與〈cron 的 PATH、失敗的信與心跳〉的 `PATH` 都跟著改。replica 放在 NAS 的 `/srv/backup/ledger-litestream`，擁有者是 NAS 上收備份的使用者 `backup-ledger`；`/etc/litestream.yml` 的權限跟〈每天的備份腳本〉的 env 檔一樣是 `640`、群組 `ledger`，讓 `ledger` 讀得到、其他使用者讀不到。這幾步的寫法如下：

```bash
# 記帳主機，以 root 執行
curl -fsSL -O https://github.com/benbjohnson/litestream/releases/download/v0.5.17/litestream-0.5.17-linux-arm64.tar.gz
tar -xzf litestream-0.5.17-linux-arm64.tar.gz litestream
install -m 755 litestream /usr/local/bin/
# NAS，以 root 執行
install -d -o backup-ledger -g backup-ledger -m 700 /srv/backup/ledger-litestream
# 記帳主機，以 root 執行：列出 NAS 的 host key，取 ecdsa-sha2-nistp256 那一行填進設定檔
ssh-keyscan nas
install -m 640 -g ledger litestream.yml /etc/litestream.yml
```

`litestream.yml` 的內容：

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

`host-key` 是 Litestream 用來確認連上的是這台 NAS 的 host key；不設時 Litestream 不驗證 host key（[Litestream 的設定文件](https://litestream.io/reference/config/) 的 SFTP replica 一節，文件沒有說明這個預設值服務的情境），連到冒充 NAS 的主機時也會照常把資料送過去，所以這裡設定它。依 v0.5.17 的原始碼（`sftp/replica_client.go`），Litestream 在沒設 `host-key` 時改用不檢查主機金鑰的設定，並以 warn 等級記一行 `sftp host key not verified`，Litestream 的 log 出現這一行，就代表 `host-key` 沒設。NAS 用 Debian 12 的 OpenSSH，`ssh-keyscan nas` 列出 ecdsa、ed25519 與 rsa 三把 host key；`host-key` 填 ed25519 那一把時，Litestream 0.5.17 啟動失敗：

```text
Error: cannot open store: initialize replica client for "/srv/ledger/ledger.db": ssh: handshake failed: ssh: host key mismatch
```

換成 `ecdsa-sha2-nistp256` 那一把之後連上，Litestream 的 log 出現 `snapshot complete`。換一台 NAS 時，`host-key` 填哪一把用啟動時的 log 確認：出現 `snapshot complete` 代表連上了，出現 `host key mismatch` 就換另一把。這次是 ecdsa 那一把的原因：設定文件的欄位說明舉的例子是 `ssh-ed25519`，而 Litestream 的 SFTP 用戶端只比對填進去的那一把，沒有指定要伺服器交出哪一種；它用的 Go `golang.org/x/crypto`（v0.52.0）預設的主機金鑰演算法順序把 ecdsa 排在 ed25519 之前（`ssh/common.go` 的 `defaultHostKeyAlgos`），所以伺服器同時有兩把時交出的是 ecdsa 那一把（從原始碼推論，跟這次的實測一致）。

`key-path` 填的是〈實驗環境〉以 `ssh-keygen` 替 `ledger` 建的私鑰，它的公鑰已經放進 NAS 上 `backup-ledger` 的 `authorized_keys`；私鑰只有 `ledger` 讀得到，所以 Litestream 以 `ledger` 執行。這次用下面這一行啟動，log 以 `journalctl` 讀：

```bash
# 記帳主機，以 root 執行
systemd-run --uid=ledger --unit=litestream /usr/local/bin/litestream replicate -config /etc/litestream.yml
journalctl -u litestream -n 20   # 找 snapshot complete 或 host key mismatch
```

`systemd-run` 建的是暫時的 unit（systemd-run(1)），主機重開機之後不會自己啟動，Litestream 就停止複製。常駐的寫法照 [Litestream 的 Linux 安裝文件](https://litestream.io/install/linux/) 的〈Installing as a service〉裝成 systemd 服務，服務的使用者設成 `ledger`；這次沒有實跑那種安裝。

Litestream 版的還原檢查 `ledger-litestream-check.sh` 改用 `litestream restore` 從 replica 取得副本，並把 `.backup` 版對最新一份副本的年齡檢查換成 replica 落後正式資料庫多少，也就是複製延遲（[Replication Lag](/backend/knowledge-cards/replication-lag/)），這裡用最大 `id` 量位置的差距。其餘的驗收（拒絕以 root 執行、`integrity_check`、每月各分類的彙總查詢、寫入一筆、印出 `user_version` 與 journal mode）跟〈每週的還原檢查〉的 `ledger-restore-check.sh` 相同，各項驗什麼寫在那一節。腳本先記下正式資料庫目前最大的 `id`，等 `REPLICA_WAIT` 秒之後才還原，還原出來的最大 `id` 比記下的小，就代表 replica 停在記下那一刻之前。輸出路徑已經有檔案時，litestream 拒絕執行 restore，所以腳本先刪掉 `DRILL_DIR`（env 檔裡還原檢查用的隔離目錄，這次是 `/srv/ledger-drill`）裡上一次的副本；這個行為，以及改變它的 `-if-db-not-exists`、`-force` 兩個旗標，寫在 [SQLite 換機搬遷演練](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/) 的〈新主機：從 replica 還原〉。`litestream restore` 最後的 `$LEDGER_DB` 是 `/etc/litestream.yml` 裡 `dbs` 底下那一個 `path:` 的值（資料庫的路徑，不是 `replica` 底下的那一個），Litestream 用它找出要從哪一個 replica 還原，不是從這個檔案還原。腳本內容存成目前目錄的 `ledger-litestream-check.sh`：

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

腳本讀的 `LEDGER_DB` 與 `DRILL_DIR` 在〈每天的備份腳本〉建的 env 檔 `ledger-backup.env` 裡。這支腳本另外要 `LITESTREAM_CONFIG` 與 `REPLICA_WAIT`，crontab 那一行的 `curl` 另外要 `LITESTREAM_HEARTBEAT_URL`，三個變數加進目前目錄的 `ledger-backup.env` 之後重新 `install` 到 `/etc`，腳本照備份腳本的方式安裝。`LITESTREAM_HEARTBEAT_URL` 是心跳服務給這支還原檢查的 ping 網址，跟 `.backup` 版的 `RESTORE_HEARTBEAT_URL` 分開，理由在〈cron 的 PATH、失敗的信與心跳〉：

```bash
# 記帳主機，以 root 執行
echo "export LITESTREAM_CONFIG=/etc/litestream.yml REPLICA_WAIT=10 LITESTREAM_HEARTBEAT_URL='<心跳服務給 Litestream 版還原檢查的 ping 網址>'" >> ledger-backup.env
install -m 640 -g ledger ledger-backup.env /etc/ledger-backup.env
install -m 755 ledger-litestream-check.sh /usr/local/bin/
sudo -u ledger bash -c '. /etc/ledger-backup.env && /usr/local/bin/ledger-litestream-check.sh'
```

`REPLICA_WAIT` 要比 Litestream 的 `sync-interval`（Litestream 把 WAL 新寫入的內容送到 replica 的間隔）長，Litestream 0.5.17 的 `sync-interval` 預設是 1 秒；這次取 10 秒，讓等待時間涵蓋好幾次同步。`REPLICA_WAIT` 短於 replica 實際收到新寫入所需的時間時，正常的情況也印 `replica behind`；取得長，只是每次檢查多等這幾秒。腳本比較最大 `id`、不比較時間，因為記帳資料可能好幾天沒有新的一筆：這段期間沒有新的寫入，replica 跟正式資料庫一樣停在同一個 `id`，兩邊的內容相同，檢查照樣通過是對的。拿來比較的欄位要只增不減，`entries.id` 在什麼情形下會重用、換成自己的 schema 時改哪一個欄位，寫在〈每週的還原檢查〉的「跟記帳的 schema 綁在一起的位置」。

這次正常執行時印 `ledger-litestream-check OK: max id 466 >= 461 groups=6 user_version=3 wal`，耗時 10.1 秒，幾乎全花在 `REPLICA_WAIT`。接著用 `systemctl stop litestream` 停掉複製、應用程式繼續寫入，再跑一次：

```text
ledger-litestream-check FAIL: replica behind: restored max id 466 < 469
```

停掉 Litestream 的同一個時候執行 `litestream status -config /etc/litestream.yml` 仍然印 `ok`，資料庫路徑與狀態以外的兩欄是本機的 `local txid` 與 `wal size`。`litestream status` 只讀本機的資料，不連 Litestream 的常駐程序也不連 replica，它自己的說明寫著要看 replica 的同步狀態得看常駐程序的診斷或 log（`litestream status -h`），所以 Litestream 的程序沒有在跑時它照樣印 `ok`。`status` 的輸出在複製進行中與停止時相同。還原檢查看得到的是 replica 落後於正式資料庫，不是複製停了：停掉之後沒有新的寫入時，它照樣印 `OK`。只靠 Litestream 版的週檢查時，Litestream 的程序停掉要到下一次週檢查才會發現，而且停掉之後要有新的寫入，檢查才印得出 `FAIL`；crontab 裡的心跳只接在備份與兩支還原檢查這三個排程上，不涵蓋 Litestream 的常駐程序。Litestream v0.5.17 自己有心跳：`/etc/litestream.yml` 的頂層設 `heartbeat-url`（心跳服務給 Litestream 常駐程序的另一個網址）時，Litestream 只在每個資料庫在 `heartbeat-interval`（預設 5 分鐘，最短 1 分鐘）之內都成功同步過時送出訊號，程序停掉時，或程序還在、有新的寫入要送而連不到 NAS 時，心跳服務收不到訊號；沒有新寫入的期間，Litestream 不連 NAS 也照樣記成同步成功，心跳照常送出（從 v0.5.17 原始碼的 `heartbeat.go`、`store.go` 與 `replica.go` 推論，沒有實跑）。這個心跳偵測的是複製有沒有在進行，週檢查驗的是 replica 還原不還原得出來。除了這個心跳，提早發現還可以把 `ledger-litestream-check.sh` 排得更頻繁（時間要避開 `.backup` 版的執行時段，原因在〈cron 的 PATH、失敗的信與心跳〉），或把 Litestream 裝成 systemd 服務，在程序異常結束、unit 進入 failed 狀態時以 `OnFailure=` 通知；以 `systemctl stop` 正常停掉時 unit 不進入 failed，不會觸發（systemd.unit(5)；沒有實跑）。`OnFailure=` 的寫法在 [服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/) 的〈第一層：systemd 原生 `OnFailure` 鉤子（不裝額外服務）〉。

## cron 的 PATH、失敗的信與心跳

備份腳本與還原檢查都裝在 `ledger` 的 crontab：備份檔的擁有者因此跟應用程式相同，`ledger` 的 ssh 金鑰也只有 `ledger` 讀得到。每天 02:15 備份、每週日 03:45 跑 `.backup` 版的還原檢查 `ledger-restore-check.sh`、04:15 跑 Litestream 版的 `ledger-litestream-check.sh`，這幾個時間是本篇假設的離峰時段，前提是記帳主機在這些時間開著；主機會睡眠或關機時（例如筆電），可以改用 systemd timer 並設 `Persistent=true`，錯過的那一次在下一次開機時補跑（systemd.timer(5)；沒有實跑），這時 env 檔是 shell 語法、不能直接給 `EnvironmentFile=`，`ExecStart=` 寫成 `/bin/bash -c '. /etc/ledger-backup.env && /usr/local/bin/ledger-backup.sh'`。裝 crontab 之前，以 root 建好 log 的目錄：目錄不存在時，shell 開不了 `>>` 指向的檔案，括號裡的備份不會執行，信裡是 sh 的 `cannot create … Directory nonexistent` 與 `FAIL` 那一行（另一篇的實測，在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/) 的〈只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`〉）。下面第二個區塊的 crontab 內容以 root 用 `crontab -u ledger -e` 裝進 `ledger` 的 crontab；裝進 root 自己的 crontab、由 cron 以 root 執行時，備份找不到 `ledger` 的金鑰，還原檢查印 `run as the application's user, not root`（從腳本的寫法推論）。心跳服務還沒設好時，裝進去的每一行先拿掉 `&& curl …` 那一段（備份那一行的 `touch` 留著），否則 `curl` 拿到 env 檔裡佔位的網址而每次失敗，每天寄一封 `FAIL`；拿掉之後，cron 本身停掉或主機關機時備份與還原檢查都不執行，也沒有任何信，心跳設好之後再加回：

```bash
# 記帳主機，以 root 執行
install -d -o ledger -g ledger -m 750 /var/log/ledger
crontab -u ledger -e
```

```text
PATH=/usr/local/bin:/usr/bin:/bin
MAILTO=<收失敗通知的信箱>
15 2 * * *  ( . /etc/ledger-backup.env && /usr/local/bin/ledger-backup.sh && touch "$BACKUP_DIR/last-ok" && curl -fsS -m 10 "$BACKUP_HEARTBEAT_URL" ) >>/var/log/ledger/backup.log 2>&1 || echo "ledger-backup FAIL: see /var/log/ledger/backup.log"
45 3 * * 0  ( . /etc/ledger-backup.env && /usr/local/bin/ledger-restore-check.sh && curl -fsS -m 10 "$RESTORE_HEARTBEAT_URL" ) >>/var/log/ledger/restore-check.log 2>&1 || echo "ledger-restore-check FAIL: see /var/log/ledger/restore-check.log"
# 用 Litestream 複製時加這一行；沒有用 Litestream 時不加
15 4 * * 0  ( . /etc/ledger-backup.env && /usr/local/bin/ledger-litestream-check.sh && curl -fsS -m 10 "$LITESTREAM_HEARTBEAT_URL" ) >>/var/log/ledger/litestream-check.log 2>&1 || echo "ledger-litestream-check FAIL: see /var/log/ledger/litestream-check.log"
```

資料庫用 Litestream 複製時，crontab 最後那一行的 Litestream 版跟 `.backup` 版的還原檢查並存，並存的理由寫在〈已經用 Litestream 複製的資料庫〉那一節的開頭。兩行各用一個心跳網址、各寫一份 log。兩行共用 `RESTORE_HEARTBEAT_URL` 時，心跳服務把兩行送來的訊號算成同一項：其中一行被拿掉或一直失敗的那幾週，另一行照常每週送出心跳，心跳服務照樣收得到這個網址的訊號，不會通知（從心跳服務以網址區分工作推論）。分開的 log 讓讀 log 的人取到的是那一支自己最近一次的結果。兩行排在不同的時間，因為兩支都把副本放在 `$DRILL_DIR/ledger.db`，取得副本之前都先刪掉上一次的副本，同時執行時一支會刪掉另一支正在檢查的檔（從腳本的寫法推論）。這個衝突來自兩支用同一個檔名，把 Litestream 版腳本的 `target` 改成另一個檔名就不必錯開（這次沒有實跑這個改法）。04:15 跟 03:45 隔 30 分鐘，依的是 2026-12-08 量到的耗時（Litestream 版 10.1 秒、`.backup` 版不到 1 秒）；`.backup` 版的 `ssh` 沒有設逾時，連線卡住或資料庫大到傳輸變長時，兩支仍可能重疊。

2026-12-09 讓 cron 以交錯的分鐘執行兩支還原檢查那兩行（`.backup` 版的時間欄 `*/2 * * * *`、Litestream 版 `1-59/2 * * * *`，`MAILTO` 設成 `ledger`，其餘照上面的 crontab；兩個心跳網址指向 NAS 上一個代表心跳服務的 HTTP 端點的 `/ping/restore` 與 `/ping/litestream`）：兩行各印兩次 `OK`，NAS 上的這個端點交替收到 `/ping/litestream`、`/ping/restore` 各兩次，沒有信。接著以 `systemctl stop litestream` 停掉複製，寫入服務繼續寫入：Litestream 版那一行的 log 印 `ledger-litestream-check FAIL: replica behind: restored max id 492 < 515`，`ledger` 的信箱收到一封，內文只有 `ledger-litestream-check FAIL: see /var/log/ledger/litestream-check.log`，`/ping/litestream` 不再收到訊號；同一段期間 `.backup` 版那一行照常印 `OK`、照常送出 `/ping/restore`。

2026-12-08 的第一次實驗把備份那一行與 Litestream 版那一行的時間欄改成 `* * * * *`，讓 cron 在記帳主機每分鐘執行幾分鐘；備份那一行的心跳網址指向 NAS 上那個 HTTP 端點，Litestream 版那一行當時沒有接心跳。那幾分鐘的備份用的是 env 檔裡正式的 `REMOTE`（NAS 上的備份目錄）。讀者照這個方式驗證排程、要跑得比較久時，在 crontab 那一行的 `. /etc/ledger-backup.env &&` 與 `/usr/local/bin/ledger-backup.sh` 之間加 `REMOTE=backup-ledger@nas:<NAS 上另一個目錄>`，讓驗證的副本送到另一個目錄：NAS 依份數只保留最新的 60 份，每分鐘送去一份，跑滿一小時就有 60 份，NAS 下一次輪替時就把每天的備份全部刪掉（〈NAS 上的輪替〉）。`.backup` 版的還原檢查在 cron 底下只以 2026-12-09 的交錯分鐘執行過。改回 02:15、週日 03:45 與 04:15 的時間欄之後，備份與兩支還原檢查這三行都還沒有在 cron 底下跑過。讀者裝好之後第一次排程執行完時，`/var/log/ledger/backup.log` 裡最近一次的結果是腳本印的 `ledger-backup OK: …`，後面接著 `curl` 印出的心跳服務回應：crontab 裡的 `curl` 沒有帶 `-o`，回應的內容也寫進 log（2026-12-08 那個端點回 `pong`）。healthchecks 的 ping 回的是不帶換行的 `OK`（依它的原始碼 `hc/api/views.py`，沒有實跑），下一次執行印的那一行會接在這個 `OK` 後面；兩種回應都讀得到最近一次結果的寫法是 `grep -o 'ledger-backup [A-Z]*:.*' /var/log/ledger/backup.log | tail -n 1`；腳本因 `set -e` 中止、沒有印出 `OK` 或 `FAIL` 的那一次，這一條取到的是前一次的結果，那一次的失敗由 cron 寄出的 `FAIL` 信通知。`ls -l /var/backups/ledger/last-ok` 的時間是那一次執行的時間；`ledger` 的本機信箱是 `/var/mail/ledger`。

- **`PATH`**：Debian 12 的 cron 交給工作的 `PATH` 是 `/usr/bin:/bin`（2026-12-08 從 cron 寄出的信的 `X-Cron-Env` 讀到；crontab(5) 沒有寫 `PATH` 的預設值，也沒有說明它服務的情境）。裝在 `/usr/local/bin` 的 `litestream` 不在裡面，2026-12-08 沒加 `PATH` 那一行時，Litestream 版的還原檢查印出 `litestream: command not found` 與 `ledger-litestream-check FAIL: litestream restore`；加上之後印 `OK`。手動以 `sudo -u ledger bash -c …` 執行時，`PATH` 是 sudo 的 `secure_path`（Debian 12 的 sudo 套件附的 `/etc/sudoers` 設成含 `/usr/local/bin` 的一串），所以這個差別手動跑看不到。cron 的 `PATH` 怎麼讀、跟登入 shell 的差別，以及在手動執行時重現 cron 環境的寫法，在 [cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/) 的〈cron 給的 PATH：/usr/bin:/bin 與 sudo、登入 shell 的差別〉與〈讀出與重現 cron 給的環境：env 寫進檔案、信的 X-Cron-Env 與 env -i〉。
- **失敗的信**：shell 依括號後面的 `>>…log 2>&1` 把括號裡整串指令的輸出寫進 log，括號裡的指令串以非零結束時，`||` 之後的 `echo` 印出的那一行是 cron 收到的唯一輸出，所以只在失敗時寄信：2026-12-08 備份成功的那幾分鐘沒有信；停掉 NAS 上那個 HTTP 端點之後的下一分鐘，`ledger` 的本機信箱收到一封，內文只有 `ledger-backup FAIL: see /var/log/ledger/backup.log`；log 的最後一行是 `curl: (7) Failed to connect to nas port 8080`，前一行是備份的 `OK`，備份本身成功，信是 `curl` 送不出心跳而寄出的。`MAILTO` 不設時信寄給 crontab 的擁有者（crontab(5)；文件沒有說明這個預設值服務的情境），留在這台主機的 `ledger` 信箱，有人登入這台主機才讀得到，所以設成收得到通知的信箱；2026-12-08 停掉端點那一封與 2026-12-09 停掉 Litestream 那一封，都由以 apt 裝 cron 時一起裝的 exim4 投遞到本機信箱；寄到外部信箱要另外設定主機的寄信，兩次實驗都沒有實跑；推播到手機的做法與寄信可用的 msmtp 列在 [服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/) 的〈第二層：推去哪裡（關鍵是能離開這台機器）〉，那一段只列出 msmtp 的名稱，沒有設定步驟。cron 依工作有沒有輸出決定寄不寄信的實測、`MAILTO` 的預設值，以及 Debian 的 exim4 預設只投遞本機、`MAILTO` 寫外部地址時信被退回的情形，在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)（下文稱 cron 失敗通知那一篇）的〈cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO〉與〈主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機〉。改用 [systemd timer](/linux/dotfile/knowledge-cards/systemd-timer/) 排程時以 `OnFailure=` 通知的寫法在服務掛了怎麼自動知道那一篇的〈第一層：systemd 原生 `OnFailure` 鉤子（不裝額外服務）〉。
- **心跳**：備份、`.backup` 版的還原檢查與 Litestream 版的還原檢查各自 `OK` 之後，crontab 那一行的 `curl -fsS -m 10` 向記帳主機以外的心跳服務送一次訊號，三個排程各用一個網址，心跳服務在週期加寬限（grace period）之內沒收到就通知；這是 Dead Man's Switch（心跳監看），用來發現 cron 本身停掉、主機整台關機這類腳本沒有執行、因此不會印 `FAIL` 的情形。備份那一項的週期設 1 天，兩支還原檢查各設 7 天，寬限依心跳服務的設法另設；兩次實驗用的是 NAS 上那個代表心跳服務的 HTTP 端點，沒有週期與寬限可設。`-f`、`-m 10`、`-sS` 各自處理的失敗（網址打錯時伺服器回 404、心跳服務接受連線而不回應、進度表寫進 log）與實測，在 cron 失敗通知那一篇的〈排程本身停掉時的心跳：curl 的 -f、-m 10 與 -sS〉；心跳服務的挑選與週期、寬限的設法在 [第三方心跳監看與外部探測服務：挑選條件、healthchecks 的 ping 與 /fail、Alertmanager 的接法與演練](/backend/04-observability/vendors/prometheus/external-heartbeat-and-probe-services/) 的〈心跳監看服務的挑選條件〉與〈healthchecks 的 ping 網址、週期、寬限與 /fail〉。
- **`last-ok`**：備份成功時 crontab 那一行的 `touch` 更新 `$BACKUP_DIR/last-ok` 的修改時間，本篇沒有程式讀它；它給在主機本機檢查排程有沒有停的寫法用。那個寫法，以及用 `-mmin` 而不用 `-mtime` 的理由（`-mtime` 把時間差換算成天數時，macOS 與 GNU 的進位方式不同），在 [PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade](/backend/01-database/vendors/postgresql/hands-on/scheduled-restore-and-upgrade-rehearsal/) 的〈每週排程還原演練與升級預演：失敗的通知與排程停掉的偵測〉，套到 `last-ok` 上時間隔換成每天一次。

## 備份腳本與還原檢查降低與帶進的成本

[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的每一個成本面向上，備份腳本與還原檢查降低或帶進的項目如下：

| 成本面向       | 每日備份與每週還原檢查帶來的變化                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 重複與遺忘成本 | 降低與帶進都有。降低：每天的備份不再靠人記得做；還原的前半段（從 NAS 取回最新的一份、驗證、以應用程式的使用者查詢與寫入）寫在還原檢查裡，每週實際執行一次。把副本放回正式資料目錄時，還要先停掉應用程式、處理正式資料庫旁的 `-wal` 與 `-shm`、確認檔案屬於應用程式的使用者，這幾步不在還原檢查裡，手動的步驟在 [SQLite Backup Restore Drill](/backend/01-database/vendors/sqlite/hands-on/backup-restore-drill/)。帶進：腳本自己要維護，用到的 GNU `head`、`date`、`stat` 與 `paste` 換到 macOS 或 BSD 就要改寫，Litestream 換版本時設定的欄位可能改變；每週的 `FAIL` 讓這些失效在平時就被發現，修腳本的工時仍然存在 |
| 可見性成本     | 降低與帶進都有。降低：來源路徑打錯、NAS 連不上、資料被大量刪除、備份排程停了、NAS 上的副本損壞、Litestream 停止複製，原本要到還原那一天才看得到，現在腳本對每一種各印一行 `FAIL`，由 cron 寄出，排程整個停掉時由心跳服務通知；`litestream status` 在 Litestream 停掉時仍印 `ok`，複製是否還在進行要從還原檢查或 Litestream 的 `heartbeat-url` 心跳看出。帶進：`FAIL` 的信要有人讀，驗證沒過的 `partial-` 檔要有人查完再刪                                                                                                                                                                                            |
| 知識成本       | 降低與帶進都有。降低：`.backup` 的路徑打錯會建出空資料庫、本機輪替會把誤刪之後的備份輪替進來、cron 的 `PATH` 比手動以 sudo 執行時少、Litestream 的 `host-key` 要填哪一把，這些寫在腳本的註解與這篇的說明裡。帶進：讀懂腳本要懂 `set -e` 遇到命令替換失敗時的行為、cron 寄信的條件與 ssh 金鑰的權限                                                                                                                                                                                                                                                                                                                   |
| 資源成本       | 帶進：本機留 `KEEP` 份、NAS 留 60 份資料庫大小的副本，`DRILL_DIR` 留一份還原出來的副本；用 Litestream 時另外有一個常駐的程序、NAS 上的 replica，以及每週多一次從 replica 的還原。本機的副本、`partial-` 檔與 `DRILL_DIR` 跟正式資料庫在同一個檔案系統時，佔的是應用程式寫入要用的空間：`MAX_DROP` 擋下之後每天多一份 `partial-`，空間滿了之後應用程式的寫入回 `SQLITE_FULL`（SQLite 的 result code 文件）                                                                                                                                                                                                            |
| 財務成本       | 不適用：備份送到既有的 NAS，心跳服務用免費方案時沒有新的帳單；送到雲端的物件儲存時，儲存量與請求數的費用要算進來，這篇沒有涵蓋                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| 等待成本       | 不適用：備份腳本與還原檢查在離峰時段由 cron 執行，沒有人要等它的結果才能繼續工作，結果在收到信或查看 log 時讀                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| 協作成本       | 不適用：這篇的記帳資料由一個人寫入、腳本也由同一個人維護；資料庫有其他人在寫、或 NAS 由別人管理時，`MAX_DROP` 的值與 NAS 上 `backup-ledger` 的權限要跟他們講好                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| 故障面與責任   | 降低與帶進都有。降低：每天的那一份在備份腳本裡驗過 `integrity_check` 與 `entries`，每週日最新的那一份另外從 NAS 取回、以應用程式的使用者查詢與寫入過，`MAX_DROP` 讓誤刪之前的備份不被輪替掉。帶進：`ledger` 的 ssh 金鑰能以 `backup-ledger` 登入 NAS，記帳主機被入侵時，入侵者也能刪掉 NAS 上的備份；NAS 上的每一份都是完整的記帳資料，NAS 的存取權限與磁碟加密要算進來；Litestream 的 `host-key` 沒設時，資料可能送到冒充 NAS 的主機；心跳服務與主機的寄信成了新的依賴，心跳服務停擺時備份成功也收到 `FAIL` 的信，寄信沒設好時 `FAIL` 的信只留在本機信箱，只剩心跳會通知                                            |

整理起來，備份腳本與還原檢查在可見性、重複與遺忘、知識、故障面與責任四個面向都是降低與帶進並存，只帶進的是資源成本，財務、等待與協作在本篇的條件下不適用。

## 未涵蓋的範圍：附件、加密、限制 NAS 上的權限、雲端的物件儲存與大型資料庫

- **附件資料夾**：應用程式把附件存成檔案、資料庫只記路徑時，`.backup` 與 Litestream 都只複製資料庫，附件要另外備份，還原之後要比對資料庫裡的路徑與實際存在的檔案。
- **加密備份**：NAS 上的副本是明文的 SQLite 檔。用 restic 這類加密備份工具時，密碼與金鑰的保管在 [7.45 加密備份的密碼、key 檔與主金鑰：換密碼與換主金鑰的差別、密碼外洩與遺失的處置，以 restic 為例](/backend/07-security-data-protection/backup-encryption-password-and-master-key/)；sidecar 容器裡 restic 密碼的實際操作在 [restic sidecar 容器的密碼操作：啟動腳本依 exit code 判斷、換密碼、外洩後搬到新 repository 與唯讀還原演練](/backend/07-security-data-protection/hands-on/restic-sidecar-password-operations/)。
- **限制記帳主機在 NAS 上能做的事**：這次 `backup-ledger` 有完整的 shell，記帳主機被入侵時，入侵者能刪掉或覆寫 NAS 上的備份。只擋刪除擋不住覆寫：寫得進同名檔案的權限，用垃圾內容覆寫既有的備份，效果等同刪除。記帳主機只送出備份而 NAS 拉取（`authorized_keys` 的 `command=` 搭配 rsync 附的 `rrsync`）、以 append-only 的備份伺服器接收推送，這些做法各擋下什麼、代價是什麼，在 [7.43 兩個網路之間的連線安全](/backend/07-security-data-protection/cross-network-connection-security/) 的〈雲端對雲端與異地備份：沒有共用私網時的接法〉；這幾種在記帳主機與 NAS 上這次都沒有實跑。
- **備份送到雲端的物件儲存**：Litestream 的 replica 放 S3 相容儲存時的設定與憑證的交付方式在 [SQLite 換機搬遷演練](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/) 的〈實驗的形狀：兩個 Compose 專案代表兩台主機〉，存取憑證外洩之後備份被覆寫的推演，在上一項連到的〈兩個網路之間的連線安全〉那一篇的同一段〈雲端對雲端與異地備份：沒有共用私網時的接法〉；儲存量與請求數的費用這篇沒有涵蓋。
- **大型資料庫**：這次的資料庫只有 28 到 40 KB，備份腳本一次 0.28 秒、還原檢查一次 0.37 秒；`.backup` 期間應用程式持續寫入時備份會花多久、`integrity_check` 對大檔案要跑多久，要拿自己的資料量量一次。每天的檔名不同，NAS 上沒有同名的檔可以比對，rsync 每天把整份副本送到 NAS，傳輸量是資料庫大小乘以每天的備份次數（rsync(1) 的 `--fuzzy` 說明；沒有實跑）。
