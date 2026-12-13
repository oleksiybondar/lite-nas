package moments

const (
	MediaProcessorSetting      = "media.processor"
	SettingsGetRPCSubject      = "moments.rpc.settings.get"
	SettingsUpdateRPCSubject   = "moments.rpc.settings.update"
	AuxiliaryServiceRPCSubject = "services-manager.rpc.moments.auxiliary"
)

type SettingsGetRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
}

type SettingsUpdateRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Name        string `json:"name" validate:"required,oneof=ai.captions ai.vectors ai.translate media.processor"`
	Value       string `json:"value" validate:"required,oneof=disabled local"`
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
