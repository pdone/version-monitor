package scheduler

import (
	"testing"

	"github.com/pdone/version-monitor/server/internal/store"
)

func strPtr(v string) *string {
	return &v
}

func TestNotificationPreviousVersion(t *testing.T) {
	tests := []struct {
		name         string
		latest       *string
		local        *string
		tag          string
		wantNotify   bool
		wantPrevious *string
	}{
		{
			name:         "new version uses localVersion",
			latest:       strPtr("v1.0"),
			local:        strPtr("v1.0"),
			tag:          "v2.0",
			wantNotify:   true,
			wantPrevious: strPtr("v1.0"),
		},
		{
			name:       "same tag does not repeat",
			latest:     strPtr("v2.0"),
			local:      strPtr("v1.0"),
			tag:        "v2.0",
			wantNotify: false,
		},
		{
			name:         "new version after missed update uses localVersion",
			latest:       strPtr("v2.0"),
			local:        strPtr("v1.0"),
			tag:          "v3.0",
			wantNotify:   true,
			wantPrevious: strPtr("v1.0"),
		},
		{
			name:         "falls back to previous latest when localVersion is empty",
			latest:       strPtr("v2.0"),
			local:        nil,
			tag:          "v3.0",
			wantNotify:   true,
			wantPrevious: strPtr("v2.0"),
		},
		{
			name:         "first release without any version notifies once",
			latest:       nil,
			local:        nil,
			tag:          "v1.0",
			wantNotify:   true,
			wantPrevious: nil,
		},
		{
			name:         "first release uses existing localVersion",
			latest:       nil,
			local:        strPtr("v0.9"),
			tag:          "v1.0",
			wantNotify:   true,
			wantPrevious: strPtr("v0.9"),
		},
		{
			name:       "localVersion already equals new tag",
			latest:     strPtr("v2.0"),
			local:      strPtr("v3.0"),
			tag:        "v3.0",
			wantNotify: false,
		},
		{
			name:         "empty strings fall back to N/A",
			latest:       strPtr(""),
			local:        strPtr(""),
			tag:          "v1.0",
			wantNotify:   true,
			wantPrevious: nil,
		},
		{
			name:       "manual localVersion edit does not notify for same tag",
			latest:     strPtr("v2.0"),
			local:      strPtr("v0.5"),
			tag:        "v2.0",
			wantNotify: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &store.Repository{
				LatestVersion: tt.latest,
				LocalVersion:  tt.local,
			}
			previous, notify := notificationPreviousVersion(repo, tt.tag)
			if notify != tt.wantNotify {
				t.Fatalf("notify = %v, want %v", notify, tt.wantNotify)
			}
			if tt.wantPrevious == nil {
				if previous != nil {
					t.Fatalf("previous = %q, want nil", *previous)
				}
				return
			}
			if previous == nil || *previous != *tt.wantPrevious {
				t.Fatalf("previous = %v, want %q", previous, *tt.wantPrevious)
			}
		})
	}
}
