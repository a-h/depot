package disable

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestDisableCmdFormatScript(t *testing.T) {
	expected := `# Run: eval "$(depot disable)"
if [ -n "${DEPOT_ENABLED+x}" ]; then
  if [ -n "${DEPOT_PREVIOUS_DEPOT_SERVER+x}" ]; then export DEPOT_SERVER="$DEPOT_PREVIOUS_DEPOT_SERVER"; unset DEPOT_PREVIOUS_DEPOT_SERVER; else unset DEPOT_SERVER; fi
  if [ -n "${DEPOT_PREVIOUS_GOPROXY+x}" ]; then export GOPROXY="$DEPOT_PREVIOUS_GOPROXY"; unset DEPOT_PREVIOUS_GOPROXY; else unset GOPROXY; fi
  if [ -n "${DEPOT_PREVIOUS_GONOSUMDB+x}" ]; then export GONOSUMDB="$DEPOT_PREVIOUS_GONOSUMDB"; unset DEPOT_PREVIOUS_GONOSUMDB; else unset GONOSUMDB; fi
  if [ -n "${DEPOT_PREVIOUS_PIP_INDEX_URL+x}" ]; then export PIP_INDEX_URL="$DEPOT_PREVIOUS_PIP_INDEX_URL"; unset DEPOT_PREVIOUS_PIP_INDEX_URL; else unset PIP_INDEX_URL; fi
  if [ -n "${DEPOT_PREVIOUS_UV_DEFAULT_INDEX+x}" ]; then export UV_DEFAULT_INDEX="$DEPOT_PREVIOUS_UV_DEFAULT_INDEX"; unset DEPOT_PREVIOUS_UV_DEFAULT_INDEX; else unset UV_DEFAULT_INDEX; fi
  if [ -n "${DEPOT_PREVIOUS_NPM_CONFIG_REGISTRY+x}" ]; then export NPM_CONFIG_REGISTRY="$DEPOT_PREVIOUS_NPM_CONFIG_REGISTRY"; unset DEPOT_PREVIOUS_NPM_CONFIG_REGISTRY; else unset NPM_CONFIG_REGISTRY; fi
  unset DEPOT_ENABLED
fi
`
	var cmd DisableCmd
	got, err := cmd.formatScript()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if diff := cmp.Diff(expected, got); diff != "" {
		t.Errorf("unexpected script (-expected +got):\n%s", diff)
	}
}
