// Package ufw parses the C-locale reports and rule syntax emitted by UFW.
package ufw

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseStatus reads the activation state from a ufw status report.
func ParseStatus(output string) (Status, error) {
	header, _, _ := strings.Cut(strings.TrimSpace(output), "\n")
	switch strings.TrimSpace(header) {
	case "Status: active":
		return StatusActive, nil
	case "Status: inactive":
		return StatusInactive, nil
	default:
		return "", fmt.Errorf("unrecognized UFW status")
	}
}

// ParseAdded returns rule text from ufw show added in report order. It retains
// quoting so callers can display the reported form or parse it for replay.
func ParseAdded(output string) ([]string, error) {
	header, body, _ := strings.Cut(strings.TrimSpace(output), "\n")
	if !strings.HasPrefix(header, "Added user rules") {
		return nil, fmt.Errorf("unexpected UFW added-rules report")
	}
	var rules []string
	body = strings.TrimSpace(body)
	if body == "" || body == "(None)" {
		return rules, nil
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		command, ok := strings.CutPrefix(line, "ufw ")
		if !ok {
			return nil, fmt.Errorf("unexpected UFW rule line")
		}
		rules = append(rules, command)
	}
	return rules, nil
}

// ParseRule decodes the action and quoted operands of one reported rule.
func ParseRule(command string) (Rule, error) {
	words, err := splitCommand(command)
	if err != nil {
		return Rule{}, err
	}
	kind := "rule"
	if len(words) > 0 && words[0] == "route" {
		kind = "route"
		words = words[1:]
	}
	if len(words) < 2 {
		return Rule{}, fmt.Errorf("incomplete UFW rule")
	}
	return Rule{Kind: kind, Action: words[0], Arguments: words[1:]}, nil
}

// InboundPort matches the simple inbound TCP and UDP rule forms. Other rules
// remain available to callers as their full reported text or parsed operands.
func (rule Rule) InboundPort() (InboundPortRule, bool) {
	switch rule.Action {
	case "allow", "deny", "reject":
	default:
		return InboundPortRule{}, false
	}
	if rule.Kind != "rule" {
		return InboundPortRule{}, false
	}
	source, port, protocol := inboundPortOperands(rule.Arguments)
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 || (protocol != "tcp" && protocol != "udp") {
		return InboundPortRule{}, false
	}
	return InboundPortRule{Action: rule.Action, Source: source, Port: uint16(number), Protocol: protocol}, true
}

// inboundPortOperands accepts the shorthand port/protocol syntax or the
// inbound from-source syntax with an unrestricted destination address.
func inboundPortOperands(arguments []string) (source, port, protocol string) {
	if len(arguments) == 1 {
		port, protocol, _ = strings.Cut(arguments[0], "/")
		return "", port, protocol
	}
	if len(arguments) == 9 && arguments[0] == "in" {
		arguments = arguments[1:]
	}
	if len(arguments) == 8 && arguments[0] == "from" && arguments[2] == "to" &&
		arguments[3] == "any" && arguments[4] == "port" && arguments[6] == "proto" {
		return arguments[1], arguments[5], arguments[7]
	}
	return "", "", ""
}

// splitCommand recognizes whitespace and single-quoted operands from UFW output.
func splitCommand(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	quoted := false
	started := false
	runes := []rune(line)
	for index, char := range runes {
		switch {
		case char == '\'':
			if !quoted && started && word.Len() != 0 || quoted && index+1 < len(runes) && runes[index+1] != ' ' && runes[index+1] != '\t' {
				return nil, fmt.Errorf("ambiguous UFW rule quoting")
			}
			quoted = !quoted
			started = true
		case char == ' ' || char == '\t':
			if quoted {
				word.WriteRune(char)
			} else if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		case char == '\\' || char == '\n' || char == '\r' || char == 0:
			return nil, fmt.Errorf("unsupported UFW rule character")
		default:
			word.WriteRune(char)
			started = true
		}
	}
	if quoted {
		return nil, fmt.Errorf("ambiguous UFW rule quoting")
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}
