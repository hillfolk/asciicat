package i18n

import (
	"context"
	"os/exec"
	"time"
)

// SystemLanguage is the first language in the macOS language preferences, or
// "" when it cannot be read.
func SystemLanguage() string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return ""
	}
	return firstAppleLanguage(string(out))
}
