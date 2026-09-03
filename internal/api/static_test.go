package api

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSPAHandlerServesIndexAndClientRoutes(t *testing.T) {
	handler := newSPAHandler(testAssets())
	for _, path := range []string{"/", "/interfaces", "/changesets/example"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "RouteForge UI") {
			t.Fatalf("GET %s: status = %d, body = %q", path, response.Code, response.Body.String())
		}
		if response.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("GET %s: Cache-Control = %q", path, response.Header().Get("Cache-Control"))
		}
	}
}

func TestSPAHandlerServesHashedAssetsWithLongCache(t *testing.T) {
	handler := newSPAHandler(testAssets())
	request := httptest.NewRequest(http.MethodGet, "/assets/app-123.js", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != "console.log('routeforge')" {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q", response.Header().Get("Cache-Control"))
	}
}

func TestSPAHandlerDoesNotMaskUnknownAPIEndpoints(t *testing.T) {
	handler := newSPAHandler(testAssets())
	for _, path := range []string{"/api", "/api/v1/unknown"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"not_found"`) {
			t.Fatalf("GET %s: status = %d, body = %q", path, response.Code, response.Body.String())
		}
	}
}

func TestSPAHandlerDoesNotReturnIndexForMissingAsset(t *testing.T) {
	handler := newSPAHandler(testAssets())
	request := httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "RouteForge UI") {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func testAssets() fs.FS {
	return fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html><title>RouteForge UI</title>")},
		"assets/app-123.js": {Data: []byte("console.log('routeforge')")},
	}
}
