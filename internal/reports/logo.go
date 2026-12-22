package reports

import (
	_ "embed"
	"encoding/base64"
	"sync"
)

//go:embed assets/tejonmap-logo.png
var tejonLogoPNG []byte

var (
	logoURIOnce sync.Once
	logoDataURI string
)

// LogoDataURI returns the embedded TejonMap PNG logo as an offline data URI.
func LogoDataURI() string {
	logoURIOnce.Do(func() {
		logoDataURI = "data:image/png;base64," + base64.StdEncoding.EncodeToString(tejonLogoPNG)
	})
	return logoDataURI
}
