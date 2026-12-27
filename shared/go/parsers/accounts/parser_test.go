package accounts

import "testing"

func TestParsePasswdReadsNSSRecord(t *testing.T) {
	users, err := ParsePasswd("alice:x:1001:1001:Alice:/home/alice:/bin/bash\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].Name != "alice" || users[0].UID != 1001 || users[0].GID != 1001 || users[0].Home != "/home/alice" {
		t.Fatalf("parsed users = %#v", users)
	}
}

func TestParseGroupReadsSupplementaryMembers(t *testing.T) {
	groups, err := ParseGroup("sudo:x:27:alice,bob\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || len(groups[0].Members) != 2 || groups[0].Members[1] != "bob" {
		t.Fatalf("parsed groups = %#v", groups)
	}
}

func TestParsePasswdRejectsMalformedRecords(t *testing.T) {
	for _, input := range []string{"alice:x:abc:1001::/home/alice:/bin/bash", "alice:x:1001:1001", "alice:x:1001:1001::/home/alice:/bin/bash\n\n"} {
		if _, err := ParsePasswd(input); err == nil {
			t.Fatalf("ParsePasswd(%q) accepted malformed record", input)
		}
	}
}

func TestParseGroupRejectsMalformedRecords(t *testing.T) {
	for _, input := range []string{"sudo:x:-1:alice", "sudo:x:27:alice,", "sudo:x:27:alice\n\n"} {
		if _, err := ParseGroup(input); err == nil {
			t.Fatalf("ParseGroup(%q) accepted malformed record", input)
		}
	}
}
