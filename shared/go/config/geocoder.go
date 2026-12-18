package config

import (
	"errors"
	"net/url"

	"gopkg.in/ini.v1"
)

// LoadGeocoderURL reads the selected HTTPS endpoint. An empty value disables online lookup.
func LoadGeocoderURL(file *ini.File) (string, error) {
	endpoint := "https://nominatim.openstreetmap.org/reverse"
	if storage := file.Section("storage"); storage.HasKey("geocoder_url") {
		endpoint = storage.Key("geocoder_url").String()
	}
	if endpoint == "" {
		return "", nil
	}
	target, err := url.Parse(endpoint)
	if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil || target.ForceQuery || target.RawQuery != "" || target.Fragment != "" {
		return "", errors.New("geocoder_url must be an HTTPS endpoint without query or credentials")
	}
	return endpoint, nil
}
