package nfsmigration

import (
	"strings"
	"testing"
)

const productionExports = `/LiteNAS       192.168.0.0/16(sync,wdelay,hide,no_subtree_check,fsid=0,sec=sys,rw,secure,root_squash,no_all_squash)
/LiteNAS       100.0.0.0/8(sync,wdelay,hide,no_subtree_check,fsid=0,sec=sys,rw,secure,root_squash,no_all_squash)
/LiteNAS/photos
        192.168.0.0/16(sync,wdelay,hide,no_subtree_check,sec=sys,rw,secure,root_squash,no_all_squash)
/LiteNAS/photos
        100.0.0.0/8(sync,wdelay,hide,no_subtree_check,sec=sys,rw,secure,root_squash,no_all_squash)
/LiteNAS/documents
        192.168.0.0/16(sync,wdelay,hide,no_subtree_check,sec=sys,rw,secure,root_squash,no_all_squash)
/LiteNAS/documents
        100.0.0.0/8(sync,wdelay,hide,no_subtree_check,sec=sys,rw,secure,root_squash,no_all_squash)
/LiteNAS/projects
        192.168.0.0/16(sync,wdelay,hide,no_subtree_check,sec=sys,rw,secure,root_squash,no_all_squash)
/LiteNAS/projects
        100.0.0.0/8(sync,wdelay,hide,no_subtree_check,sec=sys,rw,secure,root_squash,no_all_squash)
`

const productionServer = `[nfsd]
host = 192.168.10.5
port = 2050
vers4.0 = off
lease-time = 80
grace-time = 100
threads = 8
[mountd]
manage-gids = yes
`

// TestProductionConversion preserves the root, three mount paths, and both client ACLs.
func TestProductionConversion(t *testing.T) {
	config, notes, err := Convert("/LiteNAS", "", productionExports, productionServer, ActiveExports)
	if err != nil {
		t.Fatal(err)
	}
	for value, count := range map[string]int{
		`Path = "/shares";`: 1, `Pseudo = "/";`: 1,
		`Pseudo = "/photos";`: 1, `Pseudo = "/documents";`: 1, `Pseudo = "/projects";`: 1,
		`Clients = 192.168.0.0/16;`: 4, `Clients = 100.0.0.0/8;`: 4,
		"Access_Type = None;": 5, "Access_Type = RW;": 8, "Squash = root_squash;": 8,
		"PrivilegedPort = true;": 8, "NFS_Commit = true;": 8, "Manage_Gids = true;": 1,
		"Bind_addr = 192.168.10.5;": 1, "NFS_Port = 2050;": 1, "Minor_Versions = 1, 2;": 1,
		"Lease_Lifetime = 80;": 1, "Grace_Period = 100;": 1,
		`%include "/var/lib/lite-nas/nfs/exports.conf"`: 1,
	} {
		if got := strings.Count(config, value); got != count {
			t.Errorf("%q occurred %d times, want %d", value, got, count)
		}
	}
	if !strings.Contains(strings.Join(notes, "\n"), "[nfsd] threads") {
		t.Fatalf("missing report for untranslated kernel setting: %v", notes)
	}
}

// TestRejectUnsupportedPolicies verifies conversion cannot quietly widen access or change paths.
func TestRejectUnsupportedPolicies(t *testing.T) {
	for name, input := range map[string]string{
		"unsupported client":   strings.Replace(productionExports, "192.168.0.0/16", "*.example.com", 1),
		"unsupported security": strings.Replace(productionExports, "sec=sys", "sec=krb5p", 1),
		"outside mount":        strings.Replace(productionExports, "/LiteNAS/photos", "/LiteNAS-backup/photos", 1),
		"conflicting overlap":  strings.Replace(productionExports, "100.0.0.0/8(sync,wdelay,hide,no_subtree_check,fsid=0,sec=sys,rw", "192.168.1.0/24(sync,wdelay,hide,no_subtree_check,fsid=0,sec=sys,ro", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if config, _, err := Convert("/LiteNAS", "", input, productionServer, ActiveExports); err == nil || config != "" {
				t.Fatalf("expected no candidate for unsupported export policy, got %v", err)
			}
		})
	}
}

// TestListenerMustBeExplicit verifies an unspecified listener needs an explicit production choice.
func TestListenerMustBeExplicit(t *testing.T) {
	if _, _, err := Convert("/LiteNAS", "", productionExports, "[nfsd]\nvers4=yes\n", ActiveExports); err == nil {
		t.Fatal("expected listener error")
	}
	if _, _, err := Convert("/LiteNAS", "::1", productionExports, "[nfsd]\nvers4=yes\n", ActiveExports); err != nil {
		t.Fatal(err)
	}
}

// TestExportsFile verifies raw exports use kernel defaults and preserve all explicit clients.
func TestExportsFile(t *testing.T) {
	input := "/LiteNAS 192.168.0.0/16(rw,fsid=0) \\\n 100.0.0.0/8(rw,fsid=0) # production clients\n/LiteNAS/photos 192.168.0.0/16(ro) 100.0.0.0/8\n"
	config, _, err := Convert("", "", input, productionServer, ExportsFile)
	if err != nil {
		t.Fatal(err)
	}
	for value, count := range map[string]int{
		"# LiteNAS NFS host root: /LiteNAS": 1,
		`Pseudo = "/";`:                     1, `Pseudo = "/photos";`: 1,
		"Clients = 192.168.0.0/16;": 2, "Clients = 100.0.0.0/8;": 2,
		"Access_Type = RW;": 2, "Access_Type = RO;": 2,
		"PrivilegedPort = true;": 4, "Squash = root_squash;": 4,
	} {
		if got := strings.Count(config, value); got != count {
			t.Errorf("%q occurred %d times, want %d", value, got, count)
		}
	}
}

// TestConfigIncludesRequireResolvedInput prevents browser migration from ignoring a host include.
func TestConfigIncludesRequireResolvedInput(t *testing.T) {
	config, _, err := Convert("/LiteNAS", "::1", productionExports, "[nfsd]\ninclude = /etc/nfs.conf.d/host.conf\n", ActiveExports)
	if err == nil || config != "" || !strings.Contains(err.Error(), "nfsconf --dump") {
		t.Fatalf("expected unresolved settings error, got %v", err)
	}
}
