---
title: "用指令把 Mac 的 Sidecar 連到指定的 iPad：列出 SidecarCore 的方法、先斷線再重連的腳本，以及斷線後程式當掉與列不出裝置的排查"
date: 2026-12-24
slug: "sidecar-connect-specific-ipad-from-command-line"
description: "有好幾台 iPad 而每次都要從選單找同一台來當 Mac 的第二螢幕、Sidecar 畫面停住要斷線再重連，或連線時出現 SidecarErrorDomain -455 時讀：怎麼從私有 framework 查出可以呼叫的方法、Swift 腳本怎麼連線與斷線、呼叫 Objective-C 方法時回呼少寫 @escaping 的當掉訊息，以及裝置清單是空的時怎麼分辨成因"
tags: ["macos", "sidecar", "swift", "ipad", "automation"]
---

2026-12-24 在一台 Apple M4 的 Mac 上，macOS 15.3.1，Xcode 附的 Swift 6.0.3，iPad 用 Sidecar（中文介面叫「並行」）當 Mac 的延伸螢幕。當時在做的操作是：寫一支腳本，讓 Mac 用一個指令連到指定的那一台 iPad；同一天在另一台 macOS 26.5（25F71）的 Mac 上安裝同一支腳本，連到同一台 iPad。

這篇整理從指令連線 Sidecar 的做法：手動連線的步驟與可以改由腳本執行的方式、怎麼列出 macOS 私有 framework `SidecarCore` 提供的方法與讀它們的參數、一支依名稱選 iPad 並先斷線再重連的 Swift 腳本、斷線之後程式當掉而沒有重連的成因、裝置清單是空的時兩種成因的分辨方式、iPad 還連著另一台 Mac 時的 `-455` 錯誤、搬到另一台 Mac 時要重新設定的項目，以及什麼情形適合用私有 framework 連線。Sidecar 連線不穩的成因不在這篇的範圍。把這支腳本變成 Dock 上點一下就執行的圖示時，做法的比較在[把腳本變成 Dock 上點一下就執行的圖示：捷徑與自製 App 的製作方式、維護成本，以及同名覆蓋、圖示不更新與輸出文字的權限詢問](/macos/macos_script_as_dock_icon/)，自製 App 的步驟在[用指令把腳本包成 Mac App 並加進 Dock：App 資料夾、Swift 主程式、圖示、簽署與 Dock 設定的實作](/macos/hands-on/wrap-script-as-dock-app/)。

## 手動連線的步驟，以及改由指令執行的方式：模擬點選、呼叫私有 framework 與現成的工具

Sidecar 可以從控制中心或選單列的「螢幕鏡像輸出」手動連線，使用者在清單裡選要連的 iPad（《Mac 使用手冊》的〈Use your iPad as a second display for your Mac〉）。同一個 Apple 帳號底下有好幾台 iPad 時，清單會列出附近的每一台，使用者每次都要認出要用的那一台。畫面停住時，使用者要先在同一個清單取消連線，再選一次。

macOS 沒有附 Sidecar 的指令。要用指令代替手動連線時，可以用下面的方式：

- **模擬點選介面**：腳本用輔助使用（Accessibility）權限打開控制中心，找到 iPad 的項目再點它。介面的層級或文字在系統更新、切換語言之後改變時，腳本找不到原本的項目。
- **呼叫私有 framework**：macOS 處理 Sidecar 的程式庫之一在 `/System/Library/PrivateFrameworks/SidecarCore.framework`。腳本直接呼叫它的方法，不經過介面，也不需要輔助使用權限。私有 framework 是 Apple 沒有公開文件、也不承諾相容的程式庫，方法可能在任何一次系統更新改名或消失。
- **使用現成的工具**：開放原始碼的 [SidecarLauncher](https://github.com/Ocasio-J/SidecarLauncher) 可以用指令列出、連線與中斷裝置。它同樣呼叫私有 framework，系統更新後也可能失效，差別在它由 SidecarLauncher 的作者維護，使用者要信任並等待對方更新。只需要連到指定的裝置時，先試現成的工具比較省。

這篇接下來寫的是自己呼叫私有 framework 的做法，適合想知道連線怎麼進行、要自己控制等待與錯誤訊息，或不想執行別人編譯的程式的情形。跟模擬點選相比，系統更新可能讓兩種方式都失效，差別在失效時使用者看到的結果：腳本可以在斷線之前檢查方法是否存在，不存在就印出訊息並結束；介面改變之後，模擬點選的腳本可能點到別的項目。

## 列出 SidecarDisplayManager 的方法與參數

私有 framework 沒有標頭檔，方法要從執行期的類別資訊讀。Objective-C 的類別在執行期保留自己定義的方法名稱與參數型別，`class_copyMethodList` 把它們列出來。Objective-C 的方法分成對物件呼叫的實例方法（instance method）與對類別本身呼叫的類別方法（class method），兩種要分開列。下面的程式只讀取類別資訊，不會改變連線：

```swift
// methods.swift
import Foundation

dlopen("/System/Library/PrivateFrameworks/SidecarCore.framework/SidecarCore", RTLD_NOW)
guard let cls = NSClassFromString("SidecarDisplayManager") else { fatalError("找不到類別") }

// cls 列出實例方法（-），object_getClass(cls) 列出類別方法（+）
let targets: [(String, AnyClass)] = [("+", object_getClass(cls)!), ("-", cls)]
for (mark, target): (String, AnyClass) in targets {
    var count: UInt32 = 0
    guard let methods = class_copyMethodList(target, &count) else { continue }
    for i in 0..<Int(count) {
        print(mark, NSStringFromSelector(method_getName(methods[i])),
              String(cString: method_getTypeEncoding(methods[i])!))
    }
}
```

`dlopen` 把 framework 載入目前的程式，路徑在每一台 Mac 上相同。`SidecarDisplayManager` 是這次用到的類別名稱，查別的類別時換掉它；一個 framework 有哪些類別，可以用 `xcrun dyld_info -exports <framework 的執行檔路徑> | grep OBJC_CLASS` 列出，路徑就是傳給 `dlopen` 的那一個。執行 `swift methods.swift` 需要 Xcode 或 Xcode Command Line Tools，輸出（節錄）：

```text
+ sharedManager @16@0:8
- devices @16@0:8
- connectToDevice:completion: v32@0:8@16@?24
- connectedDevices @16@0:8
- connectToDevice:withConfig:completion: v40@0:8@16@24@?32
- disconnectFromDevice:completion: v32@0:8@16@?24
```

`sharedManager` 是類別方法，腳本用它取得 `SidecarDisplayManager` 的物件，再對這個物件呼叫其他的實例方法。每一行在 `+` 或 `-` 之後是方法名稱，最後一欄是型別編碼（type encoding）。編碼的第一個字元是回傳型別，`v` 代表沒有回傳值，`@` 代表物件，它後面的數字是參數區的總長度；接著依序是參數，每一個字元後面的數字是它在參數區的位置。`@0:8` 是每個 Objective-C 方法都有的物件本身與方法名稱，`@16` 是傳入的裝置物件，`@?24` 是一個 block，也就是完成時由系統呼叫的回呼（callback）。`connectToDevice:completion:` 因此要傳入一個裝置與一個回呼，結果經由回呼送回來。

型別編碼沒有寫出回呼自己收到什麼。這次依 Objective-C 的慣例，推測回呼收到一個 `NSError`，成功時是 `nil`；實跑連線成功時收到的是 `nil`，失敗時收到帶有錯誤網域與代碼的 `NSError`（〈連線回報 SidecarErrorDomain -455：iPad 還連著另一台 Mac〉），跟推測一致。

## 依名稱選 iPad 並先斷線再重連的腳本

腳本每次都先中斷目前連著的 iPad，再連到指定的那一台，不因為系統回報「已連線」就跳過。這支腳本的用途包含畫面停住的情形，而畫面停住時 iPad 仍可能列在 `SidecarDisplayManager` 的已連線清單（`connectedDevices`）裡；依連線狀態跳過的話，使用者最需要重連的時候，腳本什麼都不做。

```swift
// sidecar.swift
import Foundation

dlopen("/System/Library/PrivateFrameworks/SidecarCore.framework/SidecarCore", RTLD_NOW)
let cls = NSClassFromString("SidecarDisplayManager") as! NSObject.Type
let manager = cls.perform(NSSelectorFromString("sharedManager"))!.takeUnretainedValue() as! NSObject

func devices(_ key: String) -> [NSObject] { manager.value(forKey: key) as? [NSObject] ?? [] }
func name(_ device: NSObject) -> String { device.value(forKey: "name") as? String ?? "" }

/// 等到條件成立，或超過秒數；等待時讓 run loop 處理系統服務送回來的訊息
func wait(_ seconds: Double, until done: () -> Bool) -> Bool {
    let deadline = Date().addingTimeInterval(seconds)
    while !done() {
        if Date() >= deadline { return false }
        RunLoop.main.run(until: Date().addingTimeInterval(0.1))
    }
    return true
}

final class Reply: @unchecked Sendable {
    private let lock = NSLock()
    private var finished = false, stored: NSError?
    func finish(_ error: NSError?) { lock.withLock { finished = true; stored = error } }
    var isFinished: Bool { lock.withLock { finished } }
    var error: NSError? { lock.withLock { stored } }
}

func call(_ method: String, _ device: NSObject, timeout: Double) {
    typealias Completion = @convention(block) (NSError?) -> Void
    typealias Function = @convention(c) (NSObject, Selector, NSObject, @escaping Completion) -> Void
    let selector = NSSelectorFromString(method)
    let function = unsafeBitCast(manager.method(for: selector), to: Function.self)
    let reply = Reply()
    function(manager, selector, device) { reply.finish($0) }
    guard wait(timeout, until: { reply.isFinished }) else { fatalError("\(method) 逾時") }
    if let error = reply.error { fatalError("\(method) 失敗：\(error)") }
}

_ = wait(5, until: { !devices("devices").isEmpty })
guard CommandLine.arguments.count > 1 else {
    devices("devices").forEach { print(name($0)) }
    exit(0)
}
let target = CommandLine.arguments[1]
guard let ipad = devices("devices").first(where: { name($0) == target }) else { fatalError("找不到 \(target)") }

// 斷線之前先確認兩個方法都在，避免斷線之後才發現不能連線
for method in ["disconnectFromDevice:completion:", "connectToDevice:completion:"] {
    guard manager.responds(to: NSSelectorFromString(method)) else { fatalError("這個 macOS 版本沒有 \(method)") }
}

for device in devices("connectedDevices") { call("disconnectFromDevice:completion:", device, timeout: 10) }
guard wait(10, until: { devices("connectedDevices").isEmpty }) else { fatalError("斷線之後仍回報連著") }
call("connectToDevice:completion:", ipad, timeout: 20)
print("已連線")
```

第一條指令不給引數，列出找得到的 iPad；第二條給名稱，中斷目前的連線之後連到這一台：

```bash
swift sidecar.swift
swift sidecar.swift "<iPad 名稱>"
```

`<iPad 名稱>` 填第一條指令印出的那一行，名稱含空白時要加引號。腳本比對完整的名稱，所以附近有好幾台 iPad 時，只會連到名稱相同的那一台。這次實測時附近有兩台，第一條指令把兩台都列出來。執行第二條之前先把 iPad 解鎖：SidecarLauncher 的說明寫著，iPad 鎖定或睡眠時仍可能出現在裝置清單裡，但連線會失敗；這支腳本先斷線再連線，連線失敗時會停在沒有連線的狀態，解鎖之後再執行一次就好。

這份程式是從實際使用的版本縮短的，實際使用的版本另外有這些行為：把預設的 iPad 記在設定檔、名稱只寫一部分時對到多台就列出候選並結束、連線失敗時最多試三次。這次用實際使用的版本測過從斷線狀態連線，也測過連線中斷線再重連，斷線再重連約 2.5 秒。上面縮短的版本只測了列出裝置與找不到名稱兩種情形；連線與斷線呼叫的方法、函式型別與等待的順序跟實際使用的版本相同，這兩步沒有用縮短的版本再跑一次。

腳本在連線之前與斷線之後各等待一次。`devices` 剛讀取時是空的，系統服務把裝置送過來之後才有內容，所以腳本最多等 5 秒。斷線的回呼送回來之後，腳本也要等 `connectedDevices` 變成空的才連線，讓連線從確定已經斷開的狀態開始。每一次等待都有秒數上限：斷線或連線的呼叫逾時時，腳本印出那個方法的名稱並結束；斷線之後 `connectedDevices` 仍有內容時，印出「斷線之後仍回報連著」並結束；5 秒內沒有收到裝置時，不給引數的執行不印任何文字，給名稱的執行印出「找不到」與那個名稱。

斷線再重連之後，如果多個桌面跑到別的螢幕上、或桌面切換不了，重設的方法在[如果mac多桌面錯置如何重置](/macos/macos_muti_spaces/)。

要從「捷徑」或自製 App 呼叫時，把它編譯成執行檔，再用一支不需要引數的腳本固定 iPad 的名稱：

```bash
mkdir -p ~/.local/bin
swiftc -O -o ~/.local/bin/sidecar-connect sidecar.swift
cat > ~/.local/bin/my-script <<'EOF'
#!/bin/zsh
exec "$HOME/.local/bin/sidecar-connect" "<iPad 名稱>"
EOF
chmod +x ~/.local/bin/my-script
```

`sidecar-connect` 與 `my-script` 是這裡取的名稱，`<iPad 名稱>` 換成要連的那一台。先編譯的理由是錯誤訊息：用 `swift` 直接執行原始碼時，`fatalError` 的訊息後面會接一長串呼叫堆疊，編譯過的執行檔只印出訊息那一行。這兩支腳本實跑了 iPad 名稱不存在的情形，印出「找不到」與名稱，結束碼不是 0。

## 斷線之後程式當掉：回呼的型別少寫 @escaping

實際使用的版本第一次實跑時，印出斷線的訊息之後就當掉，沒有執行到連線，iPad 停在斷線的狀態。輸出的呼叫堆疊之間有這一行：

```text
closure argument passed as @noescape to Objective-C has escaped: file …, line 92, column 52
```

行號 92 屬於實際使用的版本，對應到上面程式裡 `function(manager, selector, device) { reply.finish($0) }` 這個呼叫。呼叫本身沒有寫錯，成因在 `Function` 這個型別的宣告。`unsafeBitCast` 把方法的位址轉成一個 Swift 可以呼叫的函式型別，而型別是寫程式的人自己宣告的，編譯器沒有標頭檔可以核對。當時宣告的回呼參數沒有寫 `@escaping`：

```swift
typealias Function = @convention(c) (NSObject, Selector, NSObject, Completion) -> Void            // 當掉
typealias Function = @convention(c) (NSObject, Selector, NSObject, @escaping Completion) -> Void  // 正確
```

回呼在 Swift 裡寫成一個閉包（closure）。Swift 函式的閉包參數預設是不逃逸的（non-escaping），意思是函式返回之後，閉包不會再被使用；預設成不逃逸時，編譯器可以省去閉包的部分記憶體管理。這個預設適合在函式裡面就用完閉包的情形，例如 `map` 或排序的比較條件。`disconnectFromDevice:completion:` 先返回，等斷線完成才呼叫回呼，所以系統會把回呼留到函式返回之後，也就是逃逸。Swift 在呼叫返回時檢查這個閉包是否還被別人持有，發現被留下來就中止程式。

少寫 `@escaping` 造成的中止不限於 Sidecar 的方法。這次另外寫了一個把閉包存進屬性的類別，再用少了 `@escaping` 的型別呼叫它，程式印出相同的訊息，結束碼是 133。133 是 128 加 5，代表程式被編號 5 的訊號 `SIGTRAP` 中止。編譯時沒有警告，所以宣告這種函式型別時，寫程式的人要自己依「回呼是否在函式返回之後才執行」決定寫不寫 `@escaping`。

當掉的位置也影響了測試的順序。一個操作由「斷線」與「連線」兩步組成時，程式停在兩步之間，留下的是使用者沒有要求的狀態。修正之後先測從斷線狀態連線，成功之後才測斷線再重連：從斷線狀態連線成功，代表就算程式又停在斷線之後，再執行一次就能把 iPad 連回來。

## 裝置清單是空的：附近沒有 iPad 與程式連不到系統服務

`devices` 剛讀取時本來就是空的，系統服務把裝置送過來之後才有內容，所以先確認程式等過幾秒，而且等待時有執行 run loop（〈依名稱選 iPad 並先斷線再重連的腳本〉的 `wait`）。等過之後仍是空的清單時，下面兩種成因讓程式得到相同的結果，也都沒有錯誤訊息。

- **系統找不到 iPad**：iPad 不在附近，或不符合 Sidecar 的條件。Apple 支援文件列的無線連線條件包括兩台裝置在 10 公尺以內、藍牙與 Wi-Fi 與「接力」都打開、登入同一個開啟雙重認證的 Apple 帳號，而且 iPad 沒有分享行動網路、Mac 沒有分享網路連線。也可以用 USB 線連接，這時 iPad 要先信任這台 Mac。改用 USB 時，如果這台 Mac 開著 Xcode、又還沒有這台 iPad 的系統符號，Xcode 會從 iPad 複製數 GB 的符號，即使沒有要除錯；空間不多時先結束 Xcode，複製的時機與確認方式在 [Xcode 開著時接上 iPad，磁碟在幾分鐘內寫滿的排查：用建立時間找出正在寫入的目錄、用系統日誌對出寫入的程序，以及最早報錯的程序與寫入量最大的程序的分辨](/work-log/xcode-device-support-written-on-ipad-connect/)。
- **程式連不到提供裝置清單的系統服務**：這次在 coding agent 的 [Sandbox](/llm/knowledge-cards/sandbox/) 裡執行腳本，framework 載入成功、方法都列得出來，裝置數是 0；同一個時間在 sandbox 外執行同一支程式，列出了連線中的 iPad。從這個對照推論，裝置清單由另一個系統程序提供，sandbox 擋下了跟它的通訊。

控制中心的「螢幕鏡像輸出」清單是分辨這兩種成因的對照。控制中心的清單裡有那台 iPad，而等過幾秒的腳本列不出來，代表程式連不到系統服務，成因在腳本的執行環境；清單裡也沒有那台 iPad，代表系統本身就找不到它。

## 連線回報 SidecarErrorDomain -455：iPad 還連著另一台 Mac

在第二台 Mac 上執行腳本時，iPad 列得出來，而連線的回呼送回一個錯誤，網域是 `SidecarErrorDomain`，代碼是 `-455`。系統對這個錯誤的說明是「若要開始『並行』，請先中斷連接其他鏡像輸出和 AirPlay 階段」。

這段說明沒有寫出「其他」包括別台 Mac 的連線。這次的成因是 iPad 還連著第一台 Mac，在第一台中斷連線之後，第二台就能連上。腳本自己排除不了這種情形：它中斷的是 `connectedDevices` 裡的裝置，而那份清單只列出跟這台 Mac 連著的 iPad，所以斷線那一步什麼都沒有做就往下連線。有兩台以上的 Mac 輪流使用同一台 iPad 時，換機之前要先在原本那台中斷連線。沒有另一台 Mac 連著時，照系統的說明檢查附近有沒有其他的 AirPlay 或螢幕鏡像輸出。

實際使用的版本在錯誤是 `-455` 時多印一行提示，寫出要到另一台 Mac 中斷連線，因為系統的說明看不出要去哪裡處理。

跟 Sidecar 容易混在一起的是「通用控制」：它讓 Mac 的鍵盤與滑鼠移到旁邊的 iPad 或另一台 Mac 上使用，iPad 顯示的仍是自己的畫面，不是 Mac 的延伸螢幕。兩者是不同的功能，這支腳本不會中斷通用控制。游標碰到螢幕邊緣就移到 iPad 上時，設定在「系統設定」→「顯示器」→「進階」：關掉「往螢幕邊緣移動來連接鄰近的Mac或iPad」（macOS 26.5 寫成「推過顯示器邊緣來連接附近的 Mac 或 iPad」）之後，游標碰到邊緣不會自動連接，仍可以從「顯示器」手動連接；關掉「允許指標和鍵盤在任何鄰近的Mac或iPad之間移動」（macOS 26.5 寫成「允許游標和鍵盤在附近的 Mac 或 iPad 之間移動」）則停用整個功能。沒有標版本的名稱取自 macOS 15.3.1。每一台 Mac 要各自設定。

## 搬到另一台 Mac 時要重新設定的項目

這次在第二台 Mac 上照下面的項目設定之後，腳本與呼叫它的捷徑都能使用。腳本本身可以直接複製，下面這些要在新的 Mac 上重新確認：

- **編譯工具**：`swift` 指令來自 Xcode 或 Xcode Command Line Tools，新的 Mac 沒有時用 `xcode-select --install` 安裝。
- **要連的 iPad**：名稱寫在 `my-script` 這類包裝用的腳本、或自己加的設定檔裡時，不在版本控制裡的檔案不會跟著程式碼過去，要在新的 Mac 上重設。
- **原本那台 Mac 的連線**：換機之前先中斷，否則連線會回報 `-455`。
- **macOS 的版本**：這篇列出的方法與輸出取自 15.3.1；同一支腳本在 26.5 上也能連線，代表用到的方法在這兩個版本都能呼叫。換到其他版本時，先執行〈列出 SidecarDisplayManager 的方法與參數〉的程式，確認 `sharedManager`、`devices`、`connectedDevices`、`connectToDevice:completion:` 與 `disconnectFromDevice:completion:` 還在，而且型別編碼相同；型別編碼改變而腳本照舊的宣告呼叫時，程式會讀錯參數。

## 判斷標準：什麼情形適合用私有 framework 連線

使用者用這個做法省下每次找裝置與選裝置的時間，代價是系統更新之後可能要重查方法。適不適合用私有 framework，取決於失效時的後果與有沒有人修：

- **使用的人能自己回到控制中心手動連線，而且系統更新之後有人會修腳本**：適合，失效的後果只是多點幾下。自己用、或替家人安裝並由自己維護，都屬於這一種。
- **交給沒有人維護的使用者**：不適合，失效之後沒有人能修。
- **iPad 是這台 Mac 唯一的螢幕**：不適合，腳本先斷線再連線，連線失敗時就沒有畫面可以操作。
- **要上架 App Store**：不能用，Apple 的審查規範只准許使用公開的 API。

腳本能處理的範圍是重新建立連線，畫面停住的成因不會因此消失。腳本也不會自己發現畫面停住，要由使用者看到之後執行。畫面停住時系統是否仍會回應斷線的呼叫，這次沒有遇到實例；沒有回應時，腳本會在 10 秒後印出 `disconnectFromDevice:completion: 逾時`。
