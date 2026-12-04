package ufw

// Status is the activation state reported by ufw status.
type Status string

const (
	// StatusActive means UFW reports its rules are active.
	StatusActive Status = "active"
	// StatusInactive means UFW reports its rules are inactive.
	StatusInactive Status = "inactive"
)

// Rule is one UFW command with decoded operands, excluding the ufw executable.
type Rule struct {
	Kind      string
	Action    string
	Arguments []string
}

// InboundPortRule describes the short or source-specific single-port rule form.
type InboundPortRule struct {
	Action   string
	Source   string
	Port     uint16
	Protocol string
}
