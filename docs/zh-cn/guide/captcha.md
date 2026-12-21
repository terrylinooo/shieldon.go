# 验证码驱动 {#captcha-drivers}

[全部文档](README.md)

被质询的访客会看到一个带有验证码的页面。完成验证后，其临时封禁随即解除，过滤器计数也会重新开始，因此下一次请求可以正常通过。本页对比各个驱动，说明自托管驱动如何保管令牌，并介绍工作量证明（PoW）与滑块拼图：它们各自能证明什么、拦不住什么，以及会带来哪些开销。

## 选择驱动 {#choosing-a-driver}

每个驱动都实现了 `captcha.Captcha` 接口；将其作为 `Options.Captcha` 传给[中间件](middleware.md)即可。

| 驱动 | 构造函数 | 访客需要做什么 | 第三方 |
|---|---|---|---|
| 图片验证码 | `captcha.NewImageCaptcha` | 输入服务器端绘制的图片中的字符。 | 无。 |
| 工作量证明（PoW） | `captcha.NewProofOfWorkCaptcha` | 什么都不用做：浏览器计算片刻后自动提交表单。 | 无。 |
| 滑块拼图 | `captcha.NewSliderCaptcha` | 将拼图块拖入图片中的缺口（也可使用方向键）。 | 无。 |
| reCAPTCHA v2、v3 | `captcha.NewReCaptcha`、`captcha.NewReCaptchaV3` | 勾选 Google 的复选框，或什么都不用做（v3 在后台评分）。 | Google。 |
| Turnstile | `captcha.NewTurnstile` | 通常什么都不用做，由 Cloudflare 判定。 | Cloudflare。 |

- 自托管驱动需要传入一个至少 16 字节的密钥（请勿写在代码中）、计数器存储和一个时钟，以及基于 `DefaultImageOptions()`、`DefaultProofOfWorkOptions()` 或 `DefaultSliderOptions()` 调整的选项。图片使用标准库绘制，无需任何 C 库或字体文件。
- reCAPTCHA 和 Turnstile 需要传入你的站点密钥、私密密钥，以及一个负责向服务商校验答案的 `contracts.FormPoster`：`captcha.NewHTTPFormPoster(nil)` 发送请求时超时时间为 5 秒，且不跟随重定向；如需修改其中任何一项，请传入你自己的 `*http.Client`。
- 使用 reCAPTCHA v3 时，评分低于 `MinScore`（0.5）的访客没有可退而求其次的拼图，在封禁到期之前会一直验证失败，因此对于用户必须能够访问的页面，请勿单独依赖它。
- 服务商的脚本必须得到你的 Content-Security-Policy 放行；请通过 `captcha.FormOptions.Nonce`（即中间件的 `FormOptions` 选项）传入页面的 nonce。

自定义驱动需实现 `captcha.Captcha`：`Form` 返回需要放入表单的字段，`Verify` 校验提交上来的字段。如果需要样式表，还需实现 `captcha.HasStyles`。

## 自托管令牌 {#self-hosted-tokens}

三个自托管驱动都不保存会话：表单中携带一个与访客 IP 绑定的令牌，仅可尝试一次，使用后即在计数器存储中作废，并以你提供的密钥签名。部署在多台服务器上时，每台服务器都需要使用相同的密钥和同一个计数器存储；请参阅[存储](storage.md)。令牌与答案均采用恒定时间比较。

## 工作量证明 {#proof-of-work}

工作量证明沿用了 [ALTCHA](https://altcha.org/) 的思路：页面公布一个随机盐值与一个秘密数字拼接后的 SHA-256 哈希，浏览器中的脚本逐个尝试数字直到找到该数字，然后提交表单；服务器只需计算一次哈希即可校验答案。脚本以内联方式嵌入页面，在 HTTP 页面上同样如此；不依赖任何外部文件、Cookie，也不做任何跟踪。

- 它证明的是客户端能够运行 JavaScript，消耗 CPU 并不是目的。脚本化求解器（用原生代码执行同样的搜索）每个令牌只需花费几毫秒，而求解成功会解除质询并重新开始计数，因此这类客户端只能靠针对答案提交的速率限制来遏制，升级封禁同样抓不住它。若要阻止爬虫抓取，请使用图片验证码、Turnstile 或 reCAPTCHA。
- `MaxNumber` 用于设置难度，即浏览器最多尝试的数字个数（1,000 至 10,000,000）。在默认值 250,000 下，最坏情况的耗时约为：桌面版 Chrome 约 0.3 秒，中端手机 1 至 1.5 秒，老旧低端手机约 3 秒；平均耗时约为其一半。`MaxNumber` 翻倍，所有耗时也随之翻倍。
- 若启用了 Content-Security-Policy，页面必须传入其 nonce，否则脚本会被拦截。图片验证码则无需任何脚本。

## 滑块拼图 {#slider-puzzle}

滑块拼图沿用了 [rc-slider-captcha](https://github.com/caijf/rc-slider-captcha) 的交互方式：图片上挖出一个拼图形状的缺口，访客用鼠标、手指或触控笔将拼图块拖入缺口，也可以用方向键移动拼图块，再按 Enter 键或点击按钮提交。

### 它拦不住什么 {#what-it-does-not-stop}

相比图片验证码，它的优势仅在于触屏设备上更易用，仅此而已：

- **盲猜**：脚本完全不看图片，随便提交一个可达范围内的 x 坐标，其成功率为 (2 × 容差 + 1) / 位置总数：默认设置下约为 5%。构造函数会拒绝成功率高于 6% 的选项。
- **定位缺口**：缺口在图片中清晰可见，模板匹配、边缘检测或视觉模型都能找到它。
- **伪造拖动**：拖动检查（至少持续 `MinDuration` 毫秒；指针轨迹不能是匀速的笔直直线）是在访客浏览器中完成的，因此机器人可以发送任何能通过检查的数据。

### 失误次数限制 {#the-miss-limit}

真正能遏制脚本的是**失误次数限制**：答错 `MaxMisses` 次（3 次）后，该客户端（与过滤器的识别方式相同：一个 IPv4 地址，或一个前缀长度为 `IPv6Prefix` 位的 IPv6 网段）需等待最多 `MissWindow` 秒（600 秒），其表单会提示需要等待几分钟。只有携带真实令牌的答案才会被计数，因此任何人都无法借此锁定其他地址。

代价是：**同一地址后的所有人都算作同一个客户端**。使用运营商 NAT、处于同一办公室或共享同一学校 /64 网段的访客共用这个地址；只要其中一人答错三次，该地址下所有被质询的访客都得等待。你可以调高 `MaxMisses`、缩短 `MissWindow`，或将 `MaxMisses` 设为 0 关闭该限制；对于大量访客共享地址的站点，也可以改用其他驱动。

### 尺寸、图片与开销 {#size-pictures-and-cost}

图片尺寸为 `Width` × `Height`（320 × 160），拼图块尺寸为 `PieceSize`（50）。每个表单会绘制两张图片，以 `data:` URI 内联嵌入（页面约 30 KB）。`Backgrounds` 可接收你自己的图片（JPEG、PNG 或 GIF 文件路径），并自动裁剪以适配尺寸。大图在首次使用时会被解码；缩放至拼图尺寸两倍的副本会保存在进程内存中，若设置了 `CacheDirectory`，还会写入磁盘供其他进程使用。

### 样式与无障碍访问 {#styles-and-accessibility}

滑块实现了 `captcha.HasStyles`：中间件会将 `Styles()` 放入页面的 `<head>` 中（`middleware.Page.Styles`）；如果使用自己的页面，也必须这样做。拖动手柄带有 `role="slider"` 及其当前值，获得焦点时会朗读键盘操作说明。看不见图片的访客无法完成验证：请在质询页面上提供联系方式链接，或改用其他驱动。

## 延伸阅读 {#see-also}

- [工作原理](how-it-works.md#bans)：验证码可解除的临时封禁。
- [中间件](middleware.md#the-pages)：质询页面。
