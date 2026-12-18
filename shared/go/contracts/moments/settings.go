package moments

const (
	MediaProcessorSetting = "media.processor"
	// ModelOffloadSetting controls idle eviction without changing lazy model loading.
	ModelOffloadSetting = "ai.offload"
	// SingleBackgroundModelSetting serializes model jobs and unloads on worker switches.
	SingleBackgroundModelSetting = "ai.singleBackgroundModel"
	// ModelOffloadGetRPCSubject exposes only the saved policy to authenticated model workers.
	ModelOffloadGetRPCSubject  = "moments.rpc.settings.offload"
	SettingsGetRPCSubject      = "moments.rpc.settings.get"
	SettingsUpdateRPCSubject   = "moments.rpc.settings.update"
	AuxiliaryServiceRPCSubject = "services-manager.rpc.moments.auxiliary"
)

type SettingsGetRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
}

type SettingsUpdateRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Name        string `json:"name" validate:"required,oneof=ai.captions ai.vectors ai.translate ai.offload ai.singleBackgroundModel media.processor"`
	Value       string `json:"value" validate:"required,oneof=disabled local true false"`
}

// ModelUnloadResponse acknowledges completion after active inference and memory release.
type ModelUnloadResponse struct {
	Unloaded bool `json:"unloaded"`
}

// ModelOffloadPolicy is returned at worker startup and sent to worker rpc.offload subjects.
type ModelOffloadPolicy struct {
	// Enabled releases idle resources after 30 minutes; false retains loaded resources.
	Enabled bool `json:"enabled"`
}

type Setting struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Description string `json:"description"`
}

// AuxiliaryServiceRequest is accepted only on the Moments-owned NATS subject.
type AuxiliaryServiceRequest struct {
	Unit   string `json:"unit" validate:"required"`
	Action string `json:"action" validate:"required,oneof=start stop"`
}

func IsAuxiliaryUnit(unit string) bool {
	switch unit {
	case "lite-nas-moments-media-processor.service", "lite-nas-moments-captions.service", "lite-nas-moments-vectors.service", "lite-nas-moments-translate.service":
		return true
	default:
		return false
	}
}

func IsWatchdogExcluded(unit string) bool {
	return unit == "lite-nas-moments.service" || IsAuxiliaryUnit(unit)
}
