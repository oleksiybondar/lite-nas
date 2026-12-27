package main

import (
	"errors"
	"net/netip"
	"regexp"
	"strconv"

	contract "lite-nas/shared/contracts/networkmanager"
)

var interfaceName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,14}$`)

// commands translates one operation into fixed CLI argument lists.
func commands(service string, operation contract.Operation) ([][]string, error) {
	switch operation.Kind {
	case "list":
		if operation.Route != nil || operation.Rule != nil {
			return nil, errors.New("list does not accept a route or rule")
		}
		if service == contract.NetworkService {
			return [][]string{{"-j", "-4", "route", "show", "table", "main"}, {"-j", "-6", "route", "show", "table", "main"}}, nil
		}
		return [][]string{{"status", "verbose"}, {"show", "added"}}, nil
	case "add", "delete":
		if service == contract.NetworkService && operation.Route != nil && operation.Rule == nil {
			args, err := routeArgs(operation.Kind, *operation.Route)
			return [][]string{args}, err
		}
		if service == contract.FirewallService && operation.Rule != nil && operation.Route == nil {
			args, err := ruleArgs(operation.Kind, *operation.Rule)
			return [][]string{args}, err
		}
	}
	return nil, errors.New("invalid operation for this service")
}

// routeArgs accepts canonical CIDRs and same-family gateways. The explicit
// table and protocol restrict mutations to main-table static routes.
func routeArgs(kind string, route contract.Route) ([]string, error) {
	destination, err := netip.ParsePrefix(route.Destination)
	if err != nil || destination.Addr().Is4In6() || destination != destination.Masked() {
		return nil, errors.New("expected a canonical IPv4 or IPv6 destination CIDR")
	}
	family := "-6"
	if destination.Addr().Is4() {
		family = "-4"
	}
	if route.Device != "" && !interfaceName.MatchString(route.Device) {
		return nil, errors.New("invalid interface name")
	}
	if route.Device == "" && route.Gateway == "" {
		return nil, errors.New("a gateway or interface is required")
	}
	args := []string{family, "route", kind, destination.String()}
	if route.Gateway != "" {
		gateway, err := netip.ParseAddr(route.Gateway)
		if err != nil || gateway.Zone() != "" || gateway.Is4In6() || gateway.Is4() != destination.Addr().Is4() {
			return nil, errors.New("gateway must match the destination address family")
		}
		args = append(args, "via", gateway.String())
	}
	if route.Device != "" {
		args = append(args, "dev", route.Device)
	}
	args = append(args, "table", "main", "proto", "static")
	if route.Metric != nil {
		args = append(args, "metric", strconv.FormatUint(uint64(*route.Metric), 10))
	} else if destination.Addr().Is4() {
		args = append(args, "metric", "0")
	} else {
		args = append(args, "metric", "1024")
	}
	return args, nil
}

// ruleArgs deletes by the supplied rule specification, so list reordering
// cannot change the target of an outstanding request.
func ruleArgs(kind string, rule contract.Rule) ([]string, error) {
	if rule.Action != "allow" && rule.Action != "deny" && rule.Action != "reject" {
		return nil, errors.New("expected allow, deny, or reject")
	}
	if rule.Port == 0 || (rule.Protocol != "tcp" && rule.Protocol != "udp") {
		return nil, errors.New("expected a port from 1 to 65535 and TCP or UDP")
	}
	source := "any"
	if rule.Source != "" {
		if addr, err := netip.ParseAddr(rule.Source); err == nil && addr.Zone() == "" && !addr.Is4In6() {
			source = addr.String()
		} else if prefix, err := netip.ParsePrefix(rule.Source); err == nil && !prefix.Addr().Is4In6() && prefix == prefix.Masked() {
			source = prefix.String()
		} else {
			return nil, errors.New("source must be an address or canonical CIDR")
		}
	}
	args := []string{}
	if kind == "delete" {
		args = append(args, "--force", "delete")
	}
	port := strconv.Itoa(int(rule.Port))
	if source == "any" {
		return append(args, rule.Action, port+"/"+rule.Protocol), nil
	}
	return append(args, rule.Action, "in", "from", source, "to", "any", "port", port, "proto", rule.Protocol), nil
}
