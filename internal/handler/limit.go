package handler

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// Per client address. A page needs a few requests per click, but a mobile network puts many people behind one address.
	maxRequests   = 300
	requestWindow = time.Minute
	// Requests that read a lot of track_points, of all clients together
	maxHeavyRequests = 4
	heavyWait        = 10 * time.Second
)

// limitRequests answers 429 to an address that sent more than limit requests in the current window.
func limitRequests(limit int, window time.Duration) gin.HandlerFunc {
	var lock sync.Mutex
	var end time.Time
	var counts map[string]int

	return func(ctx *gin.Context) {
		address, now := ctx.ClientIP(), time.Now()

		lock.Lock()
		if now.After(end) {
			end, counts = now.Add(window), make(map[string]int)
		}
		counts[address]++
		tooMany := counts[address] > limit
		lock.Unlock()

		if tooMany {
			ctx.Header("Retry-After", "60")
			message(ctx, http.StatusTooManyRequests, "Too many requests, try again in a minute")
			ctx.Abort()
		}
	}
}

// limitConcurrent lets limit requests run at once. Others wait, and get 503 when that takes too long.
func limitConcurrent(limit int, wait time.Duration) gin.HandlerFunc {
	running := make(chan struct{}, limit)

	return func(ctx *gin.Context) {
		timeout := time.NewTimer(wait)
		defer timeout.Stop()

		select {
		case running <- struct{}{}:
			defer func() { <-running }()
			ctx.Next()
		case <-ctx.Request.Context().Done():
			ctx.Abort()
		case <-timeout.C:
			message(ctx, http.StatusServiceUnavailable, "The server is busy, try again soon")
			ctx.Abort()
		}
	}
}
