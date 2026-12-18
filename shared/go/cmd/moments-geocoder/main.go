// Command moments-geocoder forwards reverse lookups to the configured HTTPS geocoder.
package main

import (
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"gopkg.in/ini.v1"

	"lite-nas/shared/config"
)

// main loads the operator's endpoint and listens on the gateway of Moments' dedicated bridge.
func main() {
	file, err := ini.Load("/etc/lite-nas/moments.conf")
	if err != nil {
		log.Fatal(err)
	}
	endpoint, err := config.LoadGeocoderURL(file)
	if err != nil {
		log.Fatal(err)
	}
	if endpoint == "" {
		return
	}
	target, err := url.Parse(endpoint)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /reverse", reverseLookup{target: *target, client: newGeocoderClient()})
	server := &http.Server{
		Addr:              "172.30.84.1:8084",
		Handler:           mux,
		ReadTimeout:       3 * time.Second,
		ReadHeaderTimeout: time.Second,
		WriteTimeout:      3 * time.Second,
		IdleTimeout:       10 * time.Second,
		MaxHeaderBytes:    4096,
	}
	log.Fatal(server.ListenAndServe())
}

// newGeocoderClient contacts only the configured TLS authority and declines redirects.
func newGeocoderClient() *http.Client {
	return &http.Client{
		// Use a direct TLS connection only to the configured authority.
		Transport:     &http.Transport{},
		Timeout:       2500 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// reverseLookup translates coordinates into a bounded request to one configured URL.
type reverseLookup struct {
	target url.URL
	client *http.Client
}

// ServeHTTP accepts coordinates and copies only a successful bounded JSON response.
func (relay reverseLookup) ServeHTTP(writer http.ResponseWriter, inbound *http.Request) {
	query, err := url.ParseQuery(inbound.URL.RawQuery)
	latitude, latErr := strconv.ParseFloat(query.Get("lat"), 64)
	longitude, lonErr := strconv.ParseFloat(query.Get("lon"), 64)
	if err != nil || latErr != nil || lonErr != nil ||
		!(latitude >= -90 && latitude <= 90 && longitude >= -180 && longitude <= 180) {
		http.Error(writer, "invalid coordinates", http.StatusBadRequest)
		return
	}
	target := relay.target
	target.RawQuery = url.Values{
		"lat": {strconv.FormatFloat(latitude, 'f', 6, 64)}, "lon": {strconv.FormatFloat(longitude, 'f', 6, 64)},
		"format": {"jsonv2"}, "addressdetails": {"1"}, "namedetails": {"1"}, "accept-language": {"en"},
	}.Encode()
	request, err := http.NewRequestWithContext(inbound.Context(), http.MethodGet, target.String(), nil)
	if err != nil {
		http.Error(writer, "geocoder unavailable", http.StatusBadGateway)
		return
	}
	request.Header.Set("User-Agent", "LiteNAS-Moments/0.1 (+https://github.com/oleksiybondar/lite-nas)")
	response, err := relay.client.Do(request)
	if err != nil {
		http.Error(writer, "geocoder unavailable", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		http.Error(writer, "geocoder unavailable", http.StatusBadGateway)
		return
	}
	const maxBody = 64 << 10
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		http.Error(writer, "geocoder unavailable", http.StatusBadGateway)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_, _ = writer.Write(body)
}
