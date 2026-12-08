---
title: "PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade"
date: 2026-12-08
draft: true
description: "PostgreSQL 的還原與大版本升級久久才做一次，要把兩者寫成定期執行的腳本，讓備份是否還原得到指定時間、升級是否在相容性檢查停下，在出事或升級當天之前就看得到結果時回來讀"
tags: ["backend", "database", "postgresql", "hands-on", "pitr", "pg_upgrade", "cost"]
---

這篇把 PostgreSQL 久久才做一次的兩件維運工作，從 base backup 加 WAL archive 還原到指定的時間點，以及大版本升級，各寫成一支腳本，排程在平時執行。內容依序是：這兩件工作的成本為什麼適合用腳本降低；腳本執行之前，正式叢集要先開好的 WAL 歸檔、要定期產生的 base backup 與演練專用的目錄；還原演練腳本 `restore-drill.sh` 在隔離的目錄裡，把最新的 base backup 還原到它剛在正式資料庫寫下的標記列（marker），用 marker 驗證還原停在正確的時間點，以及 WAL archive 缺了一段時它印出的結果；升級預演腳本 `upgrade-rehearsal.sh` 在還原出來的副本上跑 `pg_upgrade` 的相容性檢查、實際升級與統計資訊重建，量出升級與重建統計資訊各花的時間，以及相容性檢查不通過時它印出的結果；用 cron 每週串接還原演練與升級預演，失敗時通知，排程停掉時也看得出來；最後逐一檢查還原演練與升級預演降低了哪些成本面向、又帶進了哪些成本。實跑的環境是 macOS 上 Homebrew 的 PostgreSQL 16（扮演正式叢集）與 17（升級目標），WAL archive 由 `archive_command` 複製到本機目錄。`restore-drill.sh` 與 `upgrade-rehearsal.sh` 適用於自架的叢集：託管的 PostgreSQL 服務由服務商產生 base backup 與保存 WAL，archive 目錄與 `pg_basebackup` 不在使用者手上。base backup 與 WAL archive 改由 pgBackRest 或 WAL-G 管理時，`restore-drill.sh` 裡「等 WAL 檔出現在 archive」與「取最新的 base backup」這兩段要換成那個工具的查詢與還原指令，本篇沒有實跑這種組合。PITR 的原理與 `archive_command` 的設定在 [PostgreSQL PITR + WAL archiving：從 base backup 到 point-in-time recovery 的完整鏈](/backend/01-database/vendors/postgresql/pitr-wal-archiving/)，一次還原演練要記下的證據（evidence）與業務資料的驗證在 [PostgreSQL PITR Restore Drill](/backend/01-database/vendors/postgresql/hands-on/pitr-restore-drill/)，升級前的盤點（upgrade audit）與 `pg_upgrade --link` 的流程在 [PostgreSQL major version upgrade（14 → 17）：upgrade audit、升級方法與故障演練](/backend/01-database/vendors/postgresql/major-version-upgrade/)。

## 還原與大版本升級的重複與遺忘成本

還原與大版本升級的成本，主要是隔了很久再做一次時，重新查回步驟所花的時間。PostgreSQL 每年發布一個大版本，每個大版本支援五年，所以一套資料庫的大版本升級是以年計的事；還原只在資料被誤刪、資料遷移（migration）寫壞資料或主機損毀時才做，也就是出事、時間最少的時候。間隔長，每一次的成本就高：步驟沒有寫成檔案時，上一次的做法留在當時做的人的記憶或聊天紀錄裡，PostgreSQL 的設定方式在兩次之間也可能改過（12 版起拿掉 `recovery.conf`，改成 `recovery.signal` 檔加上一般的設定參數）。[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈重複與遺忘成本：每次重做與重新查回步驟〉把這一類成本稱為重複與遺忘成本，〈腳本：降低重複與遺忘成本〉寫的降低手段是腳本：步驟從人的記憶搬到檔案裡，下一次讀腳本就知道上一次怎麼做。

腳本本身也會失效，而不常執行的腳本，失效要等到下一次執行才被發現；還原腳本平時沒有跑，它的下一次執行就是出事要還原的那一次。所以還原演練與升級預演都排程在平時執行：還原演練每週把正式資料庫的 base backup 與 WAL archive 還原成隔離目錄裡的一份副本，升級預演在這份還原副本上做一次完整的升級。`restore-drill.sh` 與 `upgrade-rehearsal.sh` 每次執行各印一行 `OK` 或 `FAIL`，備份是否還原得到指定時間、升級是否在相容性檢查停下，在出事或升級當天之前就看得到結果。

## 還原演練與升級預演執行之前：WAL 歸檔、定期的 base backup 與演練專用的目錄

`restore-drill.sh` 與 `upgrade-rehearsal.sh` 讀的是正式叢集平時已經在產生的備份，自己不產生備份。正式叢集要先開著 WAL 歸檔，這次實跑的正式叢集用的歸檔設定如下（完整的機制與正式環境的注意事項在 PITR + WAL archiving 那一篇）：

```conf
wal_level = replica
archive_mode = on
archive_command = 'test ! -f /srv/pg-wal-archive/%f && cp %p /srv/pg-wal-archive/%f'
```

| 設定              | 控制什麼                                                        | 預設值與它服務的情境                                                                                                                                                              | 這次的值與理由                                                                                                                                                   |
| ----------------- | --------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `wal_level`       | WAL 記錄多少資訊                                                | `replica`（10 版起），足以做 base backup 與歸檔                                                                                                                                   | 維持 `replica`，列出來是因為改成 `minimal` 的叢集不能歸檔                                                                                                        |
| `archive_mode`    | 寫滿的 WAL 檔要不要交給 `archive_command`                       | `off`：寫滿的 WAL 檔用完之後回收或重複使用，不另外保存，服務的是不做 PITR、不讓 WAL 另外佔磁碟的叢集（從機制推論；PostgreSQL 文件的 `archive_mode` 條目沒有說明預設值服務的情境） | `on`：還原到指定時間點要用到 base backup 之後的每一個 WAL 檔                                                                                                     |
| `archive_command` | 每個寫滿的 WAL 檔怎麼送到 archive，`%p` 是來源路徑、`%f` 是檔名 | 空字串，`archive_mode = on` 時 WAL 檔會一直留在 `pg_wal` 等待歸檔；文件沒有說明這個預設值服務的情境（查過 PostgreSQL 文件 Write Ahead Log 設定的 `archive_command` 條目）         | `test ! -f` 先確認 archive 裡沒有同名的檔才複製，不覆蓋已經歸檔的 WAL；`/srv/pg-wal-archive` 換成自己的 archive 目錄，這次實跑用的是暫存目錄底下的 `wal-archive` |

另一個排程定期用 `pg_basebackup` 產生 base backup，寫進 `BACKUP_ROOT` 底下以 UTC 時間命名的目錄：

```bash
# 正式叢集的排程：checkpoint 用預設的 spread
pg_basebackup -D "$BACKUP_ROOT/base-$(date -u +%Y%m%dT%H%M%SZ)" -Fp -X stream
# 這次實跑：-c fast 讓 checkpoint 全速寫完
pg_basebackup -D "$BACKUP_ROOT/base-$(date -u +%Y%m%dT%H%M%SZ)" -Fp -X stream -c fast
```

還原演練依目錄名排序，取最後一個當最新的 base backup，所以目錄名要照字母順序排得出時間先後，UTC 的 `YYYYMMDDTHHMMSSZ` 符合這個條件。`-Fp` 寫出跟資料目錄同樣結構的檔案（預設也是 `p`），還原時複製整個目錄就能啟動；改成 `-Ft` 的 tar 格式並加 `-z` 壓縮可以省空間（`-Ft` 本身不壓縮），還原演練就要先解開 tar，這種組合沒有實跑。`-X stream`（預設值）讓備份一併帶著備份期間產生的 WAL，備份本身就能還原到一致的狀態。`-c` 控制備份開始時的那次 checkpoint：預設的 `spread` 把這次 checkpoint 的寫入分散在一段時間裡，減少對正式叢集 I/O 的衝擊，代價是備份要等一段時間才開始複製；`fast` 讓它全速寫完。夜間排程的備份不趕時間，用預設值；這次實跑用 `fast`，免得每次等 checkpoint。這一行直接寫進 crontab 時，crontab 把 `%` 當成換行，`date` 的格式要寫成 `\%Y\%m\%dT\%H\%M\%SZ`，或把這一行包成一支腳本再排程（依 crontab(5) 的說明，沒有實跑）。

正式資料庫裡另外要有 PITR Restore Drill 那一篇用的 `restore_markers` 資料表，還原演練把 marker 寫進這張表：

```sql
CREATE TABLE IF NOT EXISTS restore_markers (
  id bigserial PRIMARY KEY,
  marker text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
```

`restore-drill.sh` 與 `upgrade-rehearsal.sh` 從環境變數讀路徑與連線。下面這份檔案是 Debian 系主機的寫法，路徑與名稱換成自己主機上的位置；這次實跑用的是 Homebrew 的執行檔路徑（`/opt/homebrew/opt/postgresql@16/bin`）、暫存目錄與 `lab_admin` 這個使用者，這份檔案本身沒有實跑。Debian 系的套件把 `postgresql.conf` 與 `pg_hba.conf` 放在 `/etc/postgresql/<版本>/<叢集名>/`，資料目錄裡沒有這兩個檔，`pg_basebackup` 也就不會帶到；還原演練的處理寫在腳本說明的〈複製最新的 base backup〉那一項：

```bash
# /etc/pg-drill.env
export PGHOST=/var/run/postgresql PGPORT=5432 PGUSER=postgres PGDATABASE=appdb
export PG_BIN=/usr/lib/postgresql/16/bin OLD_BIN=/usr/lib/postgresql/16/bin NEW_BIN=/usr/lib/postgresql/17/bin
export BACKUP_ROOT=/srv/pg-backups WAL_ARCHIVE=/srv/pg-wal-archive DRILL_ROOT=/srv/pg-drill
export DRILL_HEARTBEAT_URL='https://hc-ping.com/<心跳服務給的 check uuid>'
```

- `PGHOST`、`PGPORT`、`PGUSER`、`PGDATABASE`：連到正式資料庫。`PGUSER` 要能寫入 `restore_markers`、能執行 `pg_switch_wal()`（預設只有 superuser 能執行，可以另外 `GRANT EXECUTE` 給別的角色）；升級預演另外要求它是正式叢集 `initdb` 時建立的那個 superuser，因為 `pg_upgrade` 用它連新舊兩個叢集。
- `PG_BIN`：還原用的執行檔，大版本要跟正式叢集相同，資料目錄只能由同一個大版本的 PostgreSQL 啟動。`OLD_BIN` 與 `NEW_BIN` 是升級預演用的舊版與新版執行檔；還沒有計畫升級、主機上沒有新版執行檔時，只排還原演練。
- `BACKUP_ROOT`：產生 base backup 的排程寫入的上層目錄，兩邊要指到同一個位置。`WAL_ARCHIVE`：`archive_command` 複製 WAL 檔的目錄，要跟正式叢集設定裡寫的那一個相同。
- `DRILL_ROOT`：演練專用的目錄。還原演練在每次還原之前刪掉上一次留下的 `$DRILL_ROOT/last`，排程另外在這裡更新 `last-ok`；這兩個名字以外的檔案不放進來。它要放得下一份完整的 base backup，加上還原期間從 archive 取回的 WAL。副本與升級預演的 Unix socket 檔建在 `$DRILL_ROOT/last` 底下，檔名是 `.s.PGSQL.<埠號>`，整條路徑超過作業系統的上限（macOS 是 103 bytes，Linux 是 107 bytes）時副本啟動失敗，所以 `DRILL_ROOT` 選短的路徑。

## 還原演練腳本：在隔離的目錄裡還原到剛寫下的 marker

`restore-drill.sh` 在正式資料庫寫下 marker，把最新的 base backup 複製到 `$DRILL_ROOT/last`，用 WAL archive 重放到兩筆 marker 之間的 target time，再查 marker 在不在：

```bash
#!/usr/bin/env bash
# restore-drill.sh：把最新的 base backup 加上 WAL archive 還原到這次演練寫下的 marker，
# 在隔離的目錄裡驗證 marker 在、marker 之後的寫入不在，印一行 OK 或 FAIL。
# 正式資料庫的連線由 PGHOST、PGPORT、PGUSER、PGDATABASE 指定。
set -euo pipefail

PG_BIN="${PG_BIN:?跟正式資料庫同一個大版本的執行檔目錄}"
BACKUP_ROOT="${BACKUP_ROOT:?base backup 的上層目錄}"
WAL_ARCHIVE="${WAL_ARCHIVE:?archive_command 寫入的目錄}"
DRILL_ROOT="${DRILL_ROOT:?演練專用的目錄}"
DRILL_PORT="${DRILL_PORT:-5499}"
RECOVERY_TIMEOUT="${RECOVERY_TIMEOUT:-3600}"

started=$(date +%s)
marker="drill-$(date -u +%Y%m%dT%H%M%SZ)"
work="$DRILL_ROOT/last"
fail() { echo "FAIL $marker $1"; exit 1; }
trap 'echo "FAIL $marker line:$LINENO"' ERR
# 任何一步失敗而結束時，副本還在跑的話把它關掉
trap '"$PG_BIN/pg_ctl" -D "$work/data" status >/dev/null 2>&1 && "$PG_BIN/pg_ctl" -D "$work/data" -m fast -s stop' EXIT

# 在正式資料庫寫兩筆 marker：target 取第一筆 commit 之後的時間，第二筆在 target 之後
target=$("$PG_BIN/psql" -XAtq -v ON_ERROR_STOP=1 \
  -c "INSERT INTO restore_markers(marker) VALUES ('$marker')" \
  -c "SELECT clock_timestamp()" \
  -c "INSERT INTO restore_markers(marker) VALUES ('$marker-after')")

# 關掉目前的 WAL 檔，等它出現在 archive：還原要用到它
seg=$("$PG_BIN/psql" -XAtq -c "SELECT pg_walfile_name(pg_switch_wal())")
for _ in $(seq 1 300); do [ -f "$WAL_ARCHIVE/$seg" ] && break; sleep 1; done
[ -f "$WAL_ARCHIVE/$seg" ] || fail "wal-not-archived:$seg"

# 上一次演練留下的副本換成這一次的
latest=$(ls -1d "$BACKUP_ROOT"/base-* 2>/dev/null | sort | tail -n 1) || true
[ -n "$latest" ] || fail "no-base-backup:$BACKUP_ROOT"
rm -rf -- "${work:?}"
mkdir -p "$work"
cp -R "$latest" "$work/data"
chmod 700 "$work/data"
# 設定檔放在資料目錄以外時（Debian 系的套件），副本只用預設值加下面附加的設定
[ -f "$work/data/postgresql.conf" ] || : >"$work/data/postgresql.conf"
[ -f "$work/data/pg_hba.conf" ] || echo "local all all trust" >"$work/data/pg_hba.conf"
[ -f "$work/data/pg_ident.conf" ] || : >"$work/data/pg_ident.conf"
cat >>"$work/data/postgresql.auto.conf" <<CONF
listen_addresses = ''
unix_socket_directories = '$work'
unix_socket_permissions = 0700
port = $DRILL_PORT
archive_mode = off
restore_command = 'cp $WAL_ARCHIVE/%f %p'
recovery_target_time = '$target'
recovery_target_action = 'promote'
CONF
touch "$work/data/recovery.signal"

"$PG_BIN/pg_ctl" -D "$work/data" -l "$work/restore.log" -w -t "$RECOVERY_TIMEOUT" -s start || fail "start:$work/restore.log"
in_recovery() { "$PG_BIN/psql" -h "$work" -p "$DRILL_PORT" -XAtq -c 'SELECT pg_is_in_recovery()' 2>/dev/null; }
for _ in $(seq 1 "$RECOVERY_TIMEOUT"); do
  [ "$(in_recovery)" = f ] && break
  "$PG_BIN/pg_ctl" -D "$work/data" status >/dev/null || fail "start:$work/restore.log"
  sleep 1
done
[ "$(in_recovery)" = f ] || fail "recovery-timeout:$work/restore.log"

got=$("$PG_BIN/psql" -h "$work" -p "$DRILL_PORT" -XAtq -c \
  "SELECT count(*) FILTER (WHERE marker = '$marker'), count(*) FILTER (WHERE marker = '$marker-after') FROM restore_markers")
"$PG_BIN/pg_ctl" -D "$work/data" -m fast -s stop
[ "$got" = "1|0" ] || fail "validation:$got"

echo "OK $marker backup=$(basename "$latest") target=$target duration=$(( $(date +%s) - started ))s"
```

腳本裡每一段的作用，以及那一段出錯時看到什麼：

1. **兩筆 marker 夾住 target time**：三個 `-c` 各自是一個 transaction，依序 commit。target 取 `$marker` 那一筆 commit 之後的 `clock_timestamp()`，`$marker-after` 那一筆在 target 之後才 commit。還原停在目標時間（target time）時，target 之前的 `$marker` 在、target 之後的 `$marker-after` 不在，驗證的期待值是 `1|0`；只寫 target 之前那一筆的話，一次重放過頭、沒有停在 target 的還原也會通過驗證。`$marker-after` 另外是 recovery 判定「已經到了 target」的依據：PostgreSQL 讀到 commit 時間晚於 target 的第一筆 commit 記錄時才停下，正式資料庫在 target 之後沒有任何寫入時，重放用完 archive 還沒讀到這樣一筆，就以「recovery ended before configured recovery target was reached」結束。target 不取 marker 的 `created_at` 的原因（`recovery_target_time` 比對的是 commit 時間）寫在 PITR Restore Drill 的〈Prepare Recovery Point〉。
2. **關掉目前的 WAL 檔，等它歸檔**：marker 的 WAL 記錄寫在目前還沒寫滿的 WAL 檔裡，`archive_command` 只收寫滿的檔，所以腳本用 `pg_switch_wal()` 關掉這個檔，`pg_walfile_name()` 取出它的檔名，再等它出現在 archive。沒等到就還原的話，重放會在 marker 之前用完 archive 裡的 WAL。等待的上限 300 秒是這次取的值：本機目錄的複製在一秒內完成，archive 在遠端儲存、或歸檔本來就積壓時要拉長。等不到時印 `FAIL ... wal-not-archived:<檔名>`，成因有兩種，在正式叢集查 `pg_stat_archiver` 的 `failed_count` 分得開：`failed_count` 在增加，是 `archive_command` 正在失敗重試或歸檔積壓，PITR + WAL archiving 那一篇的〈WAL archive 積壓、primary disk 壓力〉寫這一種；`failed_count` 沒有增加、檔案卻沒有進 archive，是 `archive_command` 回報成功而沒有寫入，同一篇的〈archive_command 靜默失敗〉寫這一種。
3. **複製最新的 base backup**：`rm -rf` 刪掉上一次的副本，`cp -R` 複製這一次的。`chmod 700` 是因為資料目錄的權限比 `0750` 寬時，PostgreSQL 拒絕啟動，而 `cp` 複製出來的目錄權限取決於來源目錄的權限與執行者的 umask，腳本不依賴這兩者。找不到任何 `base-*` 目錄時印 `FAIL ... no-base-backup:<BACKUP_ROOT>`，代表產生 base backup 的排程沒有在跑，或兩邊的 `BACKUP_ROOT` 不一致。設定檔放在資料目錄以外的佈局（Debian 系的套件），base backup 裡沒有 `postgresql.conf`、`pg_hba.conf` 與 `pg_ident.conf`，PostgreSQL 找不到前兩個檔時拒絕啟動，所以腳本在缺檔時補上：`postgresql.conf` 是空檔，副本的設定只有預設值加上下一項附加的設定；`pg_hba.conf` 只有一行，讓經由 Unix socket 的連線不驗證密碼（`trust`），能連到 socket 的人由下一項的 `unix_socket_permissions = 0700` 限定為執行演練的作業系統使用者。腳本不複製 `/etc/postgresql/` 底下的設定檔，因為 Debian 的 `postgresql.conf` 裡的 `data_directory` 指向正式叢集的資料目錄。正式叢集靠 `shared_preload_libraries` 載入 extension 時，空的 `postgresql.conf` 沒有這一行，要把它加進下一項附加的設定。這個補檔的分支在這次的 macOS 環境刪掉 base backup 裡的設定檔實跑過，Debian 主機本身沒有實跑。
4. **附加到副本 `postgresql.auto.conf` 的設定**：設定檔放在資料目錄裡的佈局（Homebrew 與從原始碼編譯的預設），base backup 帶著正式叢集的設定檔，副本照原樣啟動的話，會跟正式叢集聽同一個位置、把 WAL 歸檔到同一個 archive。`postgresql.auto.conf` 在 `postgresql.conf` 之後讀，後讀的設定會蓋過前面的同名設定，所以腳本把下表的設定附加在檔尾：

   | 設定                      | 控制什麼                                  | 預設值與它服務的情境                                                                                                                            | 這次的值與理由                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
   | ------------------------- | ----------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
   | `listen_addresses`        | 在哪些網路介面上接受 TCP 連線             | `localhost`：只接受本機的 TCP 連線，服務的是應用程式與資料庫在同一台主機、不必對外開放的安裝                                                    | 空字串：不開任何 TCP 埠，只能經由演練目錄裡的 Unix socket 連進來，設定了正式資料庫位址的應用程式連不到副本                                                                                                                                                                                                                                                                                                                                                                                                                   |
   | `unix_socket_directories` | Unix socket 檔放在哪個目錄                | 編譯時決定（Homebrew 是 `/tmp`，Debian 系的套件是 `/var/run/postgresql`），讓本機的用戶端不指定位置也找得到                                     | `$DRILL_ROOT/last`：要連副本的人必須明確指定這個目錄                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
   | `unix_socket_permissions` | Unix socket 檔的權限                      | `0777`：任何本機使用者都連得到 socket，再由 `pg_hba.conf` 決定准不准，服務的是本機有多個作業系統使用者要連資料庫的安裝                          | `0700`：只有執行演練的作業系統使用者連得到副本；副本裡是正式資料庫的資料，腳本補的 `pg_hba.conf` 又不驗證密碼，連線的人由這一項限定                                                                                                                                                                                                                                                                                                                                                                                          |
   | `port`                    | 連線埠，也決定 socket 檔的名字            | `5432`：用戶端不指定埠就連得到                                                                                                                  | `DRILL_PORT`（預設 5499）：跟正式叢集在同一台主機上時不衝突                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
   | `archive_mode`            | 寫滿的 WAL 檔要不要交給 `archive_command` | `off`；設定檔在資料目錄裡的佈局，副本從 base backup 繼承了正式叢集的 `on`                                                                       | `off`：副本 promote 之後開了一條新的時間線（timeline），歸檔的話會把新時間線的 history 檔與 WAL 寫進正式的 archive，而 `recovery_target_timeline` 的預設值 `latest` 讓下一次還原選 archive 裡最新的時間線，也就是演練副本的那一條。之後用演練之後才做的 base backup 還原時，演練的時間線在這份備份之前就分岔，PostgreSQL 拒絕啟動；用演練之前的 base backup 還原到演練之後的時間點時，重放走上演練的時間線，演練之後正式叢集的寫入不在裡面（從機制推論，依 PostgreSQL 文件 Continuous Archiving 一章的時間線說明，沒有實跑） |
   | `restore_command`         | recovery 時怎麼從 archive 取回一個 WAL 檔 | 空字串；有 `recovery.signal` 的還原（archive recovery）一定要設定它，空字串只適用於不從 archive 取 WAL 的啟動                                   | 從 `WAL_ARCHIVE` 複製；archive 在遠端時換成對應的取回指令，這種組合沒有實跑                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
   | `recovery_target_time`    | 重放到哪個時間點為止                      | 沒有設定：重放到 archive 裡最後一筆 WAL                                                                                                         | marker 夾住的 target time                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
   | `recovery_target_action`  | 重放到 target 之後做什麼                  | `pause`：停在 recovery 狀態等人執行 `pg_wal_replay_resume()`，PostgreSQL 文件寫明這個設定的用途是讓人先查詢資料、確認這個時間點是不是要的還原點 | `promote`：結束 recovery、開始接受寫入；腳本沒有人在旁邊確認，停在 `pause` 時它等不到 recovery 結束，升級預演也要一個能正常關機的叢集                                                                                                                                                                                                                                                                                                                                                                                        |

   `recovery.signal` 這個空檔讓 PostgreSQL 以「還原到 target」的模式啟動；沒有它時，上面幾個 recovery 設定不會生效，副本會以 base backup 結束時的狀態啟動。
5. **等 recovery 結束**：`pg_ctl -w` 在副本開始接受連線時就返回，而副本在重放到一致狀態之後就接受唯讀連線，這時還沒重放到 target。所以腳本另外輪詢 `pg_is_in_recovery()`，等它變成 `f`。這一段的時間隨 base backup 之後累積的 WAL 量增加，是輸出裡 `duration` 的主要部分。副本在 `pg_ctl` 返回之前或輪詢途中停掉時（WAL archive 缺的那一段離一致狀態近，副本還沒開始接受連線就停下；離得遠，副本先接受連線、重放到缺口才停下），印 `FAIL ... start:<restore.log 的路徑>`，原因寫在那份 log 裡。`RECOVERY_TIMEOUT`（預設 3600 秒，這次取的值）是等待的上限，到了上限還在 recovery 時印 `FAIL ... recovery-timeout:<restore.log 的路徑>`；base backup 之後累積的 WAL 多、重放超過一小時的叢集，把它拉長到上一次 `duration` 的幾倍。沒有這一項時，逾時的腳本會在還沒重放完的副本上查 marker，得到的 `0|0` 跟重放停錯位置分不開。
6. **驗證與輸出**：腳本先把副本關掉，再判斷驗證結果。驗證結果不是 `1|0` 時印 `FAIL ... validation:<值>`：`0|0` 是重放停在 `$marker` 之前，或 `recovery.signal` 沒有生效、副本以 base backup 結束時的狀態啟動；`1|1` 是 recovery 有進行而重放過了 target，`recovery_target_time` 沒有生效。用 `fail` 印出原因的步驟以外失敗時（例如連不上正式資料庫），ERR 的 `trap` 印 `FAIL ... line:<行號>`。腳本因為任何一種失敗結束時，EXIT 的 `trap` 檢查副本還在不在跑，在跑就把它關掉：留著的副本會佔住 `DRILL_PORT`，下一次演練的 `rm -rf` 也會刪到執行中的資料目錄。

這次實跑的輸出：

```text
OK drill-20261208T075251Z backup=base-20261208T075152Z target=2026-12-08 15:52:51.932383+08 duration=3s
```

`backup` 是這次用的 base backup，`target` 是 marker 夾住的時間，`duration` 是從寫 marker 到驗證完成的秒數。`target` 的時區取正式資料庫連線的 `TimeZone` 設定（實跑的叢集是 UTC+8，所以帶 `+08`）；值本身帶著時差，換算不會有歧義，要跟 PITR Restore Drill 那一篇一樣記成 UTC 時，在 `psql` 前面加 `PGTZ=UTC`。這一次的秒數來自幾百筆資料的實驗叢集；正式資料庫的 `duration` 隨 base backup 的大小與它之後累積的 WAL 量增加。PITR Restore Drill 那一篇〈RPO / RTO Evidence〉的 Restore duration 從開始還原算到驗證通過，還包含業務資料的驗證與 smoke test；`duration` 多了等 WAL 歸檔的那一段，少了那兩項驗證，拿每週的值當 Restore duration 的實測時要扣掉歸檔等待，再加上那兩項驗證的時間。副本的 `restore.log` 裡看得到重放停在哪裡：

```text
LOG:  starting point-in-time recovery to 2026-12-08 15:52:51.932383+08
LOG:  restored log file "000000010000000000000002" from archive
LOG:  recovery stopping before commit of transaction 737, time 2026-12-08 15:52:51.932605+08
LOG:  selected new timeline ID: 2
```

`recovery stopping before commit of transaction 737` 那一行的 transaction 是 target 之後的 `$marker-after`，它的 commit 時間比 target 晚，所以重放停在它之前。

## 還原演練在 WAL archive 缺一段時印出的結果

WAL archive 缺了 base backup 之後的任何一段時，重放到缺口就停下，到不了 target，還原演練印 `FAIL`。這次實跑把 archive 裡的 `000000010000000000000003` 移到別的目錄，再跑一次 `restore-drill.sh`：

```text
pg_ctl: could not start server
Examine the log output.
FAIL drill-20261208T075343Z start:/…/drills/last/restore.log
```

`restore.log` 裡寫的是：

```text
LOG:  consistent recovery state reached at 0/2000100
FATAL:  recovery ended before configured recovery target was reached
```

副本重放完 base backup 自己帶的 WAL、到了一致的狀態，接著要從 archive 取 `000000010000000000000003` 時取不到，到不了 target，PostgreSQL 拒絕以這個狀態啟動。真正的還原會停在同一個位置：這份 base backup 只還原得到缺口之前，缺口之後的寫入都不在。這時要做的是讓 `archive_command` 恢復正常，並立刻做一份新的 base backup，新的備份之後的時間點又能還原；從缺口開始到新的 base backup 之間的任何時間點，用這一套備份都還原不回來。這次缺的那一段緊接在一致狀態之後，副本還沒開始接受連線就停下，所以由 `pg_ctl` 印出 `could not start server`；缺口離一致狀態遠時，`pg_ctl` 先返回成功，副本在輪詢途中停下，印出的原因字串同樣是 `start:`（從 `pg_ctl -w` 在副本接受連線時就返回推論，這種缺口沒有實跑）。

`FAIL` 之後的原因字串與它代表的狀態：

| 原因字串                      | 代表的狀態                                                                                                                                                                              |
| ----------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `wal-not-archived:<檔名>`     | 剛寫滿的 WAL 檔沒有在等待時間內出現在 archive：`archive_command` 正在失敗重試或歸檔積壓（`pg_stat_archiver` 的 `failed_count` 在增加），或回報成功而沒有寫入（`failed_count` 沒有增加） |
| `no-base-backup:<目錄>`       | `BACKUP_ROOT` 底下沒有任何 `base-*` 目錄，產生 base backup 的排程沒有在跑或寫到別的目錄                                                                                                 |
| `start:<log 路徑>`            | 副本啟動失敗，或在重放途中停掉；log 裡是 `recovery ended before configured recovery target was reached` 時，archive 在 base backup 之後缺了一段                                         |
| `recovery-timeout:<log 路徑>` | 到了 `RECOVERY_TIMEOUT` 副本還在重放，要重放的 WAL 比上限能處理的多                                                                                                                     |
| `validation:0\|0`             | 重放停在 `$marker` 之前，或 `recovery.signal` 沒有生效                                                                                                                                  |
| `validation:1\|1`             | 重放過了 target，`recovery_target_time` 沒有生效                                                                                                                                        |
| `line:<行號>`                 | 上面幾種以外的步驟失敗，例如連不上正式資料庫；stderr 有那個指令自己的錯誤訊息                                                                                                           |

## 升級預演腳本：在還原副本上跑 pg_upgrade 與統計資訊重建

`upgrade-rehearsal.sh` 拿還原演練留下的副本當舊叢集，建一個新版本的空叢集，跑 `pg_upgrade` 的相容性檢查與實際升級，再重建統計資訊：

```bash
#!/usr/bin/env bash
# upgrade-rehearsal.sh：在 restore-drill.sh 留下的還原副本上跑一次大版本升級，
# 印一行 OK 或 FAIL，OK 帶 pg_upgrade 與重建統計資訊各花的時間。
# PGUSER 是舊叢集 initdb 時的 superuser；PGDATABASE 是要驗證的資料庫。
set -euo pipefail

OLD_BIN="${OLD_BIN:?舊版本的執行檔目錄}"
NEW_BIN="${NEW_BIN:?新版本的執行檔目錄}"
DRILL_ROOT="${DRILL_ROOT:?跟 restore-drill.sh 同一個目錄}"
PGUSER="${PGUSER:?舊叢集 initdb 時建立的 superuser}"
OLD_PORT="${DRILL_PORT:-5499}"
NEW_PORT=$((OLD_PORT - 1))

run="$DRILL_ROOT/last"
old="$run/data"
new="$run/new"
fail() { echo "FAIL upgrade $1"; exit 1; }
trap 'echo "FAIL upgrade line:$LINENO"' ERR
# 任何一步失敗而結束時，還在跑的舊副本與新叢集都關掉
trap '"$OLD_BIN/pg_ctl" -D "$old" status >/dev/null 2>&1 && "$OLD_BIN/pg_ctl" -D "$old" -m fast -s stop
  "$NEW_BIN/pg_ctl" -D "$new" status >/dev/null 2>&1 && "$NEW_BIN/pg_ctl" -D "$new" -m fast -s stop' EXIT
[ -f "$old/PG_VERSION" ] && [ ! -e "$new" ] || fail "no-fresh-copy:$run"

# 新叢集用舊叢集的 encoding 與 locale 建立，從還原副本讀（新版本是 15 以下時 pg_upgrade 要求兩邊相同）
"$OLD_BIN/pg_ctl" -D "$old" -l "$run/old.log" -w -s start
read -r enc collate ctype < <("$OLD_BIN/psql" -h "$run" -p "$OLD_PORT" -d template1 -XAtq -F ' ' -c \
  "SELECT pg_encoding_to_char(encoding), datcollate, datctype FROM pg_database WHERE datname = 'template0'")
"$OLD_BIN/pg_ctl" -D "$old" -m fast -s stop
"$NEW_BIN/initdb" -D "$new" -U "$PGUSER" --encoding="$enc" --lc-collate="$collate" --lc-ctype="$ctype" >"$run/initdb.log" 2>&1

cd "$run" # pg_upgrade 要求目前的目錄可寫，delete_old_cluster.sh 寫在這裡
upgrade=("$NEW_BIN/pg_upgrade" -b "$OLD_BIN" -B "$NEW_BIN" -d "$old" -D "$new" -U "$PGUSER" -p "$OLD_PORT" -P "$NEW_PORT" --socketdir="$run")
"${upgrade[@]}" --check >"$run/check.log" || fail "check:$run/check.log"
t0=$(date +%s)
"${upgrade[@]}" --link >"$run/upgrade.log" || fail "upgrade:$run/upgrade.log"
t1=$(date +%s)

"$NEW_BIN/pg_ctl" -D "$new" -l "$run/new.log" -w -s \
  -o "-c listen_addresses='' -c unix_socket_directories='$run' -c port=$NEW_PORT" start
"$NEW_BIN/vacuumdb" -h "$run" -p "$NEW_PORT" --all --analyze-in-stages >"$run/analyze.log" 2>&1
t2=$(date +%s)
got=$("$NEW_BIN/psql" -h "$run" -p "$NEW_PORT" -XAtq -c "SELECT count(*) > 0 FROM restore_markers")
"$NEW_BIN/pg_ctl" -D "$new" -m fast -s stop
[ "$got" = t ] || fail "validation:$got"

echo "OK upgrade $(cat "$old/PG_VERSION")->$(cat "$new/PG_VERSION") pg_upgrade=$((t1 - t0))s analyze=$((t2 - t1))s"
```

升級預演在還原副本上升級，原因是副本的系統目錄（catalog）、資料型別與 extension 跟正式叢集在 target time 時相同，`pg_upgrade` 的檢查看到的就是正式叢集會被檢查到的內容，而正式叢集完全不受影響。另一種做法是對還在運作的正式叢集直接跑 `pg_upgrade --check`（PostgreSQL 文件 pg_upgrade 一頁允許舊叢集執行中時只做檢查，這種做法沒有實跑），不需要副本與它的磁碟，換到的只有相容性檢查的結果，量不到升級與重建統計資訊的時間，這兩段時間是估算升級停機時間的材料。

每一段的作用與出錯時看到什麼：

1. **確認副本是新的**：`--link` 模式讓新叢集與舊叢集共用資料檔，`pg_upgrade` 在連結資料檔時把舊叢集的 `global/pg_control` 改名為 `pg_control.old`，升級跑完之後舊版本就啟動不了這份副本；新叢集啟動過之後，把檔名改回來也不安全，因為兩邊共用的資料檔已經被新版本寫過。所以每一次升級預演要接在一次新的還原演練之後；`$DRILL_ROOT/last/new` 已經存在（這份副本做過一次升級預演）時印 `FAIL upgrade no-fresh-copy:<目錄>`。
2. **新叢集用舊叢集的 encoding 與 locale 建立**：`pg_upgrade` 16 版起會把舊叢集的 encoding 與 locale 設到新叢集（PostgreSQL 16 的 release note），升級目標是 16 以上時這一步可以省；15 以下的 `pg_upgrade` 要求兩邊相同，不同時在檢查階段停下。腳本保留這一步，讓 `NEW_BIN` 指向哪個版本都適用：把副本短暫啟動一次，從 `template0` 讀出這三個值，再用它們跑新版本的 `initdb`。`-U "$PGUSER"` 讓新叢集的初始 superuser 跟舊叢集同名，`pg_upgrade` 用同一個使用者連兩邊。升級目標是 18 以上時，`initdb` 預設開啟 data checksums，而 `pg_upgrade` 要求新舊叢集的 checksums 設定相同；舊叢集沒有開（`pg_controldata` 的 `Data page checksum version` 是 0）時，`initdb` 要加 `--no-data-checksums`，否則每週都在檢查階段印 `FAIL upgrade check:`（PostgreSQL 18 的 release note，沒有實跑）。
3. **`--check` 之後才 `--link`**：同一組參數先加 `--check`，只做相容性檢查、不改兩個叢集的資料（它在新叢集的目錄建 `pg_upgrade_output.d` 放 log）；通過之後才執行升級。檢查不通過時印 `FAIL upgrade check:<check.log 的路徑>`。`-p`、`-P` 與 `--socketdir` 讓 `pg_upgrade` 在升級期間啟動的新舊兩個 server 用演練目錄的 socket 與不同的埠，不碰到正式叢集；新叢集的埠取 `DRILL_PORT` 減一，那個埠在主機上已經有人用時，改 `NEW_PORT` 那一行。`pg_upgrade` 預設的模式是複製資料檔（`--copy`），升級之後舊叢集原封不動，留著回退的路，代價是磁碟要多一份資料、時間隨資料量增加；`--link` 用硬連結（hard link）取代複製，升級時間主要隨物件（資料表、索引）的數量增加，跟資料量的關係不大，代價是舊叢集不能再啟動。預演的副本用完就丟，所以用 `--link`；正式升級打算用 `--copy`，或檔案系統支援時的 `--clone` 時，預演改用同一個模式，量到的時間才對得上（這兩種模式沒有實跑）。`--link` 與預設的複製模式在停機時間與硬體成本上的差別，在 major version upgrade 那一篇的〈Capacity / downtime trade-off〉。正式升級的 `pg_upgrade` 與 `vacuumdb` 帶 `--jobs` 平行處理時，預演也帶同樣的值，理由相同。
4. **重建統計資訊**：升級目標是 17 以下時，`pg_upgrade` 不把查詢規劃器（planner）用的統計資訊帶到新叢集，`upgrade.log` 的結尾寫的是：

   ```text
   Optimizer statistics are not transferred by pg_upgrade.
   Once you start the new server, consider running:
       /opt/homebrew/opt/postgresql@17/bin/vacuumdb -U lab_admin --all --analyze-in-stages
   ```

   沒有統計資訊時，planner 選錯執行計畫，查詢變慢（major version upgrade 那一篇的〈`ANALYZE` 沒跑、production query 性能崩〉）。`--analyze-in-stages` 分三輪由粗到細產生統計資訊，第一輪結束之後 planner 就有可用的統計資訊。腳本量的是三輪全部跑完的時間。18 版起 `pg_upgrade` 會把統計資訊帶過去（extended statistics 除外），`upgrade.log` 的結尾與建議的指令跟著不同，`vacuumdb` 也多了只補缺少的統計資訊的 `--missing-stats-only`；升級目標是 18 以上時，這一段的指令與 `analyze=` 量到的內容要照那一版的 release note 改（沒有實跑）。
5. **驗證與輸出**：在新叢集上查 `restore_markers` 有資料，確認升級之後資料讀得出來，再關掉新叢集。腳本因為失敗而結束時，EXIT 的 `trap` 關掉還在跑的舊副本與新叢集，理由同還原演練。

這次實跑的輸出：

```text
OK upgrade 16->17 pg_upgrade=3s analyze=0s
```

`pg_upgrade` 與 `analyze` 是兩段各自的秒數：`pg_upgrade` 從 `--check` 通過之後算到 `--link` 結束，不含 `--check`，因為正式升級時檢查可以在停機之前做；`analyze` 從新叢集啟動算到 `vacuumdb` 三輪跑完。實驗叢集只有幾張資料表與幾百筆資料，所以兩段都在幾秒內；正式資料庫的 `pg_upgrade` 秒數隨資料表與索引的數量增加，`analyze` 秒數隨資料量增加。升級的停機時間至少包含 `pg_upgrade` 那一段，加上統計資訊重建到查詢效能可以接受為止的時間；major version upgrade 那一篇的〈Capacity / downtime trade-off〉只把第一輪算進停機時間，`analyze` 是三輪的總和，所以它是統計資訊重建時間的上限。估算停機時間的人拿每週的值，讓估算跟著資料量更新。

## 升級預演在相容性檢查不通過時印出的結果

相容性檢查不通過時，`check.log` 寫出哪一項檢查失敗，以及列出問題物件的檔案在哪裡。這次實跑在正式叢集建了一張帶 `regproc` 欄位的資料表，跑一次還原演練之後再跑升級預演：

```sql
CREATE TABLE job_hooks (id int, handler regproc);
```

```text
FAIL upgrade check:/…/drills/last/check.log
```

`check.log` 裡失敗的那一段：

```text
Checking data type usage                                      failed check: Checking for reg* data types in user tables

Data type checks failed:
Your installation contains one of the reg* data types in user tables.
These data types reference system OIDs that are not preserved by
pg_upgrade, so this cluster cannot currently be upgraded.  You can
drop the problem columns and restart the upgrade.

A list of the problem columns is in the file:
    /…/drills/last/new/pg_upgrade_output.d/20261208T155409.242/tables_using_reg.txt
```

那個檔案列出問題欄位所在的資料庫、資料表與欄位：

```text
In database: appdb
  public.job_hooks.handler
```

`regproc` 這類型別存的是系統 catalog 的 OID，而 `pg_upgrade` 不保留這些 OID，所以它拒絕升級帶這類欄位的叢集。正式升級會停在同一項檢查；改掉這個欄位（例如改存函式名稱的 `text`）是一次 schema 變更，排在升級之前照一般的 migration 流程做。升級預演每週在副本上跑，這類阻擋升級的物件在它被建立之後的下一次預演就出現在 `FAIL` 裡，不必等到升級當天。

`--check` 檢查的是 `pg_upgrade` 自己做得到的項目：資料型別、catalog 的一致性、新版本是否提供舊叢集用到的函式庫（library）。應用程式送出的 SQL 是否還能在新版本執行、設定參數的預設值改了什麼、extension 新版本的行為差異，由人讀版本說明（release note）判斷，屬於升級前的盤點，寫在 major version upgrade 那一篇的〈Upgrade audit〉。

## 每週排程還原演練與升級預演：失敗的通知與排程停掉的偵測

`restore-drill.sh` 與 `upgrade-rehearsal.sh` 用同一行 cron 串起來，兩者都印 `OK` 才更新 `$DRILL_ROOT/last-ok` 的修改時間，並向體外的心跳服務送一次訊號：

```text
MAILTO=<收失敗通知的信箱>
30 3 * * 0  ( . /etc/pg-drill.env && /usr/local/bin/restore-drill.sh && /usr/local/bin/upgrade-rehearsal.sh && touch "$DRILL_ROOT/last-ok" && curl -fsS -m 10 "$DRILL_HEARTBEAT_URL" ) >>/var/log/pg-drill.log 2>&1 || echo "pg-drill FAIL: see /var/log/pg-drill.log"
```

`30 3 * * 0` 是每週日 03:30，挑正式叢集的離峰時段：還原演練要在正式資料庫寫兩筆 marker、切換一次 WAL 檔，並從 archive 讀回最新 base backup 之後的全部 WAL。這一行裝在資料目錄擁有者（Debian 系是 `postgres`）的 crontab：`pg_ctl` 與 `initdb` 拒絕以 root 執行，副本的 socket 權限 `0700` 也只讓這個使用者連得到。括號讓整串指令的輸出都寫進同一份 log；`&&` 讓還原演練失敗時升級預演不執行，升級預演只拿到還原成功的副本。`/usr/local/bin/` 是這次假設的腳本安裝位置，`/var/log/pg-drill.log` 要是這個使用者寫得進去的路徑，兩者換成自己的位置；`DRILL_HEARTBEAT_URL` 跟其他變數一起寫在 `/etc/pg-drill.env`。這一行沒有實跑：這次的環境沒有裝排程，實跑的是括號裡 `curl` 之前的那一串指令，還原演練與升級預演都印 `OK`、`last-ok` 被更新。

失敗的通知與排程停掉的偵測分開做，因為兩者在 log 裡留下的紀錄不同：

- **腳本印 `FAIL`**：括號裡的指令以非零的 exit 結束，`||` 之後的 `echo` 執行。cron 把工作印到 stdout 與 stderr 的輸出寄給 `MAILTO`，不看 exit；括號的輸出已經轉向 log，所以只有失敗時 `echo` 印的那一行會被寄出（依 crontab(5) 的說明，主機要能寄信，沒有實跑）。改用 systemd timer 時，由 `OnFailure=` 把非零的 exit 轉成通知；`OnFailure=` 的寫法與推播到手機的做法在 [服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/) 的〈第一層：systemd 原生 `OnFailure` 鉤子（不裝額外服務）〉。
- **排程本身停掉**（crontab 被改掉、主機重灌、cron daemon 沒啟動、主機整台停掉）：腳本沒有執行，就不會印 `FAIL`，log 也不再增加。這種情形要從演練主機以外發現：串接的最後一步用 `curl` 向體外的心跳服務送訊號，心跳服務的週期設 7 天、寬限設 1 天，超過沒收到訊號就通知。這是同一篇〈第三層：整台機器死掉怎麼辦（監控自己的盲點）〉的 dead-man's switch（心跳監控），心跳服務的選擇與週期、寬限的設法在那一節；這一步沒有實跑。演練主機本機上的檢查（例如本機監控代理定期跑的腳本）讀 `last-ok` 的修改時間：

  ```bash
  find "$DRILL_ROOT/last-ok" -mmin -11520 2>/dev/null | grep -q .
  ```

  `-mmin -11520` 選出修改時間在 11520 分鐘（8 天）以內的檔案，`grep -q .` 在 `find` 沒有選出任何檔案時以 exit 1 結束，`last-ok` 不存在時也一樣。8 天是每週一次的間隔加一天的寬限，排程改成每天時改成 `-2880`（2 天）。用分鐘而不用 `-mtime -8`，是因為 `-mtime` 把時間差換算成天數時，macOS 的 `find` 無條件進位、GNU `find` 捨去，同一個 `-8` 在兩邊差了一天（macOS 端照 `man find` 實跑過，GNU 端依 GNU findutils 的說明，沒有實跑）。這次實跑在 macOS 上把 `last-ok` 的修改時間分別改到 8.6 天前與 7.6 天前，這條指令依序以 exit 1 與 exit 0 結束；檔案不存在時以 exit 1 結束。這條檢查跑在演練主機上，主機整台停掉時它也跟著停，所以它補的是心跳以外的本機檢查，不取代心跳。

## 還原演練與升級預演降低與帶進的成本

逐一檢查成本面向時，還原演練與升級預演降低的是重複與遺忘、可見性兩個面向，帶進的是資源、財務與故障面的成本，知識成本則是兩邊都有：

| 成本面向     | 還原演練與升級預演帶來的變化                                                                                                                                                                                                                                                                                    |
| ------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 重複與遺忘   | 降低：還原與升級的步驟寫在腳本裡，每週執行一次。PostgreSQL 的設定方式改了（例如 12 版拿掉 `recovery.conf`）、腳本因此失效時，下一次排程執行時腳本就印 `FAIL`，失效在平時就被發現                                                                                                                                |
| 可見性       | 降低：WAL archive 缺段、base backup 不能用、有物件會擋下升級，原本要到還原或升級當天才看得到，現在還原演練與升級預演每週各印一行 `OK` 或 `FAIL`；排程停掉時，心跳服務收不到訊號而通知。marker 的驗證只確認還原停在 target，業務資料的不變量與應用程式的 smoke test 不在腳本裡，仍照 PITR Restore Drill 那一篇做 |
| 知識         | 兩邊都有：升級當天要查回的步驟寫在腳本裡，不必從頭查；讀懂腳本則要懂 recovery 的幾個設定（副本為什麼關掉 `archive_mode`、`recovery_target_action` 為什麼改成 `promote`）。release note 的判讀不在腳本裡，仍在升級前的盤點裡由人讀                                                                               |
| 資源         | 帶進：`DRILL_ROOT` 要放一份完整的 base backup 副本；複製副本與重放 WAL 時的磁碟 I/O，跟正式叢集在同一台主機時會搶同一組磁碟，所以排在離峰時段，或放在另一台主機                                                                                                                                                 |
| 財務         | 演練放在另一台主機時，多一台主機與它的磁碟的費用；放在正式叢集的主機上時沒有新的帳單，代價記在資源                                                                                                                                                                                                              |
| 等待         | 不適用：排程在離峰時段執行，沒有人要等它的結果才能繼續工作，結果在下一次查看 log 或收到通知時讀                                                                                                                                                                                                                 |
| 協作         | 不適用：`restore-drill.sh` 與 `upgrade-rehearsal.sh` 不跟其他人的程式或流程共用檔案，改它們不需要跟其他團隊協調                                                                                                                                                                                                 |
| 故障面與責任 | 帶進：還原演練每次刪掉 `$DRILL_ROOT/last`，`DRILL_ROOT` 指到一個底下已經有 `last` 這個名字的目錄時，那個 `last` 會被刪；副本沒有跟正式環境隔開時（沒關 `archive_mode`、聽正式叢集的位址），演練本身會影響下一次真正的還原，或讓應用程式連到副本                                                                 |
