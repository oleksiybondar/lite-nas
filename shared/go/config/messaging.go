package config

import (
	"time"

	"gopkg.in/ini.v1"
)

// MessagingConfig defines settings required to connect to NATS.
type MessagingConfig struct {
	URL         string
	UnixSocket  string
	ClientName  string
	InboxPrefix string
	CA          string
	Cert        string
	Key         string
	Timeout     time.Duration
}

// LoadMessagingConfig extracts and parses the [messaging] section from the INI file.
//
// Expected keys:
//   - url: NATS server address (e.g. "nats://localhost:4222")
//   - unix_socket: optional local relay socket for dialling the NATS URL
//   - client_name: logical name of the client/service
//   - ca: path to CA certificate
//   - cert: path to client certificate
//   - key: path to client private key
//   - timeout: duration string (e.g. "5s")
//
// timeout defaults to "5s" if not provided.
// An error is returned if parsing fails.
func LoadMessagingConfig(cfgFile *ini.File) (MessagingConfig, error) {
	section := cfgFile.Section("messaging")

	timeout, err := time.ParseDuration(section.Key("timeout").MustString("5s"))
	if err != nil {
		return MessagingConfig{}, err
	}

	certificate := loadCertificateConfig(section)

	return MessagingConfig{
		URL:        section.Key("url").String(),
		UnixSocket: section.Key("unix_socket").String(),
		ClientName: section.Key("client_name").String(),
		CA:         certificate.CA,
		Cert:       certificate.Cert,
		Key:        certificate.Key,
		Timeout:    timeout,
	}, nil
}
