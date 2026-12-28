package mermaid_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image/png"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/oolong/extensions/mermaid"
	"tuios.dev/sketch"
	"tuios.dev/sketch/raster"
)

func TestVectorRasterAndText(t *testing.T) {
	for _, source := range []string{
		"flowchart LR\n A[Parse 中文] --> B[Ship]",
		"sequenceDiagram\n Alice->>Bob: Parse 中文",
		"timeline\n title Milestones\n 2026 : Parse 中文",
	} {
		d, err := mermaid.Parse(source, mermaid.Config{})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		svg, err := d.SVG()
		if err != nil {
			t.Fatalf("d.SVG: %v", err)
		}
		var root struct{ XMLName xml.Name }
		if err = xml.Unmarshal([]byte(svg), &root); err != nil || root.XMLName.Local != "svg" || !strings.Contains(svg, "中文") {
			t.Fatalf("SVG label or document lost: %v", err)
		}
		lines, err := d.Text(90)
		if err != nil || !strings.Contains(strings.Join(lines, "\n"), "中文") {
			t.Fatalf("text = %q, %v", lines, err)
		}
		var buf bytes.Buffer
		if err = d.WritePNG(&buf); err != nil {
			t.Fatalf("d.WritePNG: %v", err)
		}
		img, err := png.Decode(&buf)
		if err != nil {
			t.Fatalf("png.Decode: %v", err)
		}
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 || img.Bounds().Empty() {
			t.Fatal("PNG should have a transparent margin")
		}
	}
}

func TestExportsUseThemeAndOmitExternalTargets(t *testing.T) {
	const source = "flowchart LR\n A[Read] --> B[Ship]\n click A href \"https://example.com/read\""
	var previous []byte
	for _, theme := range []string{"flexoki", "flexoki-dark"} {
		d, err := mermaid.Parse(source, mermaid.Config{Theme: theme})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		svg, err := d.SVG()
		if err != nil || strings.Contains(svg, "https://example.com") {
			t.Fatalf("linked SVG for %s: %v", theme, err)
		}
		var buf bytes.Buffer
		if err = d.WritePNG(&buf); err != nil {
			t.Fatalf("d.WritePNG: %v", err)
		}
		if bytes.Equal(previous, buf.Bytes()) {
			t.Fatal("theme did not reach PNG")
		}
		previous = buf.Bytes()
	}
}

func TestPreparationFailuresReachTheCaller(t *testing.T) {
	for _, tc := range []struct {
		source string
		code   sketch.ErrorCode
	}{
		{"arbitrary", sketch.CodeUnsupported},
		{"flowchart TD\n A --> --> B", sketch.CodeSyntax},
		{strings.Repeat("a", 65537), sketch.CodeLimit},
		{"flowchart TD\n" + strings.Repeat(" A --> B\n", 501), sketch.CodeLimit},
	} {
		d, err := mermaid.Parse(tc.source, mermaid.Config{})
		var diagnostic *sketch.Error
		if d != nil || !errors.As(err, &diagnostic) || diagnostic.Code != tc.code {
			t.Fatalf("diagram=%v, error=%v, want %s", d, err, tc.code)
		}
	}
	for _, tc := range []struct{ source, theme string }{{"\xff", ""}, {"flowchart LR\n A", "unknown-theme"}} {
		if d, err := mermaid.Parse(tc.source, mermaid.Config{Theme: tc.theme}); d != nil || err == nil {
			t.Fatal("accepted invalid source or theme")
		}
	}
	d, err := mermaid.Parse("flowchart LR\n A --> B", mermaid.Config{})
	if err != nil {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	_ = r.Close()
	defer func() { _ = w.Close() }()
	if err := d.WritePNG(w); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("PNG write error = %v", err)
	}
}

func TestConcurrentOutputsOfOneAgentFlow(t *testing.T) {
	d, err := mermaid.Parse("agentflow-beta LR\n A[Read] --> B[Ship]", mermaid.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			lines, textErr := d.Text(80)
			if textErr != nil || !strings.Contains(strings.Join(lines, "\n"), "Ship") {
				t.Errorf("text = %q, %v", lines, textErr)
			}
		})
		group.Go(func() {
			svg, svgErr := d.SVG()
			if svgErr != nil || !strings.Contains(svg, "Ship") {
				t.Errorf("SVG missing label: %v", svgErr)
			}
		})
	}
	group.Wait()
}

func TestOversizedRasterLeavesVectorAvailable(t *testing.T) {
	var source strings.Builder
	source.WriteString("sequenceDiagram\n")
	for i := range 120 {
		fmt.Fprintf(&source, " participant P%d as Participant %d\n", i, i)
	}
	for range 64 {
		source.WriteString(" P0->>P119: Finished\n")
	}
	d, err := mermaid.Parse(source.String(), mermaid.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = d.WritePNG(&out); !errors.Is(err, raster.ErrTooLarge) || out.Len() != 0 {
		t.Fatalf("raster wrote %d bytes, err=%v", out.Len(), err)
	}
	svg, err := d.SVG()
	if err != nil || !strings.Contains(svg, "Finished") {
		t.Fatalf("lost the vector after PNG refusal: %v", err)
	}
}

func TestSourceLimitUsesUTF8Bytes(t *testing.T) {
	const prefix = "flowchart LR\n A --> B\n%% "
	const limit = 64 << 10
	for _, r := range []string{"x", "界", "🗺"} {
		source := prefix + strings.Repeat(r, (limit-len(prefix))/len(r))
		source += strings.Repeat(" ", limit-len(source))
		d, err := mermaid.Parse(source, mermaid.Config{})
		if err != nil {
			t.Errorf("%q at %d bytes: %v", r, len(source), err)
		} else if lines, err := d.Text(60); err != nil || len(lines) == 0 {
			t.Errorf("%q text: %q %v", r, lines, err)
		}
		var diagnostic *sketch.Error
		if d, err := mermaid.Parse(source+"x", mermaid.Config{}); d != nil || !errors.As(err, &diagnostic) || diagnostic.Code != sketch.CodeLimit {
			t.Errorf("%q over budget: %v", r, err)
		}
	}
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return max(0, len(p)-1), nil }

func TestWritePNGRejectsIncompleteOutput(t *testing.T) {
	d, err := mermaid.Parse("flowchart LR\n A --> B", mermaid.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.WritePNG(shortWriter{}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write reported %v", err)
	}
}
