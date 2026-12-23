package panel

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// The built frontend (panel/frontend, `npm run build`), committed in
// panel/dist and compiled into the package, so the files cannot go
// missing and no one needs Node to use the panel. CI builds it again and
// fails when the build differs from the committed one.
//
//go:embed all:dist
var embedded embed.FS

// distFS is the built files; a variable so the tests can hand New a
// broken build.
var distFS = builtFiles()

func builtFiles() fs.FS {
	// fs.Sub fails only for an invalid path, which "dist" is not.
	sub, _ := fs.Sub(embedded, "dist")
	return sub
}

// The entry Vite's manifest names, and the favicons Vite copies from
// panel/frontend/public beside it under fixed names (PHP PanelAssets).
const (
	assetEntry      = "src/main.tsx"
	assetManifest   = "manifest.json"
	assetVectorIcon = "favicon.svg"
	assetIcon       = "favicon-32.png"
	assetTouchIcon  = "apple-touch-icon.png"
	// staticPrefix is where the panel serves the built files, under its
	// path. PHP's are copied to the app's public/vendor/shieldon instead.
	staticPrefix = "/static/"
)

// ErrAssets is wrapped by New's error when the built files are not a
// Vite build with the panel's entry.
var ErrAssets = errors.New("panel: the built frontend is unreadable")

// assets are the built files, read once: the entry and its stylesheets as
// the manifest names them, and every file by its path.
type assets struct {
	script string
	styles []string
	files  map[string]asset
}

type asset struct {
	data []byte
	etag string
}

type manifestEntry struct {
	File string   `json:"file"`
	CSS  []string `json:"css"`
}

func loadAssets(fsys fs.FS) (*assets, error) {
	raw, err := fs.ReadFile(fsys, assetManifest)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAssets, err)
	}
	var manifest map[string]manifestEntry
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrAssets, assetManifest, err)
	}
	entry, found := manifest[assetEntry]
	if !found || entry.File == "" {
		return nil, fmt.Errorf("%w: %s names no %s", ErrAssets, assetManifest, assetEntry)
	}
	a := &assets{script: entry.File, styles: entry.CSS, files: map[string]asset{}}
	err = fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == assetManifest {
			return err
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		a.files[name] = asset{data: data, etag: `"` + hex.EncodeToString(sum[:16]) + `"`}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAssets, err)
	}
	for _, name := range append([]string{entry.File, assetVectorIcon, assetIcon, assetTouchIcon}, entry.CSS...) {
		if _, found := a.files[name]; !found {
			return nil, fmt.Errorf("%w: %s is missing", ErrAssets, name)
		}
	}
	return a, nil
}

// contentTypes are the types of the files a Vite build holds; anything
// else is served as bytes.
var contentTypes = map[string]string{
	".js":    "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".webp":  "image/webp",
	".ico":   "image/x-icon",
	".woff2": "font/woff2",
	".json":  "application/json",
	".map":   "application/json",
	".txt":   "text/plain; charset=utf-8",
}

// serve answers GET {path}/static/{name}: a built file. The hashed files
// under assets/ are cached for good; the favicons, whose names are fixed,
// for an hour.
func (a *assets) serve(w http.ResponseWriter, r *http.Request, name string) {
	file, found := a.files[name]
	if !found {
		notFound(w, r)
		return
	}
	contentType, known := contentTypes[path.Ext(name)]
	if !known {
		contentType = "application/octet-stream"
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", file.etag)
	if strings.HasPrefix(name, "assets/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "public, max-age=3600")
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file.data))
}
