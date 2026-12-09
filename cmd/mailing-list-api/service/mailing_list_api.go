// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

// Package service implements the mailing list API service, proxying to the ITX GroupsIO API.
package service

import (
	"context"
	"errors"
	"log/slog"

	"goa.design/goa/v3/security"

	mailinglist "github.com/linuxfoundation/lfx-v2-mailing-list-service/gen/mailing_list"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/port"
	infraNATS "github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/infrastructure/nats"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/constants"
	errs "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/errors"
)

// mailingListAPI implements the generated mailinglist.Service interface.
type mailingListAPI struct {
	auth              port.Authenticator
	natsClient        *infraNATS.NATSClient
	serviceReader     port.GroupsIOServiceReader
	serviceWriter     port.GroupsIOServiceWriter
	mailingListReader port.GroupsIOMailingListReader
	mailingListWriter port.GroupsIOMailingListWriter
	memberReader      port.GroupsIOMailingListMemberReader
	memberWriter      port.GroupsIOMailingListMemberWriter
	artifactReader    port.GroupsIOArtifactReader
	artifactWriter    port.GroupsIOArtifactWriter
	accessChecker     port.AccessChecker
	syncDiffComputer  port.SyncDiffComputer
	syncApplier       port.SyncApplier
}

// NewMailingListAPI returns the mailing list API service implementation.
func NewMailingListAPI(
	auth port.Authenticator,
	natsClient *infraNATS.NATSClient,
	serviceReader port.GroupsIOServiceReader,
	serviceWriter port.GroupsIOServiceWriter,
	mailingListReader port.GroupsIOMailingListReader,
	mailingListWriter port.GroupsIOMailingListWriter,
	memberReader port.GroupsIOMailingListMemberReader,
	memberWriter port.GroupsIOMailingListMemberWriter,
	artifactReader port.GroupsIOArtifactReader,
	artifactWriter port.GroupsIOArtifactWriter,
	accessChecker port.AccessChecker,
	syncDiffComputer port.SyncDiffComputer,
	syncApplier port.SyncApplier,
) mailinglist.Service {
	return &mailingListAPI{
		auth:              auth,
		natsClient:        natsClient,
		serviceReader:     serviceReader,
		serviceWriter:     serviceWriter,
		mailingListReader: mailingListReader,
		mailingListWriter: mailingListWriter,
		memberReader:      memberReader,
		memberWriter:      memberWriter,
		artifactReader:    artifactReader,
		artifactWriter:    artifactWriter,
		accessChecker:     accessChecker,
		syncDiffComputer:  syncDiffComputer,
		syncApplier:       syncApplier,
	}
}

// JWTAuth implements the authorization logic for the JWT security scheme.
func (s *mailingListAPI) JWTAuth(ctx context.Context, token string, _ *security.JWTScheme) (context.Context, error) {
	principal, email, err := s.auth.ParsePrincipal(ctx, token, slog.Default())
	if err != nil {
		return ctx, err
	}
	ctx = context.WithValue(ctx, constants.PrincipalContextID, principal)
	ctx = context.WithValue(ctx, constants.EmailContextID, email)
	return ctx, nil
}

// Livez implements the liveness probe endpoint.
func (s *mailingListAPI) Livez(_ context.Context) ([]byte, error) {
	return []byte("OK"), nil
}

// Readyz implements the readiness probe endpoint. It returns ServiceUnavailable
// when the NATS connection is not ready to serve traffic.
func (s *mailingListAPI) Readyz(ctx context.Context) ([]byte, error) {
	if err := s.natsClient.IsReady(ctx); err != nil {
		return nil, &mailinglist.ServiceUnavailableError{Message: err.Error()}
	}
	return []byte("OK"), nil
}

// etagValue returns the ETag to send in a response header, or nil when ITX returned none.
func etagValue(etag string) *string {
	if etag == "" {
		return nil
	}
	return &etag
}

// mapDomainError converts domain errors into the appropriate GOA HTTP error types.
func mapDomainError(err error) error {
	if err == nil {
		return nil
	}
	var notFound errs.NotFound
	if errors.As(err, &notFound) {
		return &mailinglist.NotFoundError{Message: notFound.Error()}
	}
	var validation errs.Validation
	if errors.As(err, &validation) {
		return &mailinglist.BadRequestError{Message: validation.Error()}
	}
	var unauthorized errs.Unauthorized
	if errors.As(err, &unauthorized) {
		return &mailinglist.UnauthorizedError{Message: unauthorized.Error()}
	}
	var conflict errs.Conflict
	if errors.As(err, &conflict) {
		return &mailinglist.ConflictError{Message: conflict.Error()}
	}
	var preconditionFailed errs.PreconditionFailed
	if errors.As(err, &preconditionFailed) {
		return &mailinglist.PreconditionFailedError{Message: preconditionFailed.Error()}
	}
	var unavailable errs.ServiceUnavailable
	if errors.As(err, &unavailable) {
		return &mailinglist.ServiceUnavailableError{Message: unavailable.Error()}
	}
	return &mailinglist.InternalServerError{Message: err.Error()}
}
