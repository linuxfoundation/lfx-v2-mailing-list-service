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

// artifactRequest is what the fake ITX saw for an artifact write.
type artifactRequest struct {
	method string
	path   string
	body   string
}

func serveArtifactWrite(t *testing.T, status int, response string) (*itx, *artifactRequest) {
	t.Helper()
	seen := &artifactRequest{}
	client := newMailingListTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen.method, seen.path, seen.body = r.Method, r.URL.Path, string(body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	})
	return client, seen
}

const testArtifactID = "3f2b8c1e-5a4d-4e6f-9b7a-1c2d3e4f5a6b"

func TestITXUpdateArtifactName(t *testing.T) {
	ctx := context.Background()
	caller := &model.ArtifactUser{Username: "writer", Email: "writer@example.org"}

	t.Run("puts the name and the caller, and returns the artifact", func(t *testing.T) {
		client, seen := serveArtifactWrite(t, http.StatusOK, `{"artifact_id":"`+testArtifactID+`","group_id":12,"name":"Agenda","filename":"minutes.pdf"}`)

		got, err := client.UpdateArtifactName(ctx, "12", testArtifactID, "Agenda", caller)

		require.NoError(t, err)
		assert.Equal(t, http.MethodPut, seen.method)
		assert.Equal(t, "/v2/groupsio_subgroup/12/artifacts/"+testArtifactID+"", seen.path)
		assert.JSONEq(t, `{"name":"Agenda","last_modified_by":{"username":"writer","email":"writer@example.org"}}`, seen.body)
		assert.Equal(t, "Agenda", got.Name)
		assert.Equal(t, "minutes.pdf", got.Filename)
	})

	t.Run("leaves the caller out when it is unknown", func(t *testing.T) {
		client, seen := serveArtifactWrite(t, http.StatusOK, `{"artifact_id":"`+testArtifactID+`"}`)

		_, err := client.UpdateArtifactName(ctx, "12", testArtifactID, "Agenda", nil)

		require.NoError(t, err)
		assert.JSONEq(t, `{"name":"Agenda"}`, seen.body)
	})

	t.Run("a missing or deleted artifact is NotFound", func(t *testing.T) {
		client, _ := serveArtifactWrite(t, http.StatusNotFound, `{"code":"404","message":"artifact not found"}`)

		_, err := client.UpdateArtifactName(ctx, "12", testArtifactID, "Agenda", caller)

		var notFound errs.NotFound
		require.ErrorAs(t, err, &notFound)
	})

	t.Run("an invalid name is a Validation error", func(t *testing.T) {
		client, _ := serveArtifactWrite(t, http.StatusBadRequest, `{"code":"400","message":"name must not be blank"}`)

		_, err := client.UpdateArtifactName(ctx, "12", testArtifactID, " ", caller)

		var validation errs.Validation
		require.ErrorAs(t, err, &validation)
		assert.Contains(t, validation.Error(), "name must not be blank")
	})
}

func TestITXDeleteArtifact(t *testing.T) {
	ctx := context.Background()

	t.Run("deletes with the caller in the body", func(t *testing.T) {
		client, seen := serveArtifactWrite(t, http.StatusNoContent, ``)

		err := client.DeleteArtifact(ctx, "12", testArtifactID, &model.ArtifactUser{Username: "writer"})

		require.NoError(t, err)
		assert.Equal(t, http.MethodDelete, seen.method)
		assert.Equal(t, "/v2/groupsio_subgroup/12/artifacts/"+testArtifactID+"", seen.path)
		assert.JSONEq(t, `{"deleted_by":{"username":"writer"}}`, seen.body)
	})

	t.Run("sends an empty object when the caller is unknown", func(t *testing.T) {
		client, seen := serveArtifactWrite(t, http.StatusNoContent, ``)

		require.NoError(t, client.DeleteArtifact(ctx, "12", testArtifactID, nil))

		assert.JSONEq(t, `{}`, seen.body)
	})

	t.Run("a missing artifact is NotFound", func(t *testing.T) {
		client, _ := serveArtifactWrite(t, http.StatusNotFound, `{"code":"404","message":"artifact not found"}`)

		err := client.DeleteArtifact(ctx, "12", testArtifactID, nil)

		var notFound errs.NotFound
		require.ErrorAs(t, err, &notFound)
	})
}

func TestITXArtifactWritesRejectUnsafeIDs(t *testing.T) {
	ctx := context.Background()

	for name, ids := range map[string]struct{ subgroupID, artifactID string }{
		"artifact id of ..":            {"12", ".."},
		"artifact id of .":             {"12", "."},
		"artifact id with a slash":     {"12", "../" + testArtifactID},
		"artifact id percent-encoded":  {"12", "%2e%2e"},
		"artifact id that is not UUID": {"12", "art-1"},
		"empty artifact id":            {"12", ""},
		"subgroup id of ..":            {"..", testArtifactID},
		"subgroup id with a slash":     {"12/13", testArtifactID},
		"empty subgroup id":            {"", testArtifactID},
	} {
		t.Run("update rejects "+name, func(t *testing.T) {
			client, seen := serveArtifactWrite(t, http.StatusOK, `{}`)

			_, err := client.UpdateArtifactName(ctx, ids.subgroupID, ids.artifactID, "Agenda", nil)

			var validation errs.Validation
			require.ErrorAs(t, err, &validation)
			assert.Empty(t, seen.method, "no request may reach ITX")
		})
		t.Run("delete rejects "+name, func(t *testing.T) {
			client, seen := serveArtifactWrite(t, http.StatusNoContent, ``)

			err := client.DeleteArtifact(ctx, ids.subgroupID, ids.artifactID, nil)

			var validation errs.Validation
			require.ErrorAs(t, err, &validation)
			assert.Empty(t, seen.method, "no request may reach ITX")
		})
	}

	t.Run("a UUID subgroup id is accepted", func(t *testing.T) {
		client, seen := serveArtifactWrite(t, http.StatusNoContent, ``)

		require.NoError(t, client.DeleteArtifact(ctx, "0b9d6c1e-7a3f-4c2b-8e5d-9a1f2b3c4d5e", testArtifactID, nil))

		assert.Equal(t, "/v2/groupsio_subgroup/0b9d6c1e-7a3f-4c2b-8e5d-9a1f2b3c4d5e/artifacts/"+testArtifactID, seen.path)
	})
}
