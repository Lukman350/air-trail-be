// Package proximity finds aircraft that are close together, or will be within two minutes.
package proximity

import (
	"air-trail-backend/internal/model"
	"maps"
	"math"
	"strings"
	"time"
)

const (
	// Close is nearer than this in both directions. Controllers keep 5 NM or 1,000 ft (3 NM near airports);
	// less leaves room for errors in the positions and for altitudes in steps of 100 ft.
	maxDistance = 3 * metersPerMile
	maxHeight   = 7
	// Below 10,000 ft aircraft are close on purpose: parallel approaches, visual flights and training
	minLevel = 100
	// Knots. Faster than maxSpeed is an estimate from a wrong position.
	minSpeed = 80
	maxSpeed = 700
	// How far ahead, flying straight on
	lookahead = 2 * time.Minute
	step      = 5 * time.Second
	// Older positions are too uncertain. Far radars report every 20 seconds.
	maxAge = 30 * time.Second

	// Radar mixes up aircraft that pass above each other, for up to a minute: one gets the altitude of the
	// other. So after a jump of an altitude or an impossible speed, or without a history, the aircraft is
	// left out for a while.
	maxJump = 9
	doubt   = 90 * time.Second
	// Looks in a row before a pair counts, because one or two can come from a wrong report
	minLooks = 3
	// The climb rate is measured over this long, and at least over minClimbTime
	climbWindow  = 30 * time.Second
	minClimbTime = 10 * time.Second

	metersPerMile          = 1852
	metersPerDegree        = 111_195
	metersPerSecondPerKnot = 0.514444
)

type level struct {
	value float64 // hundreds of feet
	at    time.Time
}

type history struct {
	levels     []level // of the last climbWindow, oldest first
	doubtUntil time.Time
}

// climb returns hundreds of feet per second.
func (h *history) climb() float64 {
	first, last := h.levels[0], h.levels[len(h.levels)-1]
	if elapsed := last.at.Sub(first.at); elapsed >= minClimbTime {
		return (last.value - first.value) / elapsed.Seconds()
	}
	return 0
}

type aircraft struct {
	index               int
	address, callsign   string
	latitude, longitude float64
	level, climb        float64
	east, north         float64 // metres per second
}

// Watch compares the live aircraft with each other, every few seconds.
type Watch struct {
	histories map[string]*history
	// In how many looks in a row each pair was close
	looks map[[2]string]int
}

func NewWatch() *Watch {
	return &Watch{histories: map[string]*history{}, looks: map[[2]string]int{}}
}

// Mark sets Near on the aircraft that are, or soon will be, close to another one.
func (w *Watch) Mark(tracks []model.Cat021, now time.Time) {
	flying := w.flying(tracks, now)
	looks := map[[2]string]int{}

	for i, a := range flying {
		for _, b := range flying[i+1:] {
			// Another address for the same aircraft
			if a.callsign != "" && a.callsign == b.callsign {
				continue
			}

			near, ok := compare(a, b)
			if !ok {
				continue
			}

			pair := [2]string{min(a.address, b.address), max(a.address, b.address)}
			looks[pair] = w.looks[pair] + 1
			if looks[pair] < minLooks {
				continue
			}

			for _, own := range [][2]aircraft{{a, b}, {b, a}} {
				track := &tracks[own[0].index]
				if track.Near == nil || near.Closest < track.Near.Closest {
					other := near
					other.IcaoAddress = own[1].address
					track.Near = &other
				}
			}
		}
	}

	w.looks = looks
}

// flying returns the aircraft that can be compared, where they are now, and remembers their altitudes.
func (w *Watch) flying(tracks []model.Cat021, now time.Time) []aircraft {
	var flying []aircraft
	live := make(map[string]bool, len(tracks))

	for i, track := range tracks {
		if track.IsDelete() || track.Vehicle || track.OnGround || track.FlightLevel == nil || track.Speed == nil || track.Heading == nil {
			continue
		}

		address := *track.IcaoAddress
		live[address] = true
		known := w.remember(address, level{float64(*track.FlightLevel), track.PositionTime})
		if *track.Speed > maxSpeed {
			known.doubtUntil = track.PositionTime.Add(doubt)
		}
		age := now.Sub(track.PositionTime)

		if *track.FlightLevel < minLevel || *track.Speed < minSpeed || age > maxAge || now.Before(known.doubtUntil) {
			continue
		}

		sin, cos := math.Sincos(float64(*track.Heading) * math.Pi / 180)
		speed := float64(*track.Speed) * metersPerSecondPerKnot
		a := aircraft{index: i, address: address, level: float64(*track.FlightLevel), climb: known.climb(), east: speed * sin, north: speed * cos}
		if track.Callsign != nil {
			a.callsign = strings.TrimSpace(*track.Callsign)
		}
		a.latitude = track.Latitude + a.north*age.Seconds()/metersPerDegree
		a.longitude = track.Longitude + a.east*age.Seconds()/metersPerDegree/math.Cos(track.Latitude*math.Pi/180)
		flying = append(flying, a)
	}

	maps.DeleteFunc(w.histories, func(address string, _ *history) bool { return !live[address] })

	return flying
}

func (w *Watch) remember(address string, new level) *history {
	known := w.histories[address]
	if known == nil {
		known = &history{levels: []level{new}, doubtUntil: new.at.Add(doubt)}
		w.histories[address] = known
		return known
	}

	last := known.levels[len(known.levels)-1]
	if !new.at.After(last.at) {
		return known
	}

	if math.Abs(new.value-last.value) >= maxJump {
		known.levels, known.doubtUntil = nil, new.at.Add(doubt)
	}
	known.levels = append(known.levels, new)
	for new.at.Sub(known.levels[0].at) > climbWindow {
		known.levels = known.levels[1:]
	}

	return known
}

// compare tells whether two aircraft are close now, or will be when both fly straight on.
func compare(a, b aircraft) (model.Near, bool) {
	height := b.level - a.level
	// Aircraft that climb or descend towards each other usually level off 1,000 ft apart. Their cleared
	// altitude is unknown, so they only count once they are at nearly the same one.
	if math.Abs(height) >= maxHeight {
		return model.Near{}, false
	}

	north := (b.latitude - a.latitude) * metersPerDegree
	east := (b.longitude - a.longitude) * metersPerDegree * math.Cos(a.latitude*math.Pi/180)
	near := model.Near{Distance: math.Hypot(east, north) / metersPerMile, Height: math.Abs(height) * 100}

	// Too far to meet in time
	if closing := math.Hypot(b.east-a.east, b.north-a.north); near.Distance*metersPerMile-closing*lookahead.Seconds() >= maxDistance {
		return near, false
	}

	closest := math.Inf(1)
	for after := time.Duration(0); after <= lookahead; after += step {
		s := after.Seconds()
		distance := math.Hypot(east+(b.east-a.east)*s, north+(b.north-a.north)*s)

		if distance < maxDistance && distance < closest && math.Abs(height+(b.climb-a.climb)*s) < maxHeight {
			closest = distance
			near.Closest, near.Seconds = distance/metersPerMile, int(s)
		}
	}

	return near, !math.IsInf(closest, 1)
}
