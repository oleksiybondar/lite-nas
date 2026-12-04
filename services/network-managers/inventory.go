package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	contract "lite-nas/shared/contracts/networkmanager"
	"lite-nas/shared/parsers/ufw"
)

// routeRecord decodes stable iproute2 JSON fields and retains uncommon attributes
// so inventory can show routes outside the supported mutation shape.
type routeRecord struct {
	Type            string          `json:"type"`
	Destination     string          `json:"dst"`
	Gateway         string          `json:"gateway"`
	Device          string          `json:"dev"`
	Protocol        string          `json:"protocol"`
	Metric          *uint32         `json:"metric"`
	Scope           string          `json:"scope"`
	PreferredSource string          `json:"prefsrc"`
	NextHopID       int             `json:"nhid"`
	NextHops        json.RawMessage `json:"nexthops"`
	Via             json.RawMessage `json:"via"`
	Encapsulation   json.RawMessage `json:"encap"`
}

// inventory converts bounded host CLI output into browser-ready rows.
func inventory(service string, outputs []string) (contract.Response, error) {
	if len(outputs) != 2 {
		return contract.Response{}, errors.New("incomplete host inventory")
	}
	if service == contract.FirewallService {
		return firewallInventory(outputs[0], outputs[1])
	}
	result := contract.Response{Completed: true}
	var display []string
	for index, raw := range outputs {
		family := 4 + 2*index
		var records []routeRecord
		if err := json.Unmarshal([]byte(raw), &records); err != nil {
			return contract.Response{}, fmt.Errorf("decode IPv%d route inventory: %w", family, err)
		}
		for _, record := range records {
			entry := routeInventoryEntry(record, family)
			result.Entries = append(result.Entries, entry)
			display = append(display, entry.Label+" "+entry.Detail)
		}
	}
	result.Output = strings.Join(display, "\n")
	return result, nil
}

// routeInventoryEntry exposes an exact delete operand only for supported static routes.
func routeInventoryEntry(record routeRecord, family int) contract.InventoryEntry {
	destination := routeDestination(record.Destination, family)
	entry := contract.InventoryEntry{
		Label:  destination,
		Detail: record.description(family),
	}
	if record.Protocol != "static" || (record.Type != "" && record.Type != "unicast") ||
		record.NextHopID != 0 || record.NextHops != nil || record.Via != nil || record.Encapsulation != nil || record.PreferredSource != "" {
		return entry
	}
	route := contract.Route{
		Destination: destination, Gateway: record.Gateway, Device: record.Device, Metric: record.Metric,
	}
	if _, err := routeArgs("delete", route); err == nil {
		entry.Route = &route
	}
	return entry
}

// routeDestination expands default and host routes into unambiguous CIDRs.
func routeDestination(value string, family int) string {
	if value == "" || value == "default" {
		if family == 4 {
			return "0.0.0.0/0"
		}
		return "::/0"
	}
	if address, err := netip.ParseAddr(value); err == nil {
		return netip.PrefixFrom(address, address.BitLen()).String()
	}
	return value
}

// description records the address family and visible route attributes.
func (record routeRecord) description(family int) string {
	parts := []string{fmt.Sprintf("IPv%d", family)}
	for _, item := range []struct{ label, value string }{
		{"type", record.Type},
		{"via", record.Gateway},
		{"dev", record.Device},
		{"proto", record.Protocol},
		{"scope", record.Scope},
		{"src", record.PreferredSource},
		{"nexthops", string(record.NextHops)},
		{"via", string(record.Via)},
		{"encap", string(record.Encapsulation)},
	} {
		if item.value != "" {
			parts = append(parts, item.label+" "+item.value)
		}
	}
	if record.Metric != nil {
		parts = append(parts, "metric "+strconv.FormatUint(uint64(*record.Metric), 10))
	}
	return strings.Join(parts, " · ")
}

// firewallInventory maps UFW reports into configured rows even when UFW is inactive.
func firewallInventory(status, added string) (contract.Response, error) {
	state, err := ufw.ParseStatus(status)
	if err != nil {
		return contract.Response{}, err
	}
	commands, err := ufw.ParseAdded(added)
	if err != nil {
		return contract.Response{}, err
	}
	result := contract.Response{Completed: true, Output: status + "\n" + added, FirewallStatus: string(state)}
	for _, command := range commands {
		result.Entries = append(result.Entries, contract.InventoryEntry{
			Label: command, Rule: firewallDeleteOperand(command),
		})
	}
	return result, nil
}

// firewallDeleteOperand exposes an operand only after manager validation.
func firewallDeleteOperand(description string) *contract.Rule {
	parsed, err := ufw.ParseRule(description)
	if err != nil {
		return nil
	}
	inbound, ok := parsed.InboundPort()
	if !ok {
		return nil
	}
	rule := contract.Rule(inbound)
	if _, err := ruleArgs("delete", rule); err != nil {
		return nil
	}
	return &rule
}
