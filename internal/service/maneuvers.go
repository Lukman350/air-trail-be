package service

import (
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/movement"
	"maps"
	"time"

	"github.com/paulmach/orb"
)

const (
	// How far back path points are kept. An approach and the climb after it fit in it, like a lap of a holding.
	maneuverWindow = 20 * time.Minute
	// How long an aircraft keeps its mark: the far end of a long lap does not look like a holding
	holdingShown  = 3 * time.Minute
	goAroundShown = 10 * time.Minute
	// Longer than an aircraft can be lost
	pathKept = maxLostAge + maneuverWindow
)

type recentPath struct {
	points []model.TrackPoint
	// When a holding was last seen, and the last broken off approach
	holding, goAround time.Time
	// Where it flies, nil when unknown, as looked up when it was lost at this position time
	destination *orb.Point
	routedAt    time.Time
}

// maneuvers marks live aircraft that hold or broke off their approach, from their latest path points.
type maneuvers map[string]*recentPath

func (m maneuvers) add(points []model.TrackPoint) {
	changed := make(map[*recentPath]bool)

	for _, point := range points {
		path := m[point.IcaoAddress]
		if path == nil {
			path = &recentPath{}
			m[point.IcaoAddress] = path
		}

		path.points = append(path.points, point)
		for point.Time.Sub(path.points[0].Time) > maneuverWindow {
			path.points = path.points[1:]
		}

		if movement.IsHolding(path.points) {
			path.holding = point.Time
		}
		changed[path] = true
	}

	// Once per aircraft, because it is slow
	for path := range changed {
		path.goAround = time.Time{}
		if found := movement.Find(path.points, path.points[len(path.points)-1].Time); len(found) > 0 && found[len(found)-1].Kind == movement.GoAround {
			path.goAround = found[len(found)-1].Time
		}
	}
}

// mark sets the maneuver of each track, and forgets aircraft without recent points. Not those without a track:
// after a restart the points are there before the tracks.
func (m maneuvers) mark(tracks []model.Cat021, now time.Time) {
	for i, track := range tracks {
		if path := m[*track.IcaoAddress]; path == nil {
			continue
		} else if now.Sub(path.goAround) < goAroundShown {
			tracks[i].Maneuver = string(movement.GoAround)
		} else if now.Sub(path.holding) < holdingShown {
			tracks[i].Maneuver = "holding"
		}
	}

	maps.DeleteFunc(m, func(_ string, path *recentPath) bool {
		return now.Sub(path.points[len(path.points)-1].Time) > pathKept
	})
}
