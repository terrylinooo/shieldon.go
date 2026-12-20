// Package branding checks a custom logo for an admin panel
// (src/Core/Branding in PHP).
package branding

import "github.com/terrylinooo/shieldon.go/enums"

// InvalidLogoError is a file refused as a logo (PHP InvalidLogo). Problem
// says why without parsing the message.
type InvalidLogoError struct {
	Problem enums.LogoProblem
	Message string
}

func (e *InvalidLogoError) Error() string { return e.Message }
