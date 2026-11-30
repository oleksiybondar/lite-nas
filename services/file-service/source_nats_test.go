package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	authcontract "lite-nas/shared/contracts/auth"
	filescontract "lite-nas/shared/contracts/files"
	rbaccontract "lite-nas/shared/contracts/rbac"
	"lite-nas/shared/messaging"
)

// captionRPCServer captures the File Service transport handler without a broker.
type captionRPCServer struct{ handler messaging.RPCHandler }

// Subscribe is outside the caption RPC test contract.
func (*captionRPCServer) Subscribe(string, messaging.MessageHandler) error { return nil }

// RegisterRPC records the handler registered by File Service.
func (server *captionRPCServer) RegisterRPC(_ string, handler messaging.RPCHandler) error {
	server.handler = handler
	return nil
}

// UseSubscriptionMiddleware is unused by this transport fixture.
func (*captionRPCServer) UseSubscriptionMiddleware(...messaging.SubscriptionMiddleware) {}

// UseRPCMiddleware is unused by this transport fixture.
func (*captionRPCServer) UseRPCMiddleware(...messaging.RPCMiddleware) {}

// Drain is unused by this transport fixture.
func (*captionRPCServer) Drain() error { return nil }

// Close is unused by this transport fixture.
func (*captionRPCServer) Close() {}

// mustCaptionRPCService supplies an authorized source and the existing user-scoped reader.
func mustCaptionRPCService(t *testing.T) (*fileService, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "image.jpg")
	if err := os.WriteFile(path, []byte("image bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	service := mustService(t, root, requestStub(func(_ context.Context, subject string, request any, response any) error {
		switch subject {
		case authcontract.CaptionGrantValidateRPCSubject:
			input := request.(authcontract.CaptionGrantValidateRequest)
			*response.(*authcontract.CaptionGrantValidateResponse) = authcontract.CaptionGrantValidateResponse{
				Valid: input.Path == path && input.Grant == "grant", Username: "alice",
			}
		case rbaccontract.GetSubjectRolesRPCSubject:
			response.(*rbaccontract.GetSubjectRolesResponse).UID = "1001"
		case rbaccontract.CanReadPathRPCSubject:
			response.(*rbaccontract.DecisionResponse).Allowed = true
		default:
			return errors.New("unexpected authorization request")
		}
		return nil
	}))
	service.readerCommand = openWorkflowFile
	return service, path
}

// TestCaptionRPCReadsAuthorizedChunk covers file-service-svc/IR-002.
func TestCaptionRPCReadsAuthorizedChunk(t *testing.T) {
	service, path := mustCaptionRPCService(t)
	response, err := service.readSourceChunk(t.Context(), filescontract.SourceReadRequest{Path: path, Grant: "grant", Offset: 6})
	if err != nil {
		t.Fatal(err)
	}
	if string(response.Data) != "bytes" {
		t.Fatalf("chunk = %q", response.Data)
	}
}

// TestCaptionRPCRejectsUnlistedSource covers file-service-svc/IR-002.
func TestCaptionRPCRejectsUnlistedSource(t *testing.T) {
	service, path := mustCaptionRPCService(t)
	other := filepath.Join(filepath.Dir(path), "other.jpg")
	if err := os.WriteFile(other, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := service.readSourceChunk(t.Context(), filescontract.SourceReadRequest{Path: other, Grant: "grant"})
	if err == nil || err.Error() != "caption grant rejected" {
		t.Fatalf("read error = %v", err)
	}
}

// TestSourceMetadataOnlyAuthorizesLargeFile covers file-service-svc/IR-002.
func TestSourceMetadataOnlyAuthorizesLargeFile(t *testing.T) {
	service, path := mustCaptionRPCService(t)
	const size = 128 << 20
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
	}
	response, err := service.readSourceChunk(t.Context(), filescontract.SourceReadRequest{
		Path: path, Grant: "grant", MetadataOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Size != size || len(response.Data) != 0 {
		t.Fatalf("metadata-only response = size %d, data %d bytes", response.Size, len(response.Data))
	}
}

// TestCaptionRPCRejectsMalformedInput covers file-service-svc/IR-002 boundary validation.
func TestCaptionRPCRejectsMalformedInput(t *testing.T) {
	service := mustService(t, t.TempDir(), authorizedRequests(new(int)))
	server := &captionRPCServer{}
	if err := service.registerSourceReadRPC(server); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		payload string
	}{
		{"relative path", `{"path":"-n","grant":"ggggggggggggggggggggggggggggggggggggggggggg","offset":0}`},
		{"negative offset", `{"path":"/photos/image.jpg","grant":"ggggggggggggggggggggggggggggggggggggggggggg","offset":-1}`},
		{"offset above limit", `{"path":"/photos/image.jpg","grant":"ggggggggggggggggggggggggggggggggggggggggggg","offset":67108864}`},
		{"metadata with offset", `{"path":"/photos/image.jpg","grant":"ggggggggggggggggggggggggggggggggggggggggggg","offset":1,"metadata_only":true}`},
		{"unknown field", `{"path":"/photos/image.jpg","grant":"ggggggggggggggggggggggggggggggggggggggggggg","offset":0,"all":true}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := server.handler(t.Context(), messaging.Envelope{Payload: []byte(test.payload)})
			if err == nil || err.Error() != "invalid source read request" {
				t.Fatalf("validation error = %v", err)
			}
		})
	}
}
