package upstream

import (
	"testing"
	"time"
)

func TestMeasuredAt(t *testing.T) {
	noon := time.Date(2026, 12, 24, 12, 0, 0, 500_000_000, time.UTC)
	midnight := time.Date(2026, 12, 25, 0, 0, 0, 250_000_000, time.UTC)

	for name, test := range map[string]struct {
		updated time.Time
		seconds float32
		want    time.Time
	}{
		"half a second earlier": {noon, 43200, noon.Add(-500 * time.Millisecond)},
		"before midnight":       {midnight, 86399.75, midnight.Add(-500 * time.Millisecond)},
		"after upstream's":      {noon, 43201, noon},
		"hours earlier":         {noon, 100, noon},
	} {
		if got := measuredAt(test.updated, &test.seconds); !got.Equal(test.want) {
			t.Errorf("%s: got %v, want %v", name, got, test.want)
		}
	}

	if got := measuredAt(noon, nil); !got.Equal(noon) {
		t.Errorf("without a sensor time: got %v", got)
	}
}
