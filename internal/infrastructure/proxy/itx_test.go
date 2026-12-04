// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package proxy

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	errs "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestITXMapHTTPErrorPreconditionFailed(t *testing.T) {
	err := (&itx{}).mapHTTPError(http.StatusPreconditionFailed, []byte("modified"))

	var precondition errs.PreconditionFailed
	require.ErrorAs(t, err, &precondition)
	assert.Contains(t, precondition.Error(), "modified")
}

func TestWriteHeaders(t *testing.T) {
	assert.Equal(t, map[string]string{"Content-Type": "application/json"}, writeHeaders(""))
	assert.Equal(t, map[string]string{"Content-Type": "application/json", "If-Match": "5"}, writeHeaders("5"))
}

// etagResource is one resource the proxy can read an ETag for and update with If-Match.
type etagResource struct {
	name  string
	path  string
	get   func(*itx) (string, error) // returns the ETag the proxy read
	apply func(*itx, string) error   // updates the resource with the given If-Match
}

func etagResources() []etagResource {
	ctx := context.Background()
	return []etagResource{
		{
			name: "service", path: "/v2/groupsio_service/svc",
			get: func(c *itx) (string, error) {
				svc, err := c.GetService(ctx, "svc")
				if err != nil {
					return "", err
				}
				return svc.ETag, nil
			},
			apply: func(c *itx, ifMatch string) error {
				_, err := c.UpdateService(ctx, "svc", &model.GroupsIOService{IfMatch: ifMatch})
				return err
			},
		},
		{
			name: "mailing list", path: "/v2/groupsio_subgroup/list",
			get: func(c *itx) (string, error) {
				ml, err := c.GetMailingList(ctx, "list")
				if err != nil {
					return "", err
				}
				return ml.ETag, nil
			},
			apply: func(c *itx, ifMatch string) error {
				_, err := c.UpdateMailingList(ctx, "list", &model.GroupsIOMailingList{IfMatch: ifMatch})
				return err
			},
		},
		{
			name: "member", path: "/v2/groupsio_subgroup/list/members/9",
			get: func(c *itx) (string, error) {
				member, err := c.GetMember(ctx, "list", "9")
				if err != nil {
					return "", err
				}
				return member.ETag, nil
			},
			apply: func(c *itx, ifMatch string) error {
				_, err := c.UpdateMember(ctx, "list", "9", &model.GrpsIOMember{IfMatch: ifMatch})
				return err
			},
		},
	}
}

func TestITXReadsETag(t *testing.T) {
	for _, resource := range etagResources() {
		t.Run(resource.name+"/returns ITX's ETag header", func(t *testing.T) {
			client := newMailingListTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, resource.path, r.URL.Path)
				w.Header().Set("ETag", "7")
				_, _ = w.Write([]byte(`{}`))
			})

			etag, err := resource.get(client)

			require.NoError(t, err)
			assert.Equal(t, "7", etag)
		})

		t.Run(resource.name+"/no header leaves it empty", func(t *testing.T) {
			client := newMailingListTestProxy(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })

			etag, err := resource.get(client)

			require.NoError(t, err)
			assert.Empty(t, etag)
		})
	}
}

// putRequest is what the fake ITX saw for a PUT.
type putRequest struct {
	ifMatch []string // the values of the If-Match header; nil when the header was not sent
	body    string
}

func TestITXUpdateSendsIfMatch(t *testing.T) {
	for _, resource := range etagResources() {
		serve := func(t *testing.T, status int) (*itx, *putRequest) {
			put := &putRequest{}
			client := newMailingListTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPut {
					_, _ = w.Write([]byte(`{}`))
					return
				}
				body, _ := io.ReadAll(r.Body)
				put.ifMatch, put.body = r.Header.Values("If-Match"), string(body)
				w.WriteHeader(status)
				if status == http.StatusPreconditionFailed {
					_, _ = w.Write([]byte(`{"code":"412","message":"modified since it was read"}`))
				}
			})
			return client, put
		}

		t.Run(resource.name+"/sends the header, outside the body, when set", func(t *testing.T) {
			client, put := serve(t, http.StatusNoContent)

			require.NoError(t, resource.apply(client, "5"))

			assert.Equal(t, []string{"5"}, put.ifMatch)
			assert.False(t, strings.Contains(strings.ToLower(put.body), "match"), "If-Match must not leak into the JSON body: %s", put.body)
		})

		t.Run(resource.name+"/omits the header when empty", func(t *testing.T) {
			client, put := serve(t, http.StatusNoContent)

			require.NoError(t, resource.apply(client, ""))

			assert.Nil(t, put.ifMatch)
		})

		t.Run(resource.name+"/a stale revision is a PreconditionFailed error", func(t *testing.T) {
			client, _ := serve(t, http.StatusPreconditionFailed)

			err := resource.apply(client, "1")

			var precondition errs.PreconditionFailed
			require.ErrorAs(t, err, &precondition)
			assert.Contains(t, precondition.Error(), "modified since it was read")
		})
	}
}
