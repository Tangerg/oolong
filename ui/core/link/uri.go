package link

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

// FileURI encodes an absolute path of any operating system. host is the origin of a POSIX
// or drive path; a UNC path names its own. A leading slash means POSIX, where a backslash
// is an ordinary character. Relative and device paths fail with [errors.ErrUnsupported].
func FileURI(host, path string) (string, error) {
	location := url.URL{Scheme: "file", Host: host, Path: path}
	if strings.HasPrefix(path, "/") {
		return location.String(), nil
	}
	if pathAnchorLength(path) == 0 {
		return "", errors.ErrUnsupported
	}
	path = strings.ReplaceAll(path, `\`, "/")
	for _, prefix := range []string{"//?/", "//./", "/??/"} {
		if device, ok := strings.CutPrefix(path, prefix); ok {
			kind, rest, _ := strings.Cut(device, "/")
			switch {
			case strings.EqualFold(kind, "UNC"):
				path = "//" + rest
			case drivePrefixLength(device) > 0:
				path = device
			default:
				return "", errors.ErrUnsupported
			}
			break
		}
	}
	if unc, ok := strings.CutPrefix(path, "//"); ok {
		server, shares, _ := strings.Cut(unc, "/")
		if server == "" || shares == "" || shares[0] == '/' {
			return "", os.ErrInvalid
		}
		location.Host, location.Path = server, "/"+shares
	} else {
		if drive := drivePrefixLength(path); drive == 0 || !strings.HasPrefix(path[drive:], "/") {
			return "", errors.ErrUnsupported
		}
		location.Path = "/" + path
	}
	return location.String(), nil
}
