package middleware

import (
	"html/template"
	"io"

	"github.com/terrylinooo/shieldon.go/inspection"
)

// Page is what the block and challenge pages show.
type Page struct {
	// Challenge is set for the challenge page, which shows Form; the
	// block page shows no form.
	Challenge bool
	// Status is the response's status code: 403, or 503 for a queue.
	Status int
	// Verdict and Visitor are the firewall's verdict and the visitor. Show
	// a visitor only Verdict.VisibleContext(), never Verdict.Context() or
	// Verdict.Detail(), which may describe your rules.
	Verdict *inspection.Verdict
	Visitor *inspection.Visitor
	// Form is the CAPTCHA's fields and scripts, an HTML fragment that goes
	// inside a <form method="post"> holding the hidden ChallengeField and
	// a submit button. Every value in it is escaped.
	Form string
	// Styles is the CAPTCHA's stylesheet (captcha.HasStyles), for a
	// <style> in the page's <head> with Nonce; "" for none.
	Styles string
	// Retry is set when the visitor's last answer failed.
	Retry bool
	// RetryAfter is how many seconds the visitor should wait, 0 when the
	// verdict does not say (the Retry-After header is set already).
	RetryAfter int
	// Lang is the page's language tag, such as "en" or "zh-TW".
	Lang string
	// Nonce is the page's CSP nonce, or "".
	Nonce string
}

// RenderFunc writes a page's HTML. The middleware sets the status and the
// headers; a render that fails is logged and replaced by a plain text
// page.
type RenderFunc func(w io.Writer, page Page) error

var pageTemplate = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>{{if .Challenge}}One more step{{else}}Access denied{{end}}</title>
{{if .Styles}}<style{{if .Nonce}} nonce="{{.Nonce}}"{{end}}>{{.Styles}}</style>
{{end}}</head>
<body>
<main>
{{if .Challenge -}}
<h1>One more step</h1>
<p>Please confirm that you are a person to continue.</p>
{{if .Retry}}<p role="alert">That answer did not work. Please try again.</p>
{{end}}<form method="post">
<input type="hidden" name="` + ChallengeField + `" value="1">
{{.Form}}
<button type="submit">Continue</button>
</form>
{{- else -}}
<h1>Access denied</h1>
<p>{{if eq .Status 503}}The site is busy. Please come back later.{{else}}Your request was blocked by the site's firewall.{{end}}</p>
{{if .RetryAfter}}<p>Please try again in {{.RetryAfter}} seconds.</p>
{{end}}
{{- end}}
</main>
</body>
</html>
`))

// pageData is Page as the template reads it: the form and the styles are
// trusted (the CAPTCHA escapes every value in them).
type pageData struct {
	Page
	Form   template.HTML
	Styles template.CSS
}

// DefaultRender writes a plain English page with html/template. Pass a
// RenderFunc of your own (Options.Render) for your site's look and
// languages.
func DefaultRender(w io.Writer, page Page) error {
	return pageTemplate.Execute(w, pageData{
		Page:   page,
		Form:   template.HTML(page.Form),
		Styles: template.CSS(page.Styles),
	})
}
