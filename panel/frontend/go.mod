// This folder is the panel's frontend (React, built with Node), not Go. The
// go.mod keeps it, and node_modules/ (where npm packages may ship .go
// files), out of github.com/terrylinooo/shieldon.go: "go vet ./..." and
// "go test ./..." do not descend into a nested module.
module github.com/terrylinooo/shieldon.go/panel/frontend

go 1.24
