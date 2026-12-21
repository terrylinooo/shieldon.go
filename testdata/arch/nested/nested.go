// Package nested is a module of its own (it has a go.mod), like
// integration/: the rules skip it, so neither its third-party import nor
// its missing moduleImportsAllowed entry is reported.
package nested

import _ "example.com/dep"
