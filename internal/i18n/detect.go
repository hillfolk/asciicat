package i18n

import (
	"regexp"
	"strings"
)

// EnvLang is the environment variable that names the display language.
const EnvLang = "ASCIICAT_LANG"

// Parse reads a language tag or locale name such as "ko", "ko_KR.UTF-8" or
// "en-US". ok is false for anything that is neither Korean nor English.
func Parse(s string) (l Lang, ok bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexAny(s, "_-.@"); i >= 0 {
		s = s[:i]
	}
	switch s {
	case "ko", "kor", "korean":
		return Ko, true
	case "en", "eng", "english":
		return En, true
	}
	return En, false
}

// FromEnv picks the language when the user gave none on the command line:
// ASCIICAT_LANG if it names one, else Korean when the locale (LC_ALL,
// LC_MESSAGES, LANG) or the system language is Korean, else English. system
// reports the operating system's preferred language ("" when unknown); it is
// asked only when the locale is not Korean, because a macOS terminal often
// carries an English LANG on a Korean system.
func FromEnv(getenv func(string) string, system func() string) Lang {
	if l, ok := Parse(getenv(EnvLang)); ok {
		return l
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := getenv(name); v != "" {
			if l, ok := Parse(v); ok && l == Ko {
				return Ko
			}
			break // the first one that is set decides, as in POSIX
		}
	}
	if system != nil {
		if l, ok := Parse(system()); ok && l == Ko {
			return Ko
		}
	}
	return En
}

var langTagRe = regexp.MustCompile(`[A-Za-z]{2,3}(-[A-Za-z0-9]+)*`)

// firstAppleLanguage returns the first tag in the output of
// `defaults read -g AppleLanguages`, e.g. `("ko-KR", "en-US")` gives "ko-KR".
func firstAppleLanguage(out string) string {
	return langTagRe.FindString(out)
}
