package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	// Self-hosted mode
	Mode string `json:"mode"` // "self" or "cloud"

	// Self-hosted (SSH tunnel)
	SSHHost       string `json:"ssh_host"`
	SSHUser       string `json:"ssh_user"`
	SSHPort       int    `json:"ssh_port"`
	SSHKeyPath    string `json:"ssh_key_path"`
	SocksPort     int    `json:"socks_port"`
	BridgePort    int    `json:"bridge_port"`

	// Cloud mode
	CloudToken    string `json:"cloud_token"`
	CloudEndpoint string `json:"cloud_endpoint"`

	// Proxy target (Anthropic API)
	ProxyTarget   string `json:"proxy_target"`

	// Monitor
	CheckInterval int  `json:"check_interval"`
	AutoRestart   bool `json:"auto_restart"`

	// System
	Autostart bool `json:"autostart"` // запуск вместе с Windows

	// Updates - базовый URL папки на сервере с version.txt и klad.exe
	UpdateURL string `json:"update_url"`

	// Монетизация (легальная): реферальная ссылка VPS и ссылка для донатов
	VPSRefURL  string `json:"vps_ref_url"`
	SupportURL string `json:"support_url"`
}

func Default() *Config {
	return &Config{
		Mode:          "self",
		SSHHost:       "your-vps-ip",
		SSHUser:       "root",
		SSHPort:       22,
		SSHKeyPath:    "",
		SocksPort:     1080,
		BridgePort:    8118,
		CloudToken:    "",
		CloudEndpoint: "https://proxy.claude-proxy.app",
		ProxyTarget:   "api.anthropic.com:443",
		CheckInterval: 30,
		AutoRestart:   true,
		Autostart:     false,
		UpdateURL:     "http://213.108.21.67:8081/klad/",
		VPSRefURL:     "https://aeza.net/?ref=863795",
		SupportURL:    "", // CloudTips/донат - заполнить, когда будет ссылка
	}
}

// Normalize заполняет пропущенные/некорректные значения разумными дефолтами,
// чтобы битый или частичный config.json не ронял приложение.
func (c *Config) Normalize() {
	d := Default()
	if c.Mode != "self" && c.Mode != "cloud" {
		c.Mode = d.Mode
	}
	if c.SSHPort <= 0 || c.SSHPort > 65535 {
		c.SSHPort = d.SSHPort
	}
	if c.SocksPort <= 0 || c.SocksPort > 65535 {
		c.SocksPort = d.SocksPort
	}
	if c.BridgePort <= 0 || c.BridgePort > 65535 {
		c.BridgePort = d.BridgePort
	}
	if c.ProxyTarget == "" {
		c.ProxyTarget = d.ProxyTarget
	}
	if c.CheckInterval < 5 {
		c.CheckInterval = d.CheckInterval
	}
	// Гарантируем завершающий слэш, чтобы корректно склеивать version.txt/klad.exe.
	if c.UpdateURL != "" && !strings.HasSuffix(c.UpdateURL, "/") {
		c.UpdateURL += "/"
	}
}

// SocksAddr - локальный адрес SOCKS5 (всегда только loopback).
func (c *Config) SocksAddr() string {
	return fmt.Sprintf("127.0.0.1:%d", c.SocksPort)
}

// BridgeAddr - локальный адрес HTTP-бриджа (всегда только loopback,
// чтобы прокси не торчал в локальную сеть).
func (c *Config) BridgeAddr() string {
	return fmt.Sprintf("127.0.0.1:%d", c.BridgePort)
}

func ConfigDir() string {
	dir := os.Getenv("APPDATA")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	d := filepath.Join(dir, "klad")
	os.MkdirAll(d, 0755)
	return d
}

func ConfigPath() string {
	return filepath.Join(ConfigDir(), "config.json")
}

func Load() *Config {
	cfg := Default()
	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		return cfg
	}
	json.Unmarshal(data, cfg)
	cfg.Normalize()
	return cfg
}

func (c *Config) Save() error {
	fn := ConfigPath()
	os.MkdirAll(filepath.Dir(fn), 0755)
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(fn, data, 0644)
}

func (c *Config) Validate() error {
	if c.Mode == "self" {
		if c.SSHHost == "" || c.SSHHost == "your-vps-ip" {
			return fmt.Errorf("укажите адрес VPS в настройках")
		}
		if c.SSHUser == "" {
			return fmt.Errorf("укажите SSH пользователя")
		}
	} else if c.Mode == "cloud" {
		if c.CloudToken == "" {
			return fmt.Errorf("укажите токен для облачного режима")
		}
	} else {
		return fmt.Errorf("неизвестный режим: %s", c.Mode)
	}
	return nil
}
