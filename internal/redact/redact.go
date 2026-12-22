// Package redact scrubs sensitive details from errors before they are logged or shown.
package redact

import (
	"errors"
	"net/url"
	"regexp"
)

var pathRe = regexp.MustCompile(`/(?:home|var|etc|tmp|opt|usr|root|mnt|run|srv)\S*`)

// Path replaces absolute filesystem paths with "<path>" and caps the length, so
// server-side error strings don't leak paths (or grow unbounded) through the UI.
func Path(s string) string {
	s = pathRe.ReplaceAllString(s, "<path>")
	const maxLen = 160
	if len(s) > maxLen {
		s = s[:maxLen] + "…"
	}
	return s
}

// URL unwraps a *url.Error to its cause, because the URL in its message can
// carry keys and passwords.
func URL(err error) error {
	if uerr, ok := errors.AsType[*url.Error](err); ok {
		return uerr.Err
	}
	return err
}
