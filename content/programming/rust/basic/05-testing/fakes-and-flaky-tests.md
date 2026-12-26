---
title: "測試與假物件：控制外部條件、共用狀態與偶發失敗"
date: 2026-12-25
description: "說明 Rust 的測試怎麼控制時間與磁碟這類外部條件、平行執行的測試為什麼會互相影響，以及怎麼確認測試真的有用，並用一支磁碟監控程式的案例說明偶發失敗的成因、驗證修正的方法與假物件測不到的情形"
weight: 1
tags: ["rust", "testing", "test-double", "dart"]
---

程式的結果取決於時間、磁碟或另一個程式時，測試要能指定這些條件。本篇說明用 trait 把外部資料換成假物件（test double，測試時代替真實對象的實作，站上其他文章寫作「測試替身」）、把時間當成參數傳入、`cargo test` 平行執行測試時共用狀態造成的偶發失敗、一組伺服器測試因執行緒的先後順序與共用狀態而偶發失敗的案例、另一支程式因等待鎖的先後而偶發失敗的例子、一項寫入量測試的案例（其他測試同時寫檔案時數值太多，資料由別的程式寫出時數值太少，以及刻意製造少見的失敗、由失敗率與執行次數判斷修正是否有效）、故意改壞程式來確認測試有用、假物件測不到的情形，以及依外部條件的性質選擇測試方式的依據。案例取自一支磁碟監控程式，對照的對象是 Dart 的測試。測試寫在哪裡、怎麼執行，在 [Cargo 與專案結構：建立、執行、測試與加入套件](/programming/rust/basic/01-basics/cargo-project/)。

`mockall` 這類自動產生假物件的套件，以及非同步程式的測試，不在本篇範圍。標明取自磁碟監控程式的片段以外，範例都可以整段貼進 `src/main.rs`，再用 `cargo test` 執行。輸出取自 rustc 1.101.0，只節錄正文用到的部分。

## 把外部條件換成假物件

要測試的程式如下：可用空間低於上限時發出提醒，同樣的提醒一小時內不重複。直接讀取真實的磁碟與時鐘時，測試要先把磁碟寫滿，再等一小時。把這兩項條件改成從外面傳入，測試就能自己指定：

```rust
use std::time::Duration;

struct Moment {
    uptime: Duration,
}

trait DiskReader {
    fn available_bytes(&self) -> u64;
}

struct LowSpaceAlert {
    limit: u64,
    last_sent: Option<Duration>,
}

const REPEAT_AFTER: Duration = Duration::from_secs(3600);

impl LowSpaceAlert {
    fn new(limit: u64) -> Self {
        Self {
            limit,
            last_sent: None,
        }
    }

    fn check(&mut self, disk: &impl DiskReader, now: Moment) -> bool {
        if disk.available_bytes() >= self.limit {
            return false;
        }
        let is_due = match self.last_sent {
            None => true,
            Some(last_sent) => now.uptime - last_sent >= REPEAT_AFTER,
        };
        if is_due {
            self.last_sent = Some(now.uptime);
        }
        is_due
    }
}

struct SystemDisk;

impl DiskReader for SystemDisk {
    fn available_bytes(&self) -> u64 {
        500
    }
}

fn main() {
    let mut alert = LowSpaceAlert::new(1000);
    let now = Moment {
        uptime: Duration::from_secs(0),
    };
    println!("{}", alert.check(&SystemDisk, now));
}

#[cfg(test)]
mod tests {
    use super::*;

    struct FakeDisk {
        available: u64,
    }

    impl DiskReader for FakeDisk {
        fn available_bytes(&self) -> u64 {
            self.available
        }
    }

    fn at(seconds: u64) -> Moment {
        Moment {
            uptime: Duration::from_secs(seconds),
        }
    }

    #[test]
    fn repeats_only_after_one_hour() {
        let mut alert = LowSpaceAlert::new(1000);
        let disk = FakeDisk { available: 999 };

        assert!(alert.check(&disk, at(0)));
        assert!(!alert.check(&disk, at(3599)));
        assert!(alert.check(&disk, at(3600)));
    }

    #[test]
    fn stays_quiet_when_space_is_enough() {
        let mut alert = LowSpaceAlert::new(1000);
        let disk = FakeDisk { available: 1000 };

        assert!(!alert.check(&disk, at(0)));
    }
}
```

```text
running 2 tests
test tests::stays_quiet_when_space_is_enough ... ok
test tests::repeats_only_after_one_hour ... ok
```

`Duration` 表示一段時間的長度，`uptime` 是程式啟動之後的運作時間，`const` 宣告編譯時就固定的值。`last_sent` 的型別是 `Option<Duration>`，還沒有發送過時是 `None`，用法在 [Option 與 let else：取值、預設值與提早離開](/programming/rust/basic/04-absence-and-failure/option-let-else/)。trait 是一組由型別各自實作的方法：`DiskReader` 宣告一個回傳可用空間的方法，`SystemDisk` 代表真實的磁碟（這裡為了簡短直接回傳固定的數字），測試裡的 `FakeDisk` 則回傳測試指定的數字。`check` 的參數寫成 `&impl DiskReader`，表示接受任何實作了它的型別，所以同一段判斷可以搭配真的或假的磁碟；假物件要存進欄位時的寫法，在 [trait：讓不同的型別提供相同的方法](/programming/rust/basic/07-traits-and-closures/traits/)。`assert!` 在條件不成立時讓測試失敗。

做法與 Dart 相同：宣告一個抽象類別，測試時傳入自己寫的實作。照 [Test Double Taxonomy（Fowler 分類）](/testing/knowledge-cards/test-double-taxonomy/) 的分法，`FakeDisk` 只回傳指定的數字，屬於 stub；本篇把各種代替的實作都稱為假物件。

## 把時間當成參數傳入

`check` 不自己讀取時鐘，由呼叫的人傳入目前的時間，所以測試把 `at(3599)` 換成 `at(3600)`，就等於經過了一秒。Dart 常用 `package:clock` 或 `fake_async` 替換時間，直接當成參數傳入不需要套件，代價是每一層函式都要多一個參數。

磁碟監控程式也這樣做。上一節的 `Moment` 是簡化過的，這支程式的 `Moment` 有兩個時間：

```rust
/// 同一時刻的兩種時間：`at` 用於記錄與顯示，`uptime` 用於計算經過多久。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Moment {
    pub at: Timestamp,
    pub uptime: Duration,
}
```

分成兩個，是因為使用者可能調整電腦的時鐘，用顯示的時間計算經過多久會出錯。產生 `Moment` 的位置只有一個，判斷事件的程式都使用傳入的 `Moment`，不自己讀取時鐘。

可用空間在 60 秒內減少 500 MB 以上時，磁碟監控程式記錄一個「突然減少」事件，內容包括開始與結束的時間、結束的原因，每個事件寫成一個檔案。以下的測試檢查一件在真實環境難以重現的事：電腦睡眠八小時，醒來後第一次取樣時，可用空間比睡眠之前少了 3 GB。無法得知這 3 GB 是在八小時裡的什麼時候減少的，所以不能算成突然減少：

```rust
let mut monitor = TestMonitor::start(20 * GB);
monitor.cause_sudden_event();
let before_sleep = monitor.now.at;
monitor.sleep(Duration::from_secs(8 * 3600));
monitor.consume(3 * GB);
monitor.run_seconds(6);

let files = monitor.event_files();
assert_eq!(files.len(), 1);
assert_eq!(files[0].event.end_reason, Some(EndReason::Interrupted));
assert!(files[0].event.ended_at.unwrap() <= before_sleep);
```

`TestMonitor` 是測試用的輔助型別，`sleep` 只是把 `at` 的數字加上八小時，`consume` 把假的可用空間減少 3 GB，`run_seconds` 讓時間逐秒前進並取樣。`cause_sudden_event` 先製造一次突然減少，讓一個事件處於進行中。睡眠之後 `files.len()` 是 1，表示睡眠前後相差的 3 GB 沒有另外產生事件；原本的事件以 `Interrupted`（中斷）結束，結束時間不晚於開始睡眠的時間。

假的時間要照真實時間的方式前進，測試的結果才可信。這支程式的 `uptime` 取自標準函式庫的 `Instant`，在 macOS 上，電腦睡眠時它不會前進，所以程式判斷睡眠的依據是兩次取樣的 `at` 相隔太久。這個測試的第一版沒有 `sleep`，而是用 `advance` 把 `at` 與 `uptime` 都加上八小時；當時的程式用 `at` 判斷，結果是對的，但之後如果有人改用 `uptime` 判斷，測試仍然會通過，在真實的 Mac 上卻偵測不到睡眠。修正之後，兩個方法分別代表電腦醒著與睡眠：

```rust
/// 電腦醒著經過一段時間。
pub fn advance(&mut self, by: Duration) {
    self.now.uptime += by;
    self.sleep(by);
}

/// 電腦睡眠一段時間。只有 `at` 前進，因為 macOS 的 `uptime` 不含睡眠時間。
pub fn sleep(&mut self, by: Duration) {
    let millis = self.now.at.unix_millis() + i64::try_from(by.as_millis()).unwrap();
    self.now.at = Timestamp::from_unix_millis(millis);
}
```

磁碟監控程式的開發者把判斷故意改成使用 `uptime`，用 `sleep` 的測試失敗，用 `advance` 的第一版仍然通過，確認了新的寫法能發現這種錯誤。這項檢查沒有讓電腦實際睡眠；`Instant` 是否包含睡眠時間依作業系統而不同，標準函式庫的文件沒有保證。

這支程式的測試只替換系統資料、提醒與時間，事件檔與連線用的都是真的，放在暫存資料夾裡。

## 平行執行的測試與共用狀態

`cargo test` 把 `src` 裡的測試編成執行檔，`main.rs` 與 `lib.rs` 都有時各一個；`tests/` 底下每個檔案也各編成一個。這些執行檔一個接一個執行。同一個執行檔裡的測試預設由好幾條執行緒同時執行，共用同一份記憶體，所以會互相影響。以下用一個整個程式共用的計數器示範：

```rust
use std::sync::atomic::{AtomicU32, Ordering};

static NEXT_ID: AtomicU32 = AtomicU32::new(1);

fn next_id() -> u32 {
    NEXT_ID.fetch_add(1, Ordering::Relaxed)
}

fn main() {
    println!("{}", next_id());
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn first_id_is_one() {
        assert_eq!(next_id(), 1);
    }

    #[test]
    fn ids_increase() {
        let first = next_id();
        assert!(next_id() > first);
    }
}
```

`static` 宣告整個程式共用的值，`AtomicU32` 是可以讓好幾條執行緒同時修改的整數，`fetch_add` 加上 1 並回傳加之前的數字；`Ordering::Relaxed` 只要求每次加法都完整計入，不要求與其他資料之間的先後。這兩個測試有時都通過，有時得到下面的結果：

```text
running 2 tests
test tests::ids_increase ... ok
test tests::first_id_is_one ... FAILED

---- tests::first_id_is_one stdout ----
assertion `left == right` failed
  left: 2
 right: 1
```

`first_id_is_one` 要取到 1 才會通過，而這只在它比 `ids_increase` 先取號時成立；取到的數字也可能是 3，依當時的先後而定。失敗時重新執行一次可能就會通過，但成因還在。分辨的方法是只執行這一個測試：`cargo test first_id_is_one` 重複很多次都通過，與其他測試一起執行時才失敗，成因就很可能是共用的狀態。這個例子的修法是不共用：把計數器放進 `struct`，每個測試建立自己的一份。

Dart 的測試較少遇到這種情形，因為每個測試檔在各自的 isolate 執行，記憶體不共用，同一個檔案裡的測試則依序執行。

## 案例：伺服器測試偶發失敗的成因與修正

磁碟監控程式的伺服器測試有時通過、有時失敗。重複執行同一組測試 1,000 次，有 46 次失敗。成因是執行緒的先後順序與共用狀態，都在測試本身，正式的程式沒有錯。以下分開說明。

### 測試與伺服器的先後順序不固定

測試與伺服器在不同的執行緒執行。這個測試檢查伺服器拒絕連線的情形，在建立連線之後替連線設定讀取的時間上限：

```rust
fn connect(dir: &TempDir) -> UnixStream {
    let stream = UnixStream::connect(dir.path().join("monitor.sock")).unwrap();
    stream.set_read_timeout(Some(WAIT)).unwrap();
    stream
}
```

`TempDir` 是測試結束時自動刪除的暫存資料夾，`WAIT` 是測試自訂的等待上限。伺服器拒絕連線時會關閉它。測試先設定完成，就會通過；伺服器先關閉，macOS 的 `set_read_timeout` 就回傳種類是 `InvalidInput` 的錯誤，`unwrap` 讓測試失敗。修正的方式是只接受這一種錯誤，並確認連線真的已經關閉，其他錯誤照樣讓測試失敗。確認的方法是讀取連線，讀到 0 個位元組代表已經到結尾；讀取需要可變的變數，所以宣告改成 `let mut stream`：

```rust
let mut stream = UnixStream::connect(dir.path().join("monitor.sock")).unwrap();
match stream.set_read_timeout(Some(WAIT)) {
    Err(error) if error.kind() == io::ErrorKind::InvalidInput => {
        assert_eq!(stream.read(&mut [0]).unwrap(), 0, "連線應該已經關閉");
    }
    result => result.unwrap(),
}
```

`&mut [0]` 是一個位元組的暫存空間，用來存放讀到的內容。最後一個比對分支把其餘的結果放進 `result`：成功時繼續，其他錯誤由 `unwrap` 讓測試失敗。

### 日誌的設定由整個程式共用

另一個測試的成因與計數器的例子同類。它要檢查程式寫了哪些日誌，只替自己的執行緒設定了日誌的去處；而日誌套件在每個寫日誌的位置第一次執行時，會查詢當時那條執行緒有沒有接收端，記下結果給整個程式使用，到有新的接收端設定時才重新查詢。這個測試設定好接收端之後，如果由別的測試的執行緒第一次執行到那個位置，記下的就是沒有接收端，這個測試便收不到日誌。修正的方式是讓這個測試在另外啟動的程式裡單獨執行。同一支程式的另一個測試之後也因為這個成因失敗，用固定順序重現它的方法與單獨執行的寫法，在 [測試有時收不到日誌：tracing 的接收端與全程式的快取](/programming/rust/basic/05-testing/log-capture/)。

### 確認偶發失敗已經修好

兩個成因都修正之後，同樣執行 1,000 次都通過。失敗率約 5% 時，每次有 95% 的機會通過，連續 10 次都通過的機會是 0.95 的 10 次方，大約六成，所以執行幾次都沒有失敗，不足以證明已經修好；要先找出是哪兩件事的先後不固定，再確認修改之後，測試結果不再受這個先後順序影響。由測試自己決定先後的寫法，在 [用 let _ 略過錯誤的條件：中斷連線失效的案例與控制先後的測試](/programming/rust/advanced/ignored-errors/)。偶發失敗（flaky test）的其他成因與診斷步驟，在 [Flaky test 根因分類](/testing/05-test-design-judgment/flaky-test-root-cause/)。

### 另一支程式的例子：等待同一個鎖的先後

等待同一個鎖的先後也不固定，這個例子來自另一支程式：一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，還在試作。它的一項測試不等前一個交易完成就送出下一個，而預期的結果依賴交易照送出的先後完成。整個測試檔執行 60 次，失敗 1 次。開發者推測成因是等待同一個 `Mutex` 的交易，取得鎖的順序不等於送出的順序；標準函式庫的文件沒有保證這個順序。另外寫一支小程式，讓兩條執行緒相隔 0.3 毫秒開始等待同一個 `Mutex`，3,000 次裡有 1 次由後開始的先取得，所以這種情形確實會發生。

測試改成等前一個交易完成再送出下一個，之後執行 100 次都沒有失敗。失敗率若仍是六十分之一，全部通過的機會是 59/60 的 100 次方，約兩成，不足以證明修正有效。能支持修正的是先後已經由測試決定，不再依賴取得鎖的順序。

## 案例：寫入量測試的數值有時太多、有時太少

磁碟監控程式會讀取 macOS 記錄的寫入量，也就是每個執行中的程式寫進磁碟多少資料。這項功能的測試寫入一個 20 MB（20,000,000 個位元組）的檔案，呼叫 `sync_all` 等資料寫進磁碟，再確認測試程式自己增加的寫入量不低於 20 MB，也不到 22 MB（22,000,000 個位元組）。這項測試會偶發失敗，成因在測試本身，正式的程式沒有錯。失敗時的數值有時超過上限，例如 22,020,096 個位元組；有一次低於下限，是 18,014,208 個位元組。

### 數值太多與太少的成因

macOS 以整個執行中的程式計算寫入量，而同一個執行檔裡的測試會同時執行，所以其他測試寫的檔案也會算進來，數值因此超過上限。這個成因是共用的狀態：同一個執行檔裡的測試共用一個寫入量。修正的方式是讓這項測試在另外啟動的程式裡單獨執行，與〈日誌的設定由整個程式共用〉的測試相同。

其他測試只會讓數值變大，所以低於下限的那一次另有成因。寫入檔案的資料通常先留在記憶體，測試呼叫 `sync_all` 時才由測試程式寫進磁碟；而 macOS 的 `sync` 指令會要求系統寫出所有還留在記憶體的資料。開發者據此推測：別的程式在測試呼叫 `sync_all` 之前執行了 `sync`，測試的一部分資料由那個程式寫出，就沒有算在測試程式的寫入量裡。

從失敗的次數看得出測試多常失敗，從失敗的數值才看得出量到的寫入量是太多還是太少。只記錄次數時，即使已經修正數值太多的成因，測試仍會因為數值太少而失敗，看起來像是修正無效。

### 刻意製造少見的失敗來驗證修正

修正時沒有放寬上下限：要容納那次失敗，下限得降到 18 MB，程式少算 2 MB 也會通過；其他測試寫入的量則沒有固定的上限。針對資料留在記憶體的修正，是讓測試的資料一寫入就進磁碟，不留給別的程式寫出。開發者用了兩個設定：

- **關閉資料快取**：對檔案設定 macOS 的 `F_NOCACHE`，讓寫入的資料不先留在記憶體。
- **補足檔案大小**：把檔案大小補成記憶體分頁的倍數，因為大小不是倍數時，只關閉資料快取仍可能有資料留在記憶體。記憶體分頁（memory page）是作業系統管理記憶體的單位，這個測試以 16 KB（16,384 個位元組）計算，20,000,000 不是它的倍數。

開發者完成單獨執行、關閉資料快取與補足檔案大小之後，重複執行同一組測試 200 次，全部通過；三項都還沒做時，同樣的 200 次有 1 次失敗。從這兩個結果看不出失敗率是否降低：即使失敗率仍是 0.5%，連續 200 次都通過的機會也有 0.995 的 200 次方，大約 37%。

所以開發者改成刻意製造推測的情形：一邊不斷執行 `sync`，一邊重複這項寫入量測試。下表的每一列都在這個條件下執行：

| 測試的寫法                             | 執行次數 | 失敗次數 |
| -------------------------------------- | -------- | -------- |
| 只有單獨執行                           | 100      | 4        |
| 單獨執行，並關閉資料快取               | 100      | 8        |
| 單獨執行，關閉資料快取，並補足檔案大小 | 200      | 0        |

表中失敗的數值都是 16,777,216 個位元組，比檔案少了約 3.2 MB。這個值與原本那次的 18,014,208 不同，成因沒有查明；兩者都低於檔案大小，與「資料由別的程式寫出」的推測相符。

同樣是 200 次都通過，這一次可以當成證據，因為不斷執行 `sync` 時，只有單獨執行的測試有 4% 的失敗率，比原本的 0.5% 高得多：失敗率若仍是 4%，連續 200 次都通過的機會是 0.96 的 200 次方，大約 0.03%。不過 4% 只由 4 次失敗估計，實際的失敗率可能低到約 1%，那時全部通過的機會仍有一成左右，所以還需要執行次數更多的結果。

開發者另外寫了一支小程式，做同樣的寫入與量測，同樣一邊執行 `sync`，每種寫法重複 400 次：兩個設定都沒有時，42 次的寫入量少於檔案大小；只補足檔案大小時 33 次，只關閉資料快取時 45 次，兩個都有時 0 次。這組結果的失敗次數夠多，看得出兩個設定要一起使用；表中只關閉資料快取的測試比只有單獨執行的多失敗 4 次，在各執行 100 次時可能只是巧合，不表示關閉資料快取更糟。

這些結果只涵蓋不斷執行 `sync` 時的失敗，原本那次的 18,014,208 是否也由別的程式的 `sync` 造成，仍然是推測。數值太多的成因不靠這些結果判斷：測試單獨執行時，同一個程式裡沒有其他測試在寫檔案。

兩個設定要一起使用的原因也是推測。檔案大小不是記憶體分頁的倍數時，檔案結尾的一段資料很可能仍留在記憶體，等呼叫 `sync_all` 才寫出；表中少掉的約 3.2 MB 遠大於一個記憶體分頁，所以留下的不只是不足一個分頁的零頭。這個說明從結果推得，沒有查證系統的原始碼。

### 由失敗率與執行次數判斷修正是否有效

全部通過能不能當成證據，依據是失敗率沒有改變時仍然全部通過的機會，算法是「1 減去失敗率」的執行次數次方。這個機會有 37% 時，全部通過說明不了什麼；低於 5%（統計檢定常用的界線）時可以支持修正有效，越低越有力。這個算法有兩個前提：

- **修正前後在相同的條件下執行**：例如只在跨過午夜時出現的失敗，白天重複再多次也不會出現，全部通過與修正無關。
- **失敗率由足夠多次失敗估計**：只看過一兩次失敗時，實際的失敗率可能低得多，範圍的算法見 [Binomial proportion confidence interval（二項比例信賴區間）](/llm/knowledge-cards/binomial-proportion-confidence-interval/) 卡。

失敗很少發生時，找出讓它更常發生的條件，用同樣的次數就能得到更有力的證據。製造出來的失敗要與原本的失敗核對訊息或數值；兩者不同時，驗證的可能是另一種失敗。

## 故意改壞程式來確認測試有用

測試通過有兩種可能：程式正確，或測試沒有檢查到該檢查的事。分辨的方法是故意改壞程式，看測試會不會失敗；這種做法見 [Mutation Testing（突變測試）](/testing/knowledge-cards/mutation-testing/) 卡，也有工具能自動產生改動。把提醒範例的 `>= REPEAT_AFTER` 改成 `> REPEAT_AFTER`：

```text
test tests::stays_quiet_when_space_is_enough ... ok
test tests::repeats_only_after_one_hour ... FAILED

---- tests::repeats_only_after_one_hour stdout ----
assertion failed: alert.check(&disk, at(3600))
```

測試檢查了剛好 3600 秒的情形，所以抓得到這項改變；如果只檢查 0 秒與 7200 秒，兩種寫法都會通過。判斷條件有明確的界線時，界線的兩側各檢查一次，這類改變才會被發現。

改壞之後沒有測試失敗，代表測試沒有涵蓋那裡，或那項改變本來就不影響行為。磁碟監控程式有一處屬於不影響行為的改變：把一個計數的起始值從 0 改掉，沒有任何測試失敗，查證之後發現它在使用之前一定會歸零。這種不影響行為的改變稱為等價突變，不必為它補測試。

修正偶發失敗之後也需要這項檢查，因為修改可能讓測試永遠通過。寫入量測試修正之後，故意改成寫入 19 MB 或 22 MB 的檔案，測試都會失敗。

## 假物件測不到的情形

假物件只會照寫測試的人想到的方式運作。有一次在真實的磁碟上寫入一個 560 MB 的檔案，檢查磁碟監控程式的統計：總寫入量正確，資料夾的統計卻只有約 0.8 MB。當時使用假物件的測試全部通過。程式每隔一段時間讀取有變動的檔案，一次最多讀取最新的 5,000 個；很可能的成因是，大檔案寫完之後又出現大量小檔案，占滿了這 5,000 個，大檔案因此沒有讀到。當時的紀錄已經刪除，無法完全確定。沒有人想到這種情形，所以假物件也沒有模擬。

找出這個可能的成因之後，用假物件就能重現它：

```rust
monitor.create_file("/data/big/file", 700 * MB);
monitor.consume(700 * MB);
monitor.run_seconds(1);
for round in 0..5 {
    for n in 0..5_000 {
        monitor.create_file(&format!("/data/small/{round}-{n}"), 4_096);
    }
    monitor.run_seconds(1);
}
```

這個測試在修正之前會失敗，修正之後通過，之後的修改若讓大檔案再次漏掉，它也會失敗。使用真實環境的測試與使用假物件的測試因此各有用途：前者找出沒有想到的情形，後者讓已經知道的情形可以快速、重複地檢查。

## 依外部條件的性質選擇測試方式

難以安排的條件換成假的，容易準備的用真的，會互相影響的要分開，進度不固定的要等待：

- **時間、睡眠、系統拒絕要求這類難以安排的條件**：由參數或假物件指定。
- **檔案**：用暫存資料夾裡的真實檔案。準備的成本低，而且權限、檔名這些行為與正式執行時相同。
- **同一個程式裡共用的狀態**：讓每個測試建立自己的一份。無法分開時，讓那個測試在另外的程式裡執行，例如單獨放進 `tests/` 底下的一個檔案（只能測試公開的函式），或用 `cargo test -- --test-threads=1` 讓測試依序執行；後一種做法也會讓其他測試變慢，而且測試仍然共用同一份狀態，前一個測試留下的內容會影響後一個。
- **會被別的程式改變的量測結果**：讓測試在另外的程式裡單獨執行也避不開，要讓測試的動作不留下別的程式能介入的機會。寫入量測試讓資料一寫入就進磁碟，別的程式執行 `sync` 時就沒有測試的資料可以寫出。
- **另一個執行緒或程式的進度**：等待它回報完成，並設一個遠大於正常所需的上限。固定等一段時間再檢查時，電腦忙碌就可能失敗；沒有上限時，它一直不回報，測試就不會結束。上限的寫法在 [用 channel 在執行緒之間傳送資料：mpsc、接收結束的條件與等待上限](/programming/rust/basic/06-threads/channel/)。

假物件的行為要與真實的一致，測試才有意義。真實的磁碟可能讀取失敗，而假的只會回傳數字時，讀取失敗的處理就從來沒有測試過。本篇的 `DiskReader` 為了簡短只回傳 `u64`；真的讀取磁碟時，方法要回傳 `io::Result<u64>`，測試才能指定讀取失敗。磁碟監控程式的取樣方法就回傳 `Result`，測試也能指定假物件回傳哪一種錯誤。假物件與真實對象的差異在測試裡看不到，這種情形見 [Mock Masking（Mock 遮蔽）](/testing/knowledge-cards/mock-masking/) 卡。`Result` 的用法在 [Result 與 ?：錯誤的傳遞與分類](/programming/rust/basic/04-absence-and-failure/result-question-mark/)。
