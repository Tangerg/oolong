package link_test

import (
	"errors"
	"os"
	"testing"

	"github.com/Tangerg/oolong/ui/core/link"
)

func TestFileURIUsesTheSourceFilesystemAuthority(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{`/work/a?#\b`, "file://workstation/work/a%3F%23%5Cb"},
		{`C:\work\a b`, "file://workstation/C:/work/a%20b"},
		{`\\server\share`, "file://server/share"},
		{`\\?\UNC\server\share\a b\%`, "file://server/share/a%20b/%25"},
		{`\\.\unc\server\share\work`, "file://server/share/work"},
		{`\??\D:\`, "file://workstation/D:/"},
	} {
		got, err := link.FileURI("workstation", tc.path)
		if err != nil || got != tc.want {
			t.Errorf("FileURI(%q) = %q, %v; want %q", tc.path, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		path string
		err  error
	}{
		{`\\.\PIPE\example`, errors.ErrUnsupported},
		{`\\?\Volume{123}\x`, errors.ErrUnsupported},
		{`\\?\C:relative`, errors.ErrUnsupported},
		{`\\server`, os.ErrInvalid},
		{`\\server\\file`, os.ErrInvalid},
	} {
		if got, err := link.FileURI("", tc.path); got != "" || !errors.Is(err, tc.err) {
			t.Errorf("FileURI(%q) = %q, %v; want %v", tc.path, got, err, tc.err)
		}
	}
}
