package main

import (
	"context"
	"time"

	rbaccache "lite-nas/services/rbac/cache"
	rbacchecks "lite-nas/services/rbac/checks"
	sharedconfig "lite-nas/shared/config"
)

type decisionService struct {
	cache                 *rbaccache.Store
	runner                rbacchecks.Runner
	realUserTTL           time.Duration
	nonInteractiveUserTTL time.Duration
	hostPrefix            string
}

func newDecisionService(
	cache *rbaccache.Store,
	runner rbacchecks.Runner,
	realUserTTL time.Duration,
	nonInteractiveUserTTL time.Duration,
	hostPrefix string,
) *decisionService {
	return &decisionService{
		cache:                 cache,
		runner:                runner,
		realUserTTL:           realUserTTL,
		nonInteractiveUserTTL: nonInteractiveUserTTL,
		hostPrefix:            hostPrefix,
	}
}

func (service *decisionService) GetSubjectRoles(ctx context.Context, username string) (string, []string, bool) {
	identity, err := rbacchecks.ResolveIdentityByUID(ctx, service.runner, username)
	if err != nil {
		return "", nil, false
	}
	return identity.UID, identity.Groups, true
}

func (service *decisionService) CanRead(ctx context.Context, uid string, path string) bool {
	hostPath, ok := service.hostPath(uid, path)
	if !ok {
		return false
	}
	allowed, err := rbacchecks.CanRead(ctx, service.runner, uid, hostPath)
	return err == nil && allowed
}

func (service *decisionService) CanWrite(ctx context.Context, uid string, path string) bool {
	hostPath, ok := service.hostPath(uid, path)
	if !ok {
		return false
	}
	allowed, err := rbacchecks.CanWrite(ctx, service.runner, uid, hostPath)
	return err == nil && allowed
}

func (service *decisionService) CanExec(ctx context.Context, uid string, path string) bool {
	hostPath, ok := service.hostPath(uid, path)
	if !ok {
		return false
	}
	allowed, err := rbacchecks.CanExec(ctx, service.runner, uid, hostPath)
	return err == nil && allowed
}

// CheckPathOperation answers a path mutation or traversal decision for one UID.
func (service *decisionService) CheckPathOperation(ctx context.Context, uid string, path string, operation string) bool {
	hostPath, ok := service.hostPath(uid, path)
	if !ok {
		return false
	}
	allowed, err := rbacchecks.CheckPathOperation(ctx, service.runner, uid, hostPath, operation)
	return err == nil && allowed
}

// hostPath maps a validated host path into the mounted host root.
func (service *decisionService) hostPath(uid string, path string) (string, bool) {
	if !validPathRequest(uid, path) {
		return "", false
	}
	return sharedconfig.HostPath(service.hostPrefix, path), true
}

func (service *decisionService) CanSudoExec(ctx context.Context, uid string, command string) bool {
	if entry, ok := service.cache.Get(uid, command); ok && entry.IsValid(time.Now()) {
		return entry.Allowed
	}

	allowed, err := rbacchecks.CanSudoExec(ctx, service.runner, uid, command)
	if err != nil {
		return false
	}

	cacheTTL := service.nonInteractiveUserTTL
	isInteractive, interactiveErr := rbacchecks.IsInteractiveUser(ctx, service.runner, uid)
	if interactiveErr == nil && isInteractive {
		cacheTTL = service.realUserTTL
	}
	service.cache.Set(uid, command, rbaccache.Entry{
		Allowed:   allowed,
		ExpiresAt: time.Now().Add(cacheTTL),
	})

	return allowed
}

func (service *decisionService) InvalidateCache(uid string) {
	if uid == "" {
		service.cache.InvalidateAll()
		return
	}
	service.cache.InvalidateUID(uid)
}
