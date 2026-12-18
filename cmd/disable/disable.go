package disable

import (
	"fmt"
	"strings"
	"text/template"

	"github.com/a-h/depot/cmd/enable"
	"github.com/a-h/depot/cmd/globals"
)

var script = template.Must(template.New("disable").Parse(`# Run: eval "$(depot disable)"
if [ -n "${DEPOT_ENABLED+x}" ]; then
{{- range .}}
  if [ -n "${DEPOT_PREVIOUS_{{.}}+x}" ]; then export {{.}}="$DEPOT_PREVIOUS_{{.}}"; unset DEPOT_PREVIOUS_{{.}}; else unset {{.}}; fi
{{- end}}
  unset DEPOT_ENABLED
fi
`))

type DisableCmd struct{}

func (cmd *DisableCmd) Run(globals *globals.Globals) error {
	s, err := cmd.formatScript()
	if err != nil {
		return err
	}
	fmt.Print(s)
	return nil
}

// formatScript returns shell commands that restore the environment variables that enable saved, and
// unset the ones that were not set before.
func (cmd *DisableCmd) formatScript() (s string, err error) {
	var sb strings.Builder
	if err = script.Execute(&sb, enable.Variables); err != nil {
		return "", fmt.Errorf("failed to format script: %w", err)
	}
	return sb.String(), nil
}
