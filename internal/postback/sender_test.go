package postback

import (
	"testing"
	"time"

	"github.com/adortb/adortb-mmp/internal"
)

func TestReplaceMacros(t *testing.T) {
	installTime := time.Date(2026, 4, 18, 10, 0, 0, 0, time.UTC)

	attr := &internal.Attribution{
		InstallID:       "inst-001",
		ClickID:         "click-abc",
		CampaignID:      42,
		AttributionType: internal.AttributionTypeClick,
	}
	inst := &internal.Install{
		InstallID:   "inst-001",
		AppID:       "com.example.app",
		DeviceID:    "device-xyz",
		InstallTime: installTime,
	}

	tests := []struct {
		name     string
		template string
		want     string
	}{
		{
			name:     "device_id 替换",
			template: "https://track.example.com?device={device_id}",
			want:     "https://track.example.com?device=device-xyz",
		},
		{
			name:     "多宏替换",
			template: "{device_id},{campaign_id},{app_id}",
			want:     "device-xyz,42,com.example.app",
		},
		{
			name:     "click_id 和 install_id",
			template: "click={click_id}&install={install_id}",
			want:     "click=click-abc&install=inst-001",
		},
		{
			name:     "attribution_type",
			template: "type={attribution_type}",
			want:     "type=click",
		},
		{
			name:     "install_time",
			template: "time={install_time}",
			want:     "time=2026-04-18T10:00:00Z",
		},
		{
			name:     "未知宏保留原样",
			template: "{unknown_macro}",
			want:     "{unknown_macro}",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := replaceMacros(tc.template, attr, inst)
			if got != tc.want {
				t.Errorf("replaceMacros(%q) = %q, want %q", tc.template, got, tc.want)
			}
		})
	}
}

func TestReplaceMacrosEmptyClickID(t *testing.T) {
	attr := &internal.Attribution{
		InstallID:       "inst-002",
		AttributionType: internal.AttributionTypeOrganic,
	}
	inst := &internal.Install{
		InstallID:   "inst-002",
		AppID:       "com.example.app2",
		InstallTime: time.Now(),
	}

	result := replaceMacros("{click_id}", attr, inst)
	if result != "" {
		t.Errorf("empty click_id should result in empty string, got %q", result)
	}
}
