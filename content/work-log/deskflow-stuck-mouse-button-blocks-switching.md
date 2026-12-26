---
title: "Deskflow 連線正常但游標切不到另一台電腦的排查：切換要通過的條件、預設 log 沒有寫出的擋下原因、macOS 殘留的滑鼠按鍵狀態，以及關掉按鍵檢查的代價"
date: 2026-12-26
slug: "deskflow-stuck-mouse-button-blocks-switching"
description: "用 Deskflow 共用鍵盤滑鼠，client 顯示已連線、游標推到螢幕邊緣卻過不去，權限與螢幕佈局都正確、log 沒有跟切換有關的錯誤、重新啟動 Deskflow 也沒有改善時讀：怎麼從 log 與系統狀態分辨切換停在哪一個條件，以及怎麼查出 macOS 是否還把某顆滑鼠按鍵記成按住"
tags: ["macos", "deskflow", "mouse", "troubleshooting"]
---

2026-12-26 在一台 macOS 15.3.1 的 Mac 上，Deskflow 1.27.0 以 server 的身分執行，把這台 Mac 的鍵盤與滑鼠分享給一台 Windows 電腦（client，同樣是 1.27.0）。Mac 接了一支無線滑鼠與一支有線滑鼠，螢幕佈局把 Windows 電腦排在 Mac 的右邊。當時在做的操作是：Windows 電腦重新開機並連回來之後，把游標從 Mac 推向 Windows 電腦。

這篇整理 Deskflow 的 client 已經連線、游標卻留在 server 上時的排查：游標碰到螢幕邊緣之後要通過哪些條件才會切換；權限、連線、螢幕佈局、切換設定與 event tap（macOS 讓程式接收輸入事件的機制）各自怎麼確認；哪些擋下切換的原因在預設的 log 等級不會寫出來；macOS 記錄滑鼠按鍵的合併狀態與硬體狀態怎麼讀；按鍵狀態殘留時怎麼清除；用設定略過按鍵檢查的代價；以及從 log 與系統狀態分辨切換停在哪一個條件。切換條件與 log 等級取自 Deskflow 1.27.0 的原始碼，其他版本可能不同。Deskflow 的安裝、TLS 憑證的設定與 Windows 端的排查不在這篇的範圍。

## 從游標碰到螢幕邊緣到切換完成的條件

client 連上 server 與游標切換到 client 是兩件事。client 用 TCP 與 TLS 跟 server 建立連線；游標推到邊緣時要不要切換，由 server 在每一次滑鼠移動時判斷。下列條件都成立時，游標才會離開 Mac：

- **server 收到滑鼠移動事件**：Deskflow 的核心程序 `deskflow-core` 建立 event tap，從 macOS 接收全部滑鼠與鍵盤事件。沒有權限或 event tap 被停用時，server 收不到滑鼠移動事件。
- **游標到達桌面的邊緣**：邊緣指包住所有螢幕的最小矩形的四邊。兩台螢幕相鄰的那一側不算邊緣；螢幕高度不同時，較矮那台的上緣或下緣可能也不在這個矩形的邊上。
- **那個方向有已連線的電腦**：server 依螢幕佈局找出相鄰電腦的名稱，再確認那個名稱的 client 已連線。
- **切換沒有被設定延後或限制**：設定了切換延遲（`switchDelay`）或連碰兩下才切換（`switchDoubleTap`）時，碰到邊緣不會立刻切換；設定了停用螢幕角落（`switchCorner` 開頭的選項）時，游標在那個角落不會切換。
- **使用者沒有把游標鎖定在目前的電腦**：server 是 Mac 時，鎖定由自訂的熱鍵或「啟動時就鎖定」的設定（`defaultLockToComputerState`）造成。Deskflow 也用 Scroll Lock 鎖定，但 1.27.0 的 macOS 按鍵對照表沒有 Scroll Lock，這個鍵在 Mac 上不會生效；這一點是從原始碼讀出來的，沒有實際按過。
- **沒有滑鼠按鍵被按住**：server 讀到任何一顆按鍵是按住的狀態時，不切換。

游標鎖定與滑鼠按鍵的檢查只在 `disableLockToComputer` 是預設的 `false` 時執行，這個設定的作用在〈略過按鍵檢查的設定與代價〉那一節。

按鍵檢查的效果是保住拖曳：使用者按住按鍵把視窗拖到螢幕邊緣時，游標留在目前的電腦，拖曳不會中斷。這個效果是從檢查的邏輯推論的，原始碼的註解沒有說明用意。

## 權限、連線、螢幕佈局、切換設定與 event tap 的確認方式

權限、連線、螢幕佈局、切換設定與 event tap 各有一處可以讀到狀態，讀取時不必重新啟動 Deskflow。

**權限**在「系統設定 > 隱私權與安全性」的「輔助使用」與「輸入監控」裡。管理隱私權限的背景程序 `tccd` 另外在系統日誌記下 `deskflow-core` 啟動時查詢權限的結果：

```bash
# --last 填的時間要涵蓋 deskflow-core 的啟動時間；2h 是兩小時
/usr/bin/log show --last 2h --style compact \
  --predicate 'process == "tccd" AND eventMessage CONTAINS "AUTHREQ_"' |
  grep -E "AUTHREQ_(CTX|RESULT): msgID=$(pgrep -x deskflow-core)\."
```

`msgID` 小數點前面的數字是提出查詢的程序編號，指令用它只留下 `deskflow-core` 的查詢；少了這個條件，輸出會混進其他程式的權限結果。同一次查詢的兩行有相同的 `msgID`：

- **`AUTHREQ_CTX`** 的 `service=` 是查的權限：`kTCCServiceAccessibility` 是輔助使用，`kTCCServiceListenEvent` 是輸入監控。
- **`AUTHREQ_RESULT`** 的 `authValue=` 是結果：`2` 代表允許，`0` 代表拒絕。`2` 與 `0` 的意思是網路上流通的解讀，Apple 沒有公開文件。

沒有輸出時，先用 `pgrep -x deskflow-core` 確認程序在執行（沒有印出編號時，上面的指令比對不到任何一行），再確認 `--last` 的範圍包含它的啟動時間。

指令寫成 `/usr/bin/log`，是因為 zsh 有一個同名的內建指令 `log`。在 zsh 裡只寫 `log` 時執行的是內建指令，錯誤訊息又被導到 `/dev/null` 的話，得到的空白輸出看起來像是沒有紀錄。

**連線**用 `lsof -nP -iTCP:24800` 確認，`24800` 是 Deskflow 預設的連接埠。`LISTEN` 那一行代表 server 正在等待連線，`ESTABLISHED` 那一行代表 client 的 TCP 連線已經建立。client 的名稱不在佈局裡時，server 會中斷連線，並在 log 寫出 `unrecognised client name`。

**螢幕佈局**在 `~/Library/Deskflow/deskflow-server.conf` 的 `links` 段。下面的 `mac` 與 `windows` 是佔位的電腦名稱，這一段的意思是 `windows` 在 `mac` 的右邊：

```text
section: links
	mac:
		right = windows
	windows:
		left = mac
end
```

**切換設定**在同一個資料夾的 `Deskflow.conf`。`enableSwitchDelay` 與 `enableSwitchDoubleTap` 是切換延遲與連碰兩下的開關，`defaultLockToComputerState` 是啟動時就鎖定的開關，`switchCornerTopLeft` 這類以 `switchCorner` 加上位置命名的是四個角落的開關。這些開關全部是 `false` 時，沒有設定會延後或限制切換，也不會在啟動時鎖定游標。

**event tap** 的狀態由系統函式 `CGGetEventTapList` 列出，〈讀出合併狀態、硬體狀態與 event tap 的腳本〉那一節的腳本會讀它。`enabled=True` 代表 event tap 啟用中；平均延遲不是 0，表示 event tap 處理過事件。

這次事件裡，`deskflow-core` 查詢的權限都是允許，連線已經建立，佈局正確，延後、限制與啟動時鎖定的設定都沒有開啟，event tap 啟用中而且處理過事件。這些結果排除了收不到事件、右邊沒有已連線的電腦，以及設定造成的延後與鎖定。游標的位置沒有量，只知道使用者把游標推向右邊；使用者是否用熱鍵鎖定了游標、是否有按鍵被按住，要從 log 與按鍵狀態查。

## 預設 log 等級會寫出與不會寫出的訊息

Deskflow 的 log 顯示在主視窗裡，預設等級是 Info，也預設不寫成檔案，關掉主程式就消失。游標推到邊緣時可能出現的訊息分屬不同的等級：

| 訊息                                                  | 等級    | 代表的狀態                                                          | 預設的 log 是否寫出 |
| ----------------------------------------------------- | ------- | ------------------------------------------------------------------- | ------------------- |
| `switch from "A" to "B" at x,y`                       | INFO    | 游標從 A 切換到 B                                                   | 是                  |
| `cursor is locked to computer, check scroll lock key` | INFO    | 被鎖定擋下；`defaultLockToComputerState` 是 `true` 時不寫這一行     | 是                  |
| `locked by mouse buttonID: N`                         | DEBUG   | 被按住的滑鼠按鍵擋下                                                | 否                  |
| `no neighbor on right of "A"`                         | VERBOSE | 往右找不到已連線的電腦；右邊的 client 沒有連線時，A 會是那台 client | 否                  |

游標從 Mac 切換到 client 時會留下 `switch from`，所以預設的 log 可以確認切換是否發生過。游標推到邊緣而 log 沒有多出新的一行時，從這個當下的 log 分不出是哪一個條件沒有成立。

下列成因在發生的當下就寫出訊息，位置在推到邊緣之前，查的時候要往前找：

- **event tap 建立失敗**：`failed to create quartz event tap`
- **event tap 被停用**：`quartz event tap was disabled by user input`。結尾是 `by timeout, re-enabling` 的另一種訊息代表 Deskflow 已經重新啟用 event tap，不是切換停住的成因
- **執行中失去輔助使用權限**：`process is not trusted anymore`
- **client 名稱不在佈局裡**：`unrecognised client name`
- **游標被鎖定**：`locking cursor to computer` 或 `cursor locked to current computer`

被按住的滑鼠按鍵在 Info 等級沒有任何訊息。

這次的 log 從 10:37 到 13:15 有多次 `accepted client connection`，沒有 `switch from`，也沒有上面列的任何一種訊息；13:02 `deskflow-core` 重新啟動過一次，前後都沒有切換。log 裡沒有鎖定的訊息，而啟動時就鎖定的設定是關閉的，所以游標沒有被鎖定。log 裡另外有 5 次 `tls error occurred (system call failure)`，每次之後 client 都重新連上；它們跟切換的關係沒有查。

把 log 等級改成 Debug 可以看到按鍵擋下切換的訊息。log 等級控制 Deskflow 寫出哪些訊息，在「Preferences」視窗修改；預設的 Info 只寫連線、切換與錯誤這類事件，適合平常訊息量要少的用法（這個用途是從各等級的訊息推論的）。按下確定之後，主程式會重新啟動 `deskflow-core`，視窗裡既有的 log 還在。這次沒有改等級，而是直接讀 macOS 的按鍵狀態。

Debug 訊息裡的 `buttonID` 只分得出左鍵的一種情形：`1` 代表 Deskflow 自己保存的快照記著左鍵按住；`0` 代表沒有填入編號，任何一顆按鍵都有可能，左鍵也包括在內。這套編號跟〈讀出合併狀態、硬體狀態與 event tap 的腳本〉那一節的不同，腳本的輸出裡 `0` 是左鍵、`1` 是右鍵。

## macOS 的滑鼠按鍵狀態：工作階段的合併狀態與硬體狀態

macOS 替輸入事件保存狀態表，記下每一顆滑鼠按鍵目前是按住還是放開。Apple 在標頭檔 `CGEventSource.h` 說明了下面這兩種狀態表：

- **工作階段的合併狀態**（`kCGEventSourceStateCombinedSessionState`）：目前登入的工作階段裡，全部事件來源合起來的狀態。來源包括實體滑鼠，也包括程式送出的模擬事件。
- **硬體狀態**（`kCGEventSourceStateHIDSystemState`）：全部實體輸入裝置合起來的狀態。

這兩種狀態可能不一致：合併狀態記著某顆按鍵是按住，硬體狀態裡同一顆按鍵已經放開。下文把這種情形稱為**按鍵狀態殘留**。殘留時使用者的手沒有碰到按鍵，依合併狀態判斷的程式仍然當作按鍵被按住。

Deskflow 在 macOS 上依自己的左鍵快照與系統函式 `GetCurrentButtonState()` 判斷是否有按鍵被按住：

```cpp
// src/lib/platform/OSXComputer.mm（1.27.0）
bool OSXComputer::isAnyMouseButtonDown(uint32_t &buttonID) const
{
  if (m_buttonState.test(0)) {
    buttonID = kButtonLeft;
    return true;
  }

  return (GetCurrentButtonState() != 0);
}
```

- **`m_buttonState`** 是 `deskflow-core` 自己保存的按鍵快照，這裡只檢查左鍵。server 在啟動時與游標離開 Mac 時更新它。
- **`GetCurrentButtonState()`** 是 macOS 的函式，回傳一組位元，第 0 個位元是左鍵、第 1 個是右鍵，依此類推。任何一個位元是 1，回傳值就不是 0。

標頭檔 `CarbonEventsCore.h` 寫 `GetCurrentButtonState()` 回傳硬體的按鍵狀態，而這次量到的值跟合併狀態相同，跟硬體狀態不同（讀數在〈再按一次側鍵之前與之後的按鍵狀態讀數〉那一節）。所以判斷 Deskflow 讀到什麼時，依據是這個函式實際的回傳值；只看標頭檔的描述，會以為回傳值不受殘留影響。

## 讀出合併狀態、硬體狀態與 event tap 的腳本

下面的腳本存成 `input_state.py` 後執行。腳本不送出事件，也不需要額外安裝套件；`/usr/bin/python3` 由 Xcode 或 Command Line Tools 提供。

```python
# input_state.py：讀取滑鼠按鍵狀態與 event tap，不送出任何事件
import ctypes as C
import sys

FW = "/System/Library/Frameworks/"
cg = C.CDLL(FW + "CoreGraphics.framework/CoreGraphics")
carbon = C.CDLL(FW + "Carbon.framework/Carbon")

cg.CGEventSourceButtonState.restype = C.c_bool
cg.CGEventSourceButtonState.argtypes = [C.c_int32, C.c_uint32]
carbon.GetCurrentButtonState.restype = C.c_uint32

for state, name in ((0, "combined session"), (1, "HID system")):
    down = [b for b in range(32) if cg.CGEventSourceButtonState(state, b)]
    print(f"{name}: buttons down = {down}")
print("GetCurrentButtonState =", bin(carbon.GetCurrentButtonState()))


class Tap(C.Structure):  # CGEventTapInformation
    _fields_ = [
        ("id", C.c_uint32), ("point", C.c_uint32), ("options", C.c_uint32),
        ("mask", C.c_uint64), ("pid", C.c_int32), ("target", C.c_int32),
        ("enabled", C.c_bool), ("min_us", C.c_float),
        ("avg_us", C.c_float), ("max_us", C.c_float),
    ]


if len(sys.argv) > 1:
    pid, taps, n = int(sys.argv[1]), (Tap * 128)(), C.c_uint32()
    cg.CGGetEventTapList(128, taps, C.byref(n))
    for t in taps[: n.value]:
        if t.pid == pid:
            print(f"event tap: enabled={t.enabled} avg={t.avg_us:.1f}us")
```

引數是要查 event tap 的程序編號，這裡由 `pgrep` 找出 `deskflow-core` 的編號：

```bash
/usr/bin/python3 input_state.py "$(pgrep -x deskflow-core)"
```

執行時手不要碰滑鼠按鍵，否則兩種狀態都會列出正在按的那一顆，分不出殘留。輸出的讀法如下：

- **`combined session`** 是合併狀態，**`HID system`** 是硬體狀態，`buttons down` 列出被記成按住的按鍵編號：`0` 是左鍵、`1` 是右鍵、`2` 是中鍵，`3` 以上是側鍵這類其他按鍵。`[]` 代表沒有按鍵被記成按住。
- **`GetCurrentButtonState`** 是 Deskflow 判斷時讀的值，以二進位印出：最右邊的位元是編號 `0` 的按鍵，往左依序遞增，所以 `0b1000` 是編號 `3`，`0b0` 代表沒有按鍵。這個值跟合併狀態不一致時，Deskflow 是否切換以這個值為準。
- **`event tap`** 的 `enabled=True` 代表啟用中，`enabled=False` 代表被停用。這一行沒有出現時，代表這個程序沒有建立 event tap。
- **`ValueError`** 代表 `pgrep` 沒有找到程序，也就是 `deskflow-core` 沒有在執行。

合併狀態與硬體狀態的組合可以分出按鍵是殘留還是真的被按住：

| 合併狀態   | 硬體狀態   | 情形                                                              |
| ---------- | ---------- | ----------------------------------------------------------------- |
| `[]`       | `[]`       | macOS 沒有記著被按住的按鍵；Deskflow 自己的左鍵快照不在這份輸出裡 |
| 有按鍵編號 | `[]`       | 按鍵狀態殘留：沒有實體按鍵被按住，Deskflow 仍然不切換             |
| 有按鍵編號 | 有相同編號 | 有一支滑鼠正在回報按住，可能是手或物品壓著按鍵，也可能是按鍵故障  |

兩邊都有編號而編號不同時，逐顆對照：只出現在合併狀態的那一顆屬於殘留。合併狀態是 `[]` 而硬體狀態有編號的組合，這次沒有遇到。合併狀態也包含程式送出的事件，所以遠端桌面或改寫滑鼠按鍵的程式正在模擬按住時，讀數也可能跟殘留相同；這種情形是從標頭檔的說明推論的，關閉那個程式之後再讀一次可以分辨。

## 再按一次側鍵之前與之後的按鍵狀態讀數

游標切不過去時，每隔約 4 秒讀一次，6 次的結果都是合併狀態 `[3]`、硬體狀態 `[]`：合併狀態記著按鍵 `3` 按住，而沒有實體按鍵被按住，屬於按鍵狀態殘留。使用者按下有線滑鼠的側鍵再放開，游標就能切換到 Windows 電腦；恢復之後再讀一次，跟按側鍵之前的讀數並列如下：

| 讀取的項目                | 按側鍵之前 | 按側鍵之後 |
| ------------------------- | ---------- | ---------- |
| 合併狀態                  | `[3]`      | `[]`       |
| 硬體狀態                  | `[]`       | `[]`       |
| `GetCurrentButtonState()` | `0b1000`   | `0b0`      |

殘留的按鍵 `3` 跟切換的關係，可以從原始碼的條件與前後的讀數推出。依原始碼，`disableLockToComputer` 是 `false` 而 `GetCurrentButtonState()` 不是 0 時，server 不切換；這次的設定是 `false`，按側鍵之前的值是 `0b1000`。按側鍵之後值變成 0，切換也恢復了，期間 `deskflow-core` 是同一個程序，沒有重新啟動。所以擋下切換的是殘留的按鍵 `3`。

這次清除殘留的操作，是按下有線滑鼠的側鍵再放開。當時沒有記錄這顆側鍵的編號；按鍵 `3` 隨後變成放開，由此推論按的就是它。按下再放開會產生一次新的放開事件，合併狀態隨之更新成放開；這個機制是從前後的讀數推論的，沒有記錄事件本身。

這種殘留保存在 Deskflow 以外。檢查腳本是另一個程序，呼叫 `GetCurrentButtonState()` 得到的也是 `0b1000`，所以這個值不是 `deskflow-core` 自己保存的；標頭檔也寫明這個函式要向 macOS 的視窗伺服器（window server）取得按鍵狀態。由此推論，重新啟動的 `deskflow-core` 會讀到同一個值，重新啟動 Deskflow 清除不了殘留。這次沒有在重新啟動的前後各讀一次。

按鍵 `3` 怎麼變成殘留沒有查出來。殘留從什麼時候開始不知道，也沒有當時的讀數；留下來的 log 從 10:37 開始，裡面沒有跟按鍵有關的訊息。

## 略過按鍵檢查的設定與代價

`disableLockToComputer` 控制 server 是否略過鎖定與按鍵的檢查，預設是 `false`，也就是要檢查。它在主視窗的「Configure Server」開啟的視窗裡，位於「Advanced」分頁，名稱是「Disable lock to computer (scroll lock key)」。這個名稱與官方的設定文件都只提到 Scroll Lock；在 1.27.0 的原始碼裡，它是 `true` 時，使用者的鎖定與滑鼠按鍵兩種檢查都不執行。

預設值適合會按住按鍵拖曳到螢幕邊緣的用法：按住期間游標不會跑到另一台電腦。改成 `true` 之後，按鍵狀態殘留（macOS 的合併狀態記著按鍵按住，硬體狀態裡它已經放開）不再擋下切換，代價是拖曳視窗或選取文字碰到邊緣時游標會切走，也不能再用熱鍵把游標鎖定在目前的電腦。這次沒有改這個設定，改成 `true` 之後的行為是從原始碼讀出來的，沒有實際執行過。

殘留只發生一次時，把編號相同的按鍵再按一次可以清除（這次就是這樣恢復的），維持預設值保留了拖曳的保護。不確定哪一顆是那個編號時，按住一顆側鍵執行腳本，硬體狀態列出的就是它的編號。殘留反覆發生時，略過檢查可以省去每次清除的操作，拖曳會中斷的代價才換得到對等的好處。

手邊的滑鼠都沒有那顆按鍵時，除了略過檢查，也可以登出再登入：登出會重新啟動視窗伺服器（程序名是 `WindowServer`），殘留應該隨之清除，代價是這個使用者的 App 都要重開。這是從狀態保存的位置推論的，這次沒有實際執行。登出會結束哪些程序、跟重新開機差在哪裡，寫在[選單列的控制中心沒有回應：ControlCenter 程序的判讀與重啟](/macos/macos_control_center_unresponsive/)的〈重啟單一程序、登出與重新開機的取捨〉那一節。

## 判斷切換停在哪一個條件

游標推到邊緣之後，log 是否多了一行 `switch from`，可以分出 server 是否執行了切換；server 沒有切換時，再用〈讀出合併狀態、硬體狀態與 event tap 的腳本〉那一節的腳本輸出區分成因。以下以預設的 Info 等級與 `disableLockToComputer` 是 `false` 為準：

- **log 有從 Mac 到 client 的 `switch from`**：server 已經切換，〈從游標碰到螢幕邊緣到切換完成的條件〉那一節列的條件都通過了，成因在 client 或兩台之間的連線。
- **log 有 `cursor is locked to computer`**：游標被自訂的熱鍵鎖定。訊息後半的 `check scroll lock key` 在 Mac 上不適用。
- **log 沒有新的一行，而腳本沒有印出 `event tap` 那一行，或那一行寫著 `enabled=False`**：server 收不到移動事件，成因在權限或 event tap。
- **log 沒有新的一行，event tap 啟用中，`GetCurrentButtonState` 不是 `0b0`**：滑鼠按鍵會擋下切換。硬體狀態是 `[]` 時，沒有實體按鍵被按住，屬於按鍵狀態殘留；硬體狀態有相同編號時，有一支滑鼠正在回報按住。清除之後仍然不切換，代表另外還有條件沒有成立，屬於下一項。
- **log 沒有新的一行，event tap 啟用中，`GetCurrentButtonState` 是 `0b0`**：macOS 沒有回報按住的按鍵，剩下的成因是：
  - 游標沒有到達桌面的邊緣，例如停在兩台螢幕相鄰的那一側
  - 推的方向在螢幕佈局裡沒有電腦，或那台電腦沒有連線
  - 切換延遲、連碰兩下、停用角落或啟動時就鎖定的設定
  - Deskflow 自己的左鍵快照停在按住：重新啟動 `deskflow-core` 會用 macOS 當下的按鍵狀態重寫快照，重新啟動之後就能切換時，符合這一種。把 log 等級改成 Debug 也會重新啟動 `deskflow-core`，所以事後才改等級看不到 `buttonID: 1`。這一種是從原始碼讀出的可能，這次沒有遇到

權限、連線、螢幕佈局與 event tap 都正常，只表示 server 收得到事件、也找得到 client。server 判斷要不要切換時還會讀作業系統保存的狀態，這種狀態不在 Deskflow 的設定檔裡；從保存的位置推論，重新啟動 Deskflow 也不會重設它。排查的人只檢查 Deskflow 自己的設定與權限時，查不到這一類狀態。
