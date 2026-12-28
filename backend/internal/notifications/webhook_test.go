package notifications

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func TestIsPublicAddress(t *testing.T) {
	for _, addr := range []string{"8.8.8.8", "162.159.128.233", "2606:4700::6810:84e5", "::ffff:8.8.8.8"} {
		assert.True(t, isPublicAddress(netip.MustParseAddr(addr)), addr)
	}
	for _, addr := range []string{"127.0.0.1", "10.0.0.1", "172.17.0.1", "192.168.1.1", "169.254.169.254", "0.0.0.0", "100.64.0.1",
		"255.255.255.255", "224.0.0.1", "::1", "::", "fe80::1", "fc00::1", "ff02::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1",
		"64:ff9b::7f00:1", "2002:7f00:1::", "fe80::1%eth0"} {
		assert.False(t, isPublicAddress(netip.MustParseAddr(addr)), addr)
	}
}

func TestPostWebhook_PrivateNetwork(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer server.Close()

	assert.ErrorIs(t, postWebhook(context.Background(), server.URL, "x"), ErrPrivateAddress)
	assert.Zero(t, calls)

	viper.Set("NOTIFICATION_ALLOW_PRIVATE_WEBHOOKS", true)
	t.Cleanup(func() { viper.Set("NOTIFICATION_ALLOW_PRIVATE_WEBHOOKS", nil) })
	assert.NoError(t, postWebhook(context.Background(), server.URL, "x"))
	assert.Equal(t, 1, calls)
}
