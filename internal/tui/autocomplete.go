package tui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"kanade/internal/audio"
	"kanade/internal/library"
)

var allCommands = []string{
	"art",
	"bitperfect",
	"bp",
	"clear",
	"device",
	"exit",
	"help",
	"info",
	"load",
	"next",
	"open",
	"pause",
	"play",
	"prev",
	"q",
	"queue",
	"quit",
	"repeat",
	"replaygain",
	"rg",
	"save",
	"search",
	"seek",
	"shuffle",
	"stop",
	"update",
	"version",
	"vol",
	"volume",
}

func artSubcommands() []string {
	modes := AvailableArtModes()
	out := make([]string, 0, len(modes)+5)
	for _, m := range modes {
		out = append(out, string(m))
	}
	return append(out, "on", "off", "+", "-", "reset")
}

var repeatSubcommands = []string{"off", "all", "one"}

var replayGainSubcommands = []string{"off", "track", "album"}

var toggleSubcommands = []string{"on", "off"}

func commandCompletions(input string) []string {
	trimmedLeft := strings.TrimLeft(input, " ")
	spaceIdx := strings.IndexByte(trimmedLeft, ' ')
	if spaceIdx < 0 {
		prefix := strings.ToLower(trimmedLeft)
		var out []string
		for _, c := range allCommands {
			if strings.HasPrefix(c, prefix) {
				out = append(out, c)
			}
		}
		return out
	}

	cmd := strings.ToLower(trimmedLeft[:spaceIdx])
	arg := strings.TrimLeft(trimmedLeft[spaceIdx+1:], " ")

	switch cmd {
	case "art":
		return prefixSubcommands(cmd, arg, artSubcommands())
	case "repeat":
		return prefixSubcommands(cmd, arg, repeatSubcommands)
	case "replaygain", "rg":
		return prefixSubcommands(cmd, arg, replayGainSubcommands)
	case "bitperfect", "bp":
		return prefixSubcommands(cmd, arg, toggleSubcommands)
	case "device":
		return prefixSubcommands(cmd, arg, audio.ListOutputDevices())
	case "open", "load":
		paths := completePath(arg, false)
		out := make([]string, len(paths))
		for i, p := range paths {
			out[i] = cmd + " " + p
		}
		return out
	case "save":
		paths := completePath(arg, true)
		out := make([]string, len(paths))
		for i, p := range paths {
			out[i] = cmd + " " + p
		}
		return out
	default:
		return nil
	}
}

func prefixSubcommands(cmd, arg string, subs []string) []string {
	low := strings.ToLower(arg)
	var out []string
	for _, s := range subs {
		if strings.HasPrefix(s, low) {
			out = append(out, cmd+" "+s)
		}
	}
	return out
}

func completePath(raw string, playlistsOnly bool) []string {
	raw = strings.TrimSpace(raw)

	var displayPrefix, fsDir, basePrefix string
	home, _ := os.UserHomeDir()

	switch {
	case raw == "":
		displayPrefix = ""
		fsDir = "."
		basePrefix = ""
	case raw == "~":
		if home == "" {
			return nil
		}
		return []string{"~/"}
	case strings.HasPrefix(raw, "~/"):
		if home == "" {
			return nil
		}
		rel := strings.TrimPrefix(raw, "~/")
		lastSlash := strings.LastIndexByte(rel, '/')
		if lastSlash < 0 {
			displayPrefix = "~/"
			fsDir = home
			basePrefix = rel
		} else {
			subDir := rel[:lastSlash+1]
			displayPrefix = "~/" + subDir
			fsDir = filepath.Join(home, subDir)
			basePrefix = rel[lastSlash+1:]
		}
	default:
		lastSlash := strings.LastIndexByte(raw, '/')
		if lastSlash < 0 {
			displayPrefix = ""
			fsDir = "."
			basePrefix = raw
		} else {
			displayPrefix = raw[:lastSlash+1]
			fsDir = displayPrefix
			basePrefix = raw[lastSlash+1:]
		}
	}

	entries, err := os.ReadDir(fsDir)
	if err != nil {
		return nil
	}

	showHidden := strings.HasPrefix(basePrefix, ".")
	lowBase := strings.ToLower(basePrefix)

	var dirs, files []string
	for _, e := range entries {
		name := e.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(name), lowBase) {
			continue
		}
		isDir := e.IsDir()
		if !isDir && e.Type()&os.ModeSymlink != 0 {
			if fi, serr := os.Stat(filepath.Join(fsDir, name)); serr == nil && fi.IsDir() {
				isDir = true
			}
		}
		if isDir {
			dirs = append(dirs, displayPrefix+name+"/")
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if playlistsOnly {
			if ext == ".m3u" || ext == ".m3u8" {
				files = append(files, displayPrefix+name)
			}
		} else {
			if library.IsSupportedAudioFile(name) || ext == ".m3u" || ext == ".m3u8" {
				files = append(files, displayPrefix+name)
			}
		}
	}

	sort.Slice(dirs, func(i, j int) bool { return strings.ToLower(dirs[i]) < strings.ToLower(dirs[j]) })
	sort.Slice(files, func(i, j int) bool { return strings.ToLower(files[i]) < strings.ToLower(files[j]) })
	return append(dirs, files...)
}

func commonPrefix(items []string) string {
	if len(items) == 0 {
		return ""
	}
	prefix := items[0]
	for _, s := range items[1:] {
		i := 0
		for i < len(prefix) && i < len(s) && prefix[i] == s[i] {
			i++
		}
		prefix = prefix[:i]
		if prefix == "" {
			return ""
		}
	}
	return prefix
}

func ghostSuffix(input string, candidates []string) string {
	if input == "" || len(candidates) == 0 {
		return ""
	}
	cand := candidates[0]
	if len(cand) <= len(input) {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(cand), strings.ToLower(input)) {
		return cand[len(input):]
	}
	return ""
}
