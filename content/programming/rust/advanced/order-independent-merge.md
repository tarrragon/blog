---
title: "合併多台裝置的變更：與接收順序無關的規則和找出測試盲點的方法"
date: 2026-12-27
description: "說明逐筆比較的合併規則為什麼會隨接收順序得到不同結果、怎麼改成從全部候選決定、伺服器要保留哪幾筆，以及用所有排列測試、故意改壞程式與相反的測試資料找出測試沒有檢查到的部分"
weight: 13
tags: ["rust", "testing", "data-sync", "conflict-resolution", "ordering"]
---

同一筆資料在好幾台裝置上修改時，伺服器與每台裝置收到變更的順序可能不同，而最後的結果必須相同。本篇用一個有三種變更的例子，說明逐筆比較的結果在什麼情形下會隨接收順序改變、怎麼改成從全部的候選決定、時間相同時怎麼分出先後、需要保留哪幾筆變更，以及怎麼用所有的排列測試它。後半說明測試全部通過而規則仍然寫錯的兩種成因：一種是測試資料分不出兩種寫法（兩個欄位總是一起增加、只用到一個識別碼，或準備資料的方式一直相同），另一種是預期的結果與程式來自同一個誤解。最後說明怎麼讓合併規則只依賴傳入的參數，不讀取資料庫與網路。

比較與 `max_by_key` 的基本行為在 [比較、排序與固定格式的文字：derive(Ord) 的欄位順序、max_by_key 與 parse 接受的內容](/programming/rust/basic/02-types/ordering-and-parsing/)。衝突處理有哪些策略見 [Conflict Resolution](/backend/knowledge-cards/conflict-resolution/) 卡，以整列、欄位或多值資料為單位合併的差別在 [SQLite Local-first Sync Boundary](/backend/01-database/vendors/sqlite/local-first-sync-boundary/)。

案例取自一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，還在試作，沒有上線。本篇的規則是為了說明而簡化的，不是那支伺服器的規則。輸出取自 rustc 1.101.0，範例只使用標準函式庫。

## 逐筆比較的結果隨接收順序改變的成因

以下的規則處理一個項目的名稱與刪除。使用者可以改名，也可以刪除；程式有時會依內容自動更新名稱。規則如下：

- 時間較晚的變更勝出。
- 例外是自動更新不能恢復使用者刪除的項目，不論它的時間多晚。使用者在刪除之後又改名時，項目就恢復。

容易想到的實作是保留目前勝出的一筆，每收到新的一筆就比較一次，也就是範例裡的 `pick`。`merge` 則從全部的變更決定結果。`main` 用三筆變更的六種順序比較兩者：

```rust
#[derive(Debug, Clone, Copy, PartialEq)]
enum Action {
    /// 使用者修改名稱
    Rename(&'static str),
    /// 程式自動更新名稱
    AutoRename(&'static str),
    /// 使用者刪除
    Delete,
}

#[derive(Debug, Clone, Copy, PartialEq)]
struct Change {
    millis: u64,
    device: &'static str,
    action: Action,
}

impl Change {
    fn is_by_user(&self) -> bool {
        !matches!(self.action, Action::AutoRename(_))
    }
}

/// 只比較目前勝出的一筆與新收到的一筆。
fn pick(current: Change, new: Change) -> Change {
    match (current.action, new.action) {
        (Action::Delete, Action::AutoRename(_)) => current,
        (Action::AutoRename(_), Action::Delete) => new,
        _ if new.millis > current.millis => new,
        _ => current,
    }
}

/// 從收到的全部變更決定結果。
fn merge(changes: &[Change]) -> Option<Change> {
    let latest = |by_user_only: bool| {
        changes
            .iter()
            .copied()
            .filter(|change| !by_user_only || change.is_by_user())
            .max_by_key(|change| (change.millis, change.device))
    };
    match latest(true) {
        Some(change) if change.action == Action::Delete => Some(change),
        _ => latest(false),
    }
}

/// 清單的每一種排列。
fn orders(changes: &[Change]) -> Vec<Vec<Change>> {
    if changes.is_empty() {
        return vec![vec![]];
    }
    let mut result = vec![];
    for index in 0..changes.len() {
        let mut rest = changes.to_vec();
        let first = rest.remove(index);
        for mut order in orders(&rest) {
            order.insert(0, first);
            result.push(order);
        }
    }
    result
}

fn main() {
    let change = |millis, action| Change { millis, device: "phone", action };
    let changes = [
        change(1, Action::Delete),
        change(2, Action::Rename("購物")),
        change(3, Action::AutoRename("清單")),
    ];
    for order in orders(&changes) {
        let times: Vec<u64> = order.iter().map(|change| change.millis).collect();
        let one_by_one = order.iter().copied().reduce(pick).unwrap();
        let all = merge(&order).unwrap();
        println!("{times:?} 逐筆：{:?}，全部：{:?}", one_by_one.action, all.action);
    }
}
```

```text
[1, 2, 3] 逐筆：AutoRename("清單")，全部：AutoRename("清單")
[1, 3, 2] 逐筆：Rename("購物")，全部：AutoRename("清單")
[2, 1, 3] 逐筆：AutoRename("清單")，全部：AutoRename("清單")
[2, 3, 1] 逐筆：Delete，全部：AutoRename("清單")
[3, 1, 2] 逐筆：Rename("購物")，全部：AutoRename("清單")
[3, 2, 1] 逐筆：Delete，全部：AutoRename("清單")
```

`matches!` 檢查值是不是某一種情形，`reduce` 從第一筆開始，依序把目前的結果與下一筆交給 `pick`。中括號裡是接收的順序，數字是變更的時間。同樣的三筆變更，逐筆比較得到三種不同的結果，其中兩種順序還把項目刪除了。

成因是 `pick` 的勝負繞成一圈：刪除勝過自動更新，自動更新比改名晚，改名又比刪除晚。三者之中沒有一個勝過其他兩個，所以留下哪一個，由最後比較的是哪兩筆決定。只看任何兩筆時間不同的變更時，`pick` 的判斷都符合規則，所以用這樣的兩筆測試不會發現它。

## 從全部的候選決定結果

`merge` 先找出使用者最後做了什麼。最後是刪除，結果就是刪除；不是刪除時，才從全部的變更取最晚的一筆。這樣寫的結果只與「有哪些變更」有關，與排列無關。同一筆變更重複收到時結果也不變，網路重送不必另外處理。

`max_by_key` 的鍵是時間與裝置兩項。只用時間時，兩台裝置在同一毫秒的變更會得到相同的鍵，`max_by_key` 取清單裡的最後一筆，結果又與接收順序有關。加入裝置之後，每台收到這兩筆的裝置都選出同一筆。用名稱決定誰勝出沒有業務上的意義，作用是讓結果固定。同一台裝置也可能在同一毫秒產生兩筆，這時要替每筆變更加上同一毫秒內遞增的計數，並放進鍵裡。

這裡的時間由各裝置的時鐘產生，時鐘偏快的裝置會勝過實際上較晚的變更。混合邏輯時鐘（[Hybrid Logical Clock](/backend/knowledge-cards/hybrid-logical-clock/)）讓裝置收到較大的時間之後，產生的下一筆比它更大，所以看過那筆變更才做的修改不會輸；兩台裝置都離線時各自的修改，仍然受時鐘的誤差影響。

伺服器不必保留全部的變更。`merge` 只用到兩筆：使用者最晚的一筆，以及全部之中最晚的一筆。每次收到新的變更，用同樣的鍵分別更新這兩筆，結果與保留全部相同。只保留勝出的那一筆就不夠：先收到改名、再收到自動更新時，改名已經丟掉，之後再收到較早的刪除，就看不出使用者在刪除之後改過名稱。裝置自己也合併時，同樣要保留這兩筆，伺服器也要把兩筆都送給它。

規則的形式決定要保留幾筆：

- **結果是某一個鍵最大的那一筆，例如單純取時間最晚的**：只保留勝出的一筆，逐筆比較的結果與順序無關，前提是鍵不會相同。
- **某些種類之間另有勝負**：找出規則用到的每一個「最晚」，各保留一筆，再從它們決定結果。前提是每一個「最晚」的範圍不受其他變更影響。規則要的是「刪除之前最後的名稱」時，之後收到的刪除會改變範圍，需要的那一筆可能已經丟掉，要保留全部。
- **結果要用到每一筆，例如累計每一次增加的數量**：每一筆都要保留，並替每筆加上識別碼，重複收到的只算一次。數量只增加時，也可以改成每台裝置各自記錄累計值，每台取最大的一個再相加。

## 用所有的排列測試

順序無關是可以直接測試的性質：把同一組變更的每一種排列都執行一次，結果應該全部相同。把以下的測試接在前面的程式後面：

```rust
#[cfg(test)]
mod tests {
    use super::*;

    fn assert_same_in_any_order(changes: &[Change], expected: Change) {
        for order in orders(changes) {
            assert_eq!(merge(&order), Some(expected), "{order:?}");
        }
    }

    #[test]
    fn later_rename_restores_a_deleted_item() {
        let change = |millis, action| Change { millis, device: "phone", action };
        let auto = change(3, Action::AutoRename("清單"));
        let changes = [change(1, Action::Delete), change(2, Action::Rename("購物")), auto];
        assert_same_in_any_order(&changes, auto);
    }

    #[test]
    fn same_time_is_decided_by_device() {
        let rename = |device, name| Change { millis: 1, device, action: Action::Rename(name) };
        let changes = [rename("phone", "購物"), rename("tablet", "採買")];
        assert_same_in_any_order(&changes, changes[1]);
    }
}
```

`assert_eq!` 的第三個引數讓失敗訊息印出是哪一種順序。把鍵改成只有 `change.millis` 時，`later_rename_restores_a_deleted_item` 仍然通過，`same_time_is_decided_by_device` 失敗，訊息裡的順序是平板在前、手機在後。所以除了一般的情形，每一種「相同」也要有一組資料：時間相同、裝置相同，或整筆重複。時間與裝置都相同而內容不同的一組，會讓本篇的 `merge` 失敗，因為鍵裡還沒有〈從全部的候選決定結果〉提到的計數。

排列的數量增加得很快，3 筆是 6 種，6 筆是 720 種，10 筆就超過 360 萬種。本篇的錯誤用三筆就能重現，而筆數少時每一組都能跑完全部的排列，所以準備很多組小的資料，比排列一組大的資料有用。

## 分不出兩種寫法的測試資料：一起增加的欄位、單一的識別碼與固定的準備方式

測試資料可能讓兩種不同的寫法得到相同的結果。以下的程式取編號最大的一筆，編號由伺服器依序發出，`received` 是當時的系統時間：

```rust
#[derive(Debug, PartialEq)]
struct Entry {
    number: u64,
    received: u64,
}

fn latest(entries: &[Entry]) -> Option<&Entry> {
    entries.iter().max_by_key(|entry| entry.number)
}

fn main() {
    let usual = [
        Entry { number: 1, received: 100 },
        Entry { number: 2, received: 200 },
    ];
    let clock_moved_back = [
        Entry { number: 1, received: 100 },
        Entry { number: 2, received: 90 },
    ];
    for entries in [usual, clock_moved_back] {
        println!("{:?}", latest(&entries));
    }
}
```

輸出的兩筆編號都是 2。把 `entry.number` 誤寫成 `entry.received` 時，`usual` 的結果不變，`clock_moved_back` 變成編號 1。只用 `usual` 測試，就不會發現這個錯誤。把 `usual` 的所有排列都測試一次也一樣，因為排列只改變兩筆的先後，編號大的那一筆，接收時間仍然比較大。

試作的伺服器就發生過這種情形。開發者在完成之後故意改壞 14 處，每一處都有測試失敗。另外進行的審查把「取編號最大」改成「取接收時間最大」，當時的 16 項測試卻全部通過，因為每組資料的接收時間都隨編號增加。補上一組順序相反的資料之後，測試才分得出兩種寫法。故意改壞程式能找出哪些，取決於改壞的人想到哪些；這種檢查方法的說明在 [測試與假物件：控制外部條件、共用狀態與偶發失敗](/programming/rust/basic/05-testing/fakes-and-flaky-tests/) 的〈故意改壞程式來確認測試有用〉。

準備資料時，從規則用到的欄位往回看：規則依某個欄位決定結果，而資料裡有另一個欄位平常與它一起增加，例如編號與時間、建立時間與修改時間，就安排一組兩者方向相反的資料。這組資料在正式環境可能很少出現，例如要等系統時間往回調整才會遇到，它的用途是讓測試分得出程式用的是哪一個欄位。

測試只用到一個識別碼時，也會漏掉同一類錯誤。同一個試作的伺服器只接受註冊過的裝置，測試註冊一台、再用同一台送出要求。審查時把查詢改成「任何一台註冊過就通過」，測試仍然全部通過，因為資料庫裡唯一的一台就是送出要求的那一台。補上一項測試，先註冊一台，再由另一台沒有註冊的裝置送出要求，並確認它被拒絕，才檢查得到查詢是否比對裝置。所以規則依某個識別碼篩選時，測試至少要用到兩個識別碼：一個符合，一個不符合而其餘條件相同，並確認兩者得到不同的結果。

測試總是用同一種方式準備資料時，也會有程式沒有檢查到。同一個試作的伺服器收到一列資料時，要確認它參照的那一列存在，例如筆記所屬的資料夾；那一列可能在同一批，也可能早已在資料庫。測試總是把兩者放在同一批，故意改壞「已在資料庫」的檢查時，測試仍然通過。要檢查這種情形，資料就要分兩批送出，第二批的資料參照第一批已經寫入的。分頁的測試資料怎麼因為太整齊而漏掉錯誤，在 [逐列讀取的 SQLite 分頁：一頁結束的位置、重複的查詢參數與測試資料](/programming/rust/advanced/sqlite-paging-by-rows/)。

## 預期結果與程式出自同一個誤解的情形

測試的預期結果如果照程式目前的行為寫，程式的錯誤就會一起成為預期。依同一個試作的伺服器的規定，已刪除但沒有記錄由誰刪除的資料，視為使用者刪除。第一版把「刪除者是 `null`」當成格式錯誤，測試也寫成預期得到錯誤，所以測試一直通過。這個專案另有一份用別的語言寫的參考模型，兩邊執行同一組測試資料來互相比對（做法在 [用參考模型比對實作：隨機案例、欄位的比對與案例數的核對](/testing/05-test-design-judgment/reference-model-comparison/)）；它有同樣的錯誤，所以比對結果也看不出差別。

修正的順序是先在兩邊共用的測試資料加入這一項，看到測試失敗，再修改程式。先看到失敗，才能確定測試用這項資料檢查到那條規定。這種資料的預期結果要照規定的文字填寫，不照程式的輸出。

兩份程式各自實作，不代表理解是獨立的：由同一個人、或照同一份說明寫成時，對規定的誤解會同時出現。所以規定的每一句都要找得到對應的測試資料，並在資料旁邊註明它對應哪一句，審查的人才能逐句比對。預期結果的來源與程式不獨立時的其他情形，見 [Test Provenance（測試出處）](/testing/knowledge-cards/test-provenance/) 卡。

`null` 與「沒有這個欄位」在讀取 JSON 時怎麼分辨，在 [serde 與一行一則訊息的連線：JSON 的讀寫、缺少的欄位與長度上限](/programming/rust/basic/08-system-and-data/serde-and-socket/) 的〈分辨 null 與沒有這個欄位〉。

## 把合併規則寫成只依賴參數的函式

本篇的 `merge` 只依賴傳入的變更，不讀取時間、資料庫或網路，所以所有排列的測試在很短的時間內就能完成，也不需要假物件。規則需要知道現在的時間時，把時間當成參數傳入，結果仍然只由參數決定。

要維持這種狀態，可以把規則放進另一個套件，`Cargo.toml` 不列出資料庫與 HTTP 的套件，用到時就無法編譯，做法在 [模組與 workspace：檔案的層級、公開範圍與拆成多個套件](/programming/rust/basic/01-basics/modules-and-workspace/)。標準函式庫的時間、檔案與網路仍然可以使用，這部分要靠審查或另外的檢查。

試作的伺服器沒有拆開，改用一項測試讀取原始碼，尋找禁用的套件名稱。這項測試的第一版檢查 `::` 前面的名稱，結果誤報標準函式庫的 `fmt::Result`，也漏掉用 `use ... as ...` 換過名稱的套件，後來改成直接尋找禁用的名稱。拆成套件由編譯器檢查，不會有這兩種情形；規則的程式很少、不想增加套件時，才用測試代替。
