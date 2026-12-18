package enable

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestEnableCmdFormatScript(t *testing.T) {
	expected := `# Run: eval "$(depot enable)"
# Undo: eval "$(depot disable)"
# Nix reads substituters from nix.conf, see https://depot.example.com/docs/nix.
if [ -z "${DEPOT_ENABLED+x}" ]; then
  if [ -n "${DEPOT_SERVER+x}" ]; then export DEPOT_PREVIOUS_DEPOT_SERVER="$DEPOT_SERVER"; fi
  if [ -n "${GOPROXY+x}" ]; then export DEPOT_PREVIOUS_GOPROXY="$GOPROXY"; fi
  if [ -n "${GONOSUMDB+x}" ]; then export DEPOT_PREVIOUS_GONOSUMDB="$GONOSUMDB"; fi
  if [ -n "${PIP_INDEX_URL+x}" ]; then export DEPOT_PREVIOUS_PIP_INDEX_URL="$PIP_INDEX_URL"; fi
  if [ -n "${UV_DEFAULT_INDEX+x}" ]; then export DEPOT_PREVIOUS_UV_DEFAULT_INDEX="$UV_DEFAULT_INDEX"; fi
  if [ -n "${NPM_CONFIG_REGISTRY+x}" ]; then export DEPOT_PREVIOUS_NPM_CONFIG_REGISTRY="$NPM_CONFIG_REGISTRY"; fi
fi
export DEPOT_ENABLED=1
export DEPOT_SERVER='https://depot.example.com'
export GOPROXY='https://depot.example.com/go'
export GONOSUMDB='*'
export PIP_INDEX_URL='https://depot.example.com/python/'
export UV_DEFAULT_INDEX='https://depot.example.com/python/'
export NPM_CONFIG_REGISTRY='https://depot.example.com/npm'
`
	tests := []struct {
		name   string
		target string
	}{
		{name: "the script points package managers at the server", target: "https://depot.example.com"},
		{name: "a trailing slash on the server URL is removed", target: "https://depot.example.com/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := EnableCmd{Target: tt.target}
			got, err := cmd.formatScript()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(expected, got); diff != "" {
				t.Errorf("unexpected script (-expected +got):\n%s", diff)
			}
		})
	}
}

func TestEnableCmdFormatScriptRejectsURLsThatCannotBeQuoted(t *testing.T) {
	tests := []struct {
		name   string
		target string
	}{
		{name: "URLs without a scheme are rejected", target: "depot.example.com"},
		{name: "URLs with another scheme are rejected", target: "ftp://depot.example.com"},
		{name: "URLs that contain a single quote are rejected", target: "https://depot.example.com/a'b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := EnableCmd{Target: tt.target}
			if _, err := cmd.formatScript(); err == nil {
				t.Fatal("expected an error, got nil")
			}
		})
	}
}
