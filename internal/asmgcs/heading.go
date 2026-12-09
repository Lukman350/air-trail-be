package asmgcs

// MinHeadingSpeed is in knots. Slower, the ground radar's heading is random, and 0 for anything that stands still.
const MinHeadingSpeed = 3

// Headings remembers which way each aircraft and vehicle last moved, by ICAO address.
type Headings map[string]float32

// Moved stores the heading of something that moves. Anything slower gets the stored one, and false when there is none.
func (h Headings) Moved(address string, speed, heading float32) (float32, bool) {
	if speed >= MinHeadingSpeed {
		h[address] = heading
		return heading, true
	}
	known, ok := h[address]
	return known, ok
}
