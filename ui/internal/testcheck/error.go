// Package testcheck provides fatal setup checks for UI tests.
package testcheck

import "testing"

func NoError(tb testing.TB, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
}
