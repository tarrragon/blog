---
title: "Debian 大版本升級與換機器寫成腳本：主機盤點、在副本上預演升級、在新主機上重建服務，以及用預期差異檔驗證"
date: 2026-12-22
description: "單台 Debian 主機要從 12（bookworm）升到 13（trixie）或搬到新主機、要在兩種做法之間選，或要定期找出主機上沒有紀錄的手動修改時，查怎麼把步驟寫成腳本、在副本或新主機上先跑一次，讓壞掉的服務、失效的核心參數與 /etc 底下漏帶的設定在動到正式主機之前就印成 FAIL"
weight: 3
tags: ["operations", "maintenance", "linux", "debian", "upgrade", "migration", "hands-on", "cost"]
---

> **事件說明**：2026-12-22 在 macOS 的 OrbStack 2.2.5 上，以 arm64 的 Debian 12（bookworm）與 Debian 13（trixie，13.8）虛擬機實測。操作是把一台跑小服務的 Debian 12 主機在副本上升級到 13，以及把同一個服務搬到一台新的 Debian 13 主機。OrbStack 的虛擬機共用 OrbStack 的核心，所以這次的重開機沒有換核心，也沒有經過 GRUB。

這篇把單台主機不常做的兩件工作，作業系統大版本升級與換機器，各寫成腳本，並在動到正式主機之前先跑一次。腳本寫的是 Debian 12 到 13，用在別的版本時要改代號，並重讀那一版的升級說明。內容依序是：

- 這兩件工作的成本為什麼適合用腳本降低，以及腳本本身怎麼過期。
- 實驗用的主機與示範服務，以及換成自己的主機時要改的檔案。
- 盤點（inventory，本篇指單台主機現況的清單，不是多台主機的名單）腳本把套件、設定檔、服務、排程、帳號、接聽的 port 與核心參數寫成文字檔；比對腳本列出兩份盤點的差異，並用預期差異檔濾掉已經確認過的。
- 升級腳本：升級前的檢查、換套件來源、下載、分兩段升級與這台主機自己的補救步驟；在副本上預演時印出的 `FAIL` 與各自的成因。
- 換機器的腳本：在舊主機打包、在新主機重建、服務帳號的 UID 在新主機被佔用時的處理、切換的順序，以及切回舊主機。
- 原地升級與換機器各自適合的條件。CPU 架構也要換，或主機落後兩個大版本時，換機器不必經過原地升級的步驟，升級腳本那一節可以略過。
- 每週比對盤點，找出套件、`/etc`、排程與帳號上沒有寫進腳本的手動修改。
- 這組腳本降低與帶進的成本。
- 有自己核心的主機在升級前後要另外查的開機項目，這次的環境沒有驗到。

安全更新與重開機的安排在 [長期上線主機的維護項目：會累積的資料、定期讀的 log、對外入口的盤點、安全更新、會到期的設定與檢查間隔的推算](/devops/operations/09-host-lifecycle/long-running-host-maintenance/)，支援期限（EOL）的評估與目標發行版的選擇在 [OS 與基礎軟體更換](/devops/infra/upgrade/os-base-software-upgrade/)。資料庫自己的大版本升級在 [PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade](/backend/01-database/vendors/postgresql/hands-on/scheduled-restore-and-upgrade-rehearsal/)，本篇的示範服務只用一個 SQLite 檔。

## 大版本升級與換機器的重複與遺忘成本

大版本升級與換機器的成本集中在重新查回步驟，也就是 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 界定的重複與遺忘成本。Debian 大約兩年出一個大版本；負責的人再做一次時，要重新查出套件來源怎麼改、哪些設定檔被手動改過、哪個服務依賴系統的 Python 版本。這些資訊分散在主機的 `/etc`、當時的終端機紀錄與人的記憶裡。寫成腳本之後，腳本是上次步驟的紀錄，盤點的輸出是主機現況的紀錄。

腳本本身也會過期，而且過期時不一定報錯。這次的盤點腳本第一版用 `cat /etc/sysctl.conf` 讀核心參數，在 Debian 12 上正常；升級到 13 之後這個檔案不存在，`cat` 失敗，`set -e` 讓腳本中途結束，沒有印出任何一行。螢幕上看起來像是沒有差異，實際上比對沒有執行。所以盤點、比對、驗證、升級、打包與重建這幾支腳本都照同一個約定寫：成功印一行 `OK`，失敗印一行 `FAIL` 並以非 0 結束，兩者都沒有印代表腳本自己壞了。

不常執行的腳本，過期要到下一次執行才被發現，而下一次執行就是正式升級的那一天。預演把這一次執行提前到副本或新主機上，失敗時正式主機還沒有任何改動。

## 實驗的主機、示範服務與要換成自己的檔案

三台虛擬機各代表一種角色：`upg-old` 是正在提供服務的 Debian 12 主機，`upg-rehearse` 是它的副本，`upg-new` 是空的 Debian 13 主機。

```bash
orbctl create -a arm64 -u ops debian:bookworm upg-old
orbctl create -a arm64 -u ops debian:trixie upg-new
# upg-old 裝好示範服務之後才複製
orbctl clone upg-old upg-rehearse && orbctl start upg-rehearse
```

`-a arm64` 是 CPU 架構，照主機的架構填；`-u ops` 是虛擬機裡的使用者名稱，沒有比較其他值。`orbctl clone` 對應到雲端主機上的做法，是替開機磁碟建快照，再用快照開一台新的主機（這次沒有實跑）。快照開出來的主機可能沿用原本的主機名稱，要先用 `hostnamectl set-hostname <新名稱>` 改名，因為升級腳本靠主機名稱確認自己在哪一台上執行。

副本帶著正式主機的全部排程、金鑰與連線設定，開機之後會照樣執行：cron 會寄信、背景工作會呼叫外部服務、備份腳本會寫進同一個備份位置。有這類工作的主機，副本第一次開機時先擋掉對外的連線（例如雲端防火牆只放行進來的 SSH），登入之後用 `systemctl disable --now <unit>` 停用 cron 與那幾個 unit，再放行對外連線，因為升級要連套件庫。只用 `systemctl stop` 的話，預演中途重開機時它們會再啟動。以金鑰辨識身分的連線（例如 WireGuard）也要停用：副本帶著同一把私鑰，連上之後對端會把封包改送到副本，正式主機的連線就中斷。

停用的 unit 在預演裡沒有驗到，因為兩份盤點都把它們記成停用，比對不會印出差異。副本驗證完之後，再擋掉一次對外連線，用 `systemctl start <unit>` 逐一啟動（以金鑰辨識身分的連線除外），從 `journalctl -u <unit>` 確認失敗的原因只有連不出去。cron 啟動之後不會立刻執行工作，所以 cron 的工作改成手動執行那一行指令、看它的輸出。驗完在仍擋掉連線的狀態下刪掉副本，免得留在本機佇列裡的信寄出去。這次的示範服務沒有對外的動作，所以沒有隔離，隔離與這項檢查都沒有實跑。

示範服務是一支只有 `/health` 的 Python 程式，依賴 venv（Python 的虛擬環境）裡的 `bottle`，資料放在 SQLite，由 systemd 啟動，前面接 nginx。主機上另外放了幾種手動修改：nginx 的主設定檔被改過、核心參數寫在 `/etc/sysctl.conf`、一個不是從 Debian 套件庫安裝的套件 `acme-agent`，以及一個被 hold（標記成不升級）的套件 `jq`。下面是在 `upg-old` 上以 root 執行的建置腳本：

```bash
#!/usr/bin/env bash
# seed-old.sh：在舊主機放一個小服務與常見的手動修改（只供實驗）
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq nginx python3-venv curl cron rsync sqlite3 iproute2 procps openssh-server jq >/dev/null
useradd --system --uid 990 --home /srv/notes --shell /usr/sbin/nologin notes
mkdir -p /srv/notes/data
cat > /srv/notes/app.py <<'PY'
import sqlite3
from bottle import route, run
DB = "/srv/notes/data/notes.db"
@route("/health")
def health():
    n = sqlite3.connect(DB).execute("select count(*) from notes").fetchone()[0]
    return f"ok notes={n}\n"
run(host="127.0.0.1", port=8081, quiet=True)
PY
sqlite3 /srv/notes/data/notes.db "create table notes(id integer primary key, body text); insert into notes(body) values('a'),('b'),('c');"
python3 -m venv /srv/notes/venv
/srv/notes/venv/bin/pip -q install bottle==0.13.4
/srv/notes/venv/bin/pip freeze > /srv/notes/requirements.txt
chown -R notes:notes /srv/notes
cat > /etc/systemd/system/notes.service <<'U'
[Unit]
Description=notes demo app
After=network.target
[Service]
User=notes
ExecStart=/srv/notes/venv/bin/python /srv/notes/app.py
Restart=on-failure
RestartSec=1
[Install]
WantedBy=multi-user.target
U
cat > /etc/nginx/sites-available/notes <<'N'
server {
    listen 80 default_server;
    location / { proxy_pass http://127.0.0.1:8081; }
}
N
ln -s /etc/nginx/sites-available/notes /etc/nginx/sites-enabled/notes
rm /etc/nginx/sites-enabled/default
sed -i 's/worker_connections 768/worker_connections 2048/' /etc/nginx/nginx.conf
echo 'net.core.somaxconn = 8192' >> /etc/sysctl.conf
sysctl -p /etc/sysctl.conf
echo '15 3 * * * notes sqlite3 /srv/notes/data/notes.db "pragma integrity_check" >/dev/null' > /etc/cron.d/notes-check
mkdir -p /root/deb/DEBIAN /root/deb/usr/local/bin
printf 'Package: acme-agent\nVersion: 1.0\nArchitecture: all\nMaintainer: lab <lab@example.com>\nDescription: vendor package outside Debian\n' > /root/deb/DEBIAN/control
printf '#!/bin/sh\necho acme\n' > /root/deb/usr/local/bin/acme-agent; chmod 755 /root/deb/usr/local/bin/acme-agent
dpkg-deb -b /root/deb /root/acme-agent_1.0_all.deb >/dev/null; dpkg -i /root/acme-agent_1.0_all.deb >/dev/null
apt-mark hold jq
systemctl daemon-reload; systemctl enable --now -q notes.service cron; systemctl reload nginx
sleep 2; curl -fsS http://127.0.0.1/health
```

其他腳本與清單存成檔案，放在每台主機的 `/root/hostops`（自己的主機用 `scp -r hostops <主機>:` 傳過去再搬），以下的指令都以 root 在這個目錄執行。要換成自己主機內容的檔案如下，其餘的腳本只需要在發行版的代號改變時修改：

| 檔案                 | 內容                                                               |
| -------------------- | ------------------------------------------------------------------ |
| `smoke.sh`           | 服務是否正常的檢查，本篇查 `/health` 回傳的筆數大於 0              |
| `post-upgrade.sh`    | 套件換完之後這台主機要補的步驟，由預演印出的失敗逐項加進來         |
| `upgrade-host.sh`    | 寫入新來源的那兩行 `URIs`，主機用業者或自己的鏡像站時要改          |
| `expect-upgrade.txt` | 原地升級的預期差異，每行一個正規表示式                             |
| `expect-replace.txt` | 換機器的預期差異                                                   |
| `packages.list`      | 新主機要裝的套件，每行一個                                         |
| `carry.list`         | 要從舊主機帶走的檔案，路徑相對於 `/`                               |
| `export-host.sh`     | 打包時處理資料的那幾行：停哪個服務、怎麼取得一致的備份檔、怎麼計數 |
| `build-host.sh`      | 建立服務帳號、還原資料與啟動服務的那幾行                           |

## 盤點腳本：把主機的現況寫成可以比對的文字檔

`host-inventory.sh` 把主機的現況寫成一組排序過的文字檔，升級前後、新舊主機各跑一次，兩份輸出就能逐行比對。

```bash
#!/usr/bin/env bash
# host-inventory.sh <輸出目錄>：把一台 Debian 主機的現況寫成一組排序過的文字檔（以 root 執行，只讀系統）
set -Eeuo pipefail
trap 'echo "inventory FAIL: 第 $LINENO 行的指令以非 0 結束"; exit 1' ERR
export LC_ALL=C PATH=/usr/sbin:/usr/bin:/sbin:/bin   # cron 給的 PATH 沒有 sysctl 所在的 /usr/sbin
OUT=${1:?用法：host-inventory.sh <輸出目錄>}
[ "$(id -u)" -eq 0 ] || { echo "inventory FAIL: 要以 root 執行"; exit 1; }
mkdir -p "$OUT"

. /etc/os-release
echo "$VERSION_CODENAME" > "$OUT/release.txt"
apt-mark showmanual | sort > "$OUT/packages-manual.txt"
apt-mark showhold | sort > "$OUT/packages-hold.txt"
apt list '?narrow(?installed, ?not(?origin(Debian)))' 2>/dev/null \
  | sed -n 's|/.*||p' | sort > "$OUT/packages-not-debian.txt"

# 套件附帶的設定檔（conffile）裡，內容跟套件原版不同或已經刪掉的；第三欄有 obsolete、remove-on-upgrade 標記的略過
dpkg-query -W -f='${Conffiles}\n' | awk 'NF==2 {print $2"  "$1}' \
  | { md5sum -c --quiet 2>/dev/null || true; } | sed 's/: FAILED.*//' | sort > "$OUT/etc-modified.txt"
# /etc 底下不屬於任何套件的檔案（自己放的，或安裝時產生的）
find /etc -xdev \( -type f -o -type l \) | sort > "$OUT/.etc-all"
cat /var/lib/dpkg/info/*.list | sort -u > "$OUT/.owned"
comm -23 "$OUT/.etc-all" "$OUT/.owned" \
  | grep -Ev '^/etc/(alternatives|ssl/certs|rc[0-9S]\.d|systemd/system/[^/]+\.(wants|requires))/' > "$OUT/etc-unowned.txt"

systemctl list-unit-files --state=enabled --no-legend --plain | awk '{print $1}' | sort > "$OUT/units-enabled.txt"
systemctl list-units --state=failed --no-legend --plain | awk '{print $1}' | sort > "$OUT/units-failed.txt"
{ ls /etc/cron.d; find /var/spool/cron/crontabs -type f -printf 'crontab:%f\n' 2>/dev/null; } | sort > "$OUT/cron.txt"
getent passwd | awk -F: '{print $1":"$3":"$4}' | sort > "$OUT/users.txt"
ss -H -lntup | awk '{split($7,p,"\""); print $1" "$5" "p[2]}' | sort -u > "$OUT/listen.txt"
# 設定檔裡寫的核心參數，以及核心現在的值
# （Debian 13 沒有 /etc/sysctl.conf，讀不到的檔案略過）
{ cat /etc/sysctl.conf /etc/sysctl.d/*.conf 2>/dev/null || true; } \
  | sed -n 's/^ *\([a-z][a-z0-9_.\/-]*\) *=.*/\1/p' | sort -u \
  | while read -r k; do v=$(sysctl -n "$k" 2>/dev/null || true); echo "$k=${v:-（讀不到）}"; done > "$OUT/sysctl-live.txt"
rm -f "$OUT/.etc-all" "$OUT/.owned"
echo "inventory OK: $(ls "$OUT" | wc -l) files in $OUT"
```

各個輸出檔記的內容與它在升級或換機時的作用：

| 輸出檔                                  | 內容與作用                                                                                                                                           |
| --------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `release.txt`                           | 發行版代號，比對腳本用它確認目錄裡是一份盤點                                                                                                         |
| `packages-manual.txt`                   | 手動安裝的套件（`apt-mark showmanual`），不含因依賴而裝的。映像檔預先裝的套件也可能被標成手動安裝，所以它是整理 `packages.list` 的起點，不能直接照用 |
| `packages-hold.txt`                     | 被 hold 的套件，升級時會停在舊版本                                                                                                                   |
| `packages-not-debian.txt`               | 目前的 Debian 套件庫裡沒有的套件：自己下載安裝的，或 Debian 已經不收的舊版本                                                                         |
| `etc-modified.txt`                      | 套件附帶、而內容被改過或刪掉的設定檔。升級時新舊版本會在這些檔案上衝突；換機器時，比對印出的 `-` 是還沒套到新主機的修改                              |
| `etc-unowned.txt`                       | `/etc` 底下不屬於任何套件的檔案。換機器時漏帶的設定要從這份清單找                                                                                    |
| `units-enabled.txt`、`units-failed.txt` | 開機時啟動的 unit，以及目前失敗的 unit。升級後服務沒有啟動時，差異出現在這裡                                                                         |
| `cron.txt`、`users.txt`、`listen.txt`   | cron 的檔名與有個人 crontab 的帳號、帳號的 UID 與 GID、接聽中的 TCP 與 UDP port 與程式。換機器時漏帶的排程、帳號與沒有接聽的服務，差異出現在這裡     |
| `sysctl-live.txt`                       | 設定檔裡提到的核心參數，以及核心現在的值。記現在的值，才看得出設定檔還在、值卻沒有生效                                                               |

`packages-not-debian.txt` 依主機上的套件索引判斷，所以要在更新到最新的小版本（point release，例如 12.15）之後才準。這次剛建好的虛擬機上，它多列了 `libexpat1`：映像檔裡裝的版本，在目前的套件庫裡已經找不到。跑過 `apt-get upgrade` 之後，這一行就消失了。Debian 13 的升級說明也寫了這類查詢不是百分之百準確（[Upgrades from Debian 12](https://www.debian.org/releases/trixie/release-notes/upgrading.en.html)）。

`etc-unowned.txt` 與 `cron.txt` 只記檔名或帳號，不記內容，所以自己寫的 unit 檔或個人 crontab 的內容被改掉時，盤點沒有差異。換機器時還有一種漏掉的方式：兩台主機都有、內容不同的檔案，在比對裡是同一行。`/etc/ssh/sshd_config`、`/etc/fstab` 與 `/etc/hosts` 屬於這一種（`dpkg -S` 查不到它們屬於哪個套件），舊主機上關掉密碼登入的設定沒有帶過去時，比對照樣印 `OK`，所以這幾個檔案要逐一用 `diff` 對照。

盤點也不涵蓋 `/etc` 以外的檔案：`/var/lib`（套件放資料的位置，例如資料庫與 Docker 的 volume）、`/var/www`、`/srv`、`/opt`、`/usr/local` 與家目錄，以及樣板 unit（名稱帶 `@`，例如 `wg-quick@wg0`）的開機啟動設定，換機器時要另外列出來。

## 比對腳本與預期差異檔：把確認過的差異跟新出現的差異分開

`compare-inventory.sh` 逐檔比對兩份盤點，每個差異印一行：`-` 是之前有、之後沒有，`+` 是之後才有。

```bash
#!/usr/bin/env bash
# compare-inventory.sh <之前> <之後> [預期差異檔]：逐項比對兩份盤點
# 預期差異檔每行一個延伸正規表示式，比對「<檔名> <-或+> <內容>」；# 開頭是註解
set -euo pipefail
export LC_ALL=C
A=${1:?}; B=${2:?}; ALLOW=${3:-/dev/null}
for d in "$A" "$B"; do [ -s "$d/release.txt" ] || { echo "compare FAIL: $d 不是一份盤點"; exit 2; }; done
rules=$(mktemp); trap 'rm -f "$rules"' EXIT
grep -Ev '^(#|$)' "$ALLOW" > "$rules" || true
n=0; ok=0
while read -r f; do
  [ -f "$B/$f" ] || { echo "compare FAIL: $B 沒有 $f，盤點不完整"; exit 2; }
  while IFS= read -r line; do
    if [ -s "$rules" ] && grep -Eqf "$rules" <<<"$line"; then ok=$((ok+1)); else echo "$line"; n=$((n+1)); fi
  done < <({ comm -23 "$A/$f" "$B/$f" | sed "s|^|${f%.txt} - |"; comm -13 "$A/$f" "$B/$f" | sed "s|^|${f%.txt} + |"; })
done < <(cd "$A" && ls ./*.txt | sed 's|^\./||')
if [ "$n" -eq 0 ]; then echo "compare OK: $ok expected"; else echo "compare FAIL: $n unexpected, $ok expected"; exit 1; fi
```

升級到下一個大版本時，服務正常的主機也會有幾十行差異，全部印出來的話，讀的人要在裡面找出服務壞掉的那一行。預期差異檔記下已經看過、確認不影響服務的差異，比對腳本只印剩下的，並以非 0 結束。每加一條規則，都要先在預演的輸出裡看過那一行；規則寫得太寬，之後同一類的損壞也會被濾掉。例如這次手動安裝的套件只有函式庫改名，所以寫成 `^packages-manual - lib`；主機上有手動安裝的 `libapache2-mod-php8.2` 這類套件時，同一條規則會把它的消失也濾掉，要改成逐一寫出完整的名稱。

`verify-host.sh` 把盤點、比對與服務檢查串成一次執行，`smoke.sh` 是服務檢查：

```bash
#!/usr/bin/env bash
# verify-host.sh <之前的盤點> <工作目錄> <預期差異檔>：重開機（或換機）之後驗證主機
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
BEFORE=${1:?}; WORK=${2:?}; EXPECT=${3:?}
bash "$HERE/host-inventory.sh" "$WORK/after"
rc=0
bash "$HERE/compare-inventory.sh" "$BEFORE" "$WORK/after" "$EXPECT" || rc=1
bash "$HERE/smoke.sh" || rc=1
[ "$rc" -eq 0 ] && echo "verify OK" || { echo "verify FAIL"; exit 1; }
```

```bash
#!/usr/bin/env bash
# smoke.sh：這台主機的服務有沒有在工作；換成自己的服務要檢查的項目
got=$(curl -fsS -m 5 http://127.0.0.1/health 2>&1) || { echo "smoke FAIL: /health: $got"; exit 1; }
case $got in "ok notes="[1-9]*) echo "smoke OK: $got";; *) echo "smoke FAIL: $got"; exit 1;; esac
```

比對與服務檢查各抓到不同的失敗。比對會列出 `smoke.sh` 沒有檢查的項目，例如核心參數退回預設值；`smoke.sh` 確認程式回傳得出資料，盤點不涵蓋這一項。每晚寄報表這類不接聽 port 的排程工作，兩者都驗不到，要在 `smoke.sh` 加一項：手動執行一次那個工作，確認它的輸出。

## 升級腳本：升級前的檢查、換套件來源、分兩段升級與各步驟的替代做法

`upgrade-host.sh` 的步驟照 Debian 13 升級說明的順序：更新到 12 的最新小版本、檢查套件狀態、換套件來源、先做不增刪套件的升級，再做完整升級。副本與正式主機跑同一支腳本，預演的結果才適用於正式主機。說明裡另外有幾項這支腳本不檢查，要自己先看：

- **把套件釘在某個版本或來源的設定（pinning）**：會擋住升級，寫在 `/etc/apt/preferences` 與 `/etc/apt/preferences.d/`。
- **剩餘的磁碟空間**：`df -h / /var`。空間不足時，升級會停在半途。
- **核心的 metapackage**：`dpkg -l 'linux-image-*'` 列出的名稱裡要有不帶版本號的那一個（例如 `linux-image-arm64`），少了它，升級不會帶進新的核心。
- **會自動重啟服務的監控程式**：升級期間先停掉。
- **主機上裝的服務**：升級說明的第 5 章（[Issues to be aware of for trixie](https://www.debian.org/releases/trixie/release-notes/issues.en.html)）逐一列出 RabbitMQ、MariaDB、Dovecot 這類服務升級前要做的事，從裡面找出自己裝了的那幾項。

主機有自己的核心時（多數雲端主機屬於這一種），另外有幾項跟開機有關，漏掉時主機可能開不了機或沒有網路。執行腳本之前要查的是 `/boot` 的空間，以及序列主控台的登入；腳本印出 `upgrade OK` 之後、重開機之前要查的是網路介面的新名稱、arm64 雲端映像檔的 `grub-cloud-arm64` 與加密檔案系統的 `systemd-cryptsetup`。每一項的查法在〈有自己核心的主機要另外查的開機項目〉那一節，這次的實驗環境沒有自己的核心，沒有驗到。

```bash
#!/usr/bin/env bash
# upgrade-host.sh <主機名稱> <工作目錄>：把這台 Debian 12 升到 13。副本與正式主機跑同一支
set -Eeuo pipefail
export LC_ALL=C DEBIAN_FRONTEND=noninteractive
FROM=bookworm; TO=trixie
HOST=${1:?用法：upgrade-host.sh <主機名稱> <工作目錄>}; WORK=${2:?}
HERE=$(cd "$(dirname "$0")" && pwd)
STEP=start
fail() { echo "upgrade FAIL [$STEP]: $*"; exit 1; }
trap 'fail "指令以非 0 結束，看 $WORK/upgrade.log"' ERR
[ "$(id -u)" -eq 0 ] || fail "要以 root 執行"
[ "$(hostname)" = "$HOST" ] || fail "這台是 $(hostname)，不是 $HOST"
mkdir -p "$WORK"
log() { "$@" >> "$WORK/upgrade.log" 2>&1; }
step() { STEP=$1; echo "$1" > "$WORK/step.txt"; }          # 記下做到哪一步，重跑時讀得到
last=$(cat "$WORK/step.txt" 2>/dev/null || echo 沒有紀錄)
APT=(apt-get -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold)

STEP=preflight
. /etc/os-release
[ "$VERSION_CODENAME" = "$FROM" ] || fail "目前是 $VERSION_CODENAME，這支腳本只處理 $FROM 到 $TO（上一次停在 [$last]）"
SRC=/etc/apt/sources.list.d/debian.sources
case $last in download|pause)                                # 還沒裝 13 的套件：把 12 的來源搬回原處再重來
  if grep -qs "^Suites: $TO" "$SRC"; then rm -f "${SRC:?}"; fi
  [ ! -f "/etc/apt/sources.list.$FROM" ] || mv "/etc/apt/sources.list.$FROM" /etc/apt/sources.list
  [ ! -f "/etc/apt/sources.list.deb822.$FROM" ] || mv "/etc/apt/sources.list.deb822.$FROM" "$SRC";;
esac
! grep -qsE "^[^#]*\b($TO|stable)\b" /etc/apt/sources.list "$SRC" \
  || fail "Debian 的套件來源指向 $TO 或 stable（上一次停在 [$last]）"
others=$(find /etc/apt/sources.list.d -type f \( -name '*.list' -o -name '*.sources' \) ! -name debian.sources | xargs)
[ -z "$others" ] || fail "還有其他套件來源：$others"
step preflight; : > "$WORK/upgrade.log"
log apt-get update
log "${APT[@]}" upgrade --with-new-pkgs       # 先到 12 的最新小版本，含改了套件名稱的新核心
[ -z "$(dpkg --audit)" ] || fail "dpkg --audit 有未完成的套件"
held=$(apt-mark showhold | xargs)
[ -z "$held" ] || fail "套件被 hold：$held"
foreign=$(apt list '?narrow(?installed, ?not(?origin(Debian)))' 2>/dev/null | sed -n 's|/.*||p' | xargs)
[ "$foreign" = "${EXPECT_FOREIGN:-}" ] || fail "非 Debian 來源的套件：$foreign（確認過的列進 EXPECT_FOREIGN）"
comps=$({ grep -rhoE '\b(main|contrib|non-free|non-free-firmware)\b' /etc/apt/sources.list /etc/apt/sources.list.d 2>/dev/null || true; } | sort -u | xargs)
[ -n "$comps" ] || fail "讀不到目前套件來源的元件（main、contrib…）"
log bash "$HERE/host-inventory.sh" "$WORK/before"

step download; T0=$(date +%s)
[ ! -f /etc/apt/sources.list ] || mv /etc/apt/sources.list "/etc/apt/sources.list.$FROM"
[ ! -f "$SRC" ] || mv "$SRC" "/etc/apt/sources.list.deb822.$FROM"
cat > "$SRC" <<S
Types: deb
URIs: https://deb.debian.org/debian
Suites: $TO $TO-updates
Components: $comps
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg

Types: deb
URIs: https://security.debian.org/debian-security
Suites: $TO-security
Components: $comps
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg
S
log apt-get update
log "${APT[@]}" full-upgrade --download-only
T1=$(date +%s)

step pause
if [ -n "${PAUSE_BEFORE_INSTALL:-}" ]; then
  echo "upgrade NOTE: 盤點與下載完成；停服務、做快照之後按 Enter 開始安裝"; read -r _
fi
T2=$(date +%s)

step minimal-upgrade; log "${APT[@]}" upgrade --without-new-pkgs
step full-upgrade;    log "${APT[@]}" full-upgrade
step post-upgrade
if [ -f "$HERE/post-upgrade.sh" ]; then log bash "$HERE/post-upgrade.sh"; else echo "upgrade NOTE: 沒有 post-upgrade.sh，略過這台主機的補救步驟"; fi
step autoremove;      log apt-get -y autoremove
T3=$(date +%s)

step verify
[ "$(. /etc/os-release; echo "$VERSION_CODENAME")" = "$TO" ] || fail "升級後仍不是 $TO"
[ -z "$(dpkg --audit)" ] || fail "dpkg --audit 有未完成的套件"
find /etc -name '*.dpkg-dist' -o -name '*.dpkg-new' -o -name '*.dpkg-bak' -o -name '*.ucf-dist' | sort > "$WORK/conf-to-merge.txt"
step done
echo "upgrade OK: download=$((T1-T0))s install=$((T3-T2))s conf-to-merge=$(wc -l < "$WORK/conf-to-merge.txt")；重開機之後跑 verify-host.sh"
```

各步驟的選擇與換一種做法時的結果：

- **主機名稱當引數**：腳本比對它與 `hostname`，不同就停。副本與正式主機的終端機同時開著時，這一項擋下在錯的主機上執行。這次在副本上填了 `upg-old`，腳本印 `upgrade FAIL [start]: 這台是 upg-rehearse，不是 upg-old`。工作目錄放盤點與 log，這次填 `/root/up`。
- **先更新到 12 的最新小版本**：升級說明假設系統已經在最新的小版本。它另外提到 12 的舊版 OpenSSH 在遠端升級中斷時可能連不回去，要先更新到修正過的版本；這一步會一起更新（[Issues to be aware of for trixie](https://www.debian.org/releases/trixie/release-notes/issues.en.html)）。
- **被 hold 的套件要先由人決定**：hold 讓 apt 不升級這個套件，用在要停在某個版本的情形，預設沒有套件被 hold。升級說明建議先解除，因為升級必要的套件被 hold 時，升級會失敗。用 `apt-mark unhold <套件>` 解除之後，它會跟著升到 13 的版本；要留在舊版本時，這支腳本沒有放行的選項，得先確認那個版本在 13 上能用，再改掉 `held` 那一項檢查（沒有實跑）。
- **非 Debian 來源的套件要先由人決定**：確認供應商支援 13，確認過的名稱用環境變數 `EXPECT_FOREIGN` 列出，例如 `EXPECT_FOREIGN=acme-agent`；有好幾個時以空白分隔，整串加引號，順序照腳本印出的。印出 `linux-image-*` 或 `lib*` 時，先查它是不是 Debian 已經從套件庫換掉的舊版本，跟前面的 `libexpat1` 同一種情形：核心每次更新都換套件名稱，舊核心留在主機上。先重開機換到新核心，再跑 `apt-get autoremove`；它會多留前一版的核心，仍被列出時，用 `apt-get purge <套件>` 移除，或列進 `EXPECT_FOREIGN`（依 apt 的原始碼與套件的命名方式，這次的環境沒有核心套件，沒有實跑）。從 `bookworm-backports` 裝的套件也算 Debian 來源，不會列出來。
- **第三方的套件來源要先停用**：`sources.list.d` 裡 `debian.sources` 以外的來源檔會擋下升級。把檔名結尾改成 `.disabled`，apt 就不讀它，升級之後再換成供應商給 13 的來源（示範主機沒有第三方來源，沒有實跑）。
- **換套件來源**：腳本把 13 的來源寫進 `/etc/apt/sources.list.d/debian.sources`，原本的 `sources.list` 與 `debian.sources` 移到 `/etc/apt/sources.list.bookworm` 與 `/etc/apt/sources.list.deb822.bookworm`，apt 不讀移走的檔案。`$comps` 是從原本的來源讀出的元件（component，套件庫依授權分的區，例如 `main`、`contrib`）；寫死成 `main` 的話，從 `contrib` 裝的套件升級之後沒有來源，不再收到更新（從 apt 的行為推論，沒有實跑）。網址寫成 Debian 的官方位址，主機原本用鏡像站時要改掉這兩行 `URIs`；Debian 官方的雲端映像檔把網址寫在 `/etc/apt/mirrors/` 底下的檔案，照移走的 `debian.sources` 填回去。
- **下載跟安裝分開**：`--download-only` 把 13 的套件先抓到本機，服務在這段時間照常運作，下載中斷時主機上還沒有裝 13 的套件。腳本印的 `install` 秒數是換 13 的套件的時間，不含重開機。服務受影響的時間還要加上更早的一段：更新到 12 的最新小版本時，被更新的服務也可能重啟，要縮短它，就在維護時段之前先更新。加上 `PAUSE_BEFORE_INSTALL=1` 時，腳本下載完會停下來等人按 Enter，停服務與做快照排在這裡，下載就不算進停機時間；預設不停，適合沒有人看著的預演。`install` 裡的 `post-upgrade.sh` 要從 PyPI 下載 Python 套件，仍然需要網路。
- **停在半途之後重跑**：腳本每做一步，就把步驟名稱寫進 `<工作目錄>/step.txt`，所以印出 `FAIL` 或連線中斷之後，都是把同一條指令（含同一個工作目錄與環境變數）再執行一次。連線中斷時，先用 `pgrep -af upgrade-host.sh` 確認上一次執行已經結束；還在執行時不重跑，用 `tmux attach` 接回去。重跑的結果有兩種：
  - 上一次停在 `[preflight]`、`[download]` 或 `[pause]`：還沒有裝 13 的套件，腳本把 12 的來源搬回原處，從頭做起。停在 `[pause]` 時已經停掉的服務，重跑之前先用 `systemctl start` 啟動，否則新的盤點會少掉那個服務的 port。
  - 上一次停在更後面的步驟：主機停在兩個版本之間，腳本印 `upgrade FAIL [preflight]` 與上一次停下的步驟，不往下做，因為從頭重跑會用升級到一半的狀態蓋掉升級前的盤點。副本刪掉重來；正式主機看 `<工作目錄>/upgrade.log` 修好那一項，先跑 `dpkg --configure -a` 補完裝到一半的套件，再手動執行那一步與它之後的步驟，依序是 `apt-get upgrade --without-new-pkgs`、`apt-get full-upgrade`、`bash post-upgrade.sh`、`apt-get autoremove`，重開機之後跑 `verify-host.sh`（這幾行沒有實跑）。修不好時還原快照。

  原本的來源就寫成 `stable` 時，腳本也會停下，因為 `stable` 現在指的是 13，更新到 12 的最新小版本那一步會直接裝 13 的套件；把 `/etc/apt/sources.list` 或 `debian.sources` 裡的 `stable` 改寫成 `bookworm` 再執行。來源是 `trixie` 而腳本印 `[沒有紀錄]` 時，先確認工作目錄填的是上一次那一個。
- **分兩段升級**：`upgrade --without-new-pkgs` 只升級不必新增或移除其他套件的那些，`full-upgrade` 再處理其餘的。升級說明分兩段的理由是，直接做完整升級有時會移除大量想保留的套件。
- **`DEBIAN_FRONTEND=noninteractive`**：套件的安裝程式預設會在終端機提問，設成 `noninteractive` 時不提問、採用預設答案。
- **`--force-confdef` 與 `--force-confold`**：dpkg 遇到被改過、而新版本也有變動的設定檔時，預設會停下來問要保留哪一版，這個預設適合有人在終端機前操作的升級（從它停下來等回答的行為推論）。腳本執行時沒有人回答，所以指定：有預設處理的照預設，其餘保留目前的檔案，新版本另存成 `.dpkg-dist`。保留舊檔讓服務先照原本的設定啟動，代價是新版的設定沒有套用，所以腳本印出還沒合併的檔案數 `conf-to-merge`，檔名在 `<工作目錄>/conf-to-merge.txt`。前一次升級留下的同類檔案也會算進來，升級之前先清掉。
- **`autoremove`**：移除不再有套件依賴的舊函式庫與 `python3.11`。省略它時，這些套件留在主機上，不再收到安全更新，也會出現在 `packages-not-debian.txt`。

遠端執行時，連線中斷可能讓升級停在半途。升級說明建議在 `tmux` 或 `screen` 裡執行，並先準備好序列主控台。這次是從本機執行，沒有實跑這兩項。

## 在副本上預演升級：venv 的套件讀不到、/etc/sysctl.conf 不再生效、nginx 設定停在舊版，與各自的處理

預演在副本上依序執行升級、重開機與驗證，指令是：

```bash
EXPECT_FOREIGN=acme-agent bash upgrade-host.sh upg-rehearse /root/up
# 有自己核心的主機，重開機之前先查網路介面名稱、grub-cloud-arm64 與 systemd-cryptsetup
reboot
# 重新登入之後
bash verify-host.sh /root/up/before /root/up expect-upgrade.txt
```

`upg-rehearse` 換成 `hostname` 印出的名稱。`/root/up` 是工作目錄，升級腳本在換套件來源之前把升級前的盤點寫在它底下的 `before`，驗證腳本把升級後的盤點寫在 `after`，所以每一台主機的升級用一個新的工作目錄，同一次升級停在半途之後重跑時才沿用原本的。驗證的第三個引數是預期差異檔；第一次預演還沒有這份檔案，填 `/dev/null`，差異就全部印出來。

驗證排在重開機之後，因為盤點讀的是核心現在的值與正在執行的服務。升級完還沒重開機時，核心參數仍是上次開機載入的值，還沒重啟的服務也仍用舊的程式，重開機之後才出現的失敗在這時驗不到（從機制推論，沒有實跑）。

第一次預演在升級前的檢查停了兩次，處理完之後，升級本身成功，服務卻沒有恢復。

升級前的檢查各停在一個需要人決定的項目：

```text
upgrade FAIL [preflight]: 套件被 hold：jq
upgrade FAIL [preflight]: 非 Debian 來源的套件：acme-agent（確認過的列進 EXPECT_FOREIGN）
```

這次的 `jq` 不需要停在舊版本，所以用 `apt-mark unhold jq` 解除。再把 `acme-agent` 列進 `EXPECT_FOREIGN` 之後，升級跑完，印出 `upgrade OK`，`conf-to-merge` 是 2。重開機之後跑 `verify-host.sh`，結果是 `FAIL`。這時還沒有 `post-upgrade.sh`，預期差異檔填 `/dev/null`，差異共 28 行。下面是跟服務有關的幾行，以及服務檢查的結果：

```text
etc-unowned + /etc/nginx/nginx.conf.dpkg-dist
etc-unowned + /etc/sysctl.conf.dpkg-bak
listen - tcp 127.0.0.1:8081 python
sysctl-live - net.core.somaxconn=8192
units-failed + notes.service
compare FAIL: 28 unexpected, 0 expected
smoke FAIL: /health: curl: (22) The requested URL returned error: 502
verify FAIL
```

apt 判定這次升級成功，因為每個套件都裝好了；以下各項都在 apt 檢查的範圍以外：

- **venv 裡的套件讀不到**：`journalctl -u notes` 印的是 `ModuleNotFoundError: No module named 'bottle'`。venv 裡的 `python` 是指向系統 `python3` 的連結，升級之後變成 3.13，而 `bottle` 裝在 venv 的 `lib/python3.11` 底下，3.13 不讀那個目錄。用系統 Python 建的 venv，在系統換 Python 版本時都要重建。
- **核心參數退回預設值**：Debian 13 不再讀 `/etc/sysctl.conf`，升級把改過的那一份改名成 `/etc/sysctl.conf.dpkg-bak`，`net.core.somaxconn` 從 8192 變回 4096。`smoke.sh` 只查 `/health`，不讀核心參數，所以只有比對印得出這一項。
- **nginx 的設定停在舊版**：dpkg 保留了自己改過的那一份 `nginx.conf`，把 13 的版本放在 `.dpkg-dist`。兩份的差異除了自己改的 `worker_connections`，還有 13 的改動：拿掉 TLS 1.0 與 1.1、設定 `server_tokens off`、把 `ssl_prefer_server_ciphers` 改成 `off`，並加上 `worker_cpu_affinity auto`。只保留舊檔的話，服務照常運作，而這些改動都沒有套用。

處理的時機依 12 是否支援新的寫法而定。12 與 13 都支援的，在正式主機上先改，升級當天就少一項變動。`/etc/sysctl.d/` 屬於這一種：兩個版本都讀它底下的 `.conf` 檔，依檔名排序讀取，後讀的檔案覆蓋先讀的，所以檔名用 `90-` 開頭讓它排在後面。這次把核心參數搬到 `/etc/sysctl.d/90-local.conf`；示範主機只改過 `net.core.somaxconn`（listen 佇列長度的上限）這一項，自己的主機要把 `/etc/sysctl.conf` 裡每一項生效中的設定都搬過去：

```bash
sed -i '/^net.core.somaxconn/d' /etc/sysctl.conf
echo 'net.core.somaxconn = 8192' > /etc/sysctl.d/90-local.conf
sysctl --system
sysctl -n net.core.somaxconn   # 應該印 8192
```

只能在套件換完之後做的，寫進 `post-upgrade.sh`：

```bash
#!/usr/bin/env bash
# post-upgrade.sh：套件換完之後、重開機之前，這台主機自己要補的步驟（由預演的 FAIL 逐項加進來）
set -euo pipefail
# venv 的 site-packages 綁在 python3.11，換成 3.13 之後要重建
python3 -m venv --clear /srv/notes/venv
/srv/notes/venv/bin/pip -q install -r /srv/notes/requirements.txt
chown -R notes:notes /srv/notes/venv
# nginx.conf 改用 13 的版本，再套回這台的修改
if [ -f /etc/nginx/nginx.conf.dpkg-dist ]; then
  mv /etc/nginx/nginx.conf.dpkg-dist /etc/nginx/nginx.conf
fi
sed -i 's/worker_connections 768;/worker_connections 2048;/' /etc/nginx/nginx.conf
nginx -t
```

重建 venv 用的 `requirements.txt` 要在升級前就存在，建置腳本裡用 `pip freeze` 產生。含有 C 擴充的套件重建時，需要對應 Python 3.13 的 wheel（預先編譯好的套件檔）或編譯工具；`bottle` 是純 Python，這次沒有碰到。

預演過的副本已經是 Debian 13，不能再拿來跑升級。在 `upg-old` 上解除 `jq` 的 hold、搬好核心參數，並把寫好的 `post-upgrade.sh` 放進 `upg-old` 的 `/root/hostops`：在副本上寫的檔案會跟著副本一起刪掉。之後刪掉副本再重新複製一台：

```bash
orbctl delete -f upg-rehearse
orbctl clone upg-old upg-rehearse && orbctl start upg-rehearse
```

在新的副本上再跑一次升級、重開機與驗證。這次服務恢復了，剩下的差異逐行確認之後寫成 `expect-upgrade.txt`：

```text
# 12 到 13 的預期差異；每一條都是在預演裡看過、確認不影響服務之後才加的
^release [-+]
# upgrade-host.sh 換掉的套件來源
^etc-unowned [-+] /etc/apt/sources\.list
# 升級過程產生的檔案
^etc-unowned \+ /etc/(\.updated|locale\.conf|vconsole\.conf|tmpfiles\.d/tmp\.conf|apparmor\.d/local/usr\.sbin\.dhclient)$
^etc-unowned \+ /etc/systemd/user/sockets\.target\.wants/ssh-agent\.socket$
# 函式庫改名（64 位元時間的轉換，名稱結尾多了 t64）與留下來的舊函式庫
^packages-manual - lib
^packages-not-debian \+ lib
^units-enabled \+ (exim4|sshd-keygen)\.service$
# 升級前就失敗、升級後恢復的 unit
^units-failed -
```

規則的內容依映像檔與裝的套件而變，要從自己的預演整理。補上 `post-upgrade.sh` 與這份預期差異檔之後，從空的虛擬機重跑一次，副本印出：

```text
upgrade OK: download=274s install=60s conf-to-merge=0；重開機之後跑 verify-host.sh
inventory OK: 12 files in /root/up/after
compare OK: 22 expected
smoke OK: ok notes=3
verify OK
```

`download` 與 `install` 的秒數依網路、磁碟與套件數而變，要用自己的副本量。

副本印出 `verify OK` 之後，才輪到正式主機，步驟是：

1. 把副本上的 `/root/hostops` 整個目錄放到正式主機，裡面含預演整理出的 `post-upgrade.sh` 與 `expect-upgrade.txt`。少了它們，正式主機會重現第一次預演的失敗。
2. 遠端執行時先開 `tmux`，免得連線中斷時腳本停在半途。服務照常運作時執行升級腳本，多加一個 `PAUSE_BEFORE_INSTALL=1`，主機名稱換成正式主機的 `hostname`，工作目錄用新的。盤點要在服務運作時做：先停服務的話，升級前的盤點少了那個服務的 port，重開機之後正常的服務反而被印成差異。

   ```bash
   PAUSE_BEFORE_INSTALL=1 EXPECT_FOREIGN=acme-agent bash upgrade-host.sh <正式主機的 hostname> /root/up
   ```

3. 腳本印出 `upgrade NOTE` 停下之後，另開一個終端機，用 `systemctl stop` 停掉會寫入資料的服務（不用 `disable`，否則重開機之後不會啟動），替開機磁碟做快照，或確認有一份驗證過的整機備份，再回到腳本的終端機按 Enter 開始安裝。升級失敗時沒有降回 12 的步驟，回復只能靠快照，而快照之後的寫入會遺失，所以快照排在停止寫入之後。由 Debian 套件提供的服務停掉之後，升級途中會被套件的安裝程式重新啟動（這次停掉的 nginx 在升級完、重開機之前就已經在執行），所以資料庫這類服務要另外在防火牆擋掉對外的 port，到驗證完才放行。還原快照得到的是停在 `[pause]` 的主機，套件仍是 12 的，服務會隨開機啟動；要再升級時照〈停在半途之後重跑〉那一項用同一個工作目錄重跑。
4. 印出 `upgrade OK` 之後，跟副本一樣重開機、驗證。

這次在扮演正式主機的機器上照這個順序跑過，在停下的位置停掉 `notes.service`，重開機之後服務自己啟動，印出 `compare OK: 22 expected` 與 `verify OK`；快照沒有實跑。升級成功之後再執行一次，腳本停在 `目前是 trixie，這支腳本只處理 bookworm 到 trixie（上一次停在 [done]）`，不會重做。

## 換機器：在舊主機打包、在新主機重建

換機器的腳本分成兩支：`export-host.sh` 在舊主機上打包，`build-host.sh` 在空的新主機上重建。這一節的舊主機是還在 Debian 12 的 `upg-old`：核心參數已經搬到 `90-local.conf`，還沒有做前一節的升級。

要帶走的檔案寫在 `carry.list`，從舊主機的盤點整理：`etc-unowned.txt` 裡自己放的檔案逐一列入，`etc-modified.txt` 裡改過的設定檔整份帶走，或像 `nginx.conf` 一樣把修改寫進 `post-upgrade.sh`；盤點不涵蓋的目錄（〈盤點腳本〉那一節列的 `/var/lib`、`/var/www` 等）與個人 crontab 自己列，其中資料庫的目錄不直接複製，用那個資料庫的匯出指令。這次的清單是：

```text
etc/nginx/sites-available/notes
etc/nginx/sites-enabled/notes
etc/sysctl.d/90-local.conf
etc/systemd/system/notes.service
etc/cron.d/notes-check
srv/notes/app.py
srv/notes/requirements.txt
srv/notes/data
```

要裝的套件寫在 `packages.list`，從 `packages-manual.txt` 拿掉映像檔預先裝的套件整理出來：

```text
nginx
python3-venv
curl
cron
rsync
sqlite3
jq
iproute2
procps
openssh-server
```

清單沒有列到的內容不會出現在新主機上。`nginx.conf` 不在 `carry.list` 裡，因為 `build-host.sh` 會執行 `post-upgrade.sh`，把 `worker_connections` 的修改套到 13 的那一份上；只換機器、不做原地升級時也要寫這一支，內容在〈在副本上預演升級〉那一節。兩支腳本是：

```bash
#!/usr/bin/env bash
# export-host.sh <輸出目錄> [--final]：在舊主機上打包換機要帶走的檔案；--final 先停掉寫入的服務
set -Eeuo pipefail
trap 'echo "export FAIL: 第 $LINENO 行的指令以非 0 結束"; exit 1' ERR
HERE=$(cd "$(dirname "$0")" && pwd); OUT=${1:?}
case ${2:-} in ''|--final) ;; *) echo "export FAIL: 不認得 $2"; exit 1;; esac
mkdir -p "$OUT"
while read -r p || [ -n "$p" ]; do [ -e "/$p" ] || { echo "export FAIL: 沒有 /$p"; exit 1; }; done < "$HERE/carry.list"
bash "$HERE/host-inventory.sh" "$OUT/inventory" > "$OUT/inventory.log" || { cat "$OUT/inventory.log"; exit 1; }
[ "${2:-}" != --final ] || systemctl disable --now -q notes.service
tar -C / --exclude='srv/notes/data/notes.db*' -czf "$OUT/files.tar.gz" -T "$HERE/carry.list"
rm -f "$OUT/notes.db"; sqlite3 /srv/notes/data/notes.db ".backup '$OUT/notes.db'"
sqlite3 "$OUT/notes.db" 'select count(*) from notes' > "$OUT/notes.count"
echo "export OK: files=$(tar -tzf "$OUT/files.tar.gz" | wc -l) notes=$(cat "$OUT/notes.count")"
```

```bash
#!/usr/bin/env bash
# build-host.sh <主機名稱> <export-host.sh 的輸出目錄>：在一台空的 Debian 13 上重建服務，上線之前可以重複執行
set -Eeuo pipefail
export LC_ALL=C DEBIAN_FRONTEND=noninteractive
HERE=$(cd "$(dirname "$0")" && pwd); HOST=${1:?}; IN=${2:?}; LOG=/root/build-host.log
STEP=start; fail() { echo "build FAIL [$STEP]: $*"; exit 1; }
trap 'fail "指令以非 0 結束，看 $LOG"' ERR
[ "$(hostname)" = "$HOST" ] || fail "這台是 $(hostname)，不是 $HOST"
exec 3>&1 >"$LOG" 2>&1; fail() { echo "build FAIL [$STEP]: $*" >&3; exit 1; }
STEP=packages; apt-get update; xargs -a "$HERE/packages.list" apt-get install -y
STEP=user;     id notes || useradd --system --home /srv/notes --shell /usr/sbin/nologin notes
STEP=data;     DB=/srv/notes/data/notes.db
want=$(cat "$IN/notes.count"); have=0
if [ -f "$DB" ]; then have=$(sqlite3 "$DB" 'select count(*) from notes') || fail "讀不到這台的 $DB，不覆蓋"; fi
[ "$have" -le "$want" ] || fail "這台有 $have 筆、打包的是 $want 筆，可能已經上線，不覆蓋"
STEP=files;    tar -C / --same-owner -xzf "$IN/files.tar.gz"
STEP=data;     install -d -o notes -g notes /srv/notes /srv/notes/data
               systemctl stop notes.service 2>/dev/null || true
               rm -f "${DB:?}-wal" "${DB:?}-shm" "${DB:?}-journal"
               install -o notes -g notes -m 644 "$IN/notes.db" "$DB"
STEP=config;   rm -f /etc/nginx/sites-enabled/default; bash "$HERE/post-upgrade.sh"
STEP=services; sysctl --system; systemctl daemon-reload; systemctl enable --now notes.service cron nginx
               systemctl reload nginx
STEP=count;    got=$(sqlite3 "$DB" 'select count(*) from notes')
[ "$got" = "$want" ] || fail "notes 筆數 $got，打包時是 $want"
echo "build OK: notes=$got uid=$(id -u notes)" >&3
```

各步驟的選擇：

- **不帶 venv**：`carry.list` 只列程式與 `requirements.txt`，venv 由 `post-upgrade.sh` 在新主機重建。直接複製 venv，而新主機上的 Python 版本不同時，會得到跟原地升級同一個 `ModuleNotFoundError`（從原地升級的結果推論，沒有實跑）。
- **資料用 SQLite 的 `.backup` 取得備份檔**：直接複製寫入中的檔案，可能拿到損壞的資料庫。改用其他資料庫時，換成那個資料庫的匯出指令。由 Litestream 持續備份的 SQLite，搬遷步驟在 [SQLite 換機搬遷演練：Litestream restore、UID 對齊與停用舊主機的複製](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/)。
- **輸出目錄的傳送**：兩支腳本用同一個輸出目錄。這次放在兩台虛擬機都讀得到的共用目錄，兩台獨立的主機要另外用 `rsync -a <輸出目錄>/ <新主機>:<輸出目錄>/` 傳過去（沒有實跑），兩邊的斜線都要留；用 `scp -r` 傳進已經存在的目錄時，新的打包會落在它底下的子目錄，新主機讀到的仍是上一次的打包。設定檔裡有密碼時，輸出目錄也有，傳送與存放都要照密碼的等級處理，換機完成之後刪掉。
- **`build-host.sh` 在上線之前可以重複執行**：切換之前先跑一次，確認重建走得完，切換當天用最後一次打包的資料再跑一次。每次執行都用打包的資料蓋掉新主機的資料庫，所以上線之後要補裝套件時，直接在新主機上裝，不再跑這支腳本。腳本發現新主機的筆數比打包的多時會停下，但筆數沒有增加的修改它擋不住。舊主機在預演之後刪過資料時，切換當天也會停在這裡；確認入口還沒有改到新主機之後，在新主機停掉 `notes.service`、刪掉 `/srv/notes/data/notes.db` 再重跑。
- **新舊主機的排程會同時執行**：`build-host.sh` 會啟用服務與 `carry.list` 帶來的 cron 工作，所以從第一次重建開始，新舊主機的排程會同時執行。這次的 cron 工作只檢查資料庫，沒有影響；會寄信、呼叫外部服務或寫入共用備份位置的工作，要從 `carry.list` 拿掉，切換當天在舊主機停掉之後才放到新主機。

### 服務帳號的 UID 在新主機被佔用

舊主機上 `notes` 的 UID 是 990，而這次的 Debian 13 映像檔裡，990 已經是 `polkitd`。照舊的數字建立帳號會失敗：

```text
useradd: UID 990 is not unique
```

所以 `build-host.sh` 不指定 UID，由新主機分配。檔案的擁有者不會因此錯掉，因為 tar 同時記了使用者名稱與數字，解開時預設依名稱對應，`notes` 的檔案會歸到新主機上 `notes` 的 UID。這個做法的前提是帳號在解開之前就建好，所以腳本先建立帳號，再解開檔案。改用 `--numeric-owner` 時檔案會照數字歸給 990，也就是新主機的 `polkitd`（依 tar 的選項說明推論，沒有實跑）。容器掛載主機目錄時，容器裡的程式認的是數字，這種主機要另外對齊 UID，做法與不一致時的錯誤訊息在 [SQLite 換機搬遷演練：Litestream restore、UID 對齊與停用舊主機的複製](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/)〈還原出來的檔案擁有者與應用程式容器的 UID〉。

### 換機器的預演、切換與切回舊主機

換機器的預演不停止舊主機的服務：在舊主機打包，在新主機重建，再拿舊主機的盤點當基準比對。

```bash
# 舊主機
bash export-host.sh <輸出目錄>
# 新主機；<輸出目錄> 是傳過來之後的位置
bash build-host.sh upg-new <輸出目錄>
bash verify-host.sh <輸出目錄>/inventory /root/v expect-replace.txt
```

`upg-new` 換成新主機的 `hostname`。`<輸出目錄>/inventory` 是打包時寫的舊主機盤點，`/root/v` 是放新主機盤點的工作目錄。第一次預演還沒有 `expect-replace.txt`，第三個引數填 `/dev/null`，逐行確認之後才寫成這份檔案。這次除了 `acme-agent` 以外的差異都確認過，比對剩下兩行：

```text
packages-manual - acme-agent
packages-not-debian - acme-agent
compare FAIL: 2 unexpected, 86 expected
smoke OK: ok notes=3
verify FAIL
```

服務檢查通過，而舊主機上有一個套件沒有帶過來。這兩行需要人決定：要用就把安裝步驟寫進 `build-host.sh`，不用就把理由寫進預期差異檔。這次選擇不帶，`expect-replace.txt` 的最後一條就是這個決定的紀錄：

```text
# 換到 13 的新主機的預期差異
^release [-+]
^cron - e2scrub_all$
^etc-unowned [-+] /etc/(timezone|\.updated|locale\.conf|vconsole\.conf|apparmor\.d/local/usr\.sbin\.dhclient)$
^etc-unowned \+ /etc/systemd/user/sockets\.target\.wants/ssh-agent\.socket$
# 兩個版本的映像檔預先裝的套件與啟用的 unit 不同
^packages-manual [-+] (lib|gcc-1[24]-base$|(dmsetup|e2fsprogs|gpgv|logsave|usr-is-merged|util-linux-extra|login\.defs|openssl-provider-legacy|polkitd|sqv)$)
^packages-not-debian - libexpat1$
^units-enabled [-+] (e2scrub|remote-|run-lock|systemd-|exim4|sshd-keygen)
^units-failed -
# DHCP 用戶端接聽的位址是主機自己的 IP
^listen [-+] udp [^ ]+:68 systemd-network$
# 系統帳號的 UID 由新主機分配；notes 的 990 在新主機上已經是 polkitd
^users [-+] (Debian-exim|messagebus|polkitd|sshd|systemd-resolve|notes):
# acme-agent 不帶到新主機：新主機改用別的監控
^packages-(manual|not-debian) - acme-agent$
```

切換當天的指令多了 `--final`，輸出目錄換一個新的，免得跟預演的打包混在一起：

```bash
# 舊主機
bash export-host.sh <新的輸出目錄> --final
# 把輸出目錄傳到新主機之後，在新主機
bash build-host.sh upg-new <新的輸出目錄>
bash verify-host.sh <新的輸出目錄>/inventory /root/v expect-replace.txt
```

`--final` 讓打包腳本先盤點，再停掉並停用 `notes.service`，才取得最後一份資料。這次只有 `notes.service` 會寫入資料，所以打包之後不會再有寫入留在舊主機上；還有別的程式或 cron 工作會寫入時，要在同一行一起停掉。盤點排在停止服務之前的原因是，先停再盤點時，基準裡少了 `notes.service` 與 8081，新主機上正常的服務反而被印成差異。腳本在停掉服務之後才失敗時，先用 `systemctl enable --now notes.service` 恢復服務，再換一個輸出目錄重跑。

預演時從 `carry.list` 拿掉的排程與只能在一台上啟用的連線，也在這時換手：先在舊主機停用，新主機重建完再放上去啟用（示範主機沒有這類工作，沒有實跑）。預演之後在舊主機多寫了一筆，切換後的結果是：

```text
export OK: files=8 notes=4
build OK: notes=4 uid=500
inventory OK: 12 files in /root/v/after
compare OK: 88 expected
smoke OK: ok notes=4
verify OK
```

`build-host.sh` 比對的是還原之後與打包當時的筆數，拿錯成上一次的打包時它照樣印 `OK`，所以改入口之前，要看 `export OK` 與 `build OK` 兩行的 `notes=` 相同。

對外的入口（DNS、CDN 的來源位址、防火牆、別處放行這台主機 IP 的白名單）在新主機印出 `verify OK` 之後才改，提早改的話，用戶端會連到還沒重建完的主機。還有哪些外部設定指向這台主機，在 [服務暫停與恢復上線](/devops/operations/09-host-lifecycle/suspend-and-resume-service/)〈暫停期間仍指向這台主機的外部設定〉。

停機時間從停止服務開始，到用戶端連到新主機為止。入口是 DNS 時，解析器會把舊紀錄留到 TTL 到期，所以改完紀錄之後還要加上這一段；把 TTL 調短要早於切換至少一個舊的 TTL，做法與切換後的驗證在 [平台遷移](/devops/infra/upgrade/platform-migration/)〈DNS 切換與驗證〉。

新主機的 SSH 主機金鑰是新產生的，連過舊主機的用戶端會看到金鑰改變的警告，要更新用戶端的 `known_hosts`。

切回舊主機的順序是在新主機停用服務與切換當天搬過去的排程、連線，在舊主機重新啟用它們，再把入口改回去。只換回服務的話，舊主機的備份與寄信工作維持停用，新主機仍繼續執行。這次的服務只有一個，沒有搬過排程：

```bash
# 新主機
systemctl disable --now notes.service
# 舊主機
systemctl enable --now notes.service
```

新主機的服務沒有停掉時，還沿用新紀錄的用戶端會繼續寫進新主機。這次實跑的是舊主機那一行，切回之後舊主機的 `/health` 正常；停用新主機與改入口沒有實跑。新主機上線之後的寫入只在新主機上，舊主機沒有，所以不搬資料就能切回的期間，只到新主機收到第一筆寫入為止。舊主機的服務要停用，不能只停止：只停止的話，舊主機重開機後服務會再啟動，兩台各自寫入。

## 原地升級與換機器各自適合的條件

兩種做法的差別，是失敗時怎麼回到原狀，以及沒有寫下來的手動修改會跟著留在主機上，還是要在比對時找出來。

**原地升級**不搬動主機上的檔案：IP、SSH 主機金鑰與資料都在原處。沒有紀錄的手動修改也還在磁碟上，但不一定仍然生效，這次的 `/etc/sysctl.conf` 與 venv 就是升級之後失效的。它適合下列情形：

- 公開 IP 寫在別人的允許清單裡，又不能改掛到另一台主機。
- 資料沒有辦法在停機之前先同步過去，一次搬完的時間又超過可以停機的時間。
- 新舊主機並存的期間，多開一台主機的費用付不起。預演仍需要一台短期的副本，跑完就能刪。

代價是升級失敗時沒有降回 12 的步驟可用：Debian 13 的升級說明只寫了開不了機時的救援方式，所以回復靠升級前的快照，快照之後的寫入會遺失。因此原地升級的前提是業者提供快照，或有一份驗證過的整機備份；兩者都沒有時，升級失敗之後只剩下當場修好與重裝。

另一個前提是做得出一台代表正式主機的副本，因為預演的結果只在副本涵蓋的範圍內有效。實體主機沒有快照時，要把整機備份還原到虛擬機上預演，那台虛擬機驗不到網卡與開機；資料量大時，要先算副本的費用與複製時間；主要工作是對外寄信或寫入共用備份的主機，這些工作在副本上是停用的，要另外驗。換機器的預演不需要副本，需要的是一台新主機與一份打包的資料。

**換機器**把服務重建在空的主機上，舊主機在切換之前一直正常運作，切換之後、新主機有寫入之前失敗，把服務、排程與入口換回舊主機就能恢復。它適合開得了第二台主機、資料搬得動的情形。主機用了很久、沒有人確定上面有哪些手動修改時，比對印得出 `/etc` 底下漏帶的檔案與漏裝的套件，換完之後的主機只剩寫在清單裡的內容；盤點不涵蓋的部分（〈盤點腳本〉那一節列的目錄、只記檔名的檔案與兩台同名的設定檔）要在換機器之前另外看過。代價是兩台主機並存期間的費用，以及要維護 `packages.list` 與 `carry.list`。Debian 只支援逐版升級，明確不支援跳過大版本；舊主機落後兩個大版本時，原地升級要做兩次，換機器只要做一次。

CPU 架構也要換的時候（例如 x86 換成 ARM），原地升級做不到，只能換機器，而 `/opt` 與 `/usr/local` 裡編譯過的程式要換成新架構的版本，不能從舊主機打包帶走；同一種架構裡只調整核心數與記憶體時，停機改機型就能做到，各家業者不能調整的機型在 [機型與映像檔](/devops/infra/cloud-providers/vm-options/shape-and-image/)〈核心數與記憶體〉。[OS 與基礎軟體更換](/devops/infra/upgrade/os-base-software-upgrade/)〈遷移策略：原地升級 vs 平行建置〉對多數環境以平行建置（也就是換機器）為預設，理由是舊主機完好、切換前能充分測試；上面列的 IP 與搬移時間兩種情形，是單台主機可能換不了機器的條件。那一篇另外有應用層的遷移清單與時程。

兩種腳本能重複使用的程度也不同。`upgrade-host.sh` 對一台主機只用一次，下一個大版本要改代號、重讀那一版的升級說明，並重新整理預期差異檔。`build-host.sh` 可以在平時拿臨時主機定期跑，跑完就刪（這次只在換機器時跑過）；它同時驗證正式主機整台遺失時能不能重建，前提是打包的輸出平時就存在正式主機以外的位置；還原驗證要驗到哪一層，在 [Disaster recovery 策略](/devops/operations/06-high-availability/disaster-recovery/)〈Restore 驗證的三個層次〉。`build-host.sh` 做的事跟 Ansible 這類組態管理工具相同，都是照寫下的清單把主機帶到指定的狀態；這裡只有一台主機，所以用 shell 腳本，主機有好幾台時的清單分層與產生方式在 [多台主機的維護清單：值的分層與合併的位置、用 Ansible 的 inventory 與範本產生每台的清單、由 Terraform 的輸出產生 inventory、跨主機執行的 exit code，以及單台清單的適用範圍](/devops/operations/09-host-lifecycle/multi-host-manifest/)。

## 每週比對盤點：找出套件、/etc、排程與帳號上沒有寫進腳本的手動修改

兩次大版本升級之間，主機上的手動修改會讓 `carry.list` 與 `packages.list` 逐漸落後。主機的實際狀態跟寫下來的清單不一致，業界叫設定漂移（configuration drift），組態管理工具怎麼處理它見 [Configuration Management（組態管理）](/devops/infra/knowledge-cards/configuration-management/)。拿一份確認過的盤點當基準，定期比對，盤點涵蓋的那幾類修改就會在下一次執行時印出來。這次在主機上手動加了一個 cron 檔，改動之前印出：

```text
compare OK: 0 expected
```

改動之後印出：

```text
cron + handmade
etc-unowned + /etc/cron.d/handmade
compare FAIL: 2 unexpected, 0 expected
```

存成 `/etc/cron.d/host-inventory` 的寫法如下，每週一 04:30 執行：

```text
MAILTO=<收通知的信箱>
30 4 * * 1 root ( bash /root/hostops/host-inventory.sh /root/now && bash /root/hostops/compare-inventory.sh /root/base /root/now ) >>/var/log/host-inventory.log 2>&1 || echo "host inventory FAIL: see /var/log/host-inventory.log"
```

先放好這個 cron 檔，再用 `bash host-inventory.sh /root/base` 產生基準；順序反過來時，第一次比對會把 cron 檔自己列成差異。`/root/now` 是每次執行寫出的盤點。`MAILTO` 不設時，信寄到這台主機上 root 的信箱；Debian 的 exim4 預設只投遞到本機，填外部信箱時要先確認主機寄得出信。

cron 執行 `/etc/cron.d` 的工作時，`PATH` 只有 `/usr/bin:/bin`，找不到 `/usr/sbin` 裡的 `sysctl`。盤點腳本開頭自己設定 `PATH`，就是為了讓 cron 執行的結果跟手動執行的相同；少了那一行時，核心參數的值在 cron 裡讀不到，每週都印 `FAIL`。這次把時間欄改成每分鐘一次，等 cron 觸發，印出的是 `compare OK: 0 expected`。cron 交給工作的其他環境在 [cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/)。

印出 `FAIL` 之後，要保留的修改寫進 `carry.list` 或 `packages.list`，再用 `cp /root/now/*.txt /root/base/` 更新基準；不該存在的就移除。安全更新也可能改變 unit 或 `/etc` 的檔案，確認過這類差異之後，同樣更新基準。`packages-not-debian` 印出 Debian 自己的套件時，是套件索引已經更新、而主機還沒裝新版本，裝完更新就會消失。只在失敗時寄一行的寫法，以及排程本身停掉時的心跳通知，在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。

這份盤點記的是主機實際的狀態，用來找出沒有預料到的改變；[主機維護清單寫成 TOML](/devops/operations/09-host-lifecycle/host-manifest-in-toml/) 記的是要檢查的項目與允許的範圍，用來確認已知的項目還在範圍內。

## 升級與換機腳本降低與帶進的成本

[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的每一個面向上，這組腳本的作用如下：

| 成本面向       | 降低與帶進的成本                                                                                                                                                                                                                     |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 重複與遺忘成本 | 降低：步驟、要帶的檔案與確認過的差異都寫在檔案裡，下次從讀檔案開始。帶進：腳本要維護，升級腳本每個大版本要改一次，盤點腳本也可能像讀 `/etc/sysctl.conf` 那樣隨版本失效                                                               |
| 可見性成本     | 降低：服務沒有啟動、核心參數退回預設值、漏帶的套件各印成一行，在正式主機改動之前就看得到。帶進：預期差異檔寫得太寬時，會濾掉實際的損壞                                                                                               |
| 知識成本       | 降低：這台主機依賴哪些套件與設定，記在 `post-upgrade.sh` 與 `carry.list` 裡。帶進：第一次整理預期差異時，要逐行判斷每個差異的意思；升級說明仍然要由人讀過                                                                            |
| 等待成本       | 帶進：預演時，操作的人要等一次完整的下載與升級                                                                                                                                                                                       |
| 資源成本       | 帶進：下載的套件與升級期間的新舊檔案佔用硬碟                                                                                                                                                                                         |
| 財務成本       | 帶進：副本或新主機在預演與並存期間的費用，以及快照的儲存費用；按小時計費的主機跑完就刪，費用只算那幾個小時                                                                                                                           |
| 協作成本       | 降低：把主機交接給別人時，清單與腳本就是交接的內容。單人維護時不明顯                                                                                                                                                                 |
| 故障面與責任   | 降低：預演時的失敗發生在副本或新主機上，正式主機還沒有改動；下載跟安裝分開，正式升級時服務中斷的時間較短。帶進：副本會執行正式主機的排程與背景工作，沒有隔離時會寄出信件或寫進正式的備份；打包的輸出含有密碼與資料，要有人保管與刪除 |

這組腳本主要降低重複與遺忘、可見性兩個面向，帶進的是腳本的維護工時與預演期間的主機費用。主機上只有一個容器、沒有手動改過任何設定時，`carry.list` 只有幾行，換機器的步驟寫成一頁文件就夠重做，盤點與比對要維護的工時可能比省下的多。

## 有自己核心的主機要另外查的開機項目：/boot 空間、網路介面改名、GRUB 與加密檔案系統（這次沒有驗到）

OrbStack 的虛擬機共用 OrbStack 的核心，跟開機有關的項目都沒有驗到。其中幾項會讓遠端主機升級後連不回來。下面依 Debian 13 的 [Issues to be aware of for trixie](https://www.debian.org/releases/trixie/release-notes/issues.en.html) 列出；重開機的結果要在有自己核心的副本上才驗得到，而每一項在重開機之前都有查得到的部分：

- **`/boot` 的空間**：`/boot` 是獨立分割區時，至少要 768 MB，並有大約 300 MB 可用。升級之前用 `df -h /boot` 查。
- **網路介面名稱可能改變**：介面改名之後，設定檔裡寫的舊名稱對不到，主機開機後沒有網路。說明列出的已知情形是用 `i40e` 驅動的網卡，以及韌體提供 `_SUN` 這個 ACPI 表的主機。套件換完、重開機之前，`udevadm test-builtin net_setup_link /sys/class/net/<介面名稱>` 印得出 systemd 的新規則會取什麼名稱。`i40e` 的改名來自新核心，這個指令算不出來，用 `ethtool -i <介面名稱>` 看到 `driver: i40e` 時就當成會改名。要保留原本的名稱，在升級之前建 `/etc/systemd/network/10-<介面名稱>.link`，`[Match]` 段寫 `PermanentMACAddress=<網卡的 MAC>`，`[Link]` 段寫 `Name=<原本的名稱>`（依升級說明與 systemd.link 的說明，沒有實跑）。所以在副本上查到會改名、或網卡用的是 `i40e` 時，正式主機要在升級之前建好這個檔，MAC 填正式主機的。
- **arm64 的 UEFI 雲端虛擬機**：用 cloud.debian.org 的映像檔建的主機，在部分環境升級後可能開不了機。完整升級之後、重開機之前，先 `touch /etc/grub.d/enable_cloud`，再安裝 `grub-cloud-arm64`。
- **加密的檔案系統**：重開機之前要確認已經安裝 `systemd-cryptsetup`，用 `dpkg -l systemd-cryptsetup` 查。

另外，13 預設把 `/tmp` 掛成 tmpfs，最多用到一半的記憶體，重開機之後生效，把大檔案寫進 `/tmp` 的程式會受影響。這次升級後的虛擬機上 `/tmp` 是 tmpfs，沒有測大檔案。

所以正式的遠端主機升級之前，副本要用同一家業者、同一種機型的快照開出來，並實際重開機一次，再從業者的主控台關機、開機一次：arm64 那一項的失敗，[回報](https://bugs.debian.org/1132330) 寫的是發生在關機之後的開機。升級前先確認能從序列主控台登入，主機開機後沒有網路時，要從那裡修；各家業者的啟用方式與要先設的登入密碼，在 [長期上線主機的維護項目](/devops/operations/09-host-lifecycle/long-running-host-maintenance/)〈會老化的軟體：各條更新管道與更新後的重開機〉。

## 清理：刪除實驗用的虛擬機

實驗的虛擬機用完之後刪掉，`-f` 略過確認：

```bash
orbctl delete -f upg-old
orbctl delete -f upg-new
orbctl delete -f upg-rehearse
```
