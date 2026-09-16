package browser

import (
	"encoding/json"
	"testing"
)

func TestParseBrowserType(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected BrowserType
	}{
		{"chrome lowercase", "chrome", BrowserCHROME},
		{"chrome uppercase", "CHROME", BrowserCHROME},
		{"chrome mixed", "ChRoMe", BrowserCHROME},
		{"empty string", "", BrowserUNSPECIFIED},
		{"unknown string", "unknown", BrowserUNSPECIFIED},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseBrowserType(tt.input)
			if result != tt.expected {
				t.Errorf("ParseBrowser(%q) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestHandleClientMessage_BrowserClose(t *testing.T) {
	b := &Browser{browserType: BrowserCHROME}
	req := map[string]any{"id": 1, "method": "Browser.close"}
	msg, _ := json.Marshal(req)

	resp, forward := b.handleClientMessage(msg)
	if forward {
		t.Error("expected forward to be false")
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}

	var res map[string]any
	if err := json.Unmarshal(resp, &res); err != nil {
		t.Fatal(err)
	}
	if res["id"].(float64) != 1 {
		t.Errorf("expected id 1, got %v", res["id"])
	}
}

func TestBrowser_Endpoint(t *testing.T) {
	t.Run("chrome fallback", func(t *testing.T) {
		b := &Browser{browserType: BrowserCHROME, port: 9222}
		endpoint := b.Endpoint()
		expected := "ws://127.0.0.1:9222"
		if endpoint != expected {
			t.Errorf("expected %q, got %q", expected, endpoint)
		}
	})

	t.Run("unspecified panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Error("expected Endpoint to panic on unspecified browser type")
			}
		}()
		b := &Browser{browserType: BrowserUNSPECIFIED, port: 9222}
		_ = b.Endpoint()
	})

	t.Run("unsupported panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Error("expected Endpoint to panic on unsupported browser type")
			}
		}()
		b := &Browser{browserType: BrowserType(999), port: 9222}
		_ = b.Endpoint()
	})
}
