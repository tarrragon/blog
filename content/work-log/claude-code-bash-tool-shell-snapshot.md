---
title: "Claude Code 的 Bash 工具裡的 shell 跟終端機不同的兩層：快照帶進來的使用者別名與函式（ls、cd）、Claude Code 換掉的 grep 與 find 和補上的 rg、同一條指令在腳本子程序裡的不同結果，以及 shell 設定的改法"
date: 2026-12-06
slug: "claude-code-bash-tool-shell-snapshot"
description: "在 Claude Code 裡，agent 跑的 ls 停住或列錯、$(cd dir && pwd) 拿到一串目錄清單、grep -r 找不到 .gitignore 列的檔案、腳本裡的 rg 回報 command not found，或同一條指令在 Bash 工具裡與 bash script.sh 裡結果不同時讀：Bash 工具的 shell 從哪裡來、哪些設定被帶進來或換掉、怎麼查，以及在 shell 設定與腳本裡各自的處理"
tags: ["claude-code", "zsh", "shell", "grep", "ai-agent"]
---

2026-12-06 在一台 macOS 15.3.1 的 Mac 上，zsh 5.9 搭配 oh-my-zsh，Claude Code 2.1.337。當時在做的操作是：排查完〔[用 eza 取代 ls 之後，ls 在背景指令與管線裡卡住或列錯的排查](/work-log/eza-reads-stdin-when-not-a-tty/)〕那一次事件之後，在同一個環境查 Claude Code 的 Bash 工具執行的指令還受到哪些 shell 設定影響。

這篇整理 Claude Code 的 Bash 工具執行指令的那個 shell 從哪裡來，以及它跟終端機裡的 shell 不同的兩層：一層是從使用者的 shell 設定帶進來的別名與函式，這次查到的是 `ls` 與 `cd`；另一層是 Claude Code 自己把 `grep`、`find`、`rg` 換成呼叫它內建工具的函式。這兩層都只存在於 Bash 工具直接執行指令的那個 shell，agent 另外啟動的子程序（`bash script.sh`、`bash -c`）裡沒有，所以同一條指令在兩個地方結果不同。最後是這次在 shell 設定裡的處理，以及寫腳本時的寫法。Claude Code 產生這個 shell 的內部程式不在這篇的範圍，下文寫的是從快照檔與實測觀察到的行為；快照裡另有一段 `pkill` 的防護，跟這兩層無關，這篇不談。

## Bash 工具的 shell 從哪裡來：快照檔

Claude Code 的程序啟動時把使用者的 shell 環境擷取成一個快照檔，放在 `~/.claude/shell-snapshots/`；之後 Bash 工具每執行一條指令，先開一個新的 zsh 載入這個快照，再執行指令。在 Bash 工具裡用 `type` 查快照定義的函式，印出的來源就是這個檔：

```bash
type grep   # grep is a shell function from ~/.claude/shell-snapshots/snapshot-zsh-<編號>.sh
```

這次的快照檔依序有幾段，`grep -n '^# ' <快照檔>` 列得出段名：

| 段名                                                         | 內容                                                                 |
| ------------------------------------------------------------ | -------------------------------------------------------------------- |
| 開頭                                                         | `unalias -a`：先清掉所有別名                                         |
| `# Functions`                                                | 使用者 shell 裡定義的全部函式，含 `.zshrc` 與 oh-my-zsh 外掛的       |
| `# Shell Options`                                            | `setopt` 的設定                                                      |
| `# Aliases`                                                  | 使用者 shell 裡的全部別名，以 `alias -- 名稱=…` 重新定義             |
| `# Check for rg availability`                                | 系統沒有 `rg` 時，定義一個呼叫 Claude Code 內建 ripgrep 的 `rg` 函式 |
| `# Shadow find/grep with embedded bfs/ugrep`                 | 拿掉 `grep`、`find` 的別名，定義呼叫內建 ugrep、bfs 的函式           |
| `# Shadow pkill to refuse patterns matching the CLI process` | 定義 `pkill` 函式：樣式會比對到 Claude Code 自己的程序時拒絕執行     |

快照跟著 Claude Code 的程序產生，不是跟著 session：這次 Claude Code 的程序在 11-28 啟動，對應的快照檔時間戳是同一天，而 12-05 開的 session 用的仍是那一份；12-06 另一個新啟動的 `claude` 產生了新的快照。所以改完 `.zshrc`，要結束 `claude` 再重新啟動；在同一個 `claude` 裡用 `/clear` 或 `/resume` 開的 session 沿用舊的快照，重新執行 `claude --resume` 是新的程序，會產生新的快照。

Bash 工具執行指令的 shell 是非互動的（`[[ -o interactive ]]` 不成立），而 zsh 的非互動 shell 本來不讀 `.zshrc`（各個啟動檔在什麼 shell 載入，見 [Zsh 模組化配置](/linux/dotfile/02-shell-config/zsh-modular-config/) 的〈Zsh vs Bash 的配置檔載入順序〉）；別名與函式是由這個快照檔重新定義進來的。快照的內容來自 Claude Code 載入 `.zshrc` 的那一次。在 `.zshrc` 裡用「只在互動 shell 定義」的條件包住別名時，那一次的 shell 照理是互動的、條件成立，別名照樣進到快照；這一點是從快照的結構推論，這次沒有實測。

快照產生時環境變數 `CLAUDECODE` 已經是 1，這一點用一個探針確認：在 `.zshrc` 加一行 `[[ -n $CLAUDECODE ]] && __zshrc_saw_claudecode() { :; }`，重新啟動 `claude`，在 Bash 工具裡 `type __zshrc_saw_claudecode` 找得到這個函式，代表載入 `.zshrc` 產生快照的那一刻 `CLAUDECODE` 已經設好。所以 `.zshrc` 裡可以用 `[[ -n $CLAUDECODE ]]` 分出「這次是 Claude Code 在產生快照」。確認完之後探針那一行刪掉。

## 從 shell 設定帶進來的別名與函式：ls 與 cd

`.zshrc` 與 oh-my-zsh 定義的別名與函式，原樣進到 Bash 工具。給人在終端機裡用的設定，在 agent 的指令裡照樣生效，而 agent 的指令幾乎都不是在終端機裡執行的。這次查到的是 `ls` 與 `cd`。

**`ls` 是 eza 的別名**。`.zshrc` 的 `alias ls="eza --icons"` 進到快照。eza 在沒有路徑引數而 stdin 不是終端機時改從 stdin 讀檔名。Bash 工具的 stdin 不是終端機：一般執行的指令 stdin 讀得到結尾，裸 `ls` 列空；用 `run_in_background` 在背景執行的指令 stdin 是一條不會關閉的 unix socket，裸 `ls` 停住。條件、實測，以及給了路徑也照樣讀 stdin 的選項寫法（`ls -t <目錄>`），在〔[用 eza 取代 ls 之後，ls 在背景指令與管線裡卡住或列錯的排查](/work-log/eza-reads-stdin-when-not-a-tty/)〕。

**`cd` 是會順手列目錄的函式**。`.zshrc` 有：

```zsh
function cd {
    builtin cd "$@" && ls
}
```

在終端機裡，每次切換目錄就看到目錄的內容。到了 Bash 工具，agent 每寫一次 `cd`，指令的輸出前面就多一份目錄清單。這份多出來的輸出不只佔版面：取得目錄絕對路徑的常見寫法 `D=$(cd dir && pwd)`，在 Bash 工具裡拿到的是目錄清單加路徑：

```bash
D=$(cd scripts/mdtools && pwd); printf '%s\n' "$D" | wc -l     # 7：清單 6 行加路徑 1 行
D=$(builtin cd scripts/mdtools && pwd); echo "$D"              # 只有路徑
```

`scripts/mdtools` 是這次用的一個子目錄，換成自己目錄裡的任一個子目錄；行數隨那個目錄裡的檔案數而變。用 `$D` 組出來的路徑在後面的指令裡全部錯掉，而沒有任何一步報錯。Bash 工具的輸出裡多出一份目錄清單時，看起來像工具把輸出傳回了兩次，成因卻是 `cd` 函式印的；指令的輸出多出不是那條指令會印的內容時，先查指令裡有沒有 `cd` 這類被帶進來的函式。

快照裡的 `cd` 是 `builtin cd "$@" && ls -G`，跟 `.zshrc` 寫的 `ls` 不同。原因是 zsh 在定義函式時就展開函式內容裡的別名：`.zshrc` 定義 `cd` 的那一行在 oh-my-zsh 之後，oh-my-zsh 的 `lib/theme-and-appearance.zsh` 在系統的 `ls` 接受 `-G`（macOS 的 BSD `ls`）時定義了 `alias ls='ls -G'`，所以 `cd` 的內容在定義的那一刻變成 `ls -G`。查一個函式實際執行什麼，看 `typeset -f <函式名>` 印出的內容，不看設定檔裡寫的文字。

## Claude Code 換掉的 grep、find、rg

快照從 `# Check for rg availability` 起的最後三段是 Claude Code 自己加的，其中兩段處理搜尋工具：

- `rg`（`# Check for rg availability` 那一段）：系統沒有安裝 `rg` 時才定義，執行 Claude Code 內建的 ripgrep。
- `grep`（`# Shadow find/grep…` 那一段）：先 `unalias grep`，所以 oh-my-zsh 的 `grep` 別名（`--color=auto --exclude-dir={.bzr,CVS,.git,.hg,.svn,.idea,.tox,.venv,venv}`）不會進到 Bash 工具。參數符合函式裡列的幾種選項（`--null`、`-Z`、`--config` 這類）時，改跑系統的 `grep`；其餘情況執行 Claude Code 內建的 ugrep，並加上 `-G --ignore-files --hidden -I --encoding=UTF-8 --exclude-dir=.git --exclude-dir=.svn …`。
- `find`（同一段）：先 `unalias find`，再定義函式執行內建的 bfs，加上 `-S dfs -regextype findutils-default`。

`--ignore-files` 讓 ugrep 跳過 `.gitignore` 列的檔案，跟系統 `grep -r` 的搜尋範圍不同。在一個測試用的 git 目錄驗證，`.gitignore` 寫了 `build/`，`src/`、`.venv/`、`build/` 與根目錄的 `.hidden.txt` 各有一個含 `needle` 的檔：

```bash
grep -rl needle . | sort                 # Bash 工具的 grep 函式
command grep -rl needle . | sort         # 系統的 grep
bash -c 'grep -rl needle . | sort'       # bash 子程序裡的 grep
```

| 執行方式                      | 列出的檔案                                                       |
| ----------------------------- | ---------------------------------------------------------------- |
| Bash 工具的 `grep`（函式）    | `.hidden.txt`、`.venv/b.txt`、`src/a.txt`                        |
| `command grep`（系統）        | `./.hidden.txt`、`./.venv/b.txt`、`./build/c.txt`、`./src/a.txt` |
| `bash -c` 裡的 `grep`（系統） | 同上一列                                                         |

Bash 工具的 `grep` 找不到 `build/c.txt`，而且列出的路徑沒有 `./` 前綴；`.venv/` 與隱藏檔照樣搜得到。跳過的範圍只限各層目錄的 `.gitignore` 列的檔：`.git/info/exclude` 列的檔照樣搜得到，在指令裡直接指名被忽略的檔或目錄（`grep -rl needle build`）也搜得到，不是 git repo 的目錄裡有 `.gitignore` 時同樣照它跳過。要搜被 `.gitignore` 排除的檔案（建置產物、產生的檔案、log），或要跟腳本裡的結果一致時，寫 `command grep`。

## 子程序裡沒有快照的別名與函式：同一條指令在腳本裡的結果

快照只載入到 Bash 工具直接執行指令的那個 shell。agent 寫一支腳本再用 `bash script.sh` 或 `zsh script.sh` 執行時，那是一個新的程序，非互動的 zsh 與 bash 都不讀快照，也不讀 `.zshrc`。這時裡面的 `ls`、`cd`、`grep`、`find` 是不是系統的指令，取決於非互動 shell 另外會讀的啟動檔：zsh 會讀 `~/.zshenv`，bash 會讀 `$BASH_ENV` 指向的檔，別名與函式寫在那裡時，腳本裡照樣生效（bash 的非互動 shell 只讓函式生效，不展開別名）。兩個檔都沒有定義這些名字時，它們就是系統的指令；`rg` 存不存在則取決於系統有沒有安裝。查法是在腳本會用的 shell 裡跑 `type`：

```bash
type rg                                              # Bash 工具：系統沒有安裝 rg 時是快照裡的函式
bash -c 'command -v rg || echo 找不到 rg'             # 找不到 rg
zsh -c 'command -v rg || echo 找不到 rg'              # 找不到 rg
zsh -c 'type grep'; bash -c 'type grep'               # 這次兩個都是 /usr/bin/grep
```

這台機器沒有另外安裝 ripgrep。一支對每個 pattern 各呼叫一次 `rg` 的掃描腳本，用 `source` 在 Bash 工具裡執行時 `rg` 可用，用 `bash` 執行時每一次呼叫都是 `command not found`，腳本照樣跑完，每個 pattern 都印出 0 筆命中，看起來像全部通過。加上 `set -e` 也擋不住計數寫成管線的寫法：`n=$(rg … | wc -l)` 的結束狀態是 `wc` 的 0，腳本照樣往下跑，`n` 是 0。要在腳本裡用到快照裡的函式，用 `source script.sh` 在 Bash 工具的 shell 裡執行，不另開子程序。

反過來的情況也成立：在 Bash 工具裡驗過的 `grep -r` 結果，寫進腳本檔執行時多出 `.gitignore` 排除的那些檔案；在 Bash 工具裡會停住的裸 `ls`，在腳本子程序裡正常。

## 在 shell 設定裡的處理：ls、cd 與 grep

這次只改使用者的 `.zshrc`，目標是終端機裡的使用方式不變，而 Bash 工具的指令照一般的方式執行。

- **`ls`**：改成函式，在執行的當下檢查 stdin 是不是終端機，是的話跑 eza，不是的話跑系統的 `ls`；寫法與驗證在〔[用 eza 取代 ls 之後，ls 在背景指令與管線裡卡住或列錯的排查](/work-log/eza-reads-stdin-when-not-a-tty/)〕的〈只在終端機裡用 eza：依 stdin 分流的 ls 函式〉。函式會被快照照樣帶進 Bash 工具，而它的判斷在執行時才做，所以不依賴快照產生時的情境。
- **`cd`**：只在輸出是終端機時列目錄：

  ```zsh
  function cd {
      builtin cd "$@" || return
      [[ -t 1 ]] && ls
      return 0
  }
  ```

  這個 `cd` 寫在 `.zshrc` 裡 `ls` 函式（含它前面的 `unalias ls`）之前，`typeset -f cd` 印出的內容同樣是 `[[ -t 1 ]] && ls -G`；在終端機裡執行時，`ls -G` 叫到的是新的 `ls` 函式，實際跑的是 `eza --icons -G`。`[[ -t 1 ]]` 檢查檔案描述元 1（stdout）是不是終端機。`$(cd dir && pwd)` 的 stdout 是命令替換的管線，不列；終端機裡的 `cd` 照樣列。`|| return` 讓切換失敗時回傳 `builtin cd` 的失敗狀態，最後的 `return 0` 讓「不是終端機所以沒列」不被當成 `cd` 失敗。改完用 `zsh -i -c` 驗過：`$(cd scripts/mdtools && pwd)` 只拿到路徑，切換到不存在的目錄 exit 1，成功 exit 0，用 `script -q /dev/null` 開的 [PTY（Pseudo-Terminal，偽終端機）](/linux/dotfile/knowledge-cards/pty/) 裡 `cd` 照樣列出目錄。
- **`grep`**：不處理。Bash 工具裡的 `grep` 由 Claude Code 的函式決定，快照在定義函式之前就 `unalias grep`，所以 `.zshrc` 裡對 oh-my-zsh 的 `grep` 別名做什麼都影響不到它；在 `.zshrc` 加 `[[ -n $CLAUDECODE ]] && unalias grep` 這類寫法對 Bash 工具不生效。

比較過的其他做法與它們的結果：

| 做法                                                         | 結果                                                                                        |
| ------------------------------------------------------------ | ------------------------------------------------------------------------------------------- |
| 別名只在互動 shell 定義（`[[ -o interactive ]] && alias …`） | 產生快照的那一次條件成立，用互動與否判斷的寫法擋不住別名進到快照；推論，沒有實測            |
| 依 `CLAUDECODE` 決定定不定義別名或函式                       | 可行，快照產生時已經有 `CLAUDECODE`（上面的探針）；適合整批不想讓 agent 的 shell 載入的設定 |
| 不用標準指令名，把 eza 設成 `l`、`lt` 這類新名字             | 標準指令在任何情境都維持原本的行為；代價是改打字的習慣                                      |
| 只靠 agent 寫 `command ls`、`builtin cd`                     | 每一條指令都要記得，派出去的子 agent 不一定照做；這次停住的就是子 agent 寫的裸 `ls`         |

## 判斷標準：agent 的指令結果跟預期不同時

- **輸出多出不是那條指令會印的內容**：指令裡有 `cd` 或其他被帶進來的函式時，多出的內容是那個函式印的。`type <指令名>` 印出「shell function from …shell-snapshots…」就是快照裡的函式，`typeset -f <指令名>` 看它實際執行什麼。
- **`grep -r` 少了檔案**：在 Bash 工具裡，`grep` 是 Claude Code 的 ugrep 函式，會跳過 `.gitignore` 列的檔案；要完整的搜尋範圍寫 `command grep`。
- **同一條指令在 Bash 工具與腳本裡結果不同**：Bash 工具裡的 `ls`、`cd`、`grep`、`find`、`rg` 是快照的函式，`bash script.sh` 裡是系統的指令，或 `~/.zshenv`、`$BASH_ENV` 定義的別名與函式（在腳本會用的 shell 裡跑 `type <指令名>` 確認）；要一致，腳本裡的指令寫 `command <指令>`，或用 `source` 在 Bash 工具的 shell 裡執行。
- **腳本裡的掃描全部零命中**：工具在那個程序裡不存在（`command -v rg` 印空）時，每一次呼叫都失敗而腳本照樣跑完，零命中不代表沒有命中；工具存在、而且一個已知會命中的輸入確實命中時（[Positive Control（正對照）](/testing/knowledge-cards/positive-control/)），零命中才是結果。
- **改 shell 設定**：給終端機用的行為要在執行時判斷情境（`[[ -t 0 ]]`、`[[ -t 1 ]]`），或用 `CLAUDECODE` 在產生快照時排除；用互動與否判斷的寫法擋不住快照（推論）。改完要重新啟動 `claude` 才生效，快照在 Claude Code 的程序啟動時產生，同一個 `claude` 裡用 `/clear` 開的新 session 沿用舊的快照。在 Bash 工具裡 `type grep` 印出的快照檔，修改時間早於 `.zshrc` 的修改時間時，用的就是舊快照。
