package asmgcs

import "testing"

func TestHeadingStaysWhenStopped(t *testing.T) {
	headings := Headings{}

	for _, step := range []struct {
		address              string
		speed, heading, want float32
		known                bool
	}{
		{"8a0376", 0, 0, 0, false}, // never seen moving
		{"8a0376", 12, 243, 243, true},
		{"8a0376", 0.7, 90, 243, true},
		{"8a0376", 0, 0, 243, true},
		{"8a01cd", 0, 0, 0, false}, // another aircraft
		{"8a0376", 5, 160, 160, true},
		{"8a0376", 0, 0, 160, true},
	} {
		if got, known := headings.Moved(step.address, step.speed, step.heading); got != step.want || known != step.known {
			t.Errorf("%s at %v kt: got %v %v, want %v %v", step.address, step.speed, got, known, step.want, step.known)
		}
	}
}
