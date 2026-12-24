package service

import (
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/movement"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/paulmach/orb"
)

const (
	// Reading a day of points takes seconds
	statsMaxAge = 5 * time.Minute
	statsHours  = 24
	// A runway used this recently is in use
	inUseWindow = time.Hour
)

type pointsAround interface {
	Around(area orb.Bound, maxFlightLevel float32, from, to time.Time) ([]model.TrackPoint, error)
}

// AirportTraffic counts what happened at an airport in 24 hours, as far as it was received.
type AirportTraffic struct {
	Hours     []HourTraffic   `json:"hours"`   // oldest first
	Runways   []RunwayTraffic `json:"runways"` // most used first
	GoArounds []GoAround      `json:"goArounds"`
	// Median minutes from landing to stand and from stand to takeoff; null without a ground radar
	TaxiIn  *float64 `json:"taxiIn"`
	TaxiOut *float64 `json:"taxiOut"`
}

type HourTraffic struct {
	From       int64 `json:"from"` // unix ms
	Arrivals   int   `json:"arrivals"`
	Departures int   `json:"departures"`
}

type RunwayTraffic struct {
	Name       string `json:"name"`
	Arrivals   int    `json:"arrivals"`
	Departures int    `json:"departures"`
	InUse      bool   `json:"inUse"`
}

type GoAround struct {
	IcaoAddress string `json:"icaoAddress"`
	Callsign    string `json:"callsign"`
	Runway      string `json:"runway"`
	Time        int64  `json:"time"` // unix ms
}

type cachedTraffic struct {
	traffic *AirportTraffic
	at      time.Time
}

// AirportStats gives the traffic statistics of airports, kept a few minutes.
type AirportStats struct {
	points pointsAround
	cache  sync.Map // ICAO code to cachedTraffic
	now    func() time.Time
}

func NewAirportStats(points pointsAround) *AirportStats {
	return &AirportStats{points: points, now: time.Now}
}

// Get returns the statistics of the last 24 hours, or a NotFoundError when its runways are unknown.
func (s *AirportStats) Get(icao string) (*AirportTraffic, error) {
	icao = strings.ToUpper(icao)
	now := s.now()

	if cached, ok := s.cache.Load(icao); ok && now.Sub(cached.(cachedTraffic).at) < statsMaxAge {
		return cached.(cachedTraffic).traffic, nil
	}

	traffic, err := s.Day(icao, now.Truncate(time.Hour).Add(-(statsHours-1)*time.Hour))
	if err != nil {
		return nil, err
	}
	s.cache.Store(icao, cachedTraffic{traffic, now})

	return traffic, nil
}

// Day returns the statistics of the 24 hours from a time, not kept.
func (s *AirportStats) Day(icao string, from time.Time) (*AirportTraffic, error) {
	icao = strings.ToUpper(icao)

	area, maxFlightLevel, ok := movement.Area(icao)
	if !ok {
		return nil, &model.NotFoundError{Message: "No runways known for " + icao}
	}

	now := s.now()
	// The end itself belongs to the next day
	to := from.Add(statsHours*time.Hour - time.Millisecond)
	if to.After(now) {
		to = now
	}

	points, err := s.points.Around(area, maxFlightLevel, from, to)
	if err != nil {
		return nil, err
	}

	return countTraffic(icao, points, from, to, now), nil
}

// countTraffic makes the statistics from the points around an airport, by aircraft and then by time.
func countTraffic(icao string, points []model.TrackPoint, from, to, now time.Time) *AirportTraffic {
	traffic := &AirportTraffic{Hours: make([]HourTraffic, statsHours), Runways: []RunwayTraffic{}, GoArounds: []GoAround{}}
	for i := range traffic.Hours {
		traffic.Hours[i].From = from.Add(time.Duration(i) * time.Hour).UnixMilli()
	}

	runways := map[string]*RunwayTraffic{}
	taxi := map[movement.Kind][]time.Duration{}

	for start, end := 0, 0; start < len(points); start = end {
		for end < len(points) && points[end].IcaoAddress == points[start].IcaoAddress {
			end++
		}
		own := points[start:end]

		for _, found := range movement.Find(own, to) {
			if found.Airport != icao {
				continue
			}
			if found.Kind == movement.GoAround {
				traffic.GoArounds = append(traffic.GoArounds, GoAround{own[0].IcaoAddress, callsignAt(own, found.Time), found.Runway, found.Time.UnixMilli()})
				continue
			}

			runway := runways[found.Runway]
			if runway == nil {
				runway = &RunwayTraffic{Name: found.Runway}
				runways[found.Runway] = runway
			}
			runway.InUse = runway.InUse || now.Sub(found.Time) < inUseWindow

			hour := &traffic.Hours[int(found.Time.Sub(from)/time.Hour)]
			if found.Kind == movement.Landing {
				hour.Arrivals++
				runway.Arrivals++
			} else {
				hour.Departures++
				runway.Departures++
			}

			if duration, ok := found.TaxiTime(own, from, to); ok {
				taxi[found.Kind] = append(taxi[found.Kind], duration)
			}
		}
	}

	for _, runway := range runways {
		traffic.Runways = append(traffic.Runways, *runway)
	}
	slices.SortFunc(traffic.Runways, func(a, b RunwayTraffic) int {
		if byUse := b.Arrivals + b.Departures - a.Arrivals - a.Departures; byUse != 0 {
			return byUse
		}
		return strings.Compare(a.Name, b.Name)
	})
	slices.SortFunc(traffic.GoArounds, func(a, b GoAround) int { return int(b.Time - a.Time) })
	traffic.TaxiIn, traffic.TaxiOut = medianMinutes(taxi[movement.Landing]), medianMinutes(taxi[movement.Takeoff])

	return traffic
}

// callsignAt returns the last known callsign at a time.
func callsignAt(points []model.TrackPoint, at time.Time) string {
	callsign := ""
	for _, point := range points {
		if point.Time.After(at) {
			break
		}
		if point.Callsign != "" {
			callsign = point.Callsign
		}
	}
	return callsign
}

func medianMinutes(durations []time.Duration) *float64 {
	if len(durations) == 0 {
		return nil
	}
	slices.Sort(durations)
	minutes := math.Round(durations[len(durations)/2].Minutes())
	return &minutes
}
