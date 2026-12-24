package repository

import (
	"air-trail-backend/internal/model"
	"time"

	"github.com/paulmach/orb"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TrackPoints reads and writes track_points, the stored positions.
type TrackPoints struct{ db *gorm.DB }

func NewTrackPoints(db *gorm.DB) *TrackPoints { return &TrackPoints{db} }

func (r *TrackPoints) Save(points []model.TrackPoint) error {
	if len(points) == 0 {
		return nil
	}

	return r.db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(points, 1000).Error
}

// Move gives stored points another position and heading.
func (r *TrackPoints) Move(points []model.TrackPoint) error {
	if len(points) == 0 {
		return nil
	}

	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "icao_address"}, {Name: "time"}},
		DoUpdates: clause.AssignmentColumns([]string{"latitude", "longitude", "heading"}),
	}).CreateInBatches(points, 1000).Error
}

// DeleteBefore deletes older points and returns how many.
func (r *TrackPoints) DeleteBefore(limit time.Time) (int64, error) {
	result := r.db.Where("time < ?", limit).Delete(&model.TrackPoint{})

	return result.RowsAffected, result.Error
}

// ForAircraftSince returns the points of an aircraft since a time, oldest first.
func (r *TrackPoints) ForAircraftSince(icaoAddress string, since time.Time) ([]model.TrackPoint, error) {
	var points []model.TrackPoint

	err := r.db.
		Where("icao_address = ? AND time > ?", icaoAddress, since).
		Order("time").
		Find(&points).Error

	return points, err
}

// ByCallsign returns the points with a callsign since a time, without position, by aircraft and then by time.
func (r *TrackPoints) ByCallsign(callsign string, since time.Time) ([]model.TrackPoint, error) {
	var points []model.TrackPoint

	err := r.db.Select("icao_address, time, callsign, flight_level").
		Where("time > ? AND callsign = ?", since, callsign).
		Order("icao_address, time").
		Find(&points).Error

	return points, err
}

// Between returns the points in a time range, of one aircraft or with an empty address of all, by aircraft and then by time.
func (r *TrackPoints) Between(from, to time.Time, icaoAddress string) ([]model.TrackPoint, error) {
	var points []model.TrackPoint

	query := r.db.Where("time >= ? AND time < ?", from, to)
	if icaoAddress != "" {
		query = query.Where("icao_address = ?", icaoAddress)
	}
	err := query.Order("icao_address, time").Find(&points).Error

	return points, err
}

// Around returns the low points in an area and a time range, by aircraft and then by time.
func (r *TrackPoints) Around(area orb.Bound, maxFlightLevel float32, from, to time.Time) ([]model.TrackPoint, error) {
	var points []model.TrackPoint
	err := r.db.
		Where("time >= ? AND time < ? AND flight_level <= ?", from, to, maxFlightLevel).
		Where("latitude BETWEEN ? AND ? AND longitude BETWEEN ? AND ?", area.Bottom(), area.Top(), area.Left(), area.Right()).
		Order("icao_address, time").
		Find(&points).Error

	return points, err
}

// LastHeadings returns the last heading of each aircraft that moved since a time.
func (r *TrackPoints) LastHeadings(since time.Time, minSpeed float32) (map[string]float32, error) {
	var points []model.TrackPoint

	err := r.db.
		Raw("SELECT DISTINCT ON (icao_address) icao_address, heading FROM track_points WHERE time > ? AND speed >= ? ORDER BY icao_address, time DESC", since, minSpeed).
		Scan(&points).Error

	headings := make(map[string]float32, len(points))

	for _, point := range points {
		headings[point.IcaoAddress] = point.Heading
	}

	return headings, err
}
