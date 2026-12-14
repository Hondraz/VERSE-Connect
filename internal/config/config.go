package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config is stored next to the user's profile, never in the repository.
type Config struct {
	ServerURL  string `json:"server_url"`
	Token      string `json:"token"`
	GameLog    string `json:"game_log"`
	AutoUpdate *bool  `json:"auto_update,omitempty"`
}

func Dir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "VERSE Connect")
}

func Path() string { return filepath.Join(Dir(), "config.json") }

func Load() Config {
	var c Config
	if data, err := os.ReadFile(Path()); err == nil {
		_ = json.Unmarshal(data, &c)
	}
	if c.AutoUpdate == nil {
		yes := true // updates install themselves by default
		c.AutoUpdate = &yes
	}
	if c.GameLog == "" {
		c.GameLog = DefaultGameLog()
	}
	return c
}

func (c Config) Save() error {
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(Path(), data, 0o600)
}

func DefaultGameLog() string {
	for _, p := range []string{
		`C:\Program Files\Roberts Space Industries\StarCitizen\LIVE\Game.log`,
		`D:\StarCitizen\StarCitizen\LIVE\Game.log`,
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return `C:\Program Files\Roberts Space Industries\StarCitizen\LIVE\Game.log`
}

// AutoUpdateEnabled reports whether updates install automatically.
func (c Config) AutoUpdateEnabled() bool { return c.AutoUpdate == nil || *c.AutoUpdate }
