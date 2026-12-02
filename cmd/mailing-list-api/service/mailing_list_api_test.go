// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	goahttp "goa.design/goa/v3/http"
	goa "goa.design/goa/v3/pkg"

	server "github.com/linuxfoundation/lfx-v2-mailing-list-service/gen/http/mailing_list/server"
	mailinglist "github.com/linuxfoundation/lfx-v2-mailing-list-service/gen/mailing_list"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/port"
	errs "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapDomainErrorPreconditionFailed(t *testing.T) {
	got := mapDomainError(errs.NewPreconditionFailed("precondition failed: stale"))

	var precondition *mailinglist.PreconditionFailedError
	require.ErrorAs(t, got, &precondition)
	assert.Equal(t, "precondition failed: stale", precondition.Message)
}

func TestEtagValue(t *testing.T) {
	assert.Nil(t, etagValue(""), "no ETag from ITX means no ETag header")
	require.NotNil(t, etagValue("7"))
	assert.Equal(t, "7", *etagValue("7"))
}

// etagFake serves the read and update calls of the three resources that carry an ETag. It embeds the
// ports so the calls it does not override fail loudly if a handler makes them.
type etagFake struct {
	port.GroupsIOServiceReader
	port.GroupsIOServiceWriter
	port.GroupsIOMailingListReader
	port.GroupsIOMailingListWriter
	port.GroupsIOMailingListMemberReader
	port.GroupsIOMailingListMemberWriter

	etag      string
	ifMatch   []string // the IfMatch of each update, in order
	updateErr error
}

func (f *etagFake) GetService(context.Context, string) (*model.GroupsIOService, error) {
	return &model.GroupsIOService{UID: "svc", ETag: f.etag}, nil
}

func (f *etagFake) UpdateService(_ context.Context, _ string, svc *model.GroupsIOService) (*model.GroupsIOService, error) {
	f.ifMatch = append(f.ifMatch, svc.IfMatch)
	return &model.GroupsIOService{UID: "svc"}, f.updateErr
}

func (f *etagFake) GetMailingList(context.Context, string) (*model.GroupsIOMailingList, error) {
	return &model.GroupsIOMailingList{UID: "list", ETag: f.etag}, nil
}

func (f *etagFake) UpdateMailingList(_ context.Context, _ string, ml *model.GroupsIOMailingList) (*model.GroupsIOMailingList, error) {
	f.ifMatch = append(f.ifMatch, ml.IfMatch)
	return &model.GroupsIOMailingList{UID: "list"}, f.updateErr
}

func (f *etagFake) GetMember(context.Context, string, string) (*model.GrpsIOMember, error) {
	return &model.GrpsIOMember{UID: "member", ETag: f.etag}, nil
}

func (f *etagFake) UpdateMember(_ context.Context, _, _ string, member *model.GrpsIOMember) (*model.GrpsIOMember, error) {
	f.ifMatch = append(f.ifMatch, member.IfMatch)
	return &model.GrpsIOMember{UID: "member"}, f.updateErr
}

// newETagMux serves the six ETag endpoints through the generated HTTP server, with the production
// request decoder and response encoder, backed by fake.
func newETagMux(fake *etagFake) http.Handler {
	api := &mailingListAPI{
		serviceReader: fake, serviceWriter: fake,
		mailingListReader: fake, mailingListWriter: fake,
		memberReader: fake, memberWriter: fake,
	}
	call := func(fn func(context.Context, any) (any, error)) goa.Endpoint {
		return func(ctx context.Context, req any) (any, error) { return fn(ctx, req) }
	}
	mux := goahttp.NewMuxer()
	mount := func(handler http.Handler, mountFn func(goahttp.Muxer, http.Handler)) { mountFn(mux, handler) }
	dec, enc := goahttp.RequestDecoder, goahttp.ResponseEncoder
	mount(server.NewGetGroupsioServiceHandler(call(func(ctx context.Context, p any) (any, error) {
		return api.GetGroupsioService(ctx, p.(*mailinglist.GetGroupsioServicePayload))
	}), mux, dec, enc, nil, nil), server.MountGetGroupsioServiceHandler)
	mount(server.NewUpdateGroupsioServiceHandler(call(func(ctx context.Context, p any) (any, error) {
		return api.UpdateGroupsioService(ctx, p.(*mailinglist.UpdateGroupsioServicePayload))
	}), mux, dec, enc, nil, nil), server.MountUpdateGroupsioServiceHandler)
	mount(server.NewGetGroupsioMailingListHandler(call(func(ctx context.Context, p any) (any, error) {
		return api.GetGroupsioMailingList(ctx, p.(*mailinglist.GetGroupsioMailingListPayload))
	}), mux, dec, enc, nil, nil), server.MountGetGroupsioMailingListHandler)
	mount(server.NewUpdateGroupsioMailingListHandler(call(func(ctx context.Context, p any) (any, error) {
		return api.UpdateGroupsioMailingList(ctx, p.(*mailinglist.UpdateGroupsioMailingListPayload))
	}), mux, dec, enc, nil, nil), server.MountUpdateGroupsioMailingListHandler)
	mount(server.NewGetGroupsioMemberHandler(call(func(ctx context.Context, p any) (any, error) {
		return api.GetGroupsioMember(ctx, p.(*mailinglist.GetGroupsioMemberPayload))
	}), mux, dec, enc, nil, nil), server.MountGetGroupsioMemberHandler)
	mount(server.NewUpdateGroupsioMemberHandler(call(func(ctx context.Context, p any) (any, error) {
		return api.UpdateGroupsioMember(ctx, p.(*mailinglist.UpdateGroupsioMemberPayload))
	}), mux, dec, enc, nil, nil), server.MountUpdateGroupsioMemberHandler)
	return mux
}

func serveETagRequest(mux http.Handler, method, path, ifMatch string) *httptest.ResponseRecorder {
	body := strings.NewReader("")
	if method == http.MethodPut {
		body = strings.NewReader(`{}`)
	}
	request := httptest.NewRequest(method, path, body)
	request.Header.Set("Authorization", "Bearer token")
	request.Header.Set("Content-Type", "application/json")
	if ifMatch != "" {
		request.Header.Set("If-Match", ifMatch)
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

// TestETagIfMatchContract drives the generated HTTP transport, the endpoints and the fake services:
// GET returns the ITX revision as the ETag header (and not in the body), a PUT forwards If-Match only
// when the client sent it, and a stale revision reaches the client as 412.
func TestETagIfMatchContract(t *testing.T) {
	resources := map[string]string{
		"service":      "/groupsio/services/svc",
		"mailing list": "/groupsio/mailing-lists/list",
		"member":       "/groupsio/mailing-lists/list/members/member",
	}
	for name, path := range resources {
		t.Run(name+"/GET returns the ETag header", func(t *testing.T) {
			mux := newETagMux(&etagFake{etag: "7"})

			response := serveETagRequest(mux, http.MethodGet, path, "")

			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			assert.Equal(t, "7", response.Header().Get("ETag"))
			var body map[string]any
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
			assert.NotContains(t, body, "etag", "the ETag travels in the header, not the body")
			assert.Contains(t, body, "id", "the body is the resource itself, not a wrapper")
		})

		t.Run(name+"/GET without an ITX ETag sends no header", func(t *testing.T) {
			mux := newETagMux(&etagFake{})

			response := serveETagRequest(mux, http.MethodGet, path, "")

			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			assert.Empty(t, response.Header().Values("ETag"))
		})

		t.Run(name+"/PUT forwards If-Match", func(t *testing.T) {
			fake := &etagFake{}
			mux := newETagMux(fake)

			require.Equal(t, http.StatusOK, serveETagRequest(mux, http.MethodPut, path, "7").Code)
			require.Equal(t, http.StatusOK, serveETagRequest(mux, http.MethodPut, path, "").Code)

			assert.Equal(t, []string{"7", ""}, fake.ifMatch, "an absent header sends no precondition")
		})

		t.Run(name+"/PUT with a stale revision is 412", func(t *testing.T) {
			mux := newETagMux(&etagFake{updateErr: errs.NewPreconditionFailed("precondition failed: modified since it was read")})

			response := serveETagRequest(mux, http.MethodPut, path, "1")

			require.Equal(t, http.StatusPreconditionFailed, response.Code, response.Body.String())
			var body struct{ Message string }
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
			assert.Contains(t, body.Message, "modified since it was read")
		})
	}
}
