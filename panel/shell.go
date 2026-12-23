package panel

import (
	"bytes"
	"encoding/json"
	"html/template"
	"net/http"
	"slices"
	"strings"

	"github.com/terrylinooo/shieldon.go/branding"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// bootstrap is the shell's settings for the frontend (ShellBootstrap in
// contracts/panel/openapi.json).
type bootstrap struct {
	BasePath  string    `json:"basePath"`
	APIPath   string    `json:"apiPath"`
	CSRFToken *string   `json:"csrfToken"`
	Locale    string    `json:"locale"`
	AppName   string    `json:"appName"`
	Logo      logoState `json:"logo"`
	Auth      string    `json:"auth"`
}

// logoState is LogoState: the logo at the top left.
type logoState struct {
	URL      *string `json:"url"`
	Custom   bool    `json:"custom"`
	MaxBytes int     `json:"max_bytes"`
}

// defaultLogo is Shieldon's own logo, which a guest always gets.
func defaultLogo() logoState { return logoState{MaxBytes: branding.MaxLogoBytes} }

// shellTexts are the shell's few words, by locale (PHP's
// resources/lang/*/panel.php): the page's title, the note shown until the
// frontend runs, and the one shown without JavaScript.
var shellTexts = map[string][2]string{
	"ar":    {"جارٍ تحميل لوحة تحكم Shieldon…", "تتطلب لوحة تحكم Shieldon تفعيل JavaScript. فعّله ثم أعِد تحميل الصفحة."},
	"de":    {"Shieldon-Panel wird geladen…", "Das Shieldon-Panel benötigt JavaScript. Aktivieren Sie es und laden Sie die Seite neu."},
	"en":    {"Loading the Shieldon panel…", "The Shieldon panel needs JavaScript. Turn it on and reload the page."},
	"es":    {"Cargando el panel de Shieldon…", "El panel de Shieldon necesita JavaScript. Actívelo y recargue la página."},
	"fr":    {"Chargement du panneau Shieldon…", "Le panneau Shieldon nécessite JavaScript. Activez-le et rechargez la page."},
	"id":    {"Memuat panel Shieldon…", "Panel Shieldon memerlukan JavaScript. Aktifkan JavaScript, lalu muat ulang halaman."},
	"it":    {"Caricamento del pannello di Shieldon…", "Il pannello di Shieldon richiede JavaScript. Attivalo e ricarica la pagina."},
	"ja":    {"Shieldon 管理パネルを読み込んでいます…", "Shieldon 管理パネルには JavaScript が必要です。有効にしてからページを再読み込みしてください。"},
	"ko":    {"Shieldon 패널을 불러오는 중…", "Shieldon 패널을 사용하려면 JavaScript가 필요합니다. JavaScript를 켠 뒤 페이지를 새로고침하세요."},
	"pt_BR": {"Carregando o painel do Shieldon…", "O painel do Shieldon precisa de JavaScript. Ative-o e recarregue a página."},
	"ru":    {"Загрузка панели Shieldon…", "Для панели Shieldon нужен JavaScript. Включите его и перезагрузите страницу."},
	"tr":    {"Shieldon paneli yükleniyor…", "Shieldon paneli için JavaScript gerekir. JavaScript'i açıp sayfayı yeniden yükleyin."},
	"vi":    {"Đang tải bảng quản trị Shieldon…", "Bảng quản trị Shieldon cần JavaScript. Hãy bật JavaScript và tải lại trang."},
	"zh_CN": {"正在加载 Shieldon 管理面板…", "Shieldon 管理面板需要 JavaScript。请启用后重新加载页面。"},
	"zh_TW": {"正在載入 Shieldon 管理面板…", "Shieldon 管理面板需要 JavaScript。請開啟後重新載入頁面。"},
}

// textDirection returns "rtl" for a locale written right to left and
// "ltr" otherwise (PHP TextDirection::of): a script subtag decides when
// there is one ("az-Arab", "ug-Latn"), the language otherwise.
func textDirection(locale string) string {
	subtags := strings.Split(phpstr.Lower(strings.ReplaceAll(locale, "_", "-")), "-")
	for _, subtag := range subtags[1:] {
		// Extensions (-u-nu-latn, -x-...) start with a one-letter
		// singleton; a script subtag comes before them, four letters.
		if len(subtag) == 1 {
			break
		}
		if len(subtag) == 4 && strings.Trim(subtag, "abcdefghijklmnopqrstuvwxyz") == "" {
			if slices.Contains([]string{"arab", "hebr", "thaa", "syrc", "nkoo", "adlm", "rohg"}, subtag) {
				return "rtl"
			}
			return "ltr"
		}
	}
	if slices.Contains([]string{"ar", "fa", "he", "iw", "ur", "ps", "sd", "ckb", "ug", "yi", "dv"}, subtags[0]) {
		return "rtl"
	}
	return "ltr"
}

// shellTemplate is PHP's resources/views/panel.blade.php. The notes'
// styles are in a style element with the CSP nonce, not in style
// attributes, so a policy without 'unsafe-inline' allows them. The built
// files cannot go missing (they are compiled in), so the PHP shell's alert
// about unpublished files, and its .shieldon-shell-alert styles, have no
// counterpart.
var shellTemplate = template.Must(template.New("shell").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}" dir="{{.Dir}}">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="robots" content="noindex, nofollow">
    <meta name="color-scheme" content="light">
    <link rel="icon" type="image/png" sizes="32x32" href="{{.Icon}}">
    <link rel="icon" type="image/svg+xml" sizes="any" href="{{.VectorIcon}}">
    <link rel="apple-touch-icon" href="{{.TouchIcon}}">
    <title>Shieldon</title>
    <style{{if .Nonce}} nonce="{{.Nonce}}"{{end}}>
        :root { color-scheme: light; }
        .shieldon-shell-note { margin: 1rem; font-family: system-ui, sans-serif; }
    </style>
{{- range .Styles}}
    <link rel="stylesheet" href="{{.}}"{{if $.Nonce}} nonce="{{$.Nonce}}"{{end}}>
{{- end}}
</head>
<body>
    <div id="shieldon-panel">
        <p class="shieldon-shell-note">{{.Loading}}</p>
    </div>
    <noscript><p class="shieldon-shell-note">{{.NoScript}}</p></noscript>
    <script type="application/json" id="shieldon-panel-config">{{.Config}}</script>
    <script type="module" src="{{.Script}}"{{if .Nonce}} nonce="{{.Nonce}}"{{end}}></script>
</body>
</html>
`))

type shellPage struct {
	Lang, Dir                   string
	Icon, VectorIcon, TouchIcon string
	Styles                      []string
	Script                      string
	Nonce                       string
	Loading, NoScript           string
	Config                      template.JS
}

// shell answers a page of the panel: the HTML shell with config, kept out
// of caches and search engines.
func (p *Panel) shell(r *http.Request, config bootstrap) reply {
	texts, found := shellTexts[p.locale]
	if !found {
		texts = shellTexts["en"]
	}
	// json.Marshal writes <, > and & as \u escapes, so the JSON cannot
	// close the script element; nothing in bootstrap fails to encode.
	data, _ := json.Marshal(config)
	static := func(name string) string { return p.path + staticPrefix + name }
	styles := make([]string, len(p.assets.styles))
	for i, style := range p.assets.styles {
		styles[i] = static(style)
	}
	page := shellPage{
		Lang:       strings.ReplaceAll(p.locale, "_", "-"),
		Dir:        textDirection(p.locale),
		Icon:       static(assetIcon),
		VectorIcon: static(assetVectorIcon),
		TouchIcon:  static(assetTouchIcon),
		Styles:     styles,
		Script:     static(p.assets.script),
		Loading:    texts[0],
		NoScript:   texts[1],
		// The JSON is trusted: it comes from json.Marshal above.
		Config: template.JS(data),
	}
	if p.nonce != nil {
		page.Nonce = p.nonce(r)
	}
	var body bytes.Buffer
	// The template's values are all strings it escapes: it cannot fail.
	_ = shellTemplate.Execute(&body, page)
	return func(w http.ResponseWriter) {
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-store, private")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body.Bytes())
	}
}
