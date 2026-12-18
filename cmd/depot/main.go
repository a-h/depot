package main

import (
	"github.com/a-h/depot/cmd/disable"
	"github.com/a-h/depot/cmd/enable"
	"github.com/a-h/depot/cmd/globals"
	"github.com/a-h/depot/cmd/login"
	"github.com/a-h/depot/cmd/proxy"
	"github.com/a-h/depot/cmd/serve"
	"github.com/a-h/depot/cmd/version"
	gocmd "github.com/a-h/depot/gomod/cmd"
	nixcmd "github.com/a-h/depot/nix/cmd"
	npmcmd "github.com/a-h/depot/npm/cmd"
	pythoncmd "github.com/a-h/depot/python/cmd"
	"github.com/alecthomas/kong"
)

type CLI struct {
	globals.Globals
	Version version.VersionCmd  `cmd:"" help:"Show version information"`
	Serve   serve.ServeCmd      `cmd:"" help:"Start the depot server"`
	Proxy   proxy.ProxyCmd      `cmd:"" help:"Proxy requests to a remote depot with authentication"`
	Login   login.LoginCmd      `cmd:"" help:"Write a token for a remote depot to a netrc file"`
	Enable  enable.EnableCmd    `cmd:"" help:"Print shell commands that configure package managers to use a remote depot"`
	Disable disable.DisableCmd  `cmd:"" help:"Print shell commands that undo depot enable"`
	Go      gocmd.GoCmd         `cmd:"go" help:"Go module management commands"`
	Nix     nixcmd.NixCmd       `cmd:"" help:"Nix package management commands"`
	NPM     npmcmd.NPMCmd       `cmd:"" help:"NPM package management commands"`
	Python  pythoncmd.PythonCmd `cmd:"" help:"Python package management commands"`
}

func main() {
	cli := CLI{
		Globals: globals.Globals{},
	}

	ctx := kong.Parse(&cli,
		kong.Name("depot"),
		kong.Description("Serve Go, Nix, NPM, and Python packages, and raw files"),
		kong.UsageOnError(),
		kong.ConfigureHelp(kong.HelpOptions{
			Compact: true,
		}),
	)
	err := ctx.Run(&cli.Globals)
	ctx.FatalIfErrorf(err)
}
