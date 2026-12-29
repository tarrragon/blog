---
title: "用參考模型比對實作：隨機案例、欄位的比對與案例數的核對"
date: 2026-12-27
description: "說明怎麼用另一份簡單的實作當參考模型，產生隨機的操作並逐筆比對兩邊的結果；涵蓋時間當成參數的前提、沒有走到的情形與不完整的案例怎麼發現、比對程式要檢查的內容，以及出現差異時怎麼判斷哪一邊錯"
weight: 8
tags: ["testing", "test-oracle", "property-based-testing", "differential-testing", "test-design"]
---

一份邏輯的規則很多、互相影響時，人工寫下每個輸入該有的結果很慢，也只涵蓋想得到的組合。另一種做法是照規格另外寫一份簡單的實作，稱為參考模型（reference model），再產生大量隨機的操作交給兩邊執行，逐筆比對結果。把同樣的輸入交給兩份實作並比對，稱為差異測試（differential testing）。本篇用一份可以執行的範例說明：參考模型與被測的實作怎麼分工、時間為什麼要當成參數、怎麼產生案例並逐筆比對、怎麼發現沒有走到的情形與不完整的案例、比對程式要檢查哪些內容與怎麼測試它、出現差異時怎麼判斷哪一邊錯、什麼情況適合使用，以及案例數怎麼依執行的時機分配。

參考模型屬於 [Test Oracle](/testing/knowledge-cards/test-oracle/) 卡列的「參照實作」：那一類也包含舊版本，本篇的參考模型專指照規格另外寫、只求簡單的一份。用框架產生隨機輸入並縮短失敗案例的做法，見 [Property-Based Testing（性質式測試）](/testing/knowledge-cards/property-based-testing/) 卡。算不出預期結果、也寫不出參考模型時改用什麼判斷標準，在 [測試判斷標準的形態：逐例斷言、不變量、變形關係，以及要由人觀察結果才判得了的探究](/testing/06-agent-authored-code/oracle-beyond-examples/)。

案例取自一個單人使用的伺服器，它讓同一個人的幾台裝置保持相同的資料，仍在試作，還沒有上線。它的核心用 Rust 寫成，參考模型用 Dart 寫成。範例是另外寫的，兩邊都用 Python，方便在同一台電腦執行；輸出取自 Python 3.15。

## 參考模型與被測實作的分工

參考模型只求容易與規格逐條對照，不考慮速度、儲存與連線。範例的規格如下：改名時名稱不能只有空白；項目不存在時，改名會建立它；改名成功時回傳存下的名稱與更新時間；已刪除的項目不能改名；名稱空白與已刪除同時成立時，回報名稱空白；刪除不存在的項目會被拒絕；重複刪除時成功，並回傳第一次刪除的時間。把模型存成 `rules.py`：

```python
class Model:
    def __init__(self):
        self.items = {}

    def apply(self, op, now):
        item = self.items.get(op["id"])
        if op["kind"] == "rename":
            if op["name"].strip() == "":
                return {"status": "rejected", "reason": "empty_name"}
            if item and item["deleted_at"] is not None:
                return {"status": "rejected", "reason": "deleted"}
            self.items[op["id"]] = {"name": op["name"], "deleted_at": None}
            return {"status": "ok", "name": self.items[op["id"]]["name"], "updated_at": now}
        if item is None:
            return {"status": "rejected", "reason": "not_found"}
        if item["deleted_at"] is None:
            item["deleted_at"] = now
        return {"status": "ok", "deleted_at": item["deleted_at"]}
```

被測的實作存成 `app.py`。它的資料結構與模型不同，代表為了效率或儲存而改變的寫法：

```python
class App:
    def __init__(self):
        self.names, self.deleted = {}, {}

    def handle(self, op, now):
        key = op["id"]
        if op["kind"] == "delete":
            if key not in self.names:
                return {"status": "rejected", "reason": "not_found"}
            return {"status": "ok", "deleted_at": self.deleted.setdefault(key, now)}
        if not op["name"].strip():
            return {"status": "rejected", "reason": "empty_name"}
        if key in self.deleted:
            return {"status": "rejected", "reason": "deleted"}
        self.names[key] = op["name"]
        return {"status": "ok", "name": self.names[key], "updated_at": now}
```

兩邊的「現在時間」都由參數 `now` 傳入，不自己讀取系統時鐘。自己讀取時，兩邊執行的時刻不同，回傳的時間就不同，帶有時間的每一筆都可能被判成差異。要避免誤判就只好不比對時間欄位，而重複刪除該回傳哪個時間正是要檢查的規則。隨機產生的識別碼也一樣，由產生端產生之後寫進案例，兩邊都從外面傳入。讓兩邊各自用同一個亂數種子（seed）產生並不可靠：不同語言或不同版本的亂數函式庫，同一個 seed 會得到不同的數列。

模型要獨立寫成。照著實作的程式碼翻譯出來的模型會帶著同樣的錯誤，兩邊一起錯就看不出差異。由同一個人照同一份規格寫時，兩邊也可能一起錯：對規格的誤解會同時出現，這類錯誤要靠另外審查規格與案例。試作的伺服器就有一項規定兩邊寫錯成一樣，比對沒有發現，經過在 [合併多台裝置的變更：與接收順序無關的規則和找出測試盲點的方法](/programming/rust/advanced/order-independent-merge/) 的〈預期結果與程式出自同一個誤解的情形〉。獨立的程度怎麼判斷，在 [Test Provenance（測試出處）](/testing/knowledge-cards/test-provenance/) 卡。

計數的算法也可能兩邊一起錯。試作的伺服器定期清除過期的資料，還有其他資料參照的就略過，並回報清除與略過各幾筆。它把過期的資料分成幾組處理，同一筆可能同時在兩組裡，被略過時兩組各算一次，回報的筆數就比實際多。模型用了同樣的算法，兩邊的數字一致，隨機比對沒有發現；之後用集合記錄略過的資料，同一筆只算一次。這類回報的數字，可以另外用不經過模型的關係檢查：每一筆過期的資料不是清除就是略過，所以清除之前先算出過期的筆數，兩個數字相加要與它相等，重複計數時就會超過。

## 產生案例與逐筆比對

產生端用固定的 seed 決定每個案例的操作，把操作、時間與模型的結果寫成一行 JSON。存成 `generate.py`：

```python
import json
import random

from rules import Model

CASES = 200


def operation(rng):
    op = {"kind": rng.choice(["rename", "rename", "delete"]), "id": rng.randint(1, 3)}
    if op["kind"] == "rename":
        op["name"] = rng.choice(["購物", "繳費", "旅行", "", " "])
    return op


for seed in range(CASES):
    rng = random.Random(seed)
    model, now, steps = Model(), 1_000, []
    for _ in range(rng.randint(1, 12)):
        now += rng.choice([0, 1, 60_000])
        op = operation(rng)
        steps.append({"now": now, "op": op, "expected": model.apply(op, now)})
    print(json.dumps({"seed": seed, "steps": steps}, ensure_ascii=False))
print(json.dumps({"declared_cases": CASES}))
```

`rename` 列出兩次，讓改名的機率是刪除的兩倍，項目才有機會先建立再刪除。時間每次增加 0、1 或 60000，涵蓋時刻相同、相鄰與相隔較久的操作；名稱包含空字串與空白，用來走到拒絕的情形。換成自己的規格時，這些值要依規格的界線選擇。

比對程式逐行讀取，把同樣的操作依序交給實作。它只需要讀懂 JSON，所以可以用另一種語言寫，試作的伺服器就是由 Rust 讀取 Dart 產生的檔案。存成 `replay.py`：

```python
import collections
import json
import sys

from app import App

MISSING = object()


def differences(expected, actual):
    """兩邊的欄位集合要相同，每個欄位的值也要相同。"""
    fields = sorted(expected.keys() | actual.keys())
    return [name for name in fields if expected.get(name, MISSING) != actual.get(name, MISSING)]


def replay(lines):
    """回傳案例數與每種結果出現的次數。不相同時結束程式。"""
    cases, declared, results = 0, None, collections.Counter()
    for line in lines:
        case = json.loads(line)
        if "declared_cases" in case:
            declared = case["declared_cases"]
            continue
        app = App()
        for number, step in enumerate(case["steps"], start=1):
            expected, actual = step["expected"], app.handle(step["op"], step["now"])
            if differences(expected, actual):
                sys.exit(f"seed {case['seed']} 第 {number} 步 {step['op']}\n預期 {expected}\n得到 {actual}")
            results[step["op"]["kind"], expected.get("reason", "ok")] += 1
        cases += 1
    if declared != cases:
        sys.exit(f"案例不完整：產生端宣告 {declared} 個，收到 {cases} 個")
    return cases, results


if __name__ == "__main__":
    cases, results = replay(sys.stdin)
    print(f"{cases} 個案例全部相同")
    for (kind, result), count in sorted(results.items()):
        print(f"{kind} {result} {count}")
```

執行 `python3 generate.py > cases.jsonl`，再執行 `python3 replay.py < cases.jsonl`：

```text
200 個案例全部相同
delete not_found 303
delete ok 120
rename deleted 29
rename empty_name 343
rename ok 450
```

把 `app.py` 刪除成功的那一行換成 `self.deleted[key] = now` 與 `return {"status": "ok", "deleted_at": now}` 兩行，讓重複刪除每次都更新時間，得到的是：

```text
seed 6 第 5 步 {'kind': 'delete', 'id': 2}
預期 {'status': 'ok', 'deleted_at': 1001}
得到 {'status': 'ok', 'deleted_at': 1002}
```

操作之間會互相影響，錯誤要經過好幾步才出現，比對每一步的結果就能指出是哪一步開始不同；只比對最後的狀態時，要從整串操作裡尋找。

比對只看得到回應裡有的內容。實作存錯了資料，而回應沒有帶出來時，每一步仍然相同。範例的改名回傳實際存下的名稱，就是為了這個原因：把 `self.names[key] = op["name"]` 改成 `self.names.setdefault(key, op["name"])`，第二次改名就沒有作用，比對在 seed 7 的第 5 步發現；回應不含名稱時，同樣的錯誤會得到全部相同。回應帶不出來的狀態，由產生端把模型最後的資料一起寫進案例，比對程式重放完，再讀出實作的資料來比對。兩邊的資料結構不同時，先各自轉成同一種格式，例如依 `id` 排序的清單。

產生端的程式與亂數函式庫的版本都不變時，同一個 seed 會得到同一個案例。要保留發現差異的案例時，存下那一行 JSON，不要只記 seed：產生端修改之後，同一個 seed 會變成另一個案例，原來的錯誤就不再檢查到，也沒有任何提示。存下的內容包含預期結果，規格改變時要重新產生。

## 沒有走到的情形與不完整的案例

「全部相同」只表示執行過的案例沒有差異。輸出裡的次數用來檢查隨機的操作走到了哪些情形：`rename deleted` 有 29 次，表示「已刪除的項目不能改名」確實檢查過；輸出不會列出次數是 0 的結果，所以要拿規格列得出的結果逐一對照，沒有出現的就是沒有檢查到，要調整產生的方式。範例只用三個 `id`，就是為了讓同一個項目遇到好幾次操作；改成 `rng.randint(1, 1_000_000)`，從一百萬個 `id` 裡隨機選時，`delete ok` 與 `rename deleted` 都沒有出現，刪除全部得到 `not_found`，而第一行仍然是「200 個案例全部相同」。

案例數很多時，也可能有規則從來沒有用到。試作的伺服器用 2000 個隨機案例比對清除過期資料的規則，兩邊全部相同，清除與略過也都發生過幾百次以上；分別計算每一種結果的次數之後，才看到其中一條規則一次也沒有用到。一條規則要好幾個條件同時成立才會用到時，調整產生的方式不容易提高它的機率，可以替它另外寫一個指定資料的測試，試作的伺服器用的是這種做法。

次數也看不出全部的漏洞。`delete ok` 沒有分開第一次刪除與重複刪除，要確認重複刪除走到了，得另外計數。走到了也可能分不出對錯：刪掉 `generate.py` 的 `now += ...` 那一行，讓時間固定不動，再執行每次都更新時間的錯誤實作，仍然得到「200 個案例全部相同」，五種結果也都出現過：第一次與第二次刪除的時間一樣，回傳哪一個都相同。資料怎麼準備才分得出兩種寫法，在 [合併多台裝置的變更：與接收順序無關的規則和找出測試盲點的方法](/programming/rust/advanced/order-independent-merge/) 的〈分不出兩種寫法的測試資料：一起增加的欄位、單一的識別碼與固定的準備方式〉。

案例不完整時，比對的結果同樣是全部相同。試作的伺服器的測試遇過這種情形：產生端在第 59 個案例發生例外而結束，錯誤輸出又被導向 `/dev/null`，比對程式只重放了 58 個，後來從數量不對才發現。範例的產生端在最後一行宣告案例的總數，用 `head -58 cases.jsonl | python3 replay.py` 模擬中途結束，得到：

```text
案例不完整：產生端宣告 None 個，收到 58 個
```

總數由產生端宣告、而且寫在最後一行，產生端中途結束時就不會有這一行。產生端的錯誤輸出要保留；用管線連接兩支程式時，shell 預設只回報最後一支的結束碼。範例的比對程式會因為數量不符而失敗，所以整條指令也失敗；比對程式沒有核對總數，或產生端印出總數之後才失敗時，在 bash 要加上 `set -o pipefail`，整條指令才會失敗。

## 比對程式要檢查的內容與它自己的測試

比對程式漏掉一個欄位時，那個欄位怎麼錯都不會被發現。`differences` 比對的是兩邊欄位的聯集，實作多出一個欄位、少一個欄位或值不同，都算差異。缺少的欄位用 `MISSING` 代表，才不會與值是 `None` 的欄位混在一起。只逐一檢查模型有的欄位時，實作多回傳的內容就被略過。

試作的伺服器的比對程式原本只檢查模型有的欄位。另外進行的審查把實作故意改壞 58 處，其中 11 處沒有讓這項比對失敗：10 處由其他測試發現，1 處沒有任何測試發現。原因是改壞的內容不在模型有的欄位裡，之後改成要求兩邊的欄位集合相同。故意改壞程式來檢查測試，見 [Mutation Testing（突變測試）](/testing/knowledge-cards/mutation-testing/) 卡。

比對程式也能直接測試：把正確的結果逐項改成錯的，確認 `differences` 對每一種都回報差異。這種已知有錯的輸入稱為正對照，見 [Positive Control（正對照）](/testing/knowledge-cards/positive-control/) 卡。存成 `check_replay.py`：

```python
import json
import sys

from replay import differences

checked = 0
for line in sys.stdin:
    for step in json.loads(line).get("steps", []):
        right = step["expected"]
        wrong = [right | {name: "錯的值"} for name in right]
        wrong += [{k: v for k, v in right.items() if k != name} for name in right]
        wrong.append(right | {"多出來的欄位": 1})
        for result in wrong:
            assert differences(right, result), (right, result)
            checked += 1
print(f"{checked} 種錯誤的結果都判成不同")
```

執行 `python3 check_replay.py < cases.jsonl`，得到 `7125 種錯誤的結果都判成不同`。把 `differences` 改成只檢查 `expected.keys()` 時，這項檢查會在「多出來的欄位」失敗。

有些欄位本來就不必相同，例如伺服器產生的紀錄編號。把不必相同的欄位逐一列出，在比對之前移除，並寫出理由，不要讓比對程式忽略所有不認得的欄位，否則之後新增的欄位也會一起被忽略。

## 出現差異時判斷哪一邊錯

差異只表示兩邊不同，錯的可能是實作、模型，或產生端。判斷的依據是規格，不是哪一份程式先寫好：找出規格裡對應的那一條，兩邊各自對照。試作的伺服器在開發過程中出現的差異，錯誤都在參考模型或產生端，不在伺服器：模型寫得太簡化，或產生端寫錯。直接修改實作去配合模型，會把正確的程式改錯。

規格裡找不到對應的一條時，差異指出的是規格沒有寫清楚。先決定規則並補進規格，再修改不符合的一邊。

## 適合使用參考模型的情況

- **規則多而且互相影響，結果又能完整寫出來，例如合併、權限或計費**：適合，前提是模型明顯比實作簡單，而且這些規則出錯的代價高到值得維護第二份。人工列舉涵蓋不了操作的組合。代價不高時，改用「總額不變」這類性質檢查，寫起來比模型快。前面連到的 [測試判斷標準的形態：逐例斷言、不變量、變形關係，以及要由人觀察結果才判得了的探究](/testing/06-agent-authored-code/oracle-beyond-examples/) 以十行內寫得完當成划算的界線，那是檢查單一操作時的界線。這裡檢查的是一串操作互相影響的結果，性質檢查看不出「重複刪除該回傳哪個時間」這種錯誤，重建一份模型的成本才可能划算。
- **規則少或互不影響，而且每條規則的輸入範圍也小**：不需要。每條規則各寫幾個預期結果就涵蓋得到，另外維護一份模型的成本沒有換到新的檢查。規則雖少而輸入範圍很大時，例如時區換算或金額捨入，仍然適合用隨機的輸入比對，參考可以用現成的函式庫。
- **已經有一份可信的舊版本，正在改寫或最佳化**：不必另外寫模型，舊版本就是參考。前提是行為沒有刻意改變；刻意改變的部分要另外用規格的案例檢查。
- **模型會與實作一樣複雜**：不適合。寫兩份的成本加倍，兩邊也容易有同樣的錯誤，改用不變量這類不需要完整結果的判斷標準。
- **行為取決於儲存、連線或同時執行**：模型沒有這些部分，比對全部相同也不代表它們正確，要另外測試。伺服器在寫入途中被終止的測試，在 [強制終止伺服器的測試：中斷時刻的證據、對照用的錯誤實作與測不到的範圍](/testing/05-test-design-judgment/crash-interruption-test/)。

## 案例數與執行的時機

案例數依執行的時機分成兩組。試作的伺服器的測試有 8 種情境，每種 1000 個 seed，共 8000 個案例，以 release 建置在 4 核心的雲端容器重放約 283 秒，結果全部相同。以這個時間來說，每次提交都執行全部的案例會拖慢開發。適合的分法是每次提交只執行少量的案例，加上過去發現差異而存下的案例；全部的案例排在定期的工作執行。

試作的伺服器只把一小組案例放進版本控制，平常的測試重放這一組，不到 1 秒。後來新增一組規則時，另外產生 3000 個案例，以 release 建置重放約 102 秒，結果全部相同；這些案例沒有放進版本控制。

seed 的範圍固定時，每次重放的是同一批案例，只能發現程式改變造成的差異。要找出還沒走到的組合，定期的工作要換用新的 seed 範圍，並把範圍寫進輸出，發現差異時才產生得出同一批案例。
