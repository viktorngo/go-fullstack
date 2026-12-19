package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

func init() {
	migrationCommand = runMigration
}

func runMigration(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	baseline := fs.String("baseline", "", "mark an existing schema at this Atlas version before applying pending migrations")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: server migrate [-baseline version]")
	}
	if os.Getenv("ATLAS_DATABASE_URL") == "" {
		return errors.New("set ATLAS_DATABASE_URL to the MySQL migration account URL")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	atlasArgs := []string{"migrate", "apply", "--env", "deploy"}
	if *baseline != "" {
		atlasArgs = append(atlasArgs, "--baseline", *baseline)
	}
	cmd := exec.CommandContext(ctx, "atlas", atlasArgs...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("apply Atlas migrations: %w", err)
	}
	return nil
}
