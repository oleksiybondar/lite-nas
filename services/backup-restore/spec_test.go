package backuprestore

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// Requirements: backup-restore/FR-002.
func TestPackagedBeforeStartupSpecSelectsHostScript(t *testing.T) {
	path := "../../configs/etc/lite-nas/backup.d/before-startup.conf"
	got, err := LoadSpec(path, "before-startup")
	if err != nil {
		t.Fatal(err)
	}
	want := Spec{
		Application: "before-startup",
		SourcePath:  path,
		Plugin:      "file",
		Selections:  []Selection{{Path: "/etc/lite-nas/before-startup.sh"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("before-startup spec = %#v, want %#v", got, want)
	}
}

// Requirements: backup-restore/FR-003.
func TestPackagedCloudflaredSpecUsesFilePlugin(t *testing.T) {
	path := "../../configs/etc/lite-nas/backup.d/cloudflared.conf"
	got, err := LoadSpec(path, "cloudflared")
	if err != nil {
		t.Fatal(err)
	}
	want := Spec{
		Application: "cloudflared",
		SourcePath:  path,
		Plugin:      "file",
		Selections: []Selection{
			{Path: "/etc/cloudflared", Directory: true},
			{Path: "/etc/systemd/system/cloudflared.service.d", Directory: true, Optional: true},
		},
		RestartUnits: []string{"cloudflared.service"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Cloudflare spec = %#v, want %#v", got, want)
	}
}

// Requirements: backup-restore/FR-002.
func TestPackagedPostfixSpecDoesNotSelectNestedFiles(t *testing.T) {
	path := "../../configs/etc/lite-nas/backup.d/postfix.conf"
	if _, err := LoadSpec(path, "postfix"); err != nil {
		t.Fatalf("LoadSpec(%q) error = %v", path, err)
	}
}

// Requirements: backup-restore/FR-002, operational-safety-automation/BR-001.
// TestPackagedOperationalSafetySpecSelectsRuntimeConfiguration checks that
// the recipe captures the service rules, identity, state, and unit files.
func TestPackagedOperationalSafetySpecSelectsRuntimeConfiguration(t *testing.T) {
	path := "../../configs/etc/lite-nas/backup.d/operational-safety-automation.conf"
	got, err := LoadSpec(path, "operational-safety-automation")
	if err != nil {
		t.Fatal(err)
	}
	want := Spec{
		Application: "operational-safety-automation", SourcePath: path, Plugin: "file",
		Selections: []Selection{
			{Path: "/etc/lite-nas/operational-safety-automation.conf"},
			{Path: "/etc/lite-nas/operational-safety-automation", Directory: true},
			{Path: "/var/lib/lite-nas/operational-safety-automation/event-ids", Directory: true},
			{Path: "/etc/lite-nas/operational-safety-automation.env"},
			{Path: "/etc/lite-nas/log-analysis/rules.d/operational-safety-automation.json"},
			{Path: "/etc/systemd/system/lite-nas-operational-safety-automation.service"},
			{Path: "/etc/systemd/system/lite-nas-operational-safety-automation-effect.socket"},
			{Path: "/etc/systemd/system/lite-nas-operational-safety-automation-effect@.service"},
			{Path: "/etc/lite-nas/certificates/transport/root-ca.crt"},
			{Path: "/etc/lite-nas/certificates/transport/lite-nas-ops-automation", Directory: true},
			{Path: "/etc/lite-nas/certificates/identities/root-ca.crt"},
			{Path: "/etc/lite-nas/certificates/identities/lite-nas-ops-automation", Directory: true},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("operational safety spec = %#v, want %#v", got, want)
	}
}

// Requirements: backup-restore/FR-002, sensor-monitor/BR-001.
// TestPackagedSensorMonitorSpecIncludesConfigurationAndTransportIdentity checks
// that the service's runtime configuration and NATS identity are restorable.
func TestPackagedSensorMonitorSpecIncludesConfigurationAndTransportIdentity(t *testing.T) {
	path := "../../configs/etc/lite-nas/backup.d/sensor-monitor.conf"
	got, err := LoadSpec(path, "sensor-monitor")
	if err != nil {
		t.Fatal(err)
	}
	want := Spec{
		Application: "sensor-monitor", SourcePath: path, Plugin: "file",
		RestartUnits: []string{"lite-nas-sensor-monitor.service"},
		Selections: []Selection{
			{Path: "/etc/lite-nas/sensor-monitor.conf"},
			{Path: "/etc/lite-nas/sensor-names.json"},
			{Path: "/etc/lite-nas/certificates/transport/root-ca.crt"},
			{Path: "/etc/lite-nas/certificates/transport/lite-nas-sensor-monitor", Directory: true},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sensor monitor spec = %#v, want %#v", got, want)
	}
}

// Requirements: backup-restore/FR-002, security-automation/BR-001.
func TestPackagedSecurityAutomationCLISpecIncludesTransportTrust(t *testing.T) {
	path := "../../configs/etc/lite-nas/backup.d/security-automation-cli.conf"
	got, err := LoadSpec(path, "security-automation-cli")
	if err != nil {
		t.Fatal(err)
	}
	want := Spec{
		Application: "security-automation-cli", SourcePath: path, Plugin: "file",
		Selections: []Selection{
			{Path: "/etc/lite-nas/security-automation-cli.conf"},
			{Path: "/etc/lite-nas/certificates/transport/root-ca.crt"},
			{Path: "/etc/lite-nas/certificates/transport/lite-nas-security-automation-cli", Directory: true},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("security automation CLI spec = %#v, want %#v", got, want)
	}
}

// Requirements: backup-restore/FR-002, journal-manager/BR-001.
func TestPackagedJournalManagerSpecSelectsConfigurationAndRestart(t *testing.T) {
	path := "../../configs/etc/lite-nas/backup.d/journal-manager.conf"
	got, err := LoadSpec(path, "journal-manager")
	if err != nil {
		t.Fatal(err)
	}
	want := Spec{
		Application:  "journal-manager",
		SourcePath:   path,
		Plugin:       "file",
		Selections:   []Selection{{Path: "/etc/lite-nas/journal-manager.conf"}},
		RestartUnits: []string{"lite-nas-journal-manager.service"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("journal-manager spec = %#v, want %#v", got, want)
	}
}

// Requirements: backup-restore/FR-002.
func TestPackagedLogrotateSpecSelectsHostPolicy(t *testing.T) {
	path := "../../configs/etc/lite-nas/backup.d/logrotate.conf"
	got, err := LoadSpec(path, "logrotate")
	if err != nil {
		t.Fatal(err)
	}
	want := Spec{
		Application: "logrotate",
		SourcePath:  path,
		Plugin:      "file",
		Selections: []Selection{
			{Path: "/etc/logrotate.conf"},
			{Path: "/etc/logrotate.d", Directory: true},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("logrotate spec = %#v, want %#v", got, want)
	}
}

// Requirements: backup-restore/FR-002.
func TestPackagedHostSecuritySpecsSelectConfiguration(t *testing.T) {
	cases := []struct {
		name       string
		selections []Selection
	}{
		{name: "pam", selections: []Selection{{Path: "/etc/pam.d", Directory: true}, {Path: "/etc/security", Directory: true}}},
		{name: "auditd", selections: []Selection{{Path: "/etc/audit", Directory: true}}},
		{name: "ssh", selections: []Selection{{Path: "/etc/ssh/sshd_config"}, {Path: "/etc/ssh/sshd_config.d", Directory: true, Optional: true}}},
		{name: "journald", selections: []Selection{{Path: "/etc/systemd/journald.conf", Optional: true}, {Path: "/etc/systemd/journald.conf.d", Directory: true, Optional: true}}},
		{name: "nginx", selections: []Selection{{Path: "/etc/nginx", Directory: true, Optional: true}, {Path: "/etc/lite-nas/certificates/nginx", Directory: true, Optional: true}, {Path: "/etc/lite-nas/nginx.env", Optional: true}}},
		{name: "privilege-policy", selections: []Selection{{Path: "/etc/sudoers", Optional: true}, {Path: "/etc/sudoers.d", Directory: true, Optional: true}, {Path: "/etc/polkit-1/rules.d", Directory: true, Optional: true}}},
		{name: "kernel-hardening", selections: []Selection{{Path: "/etc/sysctl.conf", Optional: true}, {Path: "/etc/sysctl.d", Directory: true, Optional: true}, {Path: "/etc/modprobe.d", Directory: true, Optional: true}, {Path: "/etc/modules", Optional: true}, {Path: "/etc/modules-load.d", Directory: true, Optional: true}}},
		{name: "storage-recovery", selections: []Selection{{Path: "/etc/fstab"}, {Path: "/etc/crypttab", Optional: true}}},
		{name: "time-sync", selections: []Selection{{Path: "/etc/systemd/timesyncd.conf", Optional: true}, {Path: "/etc/systemd/timesyncd.conf.d", Directory: true, Optional: true}, {Path: "/etc/chrony", Directory: true, Optional: true}, {Path: "/etc/chrony.conf", Optional: true}}},
		{name: "package-trust", selections: []Selection{{Path: "/etc/apt/apt.conf", Optional: true}, {Path: "/etc/apt/apt.conf.d", Directory: true, Optional: true}, {Path: "/etc/apt/sources.list", Optional: true}, {Path: "/etc/apt/sources.list.d", Directory: true, Optional: true}, {Path: "/etc/apt/preferences", Optional: true}, {Path: "/etc/apt/preferences.d", Directory: true, Optional: true}, {Path: "/etc/apt/trusted.gpg", Optional: true}, {Path: "/etc/apt/trusted.gpg.d", Directory: true, Optional: true}, {Path: "/etc/apt/keyrings", Directory: true, Optional: true}}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			path := "../../configs/etc/lite-nas/backup.d/" + testCase.name + ".conf"
			spec, err := LoadSpec(path, testCase.name)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(spec.Selections, testCase.selections) {
				t.Fatalf("selections = %#v, want %#v", spec.Selections, testCase.selections)
			}
		})
	}
}

// TestPackagedManagerSpecsSelectConfiguration checks the management service recipes.
// Requirements: backup-restore/FR-002.
func TestPackagedManagerSpecsSelectConfiguration(t *testing.T) {
	cases := []struct {
		name string
		want []Selection
	}{
		{name: "docker-manager", want: []Selection{
			{Path: "/etc/lite-nas/docker-manager.conf", Optional: true},
			{Path: "/etc/lite-nas/docker-manager.env", Optional: true},
			{Path: "/etc/lite-nas/certificates/transport/root-ca.crt", Optional: true},
			{Path: "/etc/lite-nas/certificates/transport/lite-nas-docker-manager", Directory: true, Optional: true},
		}},
		{name: "zfs-manager", want: []Selection{
			{Path: "/etc/lite-nas/zfs-manager.conf"},
			{Path: "/etc/lite-nas/certificates/transport/root-ca.crt"},
			{Path: "/etc/lite-nas/certificates/transport/lite-nas-zfs-manager", Directory: true},
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			spec, err := LoadSpec("../../configs/etc/lite-nas/backup.d/"+testCase.name+".conf", testCase.name)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(spec.Selections, testCase.want) {
				t.Fatalf("selections = %#v", spec.Selections)
			}
		})
	}
}

// TestPackagedManagerSpecsRestartTheirServices checks restore restart policy.
// Requirements: backup-restore/FR-002.
func TestPackagedManagerSpecsRestartTheirServices(t *testing.T) {
	for _, name := range []string{"docker-manager", "zfs-manager"} {
		t.Run(name, func(t *testing.T) {
			spec, err := LoadSpec("../../configs/etc/lite-nas/backup.d/"+name+".conf", name)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(spec.RestartUnits, []string{"lite-nas-" + name + ".service"}) {
				t.Fatalf("restart units = %#v", spec.RestartUnits)
			}
		})
	}
}

// TestPackagedManagerPolicySpecsSelectUnitsAndProfiles checks host policy coverage.
// Requirements: backup-restore/FR-002.
func TestPackagedManagerPolicySpecsSelectUnitsAndProfiles(t *testing.T) {
	cases := []struct {
		spec      string
		selection Selection
	}{
		{spec: "systemd", selection: Selection{Path: "/etc/systemd/system/lite-nas-zfs-manager.service"}},
		{spec: "systemd", selection: Selection{Path: "/etc/systemd/system/lite-nas-docker-manager.service", Optional: true}},
		{spec: "apparmor", selection: Selection{Path: "/etc/apparmor.d/usr.libexec.lite-nas.zfs-manager-container"}},
		{spec: "apparmor", selection: Selection{Path: "/etc/apparmor.d/usr.libexec.lite-nas.docker-manager-container", Optional: true}},
	}
	for _, testCase := range cases {
		t.Run(testCase.selection.Path, func(t *testing.T) {
			spec, err := LoadSpec("../../configs/etc/lite-nas/backup.d/"+testCase.spec+".conf", testCase.spec)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(spec.Selections, testCase.selection) {
				t.Fatalf("selection missing: %#v", testCase.selection)
			}
		})
	}
}

// Requirements: backup-restore/FR-002.
func TestPackagedGRUBSpecSelectsSourceConfiguration(t *testing.T) {
	path := "../../configs/etc/lite-nas/backup.d/grub.conf"
	spec, err := LoadSpec(path, "grub")
	if err != nil {
		t.Fatal(err)
	}
	want := []Selection{
		{Path: "/etc/default/grub"},
		{Path: "/etc/default/grub.d", Directory: true, Optional: true},
		{Path: "/etc/grub.d", Directory: true},
	}
	if !reflect.DeepEqual(spec.Selections, want) {
		t.Fatalf("GRUB selections = %#v, want %#v", spec.Selections, want)
	}
}

// Requirements: backup-restore/SR-003.
func TestLoadSpecRejectsInvalidOptionalValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.conf")
	content := "[backup]\nplugin=file\n[file.config]\npath=/etc/example.conf\noptional=sometimes\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSpec(path, "example"); err == nil {
		t.Fatal("invalid optional value was accepted")
	}
}

// Requirements: backup-restore/FR-002.
func TestLoadSpecsLoadsOnlyConfigurationFiles(t *testing.T) {
	directory := t.TempDir()
	configuration := filepath.Join(directory, "example.conf")
	content := "[backup]\nplugin=file\n[file.main]\npath=/etc/example.conf\n"
	if err := os.WriteFile(configuration, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "notes.txt"), []byte("ignored"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(directory, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	specs, err := LoadSpecs(directory)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(specs); got != 1 {
		t.Fatalf("loaded spec count = %d, want 1", got)
	}
}

// Requirements: backup-restore/SR-003.
func TestLoadSpecsRejectsInvalidApplicationFilename(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "bad_name.conf"), []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSpecs(directory); err == nil {
		t.Fatal("invalid application filename was accepted")
	}
}

// Requirements: backup-restore/SR-003.
func TestLoadSpecRejectsUnsupportedPlugin(t *testing.T) {
	for _, plugin := range []string{"command", "cloudflared", "tailscale"} {
		t.Run(plugin, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "app.conf")
			content := "[backup]\nplugin=" + plugin + "\n[file.main]\npath=/etc/example.conf\n"
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadSpec(path, "example"); err == nil {
				t.Fatal("unsupported plugin was accepted")
			}
		})
	}
}

// Requirements: backup-restore/SR-003.
func TestLoadSpecRejectsSelectionWithoutAbsolutePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.conf")
	content := "[backup]\nplugin=file\n[file.main]\npath=relative.conf\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSpec(path, "example"); err == nil {
		t.Fatal("relative selection path was accepted")
	}
}

// Requirements: backup-restore/SR-003.
func TestLoadSpecRejectsInvalidSelectionDefinitions(t *testing.T) {
	cases := []struct {
		name, selections string
	}{
		{name: "missing selection", selections: ""},
		{name: "unknown section", selections: "[other]\npath=/etc/example.conf\n"},
		{name: "duplicate path", selections: "[file.one]\npath=/etc/example.conf\n[file.two]\npath=/etc/example.conf\n"},
		{name: "filesystem root", selections: "[file.main]\npath=/\n"},
		{name: "overlapping directory", selections: "[directory.main]\npath=/etc/example.d\n[file.child]\npath=/etc/example.d/child.conf\n"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "app.conf")
			content := "[backup]\nplugin=file\n" + testCase.selections
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadSpec(path, "example"); err == nil {
				t.Fatal("invalid selection definitions were accepted")
			}
		})
	}
}

// Requirements: backup-restore/SR-003.
func TestValidApplicationRejectsOptionShapedName(t *testing.T) {
	if validApplication("--backup") {
		t.Fatal("option-shaped application name was accepted")
	}
}
