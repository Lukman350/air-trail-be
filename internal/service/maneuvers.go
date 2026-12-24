package service

import (
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/movement"
	"maps"
	"time"
)

const (
	// How far back path points are kept. An approach and the climb after it fit in it, like a lap of a holding.
	maneuverWindow = 20 * time.Minute
	// How long an aircraft keeps its mark: the far end of a long lap does not look like a holding
	holdingShown  = 3 * time.Minute
	goAroundShown = 10 * time.Minute
)

type recentPath struct {
	points []model.TrackPoint
	// When a holding was last seen, and the last broken off approach
	holding, goAround time.Time
}

// maneuvers marks live aircraft that hold or broke off their approach, from their latest path points.
type maneuvers map[string]*recentPath

func (m maneuvers) add(points []model.TrackPoint) {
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

		path.goAround = time.Time{}
		if found := movement.Find(path.points, point.Time); len(found) > 0 && found[len(found)-1].Kind == movement.GoAround {
			path.goAround = found[len(found)-1].Time
		}
	}
}

// mark sets the maneuver of each track, and forgets the aircraft that are gone.
func (m maneuvers) mark(tracks []model.Cat021, now time.Time) {
	live := make(map[string]bool, len(tracks))

	for i, track := range tracks {
		live[*track.IcaoAddress] = true

		if path := m[*track.IcaoAddress]; path == nil {
			continue
		} else if now.Sub(path.goAround) < goAroundShown {
			tracks[i].Maneuver = string(movement.GoAround)
		} else if now.Sub(path.holding) < holdingShown {
			tracks[i].Maneuver = "holding"
		}
	}

	maps.DeleteFunc(m, func(address string, _ *recentPath) bool { return !live[address] })
}
