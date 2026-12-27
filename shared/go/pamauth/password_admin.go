package pamauth

import (
	"fmt"
	"regexp"
	"strings"

	pam "github.com/msteinert/pam/v2"
)

var passwordTargetName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,31}\$?$`)

// adminPasswordConversation supplies the new secret only to PAM password prompts.
type adminPasswordConversation struct {
	password      string
	secretPrompts int
}

// respond limits PAM to the expected new-password and confirmation prompts.
func (conversation *adminPasswordConversation) respond(style pam.Style, _ string) (string, error) {
	switch style {
	case pam.PromptEchoOff:
		conversation.secretPrompts++
		if conversation.secretPrompts > 2 {
			return "", pam.ErrConv
		}
		return conversation.password, nil
	case pam.TextInfo, pam.ErrorMsg:
		return "", nil
	default:
		return "", pam.ErrConv
	}
}

// SetPassword changes an existing host account's password through the named
// host PAM stack. The caller must authorize the administrator, verify that the
// target is a local regular account, and run with the host privileges required
// by pam_unix. The password is never returned or included in an error.
func SetPassword(serviceName, username, password string) error {
	if err := validateServiceName(serviceName); err != nil {
		return err
	}
	if !passwordTargetName.MatchString(username) || password == "" || strings.ContainsAny(password, "\r\n\x00") {
		return fmt.Errorf("invalid password change input")
	}
	conversation := &adminPasswordConversation{password: password}
	transaction, err := pam.StartFunc(serviceName, username, conversation.respond)
	if err != nil {
		return fmt.Errorf("start PAM password change: %w", err)
	}
	defer endTransaction(transaction)
	if err := transaction.ChangeAuthTok(0); err != nil {
		return fmt.Errorf("PAM password change failed: %w", err)
	}
	return nil
}
