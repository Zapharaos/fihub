package pdf

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFromHTML(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	content, err := FromHTML(ctx, []byte("<!DOCTYPE html><title>Report</title><h1>é</h1>"))
	if errors.Is(err, ErrUnavailable) {
		t.Skip("no PDF engine")
	}
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(content, []byte("%PDF-")))
}
