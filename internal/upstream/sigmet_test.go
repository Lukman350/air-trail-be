package upstream

import "testing"

func TestParseSigmets(t *testing.T) {
	// As sent on 2026-12-24, shortened
	sigmets, err := parseSigmets([]byte(`[
		{"firId":"WAAF","hazard":"VA","qualifier":"ERUPTION MT SEMERU","base":0,"top":15000,"dir":"E","spd":"10","chng":"NC","validTimeFrom":1798087200,"validTimeTo":1798108800,
		 "coords":[{"lon":112.85,"lat":-8.167},{"lon":112.833,"lat":-8.05},{"lon":113.317,"lat":-7.767}]},
		{"firId":"WBFC","hazard":"TS","base":null,"dir":"-","spd":"0","chng":null,
		 "coords":[[{"lon":108.9,"lat":1},{"lon":109,"lat":1.4},{"lon":109.3,"lat":1.9}],[{"lon":110,"lat":2},{"lon":111,"lat":2},{"lon":111,"lat":3}]]},
		{"firId":"XXXX","hazard":7},
		{"firId":"YYYY","hazard":"TC","coords":[{"lon":120,"lat":10}]}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(sigmets) != 2 {
		t.Fatalf("got %+v, want the two with an area", sigmets)
	}

	ash, storm := sigmets[0], sigmets[1]
	if ash.Direction != "E" || ash.Speed != 10 || *ash.Top != 15000 || ash.ValidTo != 1798108800000 || ash.Areas[0][0] != [2]float64{112.85, -8.167} {
		t.Errorf("ash = %+v", ash)
	}
	if storm.Direction != "" || storm.Base != nil || len(storm.Areas) != 2 {
		t.Errorf("storm = %+v, want two areas that stay", storm)
	}
}
