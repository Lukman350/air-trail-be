package model

// {
//     "success": true,
//     "message": "Fetched current AFTN flight data successfully",
//     "data": {
//         "datetime": "2026-12-09 07:19:07",
//         "registration": "PKGQJ",
//         "departure": "WIII",
//         "destination": "WALL",
//         "duration": "0159",
//         "speed": "N0463",
//         "altitude": "F350",
//         "raw": "(DEP-CTV446/A2374-WIII0719-WALL-DOF/261209)",
//         "dof": "261209",
//         "etaProgress": 38.2,
//         "message_type": "DEP",
//         "aircraft_type": "A320",
//         "route": "EGUKO T9 SILJA",
//         "departure_time": "0700",
//         "schedule_departure_utc": "2026-12-09T07:00:00Z",
//         "schedule_destination_utc": "2026-12-09T08:59:00Z",
//         "actual_departure_utc": "2026-12-09T07:19:00Z",
//         "call_sign": "CTV446",
//         "departure_airport": {"city": "JAKARTA", "country": "Indonesia", "airport_name": "SOEKARNO-HATTA"},
//         "destination_airport": {"city": "BALIKPAPAN", "country": "Indonesia", "airport_name": "SULTAN AJI MUHAMMAD SULAIMAN SEPINGGAN"}
//     }
// }

// AftnAirport is an airport in a flight plan.
type AftnAirport struct {
	City        string `json:"city"`
	Country     string `json:"country"`
	AirportName string `json:"airport_name"`
}

type Aftn struct {
	DateTime               string      `json:"datetime"`
	Registration           string      `json:"registration"`
	Departure              string      `json:"departure"`
	Destination            string      `json:"destination"`
	Duration               string      `json:"duration"`
	Speed                  string      `json:"speed"`
	Altitude               string      `json:"altitude"`
	Route                  string      `json:"route"`
	Raw                    string      `json:"raw"`
	Dof                    string      `json:"dof"`
	EtaProgress            float64     `json:"etaProgress"`
	MessageType            string      `json:"message_type"`
	CallSign               *string     `json:"call_sign"`
	AircraftType           string      `json:"aircraft_type"`
	DepartureTime          string      `json:"departure_time"`
	ScheduleDepartureUTC   string      `json:"schedule_departure_utc"`
	ScheduleDestinationUTC string      `json:"schedule_destination_utc"`
	ActualDepartureUTC     string      `json:"actual_departure_utc"`
	DepartureAirport       AftnAirport `json:"departure_airport"`
	DestinationAirport     AftnAirport `json:"destination_airport"`
}
