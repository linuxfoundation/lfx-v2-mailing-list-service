// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package errors

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPreconditionFailed(t *testing.T) {
	cause := errors.New("underlying")
	err := NewPreconditionFailed("stale revision", cause)

	assert.Equal(t, "stale revision: underlying", err.Error(), "the message includes the cause, like the other error types")
	assert.ErrorIs(t, err, cause, "the cause stays reachable")

	var precondition PreconditionFailed
	require.ErrorAs(t, error(err), &precondition)

	var conflict Conflict
	assert.False(t, errors.As(error(err), &conflict), "a failed precondition is not a conflict")
}
