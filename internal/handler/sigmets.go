package handler

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h handlers) sigmets(ctx *gin.Context) {
	sigmets, err := h.Sigmets.Current()
	if err != nil {
		log.Printf("SIGMETs: %v", err)
		message(ctx, http.StatusBadGateway, "Weather warnings are not available right now")
		return
	}

	ctx.JSON(http.StatusOK, sigmets)
}
