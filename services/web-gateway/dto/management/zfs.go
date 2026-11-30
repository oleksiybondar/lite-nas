package management

import (
	"time"

	"lite-nas/services/web-gateway/dto"
	contract "lite-nas/shared/contracts/zfsmanager"
)

// ZFSListOutput wraps the inventory in gateway response metadata.
type ZFSListOutput struct{ Body ZFSListBody }

// ZFSListBody contains all ZFS objects.
type ZFSListBody struct {
	dto.ResponseMeta
	Data []contract.Item `json:"data"`
}

// NewZFSListBody constructs a successful inventory response.
func NewZFSListBody(items []contract.Item) ZFSListBody {
	return ZFSListBody{ResponseMeta: dto.ResponseMeta{Success: true, Timestamp: time.Now()}, Data: items}
}

// ZFSCreateInput validates a creation request at the HTTP boundary.
type ZFSCreateInput struct{ Body ZFSCreateBody }

// ZFSCreateBody contains the selected ZFS object and creation options.
type ZFSCreateBody struct {
	Kind      string   `json:"kind" enum:"pool,dataset,volume,snapshot"`
	Name      string   `json:"name" minLength:"1" maxLength:"255" pattern:"^[A-Za-z0-9_][A-Za-z0-9_./:@-]*$"`
	Layout    string   `json:"layout,omitempty" enum:"single,mirror,raidz"`
	Devices   []string `json:"devices,omitempty" maxItems:"16"`
	Size      string   `json:"size,omitempty" maxLength:"32" pattern:"^[1-9][0-9]*[KMGTP]$"`
	Recursive bool     `json:"recursive,omitempty"`
}

// ZFSDeleteInput validates one non-recursive removal request.
type ZFSDeleteInput struct{ Body ZFSDeleteBody }

// ZFSDeleteBody identifies the selected object.
type ZFSDeleteBody struct {
	Kind string `json:"kind" enum:"pool,dataset,volume,snapshot"`
	Name string `json:"name" minLength:"1" maxLength:"255" pattern:"^[A-Za-z0-9_][A-Za-z0-9_./:@-]*$"`
}

// ZFSSetInput validates one property update request.
type ZFSSetInput struct{ Body ZFSSetBody }

// ZFSSetBody identifies a supported property and its new value.
type ZFSSetBody struct {
	Kind     string `json:"kind" enum:"pool,dataset,volume"`
	Name     string `json:"name" minLength:"1" maxLength:"255" pattern:"^[A-Za-z0-9_][A-Za-z0-9_./:@-]*$"`
	Property string `json:"property" minLength:"1" maxLength:"32" pattern:"^[a-z]+$"`
	Value    string `json:"value" minLength:"1" maxLength:"64"`
}
