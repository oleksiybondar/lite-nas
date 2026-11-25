package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	contract "lite-nas/shared/contracts/usersmanager"
	"lite-nas/shared/pamauth"
	"lite-nas/shared/parsers/accounts"
)

const pamService = "litenas-auth"

var accountName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,31}$`)

// accountFiles is the container's view of host /etc after the dedicated bind mount.
type accountFiles struct {
	passwd   string
	group    string
	loginDef string
}

// accountManager owns local account mutations. The surrounding worker serializes
// calls; PAM and shadow tools use the host's standard lock files across processes.
type accountManager struct {
	files accountFiles
	run   func(context.Context, string, ...string) error
	set   func(string, string, string) error
}

// newAccountManager binds the real host account files and fixed image commands.
func newAccountManager() accountManager {
	return accountManager{
		files: accountFiles{passwd: "/etc/passwd", group: "/etc/group", loginDef: "/etc/login.defs"},
		run:   runAccountCommand,
		set:   pamauth.SetPassword,
	}
}

// runAccountCommand preserves safe command diagnostics when a host account tool fails.
func runAccountCommand(ctx context.Context, name string, arguments ...string) error {
	command := exec.CommandContext(ctx, name, arguments...)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return fmt.Errorf("account operation %s failed: %w: %s", name, err, detail)
		}
		return fmt.Errorf("account operation %s failed: %w", name, err)
	}
	return nil
}

// inventory reads host-local passwd and group data without exposing shadow.
func (m accountManager) inventory() (contract.ListResponse, error) {
	passwdData, err := os.ReadFile(m.files.passwd)
	if err != nil {
		return contract.ListResponse{}, err
	}
	groupData, err := os.ReadFile(m.files.group)
	if err != nil {
		return contract.ListResponse{}, err
	}
	loginData, err := os.ReadFile(m.files.loginDef)
	if err != nil {
		return contract.ListResponse{}, err
	}
	users, err := accounts.ParsePasswd(string(passwdData))
	if err != nil {
		return contract.ListResponse{}, err
	}
	groups, err := accounts.ParseGroup(string(groupData))
	if err != nil {
		return contract.ListResponse{}, err
	}
	rootUser, rootGroup := false, false
	for _, user := range users {
		if user.Name == "root" && user.UID == 0 {
			rootUser = true
		}
	}
	for _, group := range groups {
		if group.Name == "root" && group.GID == 0 {
			rootGroup = true
		}
	}
	if !rootUser || !rootGroup {
		return contract.ListResponse{}, fmt.Errorf("host account database is missing root identity")
	}
	uidMin, uidMax, err := parseUIDRange(string(loginData))
	if err != nil {
		return contract.ListResponse{}, err
	}
	response := contract.ListResponse{Users: make([]contract.User, 0, len(users)), Groups: make([]contract.Group, 0, len(groups))}
	for _, group := range groups {
		members := slices.Clone(group.Members)
		for _, user := range users {
			if user.GID == group.GID && !slices.Contains(members, user.Name) {
				members = append(members, user.Name)
			}
		}
		response.Groups = append(response.Groups, contract.Group{Name: group.Name, GID: group.GID, Members: members})
	}
	for _, user := range users {
		view := contract.User{Name: user.Name, UID: user.UID, GID: user.GID, FullName: user.Gecos, Home: user.Home, Shell: user.Shell, Groups: []string{}, System: user.UID < uidMin || user.UID > uidMax || !accountName.MatchString(user.Name)}
		for _, group := range groups {
			if group.GID == user.GID {
				view.PrimaryGroup = group.Name
				view.Groups = append(view.Groups, group.Name)
			} else if slices.Contains(group.Members, user.Name) {
				view.Groups = append(view.Groups, group.Name)
			}
		}
		response.Users = append(response.Users, view)
	}
	return response, nil
}

// parseUIDRange reads the host's configured regular-user ID range.
func parseUIDRange(data string) (uint32, uint32, error) {
	var minimum, maximum uint32
	var foundMinimum, foundMaximum bool
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(strings.SplitN(line, "#", 2)[0])
		if len(fields) != 2 || (fields[0] != "UID_MIN" && fields[0] != "UID_MAX") {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 32)
		if err != nil {
			return 0, 0, fmt.Errorf("invalid host %s", fields[0])
		}
		if fields[0] == "UID_MIN" {
			minimum, foundMinimum = uint32(value), true
		} else {
			maximum, foundMaximum = uint32(value), true
		}
	}
	if !foundMinimum || !foundMaximum || minimum > maximum {
		return 0, 0, fmt.Errorf("host regular UID range is missing or invalid")
	}
	return minimum, maximum, nil
}

// regularTarget rejects root, system accounts, and malformed operands before mutation.
func (m accountManager) regularTarget(name string) (contract.User, error) {
	if !accountName.MatchString(name) || name == "root" {
		return contract.User{}, fmt.Errorf("invalid regular account name")
	}
	accounts, err := m.inventory()
	if err != nil {
		return contract.User{}, err
	}
	for _, user := range accounts.Users {
		if user.Name == name && !user.System {
			return user, nil
		}
	}
	return contract.User{}, fmt.Errorf("regular account not found")
}

// create adds one locked local user, then uses host PAM to install its password.
func (m accountManager) create(ctx context.Context, request contract.CreateRequest) error {
	if !accountName.MatchString(request.Name) || request.Name == "root" || strings.ContainsAny(request.FullName, ":\r\n\x00") || request.Password == "" || strings.ContainsAny(request.Password, "\r\n\x00") {
		return fmt.Errorf("invalid account input")
	}
	groups := []string{"lite-nas-operator"}
	switch request.Preset {
	case "admin":
		groups = append(groups, "admin", "sudo")
	case "security":
		groups = append(groups, "lite-nas-security")
	case "user":
	default:
		return fmt.Errorf("invalid account preset")
	}
	inventory, err := m.inventory()
	if err != nil {
		return err
	}
	for _, user := range inventory.Users {
		if user.Name == request.Name {
			return fmt.Errorf("account already exists")
		}
	}
	for _, name := range groups {
		if !hasGroup(inventory.Groups, name) {
			return fmt.Errorf("required host group %s is missing", name)
		}
	}
	if err := m.run(ctx, "/usr/sbin/useradd", "--no-log-init", "--create-home", "--user-group", "--shell=/bin/bash", "--comment="+request.FullName, "--groups="+strings.Join(groups, ","), "--", request.Name); err != nil {
		return err
	}
	if err := m.set(pamService, request.Name, request.Password); err != nil {
		return fmt.Errorf("account was created locked but PAM rejected its password: %w", err)
	}
	return nil
}

// remove removes a regular local account and root-protects its retained home.
func (m accountManager) remove(ctx context.Context, name string) error {
	target, err := m.regularTarget(name)
	if err != nil {
		return err
	}
	if target.Home != "/home/"+name {
		return fmt.Errorf("account home is outside its managed path")
	}
	info, err := os.Lstat(target.Home)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("account home is missing or unsafe")
	}
	if err := m.run(ctx, "/usr/sbin/userdel", "--", name); err != nil {
		return err
	}
	fd, err := unix.Open(target.Home, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("account removed but retained home could not be secured: %w", err)
	}
	defer unix.Close(fd)
	if err := unix.Fchown(fd, 0, 0); err != nil {
		return fmt.Errorf("account removed but retained home ownership could not be secured: %w", err)
	}
	if err := unix.Fchmod(fd, 0o700); err != nil {
		return fmt.Errorf("account removed but retained home permissions could not be secured: %w", err)
	}
	return nil
}

// setPassword changes a regular local account's password through the host PAM stack.
func (m accountManager) setPassword(name, password string) error {
	if _, err := m.regularTarget(name); err != nil {
		return err
	}
	return m.set(pamService, name, password)
}

// replaceGroups sets exactly the requested supplementary groups for one regular account.
func (m accountManager) replaceGroups(ctx context.Context, name string, groups []string) error {
	if _, err := m.regularTarget(name); err != nil {
		return err
	}
	inventory, err := m.inventory()
	if err != nil {
		return err
	}
	for _, group := range groups {
		if !accountName.MatchString(group) || !hasGroup(inventory.Groups, group) {
			return fmt.Errorf("invalid host group")
		}
	}
	return m.run(ctx, "/usr/sbin/usermod", "--groups="+strings.Join(groups, ","), "--", name)
}

// hasGroup checks that a requested supplementary group already exists locally.
func hasGroup(groups []contract.Group, name string) bool {
	for _, group := range groups {
		if group.Name == name {
			return true
		}
	}
	return false
}
