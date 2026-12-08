---
title: "Foreign Key（外鍵）"
date: 2026-12-08
description: "宣告外鍵之後刪除父表的列變慢、寫入因為參照的列不存在而失敗，或要判斷子表的參照欄位是否另建索引、外鍵在某個引擎上是否實際生效時"
weight: 22
tags: ["sql", "constraint", "foreign-key", "index", "knowledge-card"]
---

Foreign Key（外鍵）是一種 [Constraint（約束）](/backend/01-database/sql/knowledge-cards/constraint/)，宣告子表的一欄或幾欄（參照欄位）的值必須等於父表某一列的被參照欄位的值；被參照欄位通常是父表的主鍵或唯一鍵，PostgreSQL 要求它上面有主鍵或唯一約束。資料庫在兩個方向檢查這條規則：子表插入一列或修改參照欄位時，到父表確認那個值存在，不存在就拒絕這次寫入；父表刪除一列或修改被參照欄位時，到子表找出還參照著舊值的列，再依宣告的 `ON DELETE` 與 `ON UPDATE` 動作拒絕這次刪除、連帶刪掉那些子列，或把它們的參照欄位改成 `NULL`。參照欄位裡有任一欄是 `NULL` 的列，在預設的 `MATCH SIMPLE` 規則下不檢查。

外鍵保證的是讀取的一方可以依賴的前提：子表的每一列都找得到它參照的父列，所以內連接子表與父表時不會因為孤兒列而少列。這項保證涵蓋所有寫入來源（應用程式、遷移腳本、手動維護、其他服務），因為檢查發生在資料庫裡，不在任何一段應用程式碼裡。

## 跟其他概念的關係

外鍵與 `NOT NULL`、`UNIQUE`、`CHECK` 這幾種約束的差別在檢查要讀的範圍：`NOT NULL` 與 `CHECK` 只看被寫入的那一列，`UNIQUE` 看同一張表的其他列，外鍵每次檢查都要讀另一張表。所以外鍵的代價落在兩張表的寫入上，而且跟另一張表的大小與索引有關。

外鍵與 [Index（索引）](/backend/01-database/sql/knowledge-cards/indexing/) 的關係分兩側。父表那一側一定有索引，因為被參照欄位上的主鍵或唯一約束在 PostgreSQL 以唯一索引實作。子表的參照欄位上，PostgreSQL 不會自動建索引：〈5.5.5. Foreign Keys〉寫明刪除或更新父列時要掃子表找出參照它的列，所以通常值得替參照欄位建索引，但不是每次都需要、建法也有多種選擇，因此宣告外鍵時不自動建。MySQL 的 InnoDB 要求參照欄位上有一個以外鍵欄位開頭的索引，沒有時建外鍵的同時自動建一個（MySQL 8.4 Reference Manual〈FOREIGN KEY Constraints〉）。同一份 schema 在兩個引擎上，子表的索引因此不同。

外鍵的宣告與生效在某些引擎上是分開的：SQLite 預設不檢查外鍵，要在每一條連線上執行 `PRAGMA foreign_keys = ON`；MySQL 的 MyISAM 收下 `FOREIGN KEY` 語法而不建立外鍵。這幾種情形與查證方法在 [SQL.18 外鍵與參照完整性：宣告、生效與查詢得到的保證](/backend/01-database/sql/foreign-key-and-referential-integrity/)。

## 可觀察訊號與例子

PostgreSQL 以內部的觸發器執行外鍵檢查，所以 `EXPLAIN ANALYZE` 一條刪除父列的語句時，輸出結尾有一行 `Trigger for constraint <外鍵名>: time=… calls=…`，那一行的時間就是外鍵檢查花的時間。2026 年用 PostgreSQL 17 在 1 萬名顧客、100 萬筆訂單上實跑，刪除一名顧客時這一行是 26.619 ms，替 `orders(customer_id)` 建索引之後是 0.147 ms；開發資料只有幾十筆訂單時兩者看不出差別（實跑的輸出在 [PostgreSQL 的 schema 與 SQL 交給 AI 寫時要自己讀懂的部分：金額的型別、時區、索引與權限](/backend/01-database/vendors/postgresql/verify-ai-written-schema-and-sql/) 的〈索引〉）。

寫入被外鍵擋下時，PostgreSQL 回報 `insert or update on table "<子表>" violates foreign key constraint "<外鍵名>"`；刪除父列被擋下時，訊息改成 `update or delete on table "<父表>" violates foreign key constraint …`。兩種訊息分別對應上面兩個檢查方向。

## 判斷條件與後果

是否宣告外鍵，看寫入這兩張表的來源有幾個。寫入只經過一段應用程式碼時，那段程式碼的檢查與外鍵涵蓋同樣的寫入；寫入來源不只一個時（遷移腳本、後台的手動修正、另一個服務），只有外鍵涵蓋全部來源，少了它，繞過那段程式碼的寫入會留下孤兒列，之後的內連接靜默地少列。跨系統整合、父表不在同一個資料庫的資料宣告不了外鍵，完整性只能由應用程式或對帳程序保證。

子表的參照欄位是否另建索引（PostgreSQL 與 SQLite 不會自動建），取決於父列是否會被刪除或改鍵，以及子表的大小。父列會被刪除、而子表很大時，沒有索引代表每刪一列父表就整張掃一次子表，刪除的時間隨子表長大而增加，開發資料量小時看不出來，資料量長大之後才在刪除與 `ON DELETE CASCADE` 的連鎖刪除上出現。父列從不刪除也不改鍵時，這個索引只帶來每次寫入子表時多維護一份索引的成本，可以不建；依參照欄位查子列的查詢很常見時，索引另外服務這些查詢，就算父列不刪也值得建。

`ON DELETE CASCADE` 讓一條只寫了父表的 `DELETE` 沿著外鍵刪掉下層的列。子列有法規或稽核的保留義務時，連鎖刪除會刪掉必須保留的紀錄，這時改用拒絕刪除的宣告或改指代表「已刪除」的列；各選項的取捨在 SQL.18 的〈父列被刪除時子列的去向：ON DELETE 的選項〉。
