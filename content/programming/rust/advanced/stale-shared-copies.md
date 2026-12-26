---
title: "執行緒各自持有一份清單時的過期資料：移除的項目再次出現的成因與處理方式"
date: 2026-12-26
description: "說明兩個執行緒各自保存同一份清單、只在一邊移除項目時，下一次更新為什麼讓它再次出現，用 Arc::make_mut 修改共用的清單會影響誰、怎麼記住已經移除的項目，以及只留一份、送出修改要求與記住差異各適合什麼情形"
weight: 6
tags: ["rust", "concurrency", "arc", "stale-data"]
---

一個執行緒負責更新清單，另一個執行緒負責回應查詢時，常用的做法是由擁有清單的一方在內容改變時交出一份完整的複製品，查詢的一方只讀取最新的那一份。查詢的一方自己修改了手上的複製品之後，兩邊的內容就不同。本篇用一支可以執行的程式說明移除的項目怎麼再次出現、`Arc::make_mut` 修改共用清單時的影響範圍、記住已移除項目的寫法、記住的內容什麼時候可以清除、擁有清單的一方怎麼更正，以及只留一份、送出修改要求與記住差異的選擇依據。案例取自一支磁碟監控程式。

`Arc` 與 `Mutex` 的用法在 [多個執行緒共用同一份資料：Arc 與 Mutex](/programming/rust/basic/06-threads/arc-and-mutex/)。本篇的程式沒有資料競爭：`Latest` 只在鎖定時取出或替換，取出的那一份之後不會被修改，也都能通過編譯器的檢查；錯誤出在兩份資料的內容不一致。這與把讀取和寫入分成兩次鎖定而用到舊值的情形不同，那一種只有一份資料。輸出取自 rustc 1.101.0。

## 移除的項目再次出現

以下的程式有兩份清單。`start_recorder` 建立的執行緒擁有完整的 `names`，每加入一個名稱就交出一份複製品；`Latest` 保存最近一次交出的那一份，供查詢使用。查詢時發現檔案已經被使用者刪除，就用 `forget` 把它從 `Latest` 移除：

```rust
use std::sync::mpsc::{self, Sender};
use std::sync::{Arc, Mutex};
use std::thread;

/// 查詢時使用的清單，由好幾個執行緒共用。
#[derive(Default)]
struct Latest {
    names: Arc<Vec<String>>,
}

impl Latest {
    fn update(&mut self, names: Arc<Vec<String>>) {
        self.names = names;
    }

    /// 查詢時發現檔案已經不存在。
    fn forget(&mut self, name: &str) {
        Arc::make_mut(&mut self.names).retain(|other| other != name);
    }
}

/// 擁有完整清單的執行緒。每收到一個名稱就加入清單，再交出整份清單。
fn start_recorder(latest: Arc<Mutex<Latest>>) -> Sender<(&'static str, Sender<()>)> {
    let (sender, received) = mpsc::channel::<(&str, Sender<()>)>();
    thread::spawn(move || {
        let mut names = Vec::new();
        for (name, done) in received {
            names.push(name.to_string());
            latest.lock().unwrap().update(Arc::new(names.clone()));
            done.send(()).unwrap();
        }
    });
    sender
}

fn main() {
    let latest = Arc::new(Mutex::new(Latest::default()));
    let recorder = start_recorder(Arc::clone(&latest));
    let record = |name| {
        let (done, finished) = mpsc::channel();
        recorder.send((name, done)).unwrap();
        finished.recv().unwrap();
    };

    record("a.json");
    record("b.json");
    let before = Arc::clone(&latest.lock().unwrap().names);
    latest.lock().unwrap().forget("a.json");
    println!("移除之後 {:?}", latest.lock().unwrap().names);
    println!("較早的查詢 {before:?}");

    record("c.json");
    println!("再次交出 {:?}", latest.lock().unwrap().names);
}
```

```text
移除之後 ["b.json"]
較早的查詢 ["a.json", "b.json"]
再次交出 ["a.json", "b.json", "c.json"]
```

`record` 每次附上一個 `done` 傳送端，擁有清單的執行緒更新完 `Latest` 之後用它回覆，`main` 收到回覆才繼續，輸出的順序因此固定。

`forget` 只修改了 `Latest` 裡的那一份，擁有清單的執行緒不知道 `a.json` 已經不在。它下一次交出清單時，`update` 用整份內容取代舊的，`a.json` 就再次出現。

這個錯誤不容易在手動測試時發現：移除之後立刻查詢，結果是正確的，要等到下一次更新才會出現。更新的間隔越長，看到的時間離原因越遠。

磁碟監控程式的第一版更早一步出錯：查詢時發現事件檔不存在，只回傳錯誤，沒有修改清單。畫面收到「事件不存在」之後重新取得清單，而清單仍然列出它，畫面於是再查詢一次，不停重複。修正時只加上移除還不夠：清單由負責取樣的執行緒擁有，它不知道檔案不見了，下一次因為事件有變更而交出整份清單時，移除的事件會再次出現，也就是本節的情形。所以除了移除，還要讓查詢的一方記住移除過的項目，寫法在〈記住已經移除的項目〉。

## Arc::make_mut 對其他持有者的影響

`Arc` 的內容由所有持有者共用，不能直接修改。`Arc::make_mut` 依持有者的數量決定怎麼取得可變參考：只有自己持有時，直接修改原本的內容；還有其他持有者時，先複製一份，換掉自己手上的 `Arc`，再修改新的那一份。

輸出的第二行就是後一種情形。`before` 代表一個還在進行的查詢，它在移除之前取得清單，`forget` 執行時清單有兩個持有者，所以 `make_mut` 複製了一份，`before` 仍然是原本的兩個項目。這正是需要的行為：正在產生回應的查詢，從頭到尾看到同一份內容。

`make_mut` 要求內容實作 `Clone`，複製的成本由清單的長度決定。查詢只在鎖定時執行 `Arc::clone`，取得之後就放開鎖，再慢慢產生回應，擁有清單的一方不必等待它。

## 記住已經移除的項目

查詢的一方要在每次收到新清單之後，再移除一次。以下的 `Latest` 用 `missing` 記住移除過的名稱，不需要執行緒也能看出行為，所以直接在 `main` 裡依序交出清單：

```rust
use std::collections::HashSet;
use std::sync::Arc;

#[derive(Default)]
struct Latest {
    names: Arc<Vec<String>>,
    /// 查詢時發現已經不存在的名稱。
    missing: HashSet<String>,
}

impl Latest {
    fn update(&mut self, names: Arc<Vec<String>>) {
        // 清單已經沒有的名稱不必再記住
        self.missing.retain(|name| names.contains(name));
        self.names = names;
        self.remove_missing();
    }

    fn forget(&mut self, name: &str) {
        self.missing.insert(name.to_string());
        self.remove_missing();
    }

    fn remove_missing(&mut self) {
        if !self.missing.is_empty() {
            let missing = &self.missing;
            Arc::make_mut(&mut self.names).retain(|name| !missing.contains(name));
        }
    }
}

fn list(names: &[&str]) -> Arc<Vec<String>> {
    Arc::new(names.iter().map(|name| name.to_string()).collect())
}

fn main() {
    let mut latest = Latest::default();
    latest.update(list(&["a.json", "b.json"]));
    latest.forget("a.json");
    println!("{:?}", latest.names);
    latest.update(list(&["a.json", "b.json", "c.json"]));
    println!("{:?}，記住 {:?}", latest.names, latest.missing);
    latest.update(list(&["b.json", "c.json"]));
    println!("{:?}，記住 {:?}", latest.names, latest.missing);
}
```

```text
["b.json"]
["b.json", "c.json"]，記住 {"a.json"}
["b.json", "c.json"]，記住 {}
```

閉包使用 `self.missing` 的同時，`make_mut` 正可變地借用 `self.names`。兩者是不同的欄位，所以沒有衝突；從 2021 版開始，閉包只借用用到的欄位，直接寫 `self.missing` 也能編譯。範例先寫 `let missing = &self.missing;`，是為了讓借用的範圍看得清楚。

記住的內容要有清除的條件，否則會一直增加。範例在新的清單不再包含某個名稱時清除它：擁有清單的一方自己也移除了，就不必再隱藏這個名稱。這個條件的前提是名稱不會重複使用。同一個名稱的檔案可能再次建立時，記住的內容會連新的檔案一起隱藏；要處理這種情形，改成記住「名稱與當時的版本」，或在加入新項目時另外通知。磁碟監控程式的事件編號由發生的時間組成，不會重複，所以不會誤藏新的事件；記住的內容又只隨使用者自行刪除的檔案增加，每一筆是一個編號，所以沒有清除，保留到程式結束。代價是使用者把刪除的檔案放回原處時，要重新啟動程式才會再列出。

## 擁有清單的一方更正內容的時機

查詢的結果正確之後，擁有清單的一方手上仍然是舊的內容，凡是由它計算的結果都會受影響。磁碟監控程式擁有清單的一方保存每個事件檔的大小，總量超過上限時刪除最舊的事件。使用者自行刪除的檔案仍然算在總量裡，就會提早刪掉還在的事件。

磁碟監控程式的做法是在總量超過上限、準備刪除時，先確認每個檔案是否還在，移除已經不在的，再重新計算。確認的時機放在使用之前，不需要兩個執行緒互相通知，也不必在每次更新時檢查全部的檔案。無法確認時，例如沒有權限讀取資料夾，就當作檔案還在，寧可多算，也不要把讀取失敗的檔案當成已經刪除。查詢的一方也遵守同樣的分別：只有「檔案不存在」才移除，內容讀取失敗的事件仍然列出。

## 只留一份、送出修改要求與記住差異的選擇依據

同一份資料存在兩處時，處理的方式依由誰修改、查詢是否可以等到下一次更新來選擇：

- **只留一份，兩邊用同一個 `Mutex`**：修改只有一處，不會不一致。適合資料不大、更新時鎖定的時間很短的情形。更新清單時若要在鎖定期間讀寫檔案，查詢就必須等到讀寫完成。先在鎖定之外讀完檔案、再鎖定修改，可以避免等待；修改時要以當時清單的內容為準，不能放回鎖定之前複製的那一份。
- **查詢的一方送出修改要求，由擁有清單的執行緒修改**：清單仍然只有一個擁有者，用 channel 傳送要求。代價是要等到對方處理、下一次交出清單，查詢的結果才會改變；中間這段時間仍然看得到舊的內容。適合擁有清單的執行緒很快就會處理要求的情形。
- **查詢的一方記住差異，每次收到清單時套用**：立刻生效，也不需要對方配合。代價是多一份狀態，要決定清除的條件，擁有清單的一方也要另外更正。適合更新的間隔較長，或擁有清單的一方忙於其他工作的情形。

送出修改要求與記住差異可以一起使用：記住差異讓查詢立刻正確，同時送出要求，擁有清單的一方更正之後，記住的內容就可以清除。

審查這種程式時，先找出同一份資料存在哪幾處，再逐一確認每種修改發生之後，其他幾處怎麼知道。測試也要涵蓋下一次更新：移除項目、確認它不在，讓擁有清單的一方再交出一次，然後再確認一次。
