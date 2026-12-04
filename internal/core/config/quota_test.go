package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadAppliesQuotaDefaults(t *testing.T) {
	s, err := Load(writeFile(t, required))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	q := s.Quota
	if q.ReadInterval != 5*time.Minute {
		t.Errorf("ReadInterval = %v, want 5m", q.ReadInterval)
	}
	if q.FiveHour.Threshold != 85 {
		t.Errorf("FiveHour = %+v, want threshold 85", q.FiveHour)
	}
	if q.Weekly.Target != 85 || q.Weekly.Lead != 24*time.Hour {
		t.Errorf("Weekly = %+v, want target 85 and lead 24h", q.Weekly)
	}
}

func TestLoadReadsQuotaSettings(t *testing.T) {
	s, err := Load(writeFile(t, required+`
[quota]
read_interval = "10m"

[quota.five_hour]
threshold = 70

[quota.weekly]
target = 60
lead = "0s"
`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	q := s.Quota
	if q.ReadInterval != 10*time.Minute || q.FiveHour.Threshold != 70 || q.Weekly.Target != 60 || q.Weekly.Lead != 0 {
		t.Errorf("quota = %+v", q)
	}
}

// Each case breaks one limit of the quota settings. The error must name the
// full key.
func TestLoadRejectsInvalidQuotaSettings(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"read interval zero", "[quota]\nread_interval = \"0s\"", "quota.read_interval:"},
		{"read interval negative", "[quota]\nread_interval = \"-1m\"", "quota.read_interval:"},
		{"read interval without a unit", "[quota]\nread_interval = 5", "quota.read_interval"},
		{"5h threshold zero", "[quota.five_hour]\nthreshold = 0", "quota.five_hour.threshold:"},
		{"5h threshold over 100", "[quota.five_hour]\nthreshold = 101", "quota.five_hour.threshold:"},
		{"weekly target zero", "[quota.weekly]\ntarget = 0", "quota.weekly.target:"},
		{"weekly target over 100", "[quota.weekly]\ntarget = 101", "quota.weekly.target:"},
		{"weekly lead negative", "[quota.weekly]\nlead = \"-1m\"", "quota.weekly.lead:"},
		{"weekly lead of 7 days", "[quota.weekly]\nlead = \"168h\"", "quota.weekly.lead:"},
		{"weekly lead without a unit", "[quota.weekly]\nlead = 24", "quota.weekly.lead"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeFile(t, required+tt.content))
			if err == nil {
				t.Fatal("Load succeeded, want an error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error does not contain %q:\n%v", tt.want, err)
			}
		})
	}
}

// The keys that #241 and #965 removed from the requirement stop cumin as
// unknown keys, so that a settings file of an older cumin does not keep a
// rule that no longer exists.
func TestLoadRejectsRemovedQuotaKeys(t *testing.T) {
	tests := []struct{ content, key string }{
		{"[quota.five_hour]\nreset_near = \"30m\"", "quota.five_hour.reset_near"},
		{"[quota.weekly]\nthreshold = 85", "quota.weekly.threshold"},
		{"[[quota.weekly.bands]]\nfrom = \"23:00\"\nto = \"06:00\"\nthreshold = 100", "quota.weekly.bands"},
		{"[[quota.five_hour.bands]]\nfrom = \"23:00\"\nto = \"06:00\"\nthreshold = 100", "quota.five_hour.bands"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			_, err := Load(writeFile(t, required+tt.content))
			if err == nil {
				t.Fatal("Load succeeded, want an error")
			}
			if !strings.Contains(err.Error(), tt.key) || !strings.Contains(err.Error(), "unknown key") {
				t.Errorf("error does not name %s as an unknown key:\n%v", tt.key, err)
			}
		})
	}
}
