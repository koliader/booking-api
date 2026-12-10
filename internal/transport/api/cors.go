package api

import (
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// corsPolicy lets the listed origins call the API from a browser. With none
// listed, no cross-origin headers are sent and browsers block such calls.
func corsPolicy(origins []string) gin.HandlerFunc {
	if len(origins) == 0 {
		return func(ctx *gin.Context) { ctx.Next() }
	}
	return cors.New(cors.Config{
		AllowOrigins:  origins,
		AllowMethods:  []string{"GET", "POST", "PUT", "PATCH"},
		AllowHeaders:  []string{"Content-Type", "Authorization"},
		ExposeHeaders: []string{"Retry-After"},
		MaxAge:        12 * time.Hour,
	})
}
