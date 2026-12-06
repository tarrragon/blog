---
title: "用 eza 取代 ls 之後，ls 在背景指令與管線裡卡住或列錯的排查：沒有路徑引數而 stdin 不是終端機時改讀 stdin 的觸發條件、管線與 /dev/null 與一般檔案與終端機當 stdin 的實測，以及依終端機分流的 ls 函式"
date: 2026-12-06
slug: "eza-reads-stdin-when-not-a-tty"
description: "把 ls 設成 eza 的別名之後，背景執行的腳本停在 ls 不動、管線裡的 ls 只列出幾個不相干的名字、或 ls 什麼都沒列出時讀：eza 在什麼條件下改從 stdin 讀要列的檔名、怎麼從卡住的程序確認它在等 stdin，以及只在終端機裡用 eza 的寫法"
tags: ["eza", "zsh", "shell", "cli", "claude-code"]
---

2026-12-06 在一台 macOS 15.3.1 的 Mac 上，zsh 5.9 搭配 oh-my-zsh，`~/.zshrc` 裡有 `alias ls="eza --icons"`，eza 的版本是 0.23.4。當時 Claude Code（2.1.337）派出的一個審查 agent 在背景執行一段臨時腳本：在暫存目錄建一個 Dart 套件的範例，中間用 `ls` 看一次目錄，再跑 `dart analyze`。

這篇整理那段腳本為什麼停住、怎麼確認停住的是哪一個程序與它在等什麼、eza 在哪些條件下改從 stdin（標準輸入）讀要列的檔名，以及只在終端機裡保留 eza 的 `ls` 寫法。別名為什麼會出現在 agent 的 shell 裡，寫在〔[Claude Code 的 Bash 工具裡的 shell 跟終端機不同的兩層](/work-log/claude-code-bash-tool-shell-snapshot/)〕；eza 本身的功能與什麼情境值得換，寫在〔[現代 CLI 替代工具：grep、find、cat 之外的選擇](/linux/tools/cli/modern-cli-replacements/)〕。

## 卡住的程序與它在等的輸入

審查 agent 背景執行的那段腳本（建 Dart 範例、`ls`、`dart analyze`）跑了 50 多分鐘沒有結束。用 `ps aux | grep 'dart analyze'` 找，列出的是一個 zsh 程序：它的整段指令文字裡有 `dart analyze` 這幾個字，所以被 grep 比對到，這一行只代表腳本還沒結束，看不出卡在哪一步。要看卡在哪一步，列出這個 zsh 底下還活著的子程序：

```bash
pgrep -P <外層 zsh 的程序編號> | xargs -I{} ps -o pid,etime,command -p {}
```

`pgrep -P` 列出父程序是那個編號的程序。這次只列出一個：`eza --icons`，已經跑了 53 分鐘。`dart analyze` 根本沒有啟動，腳本停在它前面的 `ls`。

接著看 eza 在做什麼：

```bash
ps -o pid,stat,etime,command -p <eza 的程序編號>   # STAT 是 S 或 I：睡眠中，在等某件事（macOS 睡超過約 20 秒標 I）
lsof -p <eza 的程序編號>                            # 檔案描述元 0（stdin）是 unix socket
sample <eza 的程序編號> 1                           # macOS 內建的堆疊取樣，取樣 1 秒
```

`lsof` 列出 eza 的檔案描述元 0 是一條 unix socket，檔案描述元 1、2 指向這個背景工作的輸出檔。`sample` 印出的主執行緒停在 `read`（Linux 上沒有 `sample`，對應的查法是 `ls -l /proc/<程序編號>/fd/0` 看 stdin、`cat /proc/<程序編號>/wchan` 看停在哪裡，這次沒有在 Linux 上實跑）。合起來是：eza 停在讀 stdin，而 Claude Code 的 Bash 工具在背景執行（`run_in_background`）的指令，stdin 是一條一直沒有關閉的 unix socket，讀取永遠等不到結尾。在終端機裡用 `指令 &` 放到背景的工作，stdin 仍然是終端機，不落在這個條件裡。

## eza 改讀 stdin 的條件：stdin 的種類與路徑引數的有無

eza 在什麼時候讀 stdin，可以在一個目錄裡換幾種 stdin 各跑一次。`command eza` 繞過別名、直接執行 eza，結果不受 shell 設定影響；`README.md` 換成目前目錄裡實際存在的一個檔名，`mdtools` 換成一個子目錄：

```bash
printf 'README.md\n' | command eza     # stdin 是管線
command eza < /dev/null                 # stdin 是空的
command eza < /etc/hosts                # stdin 是一般檔案
printf 'x\n' | command eza mdtools      # stdin 是管線，另外給了路徑引數
```

| stdin                    | 有沒有路徑引數  | 這次的輸出                                               |
| ------------------------ | --------------- | -------------------------------------------------------- |
| 管線，內容是 `README.md` | 沒有            | 只列出 `README.md`                                       |
| `/dev/null`              | 沒有            | 什麼都沒列                                               |
| `/etc/hosts`             | 沒有            | 把每一行當成檔名去找，逐行報 `No such file or directory` |
| 管線，內容是 `x`         | 有（`mdtools`） | 照常列出 `mdtools` 目錄的內容，不讀 stdin                |
| 終端機                   | 沒有            | 照常列出目前的目錄                                       |

所以 eza 0.23.4 在「沒有路徑引數，而且 stdin 不是終端機」時，把 stdin 的每一行當成要列的檔名（分隔字元可以用環境變數 `EZA_STDIN_SEPARATOR` 改，這次沒有設）。只要有一個路徑引數，或 stdin 是終端機，它就照一般的方式列目錄。這個條件下的後果取決於 stdin 是什麼：stdin 是一條不會關閉的連線時，eza 永遠等下去；stdin 帶著別的資料時，列出來的是那些資料當成的檔名，名字剛好都存在時 exit 0，有不存在的名字時逐行報 `No such file or directory` 並 exit 2；stdin 是空的時，什麼都不列，而且 exit 0。列空與名字剛好存在這兩種情況不報錯，腳本照樣往下跑，拿到的是錯的清單。

eza 的 man page 另外列了一個 `--stdin` 選項（「When you wish to pipe directories to eza/read from stdin」），讀起來像是要加這個選項才會讀 stdin；這次的實測不加也讀，判斷時以實測為準。在自己的版本上，把這一節的四行指令各跑一次就知道。

手動在終端機裡打 `ls` 時，stdin 是終端機，所以不會遇到。會遇到的位置是別名有載入、而 stdin 不是終端機的地方：在 stdin 不是終端機的 shell 裡用 `source` 載入的腳本（在終端機裡 `source` 的腳本，stdin 仍是終端機）、在互動 shell 裡打的 `while read` 迴圈（迴圈裡的 `ls` 會把迴圈還沒讀的每一行都讀走）、以及把使用者的別名帶進來執行指令的 coding agent（Claude Code 的 Bash 工具就是這樣，見〔[Claude Code 的 Bash 工具裡的 shell 跟終端機不同的兩層](/work-log/claude-code-bash-tool-shell-snapshot/)〕）。用 `bash script.sh`、`zsh script.sh` 或 `cron` 執行的腳本不載入 `.zshrc`，別名只寫在 `.zshrc` 時，裡面的 `ls` 是系統的 `ls`；非互動 shell 另外會讀的啟動檔與它們的影響，寫在〔[Claude Code 的 Bash 工具裡的 shell 跟終端機不同的兩層](/work-log/claude-code-bash-tool-shell-snapshot/)〕的〈子程序裡沒有快照的別名與函式〉。在腳本的環境裡跑一次 `type ls`（例如 `zsh -c 'type ls'`）就知道實際是哪一個。

## 只在終端機裡用 eza：依 stdin 分流的 ls 函式

保留「在終端機裡打 `ls` 得到 eza 的畫面」、同時讓其他地方的 `ls` 照一般的方式列目錄，要在執行的當下判斷 stdin 是不是終端機。別名做不到這件事：別名在 shell 讀到指令時就換成固定的文字，沒有條件判斷。所以把別名改成函式：

```zsh
unalias ls 2>/dev/null
ls() {
  if [[ -t 0 ]]; then
    eza --icons "$@"
  else
    command ls "$@"
  fi
}
```

`[[ -t 0 ]]` 檢查檔案描述元 0（stdin）是不是終端機。是的話跑 eza；不是的話用 `command ls` 跑系統的 `ls`，`command` 讓 zsh 略過同名的函式與別名。`unalias ls` 要寫在函式前面：`ls` 還是別名時，zsh 5.9 拒絕用 `ls() { … }` 定義同名的函式，報 `defining function based on alias 'ls'` 與 `parse error near '()'`，`.zshrc` 從那一行起不再往下載入。oh-my-zsh 的 `lib/theme-and-appearance.zsh` 在各平台都定義了一個 `ls` 別名（macOS 的 BSD `ls` 是 `alias ls='ls -G'`，Linux 是 `alias ls='ls --color=tty'`），所以即使 `.zshrc` 裡沒有寫別名，這一行也要留著。

不是終端機時改寫成 `eza --icons "$@" < /dev/null`、想讓 eza 讀到空的 stdin 就照常列目錄的寫法不成立：照〈eza 改讀 stdin 的條件〉那一節的表，沒有路徑引數時 eza 讀到空的 stdin 會什麼都不列，腳本裡的 `ls` 拿到的是空清單。沒有引數時補上 `.` 的寫法（`eza --icons "${@:-.}"`）也擋不住：`ls -t` 這類只帶選項的呼叫，`$@` 不是空的，不會補上 `.`。所以不是終端機時退回系統的 `ls`。bash 使用者把同一個函式放進 `.bashrc` 也成立（`[[ -t 0 ]]`、`command`、`unalias` 在 bash 都能用），驗證時把 `zsh -i -c` 換成 `bash -i -c`。

改完之後，開一個新的互動 shell 驗四種情況。`script -q /dev/null` 開一個 [PTY（Pseudo-Terminal，偽終端機）](/linux/dotfile/knowledge-cards/pty/)，讓 zsh 的 stdin 是終端機；`--git-ignore` 是只有 eza 認得的選項，用來分辨跑的是哪一個程式。最後一行把 `script` 自己的 stdin 接到 `/dev/null`，讓它在沒有終端機的環境裡不等輸入；在 Claude Code 開著 sandbox 的 Bash 工具裡，`script` 開不了 PTY（回報 `openpty: Operation not permitted`），這一行要在 sandbox 外跑（sandbox 管的範圍見〔[Claude Code 開著 sandbox 時，Bash 指令與 Write 寫出的檔案在 sandbox 內外的可見性實驗](/work-log/claude-code-sandbox-tmpdir/)〕）：

```bash
zsh -i -c 'type ls'                                    # ls is a shell function from ~/.zshrc
zsh -i -c 'printf "x\n" | ls | head -3'                # 列出目前的目錄，不是 x
zsh -i -c 'ls < /dev/null | head -3'                   # 列出目前的目錄，不是空的
script -q /dev/null zsh -i -c 'ls --git-ignore -1 >/dev/null && echo eza' < /dev/null
```

這次四項都符合：管線與 `/dev/null` 時跑的是系統的 `ls`，偽終端機裡跑的是 eza。`ll`、`la` 這類寫成 `alias ll='ls -lh'` 的別名，展開之後呼叫的是這個函式，同樣依 stdin 是不是終端機決定跑 eza 還是系統的 `ls`。

這個寫法的代價是在終端機裡把輸出接到管線時（`ls | grep md`），stdin 仍然是終端機，跑的仍然是 eza；eza 偵測到輸出不是終端機時會拿掉圖示與顏色，輸出格式跟系統的 `ls` 不完全相同，靠欄位位置解析 `ls` 輸出的指令會受影響。條件改成同時檢查輸出（`[[ -t 0 && -t 1 ]]`）可以讓這種情況也用系統的 `ls`，代價是在終端機裡用管線時也看不到 eza 的格式。另一條路是不蓋掉 `ls` 這個名字，把 eza 設成另一個別名（例如 `alias l='eza --icons'`），標準指令在任何情境都維持原本的行為，代價是要改打字的習慣。

## 判斷標準：ls 的結果不對或停住時

- **`ls` 停住，或只列出不相干的名字、列空**：先跑 `type ls`。它是 eza 的別名或函式，而且這次的 `ls` 沒有路徑引數、stdin 不是終端機時，就落在 eza 讀 stdin 的條件裡；停住代表 stdin 是一條沒有關閉的連線，列錯代表 stdin 帶著別的資料，列空代表 stdin 是空的（例如 `/dev/null`）。
- **確認停住的程序在等什麼**：用 `pgrep -P` 找出實際停住的子程序，用 `lsof` 看它的檔案描述元 0 是什麼，用 `sample` 看它停在哪一個系統呼叫。只用 `ps aux | grep <關鍵字>` 找，比對到的可能是外層 shell 的指令文字。
- **腳本裡要列目錄**：寫 `command ls`，或給明確的路徑引數（`ls .`）。`command ls` 跑的一定是系統的 `ls`，跟 shell 設定無關；給了路徑引數時，eza 0.23.4 不讀 stdin，但路徑前面接著一個在 eza 裡要帶值的選項時（`ls -t .` 的 `-t` 在 eza 是 `--time <欄位>`），路徑被當成那個選項的值，指令又沒有路徑引數，照樣讀 stdin。
- **在 shell 設定裡用 eza 取代 ls**：用執行當下判斷的函式，不用別名；判斷 stdin 是因為 eza 讀不讀 stdin 取決於 stdin 是不是終端機。換 eza 的版本之後，用〈eza 改讀 stdin 的條件〉那一節的四行指令重跑一次，確認條件沒有變。
