---
title: "Account Takeover（帳號接管）"
date: 2026-12-03
description: "帳號出現陌生裝置登入、回復信箱或驗證因素被改掉，或要判斷一個帳號被別人控制之後影響範圍到哪裡時回來讀"
weight: 515
tags: ["身分安全", "Account Takeover", "Security"]
---

Account takeover 指別人取得了一個合法帳號的控制權，能以帳號主人的身分登入與操作。它描述的是帳號所處的狀態，不是一種攻擊手法：[Credential Stuffing（憑證填充）](/backend/knowledge-cards/credential-stuffing/)、釣魚頁面、偷走 session cookie、換 SIM 卡收簡訊驗證碼、騙客服重設，都是走到這個狀態的路徑。接管之後的每一個操作在系統紀錄裡都記在帳號主人名下，[Authorization](/backend/knowledge-cards/authorization/) 照常放行，所以服務端從紀錄看到的是一位正常使用者在做事。

## 跟其他概念的關係

接管有兩種深度，差別在對方是否改過帳號的登入與回復設定（驗證因素、回復信箱與門號、存取權杖、授權給第三方應用程式的存取、信件的轉寄規則）。只拿到 session 的人，能做的事限於這個 session 的有效期，[Session Invalidation](/backend/knowledge-cards/session-invalidation/) 讓它失效之後就失去存取；改過登入與回復設定（加了自己的 [Multi-Factor Authentication（多重要素驗證）](/backend/knowledge-cards/multi-factor-authentication/) 裝置、換掉回復信箱、建了 API key 或授權了第三方應用程式、設了轉寄規則）的人，在帳號主人換密碼、登出所有裝置之後仍然進得來，因為改過的每一項本身就是另一條登入或讀取的路徑；例外是服務在換密碼時一併撤銷的那幾類（Google 帳戶換密碼時撤銷應用程式密碼）。這類留下來的路徑在事故處理裡叫 persistence。

帳號之間的重設關係會把一次接管延伸成好幾次：收驗證信的信箱被接管時，對方可以對所有用這個信箱註冊的帳號按「忘記密碼」，回復流程只要收信就能完成的帳號都會跟著被接管。這是 [Blast Radius](/backend/knowledge-cards/blast-radius/) 在帳號層的形態，半徑由「這個帳號能重設或操作哪些其他帳號與資源」決定。

## 可觀察訊號與例子

- **帳號主人收得到的訊號**：陌生裝置或陌生地點的登入通知、「回復信箱已變更」「新增了一支驗證裝置」的通知信、自己沒發出的密碼重設信。對方沿用偷來的 session cookie 操作時不經過登入，沒有登入通知，帳號主人先收到的是修改設定的通知。
- **服務端看得到的訊號**：同一帳號在短時間內從相距很遠的兩地登入、同一個 session 換了 IP 或地點、登入成功之後隨即修改登入與回復設定、一批帳號在同一段時間內改了回復信箱。這些都記在 [Audit Log](/backend/knowledge-cards/audit-log/)，前提是那一類設定的變更有寫進紀錄。
- **對方的動作順序**：取得 session、先改登入與回復設定把帳號主人擋在外面或留下自己的路徑、再取用資料或資金。改設定與取用之間的時間，就是收到通知的人能介入的時間。

## 判斷條件與後果

處置的範圍取決於對方改過哪些登入與回復設定。都沒改過、只有對方的 session 時，撤銷所有 session 並換掉被拿走的那個存取憑證，對方就沒有登入的路徑；改過時，要逐項列出（驗證裝置、回復管道、API key、授權的第三方應用程式、轉寄與通知設定）並撤回，漏掉任何一項，帳號主人重設之後對方仍然保有那條路徑。查接管期間帳號做過的操作，靠帳號的活動紀錄，紀錄的保留期限決定查得回多久以前。

服務端處理使用者帳號被接管時，另外要先確認來求助的人是不是帳號主人，因為攻擊者也會來求助，判斷方式見 [7.41 單一帳號被接管：求助的人是誰本身待證](/backend/07-security-data-protection/single-account-takeover-response/)；一批帳號同時受影響的情形見 [7.37 密碼外洩之後：範圍判不出來的時候怎麼定處置](/backend/07-security-data-protection/credential-breach-response/)。被接管的是開發者或營運者自己的管理帳號時，不需要核身，處置範圍由帳號之間的重設、授權與驗證關係與共用的裝置推出，見 [7.49 開發者與營運者自己的管理帳號被接管：從帳號之間的關係推出範圍、接管的深度、收回控制權的先後、對方留下的持久存取與接管期間的操作](/backend/07-security-data-protection/operator-account-takeover-response/)。
