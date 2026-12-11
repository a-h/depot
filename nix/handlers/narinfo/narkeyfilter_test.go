package narinfo

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/google/go-cmp/cmp"
)

func TestNARKeyFilter(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "known keys are kept",
			input:    "StorePath: /nix/store/abc-sl\nNarSize: 10\n",
			expected: "StorePath: /nix/store/abc-sl\nNarSize: 10\n",
		},
		{
			name:     "unknown keys are removed",
			input:    "StorePath: /nix/store/abc-sl\nProvenance: {\"type\":\"copied\"}\nNarSize: 10\n",
			expected: "StorePath: /nix/store/abc-sl\nNarSize: 10\n",
		},
		{
			name:     "a final line without a newline is kept",
			input:    "StorePath: /nix/store/abc-sl\nNarSize: 10",
			expected: "StorePath: /nix/store/abc-sl\nNarSize: 10",
		},
		{
			name:     "a final unknown key without a newline is removed",
			input:    "StorePath: /nix/store/abc-sl\nProvenance: {}",
			expected: "StorePath: /nix/store/abc-sl\n",
		},
		{
			name:     "lines without a key are kept so that the parser reports them",
			input:    "StorePath: /nix/store/abc-sl\nnot a key value pair\n",
			expected: "StorePath: /nix/store/abc-sl\nnot a key value pair\n",
		},
		{
			name:     "lines longer than the read buffer are kept",
			input:    "References: " + strings.Repeat("abc-sl ", 10_000) + "\n",
			expected: "References: " + strings.Repeat("abc-sl ", 10_000) + "\n",
		},
		{
			name:     "an empty input is empty",
			input:    "",
			expected: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filtered := NewNARKeyFilter(iotest.OneByteReader(strings.NewReader(tt.input)))

			actual, err := io.ReadAll(iotest.OneByteReader(filtered))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(tt.expected, string(actual)); diff != "" {
				t.Errorf("unexpected output (-expected +actual):\n%s", diff)
			}
		})
	}
}
