# 驗證碼驅動程式 {#captcha-drivers}

[所有文件](README.md)

收到驗證挑戰的訪客會看到一個帶有驗證碼的頁面。通過驗證碼即可解除其暫時封鎖，並將過濾器的計數歸零，因此下一筆請求就能順利通過。本頁比較各個驅動程式，說明自行託管的驅動程式如何管理權杖（token），並介紹工作量證明（Proof of Work）與滑塊拼圖：各自能證明什麼、擋不住什麼，以及需要付出的代價。

## 選擇驅動程式 {#choosing-a-driver}

每個驅動程式都實作了 `captcha.Captcha`；請將其中一個透過 `Options.Captcha` 傳給[中介軟體](middleware.md)。

| 驅動程式 | 建構函式 | 訪客需要做的事 | 第三方 |
|---|---|---|---|
| 圖片 | `captcha.NewImageCaptcha` | 輸入伺服器所繪製圖片中的字元。 | 無。 |
| 工作量證明 | `captcha.NewProofOfWorkCaptcha` | 什麼都不用做：瀏覽器會運算片刻，再自動送出表單。 | 無。 |
| 滑塊拼圖 | `captcha.NewSliderCaptcha` | 將拼圖塊拖曳到圖片的缺口中（或使用方向鍵）。 | 無。 |
| reCAPTCHA v2、v3 | `captcha.NewReCaptcha`、`captcha.NewReCaptchaV3` | 勾選 Google 的核取方塊，或什麼都不用做（v3 會在背景評分）。 | Google。 |
| Turnstile | `captcha.NewTurnstile` | 通常什麼都不用做；由 Cloudflare 判斷。 | Cloudflare。 |

- 自行託管的驅動程式需要一組至少 16 位元組的密鑰（請勿寫死在程式碼中）、計數器儲存區與時鐘，以及一組選項。選項可從 `DefaultImageOptions()`、`DefaultProofOfWorkOptions()` 或 `DefaultSliderOptions()` 開始調整。圖片皆以標準函式庫繪製，不需要任何 C 函式庫或字型檔案。
- reCAPTCHA 與 Turnstile 需要您的網站金鑰與密鑰，以及一個向供應商驗證答案的 `contracts.FormPoster`。`captcha.NewHTTPFormPoster(nil)` 送出請求時的逾時為 5 秒，且不會跟隨重新導向；若要變更其中任一項，請傳入您自己的 `*http.Client`。
- 使用 reCAPTCHA v3 時，分數低於 `MinScore`（0.5）的訪客沒有拼圖可作為備案，會一直驗證失敗直到封鎖到期。因此，對於使用者必須能夠進入的頁面，請勿單獨依賴它。
- 您的 Content-Security-Policy 必須允許供應商的指令碼；請將頁面的 nonce 傳入 `captcha.FormOptions.Nonce`（即中介軟體的 `FormOptions` 選項）。

自行撰寫的驅動程式需實作 `captcha.Captcha`：`Form` 回傳要放入表單的欄位，`Verify` 則檢查送回的欄位。若需要樣式表，請一併實作 `captcha.HasStyles`。

## 自行託管的權杖 {#self-hosted-tokens}

這三個自行託管的驅動程式不保存任何 Session。表單會攜帶一個與訪客 IP 綁定的權杖，該權杖僅能嘗試一次，用過後即在計數器儲存區中作廢，並以您提供的密鑰簽署。若部署在多台伺服器上，每台都需要相同的密鑰與相同的計數器儲存區；詳見[儲存機制](storage.md)。權杖與答案皆以常數時間進行比對。

## 工作量證明 {#proof-of-work}

工作量證明的設計理念與 [ALTCHA](https://altcha.org/) 相同。頁面會公開一個隨機鹽值與一個祕密數字的 SHA-256 雜湊值，瀏覽器中的指令碼會逐一嘗試數字，直到找出該數字後再送出表單；伺服器只需計算一次雜湊即可驗證答案。指令碼直接內嵌於頁面中，HTTP 頁面也是如此；不需要外部檔案或 Cookie，也沒有任何追蹤。

- 它證明的是用戶端會執行 JavaScript，重點並不在於消耗 CPU。自動化解題程式（以原生程式碼執行同樣的搜尋）每個權杖只需花費幾毫秒，而通過驗證就會解除驗證挑戰並將計數歸零。因此，這類用戶端只會受到答案提交頻率的限制所牽制，升級封鎖也抓不到它。若要阻擋爬蟲程式，請使用圖片驗證碼、Turnstile 或 reCAPTCHA。
- `MaxNumber` 用來設定難度，也就是瀏覽器最多嘗試的數字數量（1,000 至 10,000,000）。在預設值 250,000 下，最壞情況的耗時如下：桌面版 Chrome 約 0.3 秒，中階手機約 1 至 1.5 秒，老舊的低階手機約 3 秒；平均耗時約為最壞情況的一半。將 `MaxNumber` 加倍，各項耗時也會隨之加倍。
- 若使用 Content-Security-Policy，頁面必須傳入其 nonce，否則指令碼會被阻擋。圖片驗證碼則完全不需要指令碼。

## 滑塊拼圖 {#slider-puzzle}

滑塊拼圖沿用 [rc-slider-captcha](https://github.com/caijf/rc-slider-captcha) 的互動方式。系統會從圖片中切出一個拼圖形狀的缺口，訪客可用滑鼠、手指或觸控筆將拼圖塊拖曳進去，或以方向鍵移動拼圖塊後按下 Enter 或按鈕。

### 它擋不住什麼 {#what-it-does-not-stop}

相較於圖片驗證碼，它唯一的優勢在於觸控螢幕上更容易操作：

- **盲猜**：指令碼即使完全不看圖片，只是隨意送出可移動範圍內的任一 x 座標，其嘗試的通過率也有 (2 × 容許誤差 + 1) / 位置總數，在預設值下約為 5%。建構函式會拒絕通過率超過 6% 的選項。
- **找出缺口**：缺口在圖片中清晰可見，透過範本比對、邊緣偵測或視覺模型都能找到。
- **偽造拖曳**：拖曳檢查（至少需耗時 `MinDuration` 毫秒，且指標軌跡不能是等速的筆直直線）是由訪客的瀏覽器執行的，因此機器人可以送出任何能通過檢查的資料。

### 失誤上限 {#the-miss-limit}

真正能牽制指令碼的是**失誤上限**：答錯 `MaxMisses` 次（3）後，該用戶端（計算方式與過濾器相同，以一個 IPv4 位址或一個 `IPv6Prefix` 位元的 IPv6 網段為單位）最多需等待 `MissWindow` 秒（600），表單上也會顯示需要等待幾分鐘。只有附帶真實權杖的答案才會計入，因此任何人都無法藉此鎖住其他位址。

代價是：**同一位址後方的所有人都算作同一個用戶端**。使用電信業者 NAT、位於同一間辦公室，或共用學校 /64 網段的訪客都會共用該位址；只要其中一人答錯三次，該位址所有收到驗證挑戰的訪客都必須等待。您可以調高 `MaxMisses`、縮短 `MissWindow`、將 `MaxMisses` 設為 0 以關閉此限制；若網站有許多訪客位於共用位址後方，則可改用其他驅動程式。

### 尺寸、圖片與成本 {#size-pictures-and-cost}

圖片大小為 `Width` × `Height`（320 × 160），拼圖塊大小為 `PieceSize`（50）。每個表單會繪製兩張圖片，並以 `data:` URI 內嵌（頁面約 30 KB）。`Backgrounds` 可指定您自己的圖片（JPEG、PNG 或 GIF 檔案的路徑），系統會將其裁切至合適的尺寸。大型圖片會在首次使用時進行解碼；縮放為拼圖兩倍大小的副本會保留在處理程序中，若設定了 `CacheDirectory`，也會存放在磁碟上供其他處理程序使用。

### 樣式與無障礙 {#styles-and-accessibility}

滑塊實作了 `captcha.HasStyles`：中介軟體會將 `Styles()` 放入頁面的 `<head>` 中（`middleware.Page.Styles`）；若使用自訂頁面，您也必須這麼做。拖曳把手是一個帶有數值的 `role="slider"` 元素，取得焦點時會朗讀其鍵盤操作說明。無法看見圖片的訪客將無法完成拼圖，請在您的驗證挑戰頁面提供聯絡連結，或改用其他驅動程式。

## 延伸閱讀 {#see-also}

- [運作原理](how-it-works.md#bans)：驗證碼所解除的暫時封鎖。
- [中介軟體](middleware.md#the-pages)：驗證挑戰頁面。
