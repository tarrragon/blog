---
title: "把腳本變成 Dock 上點一下就執行的圖示：捷徑與自製 App 的製作方式、維護成本，以及同名覆蓋、圖示不更新與輸出文字的權限詢問"
date: 2026-12-24
slug: "macos_script_as_dock_icon"
description: "有一支在終端機跑得起來的腳本，想改成在 Dock、選單列或控制中心點一下就執行時讀：各個位置從哪一版 macOS 開始能放、用捷徑與自己包 App 各要做什麼和之後要維護什麼、哪些步驟沒有指令可用，以及圖示被蓋掉、換了圖示沒更新、跳出是否允許輸出文字、點了圖示沒有執行時的成因"
tags: ["macos", "shortcuts", "dock", "automation"]
---

**事件說明**：2026-12-24，一台 Apple M4 的 Mac，macOS 15.3.1。當時在做的操作是：把一支重新連接 Sidecar 螢幕（用 iPad 當 Mac 的延伸螢幕）的腳本放到 Dock 上，先用 Swift 做成 App，之後改用「捷徑」。

這篇整理把腳本變成圖示時要做的選擇：Dock 上的圖示指向什麼、除了 Dock 還能放在哪些位置與各自需要的 macOS 版本、用「捷徑」、用內建的 `osacompile` 產生 App 與用 Swift 寫 App 各要做什麼、之後要維護什麼、哪些步驟沒有指令可用，以及依這些條件選做法的判斷標準。後半是使用「捷徑」時遇到的現象與成因：加入 Dock 時同名的 App 被蓋掉、換了圖示而 Dock 沒有更新、用 `shortcuts run` 執行時跳出是否允許輸出文字的詢問，以及點了圖示沒有執行。腳本的內容在[用指令把 Mac 的 Sidecar 連到指定的 iPad：列出 SidecarCore 的方法、先斷線再重連的腳本，以及斷線後程式當掉與列不出裝置的排查](/work-log/sidecar-connect-specific-ipad-from-command-line/)；「捷徑」在 iPhone 與 Mac 上的設定與用法在[捷徑（Shortcuts）在 iPhone、iPad 與 Mac 上的觸發方式、要先打開的設定、做不到的事，以及依觸發與動作組合的用法](/macos/macos_shortcuts_triggers_and_scope/)；自製 App 的完整步驟在[用指令把腳本包成 Mac App 並加進 Dock：App 資料夾、Swift 主程式、圖示、簽署與 Dock 設定的實作](/macos/hands-on/wrap-script-as-dock-app/)，那一篇用的是 Swift。

## Dock 圖示指向的對象與腳本需要 App 的原因

Dock 左側那一區的每個圖示指向一個 App，Dock 的設定檔記下那個 App 的位置與名稱。腳本是一個純文字檔，打開它時由別的程式處理：副檔名是 `.command` 的檔案與沒有副檔名而可以執行的檔案由終端機執行，每次會多出一個終端機視窗；其他的多半用文字編輯器開啟。要在 Dock 上點一下就執行腳本、又不打開終端機視窗，中間需要一個 App 負責呼叫它。

「捷徑」與自製 App 都在提供這個 App。把一個捷徑加入 Dock 時，macOS 會在家目錄的「應用程式」資料夾（`~/Applications`）產生一個小 App，它的作用是執行那個捷徑。自製 App 則由使用者自己產生這個負責呼叫的 App：可以用內建的 `osacompile` 從一行 AppleScript 產生，也可以自己用 Swift 寫。

## 啟動腳本的位置與方式，以及需要的 macOS 版本

捷徑不必另外寫程式就能放到下面每一個位置，自製 App 除了 Dock 以外都要另外寫程式或搭配其他工具。捷徑在各位置能用的 macOS 版本不同（依 Apple〈Shortcuts User Guide〉的 Mac 版與〈What's new in Shortcuts for iOS, iPadOS, macOS, watchOS, and visionOS 26〉，2026-12-24 讀取）：

| 位置                 | 捷徑                                                                               | 自製 App                                                                             |
| -------------------- | ---------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| Dock                 | macOS 15 可用，選「加入Dock中」                                                    | 可用                                                                                 |
| 選單列               | macOS 15 可用，在詳細資訊勾選「釘選於選單列」；macOS 26 起也能把單一捷徑放上選單列 | 要另外寫選單列的程式                                                                 |
| 鍵盤快速鍵           | macOS 15 可用，在詳細資訊選「加入鍵盤快速鍵」                                      | 要另外寫註冊快速鍵的程式，或用其他工具指定                                           |
| 控制中心             | macOS 26 起                                                                        | 要另外寫控制中心的項目                                                               |
| 由事件觸發（自動化） | macOS 26 起                                                                        | 要另外寫監聽事件的程式，或交給 [launchd](/llm/knowledge-cards/launchd-service/) 排程 |

不常用的腳本不必佔 Dock 的位置：捷徑與 App 都能用 Spotlight（按 `Command + 空白鍵`）搜尋名稱來啟動。

Dock 與「釘選於選單列」的差別是點擊的次數：Dock 的圖示點一下就執行，選單列要先點「捷徑」的圖示、再從清單選。滑鼠本來就在 Dock 附近時，Dock 比較快；手在鍵盤上時，鍵盤快速鍵不必移動滑鼠。從 Dock 與選單列執行時，目前選取的檔案或文字不會交給捷徑；會把內容交給捷徑的入口，寫在[捷徑（Shortcuts）在 iPhone、iPad 與 Mac 上的觸發方式、要先打開的設定、做不到的事，以及依觸發與動作組合的用法](/macos/macos_shortcuts_triggers_and_scope/)的〈手動觸發：iPhone、iPad 與 Mac 各有的入口〉。

## 用捷徑：執行腳本的動作、要打開的設定與手動的步驟

在「捷徑」App 按「＋」新增一個捷徑，搜尋「執行Shell工序指令」動作加進去，再替捷徑取名；加入 Dock 之後，圖示顯示的就是這個名稱。整個捷徑只有這一個動作，動作裡寫腳本的路徑：

```bash
~/.local/bin/my-script
```

`~/.local/bin/my-script` 換成自己腳本的路徑。這裡寫路徑，因為捷徑執行 shell 時不一定會載入終端機的設定檔，只寫 `my-script` 時，shell 可能在它的搜尋路徑裡找不到這支腳本。腳本需要引數時，接在路徑後面，寫法跟在終端機一樣。腳本留在原本的位置，之後修改腳本時，捷徑不用跟著改。

執行含有這種動作的捷徑之前，要在「捷徑」App 的「設定」→「進階」勾選「允許執行工序指令」。這個設定控制捷徑能不能執行腳本類的動作，關閉時，自己寫的與從別人那裡加入的捷徑都不能執行這類動作。Apple 的手冊沒有寫預設值，寫的是執行這類捷徑之前要先打開這個設定，並提醒可能造成資料遺失；維持關閉適合不執行腳本的人，加入別人的捷徑時，裡面的腳本不會執行。這次要執行的是自己寫的腳本，所以要打開。打開之後對每一個捷徑都有效，所以之後加入別人的捷徑時，要先檢查裡面的動作再執行。

上面的步驟沒有指令可以代替。macOS 的 `shortcuts` 指令的子命令是 `run`、`list`、`view` 與 `sign`，分別是執行、列出、打開編輯畫面與簽署，沒有新增的子命令。可以用程式做到的是產生一個捷徑檔再簽署，讓使用者按兩下檔案、按「加入捷徑」匯入：

```bash
shortcuts sign --mode anyone --input unsigned.shortcut --output my-shortcut.shortcut
```

`--input` 是未簽署的捷徑檔，它是一個 property list，裡面列出每個動作的識別碼與參數；Apple 沒有公開這個格式的文件，產生的方法不在這篇的範圍。`--output` 是簽署之後的檔案。`--mode` 有兩個值：預設的 `people-who-know-me` 讓認識簽署者的人匯入，`anyone` 讓任何人匯入，代價是用 `anyone` 簽署時 Apple 會收到一份捷徑的內容做驗證（Apple 手冊的說明）。這台 Mac 上用預設值簽署失敗，指令印出輸出檔不存在的錯誤；改用 `anyone` 成功，產生的檔案也順利匯入。捷徑裡寫了密碼、金鑰或私人路徑時，用哪一種簽署都不適合交給別人，因為收到檔案的人可以打開捷徑看到裡面的內容；用 `people-who-know-me` 時，檔案另外包含簽署者的聯絡資訊。

建立或匯入捷徑、勾選「允許執行工序指令」，以及在「捷徑」App 的捷徑清單對它按右鍵、選「加入Dock中」，這幾步都要由使用者在畫面上操作。

## 用 osacompile 產生 App：一行 AppleScript 與產生的 App 的行為

`osacompile` 是 macOS 內建的指令，把 AppleScript 編譯成 App，不需要 Xcode Command Line Tools。AppleScript 的 `do shell script` 執行一段 shell 指令，所以一行就能產生一個執行腳本的 App。先確認沒有同名的 App：

```bash
mkdir -p "$HOME/Applications"
ls -d "$HOME/Applications/My Script.app"
```

印出 `No such file or directory` 才繼續。印出路徑代表已經有同名的 App，要先換一個名稱，因為 `osacompile` 會直接取代同名的 App，不會詢問；重做自己之前產生的那一個時，取代就是要的結果。

```bash
osacompile -o "$HOME/Applications/My Script.app" -e 'do shell script "$HOME/.local/bin/my-script"'
```

`My Script.app` 是要產生的 App，`$HOME/.local/bin/my-script` 是要執行的腳本，兩者換成自己的。腳本的路徑含空白時，路徑外面要再加一層 `\"`，例如 `-e 'do shell script "\"$HOME/my tools/my-script\""'`。腳本的結束碼不是 0 時，App 會跳出視窗，錯誤訊息是腳本印到錯誤輸出的文字；成功時不顯示任何視窗就結束。

產生之後從 Finder 把 App 拖進 Dock。App 用的是 AppleScript 的預設圖示。它是一般的 App，沒有固定在 Dock 上時，執行期間 Dock 會多出它的圖示；已經固定時，用的是原本那個圖示（依一般的行為推論）。要換圖示，或讓它執行時不出現在 Dock 與選單列，要改 App 裡的檔案，改完之後原本的簽署失效，要用 `codesign --force --sign -` 重新簽署；之後重跑 `osacompile` 會取代整個 App，這些修改要重做一次。這次直接執行 App 裡的程式，確認了成功與失敗兩種結果，沒有從 Dock 點擊過。

## 用 Swift 寫 App：組成的檔案、安裝腳本與要維護的部分

App 是一個照固定結構排列的資料夾，裡面放執行檔、圖示，以及記載 App 名稱與識別碼的 `Info.plist`。這次的版本用 Swift 寫了約 40 行的主程式，啟動之後執行腳本，失敗時跳出訊息；另一支約 100 行的安裝腳本負責編譯、畫圖示、簽署、把 App 寫進 Dock 的設定檔，再重新啟動 Dock。安裝腳本做的事拆成逐條的指令與完整的程式碼，寫在[用指令把腳本包成 Mac App 並加進 Dock：App 資料夾、Swift 主程式、圖示、簽署與 Dock 設定的實作](/macos/hands-on/wrap-script-as-dock-app/)；把那些指令收進一支腳本，就是這裡說的安裝腳本。

用 Swift 寫換到的是對 App 的控制：失敗視窗的內容、執行時要不要出現在 Dock、圖示與執行期間的介面都由自己決定，原始碼的每次修改也留在版本控制裡。代價是使用者要維護這約 140 行程式，而且每一台要建立它的 Mac 都要先裝好 Xcode Command Line Tools。

## 用指令把 App 加入 Dock 的代價

App 不論用 `osacompile` 還是 Swift 產生，都能從 Finder 拖進 Dock。連這一步都要用指令完成時，要改寫 Dock 的設定檔再重新啟動 Dock；這個設定檔的格式 Apple 沒有公開文件，macOS 更新之後可能要重寫。寫入的程式與備份的方式，也在上一節連結的實作文章裡；那支程式用 `swift` 執行，需要 Xcode Command Line Tools。

## 三種做法的成本與選擇的依據

三種做法最後都是執行同一支腳本，差別在建立與維護的成本：

| 項目             | 捷徑                                                                                          | `osacompile` 產生的 App | 用 Swift 寫的 App                             |
| ---------------- | --------------------------------------------------------------------------------------------- | ----------------------- | --------------------------------------------- |
| 要維護的內容     | 一行指令                                                                                      | 一行指令                | 主程式、安裝腳本                              |
| 建立             | 手動操作                                                                                      | 執行一個指令            | 執行安裝腳本，要先有 Xcode Command Line Tools |
| 換一台 Mac       | 「iCloud同步」帶捷徑過去；腳本要另外安裝，「允許執行工序指令」與加入 Dock 要在新的 Mac 上重做 | 腳本另外安裝，指令重跑  | 腳本與編譯工具另外安裝，安裝腳本重跑          |
| 修改要執行的指令 | 在捷徑裡直接改                                                                                | 改指令重跑              | 改程式、重新編譯                              |
| 額外的設定       | 要打開「允許執行工序指令」                                                                    | 不用                    | 不用                                          |
| 圖示             | 在「捷徑」App 裡選                                                                            | 要自己換檔案並重新簽署  | 由程式決定                                    |
| Dock 以外的入口  | 選單列、鍵盤快速鍵等，見上面的表                                                              | Spotlight               | Spotlight，其他的要另外寫程式                 |

依需要的條件，適合的做法不同：

- **要用選單列、鍵盤快速鍵、控制中心或自動化啟動，或想直接在畫面上選圖示**：適合捷徑。用 `osacompile` 或 Swift 產生的 App 要從這些入口啟動，得另外寫程式或搭配其他工具；要換圖示，得改 App 裡的檔案或畫圖示的程式。
- **只要在 Dock 上點一下執行腳本，產生 App 的過程要用指令完成**：適合 `osacompile`。要在很多台 Mac 上重做、電腦經常重設，或由腳本與 coding agent 代為建立，都屬於這一種，重跑一行指令就能重新產生 App，這一步不需要編譯工具。加入 Dock 是另一步：從 Finder 拖曳時，每一台都要動手拖一次；照〈用指令把 App 加入 Dock 的代價〉改寫設定檔時，那一台要先有 Xcode Command Line Tools。
- **執行時需要自己的介面**：適合用 Swift 寫，例如要顯示進度視窗，或依腳本的結果顯示不同的訊息。

只有一兩台 Mac、又可以自己動手點幾分鐘時，捷徑與 `osacompile` 的成本接近。之後可能要用 Dock 以外的入口時，適合捷徑；不想打開「允許執行工序指令」時，適合 `osacompile`，因為這個設定打開之後對每一個捷徑都有效。兩項都不在意時，選哪一種，點擊之後的結果都相同。

「所有步驟都要自動完成」這個要求會排除捷徑，因為捷徑的建立一定有手動步驟，但它不代表一定要自己寫程式：這次為了自動完成而用 Swift 寫了 App，付出約 140 行程式的維護成本，而產生 App 這一步用 `osacompile` 的一行指令就做得到，剩下要寫程式的只有用指令加入 Dock 的那一段，改成從 Finder 拖一次就不用寫。上面那張表的每一列在動手之前就能確認，先列出有哪些做法再比較成本，可以避免做完之後才發現有更省的做法。

## 加入 Dock 時同名的 App 被蓋掉

捷徑加入 Dock 時產生的 App 以捷徑的名稱命名，放在 `~/Applications`。那裡已經有同名的 App 時，這次看到的結果是原本的 App 被直接取代，沒有詢問：自製的 App 與捷徑都叫「連接 iPad」，加入之後，`~/Applications/連接 iPad.app` 的內容變成捷徑產生的版本。

用 `Info.plist` 裡的識別碼（bundle identifier），可以查出目前是哪一個：

```bash
plutil -extract CFBundleIdentifier raw ~/Applications/<App 名稱>.app/Contents/Info.plist
```

`<App 名稱>` 填 Finder 裡看到的名稱，含空白時整條路徑要加引號，並把 `~` 改寫成 `$HOME`。捷徑產生的 App，識別碼的開頭是 `com.apple.shortcuts.droplet`；印出其他的值，或印出 `Could not extract value`（這個 App 沒有識別碼），都代表它不是捷徑產生的。清理舊的 App 之前先查這個值，可以避免刪掉捷徑正在使用的那一個。

## 換了捷徑的圖示而 Dock 沒有更新

捷徑產生的 App 裡有一份自己的圖示檔（`Contents/Resources/ShortcutIcon.icns`），是加入 Dock 當時的圖示。之後在「捷徑」App 裡換圖示時，這次看到 Dock 仍顯示舊的；從圖示檔的位置推論，換圖示只改了捷徑本身，沒有改寫那份複本。

要讓 Dock 顯示新的圖示，就要重新產生那個 App：先把圖示從 Dock 移除，把 `~/Applications` 裡的那個 App 丟到垃圾桶，再從「捷徑」加入 Dock 一次。丟掉的是 Dock 用的 App，捷徑本身仍在「捷徑」App 裡。這幾步是依上面的推論寫的，沒有實跑確認。

## 跳出「要允許輸出文字項目嗎」的詢問

捷徑把資料交給別的程式之前，macOS 會先詢問使用者。這次的視窗寫著「要允許『連接 iPad』輸出 1 個文字項目嗎？」，出現的時機是在終端機用 `shortcuts run` 執行捷徑。腳本執行時印出進度文字，捷徑把最後一個動作的輸出當成自己的結果，`shortcuts run` 再把這個結果交給終端機，於是觸發詢問。使用者沒有回應時，`shortcuts run` 會一直等，看起來像捷徑卡住，而腳本已經執行完。從 Dock 點擊時，這次的系統紀錄顯示同一個捷徑每次都在幾秒內執行完，沒有停下來等待。

「允許一次」只適用於這一次；選「永遠允許」之後，下一次執行不再詢問（Apple 手冊的說明）。腳本的輸出沒有用途時，可以讓它不印出文字，捷徑就沒有要交出去的內容：

```bash
~/.local/bin/my-script > /dev/null
```

`> /dev/null` 只丟掉一般輸出，腳本印到錯誤輸出的訊息仍然會保留，失敗時還看得到原因。

## 點了圖示而捷徑沒有執行時的判讀

點了圖示而捷徑沒有執行，成因可能是點到別的圖示、捷徑或腳本執行失敗，或 Dock 沒有啟動捷徑產生的 App。

- **點到的是別的圖示**：「捷徑」App 開著時，Dock 會在固定圖示的右邊顯示它自己的圖示，位置跟剛加入的捷徑很近，點它只會打開「捷徑」App。滑鼠停在圖示上時顯示的名稱可以分辨兩者，結束「捷徑」App 之後，它的圖示也會消失。這次使用者點了圖示而捷徑沒有執行，最後發現點到的是「捷徑」App 的圖示，不是剛加入的那一個。
- **捷徑或腳本失敗**：在「捷徑」App 裡按執行，或在終端機執行 `shortcuts run "<捷徑名稱>"`。在這裡同樣失敗，代表成因在捷徑或腳本，跟 Dock 無關。
- **Dock 沒有啟動 App**：確認點的是捷徑的圖示、而且捷徑在「捷徑」App 裡能執行之後，按兩下 `~/Applications` 裡的那個 App。這樣能執行而從 Dock 不能時，成因在 Dock 上的那個圖示；從「捷徑」重新加入會產生新的圖示。

系統紀錄可以用來確認捷徑有沒有被執行。執行捷徑的程序在紀錄裡叫 `BackgroundShortcutRunner`，下面的指令只列出它的紀錄：

```bash
/usr/bin/log show --last 5m --info --predicate 'process == "BackgroundShortcutRunner"' | grep -E 'finished running|runSource'
```

`--last 5m` 是往回查的時間。捷徑執行完時，會有一行 `Shortcut … has finished running`；`runSource` 是啟動的來源，`droplet` 代表從加入 Dock 時產生的 App 啟動，`commandline` 代表從 `shortcuts run` 啟動。完全沒有輸出時，先在終端機用 `shortcuts run "<捷徑名稱>"` 執行一次，再跑同一條指令，也就是做一次 [Positive Control（正對照）](/testing/knowledge-cards/positive-control/)：執行之後印得出紀錄，先前的空輸出才代表那段時間沒有捷徑經由這個程序執行。指令寫完整路徑 `/usr/bin/log`，因為 zsh 有一個同名的內建指令 `log`，只寫 `log` 時執行的是內建的那一個，它印出 `too many arguments` 就結束。指令後面加了 `2>/dev/null` 時，這行錯誤訊息也會被丟掉，結果看起來跟查不到紀錄相同。
