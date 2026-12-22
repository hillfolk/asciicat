//go:build !darwin

package i18n

// SystemLanguage reports nothing here: off macOS the locale variables are the
// system's language setting.
func SystemLanguage() string { return "" }
