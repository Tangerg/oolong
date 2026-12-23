package ssh

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	charmssh "charm.land/ssh"

	"github.com/Tangerg/oolong/ui/core/term"
)

var (
	// ErrNoPTY is returned for a session that did not ask for a terminal.
	ErrNoPTY      = errors.New("ssh: session has no PTY")
	ErrWindowSize = errors.New("ssh: invalid PTY window size")
	// ErrAllocatedPTY is returned if the server has created a PTY of its own for the
	// session, which then already reads the channel.
	ErrAllocatedPTY = errors.New("ssh: session's PTY is allocated by the server")
	// ErrLineFeed is returned for a frame with a line feed that does not follow a carriage
	// return. The server would change it, so nothing of the frame is written. The session
	// can go on.
	ErrLineFeed = errors.New("ssh: the session cannot carry a line feed")
)

// environment keeps the last value of each variable, as a process does.
type environment map[string]string

func newEnvironment(entries []string) environment {
	e := make(environment, len(entries)+1)
	for _, entry := range entries {
		name, value, ok := strings.Cut(entry, "=")
		if ok && name != "" {
			e[name] = value
		}
	}
	return e
}

func (e environment) set(name, value string) {
	if name != "" {
		e[name] = value
	}
}

func (e environment) lookup(name string) (string, bool) {
	value, ok := e[name]
	return value, ok
}

func exactly(session charmssh.Session) io.ReadWriter {
	return exactChannel{Reader: session, to: session}
}

type exactChannel struct {
	io.Reader
	to io.Writer
}

func (c exactChannel) Write(p []byte) (int, error) {
	if at := bareLineFeed(p); at >= 0 {
		return 0, fmt.Errorf("%w: byte %d: %w", ErrLineFeed, at, term.ErrFrameRefused)
	}
	return c.to.Write(p)
}

// bareLineFeed returns the position of a line feed that PTY emulation would turn into CR
// LF, or -1.
func bareLineFeed(p []byte) int {
	for at := 0; ; {
		found := bytes.IndexByte(p[at:], '\n')
		if found < 0 {
			return -1
		}
		at += found
		if at == 0 || p[at-1] != '\r' {
			return at
		}
		at++
	}
}
