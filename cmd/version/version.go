package version

import (
	"fmt"

	"github.com/a-h/depot/cmd/globals"
)

var Version = "dev"

type VersionCmd struct{}

func (cmd *VersionCmd) Run(globals *globals.Globals) error {
	fmt.Printf("%s", Version)
	return nil
}
