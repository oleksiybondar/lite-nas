package main

import (
	"testing"

	"lite-nas/services/share-managers/internal/sharesource"
)

// TestSourcePolicy checks protected paths, their ancestors and similarly named siblings.
func TestSourcePolicy(t *testing.T) {
	b := broker{protected: []string{"/etc", "/pool/private"}}
	for path, want := range map[string]string{
		"/":                  sharesource.Invalid,
		"/testpool":          "",
		"/testpool/папка":    "",
		"/pool":              sharesource.Protected,
		"/pool/private/docs": sharesource.Protected,
		"/pool/private-data": "",
		"/etc":               sharesource.Protected,
		"/testpool/../etc":   sharesource.Invalid,
		"/testpool//sub":     sharesource.Invalid,
	} {
		if got := b.check(path); got != want {
			t.Errorf("%s: check = %q, want %q", path, got, want)
		}
	}
}
