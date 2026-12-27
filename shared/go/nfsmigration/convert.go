// Package nfsmigration converts legacy Linux NFS exports into a read-only Ganesha candidate.
package nfsmigration

import (
	"bufio"
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ExportFormat describes whether the source is the active table or an exports file.
type ExportFormat string

const (
	ActiveExports ExportFormat = "active"
	ExportsFile   ExportFormat = "file"
)

// permission is one effective kernel export policy for one client.
type permission struct {
	client, access, squash string
	uid, gid               uint32
	secure, sync           bool
}

// legacyExport is a kernel export with one or more client policies.
type legacyExport struct {
	path   string
	isRoot bool
	rules  []permission
}

var directory = regexp.MustCompile(`^/[A-Za-z0-9._ /-]+$`)

// validDirectory checks the spelling used by the share deployment and Ganesha mount mapping.
func validDirectory(path string) bool {
	return directory.MatchString(path) && filepath.Clean(path) == path && strings.TrimSpace(path) == path
}

// readExports supports either effective exportfs output or literal exports file syntax.
func readExports(input string, format ExportFormat) ([]legacyExport, error) {
	var exports []legacyExport
	indices := map[string]int{}
	var path string
	var continued string
	scanner := bufio.NewScanner(strings.NewReader(input))
	for line := 1; scanner.Scan(); line++ {
		value := scanner.Text()
		if format == ExportsFile {
			value, _, _ = strings.Cut(value, "#")
			value = continued + strings.TrimSpace(value)
			if part, ok := strings.CutSuffix(value, "\\"); ok {
				continued = part + " "
				continue
			}
			continued = ""
		}
		fields := strings.Fields(value)
		if len(fields) == 0 {
			continue
		}
		if strings.HasPrefix(fields[0], "/") {
			path = strings.ReplaceAll(fields[0], `\040`, " ")
			fields = fields[1:]
			if !validDirectory(path) {
				return nil, fmt.Errorf("exports line %d: path %q is unsupported", line, path)
			}
			if len(fields) == 0 && format == ActiveExports {
				continue
			}
		} else if format == ExportsFile {
			return nil, fmt.Errorf("exports line %d: expected an absolute export path", line)
		}
		if path == "" || len(fields) == 0 || (format == ActiveExports && len(fields) != 1) {
			return nil, fmt.Errorf("exports line %d: expected an explicit client and its options", line)
		}
		index, exists := indices[path]
		if !exists {
			index = len(exports)
			indices[path] = index
			exports = append(exports, legacyExport{path: path})
		}
		for _, field := range fields {
			rule, isRoot, err := readRule(field, format)
			if err != nil {
				return nil, fmt.Errorf("exports line %d (%s): %w", line, path, err)
			}
			if len(exports[index].rules) != 0 && exports[index].isRoot != isRoot {
				return nil, fmt.Errorf("%s: fsid=0 must be consistent across clients", path)
			}
			exports[index].isRoot = isRoot
			if err := addRule(&exports[index], rule); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if continued != "" {
		return nil, errors.New("unfinished continuation in the exports file")
	}
	if len(exports) >= 10000 {
		return nil, errors.New("too many exports for the reserved legacy export IDs")
	}
	slices.SortFunc(exports, func(a, b legacyExport) int { return strings.Compare(a.path, b.path) })
	return exports, nil
}

// readRule converts explicitly supported export options and rejects unknown policy.
func readRule(value string, format ExportFormat) (permission, bool, error) {
	if strings.HasPrefix(value, "-") {
		return permission{}, false, errors.New("line-wide export options require the active exportfs -v listing")
	}
	client, options, parens := strings.Cut(value, "(")
	if (parens && !strings.HasSuffix(options, ")")) || (!parens && format == ActiveExports) {
		return permission{}, false, errors.New("expected client(options)")
	}
	client, err := normalizeClient(client)
	if err != nil {
		return permission{}, false, err
	}
	rule := permission{client: client, uid: 65534, gid: 65534}
	if format == ExportsFile {
		rule.access, rule.squash, rule.secure, rule.sync = "RO", "root_squash", true, true
	}
	seen := map[string]bool{}
	isRoot := false
	for option := range strings.SplitSeq(strings.TrimSuffix(options, ")"), ",") {
		if option == "" && (options == "" || options == ")") && format == ExportsFile {
			continue
		}
		key, value, _ := strings.Cut(option, "=")
		if seen[key] {
			return permission{}, false, fmt.Errorf("repeated export option %q", key)
		}
		seen[key] = true
		switch key {
		case "rw", "ro":
			rule.access = strings.ToUpper(key)
		case "secure", "insecure":
			rule.secure = key == "secure"
		case "root_squash", "no_root_squash":
			rule.squash = key
		case "all_squash", "no_all_squash", "wdelay", "no_wdelay", "hide", "no_subtree_check":
			// no_all_squash is the default. VFS exports use Ganesha's own namespace and write scheduling.
		case "sync", "async":
			rule.sync = key == "sync"
		case "sec":
			if value != "sys" {
				return permission{}, false, fmt.Errorf("unsupported security flavor %q", value)
			}
		case "fsid":
			if value != "0" && value != "root" {
				return permission{}, false, fmt.Errorf("file system ID %q requires manual migration", value)
			}
			isRoot = true
		case "anonuid", "anongid":
			id, err := strconv.ParseUint(value, 10, 31)
			if err != nil {
				return permission{}, false, fmt.Errorf("invalid %s %q", key, value)
			}
			if key == "anonuid" {
				rule.uid = uint32(id)
			} else {
				rule.gid = uint32(id)
			}
		default:
			return permission{}, false, fmt.Errorf("unsupported export option %q", option)
		}
		if strings.Contains(option, "=") && key != "sec" && key != "fsid" && key != "anonuid" && key != "anongid" {
			return permission{}, false, fmt.Errorf("unexpected value for %q", key)
		}
	}
	if seen["rw"] && seen["ro"] || seen["secure"] && seen["insecure"] ||
		seen["sync"] && seen["async"] || seen["root_squash"] && seen["no_root_squash"] ||
		seen["all_squash"] && seen["no_all_squash"] {
		return permission{}, false, errors.New("conflicting export options")
	}
	if format == ActiveExports && (rule.access == "" || !seen["sec"] ||
		seen["secure"] == seen["insecure"] || seen["sync"] == seen["async"] ||
		seen["root_squash"] == seen["no_root_squash"]) {
		return permission{}, false, errors.New("missing options in expanded exportfs output")
	}
	if seen["all_squash"] {
		rule.squash = "all_squash"
	}
	return rule, isRoot, nil
}

// normalizeClient accepts the explicit wildcard and numeric IPv4/IPv6 clients.
func normalizeClient(client string) (string, error) {
	if client == "*" || client == "<world>" {
		return "*", nil
	}
	if ip, err := netip.ParseAddr(client); err == nil && ip.Zone() == "" {
		return ip.String(), nil
	}
	if network, err := netip.ParsePrefix(client); err == nil && network == network.Masked() {
		return network.String(), nil
	}
	return "", fmt.Errorf("client %q needs a manual mapping to an IP address or CIDR", client)
}

// addRule preserves distinct client policies and rejects ambiguous overlaps.
func addRule(export *legacyExport, rule permission) error {
	for _, existing := range export.rules {
		if !clientsOverlap(existing.client, rule.client) {
			continue
		}
		compare := existing
		compare.client = rule.client
		if compare != rule {
			return fmt.Errorf("clients %s and %s overlap with different permissions", existing.client, rule.client)
		}
		if existing.client == rule.client {
			return nil
		}
	}
	export.rules = append(export.rules, rule)
	return nil
}

// clientsOverlap checks overlap after client strings have been validated.
func clientsOverlap(a, b string) bool {
	if a == "*" || b == "*" {
		return true
	}
	prefix := func(value string) netip.Prefix {
		if network, err := netip.ParsePrefix(value); err == nil {
			return network
		}
		ip := netip.MustParseAddr(value)
		return netip.PrefixFrom(ip, ip.BitLen())
	}
	return prefix(a).Overlaps(prefix(b))
}

// Convert renders static exports below the ID range used by the LiteNAS manager.
func Convert(root, bind, exportsText, confText string, format ExportFormat) (string, []string, error) {
	if format != ActiveExports && format != ExportsFile {
		return "", nil, errors.New("choose an exports input format")
	}
	exports, err := readExports(exportsText, format)
	if err != nil {
		return "", nil, err
	}
	root, err = validateExportRoot(exports, root)
	if err != nil {
		return "", nil, err
	}
	settings, err := readConfig(confText)
	if err != nil {
		return "", nil, err
	}
	core, v4, gids, notes, err := serverSettings(settings, bind)
	if err != nil {
		return "", nil, err
	}

	var out strings.Builder
	out.WriteString("# Candidate generated from legacy NFS exports and settings. Review before cutover.\n")
	fmt.Fprintf(&out, "# LiteNAS NFS host root: %s\n", root)
	notes = append([]string{fmt.Sprintf("Set the LiteNAS NFS host root to %s for these exports.", root)}, notes...)
	fmt.Fprintf(&out, "NFS_CORE_PARAM {\n%s    Protocols = 4;\n    Enable_UDP = false;\n    Enable_NLM = false;\n    Enable_RQUOTA = false;\n    Allow_Set_IO_Flusher_Fail = true;\n}\n\n", core)
	fmt.Fprintf(&out, "NFSv4 {\n%s}\n\n", v4)
	fmt.Fprintf(&out, "EXPORT_DEFAULTS {\n    Access_Type = None;\n    Manage_Gids = %t;\n}\n", gids)
	for index, export := range exports {
		suffix := strings.TrimPrefix(export.path, root)
		pseudo := suffix
		if export.isRoot {
			pseudo = "/"
		}
		fmt.Fprintf(&out, "\nEXPORT {\n    Export_Id = %d;\n    Path = %q;\n    Pseudo = %q;\n", index+1, "/shares"+suffix, pseudo)
		out.WriteString("    Protocols = 4;\n    Transports = TCP;\n    SecType = sys;\n    Access_Type = None;\n")
		for _, rule := range export.rules {
			fmt.Fprintf(&out, "    CLIENT {\n        Clients = %s;\n        Protocols = 4;\n        Transports = TCP;\n        Access_Type = %s;\n", rule.client, rule.access)
			fmt.Fprintf(&out, "        Squash = %s;\n        PrivilegedPort = %t;\n        NFS_Commit = %t;\n", rule.squash, rule.secure, rule.sync)
			fmt.Fprintf(&out, "        Anonymous_uid = %d;\n        Anonymous_gid = %d;\n    }\n", rule.uid, rule.gid)
		}
		out.WriteString("    FSAL { Name = VFS; }\n}\n")
	}
	out.WriteString("\n%include \"/var/lib/lite-nas/nfs/exports.conf\"\n")
	return out.String(), notes, nil
}

// validateExportRoot identifies the single NFSv4 root and checks containment.
func validateExportRoot(exports []legacyExport, requested string) (string, error) {
	var root string
	for _, export := range exports {
		if !export.isRoot {
			continue
		}
		if root != "" {
			return "", errors.New("the export table contains multiple fsid=0 roots")
		}
		root = export.path
	}
	if root == "" {
		return "", errors.New("the export table does not contain an fsid=0 root")
	}
	if requested != "" && requested != root {
		return "", fmt.Errorf("requested NFS root %q does not match the legacy fsid=0 export %q", requested, root)
	}
	for _, export := range exports {
		if export.path != root && !strings.HasPrefix(export.path, root+"/") {
			return "", fmt.Errorf("export %q is outside the legacy NFS root %q", export.path, root)
		}
	}
	return root, nil
}

// readConfig reads effective INI settings returned by nfsconf --dump.
func readConfig(input string) (map[string]map[string]string, error) {
	settings := map[string]map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(input))
	var section string
	for line := 1; scanner.Scan(); line++ {
		value := strings.TrimSpace(scanner.Text())
		if value == "" || strings.HasPrefix(value, "#") || strings.HasPrefix(value, ";") {
			continue
		}
		if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
			section = strings.ToLower(strings.TrimSpace(value[1 : len(value)-1]))
			if settings[section] == nil {
				settings[section] = map[string]string{}
			}
			continue
		}
		key, content, ok := strings.Cut(value, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		if !ok || key == "" || section == "" {
			return nil, fmt.Errorf("nfsconf line %d: expected a section or setting", line)
		}
		content = strings.Trim(strings.TrimSpace(content), "\"'")
		if content == "" {
			continue
		}
		if key == "include" || strings.HasPrefix(content, "$") {
			return nil, fmt.Errorf("nfsconf line %d uses includes or variables; upload the effective nfsconf --dump output", line)
		}
		if _, exists := settings[section][key]; exists {
			return nil, fmt.Errorf("nfsconf line %d: duplicate [%s] %s", line, section, key)
		}
		settings[section][key] = content
	}
	return settings, scanner.Err()
}

// configBool recognizes nfs.conf boolean spellings and validates explicitly specified values.
func configBool(settings map[string]string, key string, fallback bool) (bool, error) {
	value, specified := settings[key]
	if !specified {
		return fallback, nil
	}
	switch strings.ToLower(value) {
	case "1", "on", "yes", "true", "t", "y":
		return true, nil
	case "0", "off", "no", "false", "f", "n":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean for %s: %q", key, value)
	}
}

// serverSettings translates the supported server settings and reports kernel-specific options.
func serverSettings(settings map[string]map[string]string, bind string) (string, string, bool, []string, error) {
	var notes []string
	fail := func(err error) (string, string, bool, []string, error) {
		return "", "", false, nil, err
	}
	nfsd := settings["nfsd"]
	for _, key := range []string{"tcp", "vers4"} {
		enabled, err := configBool(nfsd, key, true)
		if err != nil {
			return fail(err)
		}
		if !enabled {
			return fail(fmt.Errorf("[nfsd] %s is disabled, but LiteNAS requires NFSv4 over TCP", key))
		}
	}
	if rootdir := settings["exports"]["rootdir"]; rootdir != "" && rootdir != "/" {
		return fail(errors.New("[exports] rootdir changes the legacy path mapping and requires manual migration"))
	}
	if bind == "" {
		bind = nfsd["host"]
	}
	addr, err := netip.ParseAddr(bind)
	if err != nil || addr.Zone() != "" || addr.IsMulticast() {
		return fail(errors.New("supply --bind-address with one production listener IP when [nfsd] host is empty or not a single IP"))
	}
	port := 2049
	if value := nfsd["port"]; value != "" && value != "nfs" {
		port, err = strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return fail(fmt.Errorf("unsupported [nfsd] port %q", value))
		}
	}
	core := fmt.Sprintf("    Bind_addr = %s;\n    NFS_Port = %d;\n", addr, port)

	var minor []string
	for _, version := range []string{"0", "1", "2"} {
		enabled, err := configBool(nfsd, "vers4."+version, true)
		if err != nil {
			return fail(err)
		}
		if enabled {
			minor = append(minor, version)
		}
	}
	if len(minor) == 0 {
		return fail(errors.New("all NFSv4 minor versions are disabled"))
	}
	v4 := fmt.Sprintf("    Minor_Versions = %s;\n", strings.Join(minor, ", "))
	for _, option := range []struct {
		legacy, ganesha  string
		minimum, maximum int
	}{
		{"lease-time", "Lease_Lifetime", 1, 120},
		{"grace-time", "Grace_Period", 0, 180},
	} {
		value := nfsd[option.legacy]
		if value == "" {
			continue
		}
		number, err := strconv.Atoi(value)
		if err != nil || number < option.minimum || number > option.maximum {
			return fail(fmt.Errorf("[nfsd] %s %q is outside the Ganesha range", option.legacy, value))
		}
		v4 += fmt.Sprintf("    %s = %d;\n", option.ganesha, number)
	}
	if scope := nfsd["scope"]; scope != "" {
		if !regexp.MustCompile(`^[A-Za-z0-9._:-]+$`).MatchString(scope) {
			return fail(fmt.Errorf("unsupported [nfsd] scope %q", scope))
		}
		v4 += fmt.Sprintf("    Server_Scope = %q;\n", scope)
	}

	gids, err := configBool(settings["mountd"], "manage-gids", false)
	if err != nil {
		return fail(err)
	}
	if _, found := settings["exportd"]["manage-gids"]; found {
		exportd, err := configBool(settings["exportd"], "manage-gids", false)
		if err != nil {
			return fail(err)
		}
		if _, found := settings["mountd"]["manage-gids"]; found && gids != exportd {
			return fail(errors.New("[mountd] and [exportd] disagree on manage-gids"))
		}
		gids = exportd
	}
	for section, group := range settings {
		for key := range group {
			switch {
			case section == "nfsd" && slices.Contains([]string{
				"host", "port", "tcp", "vers4", "vers4.0", "vers4.1", "vers4.2", "lease-time", "grace-time", "scope",
			}, key):
			case section == "exports" && key == "rootdir":
			case (section == "mountd" || section == "exportd") && key == "manage-gids":
			default:
				notes = append(notes, fmt.Sprintf("Review legacy [%s] %s. This setting was not translated.", section, key))
			}
		}
	}
	slices.Sort(notes)
	notes = append(notes, "The candidate serves NFSv4 over TCP. Existing client mounts should be remounted during cutover.")
	return core, v4, gids, notes, nil
}
