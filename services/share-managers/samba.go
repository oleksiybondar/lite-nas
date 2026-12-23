package sharemanagers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/ini.v1"

	"lite-nas/shared/authtoken"
	samba "lite-nas/shared/contracts/sambamanager"
)

const sambaConfig = "/etc/samba/smb.conf"

var (
	sambaName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_. -]{0,79}$`)
	unixName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,31}$`)
)

// RunSamba serves registry shares and enrolls existing Unix identities in Samba.
func RunSamba() {
	managerMain("samba-manager", registerSamba)
}

// registerSamba binds only the operations owned by Samba Manager.
func registerSamba(p *pipeline, roots []string) error {
	hostRoot := os.Getenv("SHARE_ROOT")
	if err := registerScopedRPC(p, samba.ListSubject, func(r samba.ListRequest) string { return r.AccessToken },
		func(claims authtoken.AccessClaims, _ samba.ListRequest) bool { return claims.Login != "" },
		func(ctx context.Context, _ samba.ListRequest, claims authtoken.AccessClaims) (any, error) {
			response, err := sambaInventory(ctx, roots, sharingAdministrator(claims))
			response.HostRoot = hostRoot
			response.SourceBrowser = sourceBrokerAvailable()
			for index := range response.Shares {
				response.Shares[index].Path = displayShareSource(response.Shares[index].Path)
			}
			return visibleSambaInventory(response, claims), err
		}); err != nil {
		return err
	}
	if err := registerRPC(p, samba.CreateShareSubject, func(r samba.CreateShareRequest) string { return r.AccessToken }, func(ctx context.Context, r samba.CreateShareRequest) (any, error) {
		source, err := prepareShareSource(ctx, r.Share.Path, hostRoot, p.protectedPaths)
		if errors.Is(err, errProtectedShareDirectory) {
			p.log.Warn("security_audit event=protected_share_directory", "subject", samba.CreateShareSubject)
			return samba.ActionResponse{ProtectedDirectory: true}, nil
		}
		if err == nil {
			r.Share.Path = source.path
			err = createSambaShare(ctx, source.roots(roots), r.Share)
			if err != nil {
				if rollbackErr := source.rollback(ctx); rollbackErr != nil {
					p.log.Error("could not roll back share source attachment", "error", rollbackErr)
				}
			}
		}
		if errors.Is(err, errShareDirectory) {
			p.log.Error("sharing operation failed", "subject", samba.CreateShareSubject, "error", err)
			return samba.ActionResponse{InvalidDirectory: true}, nil
		}
		return samba.ActionResponse{Completed: err == nil}, err
	}); err != nil {
		return err
	}
	if err := registerRPC(p, samba.EnrollUserSubject, func(r samba.EnrollUserRequest) string { return r.AccessToken }, func(ctx context.Context, r samba.EnrollUserRequest) (any, error) {
		err := enrollSambaUser(ctx, r.Name, r.Password)
		return samba.ActionResponse{Completed: err == nil}, err
	}); err != nil {
		return err
	}
	return registerScopedRPC(p, samba.ChangePasswordSubject, func(r samba.ChangePasswordRequest) string { return r.AccessToken },
		func(claims authtoken.AccessClaims, r samba.ChangePasswordRequest) bool {
			return claims.Login == r.Name || sharingAdministrator(claims)
		},
		func(ctx context.Context, r samba.ChangePasswordRequest, _ authtoken.AccessClaims) (any, error) {
			err := changeSambaPassword(ctx, r.Name, r.Password)
			return samba.ActionResponse{Completed: err == nil}, err
		})
}

// visibleSambaInventory returns only public and personally assigned managed shares for a user.
func visibleSambaInventory(inventory samba.ListResponse, claims authtoken.AccessClaims) samba.ListResponse {
	if sharingAdministrator(claims) {
		return inventory
	}
	current := samba.ListResponse{Shares: []samba.Share{}, Roots: []string{}, Users: []string{}}
	enrolled := containsUser(inventory.Users, claims.Login)
	if enrolled {
		current.Users = append(current.Users, claims.Login)
	}
	for _, share := range inventory.Shares {
		member := enrolled && containsUser(share.Users, claims.Login)
		if !member && !(share.Guest && len(share.Users) == 0) {
			continue
		}
		share.Path = ""
		share.Users = []string{}
		if member {
			share.Users = append(share.Users, claims.Login)
		}
		current.Shares = append(current.Shares, share)
	}
	return current
}

// sambaInventory reads the registry and passdb and optionally lists the file-based shares for administrators.
func sambaInventory(ctx context.Context, roots []string, includeConfigured bool) (samba.ListResponse, error) {
	response := samba.ListResponse{Shares: []samba.Share{}, Roots: roots}
	var err error
	response.Users, err = sambaUsers(ctx)
	if err != nil {
		return response, err
	}
	data, err := sambaTool(ctx, "/usr/bin/net", nil, "conf", "list")
	if err != nil {
		return response, errors.New("Samba share registry cannot be read")
	}
	response.Shares, err = parseSambaShares(data)
	if err != nil {
		return response, errors.New("Samba share registry cannot be parsed")
	}
	if !includeConfigured {
		return response, nil
	}

	data, err = exec.CommandContext(ctx, "/usr/bin/testparm", "--suppress-prompt", "--option=registry shares=no", sambaConfig).Output()
	if err != nil {
		return response, errors.New("Samba share configuration cannot be read")
	}
	configured, err := parseSambaShares(data)
	if err != nil {
		return response, errors.New("Samba share configuration cannot be parsed")
	}
	response.Shares = mergeSambaShares(response.Shares, configured)
	return response, nil
}

// parseSambaShares reads share paths and access settings from registry or testparm output.
func parseSambaShares(data []byte) ([]samba.Share, error) {
	config, err := ini.Load(data)
	if err != nil {
		return nil, err
	}
	shares := []samba.Share{}
	for _, section := range config.Sections() {
		if section.Name() == ini.DefaultSection || strings.EqualFold(section.Name(), "global") || !section.HasKey("path") {
			continue
		}
		shares = append(shares, samba.Share{
			Name: section.Name(), Path: section.Key("path").String(),
			ReadOnly: section.Key("read only").MustBool(true),
			Guest:    section.Key("guest ok").MustBool(false),
			Users:    strings.Fields(section.Key("valid users").String()),
		})
	}
	return shares, nil
}

// mergeSambaShares keeps one share per name and gives file definitions Samba's precedence.
func mergeSambaShares(registry, configured []samba.Share) []samba.Share {
	positions := make(map[string]int, len(registry)+len(configured))
	shares := make([]samba.Share, 0, len(registry)+len(configured))
	for _, source := range [][]samba.Share{registry, configured} {
		for _, share := range source {
			name := strings.ToLower(share.Name)
			if index, exists := positions[name]; exists {
				shares[index] = share
				continue
			}
			positions[name] = len(shares)
			shares = append(shares, share)
		}
	}
	return shares
}

// sambaUsers extracts only Unix names from the local Samba account inventory.
func sambaUsers(ctx context.Context) ([]string, error) {
	data, err := sambaTool(ctx, "/usr/bin/pdbedit", nil, "--list")
	if err != nil {
		return nil, errors.New("Samba account inventory cannot be read")
	}
	users := []string{}
	for line := range strings.SplitSeq(string(data), "\n") {
		name, _, ok := strings.Cut(line, ":")
		if ok && unixName.MatchString(name) {
			users = append(users, name)
		}
	}
	return users, nil
}

// enrollSambaUser adds one regular Unix account using a separate SMB password on stdin.
func enrollSambaUser(ctx context.Context, name, password string) error {
	if !unixName.MatchString(name) || name == "root" || strings.ContainsAny(password, "\r\n\x00") {
		return errors.New("invalid SMB enrollment input")
	}
	account, err := user.Lookup(name)
	if err != nil {
		return errors.New("Unix account does not exist")
	}
	uid, err := strconv.ParseUint(account.Uid, 10, 32)
	if err != nil || uid < 1000 || uid >= 60000 {
		return errors.New("a regular Unix account is required")
	}
	users, err := sambaUsers(ctx)
	if err != nil {
		return err
	}
	for _, enrolled := range users {
		if enrolled == name {
			return errors.New("Unix account is already enrolled in Samba")
		}
	}
	if err := setSambaPassword(ctx, name, password); err != nil {
		return errors.New("Samba account enrollment failed")
	}
	return nil
}

// changeSambaPassword updates an enrolled, active SMB account without changing Unix credentials.
func changeSambaPassword(ctx context.Context, name, password string) error {
	if !unixName.MatchString(name) || name == "root" || password == "" || strings.ContainsAny(password, "\r\n\x00") {
		return errors.New("invalid SMB password change input")
	}
	account, err := sambaTool(ctx, "/usr/bin/pdbedit", nil, "--list", "--verbose", "--user="+name)
	if err != nil {
		return errors.New("SMB account is not enrolled")
	}
	for line := range strings.SplitSeq(string(account), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || key != "Account Flags" {
			continue
		}
		flags := strings.TrimSpace(value)
		if strings.Contains(flags, "U") && !strings.Contains(flags, "D") {
			return setSambaPassword(ctx, name, password)
		}
	}
	return errors.New("an active SMB user account is required")
}

// setSambaPassword passes the secret on stdin. The standalone passdb updates an
// existing account when pdbedit uses its create operation for a known username.
func setSambaPassword(ctx context.Context, name, password string) error {
	input := strings.NewReader(password + "\n" + password + "\n")
	if _, err := sambaTool(ctx, "/usr/bin/pdbedit", input, "--create", "--user="+name, "--password-from-stdin"); err != nil {
		return errors.New("Samba could not set the account password")
	}
	return nil
}

// createSambaShare imports one registry section as a complete policy.
func createSambaShare(ctx context.Context, roots []string, share samba.Share) error {
	if !sambaName.MatchString(share.Name) || strings.TrimSpace(share.Name) != share.Name {
		return errors.New("invalid SMB share name")
	}
	switch strings.ToLower(share.Name) {
	case "global", "homes", "printers", "default":
		return errors.New("reserved SMB share name")
	}
	if share.Guest == (len(share.Users) > 0) {
		return errors.New("choose either public guest access or enrolled users")
	}
	if share.Guest {
		output, err := exec.CommandContext(ctx, "/usr/bin/testparm", "--suppress-prompt", "--parameter-name=map to guest", sambaConfig).Output()
		if err != nil || !strings.EqualFold(strings.TrimSpace(string(output)), "Bad User") {
			return errors.New("public guest shares require map to guest = Bad User in the Samba configuration")
		}
	}
	if err := allowedPath(share.Path, roots); err != nil {
		return err
	}
	registryShares, err := exec.CommandContext(ctx, "/usr/bin/testparm", "--suppress-prompt", "--parameter-name=registry shares", sambaConfig).Output()
	if err != nil || !strings.EqualFold(strings.TrimSpace(string(registryShares)), "yes") {
		return errors.New("Samba registry shares must be enabled in the host configuration")
	}
	inventory, err := sambaInventory(ctx, roots, false)
	if err != nil {
		return err
	}
	for _, existing := range inventory.Shares {
		if strings.EqualFold(share.Name, existing.Name) {
			return errors.New("SMB share already exists")
		}
	}
	for _, name := range share.Users {
		if !unixName.MatchString(name) || !containsUser(inventory.Users, name) {
			return errors.New("share users must be enrolled Samba accounts")
		}
	}
	existing := exec.CommandContext(ctx, "/usr/bin/testparm", "--suppress-prompt", "--section-name="+share.Name, sambaConfig)
	if existing.Run() == nil {
		return errors.New("SMB share name already exists in the host configuration")
	}
	file, err := os.CreateTemp("", "samba-share-*.conf")
	if err != nil {
		return errors.New("cannot stage Samba share")
	}
	defer os.Remove(file.Name())
	_, writeErr := io.WriteString(file, sambaShareConfig(share))
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return errors.New("cannot stage Samba share")
	}
	if _, err := sambaTool(ctx, "/usr/bin/net", nil, "conf", "import", file.Name(), share.Name); err != nil {
		return errors.New("Samba share import failed")
	}
	return nil
}

// sambaShareConfig renders one validated share with an explicit access policy.
func sambaShareConfig(share samba.Share) string {
	config := fmt.Sprintf("[%s]\npath = %s\nread only = %t\nwide links = no\n", share.Name, share.Path, share.ReadOnly)
	if share.Guest {
		return config + "guest ok = yes\nguest only = yes\n"
	}
	return config + "guest ok = no\nvalid users = " + strings.Join(share.Users, " ") + "\n"
}

// containsUser reports membership in the Samba passdb inventory.
func containsUser(users []string, name string) bool {
	for _, enrolled := range users {
		if name == enrolled {
			return true
		}
	}
	return false
}

// PrepareSamba opens the shared databases as the manager before smbd starts.
func PrepareSamba(ctx context.Context) error {
	if os.Geteuid() == 0 {
		return errors.New("Samba database preparation requires the manager identity")
	}
	for _, command := range []struct {
		executable string
		args       []string
		message    string
	}{
		{"/usr/bin/net", []string{"getlocalsid"}, "Samba manager cannot initialize its server SID database"},
		{"/usr/bin/pdbedit", []string{"--account-policy=min password length"}, "Samba manager cannot initialize its account policy database"},
		{"/usr/bin/net", []string{"groupmap", "list"}, "Samba manager cannot initialize its group mapping database"},
	} {
		if _, err := sambaTool(ctx, command.executable, nil, command.args...); err != nil {
			return errors.New(command.message)
		}
	}
	if _, err := sambaUsers(ctx); err != nil {
		return err
	}
	if _, err := sambaTool(ctx, "/usr/bin/net", nil, "conf", "list"); err != nil {
		return errors.New("Samba manager cannot initialize its share registry")
	}
	return nil
}

// sambaTool shares persistent databases with smbd while keeping CLI messaging
// sockets and caches in a private runtime directory owned by the manager.
func sambaTool(ctx context.Context, executable string, input io.Reader, args ...string) ([]byte, error) {
	runtimeDirectory, err := os.MkdirTemp("", "lite-nas-samba-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(runtimeDirectory)
	options := []string{
		"--configfile=" + sambaConfig,
		"--option=lock directory=" + runtimeDirectory,
		"--option=cache directory=" + runtimeDirectory,
	}
	command := exec.CommandContext(ctx, executable, append(options, args...)...)
	command.Stdin = input
	return command.Output()
}
