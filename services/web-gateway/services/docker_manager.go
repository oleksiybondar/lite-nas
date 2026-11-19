package services

import (
	"context"

	contract "lite-nas/shared/contracts/dockermanager"
	"lite-nas/shared/messaging"
)

// DockerManagementService exposes the Docker manager's authorized operations.
type DockerManagementService interface {
	Containers(context.Context, string) ([]contract.Container, error)
	Images(context.Context, string) ([]contract.Image, error)
	Action(context.Context, string, string, string) error
}

// dockerManagementService forwards browser requests over NATS.
type dockerManagementService struct{ client messaging.Client }

// NewDockerManagementService binds the Docker manager RPC client.
func NewDockerManagementService(client messaging.Client) DockerManagementService {
	return dockerManagementService{client: client}
}

// Containers requests all running and stopped containers.
func (s dockerManagementService) Containers(ctx context.Context, token string) ([]contract.Container, error) {
	var response contract.ContainersResponse
	err := s.client.Request(ctx, contract.ContainersSubject, contract.ListRequest{AccessToken: token}, &response)
	return response.Containers, err
}

// Images requests all images including untagged and intermediate images.
func (s dockerManagementService) Images(ctx context.Context, token string) ([]contract.Image, error) {
	var response contract.ImagesResponse
	err := s.client.Request(ctx, contract.ImagesSubject, contract.ListRequest{AccessToken: token}, &response)
	return response.Images, err
}

// Action requests a fixed Docker operation and requires completion confirmation.
func (s dockerManagementService) Action(ctx context.Context, token, id, action string) error {
	subjects := map[string]string{"start": contract.StartSubject, "stop": contract.StopSubject, "remove": contract.RemoveSubject, "delete-image": contract.DeleteImageSubject}
	subject, ok := subjects[action]
	if !ok {
		return ErrManagementActionFailed
	}
	var response contract.ActionResponse
	if err := s.client.Request(ctx, subject, contract.ActionRequest{AccessToken: token, ID: id}, &response); err != nil {
		return err
	}
	if !response.Completed {
		return ErrManagementActionFailed
	}
	return nil
}
