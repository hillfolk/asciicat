// Package i18n translates the user-facing text. The Korean text in the source
// is the message key: T returns it unchanged in Korean and looks up the
// catalog for any other language. The language is set once at startup, before
// anything is rendered.
package i18n

import (
	"fmt"
	"sync/atomic"
)

// Lang is a display language.
type Lang int32

// The supported languages. Korean is the zero value, so text is Korean until
// Set is called.
const (
	Ko Lang = iota
	En
)

func (l Lang) String() string {
	if l == En {
		return "en"
	}
	return "ko"
}

var current atomic.Int32

// Set chooses the language for every later T, F and Err.
func Set(l Lang) { current.Store(int32(l)) }

// Current is the language in use.
func Current() Lang { return Lang(current.Load()) }

// T returns ko in the current language. A message the catalog lacks stays
// Korean rather than disappearing.
func T(ko string) string {
	if Current() == En {
		if s, ok := en[ko]; ok {
			return s
		}
	}
	return ko
}

// TC is T for a message whose English depends on where it is used: the catalog
// entry "context|ko" wins over the plain one.
func TC(context, ko string) string {
	if Current() == En {
		if s, ok := en[context+"|"+ko]; ok {
			return s
		}
	}
	return T(ko)
}

// F formats the translated format with args.
func F(ko string, args ...any) string { return fmt.Sprintf(T(ko), args...) }

// Err is an error whose text is translated when it is read, so a package-level
// sentinel made before the language is known still reports in that language.
func Err(ko string) error { return &msgError{ko} }

type msgError struct{ ko string }

func (e *msgError) Error() string { return T(e.ko) }
