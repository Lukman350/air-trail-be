package service

import (
	"air-trail-backend/internal/model"
	"strings"
	"sync"
	"time"
)

// A METAR changes every 30 to 60 minutes, and aviationweather.gov allows 100 requests a minute
const metarMaxAge = 5 * time.Minute

type metarSource interface {
	Metar(icao string) (*model.Metar, error)
}

type cachedMetar struct {
	metar *model.Metar
	at    time.Time
}

// Metar gives the latest weather report of airports, kept a few minutes.
type Metar struct {
	source metarSource
	cache  sync.Map // ICAO code to cachedMetar
	now    func() time.Time
}

func NewMetar(source metarSource) *Metar {
	return &Metar{source: source, now: time.Now}
}

// Get returns the latest METAR of an airport. Errors, such as a NotFoundError, are not kept.
func (m *Metar) Get(icao string) (*model.Metar, error) {
	icao = strings.ToUpper(icao)

	if cached, ok := m.cache.Load(icao); ok && m.now().Sub(cached.(cachedMetar).at) < metarMaxAge {
		return cached.(cachedMetar).metar, nil
	}

	metar, err := m.source.Metar(icao)
	if err != nil {
		return nil, err
	}

	m.cache.Store(icao, cachedMetar{metar, m.now()})

	return metar, nil
}
