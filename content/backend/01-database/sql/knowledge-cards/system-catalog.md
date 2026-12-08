---
title: "System Catalog（系統目錄）"
date: 2026-12-08
description: "要在既有的資料庫上一次找出某一類寫法（欄位型別、缺索引的外鍵、表的擁有者、授權範圍），或要確認資料庫實際的結構跟 migration 檔案寫的是否一致時"
weight: 23
tags: ["sql", "metadata", "information-schema", "postgresql", "knowledge-card"]
---

要知道一個資料庫裡有哪些表、每一欄是什麼型別、有哪些約束與索引、哪個角色擁有哪張表、誰被授予了什麼權限時，讀的是 System Catalog（系統目錄）：資料庫引擎用來記錄自己內部定義的那一組表與視圖。執行 [DDL 與 DML（定義結構與動資料）](/backend/01-database/sql/knowledge-cards/ddl-dml/) 裡的 DDL 時，引擎把結果寫進系統目錄；之後解析查詢、檢查權限都讀這份紀錄。所以系統目錄記錄的是資料庫此刻的實際結構，包括沒有寫進任何 migration 檔案、直接在正式環境執行的改動。

系統目錄分兩層。SQL 標準定義了一組名為 `information_schema` 的視圖（`tables`、`columns`、`table_constraints`、`role_table_grants` 這些），視圖名與欄位名在 PostgreSQL 與 MySQL 上相同，欄位裡的值（型別的名稱、schema 的意思）依引擎而不同。各引擎另有自己的目錄：PostgreSQL 的是 `pg_catalog` 這個 schema 底下的一般的表（`pg_class` 記錄表與索引、`pg_attribute` 記錄欄位、`pg_constraint` 記錄約束、`pg_authid` 記錄角色），加上 `pg_roles`、`pg_tables` 這類把它們整理過的視圖；SQLite 的是 `sqlite_schema` 這張表與 `PRAGMA table_info` 這類 pragma。

## 跟其他概念的關係

`pg_catalog` 本身是一個 [Schema（命名空間義）](/backend/01-database/sql/knowledge-cards/schema-namespace/)：schema 是資料庫底下放表的容器，系統目錄是記錄每個容器裡有什麼的那幾張表。查詢裡寫 `information_schema.columns` 或 `pg_catalog.pg_class`，點前面的就是 schema 的名字。

`information_schema` 與 `pg_catalog` 的差別在涵蓋範圍與穩定度。PostgreSQL 17 的文件〈The Information Schema〉寫明 `information_schema` 由 SQL 標準定義，所以可攜而且穩定，但不含 PostgreSQL 特有的功能，那些要查系統目錄；系統目錄則依 PostgreSQL 的實作需要設計。另一個差別在可見範圍：`information_schema` 的視圖只列出目前角色能存取的物件（擁有它或對它有某項權限，見〈tables〉），`pg_catalog` 的表列出全部，跟角色無關。

系統目錄與 migration 歷史記錄的是兩件事：migration 工具的歷史表記錄套用過哪幾份 migration，系統目錄記錄資料庫實際長什麼樣。兩者不一致就是 [Schema Drift（資料庫 schema 跟 migration 歷史的漂移）](/backend/knowledge-cards/schema-drift/)，要拿系統目錄比對才看得出來。

## 可觀察訊號與例子

一份 schema 由好幾個人或 AI 寫了幾十份 migration 之後，要找出金額欄位用了浮點數的表，逐份讀 migration 檔案要讀完全部的檔，而且讀不到直接在正式環境改過的欄位；查系統目錄是一條查詢：

```sql
SELECT table_name, column_name, data_type
FROM information_schema.columns
WHERE table_schema = 'public'
  AND data_type IN ('double precision', 'real', 'money');
```

`table_schema = 'public'` 指 `public` 這個 schema，表放在別的 schema 時換成那個名字；`data_type` 列的是要找的型別。這條查詢用權限少的帳號執行時，沒有權限的表不在結果裡，也不報錯：2026 年在 PostgreSQL 17 實跑，同一條 `information_schema` 查詢換成只對部分表有權限的角色執行，少列的就是那幾張沒有權限的表。

同一類用法還有找出參照欄位上沒有索引的 [Foreign Key（外鍵）](/backend/01-database/sql/knowledge-cards/foreign-key/)（`pg_constraint` 對 `pg_index`）、找出每張表的擁有者（`pg_tables.tableowner`）、找出資料庫與角色層的設定（`pg_db_role_setting`）；這幾條查詢與實跑輸出在 [PostgreSQL 的 schema 與 SQL 交給 AI 寫時要自己讀懂的部分：金額的型別、時區、索引與權限](/backend/01-database/vendors/postgresql/verify-ai-written-schema-and-sql/)。

## 判斷條件與後果

查 `information_schema` 還是引擎自己的目錄，依要查的對象是否在 SQL 標準裡有定義而定。表、欄位、型別、約束與 `GRANT` 授予的權限在 `information_schema` 裡都有，查詢的結構可以在幾種引擎上共用，篩選條件裡的值（型別名）要照各引擎改；表的擁有者、索引的欄位順序、資料庫與角色層的設定是 PostgreSQL 特有的，只能查 `pg_catalog`，而這些查詢在 PostgreSQL 的大版本之間可能要改，因為目錄的欄位依實作設計，不受標準約束。

查 `information_schema` 時用哪個帳號，決定結果是否完整。用擁有全部表的角色或 superuser 查時，結果列出全部；用應用程式帳號或唯讀帳號查時，沒有權限的表靜默地不在結果裡，稽核的人會把「沒列出」讀成「沒有這種寫法」。

系統目錄記錄的是宣告，所以從它確認得了一條約束存在，確認不了它實際生效。SQLite 在這條連線沒開 `PRAGMA foreign_keys` 時，`PRAGMA foreign_key_list` 照樣列出外鍵，而寫入不檢查它；PostgreSQL 以 `NOT VALID` 加上的外鍵同樣列在 `information_schema.table_constraints` 裡，既有的列卻沒有檢查過，`pg_constraint.convalidated` 是 `f`。只查宣告的稽核會把這兩種判成有保護；生效要另外查（SQLite 讀 `PRAGMA foreign_keys`，PostgreSQL 讀 `convalidated`），查法與實跑在 [SQL.18 外鍵與參照完整性：宣告、生效與查詢得到的保證](/backend/01-database/sql/foreign-key-and-referential-integrity/) 的〈宣告與生效分開的位置：連線設定、約束狀態、語法形態與儲存引擎〉。

系統目錄記錄的是結構現在是什麼，不記錄結構怎麼變成這樣、誰改的；要知道一欄是哪一次改成這個型別，讀 migration 歷史與版本控制。應用程式送出的查詢文字也不在系統目錄裡（view 與函式的定義除外，它們在 `pg_views` 與 `pg_proc`），報表條件怎麼寫要從程式碼或查詢紀錄找。
