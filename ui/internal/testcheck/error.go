// Package testcheck ends a UI test when its setup fails.
package testcheck

import "testing"

func NoError(tb testing.TB, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
}
