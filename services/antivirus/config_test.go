package main

import (
	"strings"
	"testing"

	"lite-nas/shared/testutil/fileiotest"
)

func TestLoadAntivirusConfigUsesSharedHostPrefixDefault(t *testing.T) {
	t.Parallel()

	cfg, err := loadAntivirusConfig(antivirusConfigReader(""))
	if err != nil {
		t.Fatalf("loadAntivirusConfig() error = %v", err)
	}
	if cfg.HostPrefix != "/mnt/host" {
		t.Fatalf("HostPrefix = %q, want /mnt/host", cfg.HostPrefix)
	}
}

func TestLoadAntivirusConfigAcceptsNativeHostPrefix(t *testing.T) {
	t.Parallel()

	cfg, err := loadAntivirusConfig(antivirusConfigReader("/"))
	if err != nil {
		t.Fatalf("loadAntivirusConfig() error = %v", err)
	}
	if cfg.HostPrefix != "/" {
		t.Fatalf("HostPrefix = %q, want /", cfg.HostPrefix)
	}
}

func TestLoadAntivirusConfigRejectsRelativeHostPrefix(t *testing.T) {
	t.Parallel()

	if _, err := loadAntivirusConfig(antivirusConfigReader("mnt/host")); err == nil {
		t.Fatal("loadAntivirusConfig() accepted a relative host_prefix")
	}
}

func antivirusConfigReader(hostPrefix string) fileiotest.Reader {
	data := antivirusConfigFixture()
	if hostPrefix == "" {
		data = strings.Replace(data, "host_prefix=__HOST_PREFIX__\n", "", 1)
	} else {
		data = strings.Replace(data, "host_prefix=__HOST_PREFIX__", "host_prefix="+hostPrefix, 1)
	}
	return fileiotest.Reader{Data: []byte(data)}
}

func antivirusConfigFixture() string {
	return "[messaging]\n" +
		"url=tls://127.0.0.1:4222\n" +
		"client_name=antivirus\n" +
		"ca=/etc/lite-nas/certificates/transport/root-ca.crt\n" +
		"cert=/etc/lite-nas/certificates/transport/lite-nas-antivirus/client.crt\n" +
		"key=/etc/lite-nas/certificates/transport/lite-nas-antivirus/client.key\n" +
		"timeout=5s\n" +
		"[auth]\n" +
		"ca=/etc/lite-nas/certificates/identities/root-ca.crt\n" +
		"cert=/etc/lite-nas/certificates/identities/lite-nas-antivirus/client.crt\n" +
		"key=/etc/lite-nas/certificates/identities/lite-nas-antivirus/client.key\n" +
		"service_name=antivirus\n" +
		"service_login=lite-nas-antivirus\n" +
		"[logging]\n" +
		"level=warn\n" +
		"format=rfc5424\n" +
		"output=file\n" +
		"file_path=/var/log/lite-nas/antivirus.log\n" +
		"[scan]\n" +
		"fs_types=vfat,exfat,ntfs,ntfs3,ext4\n" +
		"mount_prefixes=/media,/mnt\n" +
		"excluded_mount_prefixes=/run/user,/var/lib/docker/zfs/graph\n" +
		"timeout=30m\n" +
		"host_prefix=__HOST_PREFIX__\n"
}
