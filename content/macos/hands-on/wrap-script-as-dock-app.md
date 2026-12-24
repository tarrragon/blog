---
title: "用指令把腳本包成 Mac App 並加進 Dock：App 資料夾、Swift 主程式、圖示、簽署與 Dock 設定的實作"
date: 2026-12-24
slug: "wrap-script-as-dock-app"
description: "想把一支終端機腳本做成 Mac App、從頭到尾只用指令完成而不打開 Xcode 或「捷徑」時照著做：執行腳本並在失敗時顯示訊息的 Swift 程式、Info.plist、用程式畫圖示、簽署、把圖示寫進 Dock 的設定，以及更新與移除的方式"
tags: ["macos", "dock", "swift", "app-bundle", "hands-on"]
---

**事件說明**：2026-12-24，一台 Apple M4 的 Mac，macOS 15.3.1，Xcode 附的 Swift 6.0.3。當時在做的操作是：把一支重新連接 Sidecar 螢幕（用 iPad 當 Mac 的延伸螢幕）的腳本包成 App 並放到 Dock 上。

這篇是一次完整的實作：建立 App 的資料夾結構與 `Info.plist`、寫一個執行腳本並在失敗時顯示訊息的 Swift 主程式、用程式畫出圖示、編譯與簽署、把 App 寫進 Dock 的設定檔並重新啟動 Dock，最後是更新、移除，以及一個回報成功而沒有作用的系統函式。做出來的 App 只在自己的 Mac 上使用，給別人安裝時需要的開發者簽署與公證，見[Desktop client 簽章、公證與自動更新流程](/devops/ci/desktop-client-deploy/signing-notarization-update-flow/)。只需要執行腳本並在失敗時顯示錯誤時，用內建的 `osacompile` 一行指令產生 App 比較省；這篇適合要自己控制視窗內容、圖示與執行方式的情形。這兩種做法與「捷徑」的成本比較，寫在[把腳本變成 Dock 上點一下就執行的圖示：捷徑與自製 App 的製作方式、維護成本，以及同名覆蓋、圖示不更新與輸出文字的權限詢問](/macos/macos_script_as_dock_icon/)；這次包進 App 的腳本在[用指令把 Mac 的 Sidecar 連到指定的 iPad：列出 SidecarCore 的方法、先斷線再重連的腳本，以及斷線後程式當掉與列不出裝置的排查](/work-log/sidecar-connect-specific-ipad-from-command-line/)。

## 前置條件

- 一支在終端機跑得起來的腳本，有執行權限（`chmod +x`），成功時結束碼是 0、失敗時不是 0。App 只從結束碼判斷成功或失敗。
- 腳本的第一行指定直譯器，例如 `#!/bin/zsh`。少了這一行時，在終端機仍然能執行，從 App 執行會得到 `Exec format error`。
- 腳本不需要引數。App 啟動腳本時不傳引數；原本需要引數的，另外寫一支腳本把引數固定下來再呼叫它。
- Xcode 或 Xcode Command Line Tools，提供 `swiftc` 與 `swift`。`xcode-select -p` 印得出路徑就代表已經安裝，沒有的話用 `xcode-select --install` 安裝。

文中的名稱都是示範，換成自己的：腳本 `~/.local/bin/my-script`、App 名稱 `My Script`、執行檔 `my-script-app`、識別碼 `local.my-script`。執行檔的名稱要在 `Info.plist` 與兩處 `swiftc -o` 的路徑一起改。

開始之前建一個空的工作資料夾，後面的檔案都存在裡面，指令也都在裡面執行：

```bash
mkdir -p ~/my-script-src && cd ~/my-script-src
```

## 寫主程式：執行腳本，失敗時顯示訊息

App 啟動之後執行腳本，成功就結束，失敗才顯示視窗。從 Dock 啟動的程式沒有終端機可以印出文字，腳本失敗時如果不顯示視窗，使用者只會看到點了沒有反應。存成 `main.swift`：

```swift
import AppKit

// 要執行的腳本：改成自己的路徑
let command = FileManager.default.homeDirectoryForCurrentUser
    .appendingPathComponent(".local/bin/my-script")

// 執行腳本；成功回傳 nil，失敗回傳要顯示的訊息
func runScript() -> String? {
    let process = Process(), pipe = Pipe()
    process.executableURL = command
    process.standardOutput = pipe
    process.standardError = pipe
    do { try process.run() } catch { return error.localizedDescription }
    let output = String(decoding: pipe.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
    process.waitUntilExit()
    return process.terminationStatus == 0 ? nil : String(output.suffix(1500))
}

let app = NSApplication.shared
app.setActivationPolicy(.accessory)
DispatchQueue.global().async {
    let failure = runScript()
    DispatchQueue.main.async {
        if let failure {
            app.activate(ignoringOtherApps: true)
            let alert = NSAlert()
            alert.messageText = "腳本執行失敗"
            alert.informativeText = failure
            alert.runModal()
        }
        exit(failure == nil ? 0 : 1)
    }
}
app.run()
```

要改的只有 `.local/bin/my-script`，它是相對於家目錄的路徑。腳本不在家目錄底下時，把整個 `command` 改成 `URL(fileURLWithPath: "<腳本的完整路徑>")`。程式裡這幾處的寫法會影響執行的結果：

- **一般輸出與錯誤輸出接到同一個 `pipe`**，所以失敗視窗裡除了錯誤訊息，也有失敗之前的進度。`suffix(1500)` 只取最後 1500 個字，避免視窗比螢幕還高；錯誤訊息後面還會印出大量內容的腳本，訊息可能被截掉。
- **先讀完輸出，再等待腳本結束**。`pipe` 的容量有限，先等待的話，腳本輸出很多文字時會停在寫入，App 則停在等待，兩邊都不會往下走。讀取要等到所有寫入的程式都關閉輸出才結束，所以腳本會啟動背景程式時，要把那個程式的輸出轉到檔案或 `/dev/null`，否則 App 會一直等。
- **腳本在背景執行，視窗在主執行緒顯示**。AppKit 的視窗只能在主執行緒操作；腳本在主執行緒執行的話，這段時間 App 沒有辦法處理系統送來的事件。
- **`setActivationPolicy(.accessory)`** 讓 App 執行時不出現在 Dock 與選單列，跟下一節 `Info.plist` 的 `LSUIElement` 作用相同。

App 從 Dock 啟動時，環境變數跟終端機不同，`PATH` 裡通常沒有 Homebrew 之類自己加的目錄。腳本裡呼叫的指令在終端機找得到、從 App 執行時回報找不到時，在腳本開頭設定 `PATH`，或把指令寫成完整路徑。

## 寫 App 的資訊檔 Info.plist

macOS 從 `Info.plist` 讀出這個 App 的名稱與識別碼、要執行哪個檔案、用哪個圖示。存成 `Info.plist`：

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleIdentifier</key><string>local.my-script</string>
  <key>CFBundleName</key><string>My Script</string>
  <key>CFBundleExecutable</key><string>my-script-app</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>1.0</string>
  <key>LSUIElement</key><true/>
</dict>
</plist>
```

- `CFBundleIdentifier` 是 macOS 分辨不同 App 用的識別碼，在自己的 Mac 上不能跟別的 App 重複。
- `CFBundleExecutable` 要跟編譯出來的執行檔同名，不同名時 App 打不開。
- `CFBundleIconFile` 是圖示檔的主檔名，對應 `Resources` 裡的 `icon.icns`。不需要自己的圖示時，刪掉這一行，並略過〈用程式畫圖示〉與〈編譯、組成 App 與簽署〉裡的 `swift icon.swift`、`iconutil` 兩行，App 會顯示系統的通用圖示（依一般的行為推論，這次沒有實跑）。
- `LSUIElement` 控制 App 執行時要不要出現在 Dock 與選單列。沒有寫時等於 `false`，適合有視窗、使用者會切換過去的一般 App。這個 App 執行幾秒就結束，也沒有常駐的視窗，設成 `true` 之後，執行時不會另外出現在 Dock 與選單列；固定在 Dock 上的圖示不受影響。

## 用程式畫圖示

圖示可以用系統內建的 SF Symbols 圖案畫出來，不必準備圖檔。macOS 的圖示檔 `.icns` 由一組不同大小的 PNG 組成，檔名有固定的格式。存成 `icon.swift`：

```swift
import AppKit

// 用法：swift icon.swift <SF Symbol 名稱> <輸出的 .iconset 資料夾>
let symbolName = CommandLine.arguments[1], folder = CommandLine.arguments[2]
for (points, scale) in [16, 32, 128, 256, 512].flatMap({ [($0, 1), ($0, 2)] }) {
    let pixels = points * scale, side = CGFloat(pixels)
    let bitmap = NSBitmapImageRep(
        bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels, bitsPerSample: 8, samplesPerPixel: 4,
        hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
    let box = NSRect(x: 0, y: 0, width: side, height: side).insetBy(dx: side * 0.1, dy: side * 0.1)
    NSGradient(starting: .systemTeal, ending: .systemBlue)!
        .draw(in: NSBezierPath(roundedRect: box, xRadius: side * 0.18, yRadius: side * 0.18), angle: -90)
    let style = NSImage.SymbolConfiguration(pointSize: side * 0.4, weight: .medium)
        .applying(.init(paletteColors: [.white]))
    let symbol = NSImage(systemSymbolName: symbolName, accessibilityDescription: nil)!
        .withSymbolConfiguration(style)!
    symbol.draw(in: NSRect(x: (side - symbol.size.width) / 2, y: (side - symbol.size.height) / 2,
                           width: symbol.size.width, height: symbol.size.height))
    let name = "icon_\(points)x\(points)\(scale == 2 ? "@2x" : "").png"
    try bitmap.representation(using: .png, properties: [:])!
        .write(to: URL(fileURLWithPath: folder).appendingPathComponent(name))
}
```

程式畫出一個由藍綠到藍的圓角方塊，中間放白色的圖案。顏色改 `starting` 與 `ending`，圖案由執行時的第一個引數決定，名稱可以在 Apple 免費的 SF Symbols App 裡查；名稱打錯時程式會中止。

## 編譯、組成 App 與簽署

`.app` 是一個資料夾，macOS 依固定的位置找裡面的檔案：`Info.plist` 在 `Contents`，執行檔在 `Contents/MacOS`，圖示在 `Contents/Resources`。先決定 App 的位置，並確認那裡沒有同名的 App：

```bash
APP="$HOME/Applications/My Script.app"
ls -d "$APP"
```

`~/Applications` 是使用者自己的應用程式資料夾，寫入時不需要管理者權限。印出 `No such file or directory` 時才繼續；印出路徑代表那裡已經有同名的 App，後面的指令會改寫它，要先換一個名稱。接著建立資料夾結構並編譯：

```bash
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources" icon.iconset
cp Info.plist "$APP/Contents/Info.plist"
swiftc -O -o "$APP/Contents/MacOS/my-script-app" main.swift
swift icon.swift bolt.fill icon.iconset
iconutil -c icns -o "$APP/Contents/Resources/icon.icns" icon.iconset
codesign --force --sign - "$APP"
```

- `swiftc -O -o` 後面是輸出的執行檔，檔名要跟 `CFBundleExecutable` 相同。`-O` 打開最佳化。
- `bolt.fill` 是 SF Symbols 的圖案名稱，`icon.iconset` 是暫存 PNG 的資料夾，副檔名一定要是 `.iconset`，`iconutil` 才認得。在限制檔案存取的環境（例如 coding agent 的 sandbox）裡，`iconutil` 可能印出 `Failed to generate ICNS.`，換到一般的終端機執行即可。
- `codesign --sign -` 的 `-` 代表臨時簽署（ad-hoc），不使用開發者帳號的憑證，只讓系統能檢查內容簽署之後有沒有被改過。給別人安裝時，這種簽署不夠。指令會印出 `replacing existing signature`，因為 `swiftc` 編譯時已經替執行檔加了一份臨時簽署。

最後檢查 `Info.plist` 的格式與簽署：

```bash
plutil -lint "$APP/Contents/Info.plist"
codesign -v "$APP" && echo 簽署有效
```

```text
/Users/<使用者>/Applications/My Script.app/Contents/Info.plist: OK
簽署有效
```

`codesign -v` 在簽署有效時不印任何文字，所以加上 `echo`。簽署之後再改 App 裡的任何檔案，簽署就會失效，要重新執行 `codesign`。

加進 Dock 之前，先直接執行 App 裡的程式，確認它能執行腳本：

```bash
"$APP/Contents/MacOS/my-script-app"; echo "結束碼 $?"
```

結束碼是 0 代表腳本成功。跳出「腳本執行失敗」的視窗時，視窗裡的文字有兩種來源。腳本執行了而失敗時，是腳本印出的內容，成因在腳本。腳本沒有啟動時，是系統的錯誤說明，例如檔案不存在、沒有執行權限或 `Exec format error`，成因在 `main.swift` 裡的路徑、腳本的執行權限或腳本的第一行。

從終端機這樣執行時，App 沿用終端機的環境變數，所以 `PATH` 不同造成的失敗，要從 Dock 點擊時才測得到。

## 加進 Dock 並重新啟動 Dock

把 App 從 Finder 拖到 Dock 是 macOS 提供的方式，只做一次時這樣最快。要全部用指令完成時，把 App 加進 Dock 的設定，再重新啟動 Dock。

macOS 用設定網域（preferences domain）的名稱區分各個程式的設定，Dock 的是 `com.apple.dock`。裡面的 `persistent-apps` 是固定圖示的清單，每個圖示記下 App 的位置（`file://` 開頭的 URL）、名稱、識別碼與系統產生的書籤資料。Apple 沒有公開這個格式的文件，下面的程式依 macOS 15.3.1 上實際的內容寫成，只寫入位置與名稱，其餘由 Dock 自己補上。先備份目前的設定：

```bash
defaults export com.apple.dock ~/my-script-src/dock-backup.plist
plutil -lint ~/my-script-src/dock-backup.plist
```

第二條指令印出 `OK` 才繼續。在限制檔案存取的環境裡，`defaults export` 可能結束碼是 0 而沒有寫出檔案，備份不存在時，後面改壞設定就沒有東西可以還原。

再把下面的程式存成 `add-to-dock.swift`：

```swift
import Foundation

// 用法：swift add-to-dock.swift <App 的絕對路徑>
let app = URL(fileURLWithPath: CommandLine.arguments[1], isDirectory: true)
let domain = "com.apple.dock" as CFString, key = "persistent-apps" as CFString

guard FileManager.default.fileExists(atPath: app.appendingPathComponent("Contents/Info.plist").path) else {
    fatalError("這個路徑不是 App：\(app.path)")
}
guard var tiles = CFPreferencesCopyAppValue(key, domain) as? [[String: Any]] else {
    fatalError("讀不到 Dock 的設定，不寫入")
}
let exists = tiles.contains { tile in
    let data = tile["tile-data"] as? [String: Any], file = data?["file-data"] as? [String: Any]
    let url = (file?["_CFURLString"] as? String).flatMap(URL.init(string:))
    return url?.standardizedFileURL.path == app.standardizedFileURL.path
}
guard !exists else { print("Dock 上已經有了"); exit(0) }

tiles.append([
    "tile-type": "file-tile",
    "tile-data": [
        "file-label": app.deletingPathExtension().lastPathComponent,
        "file-data": ["_CFURLString": app.absoluteString, "_CFURLStringType": 15] as [String: Any],
    ] as [String: Any],
])
CFPreferencesSetAppValue(key, tiles as CFArray, domain)
print(CFPreferencesAppSynchronize(domain) ? "已寫入，共 \(tiles.count) 個圖示" : "寫不進 Dock 的設定")
```

```bash
APP="$HOME/Applications/My Script.app"
swift add-to-dock.swift "$APP"
killall Dock
```

程式先確認給的路徑是一個 App，路徑打錯或變數是空的時不會寫入。`_CFURLStringType` 的 `15` 取自 Dock 既有的圖示，在這份設定裡搭配 `file://` 開頭的 URL。

程式接著讀出整份清單、在最後加一項、再整份寫回去，所以讀不到清單時一定要停下來：繼續寫入的話，Dock 會只剩下新加的這一個圖示。加入之前先比對路徑，重複執行時不會出現兩個相同的圖示。

`killall Dock` 結束 Dock，系統會自動把它開回來，Dock 消失一兩秒後重新出現，並讀取新的設定。Dock 由 `launchd` 看管，結束之後會重新啟動，機制在[選單列的控制中心沒有回應：ControlCenter 程序的判讀與重啟](/macos/macos_control_center_unresponsive/)的〈launchd 用 KeepAlive 把 ControlCenter 開回來〉；Dock 有自己的 `launchd` 設定檔，裡面的 `KeepAlive` 設定跟控制中心相同。Dock 執行期間自己也會寫這份設定，所以寫入之後要立刻重新啟動，中間不要拖動 Dock 上的圖示。

Dock 重新出現之後，確認清單裡有新的圖示（`My Script` 換成自己的 App 名稱）：

```bash
defaults export com.apple.dock - | grep 'My Script'
```

印出 App 名稱代表清單裡有它，沒有輸出代表沒有加入。

實際寫進這台 Mac 的 Dock 的，是整理成這篇之前的版本，它寫入的欄位與值跟上面的 `add-to-dock.swift` 相同：Dock 原本有 22 個固定圖示，重新啟動之後是 23 個，原有的圖示與順序都沒有改變，從 Dock 點擊新圖示也執行了腳本。上面這一份沒有對真正的 Dock 執行，只用一個測試用的設定網域驗證過加入、重複執行、讀不到設定與路徑不是 App 這幾種情形。

重新啟動之後圖示不見、或 Dock 的內容不對時，用備份還原：

```bash
defaults import com.apple.dock ~/my-script-src/dock-backup.plist
killall Dock
```

還原的指令這次沒有用到，沒有實跑。備份是當時的整份 Dock 設定，備份之後對 Dock 做的其他改動，還原時會一起消失；只想移除這一個圖示時，把它拖出 Dock 就好。重做一次時，備份要換一個檔名，避免蓋掉原本的那一份。

## 更新與移除

修改腳本時，App 不用重做，因為 App 執行的是腳本的路徑。修改 `main.swift` 時，重新編譯並簽署，Dock 上的圖示指向同一個位置，不用重新加入：

```bash
cd ~/my-script-src
APP="$HOME/Applications/My Script.app"
swiftc -O -o "$APP/Contents/MacOS/my-script-app" main.swift
codesign --force --sign - "$APP"
```

臨時簽署沒有固定的身分，重新編譯之後，macOS 可能把它當成另一個 App；腳本會用到檔案或輔助使用這類需要許可的功能時，更新之後可能要重新允許一次（從簽署的機制推論，沒有實跑）。

換圖示時，重新執行〈編譯、組成 App 與簽署〉的 `swift icon.swift`、`iconutil` 與 `codesign` 三條指令，Dock 可能要重新啟動才會顯示新的圖示。

移除時，把圖示拖出 Dock，出現「移除」再放開，然後把 `~/Applications` 裡的 App 丟到垃圾桶。工作資料夾 `~/my-script-src` 裡是原始碼與 Dock 的備份，確定不再重做之後再刪。

`~/Applications` 裡的 App 會被同名的捷徑取代：之後做了一個同名的捷徑並加入 Dock 時，macOS 會在同一個位置產生捷徑用的 App，成因與分辨的方式在[把腳本變成 Dock 上點一下就執行的圖示：捷徑與自製 App 的製作方式、維護成本，以及同名覆蓋、圖示不更新與輸出文字的權限詢問](/macos/macos_script_as_dock_icon/)的〈加入 Dock 時同名的 App 被蓋掉〉。

## 走不通的做法：CoreDockAddFileToDock 回傳成功而 Dock 沒有改變

系統裡有一個沒有文件的函式 `CoreDockAddFileToDock`，從名稱看可以直接把檔案加進 Dock，不必改設定檔、也不必重新啟動 Dock。這次實際呼叫時，它回傳 0，照慣例代表成功，而 Dock 上沒有出現圖示，設定裡的清單也沒有增加。

這個函式接受兩個參數，第一個是檔案的 URL，第二個的意義沒有文件。這次分別填 0 與填 1 各呼叫過，兩次都回傳 0 而 Dock 沒有改變。回傳值不能當成圖示已經加入的依據，所以不論用哪一種方式加入，都要用〈加進 Dock 並重新啟動 Dock〉的 `defaults export` 指令讀一次固定圖示的清單來確認。
