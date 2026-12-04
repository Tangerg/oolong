//go:build windows

package term

import (
	"errors"
	"strings"
	"testing"
)

func TestReportedUNCUsesShareAuthorityOnTheWire(t *testing.T) {
	var out strings.Builder
	w := NewWriter(WriterConfig{Destination: &out})
	terminal := &Terminal{writer: w}
	const unc = `\\server\share\a b`
	err := errors.Join(terminal.ReportDirectory(unc), terminal.ReportDirectory(`\\?\UNC\server\share\a b`))
	if err = errors.Join(err, w.Close(), w.Err()); err != nil {
		t.Fatal(err)
	}
	const want = "\x1b]7;file://server/share/a%20b\x1b\\"
	if out.String() != want+want {
		t.Fatalf("OSC 7 wire = %q", out.String())
	}
}
