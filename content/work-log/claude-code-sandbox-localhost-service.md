---
title: "Claude Code 開著 sandbox 時，agent 使用本機常駐服務的排查：服務由誰啟動與它的生命週期、sandbox 裡的指令連 localhost 被擋的成因，以及 allowLocalBinding 與 allowedDomains 各自管的連線"
date: 2026-12-10
slug: "claude-code-sandbox-localhost-service"
description: "Claude Code 開著 sandbox 時，agent 啟動本機服務回報 bind: operation not permitted、或 curl 連 localhost 在 0 ms 就回報 Couldn't connect to server 時讀：服務交給 launchd 常駐與由 agent 從背景啟動的差別，Seatbelt 擋下直接連線的成因與 NO_PROXY 的作用，allowedDomains 為什麼管不到這條連線，allowLocalBinding 的作用、預設值與開放的範圍，以及確認連線與服務狀態用的指令和輸出的讀法"
tags: ["claude-code", "sandbox", "macos", "ollama", "ai-agent"]
---

2026-12-10 在一台 macOS 15.3.1 的 Mac 上，Claude Code 2.1.341，用 `/sandbox` 開啟 Bash 指令的 [Sandbox](/llm/knowledge-cards/sandbox/)，權限模式是 auto mode。當時要讓 agent 替這個 blog 建語意搜尋的 index：一支 Go 寫的工具逐篇把文章切塊，再呼叫本機 [Ollama](/llm/01-local-llm-services/ollama/) 0.23.2 的 HTTP API（`http://127.0.0.1:11434`）把每一塊轉成向量。Ollama 用 [Homebrew](/llm/knowledge-cards/homebrew/) 安裝。

這篇整理 agent 在 sandbox 裡使用一個本機常駐服務時碰到的兩個環節：服務的行程由誰啟動、在什麼條件下結束，以及 sandbox 裡的指令連到 `127.0.0.1` 的那條連線。連線的部分包括 macOS 上的 sandbox 怎麼處理直接連線與經過 proxy 的連線、`allowedDomains` 與 `allowLocalBinding` 兩個設定各自管哪一種連線，以及 `allowLocalBinding` 的作用、預設值與開放的範圍。之後是排查途中兩次判斷連線失敗成因的錯誤、確認連線和服務狀態用的指令，以及依錯誤訊息把失敗歸到成因的判斷標準。sandbox 內外的檔案可見性與 `$TMPDIR` 的差別寫在〔[Claude Code 開著 sandbox 時，Bash 指令與 Write 寫出的檔案在 sandbox 內外的可見性實驗：允許寫入的目錄裡的檔案、$TMPDIR 在 sandbox 內外的值，以及跨 sandbox 內外傳檔的路徑寫法](/work-log/claude-code-sandbox-tmpdir/)〕；Linux 與 WSL2 上的 sandbox（bubblewrap）這次沒有測，`allowLocalBinding` 在那兩個平台沒有作用。

## 本機常駐服務的兩個環節：行程的生命週期與連線

一個本機常駐服務（Ollama、本機資料庫、開發用的 API server）要讓 sandbox 裡的指令用得到，有兩個環節：服務的行程要在指令呼叫它時正在監聽 port，以及指令送出的連線要到得了那個 port。Claude Code 在 macOS 上用系統內建的 Seatbelt 實作 sandbox，Bash 工具執行的每一條指令都在 Seatbelt 的存取限制裡跑，兩個環節都可能被它擋下。兩個環節是：

- **行程的環節**：誰啟動這個行程、它能不能在 sandbox 裡監聽 port、它的存活依賴什麼。由 agent 的指令啟動時，行程從 agent 的指令衍生出來，也在 Seatbelt 的限制裡；由 [launchd Service](/llm/knowledge-cards/launchd-service/) 這類系統服務管理員啟動時，行程不屬於任何一個 Claude Code 的 session，也不在 sandbox 裡。這個環節失敗時，啟動服務的指令回報 `bind: operation not permitted`，或連線時服務根本沒在監聽。
- **連線的環節**：Seatbelt 是否放行 sandbox 裡的指令送出的 TCP 連線。這個環節失敗時，服務在監聽，而 sandbox 裡的 `curl` 回報 `Couldn't connect to server` 或 `Connection blocked by network allowlist`。

監聽 port 與直接連 localhost 由同一個設定 `allowLocalBinding` 控制（下面〈`allowLocalBinding` 的作用、預設值與開放的範圍〉），所以兩個環節的失敗可能來自同一個設定值，排查時依失敗的是啟動還是連線來分。

## 行程的環節：agent 從 sandbox 裡啟動 `ollama serve` 時 bind 被拒

一開始 `curl` 連不上 `127.0.0.1:11434`，agent 在 sandbox 裡自己啟動服務：

```bash
(ollama serve > $TMPDIR/ollama-test.log 2>&1 &) ; sleep 3
curl -s -m 3 http://127.0.0.1:11434/api/version; echo " curl_exit=$?"
tail -5 $TMPDIR/ollama-test.log
```

```text
 curl_exit=7
Error: listen tcp 127.0.0.1:11434: bind: operation not permitted
```

`ollama serve` 要在 `127.0.0.1:11434` 監聽，而 sandbox 裡的指令預設不准監聽 port。Claude Code 設定參考頁（`code.claude.com/docs/en/settings-reference`）的 `sandbox.network.allowLocalBinding` 寫的是 false 時「sandboxed commands on macOS can't listen on a port or connect directly to servers on localhost」，所以 bind 在系統呼叫這一層被拒，錯誤是 `operation not permitted`。

從 sandbox 裡啟動的行程，即使用 `nohup` 脫離了 agent 的行程樹，仍然在 Seatbelt 的限制裡：`allowLocalBinding` 是 false 時照樣不能監聽。只在這次工作期間需要、由 agent 啟動的服務（例如開發用的 server），要開 `allowLocalBinding` 才能監聽，而服務本身要寫家目錄（Ollama 的模型放在 `~/.ollama`）時仍然被 sandbox 的寫入限制擋下；開啟之後在 sandbox 裡重新啟動 `ollama serve`，這次沒有試。服務的存活是另一個考量：由 agent 的指令啟動時，服務是否在跑，取決於之前哪一個 session 啟動過它、那個行程之後有沒有被結束，每個 session 開始時都要先檢查、必要時再啟動一次。這次要讓 agent 在之後的每個 session 都能直接更新 index，所以改由使用者執行一次 `brew services`，交給 launchd 管理：

```bash
brew services restart ollama
```

執行 `brew services` 時，Homebrew 在 `~/Library/LaunchAgents/` 寫一份 launchd 的 plist。這台機器上的 plist（`sh.brew.ollama.plist`）設了 `RunAtLoad` 與 `KeepAlive`：launchd 在使用者登入、載入這份 plist 時啟動 Ollama，行程結束時重新啟動它。服務因此不依賴任何一個 session，agent 只負責連線。這台機器原本的 plist 用舊的 label `homebrew.mxcl.ollama`，`brew services start` 回報「a service label migration is pending. Use `brew services restart ollama` to migrate to `sh.brew.ollama`」，所以用的是 `restart`，它印出「Successfully started `ollama` (label: sh.brew.ollama)」。服務的 log 在 `/opt/homebrew/var/log/ollama.log`。

這一步由使用者在 sandbox 外執行：`~/Library/LaunchAgents/` 在家目錄底下，不在 sandbox 允許寫入的範圍裡；而一個登入時自動啟動的服務改變的是這個使用者帳號的持久狀態，是否安裝由使用者決定。

### 服務狀態的兩個來源：sandbox 裡的 `brew services info` 與服務的 log

`restart` 之後，agent 在 sandbox 裡跑了 `brew services info ollama` 與 `tail` 服務的 log，兩者給出相反的結果：

```text
ollama (sh.brew.ollama)
Running: false
Loaded: false
```

同一時間，`/opt/homebrew/var/log/ollama.log` 的最後幾行已經有 `Listening on 127.0.0.1:11434 (version 0.23.2)`，這一段 log 的時間戳是本機時間 20:47，跟使用者執行 `restart` 的時間相同，所以是這一次啟動寫的。服務實際在監聽，sandbox 裡的 `brew services info` 卻回報沒有載入、沒有執行；這次沒有追查它在 sandbox 裡回報這個值的成因，也沒有在 sandbox 外跑同一條指令對照。所以在 sandbox 裡，服務是否在跑的依據是服務自己的 log 寫出監聽的位址，而且那一行的時間在最近一次啟動之後：log 會留下舊的紀錄，服務結束之後，上一次啟動時的 `Listening on` 仍然在檔案裡。

## 連線的環節：sandbox 裡的 `curl` 在 0 ms 就失敗

Ollama 由 launchd 啟動、log 顯示在監聽之後，sandbox 裡的 `curl` 仍然連不上。curl 加上 `-sS` 時不印進度、仍印出錯誤；第二條指令列出環境變數裡的 proxy 設定，並用 `sed` 把 proxy 網址裡的帳密遮成 `***`（`rg -i` 換成 `grep -iE` 結果相同）：

```bash
curl -sS -m 5 http://127.0.0.1:11434/api/version
env | rg -i '^(https?|no|all)_proxy' | sed 's/=.*@/=***@/'
```

```text
curl: (7) Failed to connect to 127.0.0.1 port 11434 after 0 ms: Couldn't connect to server
NO_PROXY=localhost,127.0.0.1,::1,169.254.0.0/16,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16
HTTP_PROXY=***@127.0.0.1:62900
HTTPS_PROXY=***@127.0.0.1:62900
```

（實際輸出另有小寫的 `no_proxy`、`http_proxy` 等幾行，值相同，這裡省略。）

`after 0 ms` 這一欄代表 curl 沒有等到逾時就失敗。連線在送出之前就被 sandbox 拒絕，或連線送到了而那個 port 沒有服務、對方立刻回 RST，兩種情形都在 0 ms 左右失敗（後者是 TCP 的一般行為，這次沒有在沒有 sandbox 限制的環境對照），所以這一欄單獨分不出成因，要搭配服務那一側的 log。這次 log 顯示服務在監聽，成因是 sandbox。環境變數那幾行顯示 sandbox 的網路架構：Claude Code 在 sandbox 裡設了 `HTTP_PROXY`，指向它在本機開的 proxy（這次是 `127.0.0.1:62900`），對外的連線經過這個 proxy 過濾；同時設了 `NO_PROXY`，把 localhost 與私有網段排除在 proxy 之外。

Claude Code 的 sandbox 文件〈Configure the sandboxed Bash tool〉（`code.claude.com/docs/en/sandboxing`）有兩句對應這個現象。〈Network isolation〉寫「macOS: the Seatbelt sandbox framework by default blocks connections other than the one to the sandbox proxy」；Troubleshooting 底下的〈A command fails to reach a server on localhost〉寫「Claude Code sets `NO_PROXY` for sandboxed commands so that they connect to `localhost` directly instead of through the proxy」。兩句合起來說明了這次的連線怎麼被擋：`curl` 讀到 `NO_PROXY` 裡有 `127.0.0.1`，不經 proxy、直接連 `127.0.0.1:11434`；這條直接連線的目的地不是 sandbox proxy，Seatbelt 把它擋下，curl 沒有等到逾時就失敗。

### `allowedDomains` 的作用範圍：經過 proxy 的連線

`sandbox.network.allowedDomains` 是 sandbox 的網路白名單，可以寫網域、萬用字元或 IP，加上可選的 `:port`。它作用在經過 sandbox proxy 的連線上：proxy 收到連線請求時，比對目的地在不在清單裡。〈A command fails to reach a server on localhost〉那一節寫明「An `allowedDomains` entry for `localhost` applies to connections that go through the proxy, so it doesn't change a direct connection」。

讓 curl 改走 proxy，看到的是 proxy 那一層的拒絕。curl 用 `--proxy` 的值當 proxy，`--noproxy ''` 讓 curl 不採用從 `NO_PROXY` 讀到的排除清單；只帶 `--proxy` 時，curl 仍然照 `NO_PROXY` 讓 `127.0.0.1` 直接連：

```bash
curl -sS -m 5 --proxy "$HTTP_PROXY" --noproxy '' http://127.0.0.1:11434/api/version
```

```text
Connection blocked by network allowlist
```

同時 Claude Code 在 Bash 工具結果的末尾、標成 sandbox 違規的區塊裡回報 `deny network-outbound 127.0.0.1:11434 (not in this command's allowed_domains ...)`；這一行不在 curl 自己的輸出裡，在 agent 看到的工具結果裡。在 auto mode 裡，agent 呼叫 Bash 工具時可以在參數 `allowed_domains` 列出這一條指令要連的主機，由 auto mode 的審核模型（classifier）核准，核准之後只對那一條指令開放；把 `127.0.0.1:11434` 寫進 `allowedDomains` 則是對所有指令開放。

這次真正要連的是一支 Go 程式，不是手動加了 `--proxy` 的 curl。Go 的 `net/http` 預設用 `http.ProxyFromEnvironment` 決定一個請求要不要走 proxy，它對 `localhost` 與 loopback 位址一律回傳 nil，HTTP client 因此直接連線、不經 proxy（`go doc net/http.ProxyFromEnvironment`：「As a special case, if req.URL.Host is "localhost" (with or without a port number), then a nil URL and nil error will be returned」；loopback IP 由 Go 原始碼 `vendor/golang.org/x/net/http/httpproxy/proxy.go` 的 `ip.IsLoopback()` 排除）。所以 `allowedDomains` 列了 `127.0.0.1:11434`，那支程式的連線仍然是直接連線，仍然被 Seatbelt 擋下（依文件與 Go 原始碼推論；這次沒有在開啟 `allowLocalBinding` 之前跑 Go 工具確認）。

sandbox 裡的程式連 localhost，依是否讀取 proxy 環境變數分成三類：

- **照 proxy 環境變數決定的程式**（curl 這類）：Claude Code 設的 `NO_PROXY` 與小寫的 `no_proxy` 已經把 localhost 排除，所以也是直接連。兩個變數都清空時才走 proxy（例如 `env -u NO_PROXY -u no_proxy <指令>`），只清大寫那一個時，curl 仍然讀小寫的 `no_proxy` 而直接連。
- **Go 這類對 loopback 寫死不走 proxy 的程式**：清空兩個變數也不走，要改程式碼。
- **不讀 proxy 環境變數、或連線不是 HTTP 的程式**（資料庫 client 這類走 TCP 的連線）：HTTP proxy 帶不了這種連線，`allowedDomains` 一律管不到。

能改走 proxy 的程式，把 `127.0.0.1:11434` 寫進 `allowedDomains` 開放的只有那一個 port、也不准監聽，範圍比 `allowLocalBinding` 小；這次只看到不在白名單時被拒，在白名單裡時是否放行沒有測。白名單寫在設定檔的 `sandbox.network.allowedDomains`，`/sandbox` 面板沒有新增網域的地方。

### `allowLocalBinding` 的作用、預設值與開放的範圍

`sandbox.network.allowLocalBinding` 控制 macOS 上 sandbox 裡的指令能不能監聽 port、能不能直接連到 localhost 的任何 port。設定參考頁寫的是 true 時「sandboxed commands on macOS can listen on any local address and connect to any port on localhost」，預設值是 false，型別是布林，不能只開一個 port。

預設值 false 服務的情境是：localhost 上跑著的其他服務，以及這台機器的網路介面，不被 sandbox 裡的指令碰到。〈A command fails to reach a server on localhost〉在給出這個設定的同一段寫了開啟它的代價：「Sandboxed commands can then listen on network ports and connect to any port on localhost, which includes every other service listening there. A localhost service that doesn't require authentication, such as a debugger, can then act for the command outside the sandbox, and a command that listens on a non-loopback address accepts connections from other machines」。sandbox 限制的是指令本身的檔案與網路存取；一個在 sandbox 外執行、不驗證身分的本機服務（例如開著遠端偵錯 port 的程式），會替連上它的指令做 sandbox 不准做的事；而准許監聽之後，指令在非 loopback 位址開的 port，別台機器也連得進來（監聽位址決定誰連得到，見 [Bind Address](/llm/knowledge-cards/bind-address/) 卡）。

這次的用途是讓 agent 跑的 Go 工具直接連 Ollama。這支工具連 localhost 不走 proxy，`allowedDomains` 對它沒有作用，不改程式的做法有三種：

- **開 `allowLocalBinding`**：所有 sandbox 裡的指令都能直接連 localhost 的任何 port、也能監聽；工具本身仍在 sandbox 裡，檔案存取照樣受限。
- **把這支工具列進 `sandbox.excludedCommands`**：文件〈Configure the sandboxed Bash tool〉的 `excludedCommands` 讓列出的指令在 sandbox 外執行。開放的只有這支工具，而它在 sandbox 外時，檔案與網路都不受 sandbox 限制。這個例外只在一次 Bash 呼叫就是那一條指令時生效；前面接 `cd`、後面接輸出轉向這類串接時，整個呼叫仍然在 sandbox 裡（這個 repo 對推送指令用 `excludedCommands` 時實際遇過）。
- **每次跑工具時對那一次 Bash 呼叫用 `dangerouslyDisableSandbox`**：只有那一次呼叫在 sandbox 外，開放的時間最短；代價是每一次都要經過權限判斷，auto mode 的審核模型可能拒絕，而 index 要隨文章持續更新，每次更新都多一次判斷。

這次選了 `allowLocalBinding`：工具要讀整個 repo 的文章、寫 index 目錄，放到 sandbox 外等於讓它的檔案存取完全不受限制；而這台機器 localhost 上不驗證身分的服務，可以在開啟之前列出來確認（下面的 `lsof`）。使用者在 `.claude/settings.local.json` 加上：

```json
{
  "sandbox": {
    "network": {
      "allowLocalBinding": true
    }
  }
}
```

`.claude/settings.local.json` 是專案層級的設定，這個鍵只對這個專案的 sandbox 生效；它在設計上只屬於這台機器，Claude Code 設定文件（`code.claude.com/docs/en/settings`）寫的是「Claude Code keeps it out of git when it creates the file; if you create it by hand, add it to `.gitignore` yourself」。這個 repo 是例外，它把這份檔納入了版本控制，設定會跟著 repo 到其他機器。設定檔在 sandbox 的寫入保護清單裡，sandbox 裡的 Bash 指令寫不進去（允許寫入的範圍與寫入保護清單在哪裡查，寫在〔[Claude Code 開著 sandbox 時，agent 寫不進 .claude/skills 與家目錄的排查：允許寫入的範圍與寫入保護清單、Bash 指令與檔案工具受到的限制不同，以及要頻繁改 skill 時放寬 sandbox 與改用檔案工具的取捨](/work-log/claude-code-sandbox-protected-write-paths/)〕）；改哪一項 sandbox 設定由使用者決定，所以由使用者改。設定文件〈When edits take effect〉寫 Claude Code 監看設定檔、多數設定改了之後不必重啟，列出的常見例外裡沒有 `sandbox.network` 的鍵；這次加上之後沒有重啟，sandbox 裡下一條 `curl -sS -m 5 http://127.0.0.1:11434/api/version; curl -sS -m 5 http://127.0.0.1:11434/api/tags` 就連得上：

```text
{"version":"0.23.2"}
{"models":[]}
```

開啟之後，這台機器 localhost 上每一個監聽中的 port 都對這個專案的 sandbox 指令開放。開啟之前，在 sandbox 外執行 `lsof -nP -iTCP -sTCP:LISTEN` 列出 localhost 上監聽中的服務，其中不驗證身分的那些，開啟之後 sandbox 裡的指令都連得到。這份設定檔納入版本控制時，每一台拉到它的機器都直接生效，那幾台機器的 localhost 也要各自列一次。這一條要在 sandbox 外跑：Claude Code 給 agent 的 Bash 工具說明寫明，macOS 上 sandbox 裡的指令只看得到自己啟動的行程，sandbox 裡的 `lsof` 不會列出其他行程，也不報錯。

## 連線失敗成因的兩次誤判：歸給服務沒在跑、歸給 `allowedDomains`

**只看連線失敗判斷 sandbox 有沒有擋 localhost**：第一次檢查時 Ollama 確實沒在執行，`curl -s` 回 exit code 7。agent 據此判斷 sandbox 沒有攔截 localhost、失敗只是因為沒有服務在監聽，回報使用者「連得到已經在跑的 Ollama」。這個判斷在服務沒啟動時判不出來：當時 `allowLocalBinding` 還是 false，Seatbelt 同樣在擋，兩個成因同時存在，而 curl 那一側只看得到 exit code 7。服務的 log 出現 `Listening on` 之後，同一條連線仍然在 0 ms 失敗，sandbox 這個成因才分離出來。

**把 localhost 的直接連線當成 `allowedDomains` 管得到的連線**：接著 agent 看到走 proxy 的 `curl` 回 `Connection blocked by network allowlist`，建議使用者用 `/sandbox` 把 `localhost` 與 `127.0.0.1` 加進網路白名單。這個建議有兩處不成立：`/sandbox` 的面板（Mode、Overrides、Config 幾個分頁）不提供新增網域，使用者回報找不到可以加的地方；白名單只作用在走 proxy 的連線，而要連 Ollama 的 Go 工具不走 proxy（〈`allowedDomains` 的作用範圍：經過 proxy 的連線〉那一節）。agent 接著查 Claude Code 的文件，依〈A command fails to reach a server on localhost〉改成 `allowLocalBinding`。這次的錯誤訊息來自走 proxy 的那一條測試連線，而實際要用的是直接連線，兩條連線被擋的位置不同，判斷依的應是實際要用的那一條。

連線檢查用 `curl -s` 時，curl 連錯誤訊息一起不印：連線失敗時什麼都不印，指令沒有印 exit code 的話，空輸出跟伺服器回了一個空的回應在畫面上相同。`-sS`（不印進度、但印錯誤）加上 exit code，或 `-o /dev/null -w '%{http_code}'` 只印狀態碼，兩種寫法都讓失敗留下痕跡：連不上時 exit code 是 `7`、狀態碼是 `000`，連上時狀態碼是伺服器回的值。

```bash
curl -sS -m 5 http://127.0.0.1:11434/api/version; echo " exit=$?"
curl -s -m 5 -o /dev/null -w '%{http_code}\n' http://127.0.0.1:11434/api/version
```

## 判斷標準：sandbox 裡的指令連不上本機服務時的成因歸類

- **啟動服務時 `bind: operation not permitted`**：行程在 sandbox 裡、而 `allowLocalBinding` 是 false，屬於行程的環節，Seatbelt 不准監聽。`address already in use` 是已經有行程在監聽那個 port，跟 sandbox 無關。服務要在每個 session 開始時都已經在跑，由 launchd 這類系統服務管理員啟動，存活就不依賴某一次 session 做過什麼。
- **`curl` 回報 `Couldn't connect to server` 而 `after 0 ms`，服務的 log 在最近一次啟動之後寫出監聽的位址**：服務在跑，成因是 Seatbelt 擋下 localhost 的直接連線，屬於 `allowLocalBinding` 管的連線。log 沒有這一行時，失敗可能出在行程的環節，連線那一側還判斷不了。sandbox 裡的 `brew services info` 回 `Running: false`，這次跟服務實際的狀態不一致，不能當成服務沒在跑的證據。
- **錯誤訊息是 `Connection blocked by network allowlist`、或 Claude Code 回報 `not in this command's allowed_domains`**：連線走了 proxy，而目的地不在白名單裡，屬於 `allowedDomains`（或 auto mode 每條指令的 `allowed_domains`）管的連線。
- **sandbox 裡的程式連 localhost**：照 proxy 環境變數決定的程式因為 Claude Code 設的 `NO_PROXY` 與 `no_proxy` 而直接連，兩個都清空才走 proxy，這時用 `allowedDomains` 加 host:port 開放的範圍最小；Go 這類對 loopback 寫死不走 proxy 的程式，以及不讀 proxy 環境變數或不走 HTTP 的程式（資料庫 client），`allowedDomains` 都管不到。不改程式時，開 `allowLocalBinding` 的代價是 localhost 的每一個 port 都對 sandbox 裡的指令開放、而且准許監聽；把程式列進 `excludedCommands` 的代價是這支程式的檔案與網路存取都不受 sandbox 限制，而且串接其他指令時不生效；每次用 `dangerouslyDisableSandbox` 的代價是每一次都要經過權限判斷。
- **連線檢查的輸出是空的**：`curl -s` 把錯誤也關掉時，空輸出分不出連不上與伺服器回了空的回應；exit code `7`、HTTP 狀態碼 `000` 代表沒有連上。
