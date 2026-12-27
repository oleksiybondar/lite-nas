package moments

// MediaProcessRPCSubject extracts the existing source metadata for one granted file.
const MediaProcessRPCSubject = "moments.media.rpc.process"

// MediaStatusRPCSubject reports when the processor can accept work.
const MediaStatusRPCSubject = "moments.media.rpc.status"

// MediaProcessRequest identifies one source file authorized by a job-scoped grant.
type MediaProcessRequest struct {
	Path  string `json:"path" validate:"required,min=2,max=4096"`
	Grant string `json:"grant" validate:"required,len=43"`
}
