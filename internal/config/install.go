package config

import (
	"os"
	"strings"
)

// InstallToken mengembalikan kode pemasangan opsional (env INSTALL_TOKEN).
// Bila diisi, installer web meminta kode ini sebelum membuat admin pertama.
func InstallToken() string {
	return strings.TrimSpace(os.Getenv("INSTALL_TOKEN"))
}
