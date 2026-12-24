package upstream

import (
	"air-trail-backend/internal/config"
	"math"
	"testing"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"
)

func TestParseCat048Heading(t *testing.T) {
	// CEO99 flew straight on 246 while Kendari's plots weaved (2026-12-11)
	plots := []orb.Point{{123.3754, -2.4013}, {123.3698, -2.4044}, {123.3634, -2.4071}, {123.3563, -2.4093}, {123.3487, -2.4113}}

	for name, test := range map[string]struct {
		heading   any
		low, high float64
	}{
		"the radar's own, near the plots": {246.0, 246, 246},
		"wrong, so from the plots":        {90.0, 240, 265},
		"none, so from the plots":         {nil, 240, 265},
	} {
		client := New(config.UpstreamConfig{})
		heading, count := math.NaN(), 0

		for i, plot := range plots {
			feature := geojson.NewFeature(plot)
			feature.Properties = geojson.Properties{
				"asterixType": "Cat048", "icaoAddress": "8a0001", "datasource": "KDI", "flightLevel": 380.0,
				"updateTimestamp": time.Date(2026, 12, 11, 9, 24, 48+4*i, 0, time.UTC).Format(time.RFC3339),
			}
			if test.heading != nil {
				feature.Properties["heading"] = test.heading
			}

			if track, ok := client.parseCat048(feature); ok {
				heading = float64(*track.Heading)
				count++
			}
		}

		if count == 0 || !(heading >= test.low && heading <= test.high) {
			t.Errorf("%s: got heading %.1f from %d plots, want %.0f to %.0f", name, heading, count, test.low, test.high)
		}
	}
}
