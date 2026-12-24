package service

import (
	"air-trail-backend/internal/model"
	"testing"
	"time"
)

type fakeSigmets struct{ calls int }

func (f *fakeSigmets) Sigmets() ([]model.Sigmet, error) {
	f.calls++
	return []model.Sigmet{
		{FirId: "WAAF", ValidTo: at(9, 3).UnixMilli(), Areas: [][][2]float64{{{112, -8}, {113, -8}, {113, -7}}}},
		{FirId: "WIIF", ValidTo: at(12, 0).UnixMilli(), Areas: [][][2]float64{{{105, -6}, {106, -6}, {106, -5}}}},
		{FirId: "SEFG", ValidTo: at(12, 0).UnixMilli(), Areas: [][][2]float64{{{-78, -2}, {-79, -2}, {-79, -1}}}},
	}, nil
}

func TestSigmetsNearAndNotEnded(t *testing.T) {
	source := &fakeSigmets{}
	sigmets := NewSigmets(source)
	now := at(9, 0)
	sigmets.now = func() time.Time { return now }

	if got, err := sigmets.Current(); err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v; want WAAF and WIIF", got, err)
	}

	// From the cache, but the first one has ended
	now = at(9, 4)
	if got, _ := sigmets.Current(); len(got) != 1 || got[0].FirId != "WIIF" || source.calls != 1 {
		t.Errorf("got %+v after %d calls, want WIIF after 1", got, source.calls)
	}

	now = at(9, 5)
	if sigmets.Current(); source.calls != 2 {
		t.Errorf("%d calls, want 2 after 5 minutes", source.calls)
	}
}
