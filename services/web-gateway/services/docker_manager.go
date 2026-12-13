package services

import (
	"context"
	"time"

	contract "lite-nas/shared/contracts/dockermanager"
	"lite-nas/shared/messaging"
)

// DockerManagementService exposes the Docker manager's authorized operations.
type DockerManagementService interface {
	Containers(context.Context, string) ([]contract.Container, error)
	Images(context.Context, string) ([]contract.Image, error)
	Networks(context.Context, string) (contract.NetworksResponse, error)
	Action(context.Context, string, string, string) error
	Prune(context.Context, string, string) error
	Create(context.Context, contract.CreateRequest) error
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

// Networks requests every network visible to Docker.
func (s dockerManagementService) Networks(ctx context.Context, token string) (contract.NetworksResponse, error) {
	var response contract.NetworksResponse
	err := s.client.Request(ctx, contract.NetworksSubject, contract.ListRequest{AccessToken: token}, &response)
	return response, err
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

// Prune requests cleanup of one resource type through its fixed RPC subject.
func (s dockerManagementService) Prune(ctx context.Context, token, kind string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	subjects := map[string]string{"containers": contract.PruneContainersSubject, "images": contract.PruneImagesSubject, "networks": contract.PruneNetworksSubject}
	subject, ok := subjects[kind]
	if !ok {
		return ErrManagementActionFailed
	}
	var response contract.ActionResponse
	if err := s.client.Request(ctx, subject, contract.ListRequest{AccessToken: token}, &response); err != nil {
		return err
	}
	if !response.Completed {
		return ErrManagementActionFailed
	}
	return nil
}

// Create requests a new container from the validated service-owned settings.
func (s dockerManagementService) Create(ctx context.Context, request contract.CreateRequest) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var response contract.ActionResponse
	if err := s.client.Request(ctx, contract.CreateSubject, request, &response); err != nil {
		return err
	}
	if !response.Completed {
		return ErrManagementActionFailed
	}
	return nil
}
