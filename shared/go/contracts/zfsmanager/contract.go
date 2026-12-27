// Package zfsmanager defines the authenticated host ZFS management RPC contract.
package zfsmanager

const (
	ListSubject   = "zfs-manager.rpc.list"
	CreateSubject = "zfs-manager.rpc.create"
	DeleteSubject = "zfs-manager.rpc.delete"
	SetSubject    = "zfs-manager.rpc.set"
)

// Item is one pool, filesystem, volume, or snapshot in the inventory.
type Item struct {
	Name       string            `json:"name"`
	Kind       string            `json:"kind"`
	Used       string            `json:"used"`
	Available  string            `json:"available"`
	Referenced string            `json:"referenced"`
	Mountpoint string            `json:"mountpoint"`
	Volsize    string            `json:"volsize"`
	Health     string            `json:"health"`
	Size       string            `json:"size"`
	Devices    []string          `json:"devices"`
	Properties map[string]string `json:"properties"`
}

// ListRequest authenticates an inventory request.
type ListRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
}

// ListResponse returns all four ZFS categories.
type ListResponse struct {
	Items []Item `json:"items"`
}

// CreateRequest describes one object and optional pool devices or volume size.
type CreateRequest struct {
	AccessToken string   `json:"access_token" validate:"required,max=8192"`
	Kind        string   `json:"kind" validate:"required,oneof=pool dataset volume snapshot"`
	Name        string   `json:"name" validate:"required,max=255"`
	Layout      string   `json:"layout" validate:"omitempty,oneof=single mirror raidz"`
	Devices     []string `json:"devices" validate:"max=16,dive,required,max=255"`
	Size        string   `json:"size" validate:"omitempty,max=32"`
	Recursive   bool     `json:"recursive"`
}

// DeleteRequest identifies an object for non-recursive removal.
type DeleteRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Kind        string `json:"kind" validate:"required,oneof=pool dataset volume snapshot"`
	Name        string `json:"name" validate:"required,max=255"`
}

// SetRequest changes one supported property on a pool, dataset, or volume.
type SetRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Kind        string `json:"kind" validate:"required,oneof=pool dataset volume"`
	Name        string `json:"name" validate:"required,max=255"`
	Property    string `json:"property" validate:"required,max=32"`
	Value       string `json:"value" validate:"required,max=64"`
}

// ActionResponse confirms successful completion.
type ActionResponse struct {
	Completed bool `json:"completed"`
}
