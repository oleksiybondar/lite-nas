// Package networkmanager defines the authenticated route and firewall RPCs.
package networkmanager

const (
	NetworkService  = "network-manager"
	FirewallService = "firewall-manager"
	RoutesSubject   = NetworkService + ".rpc.routes"
	FirewallSubject = FirewallService + ".rpc.rules"
)

// Route describes a single static route in the main routing table.
type Route struct {
	Destination string  `json:"destination"`
	Gateway     string  `json:"gateway,omitempty"`
	Device      string  `json:"device,omitempty"`
	Metric      *uint32 `json:"metric,omitempty"`
}

// Rule describes an inbound UFW rule for a single TCP or UDP port.
type Rule struct {
	Action   string `json:"action"`
	Source   string `json:"source,omitempty"`
	Port     uint16 `json:"port"`
	Protocol string `json:"protocol"`
}

// Request authenticates one list, add, or delete operation. Mutations
// require exactly the route or rule corresponding to the selected service.
type Request struct {
	AccessToken string `json:"access_token"`
	Operation
}

// Operation is the validated payload sent to the local host executor.
type Operation struct {
	Kind  string `json:"kind"`
	Route *Route `json:"route,omitempty"`
	Rule  *Rule  `json:"rule,omitempty"`
}

// InventoryEntry shows one host item and includes validated delete operands
// only when the item matches a supported mutation.
type InventoryEntry struct {
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	Route  *Route `json:"route,omitempty"`
	Rule   *Rule  `json:"rule,omitempty"`
}

// Response includes the host inventory for a list and confirms completed mutations.
type Response struct {
	Output         string           `json:"output,omitempty"`
	Completed      bool             `json:"completed"`
	Entries        []InventoryEntry `json:"entries,omitempty"`
	FirewallStatus string           `json:"firewall_status,omitempty"`
}
