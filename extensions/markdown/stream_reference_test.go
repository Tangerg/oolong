package markdown_test

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
)

func TestConcurrentExtensionsOfOneReferenceSnapshot(t *testing.T) {
	t.Parallel()
	const prefix = "[a]: https://example.test/a\r\n\r\n[link][a]\r\n\r\n[next][b]\r"
	prepare := markdown.Look{Link: grid.Style{Attr: grid.Underline}}.Incremental()
	earlier, err := prepare(t.Context(), prefix, nil)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := earlier.PrepareWidth(t.Context(), 25); err != nil {
		t.Fatalf("earlier.PrepareWidth: %v", err)
	}
	for i, source := range []string{
		prefix + "\n\r\n[more][A]\n",
		prefix + "\n\r\n[b]: https://example.test/b\n",
		prefix + "\r[a]: https://example.test/other\r\r[a]\n",
		strings.Replace(prefix, "/a\r", "/new\r", 1) + "\n\n[a]\n",
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			got, err := prepare(t.Context(), source, earlier)
			if err != nil {
				t.Fatalf("prepare: %v", err)
			}
			want, err := prepare(t.Context(), source, nil)
			if err != nil {
				t.Fatalf("prepare: %v", err)
			}
			for _, width := range []int{25, 16} {
				if !reflect.DeepEqual(captured(t, got, width), captured(t, want, width)) {
					t.Fatalf("reused snapshot changed the links or cells for %q at width %d", source, width)
				}
			}
		})
	}
}

func TestStreamingReferencesKeepTheirDocumentMeaning(t *testing.T) {
	cases := []struct {
		name, source, destination, labels string
	}{
		{
			name:        "earlier definition shared by later blocks",
			source:      "[ref]: https://example.test/first \"title\"\n\n[first][ref]\n\n[second][ref]\n\nend\n",
			destination: "https://example.test/first",
			labels:      "firstsecond",
		},
		{
			name:        "first normalized definition wins",
			source:      "[A B]: https://example.test/first\n\nfirst\n\n[a  b]: https://example.test/second\n\n[link][a b]\n",
			destination: "https://example.test/first",
			labels:      "link",
		},
		{
			name:        "unfinished definition is revised",
			source:      "[ref]: https://example.test/partial\n\n[link][ref]\n",
			destination: "https://example.test/partial",
			labels:      "link",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, chunk := range []int{1, 3, 17, len(tc.source)} {
				t.Run(strconv.Itoa(chunk), func(t *testing.T) {
					renderer := markdown.Look{Link: grid.Style{Attr: grid.Underline}}.Renderer()
					body := preparedStream(t, tc.source, chunk, renderer)
					var linked strings.Builder
					for _, row := range captured(t, body, 60) {
						for _, cell := range row {
							if cell.Link == "" {
								continue
							}
							if cell.Link != tc.destination || !cell.Style.Attr.Has(grid.Underline) {
								t.Fatalf("linked cell = %+v, want underlined destination %q", cell, tc.destination)
							}
							linked.WriteString(cell.Content())
						}
					}
					if linked.String() != tc.labels {
						t.Fatalf("linked text = %q, want %q", linked.String(), tc.labels)
					}
				})
			}
		})
	}
}
