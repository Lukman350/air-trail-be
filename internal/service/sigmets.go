package service

import (
	"air-trail-backend/internal/model"
	"slices"
	"sync"
	"time"

	"github.com/paulmach/orb"
)

const sigmetsMaxAge = 5 * time.Minute

// Indonesia and its neighbours, where Air Trail has aircraft
var sigmetArea = orb.Bound{Min: orb.Point{85, -20}, Max: orb.Point{145, 20}}

type sigmetSource interface {
	Sigmets() ([]model.Sigmet, error)
}

// Sigmets gives the weather warnings in and near Indonesia, kept a few minutes.
type Sigmets struct {
	source sigmetSource
	now    func() time.Time

	mu     sync.Mutex // also keeps requests that come together to one upstream call
	kept   []model.Sigmet
	readAt time.Time
}

func NewSigmets(source sigmetSource) *Sigmets {
	return &Sigmets{source: source, now: time.Now}
}

// Current returns the warnings that have not ended, also those that start later.
func (s *Sigmets) Current() ([]model.Sigmet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	if now.Sub(s.readAt) >= sigmetsMaxAge {
		sigmets, err := s.source.Sigmets()
		if err != nil {
			return nil, err
		}
		s.kept, s.readAt = slices.DeleteFunc(sigmets, func(sigmet model.Sigmet) bool { return !isNear(sigmet) }), now
	}

	current := []model.Sigmet{}
	for _, sigmet := range s.kept {
		if sigmet.ValidTo > now.UnixMilli() {
			current = append(current, sigmet)
		}
	}

	return current, nil
}

func isNear(sigmet model.Sigmet) bool {
	return slices.ContainsFunc(sigmet.Areas, func(area [][2]float64) bool {
		outline := make(orb.LineString, len(area))
		for i, point := range area {
			outline[i] = point
		}
		return outline.Bound().Intersects(sigmetArea)
	})
}
