package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

type AppConfig struct {
	Language         string `json:"language"`
	SaveDir          string `json:"saveDir"`
	FPS              int    `json:"fps"`
	Quality          string `json:"quality"`
	HotkeyScreenshot string `json:"hotkeyScreenshot"`
	HotkeyRecord     string `json:"hotkeyRecord"`
	AutoStart        bool   `json:"autoStart"`
	MinimizeToTray   bool   `json:"minimizeToTray"`
	ShowCursor       bool   `json:"showCursor"`
	Theme            string `json:"theme"`
}

func defaultSaveDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, "Pictures", "SnapRec")
}

func configFilePath() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "snaprec-config.json"
	}
	return filepath.Join(cfgDir, "SnapRec", "config.json")
}

func defaultHotkeys() (string, string) {
	if runtime.GOOS == "darwin" {
		return "Cmd+1", "Cmd+2"
	}
	return "Alt+1", "Alt+2"
}

func loadAppConfig() AppConfig {
	defShot, defRec := defaultHotkeys()
	cfg := AppConfig{
		Language:         "zh-CN",
		SaveDir:          defaultSaveDir(),
		FPS:              24,
		Quality:          "high",
		HotkeyScreenshot: defShot,
		HotkeyRecord:     defRec,
		AutoStart:        false,
		MinimizeToTray:   true,
		ShowCursor:       true,
		Theme:            "light",
	}

	data, err := os.ReadFile(configFilePath())
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)

	if cfg.Language == "" {
		cfg.Language = "zh-CN"
	}
	if cfg.SaveDir == "" {
		cfg.SaveDir = defaultSaveDir()
	}
	if cfg.FPS <= 0 || cfg.FPS > 60 {
		cfg.FPS = 24
	}
	if cfg.Quality != "standard" && cfg.Quality != "high" {
		cfg.Quality = "high"
	}
	if cfg.HotkeyScreenshot == "" {
		cfg.HotkeyScreenshot = defShot
	}
	if cfg.HotkeyRecord == "" {
		cfg.HotkeyRecord = defRec
	}
	if cfg.Theme != "light" && cfg.Theme != "dark" && cfg.Theme != "system" {
		cfg.Theme = "light"
	}
	return cfg
}

func saveAppConfig(cfg AppConfig) error {
	path := configFilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
