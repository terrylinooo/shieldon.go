package branding

import "encoding/base64"

// Tiny real images (2 x 1 pixels) and SVGs for the logo tests
// (tests/Core/Fakes/LogoFiles.php).
const logoSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="#08796d"/></svg>`

func logoDecode(s string) []byte {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

func logoPNG() []byte {
	return logoDecode("iVBORw0KGgoAAAANSUhEUgAAAAIAAAABAQMAAADO7O3JAAAAA1BMVEUKfW/tccN+AAAACklEQVQI12NgAAAAAgAB4iG8MwAAAABJRU5ErkJggg==")
}

func logoJPEG() []byte {
	return logoDecode("/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDABALDA4MChAODQ4SERATGCgaGBYWGDEjJR0oOjM9PDkzODdASFxOQERXRTc4UG1RV19iZ2hnPk1xeXBkeFxlZ2P/2wBDARESEhgVGC8aGi9jQjhCY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2P/wAARCAABAAIDASIAAhEBAxEB/8QAFQABAQAAAAAAAAAAAAAAAAAAAAX/xAAUEAEAAAAAAAAAAAAAAAAAAAAA/8QAFQEBAQAAAAAAAAAAAAAAAAAAAwX/xAAUEQEAAAAAAAAAAAAAAAAAAAAA/9oADAMBAAIRAxEAPwCWAZFf/9k=")
}

func logoWebP() []byte {
	return logoDecode("UklGRjYAAABXRUJQVlA4ICoAAABwAQCdASoCAAEAAgA0JaACdAFAAAD+71EuBJWrC9/87B/96P/THqIAAAA=")
}

func logoGIF() []byte {
	return logoDecode("R0lGODlhAgABAPAAAAp9bwAAACH5BAAAAAAALAAAAAACAAEAAAICBAoAOw==")
}
