package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// TestGeocoderRefusesRedirect verifies a redirect cannot select an alternate path.
func TestGeocoderRefusesRedirect(t *testing.T) {
	origin := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/other" {
			writer.WriteHeader(http.StatusOK)
			return
		}
		http.Redirect(writer, request, "/other", http.StatusFound)
	}))
	t.Cleanup(origin.Close)
	relay := testReverseLookup(t, origin)
	result := httptest.NewRecorder()
	relay.ServeHTTP(result, httptest.NewRequest(http.MethodGet, "/reverse?lat=55&lon=12", nil))
	if result.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", result.Code, http.StatusBadGateway)
	}
}

// TestGeocoderUsesConfiguredPath verifies request parameters cannot select the outbound URL.
func TestGeocoderUsesConfiguredPath(t *testing.T) {
	origin := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.RawQuery != "accept-language=en&addressdetails=1&format=jsonv2&lat=55.000000&lon=12.000000&namedetails=1" || request.URL.Path != "/configured" {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = writer.Write([]byte(`{"address":{}}`))
	}))
	t.Cleanup(origin.Close)
	relay := testReverseLookup(t, origin)
	result := httptest.NewRecorder()
	relay.ServeHTTP(result, httptest.NewRequest(http.MethodGet, "/reverse?lat=55&lon=12&url=https%3A%2F%2Fexample.test", nil))
	if result.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", result.Code, http.StatusOK)
	}
}

// testReverseLookup runs the production client policy with the disposable origin's trusted TLS transport.
func testReverseLookup(t *testing.T, origin *httptest.Server) reverseLookup {
	t.Helper()
	target, err := url.Parse(origin.URL + "/configured")
	if err != nil {
		t.Fatal(err)
	}
	client := newGeocoderClient()
	client.Transport = origin.Client().Transport
	return reverseLookup{target: *target, client: client}
}
