package cli

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"kanade/internal/audio"
	"kanade/internal/config"
	"kanade/internal/hotkey"
	"kanade/internal/library"
	"kanade/internal/tui"
	"kanade/internal/updater"

	tea "github.com/charmbracelet/bubbletea"
)

var Version = "1.0.3"

func VersionString() string {
	if config.IsDev() && !strings.HasSuffix(Version, "-dev") {
		return Version + "-dev"
	}
	return Version
}

func Execute(args []string) int {
	updater.CleanupOld()

	if len(args) > 0 {
		switch args[0] {
		case "update":
			return runUpdate(args[1:])
		case "version", "-v", "--version":
			fmt.Printf("kanade %s\n", VersionString())
			return 0
		case "help", "-h", "--help":
			printUsage()
			return 0
		}
	}

	cfg := config.Load()
	fs := flag.NewFlagSet("kanade", flag.ContinueOnError)
	recursive := fs.Bool("recursive", cfg.Recursive, "Scan directories recursively")
	fs.BoolVar(recursive, "r", cfg.Recursive, "Scan directories recursively")
	shuffle := fs.Bool("shuffle", cfg.Shuffle, "Enable shuffle playback")
	repeat := fs.String("repeat", string(cfg.Repeat), "Repeat mode: off, all, one")
	vol := fs.Int("volume", int(cfg.Volume*100+0.5), "Initial volume (0-100)")
	noArt := fs.Bool("no-art", !cfg.ShowArt, "Disable album art rendering")
	replayGain := fs.String("replaygain", cfg.ReplayGain, "ReplayGain mode: off, track, album")
	bitPerfect := fs.Bool("bit-perfect", cfg.BitPerfect, "Enable bit-perfect / direct unity-gain playback")
	audioDevice := fs.String("device", cfg.AudioDevice, "Output device for bit-perfect mode (auto, pipewire, hw:X,Y, wasapi, coreaudio, or device name)")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg.Recursive = *recursive
	cfg.Shuffle = *shuffle
	cfg.Repeat = config.RepeatMode(strings.ToLower(*repeat))
	cfg.Volume = float64(*vol) / 100.0
	cfg.ShowArt = !*noArt
	cfg.ReplayGain = strings.ToLower(strings.TrimSpace(*replayGain))
	cfg.BitPerfect = *bitPerfect
	cfg.AudioDevice = strings.TrimSpace(*audioDevice)
	cfg.Normalize()

	setupLogging()

	paths := fs.Args()
	if len(paths) == 0 {
		if cfg.LastDir != "" {
			if _, err := os.Stat(cfg.LastDir); err == nil {
				paths = []string{cfg.LastDir}
			}
		}
		if len(paths) == 0 {
			cwd, err := os.Getwd()
			if err != nil {
				fmt.Fprintf(os.Stderr, "error: %v\n", err)
				return 1
			}
			paths = []string{cwd}
		}
	}

	lib := library.New()
	player := audio.NewPlayer(cfg.Volume)
	player.SetBitPerfect(cfg.BitPerfect)
	player.SetAudioDevice(cfg.AudioDevice)
	defer func() {
		_ = player.Close()
	}()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	tui.ProbeImageProtocol()
	model := tui.NewModel(VersionString(), cfg, lib, player, paths)
	p := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	model.SetProgram(p)

	hotkey.Start(ctx, model)

	if _, err := p.Run(); err != nil {
		model.SaveState()
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	model.SaveState()
	return 0
}

func setupLogging() {
	logPath, err := config.LogPath()
	if err != nil {
		return
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(f)
}

func printUsage() {
	fmt.Print(`kanade - Lightweight universal terminal audio player

Usage:
  kanade [flags] [path...]           Launch TUI for directory, audio file(s), or .m3u playlist
  kanade update [--check]            Update kanade in-place from latest GitHub release
  kanade version                     Show version

Flags:
  -r, --recursive                    Scan directories recursively (default: true)
  --shuffle                          Start with shuffle enabled
  --repeat <off|all|one>             Set repeat mode (default: all)
  --volume <0-100>                   Set initial volume percent
  --no-art                           Disable terminal album art
  --replaygain <off|track|album>     Set ReplayGain mode (bypassed in bit-perfect)
  --bit-perfect                      Enable bit-perfect / direct unity-gain playback
  --device <id>                      Output device (auto, pipewire, hw:X,Y, wasapi, coreaudio, name)
`)
}
