package main

import (
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMockserverWidgetEndpoints(t *testing.T) {
	handler, err := NewHandler(Options{
		WidgetToken: "mock-dev-token", // #nosec G101 -- deterministic test fixture value
	})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}

	// Missing token -> 401.
	recUnauth := httptest.NewRecorder()
	handler.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, "/mock/widgets/paperless-inbox.json", nil))
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("missing token = %d, want 401", recUnauth.Code)
	}

	// Valid token -> 200 JSON.
	reqOK := httptest.NewRequest(http.MethodGet, "/mock/widgets/paperless-inbox.json", nil)
	reqOK.Header.Set("Authorization", "Token mock-dev-token")
	recOK := httptest.NewRecorder()
	handler.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK || !strings.Contains(recOK.Body.String(), `"totalDocuments"`) {
		t.Fatalf("valid token response = %d body=%s", recOK.Code, recOK.Body.String())
	}

	// Valid PNG poster.
	recPNG := httptest.NewRecorder()
	handler.ServeHTTP(recPNG, httptest.NewRequest(http.MethodGet, "/mock/widgets/poster-andor.png", nil))
	if recPNG.Code != http.StatusOK || recPNG.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("poster-andor.png = %d ct=%q", recPNG.Code, recPNG.Header().Get("Content-Type"))
	}
	if _, err := png.Decode(recPNG.Body); err != nil {
		t.Fatalf("poster-andor.png invalid PNG: %v", err)
	}

	// Unsafe SVG endpoint (for negative proxy tests).
	recSVG := httptest.NewRecorder()
	handler.ServeHTTP(recSVG, httptest.NewRequest(http.MethodGet, "/mock/widgets/unsafe.svg", nil))
	if recSVG.Code != http.StatusOK || recSVG.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("unsafe.svg = %d ct=%q", recSVG.Code, recSVG.Header().Get("Content-Type"))
	}
}
