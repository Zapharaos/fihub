package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Zapharaos/fihub-backend/internal/mail"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/go-at/webhook"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// DigestHour is the hour (UTC) at which the daily and weekly (Monday) digests are sent
const DigestHour = 8

// DefaultUsername is the display name of the chat messages when the channel sets none
const DefaultUsername = "Fihub"

// eventTitles are the English titles of the events (the in-app client translates them on its own)
var eventTitles = map[string]string{
	models.NotificationLoginNewDevice:        "New device login",
	models.NotificationPasswordChange:        "Password changed",
	models.NotificationBrokerLinked:          "Broker linked",
	models.NotificationMCPTokenNew:           "MCP token created",
	models.NotificationSyncCompleted:         "Synchronization completed",
	models.NotificationSyncFailed:            "Synchronization failed",
	models.NotificationPriceProviderDown:     "Price provider down",
	models.NotificationAlertStrongMove:       "Strong price move",
	models.NotificationAlertSyncBroken:       "Synchronization broken",
	models.NotificationAlertMissingPrice:     "Missing price",
	models.NotificationAlertSplit:            "Share split to record",
	models.NotificationAlertConsentExpiring:  "Consent expiring",
	models.NotificationBankConsentExpiring:   "Bank consent expiring",
	models.NotificationBankConsentExpired:    "Bank consent expired",
	models.NotificationAnalysisCritical:      "Critical analysis signal",
	models.NotificationTwoFactorEnabled:      "Two-factor authentication enabled",
	models.NotificationTwoFactorDisabled:     "Two-factor authentication disabled",
	models.NotificationTwoFactorRecoveryUsed: "Recovery code used",
	models.NotificationEmailChanged:          "Email address changed",
	models.NotificationRecapDaily:            "Daily portfolio recap",
	models.NotificationRecapWeekly:           "Weekly portfolio recap",
	models.NotificationRecapMonthly:          "Monthly portfolio recap",
	models.NotificationRecapYearly:           "Yearly portfolio recap",
}

// Resolve returns, per channel, the rule applying to an event: the most specific rule wins
// (event > category > global). Channels whose winning rule is disabled, or without rule, are absent.
// Recaps are opt-in per channel: only their event rules apply.
func Resolve(rules []models.NotificationRule, eventType string) map[uuid.UUID]models.NotificationRule {
	category := models.NotificationCategory(eventType)
	rank := func(r models.NotificationRule) int {
		switch {
		case r.ScopeKind == models.ScopeEvent && r.ScopeKey == eventType:
			return 3
		case category == models.NotificationCategoryRecaps:
			return 0
		case r.ScopeKind == models.ScopeCategory && category != "" && r.ScopeKey == category:
			return 2
		case r.ScopeKind == models.ScopeGlobal:
			return 1
		}
		return 0
	}
	best := map[uuid.UUID]models.NotificationRule{}
	for _, r := range rules {
		if rank(r) > 0 && rank(r) > rank(best[r.ChannelID]) {
			best[r.ChannelID] = r
		}
	}
	for id, r := range best {
		if !r.Enabled {
			delete(best, id)
		}
	}
	return best
}

// NextDue returns when a delivery of the frequency is due: now (instant), the next DigestHour (daily),
// or the next Monday at DigestHour (weekly).
func NextDue(frequency string, now time.Time) time.Time {
	now = now.UTC()
	if frequency != models.FrequencyDaily && frequency != models.FrequencyWeekly {
		return now
	}
	due := time.Date(now.Year(), now.Month(), now.Day(), DigestHour, 0, 0, 0, time.UTC)
	if !due.After(now) {
		due = due.AddDate(0, 0, 1)
	}
	if frequency == models.FrequencyWeekly {
		due = due.AddDate(0, 0, (int(time.Monday)-int(due.Weekday())+7)%7)
	}
	return due
}

// route queues the external deliveries of an event (best effort, the sync worker sends them)
func route(repository Repository, userID uuid.UUID, notificationType string, data any, now time.Time) {
	rules, err := repository.ListRules(userID)
	if err != nil {
		zap.L().Error("Cannot load notification rules", zap.Error(err))
		return
	}
	resolved := Resolve(rules, notificationType)
	if len(resolved) == 0 {
		return
	}
	if data == nil {
		data = map[string]any{}
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	for channelID, rule := range resolved {
		item := QueuedNotification{UserID: userID, ChannelID: channelID, Type: notificationType, Data: payload,
			Frequency: rule.Frequency, DueAt: NextDue(rule.Frequency, now), CreatedAt: now}
		if err := repository.Enqueue(item); err != nil {
			zap.L().Error("Cannot queue notification", zap.String("type", notificationType), zap.Error(err))
		}
	}
}

// Render returns the plain English title and line of an event
func Render(notificationType string, data json.RawMessage) (string, string) {
	title := eventTitles[notificationType]
	if title == "" {
		title = strings.ReplaceAll(notificationType, "_", " ")
	}
	var fields map[string]any
	_ = json.Unmarshal(data, &fields)
	// events carrying a ready-made English summary (recaps) are sent as is
	if summary, ok := fields["summary"].(string); ok && summary != "" {
		if link, ok := fields["url"].(string); ok && link != "" {
			summary += "\nDetails: " + link
		}
		return title, summary
	}
	if line := describe(notificationType, fields); line != "" {
		return title, line
	}
	keys := make([]string, 0, len(fields))
	for k, v := range fields {
		switch v.(type) {
		case string, float64, bool:
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s: %v", strings.ReplaceAll(k, "_", " "), fields[k]))
	}
	line := strings.Join(parts, ", ")
	if len(line) > 300 {
		line = line[:300] + "..."
	}
	return title, line
}

// eventLines are the English lines of the events, {key} being replaced by the data field
var eventLines = map[string]string{
	models.NotificationAlertSplit:            "{name} ({symbol}) split {ratio} on {date} and {account_name} held {held}. If your broker applied it, add a Split transaction of {quantity} shares.",
	models.NotificationLoginNewDevice:        "Sign-in from a new device ({user_agent}, IP {ip_address}). If this was not you, change your password.",
	models.NotificationPasswordChange:        "Your password was changed. If this was not you, reset it now.",
	models.NotificationBrokerLinked:          "The broker {broker_name} was linked to your account.",
	models.NotificationMCPTokenNew:           "The MCP token \"{name}\" was created.",
	models.NotificationTwoFactorEnabled:      "Two-factor authentication is now enabled on your account.",
	models.NotificationTwoFactorDisabled:     "Two-factor authentication was disabled on your account.",
	models.NotificationTwoFactorRecoveryUsed: "A recovery code was used to sign in. Generate new codes if this was not you.",
	models.NotificationEmailChanged:          "Your email address was changed from {old_email} to {new_email}.",
	models.NotificationSyncCompleted:         "{imported} new transaction(s) were imported into \"{account_name}\".",
	models.NotificationSyncFailed:            "The synchronization of \"{account_name}\" failed.",
	models.NotificationPriceProviderDown:     "{provider} has not answered since {since}: the prices are no longer updated.",
	models.NotificationAlertSyncBroken:       "The synchronization of \"{account_name}\" failed {failures} time(s) in a row.",
	models.NotificationAlertMissingPrice:     "No recent price for {name} ({symbol}) since {last_close}.",
	models.NotificationAlertConsentExpiring:  "The consent of \"{account_name}\" expires on {expires_at}.",
	models.NotificationBankConsentExpiring:   "The consent of {bankName} expires in {daysLeft} day(s) ({validUntil}). Reconnect to keep synchronizing.",
	models.NotificationBankConsentExpired:    "The consent of {bankName} expired on {validUntil}. Reconnect to resume synchronizing.",
}

// signalLines are the English lines of the analysis signals (ratios are rendered as percentages)
var signalLines = map[string]string{
	"deep_drawdown":    "{name} ({symbol}) is down {drawdown} from its high (threshold {threshold}).",
	"overweight":       "{name} ({symbol}) weighs {weight} of your portfolio (threshold {threshold}).",
	"underperformance": "{name} ({symbol}) trails {benchmark} by {excess_12m} over 12 months.",
	"outperformance":   "{name} ({symbol}) beats {benchmark} by {excess_12m} over 12 months.",
	"duplicate":        "{symbol_a} and {symbol_b} move almost identically (correlation {correlation}).",
	"idle_cash":        "{ratio} of your portfolio is idle cash (threshold {threshold}).",
	"target_drift":     "{key} drifts from its target by {drift} (target {target}, actual {actual}).",
	"stale_price":      "No recent price for {name} ({symbol}) since {last_price_date}.",
	"trim_candidate":   "{name} ({symbol}) is overweight after a strong run: profit taking could be considered.",
}

// ratioKeys are the signal params holding a ratio (0.25 = 25 %)
var ratioKeys = map[string]bool{"drawdown": true, "weight": true, "threshold": true, "excess_12m": true,
	"ratio": true, "drift": true, "target": true, "actual": true}

// describe returns the English line of an event, "" when it has no template
func describe(notificationType string, fields map[string]any) string {
	switch notificationType {
	case models.NotificationAlertStrongMove:
		if fields["target"] == "asset" {
			return fill("{name} ({symbol}) moved by {change_percent} % on {date} (threshold {threshold} %).", fields)
		}
		return fill("Your portfolio moved by {change_percent} % on {date} (threshold {threshold} %).", fields)
	case models.NotificationAnalysisCritical:
		params, _ := fields["params"].(map[string]any)
		rule, _ := fields["rule"].(string)
		tmpl := signalLines[rule]
		if tmpl == "" {
			tmpl = strings.ReplaceAll(rule, "_", " ") + " ({symbol})."
		}
		merged := map[string]any{"date": fields["date"]}
		for k, v := range params {
			if f, ok := v.(float64); ok && ratioKeys[k] {
				v = fmt.Sprintf("%.1f %%", f*100)
			} else if ok {
				v = fmt.Sprintf("%.2f", f)
			}
			merged[k] = v
		}
		if merged["name"] == nil || merged["name"] == "" {
			merged["name"] = merged["symbol"]
		}
		line := "Critical: " + fill(tmpl, merged)
		if app := AppURL(); app != "" {
			line += "\nDetails: " + app + "/dashboard/analysis/signals"
		}
		return line
	}
	if tmpl, ok := eventLines[notificationType]; ok {
		return fill(tmpl, fields)
	}
	return ""
}

// fill replaces the {key} placeholders by the fields ("?" when missing)
func fill(tmpl string, fields map[string]any) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(tmpl, '{')
		j := strings.IndexByte(tmpl[i+1:], '}')
		if i < 0 || j < 0 {
			return b.String() + tmpl
		}
		v, ok := fields[tmpl[i+1:i+1+j]]
		value := fmt.Sprint(v)
		if !ok || v == nil || value == "" {
			value = "?"
		}
		b.WriteString(tmpl[:i] + value)
		tmpl = tmpl[i+2+j:]
	}
}

// MaskURL hides the secret part of a webhook url (scheme, host and the last 4 characters are kept)
func MaskURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "****"
	}
	tail := raw
	if len(tail) > 4 {
		tail = tail[len(tail)-4:]
	}
	return u.Scheme + "://" + u.Host + "/****" + tail
}

// AppURL is the public url of the UI (PUBLIC_URL, else the first CORS origin), "" when unknown
func AppURL() string {
	origin := strings.TrimSpace(viper.GetString("PUBLIC_URL"))
	if origin == "" {
		origin = strings.TrimSpace(strings.Split(viper.GetString("CORS_ALLOWED_ORIGIN"), ",")[0])
	}
	if origin == "*" {
		return ""
	}
	return strings.TrimRight(origin, "/")
}

// IconURL is the default avatar / icon of the chat messages: the Fihub icon of the UI
func IconURL() string {
	if origin := AppURL(); origin != "" {
		return origin + "/icons/icon-192.png"
	}
	return ""
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// discordUsername returns the display name of a Discord message: the default one when Discord would refuse the
// name, and the whole message with it (over 80 characters, or containing "discord" or "clyde")
func discordUsername(name string) string {
	lower := strings.ToLower(name)
	if utf8.RuneCountInString(name) > 80 || strings.Contains(lower, "discord") || strings.Contains(lower, "clyde") {
		return DefaultUsername
	}
	return orDefault(name, DefaultUsername)
}

// webhookPayload is the JSON body of the generic webhooks
type webhookPayload struct {
	Type      string    `json:"type"`
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	Data      any       `json:"data"`
	CreatedAt time.Time `json:"created_at"`
	Username  string    `json:"username,omitempty"`
	IconURL   string    `json:"icon_url,omitempty"`
}

// deliver sends a message to a channel (payload is the generic webhook body)
func deliver(ctx context.Context, repository Repository, channel models.NotificationChannel, payload webhookPayload) error {
	message := webhook.Message{Title: payload.Title, Text: orDefault(payload.Text, payload.Title)}
	var notifier webhook.Notifier
	switch channel.Type {
	case models.ChannelEmail:
		email, err := repository.UserEmail(channel.UserID)
		if err != nil {
			return err
		}
		htmlContent := "<p><strong>" + html.EscapeString(payload.Title) + "</strong></p><p>" +
			strings.ReplaceAll(html.EscapeString(payload.Text), "\n", "<br>") + "</p>"
		return mail.SendNotification(email, "Fihub: "+payload.Title, payload.Title+"\n\n"+payload.Text, htmlContent)
	case models.ChannelDiscord:
		d, err := webhook.NewDiscord(channel.URL)
		if err != nil {
			return err
		}
		notifier = d.WithUsername(discordUsername(channel.Username)).WithAvatarURL(orDefault(channel.AvatarURL, IconURL()))
	case models.ChannelSlack:
		s, err := webhook.NewSlack(channel.URL)
		if err != nil {
			return err
		}
		notifier = s.WithUsername(orDefault(channel.Username, DefaultUsername)).WithIconURL(orDefault(channel.IconURL, IconURL()))
	case models.ChannelWebhook:
		payload.Username, payload.IconURL = orDefault(channel.Username, DefaultUsername), orDefault(channel.IconURL, IconURL())
		n, err := webhook.NewGeneric(channel.URL, func(webhook.Message) any { return payload })
		if err != nil {
			return err
		}
		notifier = n
	default:
		return models.ErrNotificationChannelInvalid
	}
	return notifier.Notify(ctx, message)
}

// SendTest sends a test message to a channel
func SendTest(ctx context.Context, repository Repository, channel models.NotificationChannel) error {
	return deliver(ctx, repository, channel, webhookPayload{Type: "test", Title: "Fihub test notification",
		Text: "This channel is correctly configured.", Data: map[string]any{}, CreatedAt: time.Now().UTC()})
}

// FlushDue sends the due deliveries, one message per channel (best effort: failures are logged and dropped)
func FlushDue(ctx context.Context, now time.Time) {
	repository := R()
	if repository == nil {
		return
	}
	items, err := repository.PopDue(now)
	if err != nil {
		zap.L().Error("Cannot read the notification queue", zap.Error(err))
		return
	}
	groups := map[uuid.UUID][]QueuedNotification{}
	for _, item := range items {
		groups[item.ChannelID] = append(groups[item.ChannelID], item)
	}
	for channelID, group := range groups {
		channel, err := repository.GetChannel(group[0].UserID, channelID)
		if err != nil || !channel.Enabled {
			continue
		}
		if err := deliver(ctx, repository, channel, digestPayload(group, now)); err != nil {
			zap.L().Warn("Notification delivery failed", zap.String("channel_type", channel.Type), zap.Error(err))
		}
	}
}

// digestPayload builds the message of a group of deliveries (one event, or a digest)
func digestPayload(group []QueuedNotification, now time.Time) webhookPayload {
	if len(group) == 1 {
		title, line := Render(group[0].Type, group[0].Data)
		return webhookPayload{Type: group[0].Type, Title: title, Text: line, Data: group[0].Data, CreatedAt: group[0].CreatedAt}
	}
	lines := make([]string, 0, len(group))
	events := make([]map[string]any, 0, len(group))
	for _, item := range group {
		title, line := Render(item.Type, item.Data)
		if line != "" {
			title += ": " + line
		}
		lines = append(lines, "- "+title+" ("+item.CreatedAt.UTC().Format("2006-01-02 15:04")+" UTC)")
		events = append(events, map[string]any{"type": item.Type, "data": item.Data, "created_at": item.CreatedAt})
	}
	text := strings.Join(lines, "\n")
	if len(text) > 1800 { // Discord rejects messages over 2000 characters
		text = text[:1800] + "\n..."
	}
	return webhookPayload{Type: "digest", Title: fmt.Sprintf("Fihub digest: %d notifications", len(group)), Text: text,
		Data: events, CreatedAt: now}
}

// ErrChannelURLRequired is returned when a chat or webhook channel has no url
var ErrChannelURLRequired = errors.New("notification-channel-url-required")
