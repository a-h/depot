package login

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/a-h/depot/auth"
	"github.com/a-h/depot/cmd/globals"
	"github.com/a-h/depot/netrc"
)

type LoginCmd struct {
	Target    string `arg:"" help:"URL of the depot server" env:"DEPOT_SERVER"`
	Identity  string `help:"Path to the SSH key to authenticate with" short:"i" env:"DEPOT_IDENTITY"`
	NetrcFile string `help:"Path to the netrc file to write the token to (default: ~/.netrc)" env:"NETRC"`
}

func (cmd *LoginCmd) Run(globals *globals.Globals) error {
	opts := &slog.HandlerOptions{}
	if globals.Verbose {
		opts.Level = slog.LevelDebug
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, opts))

	target, err := url.Parse(cmd.Target)
	if err != nil {
		return fmt.Errorf("invalid target URL: %w", err)
	}
	if target.Hostname() == "" {
		return fmt.Errorf("target URL %q has no host", cmd.Target)
	}
	if target.Scheme != "https" {
		log.Warn("clients send netrc credentials unencrypted to servers that do not use HTTPS", slog.String("target", cmd.Target))
	}

	// Clients find ~/.netrc from $HOME, so os.UserHomeDir is used rather than the user database.
	if cmd.NetrcFile == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("failed to get user home directory: %w", err)
		}
		cmd.NetrcFile = filepath.Join(home, ".netrc")
	}

	token, err := auth.CreateJWTFromSSHKeys(log, cmd.Identity)
	if err != nil {
		return fmt.Errorf("failed to create token: %w", err)
	}
	expiresAt := time.Now().Add(auth.TokenLifetime)

	content, err := os.ReadFile(cmd.NetrcFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to read netrc file: %w", err)
	}
	updated, err := netrc.SetMachine(string(content), target.Hostname(), "depot", token)
	if err != nil {
		return fmt.Errorf("failed to update netrc file: %w", err)
	}
	if err = os.WriteFile(cmd.NetrcFile, []byte(updated), 0600); err != nil {
		return fmt.Errorf("failed to write netrc file: %w", err)
	}

	info, err := os.Stat(cmd.NetrcFile)
	if err != nil {
		return fmt.Errorf("failed to check netrc file permissions: %w", err)
	}
	if info.Mode().Perm()&0077 != 0 {
		log.Warn("netrc file permissions allow other users to read the token, run chmod 600 to restrict access to the owner", slog.String("path", cmd.NetrcFile), slog.String("mode", info.Mode().Perm().String()))
	}

	fmt.Printf("Wrote a token for %s to %s. The token expires at %s.\n", target.Hostname(), cmd.NetrcFile, expiresAt.Format(time.RFC3339))
	return nil
}
