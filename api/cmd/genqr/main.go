package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	qrcode "github.com/skip2/go-qrcode"
)

func main() {
	out := "fitloop-qr.png"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}

	// If FITLOOP_SCAN_URL is set (HTTPS landing page, e.g. https://app.example.com/start),
	// the QR opens that page for a branded experience; otherwise encodes sms: directly.
	var payload string
	if scan := os.Getenv("FITLOOP_SCAN_URL"); scan != "" {
		payload = scan
	} else {
		number := os.Getenv("LINQ_FROM_NUMBER")
		if number == "" {
			number = "+12054909704"
		}
		const body = "Hey FitLoop team! Help me find the right gear."
		payload = "sms:" + number + "?body=" + url.QueryEscape(body)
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
