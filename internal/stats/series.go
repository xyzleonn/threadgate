package stats

import (
	"context"
	"errors"
	"time"

	"schleuse/internal/store"
)

// Range is a traffic history range.
type Range string

// Supported ranges.
const (
	Range24h Range = "24h"
	Range7d  Range = "7d"
	Range30d Range = "30d"
)

// ErrBadRange is returned for unknown ranges.
var ErrBadRange = errors.New("unknown range")

// Point is one bar in a traffic chart.
type Point struct {
	T  time.Time
	Rx int64
	Tx int64
}

// Series is a traffic history.
type Series struct {
	Range  Range
	Bucket string // "hour" or "day"
	Points []Point
}

// Traffic returns the history for a range, with gaps filled with zeros.
// 24h uses hourly buckets ending with the current hour; 7d and 30d use
// calendar days in loc ending with today. deviceID 0 means all devices.
func Traffic(ctx context.Context, q store.DBTX, r Range, deviceID int64, now time.Time, loc *time.Location) (Series, error) {
	now = now.In(loc)
	var (
		starts []time.Time
		bucket string
	)
	switch r {
	case Range24h:
		bucket = "hour"
		cur := now.Truncate(time.Hour)
		for i := 23; i >= 0; i-- {
			starts = append(starts, cur.Add(-time.Duration(i)*time.Hour))
		}
	case Range7d, Range30d:
		bucket = "day"
		days := 7
		if r == Range30d {
			days = 30
		}
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		for i := days - 1; i >= 0; i-- {
			starts = append(starts, today.AddDate(0, 0, -i))
		}
	default:
		return Series{}, ErrBadRange
	}

	end := starts[len(starts)-1]
	if bucket == "hour" {
		end = end.Add(time.Hour)
	} else {
		end = end.AddDate(0, 0, 1)
	}
	hours, err := store.HourlyTraffic(ctx, q, starts[0], end, deviceID)
	if err != nil {
		return Series{}, err
	}

	points := make([]Point, len(starts))
	for i, s := range starts {
		points[i].T = s
	}
	// Hour rows are UTC hour starts. For days, find the local day each
	// hour falls into. Time zones with 30-minute offsets put an hour
	// into the day of its start, which is good enough for a chart.
	for h, v := range hours {
		t := time.Unix(h, 0).In(loc)
		idx := -1
		for i := len(starts) - 1; i >= 0; i-- {
			if !t.Before(starts[i]) {
				idx = i
				break
			}
		}
		if idx >= 0 {
			points[idx].Rx += v.Rx
			points[idx].Tx += v.Tx
		}
	}
	return Series{Range: r, Bucket: bucket, Points: points}, nil
}
