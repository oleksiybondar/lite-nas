package pamauth

import (
	"testing"

	pam "github.com/msteinert/pam/v2"
)

// TestSetPasswordRejectsInvalidInputs ensures malformed requests cannot open a PAM transaction.
func TestSetPasswordRejectsInvalidInputs(t *testing.T) {
	for _, testCase := range []struct{ service, user, password string }{
		{"", "alice", "password"},
		{"litenas-auth", "-bad", "password"},
		{"litenas-auth", "alice\nroot", "password"},
		{"litenas-auth", "alice", ""},
		{"litenas-auth", "alice", "password\nnext"},
	} {
		if err := SetPassword(testCase.service, testCase.user, testCase.password); err == nil {
			t.Fatalf("SetPassword(%q, %q, ...) accepted invalid input", testCase.service, testCase.user)
		}
	}
}

// TestAdminPasswordConversationAnswersOnlyTwoSecretPrompts checks PAM prompt limits.
func TestAdminPasswordConversationAnswersOnlyTwoSecretPrompts(t *testing.T) {
	conversation := &adminPasswordConversation{password: "StrongPass1!"}
	for _, style := range []pam.Style{pam.PromptEchoOff, pam.PromptEchoOff} {
		if answer, err := conversation.respond(style, "new password"); err != nil || answer != "StrongPass1!" {
			t.Fatalf("expected password prompt answer, got %q, %v", answer, err)
		}
	}
	if _, err := conversation.respond(pam.PromptEchoOff, "unexpected extra prompt"); err == nil {
		t.Fatal("accepted an unexpected third secret prompt")
	}
}
