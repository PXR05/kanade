package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type RepeatMode string

const (
	RepeatOff RepeatMode = "off"
	RepeatAll RepeatMode = "all"
	RepeatOne RepeatMode = "one"
)

type Config struct {
	Volume        float64    `json:"volume"`
	Shuffle       bool       `json:"shuffle"`
	Repeat        RepeatMode `json:"repeat"`
	Recursive     bool       `json:"recursive"`
	DynamicAccent bool       `json:"dynamic_accent"`
	ShowArt       bool       `json:"show_art"`
	ArtMode       string     `json:"art_mode"`
	ArtSize       int        `json:"art_size"`
	ShowInfo      bool       `json:"show_info"`
	ShowLyrics    bool       `json:"show_lyrics"`
	SeekSeconds   int        `json:"seek_seconds"`
	ReplayGain    string     `json:"replaygain,omitempty"`
	BitPerfect    bool       `json:"-"`
	AudioDevice   string     `json:"audio_device,omitempty"`
	Muted         bool       `json:"muted,omitempty"`
	LastDir       string     `json:"last_dir,omitempty"`
	LastTrack     string     `json:"last_track,omitempty"`
	LastPosition  int        `json:"last_position,omitempty"`
	LastQueue     []string   `json:"last_queue,omitempty"`
	LastView      string     `json:"last_view,omitempty"`
	GroupMode     string     `json:"group_mode,omitempty"`
	SortField     string     `json:"sort_field,omitempty"`
}

func Default() Config {
	return Config{
		Volume:        0.8,
		Shuffle:       false,
		Repeat:        RepeatAll,
		Recursive:     true,
		DynamicAccent: true,
		ShowArt:       true,
		ArtMode:       "ascii",
		ArtSize:       0,
		ShowInfo:      false,
		ShowLyrics:    false,
		SeekSeconds:   5,
	}
}

func ConfigDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	dir := filepath.Join(base, AppName())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func ConfigPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func LogPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "kanade.log"), nil
}

func Load() Config {
	cfg := Default()
	path, err := ConfigPath()
	if err != nil {
		return cfg
	}
	return LoadFrom(path)
}

func LoadFrom(path string) Config {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	cfg.Normalize()
	return cfg
}

func (c *Config) Normalize() {
	c.Volume = min(max(c.Volume, 0), 1)
	switch c.Repeat {
	case RepeatOff, RepeatAll, RepeatOne:
	default:
		c.Repeat = RepeatAll
	}
	if c.SeekSeconds <= 0 || c.SeekSeconds > 60 {
		c.SeekSeconds = 5
	}
	switch c.ArtMode {
	case "halfblock", "quadrant", "sextant", "image", "braille", "ascii", "shade":
	case "kitty":
		c.ArtMode = "image"
	default:
		c.ArtMode = "ascii"
	}
	c.ArtSize = min(max(c.ArtSize, -6), 20)
	c.LastPosition = max(c.LastPosition, 0)
	switch c.LastView {
	case "", "library", "player", "queue":
	default:
		c.LastView = "library"
	}
	switch c.GroupMode {
	case "", "flat", "album", "artist", "folder":
	default:
		c.GroupMode = "flat"
	}
	switch c.SortField {
	case "", "title", "artist", "album", "format", "path":
	default:
		c.SortField = "artist"
	}
	switch c.ReplayGain {
	case "", "off", "track", "album":
	default:
		c.ReplayGain = "off"
	}
	if len(c.LastQueue) > 500 {
		c.LastQueue = c.LastQueue[:500]
	}
}

func (c Config) Save() error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	return c.SaveTo(path)
}

func (c Config) SaveTo(path string) error {
	c.Normalize()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
