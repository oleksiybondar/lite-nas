// Package accounts parses line-oriented local passwd and group records.
package accounts

import (
	"fmt"
	"strconv"
	"strings"
)

// User is one NSS passwd record. Password hashes are never part of this record.
type User struct {
	Name  string
	UID   uint32
	GID   uint32
	Gecos string
	Home  string
	Shell string
}

// Group is one NSS group record with its explicit supplementary members.
type Group struct {
	Name    string
	GID     uint32
	Members []string
}

// ParsePasswd parses a complete getent passwd response, rejecting malformed records.
func ParsePasswd(output string) ([]User, error) {
	users := []User{}
	for lineNumber, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
		if line == "" {
			if output == "" {
				return users, nil
			}
			return nil, fmt.Errorf("empty passwd record on line %d", lineNumber+1)
		}
		fields := strings.Split(line, ":")
		if len(fields) != 7 || !validField(fields[0]) || !validField(fields[5]) || !validField(fields[6]) {
			return nil, fmt.Errorf("invalid passwd record on line %d", lineNumber+1)
		}
		uid, uidErr := parseID(fields[2])
		gid, gidErr := parseID(fields[3])
		if uidErr != nil || gidErr != nil {
			return nil, fmt.Errorf("invalid passwd ID on line %d", lineNumber+1)
		}
		users = append(users, User{Name: fields[0], UID: uid, GID: gid, Gecos: fields[4], Home: fields[5], Shell: fields[6]})
	}
	return users, nil
}

// ParseGroup parses a complete getent group response, rejecting malformed records.
func ParseGroup(output string) ([]Group, error) {
	groups := []Group{}
	for lineNumber, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
		if line == "" {
			if output == "" {
				return groups, nil
			}
			return nil, fmt.Errorf("empty group record on line %d", lineNumber+1)
		}
		fields := strings.Split(line, ":")
		if len(fields) != 4 || !validField(fields[0]) {
			return nil, fmt.Errorf("invalid group record on line %d", lineNumber+1)
		}
		gid, err := parseID(fields[2])
		if err != nil {
			return nil, fmt.Errorf("invalid group ID on line %d", lineNumber+1)
		}
		members := []string{}
		if fields[3] != "" {
			members = strings.Split(fields[3], ",")
			for _, member := range members {
				if !validField(member) || strings.Contains(member, ",") {
					return nil, fmt.Errorf("invalid group member on line %d", lineNumber+1)
				}
			}
		}
		groups = append(groups, Group{Name: fields[0], GID: gid, Members: members})
	}
	return groups, nil
}

// validField rejects empty and control-bearing fields in local account records.
func validField(field string) bool {
	return field != "" && !strings.ContainsAny(field, "\r\n\x00")
}

// parseID accepts only unsigned decimal IDs that fit the host account format.
func parseID(raw string) (uint32, error) {
	if raw == "" || strings.Trim(raw, "0123456789") != "" {
		return 0, fmt.Errorf("ID is not decimal")
	}
	value, err := strconv.ParseUint(raw, 10, 32)
	return uint32(value), err
}
