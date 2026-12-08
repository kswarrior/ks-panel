package models

import (
	"strings"
	"testing"
)

func TestValidateManifestSchedules(t *testing.T) {
	wrap := func(schedules string, engine string) []byte {
		return []byte(`{"name":"Sched","slug":"sched","version":"1.0.0","engineVersion":` + engine + `,"schedules":` + schedules + `}`)
	}

	valid := wrap(`[{"name":"hourly_sync","cron":"0 * * * *","handler":"hourlySync","timezone":"UTC"}]`, "2")
	if _, err := ValidateManifest(valid, manifestOpts()); err != nil {
		t.Fatalf("valid schedule rejected: %v", err)
	}

	cases := []struct {
		name     string
		manifest []byte
		want     string
	}{
		{"v1 engine", wrap(`[{"name":"x","cron":"* * * * *","handler":"h"}]`, "1"), "engineVersion 2"},
		{"bad cron", wrap(`[{"name":"x","cron":"not cron","handler":"h"}]`, "2"), "invalid cron"},
		{"bad timezone", wrap(`[{"name":"x","cron":"* * * * *","handler":"h","timezone":"Mars/Base"}]`, "2"), "unknown timezone"},
		{"bad name", wrap(`[{"name":"Bad Name","cron":"* * * * *","handler":"h"}]`, "2"), "invalid name"},
		{"duplicate", wrap(`[{"name":"x","cron":"* * * * *","handler":"h"},{"name":"x","cron":"* * * * *","handler":"h"}]`, "2"), "duplicate schedule"},
		{"missing handler", wrap(`[{"name":"x","cron":"* * * * *"}]`, "2"), "handler is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateManifest(tc.manifest, manifestOpts())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
		})
	}
}
