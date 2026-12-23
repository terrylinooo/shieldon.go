package panel_test

import (
	"log"
	"net/http"
	"os"

	"github.com/terrylinooo/shieldon.go/panel"
)

// The admin panel of README.md, mounted at /shieldon beside the site. The
// accounts live in a file the admin command shares:
//
//	shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
func Example() {
	p, err := panel.New(panel.Options{
		// 32 random bytes or more, the same on every restart:
		// openssl rand -base64 48
		SecretKey:    []byte(os.Getenv("SHIELDON_PANEL_KEY")),
		Accounts:     panel.NewFileAccountStore("/var/lib/myapp/panel-accounts.json"),
		CookieSecure: true,
		AppName:      "My shop",
	})
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(p.Path()+"/", p) // "/shieldon/": the pages, the API, the built files
	mux.Handle(p.Path(), p)     // "/shieldon" itself
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("hello")) })
	_ = http.ListenAndServe(":8080", mux)
}
