---
title: "Multi-Factor Authentication（多重要素驗證）"
date: 2026-12-03
description: "替帳號開啟第二道登入驗證、或比較一次性密碼、簡訊、推播、passkey 與硬體金鑰各自擋得住哪些攻擊時回來讀"
weight: 513
tags: ["身分安全", "Multi-Factor Authentication", "Security"]
---

Multi-factor authentication 指登入時要求使用者提出兩種以上不同類別的驗證因素：知道的東西（密碼）、持有的東西（手機上產生一次性密碼的 App、硬體金鑰）、身體的特徵（指紋、臉部）。類別不同是這個定義的核心：攻擊者拿到其中一類，例如從外洩清單拿到密碼，仍然缺另一類，身分驗證（[Authentication](/backend/knowledge-cards/authentication/)）這一步因此不成立。兩組密碼、或密碼加安全提問，都是同一類因素，不構成多重要素驗證。其他中文資料常寫作多因素驗證、兩步驟驗證（two-step verification）或 2FA。

## 跟其他概念的關係

多重要素驗證處理的是共享秘密外洩之後的入場：[Credential Stuffing（憑證填充）](/backend/knowledge-cards/credential-stuffing/) 拿到的密碼是真的，第二個因素讓真密碼不足以登入。它檢查的時點是登入；登入之後簽發的 session 在有效期內代表那次驗證的結果，所以 session cookie 被偷走時，持有 cookie 的人不必再過任何一個因素，這一段由 [Session Invalidation](/backend/knowledge-cards/session-invalidation/) 處理。登入之後在高風險操作前再驗一次的設計是 [Step-Up Authentication（升階驗證）](/backend/knowledge-cards/step-up-authentication/)，兩者的分界在時點：多重要素驗證管入場，升階驗證管單一操作。

[Passkey](/backend/knowledge-cards/passkey/) 一個載體同時提供持有（裝置裡的私鑰）與本人確認（解鎖裝置用的指紋或 PIN），所以只用 passkey 登入也算多重要素；它另外把簽章綁在網域上，釣魚網站拿不到可以轉送的值。

## 可觀察訊號與例子

各種第二因素擋得住的攻擊不同，差別在因素的值是否能被第三方取得或轉送：

- **簡訊驗證碼**：碼送到門號，攻擊者用換 SIM 卡（SIM swapping）把門號轉到自己的卡上，就收得到碼；釣魚網站也能請使用者把碼輸入假頁面，再即時轉送到真網站。
- **App 產生的一次性密碼（TOTP）**：碼在使用者的裝置上產生，換 SIM 卡拿不到；釣魚網站即時轉送同樣有效，因為碼本身不帶網域。
- **推播確認**：使用者在手機上按同意。攻擊者已經有密碼時，可以連續觸發推播，直到使用者誤按同意，這種手法叫 MFA fatigue。
- **passkey 與硬體金鑰（FIDO2 / WebAuthn）**：瀏覽器把網域寫進簽章的內容，假網域拿到的簽章在真網站驗不過，所以釣魚轉送失效。

2022 年 9 月 Uber 的入侵裡，攻擊者已經有一位外包人員的密碼，連續送出推播，並在通訊軟體上自稱 Uber 的 IT 人員聯絡那位外包人員，對方按下同意之後攻擊者登入，是推播類因素被 MFA fatigue 突破的公開案例。

## 判斷條件與後果

帳號的強度由最弱的一條登入或回復路徑決定。帳號開了 passkey，而「忘記驗證因素」的回復流程只要收一封信就能重設時，攻擊者走回復流程，強度等於那個信箱帳號的強度；所以盤點一個帳號時，回復碼、備用信箱與客服重設這幾條路徑跟主要因素一起算。

帳號的價值決定第二因素的下限。能重設其他帳號的帳號（收驗證信的信箱）、能刪資料或改計費的帳號（雲端主控台、GitHub、網域註冊商）被接管時，影響延伸到它能重設或操作的全部資源，簡訊與推播的弱點在這類帳號上的代價最高，因此這類帳號用 passkey 或硬體金鑰；一般使用者帳號的取捨另外包括使用者是否完成得了註冊與回復，選型見 [7.31 認證方式選型：可離線猜測的材料最後落在哪裡](/backend/07-security-data-protection/authentication-approach-selection/)，載體是否能被複製見 [7.39 使用者持有型憑證：那把存取憑證能不能離開它的載體](/backend/07-security-data-protection/user-held-credential-carrier/)。開發者在服務還沒上線時就要處理的管理帳號，見 [依服務階段延後的資安控制：只有開發者連得到、內網或限定來源、公網連得到、存有別人的資料或金流、持有權限的人與系統變多時各自要補的項目，以及察覺階段改變的做法](/devops/going-live/security-by-service-stage/)。
