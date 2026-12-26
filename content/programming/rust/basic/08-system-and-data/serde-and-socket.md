---
title: "serde 與一行一則訊息的連線：JSON 的讀寫、缺少的欄位與長度上限"
date: 2026-12-26
description: "說明怎麼用 serde 把 struct 與 enum 轉成 JSON 再讀回來、格式不符時的錯誤、Option 欄位缺少時為什麼不會報錯、怎麼分辨 null 與沒有這個欄位，以及兩支程式用 socket 交換訊息時怎麼分出每一則、怎麼限制長度與等待時間"
weight: 3
tags: ["rust", "serde", "json", "socket", "dart"]
---

兩支程式交換資料時，要決定每一則訊息的內容怎麼表示，以及怎麼從連線裡分出一則一則的訊息。本篇說明用 `serde` 把型別轉成 JSON 與讀回來、格式不符時的錯誤、小數讀寫之後最後一位可能改變的成因、`Option` 欄位缺少時的行為與檢查方法、怎麼分辨 `null` 與沒有這個欄位、用 `enum` 表示成功或失敗的回應，用一行一則訊息的方式在 socket（作業系統提供的連線端點）上傳送，對方不照規定時的限制與處理，以及選擇訊息格式的依據。案例取自一支磁碟監控程式與另一支顯示資料的程式之間的連線，對照的對象是 Dart 的 `jsonDecode`。含有 `fn main` 的範例可以整段貼進 `src/main.rs`，其餘是片段。

執行緒的用法在 [把資料交給執行緒：spawn、move、Send 與 'static](/programming/rust/basic/06-threads/send-and-static/)，伺服器怎麼關閉在 [多執行緒程式的正常關閉：Condvar、時間上限與叫醒等待中的執行緒](/programming/rust/advanced/graceful-shutdown-condvar/)。輸出取自 rustc 1.101.0，先加入套件：

```bash
cargo add serde@1 --features derive
cargo add serde_json@1
```

`serde` 定義型別與資料格式之間的介面，`derive` 功能讓編譯器依欄位產生程式，`serde_json` 處理 JSON 這一種格式。

## 用 derive 讀寫 JSON

`Serialize` 用於輸出，`Deserialize` 用於讀取。欄位名稱直接成為 JSON 的名稱：

```rust
use serde::{Deserialize, Serialize};

#[derive(Debug, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
enum Platform {
    Macos,
    Windows,
}

#[derive(Debug, Serialize, Deserialize)]
struct Status {
    available_bytes: Option<u64>,
    platform: Platform,
    #[serde(default)]
    notes: Vec<String>,
}

fn main() {
    let status = Status {
        available_bytes: None,
        platform: Platform::Macos,
        notes: vec![],
    };
    println!("{}", serde_json::to_string(&status).unwrap());

    for text in [
        r#"{"available_bytes": 120, "platform": "windows"}"#,
        r#"{"available_bytes": 120}"#,
        r#"{"available_bytes": "120", "platform": "macos"}"#,
        r#"{"available_bytes": 120, "platform": "linux"}"#,
    ] {
        match serde_json::from_str::<Status>(text) {
            Ok(status) => println!("{status:?}"),
            Err(error) => println!("{error}"),
        }
    }
}
```

```text
{"available_bytes":null,"platform":"macos","notes":[]}
Status { available_bytes: Some(120), platform: Windows, notes: [] }
missing field `platform` at line 1 column 24
invalid type: string "120", expected u64 at line 1 column 25
unknown variant `linux`, expected `macos` or `windows` at line 1 column 44
```

`r#"..."#` 是原始文字，裡面的雙引號不必加反斜線。`rename_all` 把 `Macos` 轉成 `macos`；`#[serde(default)]` 讓缺少的欄位使用預設值，這裡是空的清單。JSON 裡多出來的欄位預設會略過，要當成錯誤時，在 `struct` 加上 `#[serde(deny_unknown_fields)]`。

`from_str` 一次檢查整個內容，缺少欄位、型別不同或不認得的情形都得到 `Err`，並指出位置。通過之後，程式拿到的是一般的 `struct`，不必再檢查欄位是否存在與型別是否相符；數值的範圍仍然要自己檢查。Dart 的 `jsonDecode` 得到 `Map<String, dynamic>`，型別不符要到讀取那個欄位時才發現；`json_serializable` 這類產生程式的套件才會在讀取時一次檢查。

錯誤的文字可能引用收到的值，內容來自外部時，直接寫進日誌會把密碼這類內容一起留下。只記錄錯誤分類與位置的寫法在 [axum 的錯誤回應：兩層錯誤型別、IntoResponse、檢查的先後與日誌的內容](/programming/rust/advanced/axum-error-responses/) 的〈日誌不記錄的內容〉。

小數讀進來再寫出去，最後一位可能改變。`serde_json` 預設用較快的方法讀取小數，得到的值可能與最接近的 `f64` 差一點，例如 `985.6906946328695` 讀進來再寫出去是 `985.6906946328696`。實測一百萬個隨機的小數，大約一成不同；`37.7749295` 這類位數較少的例子都沒有改變，所以測試不容易發現。程式要轉送收到的資料，或比對讀寫前後是否相同時，開啟 `float_roundtrip` 功能（`cargo add serde_json@1.0.157 --features float_roundtrip`），同樣的一百萬個全部相同。版本要寫完整，只寫 `@1` 時會得到 `unrecognized feature`。套件的說明寫明代價是讀取小數的時間大約變成兩倍。

## Option 欄位缺少時不會報錯

`platform` 缺少時得到錯誤，`available_bytes` 缺少時卻會成功，值是 `None`。`serde` 對 `Option` 欄位有特別的規則：沒有這個欄位與值是 `null` 的結果相同。

一支磁碟監控程式的連線格式規定，沒有資料的欄位要寫成 `null`，不能省略，讓讀取的一方知道這個欄位存在而目前沒有值。測試原本這樣檢查：移除範例裡的 `available_bytes`，預期讀取失敗。測試沒有通過，因為讀取成功了。

改用讀進來再寫回去的方式比對，就看得到差別：

```rust
let typed: Status = serde_json::from_value(example.clone()).unwrap();
assert_eq!(serde_json::to_value(typed).unwrap(), example);
```

`example` 是文件裡的範例，型別是 `serde_json::Value`，可以表示任何 JSON。缺少的欄位寫回去會變成 `null`，兩邊就不同；範例多了型別沒有的欄位時也會不同。用文件裡的每一個範例執行這項檢查，範例裡的欄位與型別不同時就會失敗。設定成沒有值就省略的欄位，以及範例沒有用到的 `enum` 情形，這項檢查看不出來。

要在讀取時就拒絕缺少的欄位，可以指定讀取這個欄位的函式。指定之後，`serde` 對 `Option` 的特別規則不再適用，缺少欄位與其他型別一樣是錯誤：

```rust
use serde::{Deserialize, Deserializer};

fn required<'de, D: Deserializer<'de>>(deserializer: D) -> Result<Option<u64>, D::Error> {
    Option::deserialize(deserializer)
}
```

欄位加上 `#[serde(deserialize_with = "required")]` 之後，缺少時得到 ``missing field `available_bytes` ``，`null` 仍然是 `None`。`'de` 是 `serde` 固定的寫法，表示讀進來的資料可能借用自原本的文字。

### 分辨 null 與沒有這個欄位

有些格式讓 `null` 與沒有這個欄位代表不同的意思，例如修改資料的要求裡，`"note": null` 表示清除備註，沒有 `note` 表示不修改。讀成 `Option` 之後都是 `None`，分不出來。先讀成 `serde_json::Value` 就能分辨：

```rust
use serde_json::Value;

fn main() {
    for text in [r#"{}"#, r#"{"note": null}"#, r#"{"note": "買牛奶"}"#] {
        let value: Value = serde_json::from_str(text).unwrap();
        println!("{:?} {}", value.get("note"), value["note"]);
    }
}
```

```text
None null
Some(Null) null
Some(String("買牛奶")) "買牛奶"
```

`get` 在沒有這個欄位時回傳 `None`，欄位是 `null` 時回傳 `Some(Null)`。只需要判斷是不是 `null` 時，寫成 `value.get("note").is_some_and(Value::is_null)`。用中括號取值則兩種都得到 `Null`，所以不能用來分辨。內容不是 JSON 物件時，例如 `[]`，`get` 也回傳 `None`，所以先確認 `value.is_object()`；其他欄位的檢查仍然用 `serde_json::from_value` 轉成 `struct`。

## 用 enum 表示成功或失敗

回應有成功與失敗兩種時，寫成兩個 `Option` 欄位會出現「兩個都有」與「兩個都沒有」的情形。`enum` 只能是其中一種：

```rust
#[derive(Debug, Serialize, Deserialize)]
struct Response {
    id: u64,
    #[serde(flatten)]
    outcome: Outcome,
}

#[derive(Debug, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
enum Outcome {
    Result(u64),
    Error(String),
}
```

`Outcome::Result(120)` 轉成 `{"result":120}`，情形的名稱成為欄位的名稱。`flatten` 把它併入外層，整則回應是 `{"id":1,"result":120}`，與只有一層的 JSON 相同。讀取時，兩個都沒有會得到錯誤；兩個都有時只取其中一個，另一個被略過，不會報錯。

## 一行一則訊息

TCP 與 Unix socket 傳送的是連續的位元組，不會保留每次寫入的界線：一次讀取可能只得到半則訊息，也可能得到兩則。所以要自己規定怎麼分開。最簡單的規定是每則訊息占一行，結尾是換行符號；`serde_json::to_string` 的輸出不會包含換行，文字裡的換行會寫成 `\n`。

以下的完整程式包含伺服器與用戶端：

```rust
use std::io::{self, BufRead, BufReader, Read, Write};
use std::net::{TcpListener, TcpStream};
use std::thread;
use std::time::Duration;

use serde::{Deserialize, Serialize, de::DeserializeOwned};

/// 一則訊息最多的位元組數，包含結尾的換行。
const MAX_LINE: u64 = 64 * 1024;

#[derive(Debug, Serialize, Deserialize)]
struct Request {
    id: u64,
    method: String,
}

#[derive(Debug, Serialize, Deserialize)]
struct Response {
    id: u64,
    #[serde(flatten)]
    outcome: Outcome,
}

#[derive(Debug, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
enum Outcome {
    Result(u64),
    Error(String),
}

fn send(stream: &mut impl Write, message: &impl Serialize) -> io::Result<()> {
    let mut line = serde_json::to_string(message)?;
    line.push('\n');
    stream.write_all(line.as_bytes())
}

/// 對方正常關閉連線時回傳 None。
fn receive<T: DeserializeOwned>(reader: &mut impl BufRead) -> io::Result<Option<T>> {
    let mut line = String::new();
    let count = reader.take(MAX_LINE).read_line(&mut line)?;
    if count == 0 {
        return Ok(None);
    }
    if !line.ends_with('\n') {
        return Err(io::Error::new(
            io::ErrorKind::InvalidData,
            "訊息太長或不完整",
        ));
    }
    Ok(Some(serde_json::from_str(&line)?))
}

fn serve(mut stream: TcpStream) -> io::Result<()> {
    let mut reader = BufReader::new(stream.try_clone()?);
    while let Some(request) = receive::<Request>(&mut reader)? {
        let outcome = match request.method.as_str() {
            "available" => Outcome::Result(120),
            other => Outcome::Error(format!("沒有 {other} 這個方法")),
        };
        let response = Response {
            id: request.id,
            outcome,
        };
        send(&mut stream, &response)?;
    }
    Ok(())
}

fn main() -> io::Result<()> {
    let listener = TcpListener::bind("127.0.0.1:0")?;
    let address = listener.local_addr()?;
    thread::spawn(move || {
        for stream in listener.incoming().flatten() {
            thread::spawn(move || {
                if let Err(error) = serve(stream) {
                    println!("中斷連線：{error}");
                }
            });
        }
    });

    let mut stream = TcpStream::connect(address)?;
    stream.set_read_timeout(Some(Duration::from_secs(3)))?;
    let mut reader = BufReader::new(stream.try_clone()?);
    for (id, method) in [(1, "available"), (2, "delete")] {
        let method = method.to_string();
        send(&mut stream, &Request { id, method })?;
        println!("{:?}", receive::<Response>(&mut reader)?);
    }
    Ok(())
}
```

```text
Some(Response { id: 1, outcome: Result(120) })
Some(Response { id: 2, outcome: Error("沒有 delete 這個方法") })
```

`BufReader` 先讀取一段內容存著，`read_line` 再從裡面取出一行。`try_clone` 產生同一條連線的另一份，一份用來讀、一份用來寫。`T: DeserializeOwned` 表示讀取的結果不借用 `line`，因為 `line` 在函式結束時釋放。位址裡的連接埠寫 0，表示由系統選一個沒有使用的；`incoming().flatten()` 是迭代器的方法，略過接受失敗的連線，與 `#[serde(flatten)]` 無關。`id` 讓用戶端確認回應屬於哪一則要求；範例為了簡短沒有比對，實際的用戶端收到不同的 `id` 時要當成錯誤。

每條連線從頭到尾都要使用同一個 `BufReader`。每則訊息各建立一個時，前一個已經讀進來而還沒取出的內容會遺失。

## 對方不照規定時的限制與處理

`serde` 只檢查一則訊息的內容。對方傳送的方式不照規定時，由連線的程式處理：

- **長度上限**：`take(MAX_LINE)` 最多讀取指定的位元組數。沒有它時，對方一直傳送而不換行，`line` 會不斷變長直到記憶體用完。磁碟監控程式的要求上限是 64 KiB，回應是 1 MiB。
- **讀取的等待時間**：`set_read_timeout` 讓每一次讀取最多等待 3 秒。沒有設定時，伺服器不回應，用戶端就一直停在讀取。它限制的不是整則訊息的時間：對方每隔兩秒送一個位元組，每次都重新計時，`read_line` 會一直等下去。要限制總時間時，寫法在這份清單之後。
- **逾時之後的連線**：要關閉這條連線重新建立。遲到的回應還會送達，繼續使用時，下一則要求會讀到上一則的回應。
- **寫入也會停住**：對方不讀取，緩衝區滿了之後，`write_all` 就一直等待，用 `set_write_timeout` 限制。範例的伺服器沒有設定任何上限，用戶端連上而不送資料時，會一直占用一個執行緒。
- **每條連線一個執行緒**：`serve` 要到連線關閉才返回。接受連線的迴圈直接呼叫它時，第一條連線還開著，第二條就得不到任何回應。連線數很多時，執行緒的數量也要限制。
- **接受連線失敗**：範例略過錯誤，沒有留下紀錄。磁碟監控程式會記錄，並等 1 秒再試，避免錯誤持續時不停重試。
- **格式錯誤的訊息**：範例直接中斷連線，對方不知道原因。磁碟監控程式改成回覆錯誤，並把 `id` 宣告成 `Option`，因為連 JSON 都無法解析時，不知道要回覆哪一則要求。

要限制一則訊息的總時間，就先算出截止的時刻，每次讀取之前用剩下的時間重新設定。`read_line` 一次呼叫會在內部讀取很多次，只在呼叫它之前設定一次沒有用，實測截止時刻是 0.5 秒，對方每 0.2 秒送一個位元組，2.5 秒之後才返回。所以要設定在每次讀取都會經過的位置，也就是自己實作 `Read` 的型別，以下是片段，另外需要 `use std::time::Instant;`：

```rust
struct Timed {
    stream: TcpStream,
    deadline: Instant,
}

impl Read for Timed {
    fn read(&mut self, buffer: &mut [u8]) -> io::Result<usize> {
        let left = self.deadline.saturating_duration_since(Instant::now());
        // 上限是 0 時 set_read_timeout 會回傳錯誤，所以先處理
        if left.is_zero() {
            return Err(io::ErrorKind::TimedOut.into());
        }
        self.stream.set_read_timeout(Some(left))?;
        self.stream.read(buffer)
    }
}
```

用 `Timed` 建立 `BufReader`，每一則訊息開始之前以 `reader.get_mut().deadline = ...` 設定新的截止時刻，同樣的情形約 0.5 秒就返回錯誤。磁碟監控程式的用戶端也因為這個原因不使用 `read_line`，而是自己寫迴圈讀取並尋找換行。系統回報的逾時在 macOS 與 Linux 是 `WouldBlock`，在 Windows 是 `TimedOut`，兩種都要當成逾時處理。

同一台電腦的兩支程式可以改用 Unix socket，把 `TcpListener` 與 `TcpStream` 換成 `std::os::unix::net` 的 `UnixListener` 與 `UnixStream`，位址是一個檔案，`bind` 與 `connect` 都直接傳入它的路徑，不需要範例裡的 `local_addr`。哪些使用者可以連線，由檔案的權限決定，也不會占用連接埠；標準函式庫只在 macOS 與 Linux 這類系統提供它。程式結束後檔案會留下，下次 `bind` 會失敗，所以啟動時要先確認沒有另一份在執行，再刪除舊的檔案。

## 選擇訊息格式的依據

- **兩支自己寫的程式，在同一台電腦或內部網路交換少量訊息**：一行一則 JSON。用文字工具就能查看與測試，除了 `serde` 與 `serde_json` 不需要其他套件。
- **瀏覽器或其他人寫的程式要連線**：用 HTTP。長度、逾時與錯誤碼都有既定的規則，也有現成的伺服器套件，例子在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)。
- **訊息含有大量二進位的內容**：在每則訊息前面寫出長度，再傳送原始的位元組。JSON 要先把二進位轉成文字，內容會變長。

格式之後會改變時，先決定舊的一方怎麼處理新的內容。`serde` 預設略過多出來的欄位，所以新增欄位不影響舊的程式；反過來，新的程式讀取舊的訊息時會缺少這個欄位，所以新欄位要用 `Option` 或加上 `#[serde(default)]`，而且不能使用前面的 `required`。新增一種 `enum` 的情形時，舊的程式讀取會失敗。`Platform` 這種沒有內容的 `enum`，可以加上標示 `#[serde(other)]` 的情形來接收不認得的名稱；`Outcome` 的情形帶有內容，加上它之後讀取仍然會失敗，要先約定版本。
