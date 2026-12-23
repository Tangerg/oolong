package ssh

import (
	"errors"
	"reflect"
	"sync"

	charmssh "charm.land/ssh"

	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
)

// installMu is global, because two adapters can compete for the handler of one server.
var installMu sync.Mutex

// Adapter connects the PTY of each session with the handler of the application. Use one for
// each server and install it before Serve. An Adapter must not be copied after first use.
type Adapter struct {
	mu       sync.Mutex
	sessions map[charmssh.Session]*terminalBinding
}

// Install takes the PTY handler of the server and fails if there already is one. Use
// server.PtyCallback to refuse a PTY.
func (a *Adapter) Install(server *charmssh.Server) error {
	if server == nil {
		return errors.New("ssh: server is required")
	}
	installMu.Lock()
	defer installMu.Unlock()
	if server.PtyHandler != nil {
		return errors.New("ssh: server PTY handler already installed")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sessions != nil {
		return errors.New("ssh: adapter already installed")
	}
	if err := charmssh.EmulatePty()(server); err != nil {
		return err
	}
	emulate := server.PtyHandler
	a.sessions = make(map[charmssh.Session]*terminalBinding)
	server.PtyHandler = func(ctx charmssh.Context, session charmssh.Session, request charmssh.Pty) (func() error, error) {
		if session == nil || !reflect.ValueOf(session).Comparable() {
			return nil, errors.New("ssh: PTY session has no comparable channel identity")
		}
		release, err := emulate(ctx, session, request)
		if err != nil {
			return nil, err
		}
		terminal := captureTerminal(session)
		a.mu.Lock()
		a.sessions[session] = terminal
		a.mu.Unlock()
		return func() error {
			terminal.release()
			a.mu.Lock()
			delete(a.sessions, session)
			a.mu.Unlock()
			return release()
		}, nil
	}
	return nil
}

// Bind takes the session as the server has passed it to its handler, before anything wraps
// it.
func (a *Adapter) Bind(session charmssh.Session) (*Terminal, error) {
	if session == nil || !reflect.ValueOf(session).Comparable() {
		return nil, errors.New("ssh: original handler session required")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sessions == nil {
		return nil, errors.New("ssh: adapter is not installed")
	}
	terminal := a.sessions[session]
	if terminal == nil {
		return nil, ErrNoPTY
	}
	if terminal.err != nil {
		return nil, terminal.err
	}
	return &Terminal{binding: terminal}, nil
}

// Terminal is the PTY of one session. Nothing is read or written before [Terminal.Open].
type Terminal struct{ binding *terminalBinding }

type terminalBinding struct {
	session charmssh.Session
	name    string
	windows *windowFeed
	err     error

	mu          sync.Mutex
	unavailable bool
}

func captureTerminal(session charmssh.Session) *terminalBinding {
	p, windows, ok := session.Pty()
	t := &terminalBinding{session: session, name: p.Term}
	switch {
	case !ok:
		t.err = ErrNoPTY
	case !session.EmulatedPty() || !p.IsZero():
		t.err = ErrAllocatedPTY
	default:
		t.windows = newWindowFeed(p.Window, windows)
	}
	return t
}

func (t *terminalBinding) release() {
	t.mu.Lock()
	t.unavailable = true
	t.mu.Unlock()
	if t.windows != nil {
		t.windows.stop()
	}
}

// Open sets the modes of the terminal and starts to read the session. It can succeed only
// once. Close the host after Run. The channel and the exit status stay with the handler of
// the session.
func (t *Terminal) Open(cfg term.Config) (*Host, error) { return t.binding.open(cfg) }

// open checks cfg first. A mistake in it must not use up the only chance to open the
// terminal.
func (t *terminalBinding) open(cfg term.Config) (*Host, error) {
	env := newEnvironment(t.session.Environ())
	env.set("TERM", t.name)
	modes, err := cfg.Modes(env.lookup)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.unavailable {
		return nil, errors.New("ssh: terminal already released or opened")
	}
	if err := t.windows.result(); err != nil {
		return nil, err
	}
	t.unavailable = true
	host := &Host{
		modes:   modes,
		clip:    clipboard.New(cfg.Features.Clipboard),
		locale:  term.DetectLocale(env.lookup),
		color:   term.DetectDepth(env.lookup),
		wheel:   input.WheelFor(env.lookup),
		windows: t.windows,
	}
	if err := host.start(t.session.Context(), exactly(t.session)); err != nil {
		return nil, err
	}
	return host, nil
}
