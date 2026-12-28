package notifications_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/notifications"
	"github.com/Zapharaos/fihub-backend/test/mocks"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

// TestResolve tests the precedence of the rules: event > category > global, disabled wins when most specific
func TestResolve(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	rules := []models.NotificationRule{
		{ScopeKind: models.ScopeGlobal, ChannelID: a, Enabled: true, Frequency: models.FrequencyDaily},
		{ScopeKind: models.ScopeCategory, ScopeKey: models.NotificationCategorySync, ChannelID: a, Enabled: true, Frequency: models.FrequencyInstant},
		{ScopeKind: models.ScopeEvent, ScopeKey: models.NotificationSyncFailed, ChannelID: a, Enabled: true, Frequency: models.FrequencyWeekly},
		{ScopeKind: models.ScopeGlobal, ChannelID: b, Enabled: true, Frequency: models.FrequencyInstant},
		{ScopeKind: models.ScopeCategory, ScopeKey: models.NotificationCategorySync, ChannelID: b, Enabled: false, Frequency: models.FrequencyInstant},
		{ScopeKind: models.ScopeEvent, ScopeKey: models.NotificationLoginNewDevice, ChannelID: c, Enabled: true, Frequency: models.FrequencyInstant},
	}

	failed := notifications.Resolve(rules, models.NotificationSyncFailed)
	assert.Equal(t, models.FrequencyWeekly, failed[a].Frequency) // event rule
	assert.NotContains(t, failed, b)                             // category disables the global rule
	assert.NotContains(t, failed, c)                             // no rule: disabled

	completed := notifications.Resolve(rules, models.NotificationSyncCompleted)
	assert.Equal(t, models.FrequencyInstant, completed[a].Frequency) // category rule

	analysis := notifications.Resolve(rules, models.NotificationAnalysisCritical)
	assert.Equal(t, models.FrequencyDaily, analysis[a].Frequency) // global rule
	assert.Contains(t, analysis, b)
	assert.Len(t, notifications.Resolve(rules, models.NotificationLoginNewDevice), 3)
	assert.Empty(t, notifications.Resolve(nil, models.NotificationSyncFailed))

	// recaps ignore the global and category rules: only a channel linked to the recap gets it
	rules = append(rules, models.NotificationRule{ScopeKind: models.ScopeEvent, ScopeKey: models.NotificationRecapWeekly, ChannelID: c, Enabled: true, Frequency: models.FrequencyInstant})
	weekly := notifications.Resolve(rules, models.NotificationRecapWeekly)
	assert.Len(t, weekly, 1)
	assert.Contains(t, weekly, c)
	assert.Empty(t, notifications.Resolve(rules, models.NotificationRecapDaily))
}

// TestNextDue tests the due time of the deliveries
func TestNextDue(t *testing.T) {
	wednesdayEarly := time.Date(2026, 12, 16, 6, 30, 0, 0, time.UTC)
	wednesdayLate := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	mondayEarly := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	mondayAtHour := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)

	assert.Equal(t, wednesdayLate, notifications.NextDue(models.FrequencyInstant, wednesdayLate))
	assert.Equal(t, time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC), notifications.NextDue(models.FrequencyDaily, wednesdayEarly))
	assert.Equal(t, time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC), notifications.NextDue(models.FrequencyDaily, wednesdayLate))
	assert.Equal(t, time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC), notifications.NextDue(models.FrequencyWeekly, wednesdayLate))
	assert.Equal(t, mondayAtHour, notifications.NextDue(models.FrequencyWeekly, mondayEarly))
	assert.Equal(t, time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC), notifications.NextDue(models.FrequencyWeekly, mondayAtHour))
}

// TestNotifyQueues tests that Notify queues the resolved deliveries after the in-app notification
func TestNotifyQueues(t *testing.T) {
	userID, channelID := uuid.New(), uuid.New()
	ctrl := gomock.NewController(t)
	repository := mocks.NewNotificationRepository(ctrl)
	t.Cleanup(notifications.ReplaceGlobals(repository))

	repository.EXPECT().Create(userID, models.NotificationSyncFailed, nil).Return(nil)
	repository.EXPECT().ListRules(userID).Return([]models.NotificationRule{
		{ScopeKind: models.ScopeGlobal, ChannelID: channelID, Enabled: true, Frequency: models.FrequencyDaily}}, nil)
	repository.EXPECT().Enqueue(gomock.Any()).DoAndReturn(func(item notifications.QueuedNotification) error {
		assert.Equal(t, channelID, item.ChannelID)
		assert.Equal(t, models.FrequencyDaily, item.Frequency)
		assert.Equal(t, notifications.DigestHour, item.DueAt.Hour())
		assert.JSONEq(t, `{}`, string(item.Data))
		return nil
	})
	notifications.Notify(userID, models.NotificationSyncFailed, nil)
}

// TestRenderAndMask tests the text rendering and the url masking
func TestRenderAndMask(t *testing.T) {
	title, line := notifications.Render(models.NotificationSyncFailed, json.RawMessage(`{"account_name":"Binance","error_code":"auth","nested":{"x":1}}`))
	assert.Equal(t, "Synchronization failed", title)
	assert.Equal(t, `The synchronization of "Binance" failed.`, line)

	_, line = notifications.Render(models.NotificationRecapDaily, json.RawMessage(`{"summary":"Portfolio up.","url":"https://app/dashboard?period=1D"}`))
	assert.Equal(t, "Portfolio up.\nDetails: https://app/dashboard?period=1D", line)

	masked := notifications.MaskURL("https://discord.com/api/webhooks/123/secret-token")
	assert.Equal(t, "https://discord.com/****oken", masked)
	assert.NotContains(t, masked, "secret")
	assert.Equal(t, "", notifications.MaskURL(""))
}

func TestRenderReadableLines(t *testing.T) {
	_, line := notifications.Render(models.NotificationAnalysisCritical, []byte(`{"rule":"deep_drawdown","severity":"critical",
		"title_key":"x","date":"2026-12-16","params":{"symbol":"AIR.PA","name":"Airbus","drawdown":-0.423,"threshold":0.2}}`))
	assert.Contains(t, line, "Airbus (AIR.PA) is down -42.3 % from its high (threshold 20.0 %).")
	_, line = notifications.Render(models.NotificationAlertStrongMove, []byte(`{"target":"asset","symbol":"AIR.PA","name":"Airbus","change_percent":"-6.1","threshold":"5","date":"2026-12-16"}`))
	assert.Equal(t, "Airbus (AIR.PA) moved by -6.1 % on 2026-12-16 (threshold 5 %).", line)
	_, line = notifications.Render(models.NotificationSyncFailed, []byte(`{}`))
	assert.Equal(t, `The synchronization of "?" failed.`, line)
}

func TestSendTestDiscordUsername(t *testing.T) {
	viper.Set("NOTIFICATION_ALLOW_PRIVATE_WEBHOOKS", true) // the test server is local
	t.Cleanup(func() { viper.Set("NOTIFICATION_ALLOW_PRIVATE_WEBHOOKS", nil) })
	var body struct {
		Username string `json:"username"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	for name, want := range map[string]string{
		"": "Fihub", "Mon patrimoine": "Mon patrimoine",
		"Fihub Discord": "Fihub", "clyde": "Fihub", strings.Repeat("é", 80): strings.Repeat("é", 80), strings.Repeat("a", 81): "Fihub",
	} {
		channel := models.NotificationChannel{Type: models.ChannelDiscord, URL: server.URL, Username: name}
		assert.NoError(t, notifications.SendTest(context.Background(), nil, channel))
		assert.Equal(t, want, body.Username, name)
	}
}
