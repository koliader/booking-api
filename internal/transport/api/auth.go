package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

type loginRequest struct {
	Login    string `json:"login" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type loginResponse struct {
	AccessToken string    `json:"access_token"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func (s *Server) login(ctx *gin.Context) {
	var req loginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	t, err := s.auth.Login(ctx, req.Login, req.Password)
	if err != nil {
		fail(ctx, err)
		return
	}
	log.Info().Msg("admin signed in")
	ctx.JSON(http.StatusOK, loginResponse{AccessToken: t.AccessToken, ExpiresAt: t.ExpiresAt.UTC()})
}
