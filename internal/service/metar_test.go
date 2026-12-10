package service

import (
	"air-trail-backend/internal/model"
	"errors"
	"testing"
	"time"
)

type fakeMetarSource struct {
	calls []string
	err   error
}

func (f *fakeMetarSource) Metar(icao string) (*model.Metar, error) {
	f.calls = append(f.calls, icao)
	if f.err != nil {
		return nil, f.err
	}
	return &model.Metar{IcaoId: icao}, nil
}

func TestMetarCachedFiveMinutes(t *testing.T) {
	source := &fakeMetarSource{}
	metar := NewMetar(source)
	now := at(3, 0)
	metar.now = func() time.Time { return now }

	metar.Get("wiii")
	now = now.Add(4*time.Minute + 59*time.Second)
	got, err := metar.Get("WIII")

	if err != nil || got.IcaoId != "WIII" || len(source.calls) != 1 || source.calls[0] != "WIII" {
		t.Fatalf("within 5 minutes: calls %v, got %+v, %v; want one call with WIII", source.calls, got, err)
	}

	now = at(3, 5).Add(time.Second)
	metar.Get("WIII")

	if len(source.calls) != 2 {
		t.Errorf("after 5 minutes: calls %v, want 2", source.calls)
	}
}

func TestMetarNotFoundNotCached(t *testing.T) {
	source := &fakeMetarSource{err: &model.NotFoundError{Message: "No METAR for XXXX"}}
	metar := NewMetar(source)

	_, err := metar.Get("XXXX")
	var notFound *model.NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %v, want a NotFoundError", err)
	}

	metar.Get("XXXX")
	if len(source.calls) != 2 {
		t.Errorf("calls %v, want 2: an error is not kept", source.calls)
	}
}
