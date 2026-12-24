package handler

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// health answers 503 when the map or the history is not being updated, for an uptime monitor.
func (h handlers) health(ctx *gin.Context) {
	timeout, cancel := context.WithTimeout(ctx.Request.Context(), 2*time.Second)
	defer cancel()

	if err := h.Database.PingContext(timeout); err != nil {
		log.Printf("Health: database: %v", err)
		message(ctx, http.StatusServiceUnavailable, "The database is not reachable")
		return
	}

	if err := h.Tracking.Check(time.Now()); err != nil {
		message(ctx, http.StatusServiceUnavailable, err.Error())
		return
	}

	message(ctx, http.StatusOK, "ok")
}
