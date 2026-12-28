package models

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeSpendingIcon(t *testing.T) {
	image := func(mime, data string) string {
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString([]byte(data))
	}
	png := "\x89PNG\x0D\x0A\x1A\x0A"
	for _, icon := range []string{"", image("image/png", png), image("image/jpeg", "\xFF\xD8\xFF"), "🐾", "🍽️", "👨‍👩‍👧‍👦"} {
		got, err := NormalizeSpendingIcon(" " + icon + " ")
		assert.NoError(t, err, icon)
		assert.Equal(t, icon, got)
	}
	for _, icon := range []string{"a", "é", "<b>", "🐾 🐾", "\xff", "🐾🐾🐾🐾🐾🐾🐾🐾🐾🐾🐾",
		image("image/svg+xml", "<svg onload=alert(1)>"), image("image/png", "<html>"), image("image/png", png+strings.Repeat("x", SpendingImageMaxBytes)),
		"data:image/png,x", image("image/png", png) + "\" onerror=\"x"} {
		_, err := NormalizeSpendingIcon(icon)
		assert.ErrorIs(t, err, ErrSpendingIconInvalid, icon)
	}
}

func TestParseSpendingBudget(t *testing.T) {
	for value, want := range map[string]string{"250": "250", " 99.999 ": "100", "0.01": "0.01"} {
		got, err := ParseSpendingBudget(value)
		assert.NoError(t, err, value)
		assert.Equal(t, want, got.Decimal.String())
	}
	got, err := ParseSpendingBudget("")
	assert.NoError(t, err)
	assert.False(t, got.Valid)
	for _, value := range []string{"0", "0.001", "-5", "abc", "1e9", "1e999999999", "1000000001"} {
		_, err = ParseSpendingBudget(value)
		assert.ErrorIs(t, err, ErrSpendingBudgetInvalid, value)
	}
}
