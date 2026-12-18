package proxy

import (
	"log/slog"
	"os"

	"github.com/a-h/depot/cmd/globals"
	"github.com/a-h/depot/nix/push"
)

type ProxyCmd struct {
	Target   string `arg:"" help:"URL of the depot server to proxy to" env:"DEPOT_SERVER"`
	Port     int    `help:"Port to listen on (0 for random port)" default:"43407"`
	Identity string `help:"Path to the SSH key to authenticate with" short:"i" env:"DEPOT_IDENTITY"`
}

func (cmd *ProxyCmd) Run(globals *globals.Globals) error {
	opts := &slog.HandlerOptions{}
	if globals.Verbose {
		opts.Level = slog.LevelDebug
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, opts))

	ctx, stop := globals.NewContext()
	defer stop()

	rt, err := globals.NewRoundTripper()
	if err != nil {
		return err
	}
	return push.RunProxy(ctx, log, cmd.Target, cmd.Port, rt, cmd.Identity)
}
