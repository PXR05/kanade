package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"kanade/internal/tui"
	"kanade/internal/updater"
)

func runUpdate(args []string) int {
	fs := flag.NewFlagSet("kanade update", flag.ContinueOnError)
	checkOnly := fs.Bool("check", false, "Check for updates without installing")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if *checkOnly {
		info, err := updater.Check(ctx, Version)
		if err != nil {
			fmt.Fprintf(os.Stderr, "update check failed: %v\n", err)
			return 1
		}
		if info.HasUpdate {
			fmt.Printf("Update available: %s -> %s (%s)\n", info.Current, info.Latest, info.AssetName)
		} else {
			fmt.Printf("Up to date (%s)\n", info.Current)
		}
		return 0
	}

	fmt.Printf("Checking for updates (current: %s)...\n", Version)
	info, err := updater.Apply(ctx, Version, func(got, total int64) {
		if total > 0 {
			fmt.Printf("\rDownloading... %5.1f%%  %s / %s", float64(got)/float64(total)*100, tui.FormatBytes(got), tui.FormatBytes(total))
		} else {
			fmt.Printf("\rDownloading... %s", tui.FormatBytes(got))
		}
	})
	if err != nil {
		if errors.Is(err, updater.ErrManagedInstall) {
			fmt.Fprintf(os.Stderr, "\n%v\n", err)
			return 1
		}
		fmt.Fprintf(os.Stderr, "\nupdate failed: %v\n", err)
		return 1
	}
	if !info.HasUpdate {
		fmt.Printf("Already up to date (%s)\n", info.Current)
		return 0
	}
	fmt.Printf("\nUpdated kanade: %s -> %s\n", info.Current, info.Latest)
	return 0
}
