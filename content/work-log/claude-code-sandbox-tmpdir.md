---
title: "Claude Code 開著 sandbox 時，Bash 指令與 Write 寫出的檔案在 sandbox 內外的可見性實驗：允許寫入的目錄裡的檔案、$TMPDIR 在 sandbox 內外的值，以及跨 sandbox 內外傳檔的路徑寫法"
date: 2026-12-06
slug: "claude-code-sandbox-tmpdir"
description: "Claude Code 開著 sandbox 時，agent 剛寫的檔案另一條指令回報找不到、git add 回報 did not match any files、或寫暫存檔時出現 operation not permitted 時讀：Write 工具與 sandbox 裡的 Bash 寫進允許目錄的檔案在 sandbox 外是否同一份、$TMPDIR 在 sandbox 內外各指向哪裡與能不能互相讀寫，以及傳檔時路徑怎麼寫"
tags: ["claude-code", "sandbox", "macos", "shell", "ai-agent"]
---

2026-12-06 在一台 macOS 15.3.1 的 Mac 上，Claude Code 2.1.337，用 `/sandbox` 開啟 Bash 指令的 [Sandbox](/llm/knowledge-cards/sandbox/)（訊息為「Sandbox enabled with auto-allow for bash commands」）。當時要驗證 2026-11 留下的一則筆記：「sandbox 模式下，Write 工具與 `mkdir` 寫出的檔案落在另一層，關掉 sandbox 執行的 `git add` 回報 `did not match any files`」。那則筆記的原始紀錄已經不在，當時的 Claude Code 版本也沒有記下。

這篇整理為了驗證這則筆記做的實驗與結果：Write 工具寫的檔、sandbox 裡的 Bash 寫的檔，在 sandbox 外是不是同一份內容；`$TMPDIR` 在 sandbox 內外各指向哪裡、兩邊能不能互相讀寫；以及 Claude Code 文件對 sandbox 範圍的說明。最後是跨 sandbox 內外傳檔時路徑的寫法，與那則筆記的判讀為什麼不成立。Bash 工具裡的 shell 從使用者設定帶進來的別名與函式，寫在〔[Claude Code 的 Bash 工具裡的 shell 跟終端機不同的兩層](/work-log/claude-code-bash-tool-shell-snapshot/)〕；允許寫入的範圍裡另外被保護的路徑（`.claude/skills` 這類），以及 Bash 指令與檔案工具受到的限制不同，寫在〔[Claude Code 開著 sandbox 時，agent 寫不進 .claude/skills 與家目錄的排查](/work-log/claude-code-sandbox-protected-write-paths/)〕；sandbox 裡的指令連本機服務被擋，寫在〔[Claude Code 開著 sandbox 時，agent 使用本機常駐服務的排查](/work-log/claude-code-sandbox-localhost-service/)〕。

## sandbox 管的範圍：文件的說明

Claude Code 的文件〈Sandboxing〉（`https://code.claude.com/docs/en/sandboxing`）寫的是存取限制：macOS 上用系統內建的 Seatbelt，Linux 上用 bubblewrap；sandbox 裡的指令預設可以寫入目前的工作目錄、每個使用者的暫存目錄（per-user temp directory），以及用 `--add-dir` 或設定加進來的目錄。文件另外寫明「The sandbox covers shell commands only. Claude’s file tools, MCP servers, and hooks run outside it.」，也就是 Write、Edit 這類檔案工具不在 sandbox 裡執行。文件沒有提到寫入會落在另一層檔案系統。

文件的〈Temporary directories〉另外寫明：「Unsandboxed commands inherit your shell's $TMPDIR when it is set, so while filesystem isolation is on, sandboxed and unsandboxed commands resolve $TMPDIR to different directories.」下文把兩個目錄分開命名：**sandbox 的暫存目錄**是 sandbox 裡 `$TMPDIR` 指的目錄，這次是 `/tmp/claude-501`（`501` 是這台機器上使用者的 UID，在 sandbox 裡用 `echo "$TMPDIR"` 查自己的），文件寫的 per-user temp directory 指的是這一個；**macOS 的使用者暫存目錄**是 sandbox 外 `$TMPDIR` 指的 `/var/folders/<…>/T/`，中間那一段每台機器、每個使用者都不同，在 sandbox 外用 `echo "$TMPDIR"` 查，它不在 sandbox 允許寫入的範圍裡。兩個名字都有「使用者」與「暫存」，指的是不同的目錄。

這次用實驗確認文件這兩段說法在這台機器上的樣子：sandbox 裡的寫入與 Write 工具的寫入，在 sandbox 外是不是同一份檔案；兩個暫存目錄之間能不能互相讀寫。

## 實驗：寫進允許目錄的檔案與兩個暫存目錄之間的讀寫

實驗的 repo 建在 Claude Code 替這個 session 準備的暫存工作區（scratchpad）底下，路徑是 `/private/tmp/claude-501/` 底下的一個子目錄，下文稱實驗目錄。macOS 的 `/tmp` 是 `/private/tmp` 的連結，所以實驗目錄就在 sandbox 的暫存目錄 `/tmp/claude-501` 底下；它在 sandbox 允許寫入的範圍裡，但不是工作目錄，工作目錄本身這次沒有測。表格裡「寫進實驗目錄」跟「寫進 sandbox 的暫存目錄」寫的是同一棵目錄樹，差在路徑是寫死的完整路徑還是用 `$TMPDIR` 組出來的。每一步的結果先寫進檔案再讀，用 `md5 -r` 比對內容，不依賴指令輸出的回顯。sandbox 外的那幾步，是在呼叫 Bash 工具時把參數 `dangerouslyDisableSandbox` 設成 `true` 執行，這個參數不寫在 shell 指令裡。

```bash
# （在這段之前，先用 Write 工具建立 $B/repo/from-write.txt）
# sandbox 內：建 repo、用 Bash 寫一個檔、寫一個 sandbox 暫存目錄底下的檔
mkdir -p "$B/repo" && git -C "$B/repo" init -q
mkdir -p "$B/repo/sub" && echo "written by sandboxed bash" > "$B/repo/sub/from-bash.txt"
echo "tmp by sandbox" > "$TMPDIR/sbx-probe.txt"
md5 -r "$B/repo/from-write.txt" "$B/repo/sub/from-bash.txt"; git -C "$B/repo" status --porcelain

# sandbox 外（dangerouslyDisableSandbox）：同樣的比對，再 git add
md5 -r "$B/repo/from-write.txt" "$B/repo/sub/from-bash.txt"
git -C "$B/repo" add -A && git -C "$B/repo" status --porcelain
echo "$TMPDIR"
```

`$B` 是實驗目錄，換成 sandbox 允許寫入、而且 sandbox 外也讀得到的一個新目錄（在 sandbox 裡用 `mktemp -d "$TMPDIR/sbx.XXXXXX"` 建一個，再把印出的完整路徑寫進兩段指令）；要驗工作目錄時，把 `$B` 換成工作目錄底下的一個新子目錄。

| 實驗                                      | 怎麼寫                                                | 誰讀                                                | 結果                                                                                                                                            |
| ----------------------------------------- | ----------------------------------------------------- | --------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| Write 工具寫進實驗目錄的 repo             | Write 工具                                            | sandbox 內的 `md5`、sandbox 外的 `md5` 與 `git add` | 兩邊 md5 相同（`9d0d9f26…`），sandbox 外 `git add` 成功                                                                                         |
| sandbox 內的 Bash 寫進實驗目錄的 repo     | `mkdir` 加 `echo >`                                   | 同上                                                | 兩邊 md5 相同（`6b8193f8…`），sandbox 外 `git add` 成功                                                                                         |
| sandbox 內的 Bash 寫進 sandbox 的暫存目錄 | `echo > "$TMPDIR/sbx-probe.txt"`                      | sandbox 外                                          | sandbox 外的 `$TMPDIR` 是 macOS 的使用者暫存目錄；用完整路徑 `/tmp/claude-501/sbx-probe.txt` 讀得到同一份內容                                   |
| Write 工具寫進 macOS 的使用者暫存目錄     | Write 工具寫 `/var/folders/<…>/T/sbx-write-probe.txt` | sandbox 內                                          | 用完整路徑讀得到；用 `"$TMPDIR/sbx-write-probe.txt"` 組路徑時 `No such file or directory`；sandbox 內寫入那個目錄回報 `operation not permitted` |

## 允許寫入的目錄裡的檔案：sandbox 內外是同一份

Write 工具寫進實驗目錄的檔與 sandbox 裡 Bash 寫進實驗目錄的檔，sandbox 外讀到的 md5 跟 sandbox 內相同，`git status` 兩邊都列出它們，sandbox 外的 `git add` 成功。這跟文件一致：在 macOS 上，Seatbelt 限制的是指令能寫到哪裡，寫進允許範圍的檔案就在真實的檔案系統上。Linux 的 bubblewrap 這次沒有測。工作目錄跟實驗目錄同樣在允許寫入的範圍裡，照文件的說明應該有相同的結果，這次沒有實測。

## $TMPDIR 在 sandbox 內外的值與互相讀寫

sandbox 內外的寫入差在 `$TMPDIR` 指向的目錄。兩個暫存目錄都是真的目錄、檔案也都在，但同一個寫法 `"$TMPDIR/x"` 在兩邊指的是兩個不同的檔：

- sandbox 裡寫 `"$TMPDIR/x"`，sandbox 外用 `"$TMPDIR/x"` 去讀或 `git add`，找不到檔案。
- sandbox 外寫進 macOS 使用者暫存目錄的檔，sandbox 裡用完整路徑讀得到，用 `"$TMPDIR/…"` 組出來的路徑找不到。
- sandbox 裡寫 macOS 的使用者暫存目錄，回報 `operation not permitted`：那個目錄不在 sandbox 允許寫入的範圍裡。

Claude Code 在 sandbox 開著時給 agent 的指示（這次 session 的 Bash 工具說明裡 sandbox 那一段寫著「For temporary files, always use the `$TMPDIR` environment variable」）是把暫存檔寫在 `$TMPDIR`，而 agent 偶爾也會為了某一步改用 `dangerouslyDisableSandbox` 重跑指令，或交給在 sandbox 外執行的 hook、[MCP（Model Context Protocol）](/llm/knowledge-cards/mcp/) 伺服器處理檔案。agent 在同一件工作裡兩種都用到時，就會遇到上面前兩種現象。hook 與 MCP 伺服器拿到的 `$TMPDIR` 這次沒有實測，是從文件寫的「hooks run outside it」與「unsandboxed commands inherit your shell's $TMPDIR」推出來的；要確認時，在 hook 裡把 `echo "$TMPDIR"` 寫進工作目錄底下的一個檔再讀。文件〈Temporary directories〉給的寫法是「To pass temporary files between the two, write them under the working directory instead.」

## 2026-11 那則筆記的判讀

那則筆記把現象解釋成「寫入落在 sandbox 的另一層、真實檔案系統上看不到」。Write 工具與 sandbox 裡的 Bash 寫進實驗目錄的兩個實驗，在 Claude Code 2.1.337 上的結果跟這個解釋不符，文件也沒有提到任何覆蓋層。當時 `git add` 找不到檔案的成因，原始紀錄不在、沒有重現；文件寫明、這次也重現的 `$TMPDIR` 不一致是一個符合現象的候選，沒有證據顯示當時就是它。當時的版本沒有記下，舊版本的 sandbox 是否有別的行為，這次無從確認。

## 判斷標準：開著 sandbox 時檔案找不到

- **另一條指令回報剛寫的檔案不存在**：兩條指令一條在 sandbox 內、一條在 sandbox 外（`dangerouslyDisableSandbox`、hook、MCP 伺服器都在 sandbox 外），而路徑是用 `$TMPDIR` 組的時，兩邊指的是不同的暫存目錄，成因是兩邊的 `$TMPDIR` 不同；改用工作目錄底下的路徑，或印出完整路徑再交給另一邊（hook 這類拿不到 agent 輸出的一方，只能用工作目錄底下的路徑）。sandbox 外 `echo "$TMPDIR"` 印空時（Linux 的 shell 常常沒有設），`"$TMPDIR/x"` 展開成 `/x`，跟 sandbox 裡指的又是不同的位置。
- **寫暫存檔回報 `operation not permitted`**：指令在 sandbox 裡，目標目錄不在允許寫入的範圍；暫存檔寫在 sandbox 的暫存目錄（`$TMPDIR`），不寫死 `/var/folders/…` 或 `/tmp` 底下的其他路徑。目標在工作目錄裡（例如 `.claude/skills`）仍回報 `operation not permitted` 時，目標在允許寫入的範圍裡、但在寫入保護清單上，見〔[Claude Code 開著 sandbox 時，agent 寫不進 .claude/skills 與家目錄的排查](/work-log/claude-code-sandbox-protected-write-paths/)〕。
- **懷疑檔案沒有寫進真實檔案系統**：寫完在 sandbox 內外各跑一次 `md5 -r <檔案>` 與 `git status`，兩邊一致就是同一份檔案；只看指令有沒有報錯，分不出寫到了哪裡。
- **引用舊的環境筆記**：筆記沒有記下版本與重現方式時，它的解釋可能已經跟現行版本不符，這次那則筆記的解釋就不成立；照它描述的現象做一次實驗，結果跟解釋一致再照它處理。
