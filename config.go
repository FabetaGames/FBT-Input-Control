package main

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
)

type Config struct {
	Port     int    `json:"port"`
	Token    string `json:"token"`
	Keyboard bool   `json:"keyboard"`
	Mouse    bool   `json:"mouse"`
	Pad      bool   `json:"pad"`
	Layout   string `json:"layout"`
	Skin     string `json:"skin"`  // auto, xbox, ps5, switch
	Shell    string `json:"shell"` // original, preto, branco
	MouseCol string `json:"mouseColor"`
	Theme    string `json:"theme"` // escuro, claro, vidro
	Accent   string `json:"accent"`
	PadHide  bool   `json:"padHide"` // some com o desenho quando não há controle ligado
	LastPad  string `json:"lastPad"` // último controle detectado, para o modo automático
	Delay    int    `json:"delay"`   // ms, para casar com a placa de captura
}

func defaultConfig() Config {
	return Config{Port: 7331, Token: newToken(), Keyboard: true, Mouse: true, Pad: true,
		Layout: "esquerda", Skin: "auto", PadHide: true, LastPad: "xbox", Shell: "original", MouseCol: "cinza", Theme: "escuro", Accent: "#22d3ee"}
}

// Token curto porque será digitado à mão no outro PC; sem 0/o/1/l/i.
func newToken() string {
	const abc = "abcdefghjkmnpqrstuvwxyz23456789"
	out := make([]byte, 0, 8)
	b := make([]byte, 1)
	for len(out) < 8 {
		rand.Read(b)
		if int(b[0]) < 256/len(abc)*len(abc) {
			out = append(out, abc[int(b[0])%len(abc)])
		}
	}
	return string(out)
}

var (
	accentRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	tokenRe  = regexp.MustCompile(`^[a-z0-9]{8,64}$`)
)

func (c Config) sane() Config {
	d := defaultConfig()
	if c.Port < 1 || c.Port > 65535 {
		c.Port = d.Port
	}
	if !tokenRe.MatchString(c.Token) {
		c.Token = d.Token
	}
	if layouts[c.Layout] == nil {
		c.Layout = d.Layout
	}
	switch c.Skin {
	case "auto", "xbox", "ps5", "switch":
	default:
		c.Skin = d.Skin
	}
	switch c.LastPad {
	case "xbox", "ps4", "ps5", "switch":
	default:
		c.LastPad = d.LastPad
	}
	if c.Shell != "preto" && c.Shell != "branco" {
		c.Shell = d.Shell
	}
	if c.MouseCol != "branco" && c.MouseCol != "preto" {
		c.MouseCol = d.MouseCol
	}
	switch c.Theme {
	case "escuro", "claro", "vidro":
	default:
		c.Theme = d.Theme
	}
	if !accentRe.MatchString(c.Accent) {
		c.Accent = d.Accent
	}
	c.Delay = max(0, min(c.Delay, 3000))
	return c
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "FBT Input Control", "config.json")
}

// loadConfig informa também se é a primeira execução. As configurações do
// nome antigo (InputLink) são aproveitadas, para o endereço no OBS não mudar.
func loadConfig(path string) (c Config, first bool) {
	c = defaultConfig()
	b, err := os.ReadFile(path)
	if err != nil {
		first = true
		b, err = os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(path)), "InputLink", "config.json"))
	}
	if err == nil && json.Unmarshal(b, &c) != nil {
		c = defaultConfig()
	}
	return c.sane(), first
}

func saveConfig(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(path, b, 0o600)
}
