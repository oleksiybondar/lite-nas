// Package files defines the NATS contract for grant-scoped source reads.
package files

// SourceReadRPCSubject authorizes one source identity or returns one bounded chunk.
const SourceReadRPCSubject = "file-service.rpc.source.read"

// SourceChunkBytes is the maximum raw payload in one source reply.
const SourceChunkBytes int64 = 8 << 20

// SourceMaxOffset is the highest permitted offset in a source read request.
const SourceMaxOffset int64 = 64<<20 - 1

// SourceReadRequest selects a file, its exact-path grant, and a bounded byte offset.
type SourceReadRequest struct {
	Path         string `json:"path" validate:"required,min=2,max=4096"`
	Grant        string `json:"grant" validate:"required,len=43"`
	Offset       int64  `json:"offset" validate:"min=0"`
	MetadataOnly bool   `json:"metadata_only"`
}

// SourceReadResponse binds returned bytes to an authorized source identity.
type SourceReadResponse struct {
	Size        int64  `json:"size"`
	Identity    string `json:"identity"`
	ContentType string `json:"content_type"`
	Data        []byte `json:"data"`
}
