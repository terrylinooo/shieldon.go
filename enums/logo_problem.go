package enums

// LogoProblem is why a file was refused as a logo
// (branding.InvalidLogoError.Problem), so a form can word the refusal in the
// reader's language.
type LogoProblem string

const (
	// LogoProblemTooLarge: larger than the limit.
	LogoProblemTooLarge LogoProblem = "too_large"
	// LogoProblemUnsupported: not a PNG, JPEG, WebP or SVG image, whatever
	// its name or declared type.
	LogoProblemUnsupported LogoProblem = "unsupported"
	// LogoProblemUnsafeSVG: an SVG with scripts, event handlers,
	// declarations or embedded documents.
	LogoProblemUnsafeSVG LogoProblem = "unsafe_svg"
)

// LogoProblems returns every LogoProblem in declaration order.
func LogoProblems() []LogoProblem {
	return []LogoProblem{LogoProblemTooLarge, LogoProblemUnsupported, LogoProblemUnsafeSVG}
}

// ParseLogoProblem returns the LogoProblem whose value is s.
func ParseLogoProblem(s string) (LogoProblem, bool) { return parse(s, LogoProblems()) }
