# 封鎖為其他網站發出的請求 {#ban-requests-made-for-other-sites}

[所有文件](README.md)

[誘捕陷阱](honeypot.md)與[掃描器探測](scanner-probes.md)會封鎖請求了您網站訪客根本不會造訪之 URL 的用戶端。本頁說明為何瀏覽器為其他網站發出的請求在預設情況下只會被拒絕而不會被封鎖、讓這類請求也一併遭到封鎖的開關能攔下哪些對象，以及這麼做的代價。

## 風險 {#the-risk}

這兩類 URL 都是公開的，因此任何人都能把它們放進網頁中：論壇上的一個 `<img src="https://your-site/.env">`，就會讓每位讀者的瀏覽器以讀者自己的位址去請求它。若封鎖這些請求，任何網頁都能讓您的訪客遭到封鎖。

## 瀏覽器會送出什麼 {#what-browsers-send}

瀏覽器會在 `Sec-Fetch-Site` 中標示請求的來源：

| 值 | 請求 |
|---|---|
| `same-origin` | 來自您自己的網頁。 |
| `none` | 直接輸入的網址或書籤。 |
| `same-site` | 來自同一網站的其他來源（同層的子網域）。 |
| `cross-site` | 來自任何其他網站。 |

預設情況下，為其他網站或來源發出的請求（`cross-site` 或 `same-site`）會被拒絕並記錄至日誌，但不會封鎖任何人。每個階段都有一個開關可讓這類請求也遭到封鎖：`checks.HoneypotConfig` 與 `checks.ProbeConfig` 中的 `BanCrossSite`（對應執行時設定 `honeypot.ban_cross_site` 與 `probes.ban_cross_site`），兩者預設皆為 false：

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## 這個開關 {#the-switch}

- **關閉**（預設）：沒有人能透過嵌入該 URL 讓您的訪客遭到封鎖。不過此標頭是由用戶端自行宣告的，因此每次請求都送出 `Sec-Fetch-Site: cross-site` 的掃描器，每次都會被拒絕，卻永遠不會被封鎖。
- **開啟**：這類掃描器會遭到封鎖；同樣地，任何被某個網頁誘使瀏覽器請求該 URL 的訪客（透過圖片、連結 ping、預先擷取或被點擊的連結），無論該網頁位於哪個網站，只要該網頁仍在線上，也都會遭到封鎖。

此開關只能攔下偽造 `cross-site` 的單純掃描器。若掃描器送出的是與直接輸入網址相同的標頭（`Sec-Fetch-Site: none` 搭配 `Sec-Fetch-Dest: document`），則無論開關如何設定，每次都會被拒絕並記錄至日誌，但永遠不會被封鎖：因為使用者貼上該 URL 時送出的標頭完全相同。

## 為何有兩個開關 {#why-there-are-two-switches}

兩個開關之所以分開，是因為兩者的風險程度不同。探測路徑人人皆知，因此任何網頁都能嵌入。誘捕陷阱則隱藏在您的指令碼中，網頁必須先讀取您的打包檔案才能找到；因此開啟誘捕陷阱的開關代價較低。除非這類掃描器對您造成的困擾大於上述風險，否則請讓掃描器探測的開關保持關閉。

太舊而不會送出 `Sec-Fetch-*` 的瀏覽器（2023 年之前的 Safari），無論開關如何設定都會像掃描器一樣遭到封鎖。

## 延伸閱讀 {#see-also}

- [誘捕陷阱](honeypot.md#hits-that-do-not-ban)：誘捕陷阱拒絕但不封鎖的其他命中情況。
- [掃描器探測](scanner-probes.md#hits-that-do-not-ban)。
