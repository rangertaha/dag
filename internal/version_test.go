// SPDX-License-Identifier: MIT

package internal

import (
	"runtime/debug"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	v := Version()
	if v == "" {
		t.Fatal("expected a non-empty version")
	}
	// From a test binary there is no injected or module version, so the
	// fallback must be a dev version.
	if v != "dev" && !strings.HasPrefix(v, "dev-") {
		t.Fatalf("expected a dev version, got %q", v)
	}
}

func TestResolveVersion(t *testing.T) {
	bi := func(main string, settings ...debug.BuildSetting) *debug.BuildInfo {
		return &debug.BuildInfo{
			Main:     debug.Module{Version: main},
			Settings: settings,
		}
	}

	tests := []struct {
		name     string
		injected string
		bi       *debug.BuildInfo
		ok       bool
		want     string
	}{
		{"injected wins", "v1.2.3", bi("v9.9.9"), true, "v1.2.3"},
		{"no build info", "", nil, false, "dev"},
		{"module version", "", bi("v0.5.0"), true, "v0.5.0"},
		{"devel falls through", "", bi("(devel)"), true, "dev"},
		{
			"vcs revision truncated",
			"",
			bi("(devel)", debug.BuildSetting{Key: "vcs.revision", Value: "0123456789abcdef"}),
			true,
			"dev-0123456789ab",
		},
		{
			"dirty tree",
			"",
			bi("(devel)",
				debug.BuildSetting{Key: "vcs.revision", Value: "abc123"},
				debug.BuildSetting{Key: "vcs.modified", Value: "true"}),
			true,
			"dev-abc123-dirty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveVersion(tt.injected, tt.bi, tt.ok); got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
