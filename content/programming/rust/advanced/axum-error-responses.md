---
title: "axum 的錯誤回應：兩層錯誤型別、IntoResponse、檢查的先後與日誌的內容"
date: 2026-12-27
description: "說明 axum 伺服器怎麼把資料層與讀取要求的錯誤轉成狀態碼與 JSON、新增錯誤時怎麼讓編譯器與 clippy 指出漏掉的處理、要求太大、格式錯誤或路徑不存在時怎麼維持同樣的回應格式、什麼情形要自己檢查 Content-Type、怎麼控制檢查的先後，以及日誌為什麼不記錄 serde_json 的錯誤文字"
weight: 16
tags: ["rust", "axum", "error-handling", "http", "serde"]
---

HTTP 伺服器的處理函式會遇到好幾種失敗：要求太大、格式不符、資料不符合目前的狀態、資料庫不能使用。用戶端需要一致的回應格式，才能依內容決定怎麼處理。本篇用一個註冊裝置的端點說明：`axum` 內建的檢查失敗時回應格式為什麼不同、資料層與 HTTP 層各用一個錯誤型別、用 `IntoResponse` 把錯誤轉成狀態碼與 JSON、新增一種錯誤時怎麼發現漏掉的處理、要求太大、格式錯誤與路徑不存在時怎麼維持同樣的格式、自己讀取內容時要補上哪一項檢查、怎麼讓某一項檢查先於其他檢查，以及日誌不記錄哪些內容。最後說明不開啟連接埠的測試方法與選擇寫法的依據。

自己宣告錯誤型別與 `From` 的寫法在 [把不同來源的錯誤合成一種型別：From、map_err 與 Box dyn Error](/programming/rust/basic/04-absence-and-failure/custom-error-types/)。錯誤該分成幾類、格式包含哪些欄位，屬於 API 的設計，在 [11.4 錯誤模型設計](/backend/11-api-design/error-model-design/)。

做法取自一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，仍在試作，還沒有上線；範例是另外寫的，欄位與狀態碼都經過簡化。輸出取自 rustc 1.101.0、axum 0.8.9、serde_json 1.0.157 與 tower 0.5.3。

## axum 內建檢查的回應格式

`axum` 是 HTTP 伺服器套件。收到要求時執行的函式稱為處理函式，它用參數宣告需要的內容，這些參數的型別稱為擷取器（extractor）。參數寫成 `Json<T>` 時，`axum` 先讀取要求的內容、轉成 `T`，成功才執行處理函式；失敗時由它直接回應。用一個有 `device_id` 與 `platform` 兩個欄位的型別實測，`platform` 只接受 `ios` 與 `macos`，得到的回應是：

| 要求                         | 狀態碼 | 回應的內容                                                                                                                                            |
| ---------------------------- | ------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `platform` 是 `secret-token` | 422    | ``Failed to deserialize the JSON body into the target type: platform: unknown variant `secret-token`, expected `ios` or `macos` at line 1 column 46`` |
| JSON 寫到一半                | 400    | `Failed to parse the request body as JSON: device_id: EOF while parsing a value at line 1 column 13`                                                  |
| 沒有標示內容是 JSON          | 415    | ``Expected request with `Content-Type: application/json` ``                                                                                           |
| 超過大小上限                 | 413    | `Failed to buffer the request body: length limit exceeded`                                                                                            |

這些回應都是純文字。自己的錯誤用 JSON 回應時，用戶端就要處理兩種格式，而且純文字的內容屬於 `axum` 與 `serde` 的說明文字，升級套件之後可能改變。要維持一種格式，就由處理函式自己處理這些失敗。

## 兩層錯誤型別的範例

先建立專案並加入套件：

```bash
cargo new device-api
cd device-api
cargo add axum@0.8 serde_json@1
cargo add serde@1 --features derive
cargo add tokio@1 --features macros,net,rt-multi-thread
```

`POST /devices` 註冊一台裝置。要求帶著 `host_id`，表示用戶端以為自己連到哪一台主機；它與伺服器自己的識別碼不同時，表示連錯了主機，其他內容都不必處理。已經撤銷的裝置再次註冊時，得到 `Revoked`。`Store` 代表資料庫，為了簡短只放在記憶體裡。把以下的程式貼進 `src/main.rs`：

```rust
use std::sync::{Arc, Mutex};

use axum::extract::rejection::BytesRejection;
use axum::extract::{DefaultBodyLimit, State};
use axum::http::StatusCode;
use axum::response::{IntoResponse, Response};
use axum::{Json, Router, body::Bytes, routing::post};
use serde::Deserialize;

/// 資料層的錯誤，不包含 HTTP 的狀態碼。
#[derive(Debug)]
enum StoreError {
    WrongHost,
    Revoked,
    Unavailable(String),
}

#[derive(Default)]
struct Store {
    host_id: String,
    revoked: Vec<String>,
    devices: Vec<String>,
}

impl Store {
    fn check_host(&self, host_id: &str) -> Result<(), StoreError> {
        if self.host_id.is_empty() {
            return Err(StoreError::Unavailable("沒有主機的識別碼".to_string()));
        }
        if self.host_id != host_id {
            return Err(StoreError::WrongHost);
        }
        Ok(())
    }

    fn register(&mut self, device_id: String) -> Result<(), StoreError> {
        if self.revoked.contains(&device_id) {
            return Err(StoreError::Revoked);
        }
        if !self.devices.contains(&device_id) {
            self.devices.push(device_id);
        }
        Ok(())
    }
}

/// HTTP 層的錯誤，多了讀取要求時的失敗。
#[derive(Debug)]
enum ApiError {
    Malformed,
    TooLarge,
    Store(StoreError),
}

impl From<StoreError> for ApiError {
    fn from(error: StoreError) -> Self {
        Self::Store(error)
    }
}

impl From<BytesRejection> for ApiError {
    fn from(rejection: BytesRejection) -> Self {
        if rejection.status() == StatusCode::PAYLOAD_TOO_LARGE {
            Self::TooLarge
        } else {
            Self::Malformed
        }
    }
}

impl From<serde_json::Error> for ApiError {
    fn from(error: serde_json::Error) -> Self {
        // 不記錄 error 的文字，它可能引用要求的內容
        let (line, column) = (error.line(), error.column());
        eprintln!("格式錯誤：{:?}，第 {line} 行第 {column} 個位元組", error.classify());
        Self::Malformed
    }
}

impl IntoResponse for ApiError {
    fn into_response(self) -> Response {
        let (status, code) = match self {
            Self::Malformed => (StatusCode::BAD_REQUEST, "malformed"),
            Self::TooLarge => (StatusCode::PAYLOAD_TOO_LARGE, "too_large"),
            Self::Store(error) => match error {
                StoreError::WrongHost => (StatusCode::CONFLICT, "wrong_host"),
                StoreError::Revoked => (StatusCode::FORBIDDEN, "revoked"),
                StoreError::Unavailable(detail) => {
                    eprintln!("資料庫失敗：{detail}");
                    (StatusCode::INTERNAL_SERVER_ERROR, "internal")
                }
            },
        };
        (status, Json(serde_json::json!({ "error": code }))).into_response()
    }
}

/// 只取出主機的識別碼，其他欄位略過。
#[derive(Deserialize)]
struct HostOnly {
    host_id: String,
}

#[derive(Deserialize)]
struct Registration {
    device_id: String,
    platform: Platform,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "snake_case")]
enum Platform {
    Ios,
    Macos,
}

async fn register(
    State(store): State<Arc<Mutex<Store>>>,
    body: Result<Bytes, BytesRejection>,
) -> Result<StatusCode, ApiError> {
    let body = body?;
    let host: HostOnly = serde_json::from_slice(&body)?;
    let mut store = store.lock().unwrap();
    store.check_host(&host.host_id)?;
    let request: Registration = serde_json::from_slice(&body)?;
    store.register(request.device_id)?;
    println!("註冊一台 {:?} 裝置", request.platform);
    Ok(StatusCode::CREATED)
}

fn app(store: Store) -> Router {
    Router::new()
        .route("/devices", post(register))
        .layer(DefaultBodyLimit::max(1024))
        .with_state(Arc::new(Mutex::new(store)))
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let store = Store {
        host_id: "home".to_string(),
        ..Store::default()
    };
    let listener = tokio::net::TcpListener::bind("127.0.0.1:8080").await?;
    axum::serve(listener, app(store)).await
}
```

用 `cargo run` 啟動，在另一個終端機送出要求。`-w` 讓 `curl` 在回應之後印出狀態碼：

```bash
curl -w ' %{http_code}\n' -d '{"host_id":"home","device_id":"phone","platform":"ios"}' http://127.0.0.1:8080/devices
curl -w ' %{http_code}\n' -d '{"host_id":"home","device_id":"phone","platform":"linux"}' http://127.0.0.1:8080/devices
```

第一個要求得到 201，第二個得到 `{"error":"malformed"} 400`。

`app` 組成整個伺服器。`Router` 記錄網址與處理函式的對應；`layer` 替這些網址加上同一項設定，這裡是要求的大小上限；`with_state` 存放各個要求共用的資料，處理函式用參數 `State(store)` 取得它。好幾個要求可能同時執行，所以 `Store` 包在 `Arc<Mutex<_>>` 裡；換成同步的資料庫套件時，查詢要移到 `spawn_blocking`，寫法在 [在 async 程式裡執行同步的工作：spawn_blocking、數量上限與取消](/programming/rust/advanced/blocking-work-in-async/)。`Store { host_id: ..., ..Store::default() }` 表示其餘的欄位使用預設值，`#[tokio::main]` 讓 `main` 可以寫成 `async`。

`StoreError` 只描述資料的狀態，不包含狀態碼，所以同一份資料層也能給命令列工具或背景工作使用。`ApiError` 加上讀取要求時的失敗，並決定每一種錯誤的狀態碼。`IntoResponse` 是 `axum` 用來產生回應的 trait，`ApiError` 實作它之後，處理函式就能回傳 `Result<StatusCode, ApiError>`。回應裡的 `error` 欄位是錯誤碼，用戶端依它分辨失敗的原因。

三個 `From` 對應處理函式裡三種來源的錯誤：`BytesRejection` 是 `axum` 讀取要求內容失敗時的錯誤，`serde_json::Error` 來自把位元組解析成型別的 `from_slice`，`StoreError` 來自資料層。`?` 經由它們轉換成 `ApiError`，所以處理函式裡不必寫失敗的狀態碼，只列出各個步驟。

`Unavailable` 帶著失敗的說明，只寫進日誌，回應裡一律是 `internal`。資料庫的錯誤文字可能包含檔案路徑或資料表名稱，用戶端也無法依它處理。

## 新增錯誤時漏掉的處理

`match` 列出每一種情形時，之後加入查詢裝置的端點，在 `StoreError` 加入表示裝置沒有註冊的 `NotRegistered`，編譯器會指出 `into_response` 的 `match` 還沒有處理它：

```text
error[E0004]: non-exhaustive patterns: `StoreError::NotRegistered` not covered
```

用萬用比對式 `_` 寫一個比對分支，例如 `_ => (StatusCode::INTERNAL_SERVER_ERROR, "internal")`，就沒有這項提醒。新的錯誤會直接變成 500，用戶端以為是伺服器故障。clippy 的 `wildcard_enum_match_arm` 規則可以讓這種寫法得到錯誤，在 `impl` 前面加上編譯指示：

```rust
#[deny(clippy::wildcard_enum_match_arm)]
impl IntoResponse for ApiError {
```

這項規則預設關閉，因為只處理少數情形、其餘一律忽略的 `match` 本來就適合用 `_`，條件在 [enum 與 match：列舉的宣告、情形比對、漏寫檢查、Option 與 Result](/programming/rust/basic/02-types/enum-match/)。加在 `impl` 前面時只檢查這個 `impl` 區塊；在 `Cargo.toml` 的 `[lints.clippy]` 寫 `wildcard_enum_match_arm = "deny"`，則對整個套件有效，其他地方合理的 `_` 也會得到錯誤。執行 `cargo clippy` 時，訊息是 `wildcard match will also match any future added variants`；`cargo build` 不執行 clippy，所以 CI 要另外執行它。

`wildcard_enum_match_arm` 能否發現 `_`，與 `match` 的寫法有關。以下是用 clippy 1.101.0 實測的結果：

| 寫法                                                                                                                                                | 是否得到錯誤                                      |
| --------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------- |
| 兩層各寫一個 `match`，其中一層用 `_` 代替兩種以上的情形                                                                                             | 是                                                |
| 用變數名稱代替 `_`，例如 `_other =>`                                                                                                                | 是                                                |
| `_` 只代替一種情形                                                                                                                                  | 否；加入新的情形，使 `_` 代替兩種之後，才得到錯誤 |
| 只寫一個 `match`，列出 `ApiError` 的其他情形與 `ApiError::Store(StoreError::WrongHost)`，`StoreError` 的其他情形用 `_` 或 `ApiError::Store(_)` 代替 | 否                                                |
| 用 `if let ... else` 代替 `match`                                                                                                                   | 否                                                |

所以範例沒有寫成 `Self::Store(StoreError::WrongHost) => ...`，而是在 `Self::Store(error)` 裡再寫一個 `match`，之後有人用 `_` 代替 `StoreError` 的好幾種情形時，clippy 才會發現。

## 要求太大與格式錯誤時的處理

參數寫成 `Result<Bytes, BytesRejection>` 時，讀取失敗也會執行處理函式，由程式決定回應。只寫 `Bytes` 時，太大的要求由 `axum` 自己回應，格式是〈axum 內建檢查的回應格式〉表格裡的純文字。大小的上限由 `DefaultBodyLimit::max` 設定，單位是位元組；沒有設定時是 2 MB，`axum` 的文件寫明這個預設值是為了安全。範例的內容只有三個短欄位，所以降到 1024，伺服器不必為了過大的要求讀取到 2 MB。另外用 `tower-http` 的 `RequestBodyTimeoutLayer` 限制接收時間時，逾時也是 `BytesRejection`，狀態碼是 400，範例的轉換會把它歸成 `Malformed`；分辨的方法在 [axum 伺服器的接收時限：上傳內容、標頭與不必等待的測試](/programming/rust/advanced/request-read-timeouts/)。

`Json<T>` 也能寫成 `Result<Json<T>, JsonRejection>`，自己處理失敗。`JsonRejection` 是 `Json<T>` 失敗時的錯誤型別，包含格式錯誤、太大與沒有標示 JSON，可以用 `status()` 分辨；替它實作 `From<JsonRejection> for ApiError` 之後，就能與範例一樣使用 `?`。範例沒有採用這種寫法，因為要先取出 `host_id`，同一份內容需要解析兩次。

## 改用 Bytes 之後的 Content-Type 檢查

`Content-Type` 標頭標示內容的格式。`Json<T>` 只接受標示為 JSON 的要求，也就是 `application/json` 或 `application/*+json`；`Bytes` 不檢查。範例的 `curl` 用 `-d` 送出內容，預設標示成 `application/x-www-form-urlencoded`，不是 JSON，仍然得到 201。

這項檢查能擋下一部分由其他網站送來的要求。網頁向另一個網站送出標示為 JSON 的要求時，瀏覽器會先詢問那個網站是否允許，稱為預檢（CORS preflight）；標示為 `text/plain` 的要求不會先詢問，直接送出。使用者開啟別人的網頁時，那個網頁就可能用這種要求讓使用者的瀏覽器操作伺服器，稱為跨站請求偽造（見 [Cross-Site Request Forgery](/backend/knowledge-cards/cross-site-request-forgery/) 卡）。

需不需要補上檢查，依伺服器憑什麼接受要求判斷：

- **憑瀏覽器會自動附上的憑證**：需要。使用者用瀏覽器登入之後，瀏覽器可能替其他網站的網頁送出的要求附上 cookie，會不會附上依 cookie 的 `SameSite` 設定與瀏覽器而定。HTTP Basic 的帳號密碼也由瀏覽器自動附上。只有 App 登入時，使用者的瀏覽器沒有這些憑證，不會因此受到這種攻擊。
- **憑要求來自本機或內部網路**：需要，端點原本只給 App 使用時也一樣。使用者的瀏覽器也在那個網路裡，其他網站的網頁可以讓它送出要求。
- **憑程式自己寫進 `Authorization` 標頭的憑證，例如 `Bearer`**：不會因此受到這種攻擊。瀏覽器不會自動加上它，其他網站的網頁也拿不到它。

這項檢查有兩個前提：伺服器沒有用 CORS 設定允許其他網站，也沒有用 GET 修改資料。允許其他網站時，預檢會通過；GET 的要求沒有內容可以檢查。部分瀏覽器在網頁連線到本機或內部網路之前會先詢問使用者，但各瀏覽器的行為不同，不能代替伺服器的檢查。兩種附上憑證的方式怎麼選擇，在 [7.36 存取憑證在請求中怎麼帶：附上的決定由誰做](/backend/07-security-data-protection/credential-transport-in-request/)。

補上的寫法是先用以下的函式檢查標頭，不是 JSON 就回傳 `ApiError` 新增的情形，對應 415：

```rust
use axum::http::{HeaderMap, header::CONTENT_TYPE};

fn is_json(headers: &HeaderMap) -> bool {
    let value = headers.get(CONTENT_TYPE).and_then(|value| value.to_str().ok());
    let media_type = value.and_then(|value| value.split(';').next());
    media_type.is_some_and(|text| text.trim().eq_ignore_ascii_case("application/json"))
}
```

標頭可能寫成 `application/json; charset=utf-8`，所以只比對分號之前的部分，而且不分大小寫。這個函式不接受 `application/*+json`，用戶端會送出這種標示時要另外加入。處理函式要在 `body` 之前加入參數 `headers: HeaderMap`，因為讀取內容的參數只能放在最後；順序相反時，編譯器說處理函式不符合 `Handler`，沒有提到順序。加上檢查之後，`curl` 要加 `-H 'Content-Type: application/json'`，後面的測試也要在 `Request::post` 之後加 `.header("content-type", "application/json")`。

## 路徑不存在與方法不符的回應

路徑不存在與方法不符時，處理函式不會執行，`axum` 回應的 404 與 405 沒有內容。要維持同樣的格式時，在 `ApiError` 加入 `NotFound` 與 `MethodNotAllowed` 兩種情形，再於 `app` 裡指定回傳它們的函式：

```rust
Router::new()
    .route("/devices", post(register))
    .fallback(async || ApiError::NotFound)
    .method_not_allowed_fallback(async || ApiError::MethodNotAllowed)
```

`method_not_allowed_fallback` 只作用在已經加入的網址，所以要寫在全部的 `route`、`merge` 與 `nest` 之後；後兩者把另一個 `Router` 併進來。寫在前面時同樣能編譯，而 405 仍然沒有內容。

## 檢查的先後

用戶端連錯主機時，應該得到 `wrong_host`，才知道要重新設定；得到 `malformed` 時，用戶端的開發者會去檢查要求的格式，而真正的原因是連錯主機。一次解析成完整的 `struct` 時，任何一個欄位寫錯都會在比對主機之前就失敗。

範例把同一份內容解析兩次：先解析成只有 `host_id` 的 `HostOnly`，`serde` 預設略過多出來的欄位，所以其他欄位缺少、型別不符或值不認得，這時都不影響結果；比對通過之後，才解析成 `Registration`。要求的上限是 1024 位元組，多解析一次的成本很小。內容不完整、括號或逗號寫錯，或 `host_id` 缺少、不是文字時，第一次解析就失敗，得到的仍是 `malformed`。

主機的識別碼存在資料庫，而比對與寫入要放在同一個交易（見 [Transaction（交易）](/backend/knowledge-cards/transaction/) 卡）時，照範例的順序會在交易途中解析。內容只有幾個短欄位時影響很小；內容大到解析時間不能忽略時，在交易開始之前解析，把 `Result<Registration, serde_json::Error>` 傳進執行交易的函式，比對主機通過之後才用 `?` 取出 `Registration`。傳進去之前不轉成 `ApiError`，因為轉換時會記錄日誌，連錯主機的要求也會留下一筆格式錯誤。

加入新的檢查時，先後由規格決定，每一組先後各寫一項測試。只測試「每次只有一種錯誤」的要求，看不出先後；要送出同時有兩種錯誤的要求，確認得到的是哪一種。

## 日誌不記錄的內容

`serde_json` 的錯誤文字可能引用要求的內容。〈axum 內建檢查的回應格式〉的表格就有例子：`platform` 不認得的值 `secret-token` 原樣出現在訊息裡。收到文字或數字而型別不符時也一樣，會寫出收到的值。用戶端把密碼或存取憑證填進數字或列舉的欄位，而程式記錄了錯誤文字時，這些內容就會進入日誌。`JsonRejection` 與網址參數的 `PathRejection` 的文字也可能包含收到的值，同樣不要記錄，只記錄 `status()`。

範例只記錄 `classify()` 與位置。把第二個 `curl` 的 `linux` 換成 `secret-token`，伺服器印出的是：

```text
格式錯誤：Data，第 1 行第 63 個位元組
```

`classify()` 把錯誤分成幾類：`Data` 是型別或欄位不符，`Syntax` 是 JSON 的語法錯誤，`Eof` 是內容不完整。代價是只看日誌不知道是哪個欄位，要由用戶端的開發者拿同一份內容對照位置；缺少欄位時，位置只指到物件的結尾，要另外對照欄位清單。開發用戶端的期間需要更多資訊時，在自己的電腦印出完整的錯誤，不要寫進會保存的日誌。

## 不開啟連接埠的測試

`Router` 可以直接接收一個要求並回傳回應，測試不必啟動伺服器。執行 `cargo add tower@0.5 --dev --features util` 加入 `tower`，`axum` 的 `Router` 實作了這個套件的 `Service` trait。`ServiceExt` 替 `Service` 加上 `oneshot`，用來送出一個要求並等待回應，與 `tokio` 裡同名的 channel 無關。`#[tokio::test]` 讓測試函式可以寫成 `async`；`to_bytes` 讀出回應的內容，第二個引數是大小上限。以下接在 `src/main.rs` 的最後：

```rust
#[cfg(test)]
mod tests {
    use axum::body::{Body, to_bytes};
    use axum::http::Request;
    use tower::ServiceExt;

    use super::*;

    async fn send(body: &str) -> (u16, String) {
        let store = Store {
            host_id: "home".to_string(),
            revoked: vec!["old-phone".to_string()],
            ..Store::default()
        };
        let request = Request::post("/devices")
            .body(Body::from(body.to_string()))
            .unwrap();
        let response = app(store).oneshot(request).await.unwrap();
        let status = response.status().as_u16();
        let body = to_bytes(response.into_body(), 4096).await.unwrap();
        (status, String::from_utf8(body.to_vec()).unwrap())
    }

    #[tokio::test]
    async fn each_failure_has_its_own_code() {
        let too_large = " ".repeat(2000);
        for (body, status, code) in [
            (r#"{"host_id":"home","device_id":"phone","platform":"linux"}"#, 400, "malformed"),
            (r#"{"host_id":"home","device_id":"old-phone","platform":"ios"}"#, 403, "revoked"),
            (r#"{"host_id":"office","device_id":"phone","platform":"ios"}"#, 409, "wrong_host"),
            (too_large.as_str(), 413, "too_large"),
        ] {
            assert_eq!(send(body).await, (status, format!(r#"{{"error":"{code}"}}"#)));
        }
    }

    #[tokio::test]
    async fn host_is_checked_before_other_fields() {
        let response = send(r#"{"host_id":"office","platform":"linux"}"#).await;
        assert_eq!(response, (409, r#"{"error":"wrong_host"}"#.to_string()));
    }

    #[tokio::test]
    async fn valid_request_is_accepted() {
        let body = r#"{"host_id":"home","device_id":"phone","platform":"ios"}"#;
        assert_eq!(send(body).await, (201, String::new()));
    }
}
```

測試經過路由、大小上限與 `IntoResponse`，所以檢查得到完整的回應，不只是處理函式的回傳值。以下是故意改壞的實測結果：

| 改變                                                | 失敗的測試                            | 結果                                     |
| --------------------------------------------------- | ------------------------------------- | ---------------------------------------- |
| 比對主機之前就解析成 `Registration`                 | `host_is_checked_before_other_fields` | 得到 400，預期 409                       |
| 參數從 `Result<Bytes, BytesRejection>` 改成 `Bytes` | `each_failure_has_its_own_code`       | 狀態碼仍是 413，內容變成 `axum` 的純文字 |

第二種改變的狀態碼沒有錯，只比對狀態碼的測試會通過，所以測試要連內容一起比對。`oneshot` 沒有建立連線，所以測不到伺服器關閉與用戶端斷線時的行為。關閉流程的測試寫法在 [測試會結束自己行程的程式：子行程、結束碼、訊號與時間上限](/programming/rust/advanced/testing-process-exit/)，用戶端斷線對寫入的影響在 [async 伺服器的正常關閉：接收 SIGTERM、時間上限與還在執行的同步寫入](/programming/rust/advanced/async-server-shutdown/)。

## 選擇寫法的依據

- **用戶端只看狀態碼，不分辨失敗的原因**：直接用 `Json<T>`，只替自己的錯誤實作 `IntoResponse`。代價是內建檢查的失敗仍回應純文字，回應有兩種格式。
- **用戶端依錯誤碼決定下一步**：處理函式的每一個擷取器都寫成 `Result`，失敗時轉成自己的錯誤型別。讀取內容的寫成 `Result<Json<T>, JsonRejection>` 或 `Result<Bytes, BytesRejection>`；從網址取值的 `Path` 與 `Query` 失敗時同樣回應純文字，對應的錯誤型別是 `PathRejection` 與 `QueryRejection`。404 用 `fallback`、405 用 `method_not_allowed_fallback` 處理。
- **呼叫的人要知道哪個欄位寫錯，例如公開給其他開發者的 API**：在回應加入欄位名稱。`serde_json` 的錯誤沒有取得欄位名稱的方法，改用 `serde_path_to_error` 套件解析之後，型別不符或值不認得時，錯誤的 `path()` 就是欄位的位置；缺少欄位時只得到上一層的位置，要另外處理。直接回傳 `serde_json` 的文字時，用戶端可能依賴它的寫法，升級套件之後就會失效。
- **某一項檢查要先於其他欄位**：用 `Bytes` 接收，先解析需要的欄位。沒有這項需要時用 `Json<T>`，少解析一次，也保留 `Content-Type` 的檢查。
- **資料層只由這一個伺服器使用，每種錯誤也只對應一個狀態碼**：可以只用一個錯誤型別，少寫一次轉換。代價是資料層的錯誤包含 HTTP 的狀態碼。資料層開始由另一支程式使用，或同一種資料層的錯誤在不同端點要回應不同的狀態碼時，再分成兩層。
