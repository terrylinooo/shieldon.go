package panel

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestASessionIsRenewedWithANewID(t *testing.T) {
	ctx := context.Background()
	store := NewMemorySessionStore(func() time.Time { return seedNow })
	s := &sessions{store: store, secret: testSecret, lifetime: time.Minute, cookie: "c", path: "/p"}

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/p", nil)
	v, _ := s.start(r)
	first := v.id
	s.renew(v) // a new visit has no old id to forget
	if len(v.oldKeys) != 0 || v.id == first {
		t.Fatalf("got %+v", v)
	}
	_ = s.save(w, r, v)
	r = httptest.NewRequest("GET", "/p", nil)
	r.AddCookie(w.Result().Cookies()[0])
	v, _ = s.start(r)
	old := v.id
	v.data.UserID = 5
	s.renew(v)
	w = httptest.NewRecorder()
	if err := s.save(w, r, v); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.Load(ctx, s.key(old)); found {
		t.Fatal("the old id still works")
	}
	if got, found, _ := store.Load(ctx, s.key(v.id)); !found || got.UserID != 5 || w.Result().Cookies()[0].Value != v.id {
		t.Fatalf("got %+v", got)
	}
	// The keys the store sees are not the ids.
	if s.key(v.id) == v.id || len(s.key(v.id)) != 64 {
		t.Fatal("the store sees the id")
	}

	broken := &sessions{store: brokenSessions{SessionStore: store, delete: true}, secret: testSecret, lifetime: time.Minute, cookie: "c", path: "/p"}
	broken.renew(v)
	if err := broken.save(httptest.NewRecorder(), r, v); !errors.Is(err, errBroken) {
		t.Fatalf("got %v", err)
	}
}

func TestAnUnknownCookieStartsANewSession(t *testing.T) {
	f := newFixture(t)
	w := f.do("GET", "/shieldon/login", nil, &http.Cookie{Name: DefaultCookieName, Value: "forged"})
	if c := w.Result().Cookies(); len(c) != 1 || c[0].Value == "forged" {
		t.Fatalf("got %v", c)
	}
}

// unreadable lists bad.js but cannot open it.
type unreadable struct{ fstest.MapFS }

func (u unreadable) Open(name string) (fs.File, error) {
	if name == "bad.js" {
		return nil, fs.ErrPermission
	}
	return u.MapFS.Open(name)
}

func (u unreadable) ReadFile(name string) ([]byte, error) {
	if name == "bad.js" {
		return nil, fs.ErrPermission
	}
	return u.MapFS.ReadFile(name)
}

func buildFS(manifest string, extra ...string) fstest.MapFS {
	fsys := fstest.MapFS{
		"manifest.json":        {Data: []byte(manifest)},
		"favicon.svg":          {Data: []byte("<svg/>")},
		"favicon-32.png":       {Data: []byte("png")},
		"apple-touch-icon.png": {Data: []byte("png")},
		"assets/main.js":       {Data: []byte("js")},
		"assets/main.css":      {Data: []byte("css")},
	}
	for _, name := range extra {
		fsys[name] = &fstest.MapFile{Data: []byte(name)}
	}
	return fsys
}

const goodManifest = `{"src/main.tsx":{"file":"assets/main.js","css":["assets/main.css"]}}`

func TestReadsTheBuildAsTheManifestNamesIt(t *testing.T) {
	a, err := loadAssets(buildFS(goodManifest, "assets/font.woff2", "robots.unknown"))
	if err != nil || a.script != "assets/main.js" || len(a.styles) != 1 || a.styles[0] != "assets/main.css" {
		t.Fatalf("got %+v, %v", a, err)
	}
	if _, served := a.files["manifest.json"]; served || len(a.files) != 7 {
		t.Fatalf("files %v", a.files)
	}
	for name, fsys := range map[string]fs.FS{
		"no manifest":   fstest.MapFS{},
		"not json":      buildFS("{"),
		"no entry":      buildFS(`{"src/other.tsx":{"file":"x.js"}}`),
		"empty entry":   buildFS(`{"src/main.tsx":{"file":""}}`),
		"missing style": buildFS(`{"src/main.tsx":{"file":"assets/main.js","css":["assets/gone.css"]}}`),
		"missing icon":  func() fs.FS { f := buildFS(goodManifest); delete(f, "favicon.svg"); return f }(),
		"unreadable":    unreadable{buildFS(goodManifest, "bad.js")},
	} {
		if _, err := loadAssets(fsys); !errors.Is(err, ErrAssets) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestTheCompiledBuildHasThePanelsEntry(t *testing.T) {
	a, err := loadAssets(distFS)
	if err != nil || !strings.HasPrefix(a.script, "assets/main-") || len(a.styles) == 0 {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestServesTheBuiltFiles(t *testing.T) {
	f := newFixture(t)
	a, err := loadAssets(buildFS(goodManifest, "assets/font.woff2", "notes.unknown"))
	if err != nil {
		t.Fatal(err)
	}
	f.panel.assets = a
	for target, want := range map[string][2]string{
		"/shieldon/static/assets/main.js":       {"text/javascript; charset=utf-8", "public, max-age=31536000, immutable"},
		"/shieldon/static/assets/main.css":      {"text/css; charset=utf-8", "public, max-age=31536000, immutable"},
		"/shieldon/static/assets/font.woff2":    {"font/woff2", "public, max-age=31536000, immutable"},
		"/shieldon/static/favicon.svg":          {"image/svg+xml", "public, max-age=3600"},
		"/shieldon/static/apple-touch-icon.png": {"image/png", "public, max-age=3600"},
		"/shieldon/static/notes.unknown":        {"application/octet-stream", "public, max-age=3600"},
	} {
		w := f.do("GET", target, nil)
		h := w.Header()
		if w.Code != 200 || h.Get("Content-Type") != want[0] || h.Get("Cache-Control") != want[1] || h.Get("X-Content-Type-Options") != "nosniff" ||
			h.Get("ETag") == "" || h.Get("X-Frame-Options") != "DENY" || len(w.Result().Cookies()) != 0 {
			t.Errorf("%s: %d %v", target, w.Code, h)
		}
	}
	w := f.do("GET", "/shieldon/static/assets/main.js", nil)
	if w.Body.String() != "js" {
		t.Fatalf("got %q", w.Body)
	}
	if again := f.do("GET", "/shieldon/static/assets/main.js", map[string]string{"If-None-Match": w.Header().Get("ETag")}); again.Code != http.StatusNotModified {
		t.Fatalf("got %d", again.Code)
	}
	for _, target := range []string{"/shieldon/static/manifest.json", "/shieldon/static/", "/shieldon/static/assets", "/shieldon/static/../panel.go"} {
		if w := f.do("GET", target, nil); w.Code != 404 {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
	// The real build, under its hashed name.
	real := newFixture(t)
	if w := real.do("GET", "/shieldon/static/"+real.panel.assets.script, nil); w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("got %d", w.Code)
	}
}

func TestExpectsJSONAsLaravelDoes(t *testing.T) {
	for _, c := range []struct {
		headers map[string]string
		want    bool
	}{
		{map[string]string{}, false},
		{map[string]string{"Accept": "application/json"}, true},
		{map[string]string{"Accept": "application/problem+json"}, true},
		{map[string]string{"Accept": "text/html,application/xhtml+xml"}, false},
		{map[string]string{"Accept": "text/html;q=0.5, application/json"}, true},
		{map[string]string{"Accept": "application/json;q=0, text/html"}, false},
		{map[string]string{"Accept": "application/json;q=0.4, text/html;q=0.9"}, false},
		{map[string]string{"Accept": "application/json;level=1;q=x"}, true},
		{map[string]string{"Accept": " , APPLICATION/JSON"}, true},
		{map[string]string{"X-Requested-With": "XMLHttpRequest"}, true},
		{map[string]string{"X-Requested-With": "XMLHttpRequest", "Accept": "*/*"}, true},
		{map[string]string{"X-Requested-With": "XMLHttpRequest", "Accept": "*"}, true},
		{map[string]string{"X-Requested-With": "XMLHttpRequest", "Accept": "text/html"}, false},
		{map[string]string{"X-Requested-With": "XMLHttpRequest", "X-PJAX": "true"}, false},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		for k, v := range c.headers {
			r.Header.Set(k, v)
		}
		if got := expectsJSON(r); got != c.want {
			t.Errorf("%v: got %v", c.headers, got)
		}
	}
}

func TestTextDirection(t *testing.T) {
	for locale, want := range map[string]string{
		"en": "ltr", "ar": "rtl", "ar_SA": "rtl", "he-IL": "rtl", "fa_IR": "rtl", "zh_TW": "ltr",
		"az-Arab": "rtl", "ug-Latn": "ltr", "ug": "rtl", "en-u-nu-arab": "ltr", "ar-x-test": "rtl", "en-1234": "ltr", "": "ltr",
	} {
		if got := textDirection(locale); got != want {
			t.Errorf("%q: got %s", locale, got)
		}
	}
}
