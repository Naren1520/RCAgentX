package billing

import (
	"strings"
	"testing"
	"time"
)

func TestVoiceSecondsLeft(t *testing.T) {
	plan := Plan{VoiceMinutesPerMonth: 10}
	for _, tc := range []struct {
		name    string
		used    int
		enabled bool
		want    int
	}{
		{"nothing used", 0, true, 600},
		{"partly used", 250, true, 350},
		{"all used", 600, true, 0},
		{"over, after the plan was lowered", 900, true, 0},
		{"voice switched off for everyone", 0, false, 0},
	} {
		got := Account{Plan: plan, Usage: Usage{VoiceSeconds: tc.used}, VoiceEnabled: tc.enabled}.VoiceSecondsLeft()
		if got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestLimitMessagesSayWhatToDo(t *testing.T) {
	if m := deviceLimitMessage(Plan{Name: "Free", MaxDevices: 1}); !strings.Contains(m, "one laptop") || !strings.Contains(m, "Free") {
		t.Errorf("device message: %q", m)
	}
	if m := deviceLimitMessage(Plan{Name: "Pro", MaxDevices: 5}); !strings.Contains(m, "5 laptops") {
		t.Errorf("device message: %q", m)
	}
	end := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	used := voiceLimitMessage(Account{Plan: Plan{Name: "Free", VoiceMinutesPerMonth: 10}, Usage: Usage{PeriodEnd: end}})
	if !strings.Contains(used, "10 minutes") || !strings.Contains(used, "1 February") || !strings.Contains(used, "free voice mode") {
		t.Errorf("voice message: %q", used)
	}
	none := voiceLimitMessage(Account{Plan: Plan{Name: "Basic"}, Usage: Usage{PeriodEnd: end}})
	if !strings.Contains(none, "does not include voice calls") {
		t.Errorf("voice message: %q", none)
	}
}
