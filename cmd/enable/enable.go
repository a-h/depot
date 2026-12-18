package enable

import (
	"fmt"
	"net/url"
	"strings"
	"text/template"

	"github.com/a-h/depot/cmd/globals"
)

// Variables lists the environment variables that enable sets, and that disable restores.
var Variables = []string{"DEPOT_SERVER", "GOPROXY", "GONOSUMDB", "PIP_INDEX_URL", "UV_DEFAULT_INDEX", "NPM_CONFIG_REGISTRY"}

var script = template.Must(template.New("enable").Parse(`# Run: eval "$(depot enable)"
# Undo: eval "$(depot disable)"
# Nix reads substituters from nix.conf, see {{.Server}}/docs/nix.
if [ -z "${DEPOT_ENABLED+x}" ]; then
{{- range .Variables}}
  if [ -n "${ {{- .}}+x}" ]; then export DEPOT_PREVIOUS_{{.}}="${{.}}"; fi
{{- end}}
fi
export DEPOT_ENABLED=1
export DEPOT_SERVER='{{.Server}}'
export GOPROXY='{{.Server}}/go'
export GONOSUMDB='*'
export PIP_INDEX_URL='{{.Server}}/python/'
export UV_DEFAULT_INDEX='{{.Server}}/python/'
export NPM_CONFIG_REGISTRY='{{.Server}}/npm'
`))

type EnableCmd struct {
	Target string `arg:"" help:"URL of the depot server" env:"DEPOT_SERVER"`
}

func (cmd *EnableCmd) Run(globals *globals.Globals) error {
	s, err := cmd.formatScript()
	if err != nil {
		return err
	}
	fmt.Print(s)
	return nil
}

// formatScript returns shell commands that save the current values of Variables, and export values that
// point package managers at the depot server. Values are single-quoted, so URLs that contain a single
// quote are rejected.
func (cmd *EnableCmd) formatScript() (s string, err error) {
	target, err := url.Parse(cmd.Target)
	if err != nil {
		return "", fmt.Errorf("invalid target URL: %w", err)
	}
	if (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return "", fmt.Errorf("target URL %q must be an http or https URL", cmd.Target)
	}
	if strings.Contains(cmd.Target, "'") {
		return "", fmt.Errorf("target URL %q must not contain a single quote", cmd.Target)
	}

	data := struct {
		Server    string
		Variables []string
	}{
		Server:    strings.TrimSuffix(cmd.Target, "/"),
		Variables: Variables,
	}

	var sb strings.Builder
	if err = script.Execute(&sb, data); err != nil {
		return "", fmt.Errorf("failed to format script: %w", err)
	}
	return sb.String(), nil
}
