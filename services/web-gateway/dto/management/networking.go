package management

import (
	"lite-nas/services/web-gateway/dto"
	contract "lite-nas/shared/contracts/networkmanager"
)

// NetworkInventoryEntry shows a host item and its optional delete operands.
type NetworkInventoryEntry struct {
	Label  string                  `json:"label"`
	Detail string                  `json:"detail,omitempty"`
	Route  *NetworkRouteOperand    `json:"route,omitempty"`
	Rule   *NetworkFirewallOperand `json:"rule,omitempty"`
}

// NetworkRouteOperand identifies a static route the browser may delete.
type NetworkRouteOperand contract.Route

// NetworkFirewallOperand identifies an inbound firewall rule the browser may delete.
type NetworkFirewallOperand contract.Rule

// RouteMutationInput describes a static route to add or delete.
type RouteMutationInput struct {
	Body struct {
		Kind  string `json:"kind" enum:"add,delete"`
		Route struct {
			Destination string  `json:"destination" minLength:"1" maxLength:"64"`
			Gateway     string  `json:"gateway,omitempty" maxLength:"64"`
			Device      string  `json:"device,omitempty" maxLength:"15"`
			Metric      *uint32 `json:"metric,omitempty"`
		} `json:"route"`
	}
}

// FirewallMutationInput describes an inbound TCP or UDP rule to add or delete.
type FirewallMutationInput struct {
	Body struct {
		Kind string `json:"kind" enum:"add,delete"`
		Rule struct {
			Action   string `json:"action" enum:"allow,deny,reject"`
			Source   string `json:"source,omitempty" maxLength:"64"`
			Port     uint16 `json:"port" minimum:"1" maximum:"65535"`
			Protocol string `json:"protocol" enum:"tcp,udp"`
		} `json:"rule"`
	}
}

// NetworkManagementOutput confirms completion and includes CLI inventory for a list.
type NetworkManagementOutput struct {
	Body struct {
		dto.ResponseMeta
		Data struct {
			Completed      bool                    `json:"completed"`
			Output         string                  `json:"output,omitempty"`
			Entries        []NetworkInventoryEntry `json:"entries,omitempty"`
			FirewallStatus string                  `json:"firewall_status,omitempty"`
		} `json:"data"`
	}
}
