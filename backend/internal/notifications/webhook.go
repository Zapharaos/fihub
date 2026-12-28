package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"

	"github.com/spf13/viper"
)

const webhookTimeout = 10 * time.Second

// ErrPrivateAddress is returned when a webhook leads to the network of the server
var ErrPrivateAddress = errors.New("webhook: private or reserved address")

// reservedPrefixes are the ranges that are not covered by the methods of netip.Addr: shared (carrier-grade NAT),
// protocol, benchmark and future use addresses, and the IPv6 ranges that embed an IPv4 address
var reservedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
}

// isPublicAddress reports whether an address is on the internet
func isPublicAddress(addr netip.Addr) bool {
	addr = addr.Unmap().WithZone("")
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for _, prefix := range reservedPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

// refusePrivateAddress runs on the resolved address of each connection, so that neither a DNS answer nor a redirect
// gets around it
func refusePrivateAddress(_, address string, _ syscall.RawConn) error {
	addr, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if !isPublicAddress(addr.Addr()) {
		return ErrPrivateAddress
	}
	return nil
}

// The urls come from the users: by default they only reach the internet, never the network of the server.
// No proxy here, the check would see the address of the proxy.
var (
	publicWebhookClient = &http.Client{Timeout: webhookTimeout, Transport: &http.Transport{
		DialContext:         (&net.Dialer{Timeout: webhookTimeout, Control: refusePrivateAddress}).DialContext,
		TLSHandshakeTimeout: webhookTimeout,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        10,
		IdleConnTimeout:     time.Minute,
	}}
	anyWebhookClient = &http.Client{Timeout: webhookTimeout}
)

// webhookClient returns the client of the webhooks (NOTIFICATION_ALLOW_PRIVATE_WEBHOOKS opens the private network)
func webhookClient() *http.Client {
	if viper.GetBool("NOTIFICATION_ALLOW_PRIVATE_WEBHOOKS") {
		return anyWebhookClient
	}
	return publicWebhookClient
}

// postWebhook sends a JSON body to a webhook. The errors never hold the url: it is a secret.
func postWebhook(ctx context.Context, webhookURL string, body any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("webhook: encode payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(payload))
	if err != nil {
		return errors.New("webhook: invalid url")
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := webhookClient().Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("webhook: send: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("webhook: unexpected status %d", res.StatusCode)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)) // drained so that the connection is reused
	return nil
}

// discordPayload and slackPayload are the bodies of the chat messages
type discordPayload struct {
	Content   string `json:"content"`
	Username  string `json:"username,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

type slackPayload struct {
	Text     string `json:"text"`
	Username string `json:"username,omitempty"`
	IconURL  string `json:"icon_url,omitempty"`
}

// chatText is a title in bold (between the marks of the chat) above a text
func chatText(title, text, bold string) string {
	if title == "" {
		return text
	}
	return bold + title + bold + "\n" + text
}
