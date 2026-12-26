---
title: "用泛型函式包住重試：FnMut、可以重複的動作與磁碟已滿的案例"
date: 2026-12-26
description: "說明怎麼用接收閉包的泛型函式，把失敗後排除原因再試一次的步驟集中在一處，閉包為什麼要求 FnMut、什麼動作可以安全地重複，以及磁碟寫滿時釋出預留檔再寫入的案例與測試"
weight: 7
tags: ["rust", "closures", "generics", "error-handling"]
---

寫入檔案與建立 socket 檔案都可能因為磁碟已滿而失敗，排除的方法相同：釋出一些空間，再做一次。把這段步驟寫成一個接收閉包的函式，每一種寫入就不必各寫一份。本篇說明一支磁碟監控程式的做法、閉包的條件為什麼是 `FnMut`、哪些動作可以重複執行、重試失敗時該回傳哪一個錯誤、預留檔的內容與重建的時機、測試的方法，以及哪些錯誤適合這樣處理。

閉包的三種條件在 [閉包：捕捉變數、Fn 的三種條件與存進欄位](/programming/rust/basic/07-traits-and-closures/closures/)，型別參數在 [泛型：型別參數、條件與推斷](/programming/rust/basic/07-traits-and-closures/generics/)。輸出取自 rustc 1.101.0。

## 釋出預留檔再試一次

磁碟監控程式要在磁碟寫滿的時候記錄發生了什麼，而這正是無法寫入的時候。它平時先建立一個 1 MB 的預留檔，寫入得到「空間不足」時刪除它，再寫一次。以下的程式用同樣的結構，`save` 代替真正的磁碟，預留檔還在時就回傳空間不足：

```rust
use std::fs;
use std::io::{self, ErrorKind};
use std::path::{Path, PathBuf};

struct Reserve {
    path: PathBuf,
}

impl Reserve {
    /// 刪除預留檔。本來就沒有時回傳 false。
    fn release(&self) -> io::Result<bool> {
        match fs::remove_file(&self.path) {
            Ok(()) => Ok(true),
            Err(error) if error.kind() == ErrorKind::NotFound => Ok(false),
            Err(error) => Err(error),
        }
    }

    /// 執行需要磁碟空間的動作。磁碟已滿時釋出預留檔，再試一次。
    fn with<T>(&self, mut write: impl FnMut() -> io::Result<T>) -> io::Result<T> {
        let error = match write() {
            Err(error) if error.kind() == ErrorKind::StorageFull => error,
            result => return result,
        };
        if !self.release()? {
            return Err(error);
        }
        println!("磁碟已滿，釋出預留檔");
        write()
    }
}

/// 代替真正的磁碟：預留檔還在時，寫入得到空間不足。
fn save(reserve: &Path, target: &Path, text: &str) -> io::Result<usize> {
    if reserve.exists() {
        return Err(ErrorKind::StorageFull.into());
    }
    fs::write(target, text)?;
    Ok(text.len())
}

fn main() -> io::Result<()> {
    let dir = std::env::temp_dir();
    let reserve = Reserve {
        path: dir.join("reserve.bin"),
    };
    let target = dir.join("event.json");
    fs::write(&reserve.path, [0; 1000])?;

    let mut attempts = 0;
    let size = reserve.with(|| {
        attempts += 1;
        save(&reserve.path, &target, "{}")
    })?;
    println!("執行 {attempts} 次，寫入 {size} 個位元組");

    let full = reserve.with(|| Err::<(), _>(ErrorKind::StorageFull.into()));
    println!("{full:?}");
    let denied = reserve.with(|| Err::<(), _>(ErrorKind::PermissionDenied.into()));
    println!("{denied:?}");
    Ok(())
}
```

```text
磁碟已滿，釋出預留檔
執行 2 次，寫入 2 個位元組
Err(Kind(StorageFull))
Err(Kind(PermissionDenied))
```

`with` 依第一次的結果決定：成功，或失敗的原因不是空間不足時，原樣回傳；空間不足而沒有預留檔可以釋出時，回傳原本的錯誤；釋出之後再執行一次，不論結果如何都回傳。刪除預留檔本身失敗時，回傳的是刪除的錯誤，說明在〈重試失敗時回傳的錯誤〉。最後兩次呼叫時預留檔已經不在，所以都只執行一次。`Err::<(), _>` 指定成功時的型別，因為這個閉包只回傳錯誤，編譯器無法推斷 `T`。

這個寫法假設同一時間只有一個執行緒呼叫 `with`。好幾個執行緒同時得到空間不足時，只有刪除預留檔的那一個會重試，其餘看到預留檔已經不在就回傳錯誤；要讓它們都重試，就用 `Mutex` 讓整個 `with` 一次只由一個執行緒執行。

`T` 讓同一個函式用在不同的寫入。磁碟監控程式用它寫入事件檔（回傳 `()`），也用它建立 socket 檔案（回傳建立好的 socket），兩處的錯誤處理相同，成功時得到的內容不同。

## 閉包的條件：FnMut

`write` 可能執行兩次，條件寫成 `FnOnce` 時無法編譯：

```text
error[E0382]: use of moved value: `write`
note: `FnOnce` closures can only be called once
```

可以重複呼叫的條件有 `Fn` 與 `FnMut`。寫成 `Fn` 時，範例裡的 `attempts += 1` 無法編譯，因為 `Fn` 的閉包不能修改捕捉的變數。`FnMut` 接受的閉包比較多，所以需要呼叫兩次時選它。參數寫成 `mut write`，因為呼叫 `FnMut` 要可變地借用它。

呼叫的一方因此多了一個限制：閉包每次執行都要能重新開始，不能把捕捉的值交出去。以下的閉包把 `content` 移走，第二次執行時就沒有內容了，編譯器會擋下：

```rust
let content = String::from("{}");
reserve.with(|| {
    let bytes = content.into_bytes();
    fs::write(&target, bytes)
})?;
```

```text
error[E0507]: cannot move out of `content`, a captured variable in an `FnMut` closure
```

改成在閉包裡借用，例如 `fs::write(&target, content.as_bytes())`，每次執行讀取的就是同一份內容。把轉換移到閉包外面、先準備好要寫入的位元組，第二次也不必重新計算。

## 可以重複執行的動作

編譯器只能確認閉包可以呼叫兩次，不能確認做兩次的結果正確。第一次失敗時，動作可能已經完成了一部分：

- **從頭寫入整個檔案**：可以重複，第二次會蓋掉寫到一半的內容。磁碟監控程式先寫進暫存檔再改名，所以兩次都失敗時，原本的檔案仍然完整。
- **附加在檔案後面**：不能直接重複。第一次可能已經寫入前半段，第二次再寫一次，檔案裡就多出不完整的內容。重試之前要先把檔案縮短到原本的長度。
- **從讀取端取得資料再寫入**：不能直接重複，第一次讀走的內容不會再出現。先把內容讀進記憶體，或在重試之前回到開頭。
- **送出要求給另一支程式**：對方可能已經處理，只是回應沒有送達。要由雙方約定編號，讓對方認得重複的要求。

閉包涵蓋的範圍也要剛好是一個可以重新開始的動作。閉包裡依序寫入兩個檔案，第二個失敗時，重試會再寫一次第一個。

錯誤也要在閉包結束之前出現，`with` 才看得到。用 `BufWriter` 寫入時，最後一部分到釋放時才寫出，那時的錯誤會被略過，實測閉包回傳成功，沒有重試。所以閉包的最後要呼叫 `flush` 並回傳它的結果，原因在 [用 Drop 歸還資源：離開函式的路徑、不會執行的情形與歸還失敗](/programming/rust/advanced/returning-resources-with-drop/)。

## 重試失敗時回傳的錯誤

`self.release()?` 在刪除預留檔失敗時回傳刪除的錯誤，原本的「空間不足」就看不到了。磁碟監控程式就是這樣寫的，刪除失敗同樣表示沒有寫入。看錯誤的人需要知道最初的原因時，改成把刪除的錯誤另外印出來，再回傳原本的錯誤：

```rust
let is_released = self.release().unwrap_or_else(|failure| {
    eprintln!("無法刪除預留檔：{failure}");
    false
});
if !is_released {
    return Err(error);
}
```

直接用 `unwrap_or(false)` 略過時，預留檔一直無法釋出也沒有人知道。

## 預留檔的重建與內容

重試成功時，呼叫的一方得到的是一般的成功，看不出曾經失敗。所以 `with` 在釋出時要留下紀錄：預留檔已經用掉，下一次空間不足就沒有退路。磁碟監控程式在這裡寫一筆日誌，並在可用空間回到 1 GB 以上時重新建立預留檔。

磁碟監控程式的預留檔以亂數填滿，因為有些檔案系統會壓縮內容，或不替連續的 0 配置空間，刪除時就沒有空間釋出。範例填 0，是因為 `save` 只檢查檔案是否存在。檔案系統保留了快照時，刪除的檔案仍然占用空間，刪除預留檔也不一定能釋出空間。

## 不需要寫滿磁碟的測試

錯誤由閉包回傳，所以測試不必真的寫滿磁碟，傳入一個回傳 `StorageFull` 的閉包就可以。測試用到 `tempfile` 套件，先執行 `cargo add --dev tempfile@3`，加入只在測試時使用的套件。測試檢查三種行為：不是空間不足時保留預留檔，空間不足時釋出後再執行一次，沒有預留檔時只執行一次並回傳原本的錯誤：

```rust
#[test]
fn reserve_is_released_only_when_the_disk_is_full() {
    let dir = tempfile::tempdir().unwrap();
    let reserve = Reserve {
        path: dir.path().join("reserve.bin"),
    };
    fs::write(&reserve.path, [0; 1000]).unwrap();

    let denied = reserve.with(|| Err::<(), _>(ErrorKind::PermissionDenied.into()));
    assert!(denied.is_err());
    assert!(reserve.path.exists(), "不是空間不足就保留");

    let mut attempts = 0;
    let result = reserve.with(|| {
        attempts += 1;
        if reserve.path.exists() {
            return Err(ErrorKind::StorageFull.into());
        }
        Ok(())
    });
    assert!(result.is_ok());
    assert_eq!(attempts, 2);

    let mut attempts = 0;
    let full = reserve.with(|| {
        attempts += 1;
        Err::<(), _>(ErrorKind::StorageFull.into())
    });
    assert_eq!(full.unwrap_err().kind(), ErrorKind::StorageFull);
    assert_eq!(attempts, 1);
}
```

`tempfile` 套件建立測試用的資料夾，並在結束時刪除。`attempts` 是一般的變數，閉包直接修改它，這也是參數寫成 `FnMut` 而不是 `Fn` 的好處；閉包在最後一次使用之後就不再借用它，所以後面可以讀取。

## 適合重試的錯誤

重試要同時符合兩個條件：動作可以重複執行，依據在〈可以重複執行的動作〉；失敗的原因在兩次之間會改變，依以下的情形判斷：

- **程式自己能排除原因**，例如釋出空間、建立缺少的資料夾、重新取得過期的憑證：排除之後試一次。同樣的錯誤再出現一次，表示排除沒有效果，繼續重試結果相同。
- **原因會自己消失**，例如網路暫時中斷、資料庫被另一個寫入占用：等一段時間再試，每次等待的時間加長，並限制總時間，說明在 [Exponential Backoff](/backend/knowledge-cards/exponential-backoff/) 卡。寫法與本篇相同，差別是迴圈與等待。資料庫套件有自己的錯誤型別，所以錯誤也要寫成型別參數，例如 `impl FnMut() -> Result<T, E>`，再傳入一個判斷要不要重試的閉包。
- **原因不會改變**，例如沒有權限、格式錯誤：不重試，直接回傳。

所以判斷的條件寫成特定的 `ErrorKind`，不寫成「任何錯誤都再試一次」。同一種原因也可能對應好幾種錯誤：磁碟寫滿是 `StorageFull`，超過使用者的配額是 `QuotaExceeded`，預留檔與要寫入的檔案算在同一份配額裡時，刪除預留檔能讓用量降回配額以內，`QuotaExceeded` 才適合用同樣的方法處理。
