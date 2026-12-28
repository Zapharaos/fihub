package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSafely(t *testing.T) {
	ran := false
	assert.NotPanics(t, func() {
		Safely("broken", func() { panic("boom") })
		Safely("next", func() { ran = true })
	})
	assert.True(t, ran)
}
