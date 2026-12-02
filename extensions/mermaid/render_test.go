//go:build unix || windows

package mermaid_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/oolong/extensions/mermaid"
)

// The fixture exercises the public configuration and real Node/process boundary
// with small installed-package doubles. Real Mermaid/Chromium has a separate test.
func backendConfig(t *testing.T, startupDelay time.Duration) mermaid.Config {
	t.Helper()
	node, lookErr := exec.LookPath("node")
	if lookErr != nil {
		t.Skip("Node.js is required for backend contract tests")
	}
	root := t.TempDir()
	t.Logf("backend fixture created at %s", time.Now().UTC().Format(time.RFC3339Nano))
	for target, source := range map[string]string{
		"@mermaid-js/mermaid-cli": "mermaid-cli",
		"puppeteer":               "puppeteer",
		"@puppeteer/browsers":     "browsers",
	} {
		installed := filepath.Join(root, "node_modules", filepath.FromSlash(target))
		if err := os.CopyFS(installed, os.DirFS(filepath.Join("testdata", "backend", source))); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name string, body []byte) {
		t.Helper()
		//nolint:gosec // G306: executable fixtures in a private temporary directory.
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), body, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	fixture, err := json.Marshal(map[string]any{
		"stages":       filepath.Join(root, "stages.jsonl"),
		"startupDelay": startupDelay.Milliseconds(),
		"png":          base64.StdEncoding.EncodeToString(data.Bytes()),
	})
	if err != nil {
		t.Fatal(err)
	}
	write("node_modules/@mermaid-js/mermaid-cli/fixture.json", fixture)

	t.Cleanup(func() {
		data, err := os.ReadFile(filepath.Join(root, "stages.jsonl")) //nolint:gosec // G304: fixture-owned stage diagnostics.
		if err == nil {
			t.Logf("backend stages: %s", data)
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Error(err)
		}
	})
	bin := "mmdc"
	if runtime.GOOS == "windows" {
		bin += ".cmd"
	}
	if err := os.MkdirAll(filepath.Join(root, "node_modules", ".bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	write("node_modules/.bin/"+bin, []byte("#!/bin/sh\nexit 1\n"))
	return mermaid.Config{Executable: filepath.Join(root, "node_modules", ".bin", bin), Node: node, Timeout: 30 * time.Second}
}

func TestSandboxSetupUsesTheRenderingBrowser(t *testing.T) {
	cfg := backendConfig(t, 0)
	command := exec.CommandContext(t.Context(), cfg.Node, "backend.mjs", cfg.Executable, "--browser-path") //nolint:gosec // The repository bridge resolves a browser from the test-owned installed-package fixture.
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(cfg.Node)
	if err != nil {
		t.Fatal(err)
	}
	got, err := filepath.EvalSymlinks(strings.TrimSpace(string(output)))
	if err != nil || got != want {
		t.Fatalf("sandbox browser = %q, %v; rendering uses %q", output, err, want)
	}
}

func TestThemeConfigurationHasAnExplicitDomain(t *testing.T) {
	cfg := backendConfig(t, 0)
	for _, theme := range []mermaid.Theme{"", mermaid.ThemeDefault, mermaid.ThemeDark, mermaid.ThemeForest, mermaid.ThemeNeutral, mermaid.ThemeBase} {
		cfg.Theme = theme
		if _, err := mermaid.New(cfg); err != nil {
			t.Fatalf("theme %q: %v", theme, err)
		}
	}
	cfg.Theme = mermaid.Theme("unknown")
	if _, err := mermaid.New(cfg); err == nil {
		t.Fatal("unsupported theme accepted")
	}
}

func TestPublicBackendConfigurationAndResults(t *testing.T) {
	cfg := backendConfig(t, 0)
	renderer, err := mermaid.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), cfg.Timeout)
	defer cancel()
	result, err := renderer.Render(ctx, "png")
	if err != nil || result.Size() != image.Pt(3, 2) {
		t.Fatalf("result=%v err=%v", result, err)
	}
	if _, renderErr := renderer.Render(ctx, "fail"); renderErr == nil || !strings.Contains(renderErr.Error(), "intentional backend diagnostic") {
		t.Fatal(renderErr)
	}
	cfg.MaxSourceBytes = 3
	limited, err := mermaid.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, oversized := range []string{"long", "abc\xff"} {
		if _, renderErr := limited.Render(ctx, oversized); !errors.Is(renderErr, mermaid.ErrLimit) {
			t.Fatalf("oversized source: %v", renderErr)
		}
	}
	if _, renderErr := renderer.Render(ctx, string([]byte{255})); renderErr == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
}

func TestRenderTimeoutIncludesBackendStartup(t *testing.T) {
	cfg := backendConfig(t, time.Second)
	cfg.Timeout = 50 * time.Millisecond
	timed, err := mermaid.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, err = timed.Render(t.Context(), "png")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if reported := strings.Count(err.Error(), context.DeadlineExceeded.Error()); reported != 1 {
		t.Fatalf("cancellation cause reported %d times: %v", reported, err)
	}
}

// renderCall joins before fixture cleanup even when a readiness assertion fails.
// Closing done publishes err and permits both readiness and cleanup to observe it.
type renderCall struct {
	done    chan struct{}
	cancel  context.CancelFunc
	err     error
	elapsed time.Duration
}

func startRender(ctx context.Context, t *testing.T, renderer *mermaid.Renderer, source string) *renderCall {
	t.Helper()
	ctx, cancel := context.WithCancel(ctx)
	call := &renderCall{done: make(chan struct{}), cancel: cancel}
	started := time.Now()
	go func() {
		_, call.err = renderer.Render(ctx, source)
		call.elapsed = time.Since(started)
		close(call.done)
	}()
	t.Cleanup(func() {
		cancel()
		<-call.done
		t.Logf("Render finished after %s; cleanup joined: %v", call.elapsed, call.err)
	})
	return call
}

// A loopback request publishes readiness without opening a file that another
// process may still hold during a Windows rename. Render remains the result owner.
func readinessServer(t *testing.T) (string, <-chan []byte) {
	t.Helper()
	ready := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		ready <- []byte(request.URL.Query().Get("ready"))
	}))
	t.Cleanup(server.Close)
	return server.URL, ready
}

func waitReady(ctx context.Context, ready <-chan []byte, call *renderCall) ([]byte, error) {
	select {
	case <-call.done:
		return nil, errors.Join(errors.New("backend ended before readiness"), call.err)
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	case data := <-ready:
		return data, nil
	}
}

func TestQueuedCancellationAndSlotReuseThroughPublicRender(t *testing.T) {
	for _, delay := range []time.Duration{0, 2250 * time.Millisecond} {
		t.Run(delay.String(), func(t *testing.T) {
			cfg := backendConfig(t, delay)
			renderer, err := mermaid.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), cfg.Timeout)
			defer cancel()
			endpoint, ready := readinessServer(t)
			call := startRender(ctx, t, renderer, "wait:"+endpoint)
			if data, err := waitReady(ctx, ready, call); err != nil || string(data) != "ready" {
				t.Fatalf("readiness=%q error=%v", data, err)
			}
			queued, stop := context.WithTimeout(ctx, 30*time.Millisecond)
			defer stop()
			if _, err := renderer.Render(queued, "png"); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("queued=%v", err)
			}
			call.cancel()
			<-call.done
			if !errors.Is(call.err, context.Canceled) {
				t.Fatal(call.err)
			}
			if _, err := renderer.Render(ctx, "png"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReadinessReportsBackendFailureAndCancellation(t *testing.T) {
	for _, mode := range []string{"fail", "cancel", "deadline"} {
		t.Run(mode, func(t *testing.T) {
			cfg := backendConfig(t, 0)
			renderer, err := mermaid.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), cfg.Timeout)
			defer cancel()
			endpoint, ready := readinessServer(t)
			source := "wait:" + endpoint
			if mode == "fail" {
				source = "fail"
			}
			call := startRender(ctx, t, renderer, source)
			if mode == "fail" {
				if _, err := waitReady(ctx, ready, call); err == nil || !strings.Contains(err.Error(), "intentional backend diagnostic") {
					t.Fatalf("startup failure: %v", err)
				}
				return
			}
			if _, err := waitReady(ctx, ready, call); err != nil {
				t.Fatal(err)
			}
			waiting, stop := context.WithCancel(ctx)
			want := context.Canceled
			if mode == "deadline" {
				stop()
				waiting, stop = context.WithDeadline(ctx, time.Now())
				want = context.DeadlineExceeded
			} else {
				stop()
			}
			defer stop()
			if _, err := waitReady(waiting, nil, call); !errors.Is(err, want) {
				t.Fatalf("readiness: %v", err)
			}
			// Cleanup cancels and joins the still-running render before its files disappear.
		})
	}
}

func TestBackendDiagnosticCannotEmitTerminalCommands(t *testing.T) {
	renderer, err := mermaid.New(backendConfig(t, 0))
	if err != nil {
		t.Fatal(err)
	}
	_, err = renderer.Render(t.Context(), "control")
	if err == nil || !strings.Contains(err.Error(), "untrusted") || strings.ContainsAny(err.Error(), "\x1b\x07\u009b") {
		t.Fatalf("backend error = %q", err)
	}
}
