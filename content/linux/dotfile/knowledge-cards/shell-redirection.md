---
title: "Redirection（轉向）"
date: 2026-12-11
description: "讀到 >>log 2>&1、2>/dev/null 這類寫法、指令的錯誤訊息沒有進 log、&>> 在某些 shell 底下輸出消失，或要決定把 stdout 與 stderr 接到哪裡時"
weight: 63
tags: ["dotfile", "linux", "shell", "knowledge-cards"]
---

Redirection（轉向；其他中文資料常寫作重導向）是 shell 在執行一個指令之前，把它的標準輸入、標準輸出或標準錯誤改接到檔案或另一個描述符的語法：`>file` 把標準輸出寫進檔案、先清空，`>>file` 附加到檔案結尾，`2>&1` 把標準錯誤接到標準輸出此刻接著的地方，`<file` 從檔案讀標準輸入。轉向由 shell 處理，指令本身不知道自己的輸出被接到哪裡；不同的 shell 認得的寫法不同，[dash](/linux/dotfile/knowledge-cards/dash-shell/) 只認 POSIX 規定的那幾種。

## 跟其他概念的關係

轉向把輸出接到檔案；管線（`|`）把前一個指令的標準輸出接到後一個指令的標準輸入，兩者都由 shell 處理，接的對象不同。轉向寫進的 log 檔會一直變長，長期執行時由 [logrotate](/linux/dotfile/knowledge-cards/logrotate/) 輪替；不寫檔、改由 systemd 收集輸出時，輸出進 [journald（systemd-journald）](/linux/dotfile/knowledge-cards/journald/)，那一條路不需要轉向。

## 可觀察訊號與例子

- 寫的順序決定結果：`cmd >>log 2>&1` 把兩條輸出都寫進 log；`cmd 2>&1 >>log` 先把標準錯誤接到標準輸出當時接著的終端機，再把標準輸出改到 log，錯誤訊息因此仍在終端機上。
- `&>>log` 是 bash 的寫法，等於 `>>log 2>&1`。dash 把 `cmd &>>log` 讀成背景執行的 `cmd &` 與一個沒有指令的 `>>log`，輸出不進 log，也不報錯（以 dash 直接執行確認）。
- [cron](/devops/infra/knowledge-cards/cron/) 依工作有沒有輸出決定寄不寄信，所以 crontab 那一行用 `>>log 2>&1` 把輸出轉進 log 時，成功的那幾次不寄信（[cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)〈只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`〉）。

## 判斷條件與後果

- **一行指令可能由 `/bin/sh` 執行（crontab、`sh -c`、`#!/bin/sh` 的腳本）**：寫 `>>log 2>&1`，不寫 `&>>`，原因是 Debian 系的 `/bin/sh` 是 dash，`&>>` 在它底下不報錯而輸出消失。
- **要同時保留錯誤訊息**：`2>&1` 寫在檔案的轉向之後；寫在前面時，標準錯誤接到的是轉向之前的去處（多半是終端機或 cron 的信）。
- **轉向的檔案或目錄不存在、沒有寫入權限**：shell 開不了這個檔，整個指令不執行，印出 `cannot create …`，這一組以非 0 結束；這個錯誤由 shell 印出，所以它本身不在這個轉向的 log 裡。
