package narinfo

import (
	"bufio"
	"bytes"
	"io"
)

var knownKeys = map[string]bool{
	"StorePath":   true,
	"URL":         true,
	"Compression": true,
	"FileHash":    true,
	"FileSize":    true,
	"NarHash":     true,
	"NarSize":     true,
	"References":  true,
	"Deriver":     true,
	"System":      true,
	"Sig":         true,
	"CA":          true,
}

// NewNARKeyFilter creates a reader that streams the lines of r that have keys accepted by the go-nix parser.
func NewNARKeyFilter(r io.Reader) *NARKeyFilter {
	return &NARKeyFilter{r: bufio.NewReader(r)}
}

// NARKeyFilter removes narinfo lines with keys that the go-nix parser rejects, such as the
// Provenance key written by Determinate Nix. Nix ignores unknown keys, so they are not needed to
// serve the narinfo. Lines without a key are kept, so that the parser reports them.
type NARKeyFilter struct {
	r       *bufio.Reader
	pending []byte
	err     error
}

func (f *NARKeyFilter) Read(p []byte) (n int, err error) {
	for len(f.pending) == 0 {
		if f.err != nil {
			return 0, f.err
		}
		var line []byte
		line, f.err = f.r.ReadBytes('\n')
		key, _, hasKey := bytes.Cut(line, []byte(": "))
		if hasKey && !knownKeys[string(key)] {
			continue
		}
		f.pending = line
	}
	n = copy(p, f.pending)
	f.pending = f.pending[n:]
	return n, nil
}
