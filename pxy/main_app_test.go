package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jovulic/surf/pxy/internal/browser"
	"github.com/jovulic/surf/pxy/internal/config"
)

func TestAppStart_RejectsInvalidProfilesDir(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}

	app := NewApp(nil, browser.NewBrowserManager(filePath), config.Config{})
	if err := app.Start(context.Background()); err == nil {
		t.Fatal("expected App.Start to fail when profilesDir is not a directory")
	}
}
