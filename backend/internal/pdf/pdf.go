// Package pdf turns the print-ready HTML of go-spit into PDF files, with an engine installed next to the application:
// WeasyPrint in the image of the monolith (see cmd/fihub/Dockerfile), else a Chromium-based browser (development).
package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ErrUnavailable is returned when no engine is installed
var ErrUnavailable = errors.New("export-pdf-unavailable")

// policy keeps the page from loading anything, whatever ends up in it
const policy = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">`

// running allows one engine at a time: they need memory
var running = make(chan struct{}, 1)

// FromHTML renders a page, which must hold everything it shows, to a PDF
func FromHTML(ctx context.Context, page []byte) ([]byte, error) {
	weasyprint, browser := find("weasyprint"), find(browsers...)
	if weasyprint == "" && browser == "" {
		return nil, ErrUnavailable
	}
	select {
	case running <- struct{}{}:
		defer func() { <-running }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if weasyprint != "" {
		var output, failure bytes.Buffer
		cmd := exec.CommandContext(ctx, weasyprint, "--allowed-protocols", "data", "-", "-")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(page), &output, &failure
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("weasyprint: %w: %s", errors.Join(err, ctx.Err()), failure.Bytes())
		}
		return output.Bytes(), nil
	}
	return fromBrowser(ctx, browser, page)
}

var browsers = []string{
	"chromium", "google-chrome", "chrome", "msedge",
	`C:\Program Files\Google\Chrome\Application\chrome.exe`,
	`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
	"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
}

func find(names ...string) string {
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func fromBrowser(ctx context.Context, browser string, page []byte) ([]byte, error) {
	dir, err := os.MkdirTemp("", "fihub-pdf-")
	if err != nil {
		return nil, err
	}
	defer func() { go removeDir(dir) }()
	source, target := filepath.Join(dir, "page.html"), filepath.Join(dir, "page.pdf")
	if err = os.WriteFile(source, bytes.Replace(page, []byte("<head>"), []byte("<head>"+policy), 1), 0o600); err != nil {
		return nil, err
	}
	output, err := exec.CommandContext(ctx, browser, "--headless=new", "--disable-gpu", "--no-first-run", "--no-pdf-header-footer",
		"--user-data-dir="+filepath.Join(dir, "profile"), "--print-to-pdf="+target, "file:///"+filepath.ToSlash(source)).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("browser: %w: %s", errors.Join(err, ctx.Err()), output)
	}
	// Edge exits before its detached process has written the file
	for {
		if content, err := os.ReadFile(target); err == nil && bytes.HasSuffix(bytes.TrimSpace(content), []byte("%%EOF")) {
			return content, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("browser wrote no PDF: %w", ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// removeDir retries while a detached browser still holds its files (Windows)
func removeDir(dir string) {
	for range 20 {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
