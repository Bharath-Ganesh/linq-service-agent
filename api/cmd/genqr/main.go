package main

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
	"gopkg.in/yaml.v3"
)

type qrConfig struct {
	Output    string `yaml:"output"`
	ScanURL   string `yaml:"scan_url"`
	SMSNumber string `yaml:"sms_number"`
	Message   string `yaml:"message"`
}

func loadConfig(path string) (qrConfig, error) {
	var cfg qrConfig
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return cfg, err
	}
	cfg.Output = strings.TrimSpace(cfg.Output)
	cfg.ScanURL = strings.TrimSpace(cfg.ScanURL)
	cfg.SMSNumber = strings.TrimSpace(cfg.SMSNumber)
	cfg.Message = strings.TrimSpace(cfg.Message)
	if cfg.Output == "" {
		return cfg, fmt.Errorf("config.output is required")
	}
	if cfg.ScanURL == "" {
		if cfg.SMSNumber == "" {
			return cfg, fmt.Errorf("config.sms_number is required when scan_url is empty")
		}
		if cfg.Message == "" {
			return cfg, fmt.Errorf("config.message is required when scan_url is empty")
		}
	}
	return cfg, nil
}

func main() {
	configPath := flag.String("config", "config/genqr.yaml", "Path to genqr YAML config")
	outOverride := flag.String("out", "", "Optional output file override")
	flag.Parse()

	cfg, err := loadConfig(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed to read config:", err)
		fmt.Fprintln(os.Stderr, "tip: copy config/genqr.example.yaml to config/genqr.yaml")
		os.Exit(1)
	}
	out := cfg.Output
	if *outOverride != "" {
		out = *outOverride
	}

	var payload string
	if cfg.ScanURL != "" {
		payload = cfg.ScanURL
	} else {
		payload = "sms:" + cfg.SMSNumber + "?body=" + url.QueryEscape(cfg.Message)
	}

	if dir := filepath.Dir(out); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	if err := qrcode.WriteFile(payload, qrcode.High, 512, out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", out)
}
