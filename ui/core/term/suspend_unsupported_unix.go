//go:build unix && !linux && !darwin && !freebsd

package term

import "errors"

func suspendProcess() error {
	// The stop could arrive after Hand has taken the terminal back.
	return errors.ErrUnsupported
}
