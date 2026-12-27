---
title: "axum 伺服器的接收時限：上傳內容、標頭與不必等待的測試"
date: 2026-12-27
description: "說明 axum 伺服器怎麼中斷送到一半就停住的要求：上傳的時限為什麼要分成每次等待與總時間兩種、axum::serve 不能設定的標頭時限怎麼用 hyper 設定、只設時限而沒有設計時器時的結果、時限設得太短時為什麼正常的要求也會失敗，以及怎麼暫停 tokio 的時鐘來測試時限、哪些情形會誤判"
weight: 18
tags: ["rust", "axum", "hyper", "tokio", "timeout", "testing"]
---

用戶端連上伺服器之後，可能送到一半就停住，例如手機在上傳途中失去網路，或有人刻意占用連線。伺服器沒有設定時限（timeout，見 [Timeout](/backend/knowledge-cards/timeout/) 卡）時，會一直保留這條連線與已經收到的內容。本篇以 `axum` 這個 HTTP 伺服器套件說明：預設會一直等待哪些情形、上傳內容的時限怎麼同時容許慢速的用戶端、標頭的時限為什麼要改用 `axum` 底層的 HTTP 套件 `hyper` 設定、改用之後要自己處理的事、標頭的時限為什麼要比用戶端保留連線的時間長、怎麼測試十分鐘的時限而不必真的等待，以及選擇寫法的依據。

伺服器收到結束訊號之後怎麼關閉，在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)；`async` 工作怎麼取消，在 [在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消](/programming/rust/advanced/blocking-work-in-async/)。

做法取自一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，仍在試作，還沒有上線；範例是另外寫的，時限的數值也是範例的設定。輸出取自 rustc 1.101.0、axum 0.8.9、hyper 1.13.1、hyper-util 0.1.22、tokio 1.55.0 與 macOS 15.3。

## 沒有時限時會一直等待的連線

一個 HTTP 要求分成標頭與內容兩段，`axum` 收完標頭才知道網址，也才會執行處理函式。用戶端可能停在這些位置：標頭送完之前、內容送完之前，以及一個要求結束、下一個還沒開始的時候。HTTP/1.1 的連線預設會保留給下一個要求使用，稱為保持連線（keep-alive）。

以下讓不同的用戶端連到 `axum::serve`，以及改用 `hyper`、把標頭時限設成 3 秒的伺服器，各觀察 9 秒：

| 用戶端的行為                      | `axum::serve` | `hyper`，標頭時限 3 秒               |
| --------------------------------- | ------------- | ------------------------------------ |
| 連上之後什麼都沒有送              | 仍然連著      | 3 秒後關閉                           |
| 標頭只送一半                      | 仍然連著      | 3 秒後關閉                           |
| 標頭每 0.8 秒送一行，一直沒有送完 | 仍然連著      | 3 秒後關閉，用戶端送出下一行時才發現 |
| 完成一個要求之後閒置              | 仍然連著      | 3 秒後關閉                           |
| 標頭送完，內容只送一半            | 仍然連著      | 仍然連著                             |

標頭的時限不涵蓋內容，所以兩者要分開設定。標頭時限從開始等待一個要求時計算，到標頭全部收完為止，中間收到資料不會重新計時；因此閒置的 keep-alive 連線到了這個時限也會關閉。這會影響時限該設多長，在〈標頭時限與用戶端保留連線的時間〉說明。

## 上傳內容的時限：每次等待與總時間

上傳需要的時間隨內容大小與網路速度改變。替整個上傳設定一個短的總時間時，慢速但一直有進度的用戶端會失敗，而且重試多少次都一樣。範例用兩個時限：`WAIT` 限制每一次等待，每收到一段內容就重新計時；`TOTAL` 限制整份內容，設成慢速的用戶端也足夠的時間。先建立專案：

```bash
cargo new receive-server
cd receive-server
cargo add axum@0.8
cargo add http-body-util@0.1.5 --features channel
cargo add hyper-util@0.1.22 --features server-auto,server-graceful,service,tokio
cargo add tokio@1 --features macros,net,rt-multi-thread,signal,time
```

`http-body-util` 用來逐段讀取內容，`hyper-util` 把 `hyper` 接上 `tokio`，也提供正常關閉的工具。這兩個套件要寫出完整的版本：只寫 `@0.1` 時，`cargo add` 找不到較晚才加入的選用功能，會得到 `unrecognized feature`。把以下的程式貼進 `src/main.rs`：

```rust
use std::io;
use std::pin::pin;
use std::time::Duration;

use axum::body::Body;
use axum::http::StatusCode;
use axum::serve::Listener;
use axum::{Router, routing::post};
use http_body_util::BodyExt;
use hyper_util::rt::{TokioExecutor, TokioIo, TokioTimer};
use hyper_util::server::conn::auto::Builder;
use hyper_util::server::graceful::GracefulShutdown;
use hyper_util::service::TowerToHyperService;
use tokio::net::TcpListener;
use tokio::time::timeout;

const MAX_BYTES: usize = 1024 * 1024;
/// 讀完一個要求的標頭最多多久，包含等待要求開始的時間。
const HEADERS: Duration = Duration::from_secs(125);
/// 每次等待下一段內容最多多久。
const WAIT: Duration = Duration::from_secs(10);
/// 讀完整份內容最多多久。
const TOTAL: Duration = Duration::from_secs(600);
/// 關閉時等待處理中的要求最多多久。
const CLOSE: Duration = Duration::from_secs(8);

async fn read_body(mut body: Body) -> Result<Vec<u8>, StatusCode> {
    let mut content = vec![];
    loop {
        let Ok(frame) = timeout(WAIT, body.frame()).await else {
            return Err(StatusCode::REQUEST_TIMEOUT);
        };
        let Some(frame) = frame else {
            return Ok(content);
        };
        let frame = frame.map_err(|_| StatusCode::BAD_REQUEST)?;
        if let Some(data) = frame.data_ref() {
            if content.len() + data.len() > MAX_BYTES {
                return Err(StatusCode::PAYLOAD_TOO_LARGE);
            }
            content.extend_from_slice(data);
        }
    }
}

async fn upload(body: Body) -> Result<String, StatusCode> {
    let Ok(content) = timeout(TOTAL, read_body(body)).await else {
        return Err(StatusCode::REQUEST_TIMEOUT);
    };
    Ok(format!("收到 {} 個位元組\n", content?.len()))
}

fn http_builder() -> Builder<TokioExecutor> {
    let mut builder = Builder::new(TokioExecutor::new()).http1_only();
    builder.http1().timer(TokioTimer::new()).header_read_timeout(HEADERS);
    builder
}

async fn serve(mut listener: TcpListener, app: Router) {
    let builder = http_builder();
    let graceful = GracefulShutdown::new();
    let mut stop = pin!(tokio::signal::ctrl_c());
    loop {
        let (stream, _) = tokio::select! {
            accepted = Listener::accept(&mut listener) => accepted,
            _ = &mut stop => break,
        };
        let service = TowerToHyperService::new(app.clone());
        let connection = builder.serve_connection(TokioIo::new(stream), service).into_owned();
        let connection = graceful.watch(connection);
        tokio::spawn(async move {
            if let Err(error) = connection.await {
                println!("連線結束：{error}");
            }
        });
    }
    drop(listener);
    if timeout(CLOSE, graceful.shutdown()).await.is_err() {
        println!("時限已到，還有連線沒有結束");
    }
}

#[tokio::main]
async fn main() -> io::Result<()> {
    let app = Router::new().route("/upload", post(upload));
    let listener = TcpListener::bind("127.0.0.1:8080").await?;
    serve(listener, app).await;
    Ok(())
}
```

用 `cargo run` 啟動，在另一個終端機執行 `curl --data-binary hello http://127.0.0.1:8080/upload`，得到「收到 5 個位元組」。

內容在網路上分成好幾段到達，`body.frame()` 等待下一段，全部收完時得到 `None`。`frame` 除了內容，也可能是放在內容之後的標頭（trailers），所以用 `data_ref` 只取出內容。處理函式的參數直接寫成 `Body` 時，`axum` 不套用 `DefaultBodyLimit`，也就是預設 2 MB 的大小上限，所以大小要自己檢查；檢查放在加入 `content` 之前，過大的內容不會留在記憶體。

只設定 `WAIT` 是不夠的。用戶端每 9 秒送一個位元組時，每次等待都沒有超過 10 秒，送完 1 MiB 要一百多天。`TOTAL` 限制了這種情形。它的下限由要支援的最慢速度計算：1 MiB 以每秒 2 KiB 傳送大約要 512 秒，範例因此設成 600 秒。`WAIT` 設得太短時，網路短暫中斷的用戶端會失敗；設得太長時，已經離開的用戶端會占用連線更久，範例的 10 秒只是其中一種取捨。

`tower-http` 的 `RequestBodyTimeoutLayer` 提供同樣的每次等待時限，不必自己讀取內容，處理函式的參數仍然可以寫成 `Bytes` 或 `Json<T>`，由 `axum` 收完內容再轉成這兩種型別。以下是片段：

```rust
let app = Router::new()
    .route("/upload", post(upload))
    .layer(tower_http::timeout::RequestBodyTimeoutLayer::new(WAIT));
```

使用它要執行 `cargo add tower-http@0.6 --features timeout`。實測每 5 秒送一個位元組、共 30 個時成功；停住 20 秒時，在第 10 秒得到狀態碼 400 與純文字的 `Failed to buffer the request body: data was not received within the designated timeout`，不是範例回傳的 408（`REQUEST_TIMEOUT`）。用戶端要分辨逾時與格式錯誤時，把參數寫成 `Result<Bytes, BytesRejection>`，從錯誤的 `source()` 逐層往內找 `tower_http::timeout::TimeoutError`；這個寫法的錯誤型別在 [axum 的錯誤回應：兩層錯誤型別、IntoResponse、檢查的先後與日誌的內容](/programming/rust/advanced/axum-error-responses/)。`RequestBodyTimeoutLayer` 只限制每次等待。

內容仍然要轉成 `Json<T>`，又要限制總時間時，在處理函式裡呼叫 `from_request`。它是 `axum` 讀完內容並轉換型別的步驟，參數宣告成 `Json<T>` 時由 `axum` 自動呼叫，寫在處理函式裡就能用 `timeout` 包住，而且仍然套用 `DefaultBodyLimit`：

```rust
use axum::Json;
use axum::extract::{FromRequest, Request};
use axum::response::{IntoResponse, Response};

async fn rename(request: Request) -> Result<String, Response> {
    let title = Json::<String>::from_request(request, &());
    let Ok(title) = timeout(TOTAL, title).await else {
        return Err(StatusCode::REQUEST_TIMEOUT.into_response());
    };
    let Json(title) = title.map_err(IntoResponse::into_response)?;
    Ok(title)
}
```

## 用 hyper 設定標頭的時限

`axum::serve` 接受連線，再把每條連線交給 `hyper`，中間沒有提供設定的位置。處理函式與 `layer`（包在處理函式外面、每個要求都會經過的一層）都在標頭收完之後才執行，寫在這兩處的時限都不涵蓋讀取標頭的這一段。範例的 `serve` 自己接受連線，直接設定 `hyper` 的 `Builder`。

`TokioIo` 讓 `hyper` 讀寫 `tokio` 的連線，`TowerToHyperService` 把 `Router` 轉成 `hyper` 接受的型別，`TokioExecutor` 讓 `hyper` 用 `tokio` 執行它自己的工作。`into_owned` 讓連線不再借用 `builder`，才能移進 `tokio::spawn`。`pin!` 固定等待 Ctrl+C 的 `Future`，迴圈每一次等待的都是同一個。

計時器與時限要一起設定。`hyper` 不依賴特定的執行環境（runtime，執行 `async` 工作的套件），所以計時器由外面提供，這裡是 `TokioTimer`。依設定了哪些，結果是：

- **兩者都設定**：時限生效。
- **只設定計時器**：預設的 30 秒生效。
- **只設定 `header_read_timeout`**：第一條連線進來時 panic，訊息是 ``timeout `header_read_timeout` set, but no timer set``。檢查發生在呼叫 `serve_connection` 的時候，而範例在接受連線的迴圈裡呼叫它，所以整個伺服器會結束。在 `tokio::spawn` 的工作裡呼叫時，伺服器繼續執行，但每一條連線都會失敗。
- **兩者都沒有設定**：文件寫明預設的時限是 30 秒，而沒有計時器時不會生效，也沒有提示。

`http1_only` 讓伺服器只接受 HTTP/1.1。`Builder` 預設也接受 HTTP/2，而 `header_read_timeout` 是 HTTP/1 的設定，用戶端改用 HTTP/2 連線時不受它限制。需要 HTTP/2 時，要另外設定它自己的時限。

改用 `hyper` 之後，`axum::serve` 原本處理的事要自己寫：

- **接受連線失敗**：開啟的連線太多時，`TcpListener` 自己的 `accept` 會回傳錯誤，直接用 `?` 離開迴圈，伺服器就停止了。範例改用 `axum` 的 `Listener::accept`，它與 `axum::serve` 使用同一段處理：連線在接受之前就中斷時立刻接受下一條，其他錯誤用 `tracing` 記錄之後等 1 秒再試；程式沒有設定 `tracing` 的輸出時，看不到這筆紀錄。兩個方法同名，所以要寫出 `Listener::`。
- **正常關閉**：`GracefulShutdown` 記錄每一條連線，收到 Ctrl+C 之後不再接受新的連線，關閉閒置的連線，並等處理中的要求完成。第一個要求的標頭只收到一半的連線也會繼續等，直到 `HEADERS`；有進度的上傳可能持續到 `TOTAL`。所以範例用 `CLOSE` 限制關閉最多等 8 秒。範例為了簡短只接收 Ctrl+C，部署時要接收的 SIGTERM，以及寫入還沒做完時的處理，在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)。
- **連線的錯誤**：閒置的 keep-alive 連線到期時，範例也會印出 `連線結束：read header from client timeout`。這是正常的關閉，正式的日誌要略過它或降低等級，否則會蓋過其他錯誤。
- **WebSocket**：範例的寫法不支援把 HTTP 連線升級（upgrade）成 WebSocket，需要時改用 `serve_connection_with_upgrades`。使用 `serve_connection_with_upgrades` 時 `http1_only` 沒有作用，伺服器會重新接受 HTTP/2，那些連線不受 `header_read_timeout` 限制，要另外設定時限，或由前面的反向代理限制。

## 標頭時限與用戶端保留連線的時間

標頭時限設得太短時，正常的要求也會失敗。用戶端的 HTTP 套件會保留閒置的連線（保留的時間見 [Idle Timeout](/backend/knowledge-cards/idle-timeout/) 卡），下一個要求直接使用它；伺服器的時限剛好在這時到期，要求送到一條正在關閉的連線，就得不到回應。套件發現連線已經關閉時會建立新的，但關閉的通知與新的要求可能同時在路上，來不及發現。

試作的伺服器把時限設成 5 秒時，刻意讓要求在關閉後 2 毫秒內送出，得到這些失敗的比例：

| 用戶端                                        | GET            | POST                 |
| --------------------------------------------- | -------------- | -------------------- |
| Go 1.27 的反向代理（`httputil.ReverseProxy`） | 套件會自動重送 | 4.1%，用戶端得到 502 |
| Dart 3.14 直接連線                            | 14.1%          | 18.1%                |

比例來自本機刻意對準的時間，平常遇到的機會低得多，但失敗的成因相同。

POST 失敗時，用戶端不知道伺服器有沒有收到，重送可能讓同一件事執行兩次。所以要求送出之後，Go 的用戶端只自動重送 GET 這類不修改資料的方法；直接連線的 POST 帶有 `Idempotency-Key` 標頭，而且內容可以重新讀取時，也會重送。反向代理轉送的內容只能讀一次，帶了這個標頭仍然得到 502。

處理方式是讓用戶端先關閉連線：伺服器的時限要比用戶端保留閒置連線的時間長。Dart 的 `HttpClient` 預設保留 15 秒，Go 的預設用戶端保留 90 秒，範例因此設成 125 秒。試作的伺服器改成 125 秒之後，在原本會失敗的時間重新測試 4,000 次，沒有失敗。伺服器重新啟動時也會關閉閒置的連線，同樣的失敗仍可能發生，所以會修改資料的要求還是要能安全地重送，做法見 [Idempotency Key（冪等鍵）](/backend/knowledge-cards/idempotency-key/) 卡。其他用戶端或反向代理的保留時間，要查它們的設定。

代價是標頭只送一半的連線也能占用 125 秒，因為 `hyper` 用同一個設定限制兩者。用戶端很少連續送出要求時，可以用 `builder.http1().keep_alive(false)` 關閉重複使用：伺服器回應之後立刻關閉連線，並在回應標示 `connection: close`，時限就可以設短，代價是每個要求都要重新建立連線。

## 不必等待的時限測試

`tokio` 的測試可以暫停時鐘（paused time）：所有工作都在等待時，時鐘直接跳到最近的一個時限，所以十分鐘的時限在幾毫秒內就能測完。先替測試加上這項功能：

```bash
cargo add tokio@1 --dev --features test-util
```

`start_paused = true` 讓測試一開始就暫停時鐘。`Channel` 是可以從另一個工作逐段送出的內容，`slow_body` 用它模擬慢速的用戶端。以下接在 `src/main.rs` 的最後：

```rust
#[cfg(test)]
mod tests {
    use axum::body::Bytes;
    use http_body_util::channel::Channel;
    use tokio::io::{AsyncReadExt, AsyncWriteExt, duplex};
    use tokio::time::{Instant, sleep};

    use super::*;

    /// 每隔 `gap` 送出一個位元組，共 `count` 個。
    fn slow_body(count: usize, gap: Duration) -> Body {
        let (mut sender, body) = Channel::<Bytes>::new(1);
        tokio::spawn(async move {
            for _ in 0..count {
                sleep(gap).await;
                if sender.send_data("x".into()).await.is_err() {
                    return;
                }
            }
        });
        Body::new(body)
    }

    #[tokio::test(start_paused = true)]
    async fn slow_upload_with_progress_is_accepted() {
        let started = Instant::now();
        let content = read_body(slow_body(30, WAIT / 2)).await.unwrap();
        assert_eq!(content.len(), 30);
        assert_eq!(started.elapsed(), WAIT * 15);
    }

    #[tokio::test(start_paused = true)]
    async fn stalled_upload_is_rejected() {
        let started = Instant::now();
        let result = read_body(slow_body(1, WAIT * 2)).await;
        assert_eq!(result, Err(StatusCode::REQUEST_TIMEOUT));
        assert_eq!(started.elapsed(), WAIT);
    }

    #[tokio::test(start_paused = true)]
    async fn endless_upload_is_rejected() {
        let started = Instant::now();
        let result = upload(slow_body(usize::MAX, WAIT / 2)).await;
        assert_eq!(result, Err(StatusCode::REQUEST_TIMEOUT));
        assert_eq!(started.elapsed(), TOTAL);
    }

    #[tokio::test(start_paused = true)]
    async fn half_sent_headers_are_closed() {
        let (mut client, server) = duplex(64);
        let service = TowerToHyperService::new(Router::new());
        let builder = http_builder();
        let connection = builder.serve_connection(TokioIo::new(server), service);
        tokio::spawn(connection.into_owned());

        let started = Instant::now();
        client.write_all(b"GET / HTTP/1.1\r\n").await.unwrap();
        // 時限失效時，讓測試失敗而不是一直等待
        let count = timeout(HEADERS * 2, client.read(&mut [0; 64])).await;
        assert_eq!(count.expect("連線應該已經關閉").unwrap(), 0);
        assert_eq!(started.elapsed(), HEADERS);
    }
}
```

四項測試一共執行不到 0.1 秒。時間由 `tokio` 決定，所以可以用 `assert_eq!` 比對經過的時間剛好是多少，不必容許誤差。`Instant` 要使用 `tokio::time::Instant`；標準函式庫的 `Instant` 讀取真實的時間，測試執行得很快，所以幾乎沒有前進。

最後一項測試用 `duplex` 建立一對在記憶體裡相連的端點，代替 TCP 連線，`64` 是暫存的位元組數。伺服器沒有送出任何回應就關閉連線，所以測試檢查的是讀到 0 個位元組，不是狀態碼 408。外面再包一層 `timeout`，時限失效時測試才會失敗，否則會一直等下去。`http_builder` 是正式程式使用的同一份設定，所以測試檢查得到正式的程式有沒有設定時限。

暫停時鐘不能用在等待測試以外的程式。實測用戶端在另一個執行緒，0.3 秒之後才送出資料，`timeout(Duration::from_secs(10), ...)` 卻在不到 1 毫秒就回報逾時：`tokio` 看不到那個執行緒，認為所有工作都在等待，時鐘立刻跳到時限。

真實的 TCP 連線也一樣，即使兩端在同一個測試裡：資料與關閉的通知經過作業系統，還沒送達時，`tokio` 同樣認為所有工作都在等待。實測把標頭時限的測試改成連到本機的 TCP，單獨執行 600 次都通過，同時執行 4 個以上時，大約有 2% 到 6% 失敗。所以暫停時鐘的測試用 `duplex`；需要真實連線時不要暫停時鐘，改用很短的時限。

`spawn_blocking` 執行期間則相反，時鐘不會自動往前跳，加在它外面的時限也就不會到期，這種逾時也要用真實的時間測試。

暫停時鐘也能測試每天執行一次的排程，範例在 [async 伺服器的定期工作：停止通知、與關閉流程的銜接和不必等待的測試](/programming/rust/advanced/async-periodic-job/) 的〈用暫停的時鐘測試每天一次的排程〉。

## 接收時限的選擇依據

- **伺服器前面有反向代理（見 [Reverse Proxy](/devops/infra/knowledge-cards/reverse-proxy/) 卡）**：由代理限制標頭與內容的時間，伺服器用 `axum::serve` 就夠。前提是代理已經設定這兩種時限，而且用戶端不能繞過它直接連到伺服器。代理也會重複使用它與伺服器之間的連線，伺服器這一側另外設定標頭時限時，同樣要比代理保留連線的時間長。
- **用戶端直接連到伺服器**：標頭與內容都要設定時限，標頭的部分照範例改用 `hyper`，並設得比用戶端保留連線的時間長。代價是正常關閉要自己處理。範例沒有加密；由伺服器自己處理 TLS 時，加密連線的建立在標頭時限開始之前，要另外用 `timeout` 限制，並寫在 `tokio::spawn` 的工作裡，才不會擋住其他連線。
- **內容很小，例如只有幾個欄位的 JSON**：一次就能收完，只設定總時間也可以，寫法是〈上傳內容的時限：每次等待與總時間〉的 `rename`，大小由 `DefaultBodyLimit` 限制。
- **要接收大的檔案，或用戶端的網路不穩定**：同時設定每次等待與總時間，總時間由最慢的速度與最大的內容計算。
- **逾時的回應要與其他錯誤分開**：自己讀取 `Body`，或從 `BytesRejection` 找出逾時。用戶端不必分辨時，用 `RequestBodyTimeoutLayer` 就夠，程式比較短。

時限只限制一條連線占用多久，不限制同時有幾條。連線數量的上限要另外設定，用 `Semaphore` 限制數量的寫法在 [在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消](/programming/rust/advanced/blocking-work-in-async/)。
