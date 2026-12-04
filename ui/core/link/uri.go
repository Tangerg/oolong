package link

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

// FileURI encodes an absolute filesystem path without consulting the local OS.
// host is the origin of a POSIX or drive path. A backslash UNC path supplies its
// own authority. A leading slash keeps POSIX semantics, including literal
// backslashes. Relative and device paths return errors.ErrUnsupported.
func FileURI(host, path string) (string, error) {
	location := url.URL{Scheme: "file", Host: host, Path: path}
	if strings.HasPrefix(path, "/") {
		return location.String(), nil
	}
	if drivePrefixLength(path) == 0 && !strings.HasPrefix(path, `\\`) && !strings.HasPrefix(path, `\??\`) {
		return "", errors.ErrUnsupported
	}
	path = strings.ReplaceAll(path, `\`, "/")
	for _, prefix := range []string{"//?/", "//./", "/??/"} {
		if device, ok := strings.CutPrefix(path, prefix); ok {
			kind, rest, _ := strings.Cut(device, "/")
			switch {
			case strings.EqualFold(kind, "UNC"):
				path = "//" + rest
			case drivePrefixLength(device) == 2:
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
		if drivePrefixLength(path) == 0 || len(path) < 3 || path[2] != '/' {
			return "", errors.ErrUnsupported
		}
		location.Path = "/" + path
	}
	return location.String(), nil
}
