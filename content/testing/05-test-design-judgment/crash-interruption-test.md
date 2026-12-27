---
title: "強制終止伺服器的測試：中斷時刻的證據、對照用的錯誤實作與測不到的範圍"
date: 2026-12-27
description: "說明伺服器在處理請求的途中被強制終止時，怎麼測試一批資料不會只寫入一半；涵蓋測試沒有遇到中斷卻通過的成因、請求結果的分類、用故意寫錯的伺服器確認終止的時機有效、怎麼看出還沒遇到的情形，以及強制終止與斷電的差別"
weight: 9
tags: ["testing", "crash-recovery", "positive-control", "sqlite", "test-design"]
---

伺服器寫入一批資料的途中被強制終止（收到 SIGKILL，程式沒有機會收尾）時，這批資料應該全部存在或全部不存在。測試的做法是一邊送出請求、一邊終止伺服器，再檢查資料庫。這種測試很容易在沒有遇到中斷的情況下通過：終止時剛好沒有請求在處理，資料當然完整。本篇用一份可以執行的範例說明：沒有遇到中斷卻通過的成因、請求的結果怎麼分類、怎麼用故意寫錯的伺服器確認終止的時機有效、怎麼從結果看出還沒遇到的情形、強制終止測不到哪些錯誤，以及依寫入方式選擇測試做法的依據。

重新啟動與部署時的正常關閉不在本篇範圍，概念見 [Graceful Shutdown](/backend/knowledge-cards/graceful-shutdown/) 卡。在正式環境刻意製造故障的流程，在 [6.4 chaos testing](/backend/06-reliability/chaos-testing/)。

案例取自一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，仍在試作，還沒有上線。範例是另外寫的，只使用 Python 的標準函式庫，輸出取自 Python 3.15 與 macOS 15.3。

## 沒有遇到中斷卻通過的成因

試作的伺服器有一項驗收：強制終止之後，沒有收到回應的每一批，要整批存在或整批不存在。這項測試第一次執行就通過，但當時沒有任何紀錄能證明終止時有請求正在處理。之後檢查用 Python 寫的測試程式，發現下列情形也算進了「沒有收到回應」：

- **連線被拒絕**：伺服器已經終止，請求沒有送出。這批資料一定不存在，符合「整批不存在」，測試因此通過。
- **伺服器回報錯誤**：標準函式庫的 `urllib` 收到 400 或 500 時丟出 `HTTPError`，它是 `OSError` 的子類別。用 `except OSError` 接住斷線時，伺服器回傳的 400 或 500 也會被接住，當成斷線。伺服器一直拒絕請求時，資料庫裡什麼都沒有，測試同樣通過。

還有一種情形從用戶端看起來與強制終止相同：處理請求的程式發生例外，伺服器沒有送出回應就關閉連線。下一節的範例伺服器把提交交易的 `COMMIT` 誤寫成 `COMIT` 時就是這樣，沒有一批寫入成功，而每個請求都像是被中斷。

這些情形的共同點是資料庫沒有寫入一半的資料，而原因是沒有寫入成功過，或還沒有開始寫入。所以測試除了檢查資料，還要分出每個請求是在哪個階段結束的，要求至少有一批在送出之後、收到回應之前中斷，並確認中斷發生在終止伺服器之後。

## 請求結果的分類與測試程式

範例的伺服器接收一批資料，逐筆寫入 SQLite。`atomic` 把整批放在一個交易（見 [Transaction（交易）](/backend/knowledge-cards/transaction/) 卡）裡。另外兩種是故意寫錯的版本，供下一節對照：`each` 每一筆各自提交，`half` 在寫到一半時多提交一次。存成 `server.py`：

```python
import json
import sqlite3
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer

path, port, mode = sys.argv[1], int(sys.argv[2]), sys.argv[3]
# isolation_level=None：不自動開始交易，由程式自己寫 BEGIN
db = sqlite3.connect(path, isolation_level=None)
db.execute("CREATE TABLE IF NOT EXISTS items (batch INTEGER, position INTEGER)")


class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        db.execute("BEGIN")
        for position in range(body["count"]):
            is_middle = position == body["count"] // 2
            if mode == "each" or (mode == "half" and is_middle):
                db.execute("COMMIT")
                db.execute("BEGIN")
            db.execute("INSERT INTO items VALUES (?, ?)", (body["batch"], position))
        db.execute("COMMIT")
        self.send_response(200)
        self.end_headers()

    def log_message(self, *args):
        pass


HTTPServer(("127.0.0.1", port), Handler).serve_forever()
```

測試程式每一輪啟動一個伺服器，連續送出請求，並在隨機的時間終止它。存成 `crash_test.py`：

```python
import collections
import http.client
import json
import random
import socket
import sqlite3
import subprocess
import sys
import tempfile
import threading
import time

COUNT = 200  # 每一批的筆數
ROUNDS = 20
DELAY = (0.01, 0.1)  # 開始送出請求之後，最早與最晚幾秒終止


def send(port, batch):
    """回傳請求結束的階段，以及狀態碼。"""
    connection = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
    try:
        connection.connect()
    except OSError:
        return "not_sent", None
    try:
        connection.request("POST", "/", json.dumps({"batch": batch, "count": COUNT}))
        return "replied", connection.getresponse().status
    except (OSError, http.client.HTTPException):
        return "interrupted", None
    finally:
        connection.close()


def free_port():
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        return probe.getsockname()[1]


def wait_until_ready(port):
    deadline = time.monotonic() + 5
    while time.monotonic() < deadline:
        try:
            socket.create_connection(("127.0.0.1", port), timeout=1).close()
            return
        except OSError:
            time.sleep(0.01)
    sys.exit("伺服器沒有啟動")


def one_round(mode, seed):
    """回傳每一批的階段、狀態碼與資料庫裡的筆數。"""
    path = tempfile.mkdtemp() + "/items.db"
    port = free_port()
    server = subprocess.Popen([sys.executable, "server.py", path, str(port), mode])
    wait_until_ready(port)
    killed = threading.Event()

    def kill():
        killed.set()
        server.kill()

    threading.Timer(random.Random(seed).uniform(*DELAY), kill).start()
    outcomes = []
    while not outcomes or outcomes[-1][0] == "replied":
        outcomes.append(send(port, len(outcomes)))
    if not killed.is_set():
        server.kill()
        sys.exit("伺服器還沒有被終止，請求就失敗了")
    server.wait()
    rows = dict(sqlite3.connect(path).execute("SELECT batch, count(*) FROM items GROUP BY batch"))
    return [(stage, status, rows.get(batch, 0)) for batch, (stage, status) in enumerate(outcomes)]


def main(mode):
    seen, failures = collections.Counter(), []
    for seed in range(ROUNDS):
        for stage, status, rows in one_round(mode, seed):
            state = {0: "none", COUNT: "all"}.get(rows, "partial")
            seen[stage, state] += 1
            if status not in (None, 200):
                failures.append(f"伺服器回報 {status}")
            allowed = {"not_sent": ["none"], "replied": ["all"], "interrupted": ["none", "all"]}
            if state not in allowed[stage]:
                failures.append(f"第 {seed} 輪：{stage}，寫入 {rows} 筆")
    for (stage, state), count in sorted(seen.items()):
        print(f"{stage:12} {state:8} {count}")
    if not any(stage == "interrupted" for stage, _ in seen):
        failures.append("沒有任何一批在送出之後中斷")
    if failures:
        sys.exit("\n".join(failures[:3]))
    print("通過")


main(sys.argv[1])
```

`send` 把建立連線與之後的步驟分開，依請求進行到哪裡回傳不同的結果：

| 結果          | 發生的階段                     | 資料庫應有的狀態           |
| ------------- | ------------------------------ | -------------------------- |
| `not_sent`    | 連線沒有建立，請求沒有送出     | 整批不存在                 |
| `replied`     | 收到狀態碼，範例只接受 200     | 整批存在                   |
| `interrupted` | 連線已經建立，但沒有收到狀態碼 | 整批存在或整批不存在都正確 |

`server.kill()` 在 macOS 與 Linux 送出 SIGKILL。`killed` 記錄測試程式是否已經要求終止：還沒有終止、請求就失敗時，錯誤來自伺服器自己，測試直接失敗，誤寫成 `COMIT` 的情形就由這項檢查發現。`interrupted` 允許兩種狀態，因為伺服器可能在寫入之前終止，也可能已經提交、只差送出回應，用戶端分不出來。因此用戶端要重送，伺服器要認得重複的請求，見 [Idempotency Key（冪等鍵）](/backend/knowledge-cards/idempotency-key/) 卡。

執行 `python3 crash_test.py atomic`，數字每次不同：

```text
interrupted  all      2
interrupted  none     18
replied      all      908
通過
```

## 用故意寫錯的伺服器確認終止的時機

`interrupted` 只表示用戶端沒有收到回應，不能證明伺服器當時正在寫入。要確認終止的時機有效，就用同一項測試檢查寫錯的版本。`each` 在寫入途中終止時會留下一半的資料，執行 `python3 crash_test.py each`，得到（程式只印出前三筆失敗）：

```text
interrupted  partial  20
replied      all      5
第 0 輪：interrupted，寫入 187 筆
第 1 輪：interrupted，寫入 104 筆
第 2 輪：interrupted，寫入 126 筆
```

這一次 20 輪都留下一半的資料，表示這項測試看得出寫入一半的情形。`atomic` 在寫入途中被終止的比例不會這麼高：`each` 每一筆都要等待提交，寫完一批的時間長得多，終止也就更容易落在寫入途中。`half` 比較接近真正的疏忽，也就是一批資料分成兩個交易。同樣執行 20 輪，四次分別抓到 9、4、8、8 輪，其餘的終止發生在別的時間。

所以輪數要依不容易抓到的那個錯誤版本決定。以每輪約三分之一的機會計算，只跑 3 輪時，大約有三成的機會全部漏掉；跑 20 輪時，全部漏掉的機會不到千分之一。算法是把每輪沒有抓到的比例連乘，乘的次數等於輪數；每輪抓到的比例隨電腦與每批的筆數而不同，要先在自己的環境用錯誤版本量出來。這種已知有錯、應該被抓到的輸入稱為正對照，見 [Positive Control（正對照）](/testing/knowledge-cards/positive-control/) 卡。

終止的時機也由正對照檢查。把 `DELAY` 改成 `(0, 0)`，也就是一開始送出請求就終止，三個版本都會通過。結果大多是下面這樣，有時有幾輪在連線之前就終止，記成 `not_sent`：

```text
interrupted  none     20
通過
```

幾乎每一輪都有一批是 `interrupted`，而寫錯的 `each` 與 `half` 也通過了：伺服器還沒有開始寫入就已經終止。只檢查「有沒有請求被中斷」時，這項測試看起來有效，卻抓不到寫入途中終止留下的錯誤。所以正對照要與正式的測試使用相同的終止時機，調整時間或每批的筆數之後也要重新執行。

試作的伺服器在容器裡執行，它的測試用的是另一種做法，也就是比對時刻：記錄每一批送出的時刻，與容器結束的時刻比較。在 x86 與 arm64 兩種電腦上各重複 5 次，每種電腦合計有 20 批在容器結束之前送出而沒有收到回應，都沒有寫入一半。時刻的比對能排除「終止之後才送出」的請求，但排除不了已經送出、伺服器還沒開始寫入就終止的情形，也就是 `DELAY` 是 `(0, 0)` 的結果。這兩種情形都能靠正對照發現：用寫錯的伺服器執行同一項測試時，寫入還沒有開始，資料庫不會留下一半的資料，應該失敗的測試卻通過，表示終止的時機無效。

## 從結果看出還沒遇到的情形

測試程式印出每一種組合出現的次數，用來檢查哪些情形還沒有遇到。`interrupted all` 是已經提交、但來不及回應的一批，執行 `atomic` 時有時出現兩三次，有時一次都沒有，因為提交之後到送出回應之間的時間很短。試作的伺服器在兩種電腦上都沒有遇到這種情形，所以那次驗收只能說明：在收到回應之前終止的那些批次，都沒有寫入一半。它不能說明終止時正在寫入，也不能說明已經提交而來不及回應時的處理正確。

少見的情形可以刻意製造。在 `server.py` 開頭加上 `import time`，並在迴圈之後的 `db.execute("COMMIT")` 下一行加上 `time.sleep(0.005)`，讓這段時間變長，在這台電腦上執行幾次，20 輪裡有 7 到 19 輪是 `interrupted all`，次數隨電腦而不同。遇得到這種情形之後，才能接著檢查用戶端重送同一批的結果，例如資料不會重複。範例的伺服器沒有辨識重複的請求，重送同一批會寫入兩次，要檢查這一項，先在伺服器加上冪等鍵。這種停頓由啟動參數或環境變數控制，預設不停頓，只在測試時啟用。

## 強制終止測不到的錯誤

SIGKILL 只終止程式，作業系統仍在執行。程式已經交給作業系統、還沒有寫進磁碟的內容，仍然會寫進去。斷電時這些內容會消失，所以通過這項測試不能說明斷電之後資料仍然完整。

用設定可以看出差別。SQLite 的 `PRAGMA synchronous = OFF` 讓它不等待資料寫進磁碟，官方文件寫明，這個設定在程式當掉時資料仍然安全，斷電或作業系統當掉時資料庫可能損壞。在 `server.py` 的 `db = sqlite3.connect(...)` 之後加上 `db.execute("PRAGMA synchronous = OFF")`，`atomic` 仍然通過 20 輪（這個設定只用來比較，測完要移除）。所以這項測試分不出這個設定是否正確，斷電的部分要靠資料庫的設定與文件，或用能模擬斷電的工具與虛擬機器另外測試。各種設定在斷電時會遺失什麼，在 [Litestream 還原內容的驗證演練：交易中強制中止、寫入後立刻遺失主機與逐筆比對](/backend/01-database/vendors/sqlite/hands-on/litestream-crash-restore-drill/) 的〈未涵蓋的範圍：斷電、物件儲存與長時間執行〉。

範例的 SQLite 在伺服器的行程裡執行，終止伺服器時資料庫也一起停止。資料庫是另外的伺服器，例如 PostgreSQL 時，終止應用程式只測得到交易的範圍，資料庫自己被終止之後的復原，要另外終止它來測。已經送出的提交也可能在應用程式終止之後才完成，查詢之前要先等那條連線結束。

伺服器在容器裡執行時，`docker kill` 預設同樣送出 SIGKILL。`docker stop` 預設先送出 SIGTERM，程式有處理這個訊號時會執行正常的關閉流程，測試到的是關閉流程，不是寫入途中的中斷。沒有處理時，訊號不會終止容器的主行程，因為核心對 PID 1 不套用訊號的預設動作，寬限期（Linux 預設 10 秒）過後才被 SIGKILL 終止。主行程是 shell 而沒有轉送訊號時，結果也一樣，見 [Graceful shutdown](/devops/operations/04-service-health/graceful-shutdown/) 的〈信號收不到，收束就變硬砍〉。

## 依寫入的方式選擇強制終止測試的做法

- **寫入都在同一個交易裡**：這項保證由資料庫提供，測試的用途是確認程式把全部的寫入放進同一個交易。用 `half` 這種錯誤版本每輪被抓到的比例計算輪數，選到全部漏掉的機會小到可以接受。伺服器能加入測試專用的停頓時，也可以在寫到一半的位置寫出一個標記檔並停頓，測試程式看到標記檔才終止它，每一輪就確定是在寫入途中終止，不必計算輪數；實測這樣執行 `half`，20 輪都留下一半的資料。代價是只測到事先選好的位置，而且伺服器要多一段測試用的程式。
- **一個請求刻意分成好幾個交易，例如大量匯入時每 1000 筆提交一次**：中斷之後留下前面幾段是正常的結果。要檢查的是每一段各自完整，而且重新執行時從正確的位置繼續，不重複也不遺漏。
- **一個請求要更新資料庫與另一個地方，例如檔案或外部服務**：資料庫的交易不涵蓋另一個地方，要在每兩個步驟之間各安排一次終止。隨機的時間很難剛好落在每一段，所以用標記檔與停頓控制終止的位置。重新啟動之後，伺服器要找出只寫完一個地方的批次並補寫或撤銷，結果是兩個地方同時有這一批，或同時沒有。正對照是關閉這段補寫的程式再測一次：在兩個地方的寫入之間終止的那一次，應該出現不一致；在第一個寫入之前或兩個寫入都完成之後終止的，本來就會一致。
- **只需要確認重新啟動之後能繼續運作**：這時不檢查每一批是否完整，請求在哪個階段中斷不影響結果，所以不必分類請求。終止之後重新啟動，確認伺服器能開啟資料並回應。
- **資料在斷電時也不能遺失**：強制終止的測試不足以證明，先確認資料庫的同步設定，再決定是否用虛擬機器測試斷電。
