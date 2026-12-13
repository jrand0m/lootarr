// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Command lootarr is the single-binary media automation server.
//
//	lootarr [serve] [--allow-root]          run the server (default); root is refused without --allow-root
//	lootarr healthcheck [ready]             exit 0 when the running server is alive (starting counts) or, with ready, ready
//	lootarr config validate [--plan]        validate the active config source
//	lootarr config export [--format=yaml|env] [--full]   the config source only; the web UI export adds what was set up there
//	lootarr config schema                   print the JSON Schema
//	lootarr config defaults [--format=table|markdown|yaml|env]   every setting, its default and meaning
//	lootarr migrate plan|run --source=… | --from=… --url=… --api-key-file=…   import an existing installation
//	lootarr admin reset-password [--username=…]   new admin password from stdin
//	lootarr admin reset-limits [key…]              forget learned rate limits (all, or the named ones)
//	lootarr plugin list|test|load|unload|rollback   plugin modules (see docs/plugins.md)
//	lootarr backup                                 write a backup archive (works beside a running server)
//	lootarr restore <archive>                      restore an archive now; lootarr must be stopped
//	lootarr version
//
// Configuration args (`--server.address=:8090`, `--configFile=…`) may follow
// any subcommand; exactly one configuration source is used per start.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/plugin"

	_ "github.com/jrand0m/lootarr/internal/plugins" // registers every built-in plugin
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Environ(), os.Stdout, os.Stderr))
}

// cli is one parsed invocation.
type cli struct {
	cmd     []string // e.g. ["config", "export"]
	args    []string // positional arguments after a command that takes them
	mods    *moduleState
	flags   map[string]string
	cfgArgs []string
	in      config.Inputs
	stdout  io.Writer
	stderr  io.Writer
}

// commandFlags are subcommand flags, kept out of the config args.
var commandFlags = map[string]bool{"plan": true, "format": true, "full": true, "username": true, "allow-root": true}

func init() {
	for _, f := range migrateFlags {
		commandFlags[f] = true
	}
}

func parse(args, environ []string, stdout, stderr io.Writer) cli {
	c := cli{flags: map[string]string{}, stdout: stdout, stderr: stderr, mods: &moduleState{}}
	for _, a := range args {
		name, val, _ := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		switch {
		case !strings.HasPrefix(a, "-"):
			c.cmd = append(c.cmd, a)
		case commandFlags[name]:
			c.flags[name] = val
		default:
			c.cfgArgs = append(c.cfgArgs, a)
		}
	}
	c.in = config.OSInputs(c.cfgArgs)
	c.in.Environ = environ
	return c
}

// commands maps each subcommand to its handler.
var commands = map[string]func(c cli, ctx context.Context) int{
	"":                     func(c cli, ctx context.Context) int { return c.serve(ctx, nil) },
	"serve":                func(c cli, ctx context.Context) int { return c.serve(ctx, nil) },
	"healthcheck":          func(c cli, _ context.Context) int { return c.healthcheck(false) },
	"healthcheck ready":    func(c cli, _ context.Context) int { return c.healthcheck(true) },
	"version":              func(c cli, _ context.Context) int { return c.printVersion() },
	"config validate":      func(c cli, _ context.Context) int { return c.validate() },
	"config export":        func(c cli, _ context.Context) int { return c.export() },
	"config schema":        func(c cli, _ context.Context) int { return c.schema() },
	"config defaults":      func(c cli, _ context.Context) int { return c.defaults() },
	"migrate plan":         func(c cli, ctx context.Context) int { return c.migrate(ctx, "plan") },
	"migrate run":          func(c cli, ctx context.Context) int { return c.migrate(ctx, "run") },
	"admin reset-password": func(c cli, ctx context.Context) int { return c.resetPassword(ctx) },
	"mcp stdio":            func(c cli, ctx context.Context) int { return c.mcpStdio(ctx) },
	"plugin":               func(c cli, ctx context.Context) int { return c.plugin(ctx) },
	"service":              func(c cli, ctx context.Context) int { return c.service(ctx, "") },
	"backup":               func(c cli, ctx context.Context) int { return c.backupNow(ctx) },
}

func run(ctx context.Context, args, environ []string, stdout, stderr io.Writer) int {
	c := parse(args, environ, stdout, stderr)
	name := strings.Join(c.cmd, " ")
	if h, ok := commands[name]; ok {
		return h(c, ctx)
	}
	if len(c.cmd) > 1 && c.cmd[0] == "plugin" { // plugin subcommands take positional arguments
		return commands["plugin"](c, ctx)
	}
	if len(c.cmd) > 1 && c.cmd[0] == "admin" && c.cmd[1] == "reset-limits" {
		return c.resetLimits(ctx, c.cmd[2:])
	}
	if c.cmd[0] == "restore" { // no words at all is serve, found above
		return c.restoreNow(ctx, c.cmd[1:])
	}
	fmt.Fprintf(stderr, "unknown command %q (serve | healthcheck [ready] | config validate|export|schema|defaults | migrate plan|run | admin reset-password|reset-limits | plugin list|test|load|unload | backup | restore <archive> | version)\n", name)
	return 2
}

func (c cli) schema() int {
	_, _ = c.stdout.Write(config.NewSchema(plugin.Default).JSONSchema())
	return 0
}

// load reads the active config source; errors are printed one per line.
func (c cli) load() (*config.Config, bool) {
	c.registerModules()
	cfg, err := config.Load(c.in, plugin.Default)
	if err != nil {
		fmt.Fprintln(c.stderr, "configuration invalid:")
		fmt.Fprintln(c.stderr, err)
		return nil, false
	}
	return cfg, true
}
