package auth

// RevokeLoginSessionsRequest identifies one local login whose sessions must end.
// NATS authorization permits only Users Manager to publish this subject.
type RevokeLoginSessionsRequest struct {
	Username string `json:"username" validate:"required,min=1,max=32"`
}

// RevokeLoginSessionsResponse reports that the invalidation was handled.
type RevokeLoginSessionsResponse struct {
	OK      bool `json:"ok"`
	Revoked int  `json:"revoked"`
}
