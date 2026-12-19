package services

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

func TestJobIDFromResponse(t *testing.T) {
	cases := []struct {
		name string
		r    notifications.NotificationResponse
		want int64
	}{
		{"user info float", notifications.NotificationResponse{UserInfo: map[string]interface{}{"jobId": float64(42)}}, 42},
		{"user info string", notifications.NotificationResponse{UserInfo: map[string]interface{}{"jobId": "7"}}, 7},
		{"remind key fallback", notifications.NotificationResponse{ID: "remind:interview:15:2026-03-10T12:00:00Z:1 saat"}, 15},
		{"followup key fallback", notifications.NotificationResponse{ID: "followup:9:2026-03-01T00:00:00Z:7"}, 9},
		{"test notification", notifications.NotificationResponse{ID: "remind:test:123"}, 0},
		{"other", notifications.NotificationResponse{ID: "autopilot:2026"}, 0},
	}
	for _, c := range cases {
		if got := jobIDFromResponse(c.r); got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
}
