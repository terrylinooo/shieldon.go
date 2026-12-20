package enums

// LogoFormat is an image format a custom logo may be in (branding.Logo).
type LogoFormat string

const (
	LogoFormatPNG  LogoFormat = "png"
	LogoFormatJPEG LogoFormat = "jpeg"
	LogoFormatWebP LogoFormat = "webp"
	LogoFormatSVG  LogoFormat = "svg"
)

// LogoFormats returns every LogoFormat in declaration order.
func LogoFormats() []LogoFormat {
	return []LogoFormat{LogoFormatPNG, LogoFormatJPEG, LogoFormatWebP, LogoFormatSVG}
}

// ParseLogoFormat returns the LogoFormat whose value is s.
func ParseLogoFormat(s string) (LogoFormat, bool) { return parse(s, LogoFormats()) }

// MIMEType returns the Content-Type to serve the logo with ("" for an
// unknown format).
func (f LogoFormat) MIMEType() string {
	switch f {
	case LogoFormatPNG:
		return "image/png"
	case LogoFormatJPEG:
		return "image/jpeg"
	case LogoFormatWebP:
		return "image/webp"
	case LogoFormatSVG:
		return "image/svg+xml"
	}
	return ""
}
