package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Server) listServices(ctx *gin.Context) {
	services, err := s.services.ListActive(ctx)
	if err != nil {
		fail(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, mapSlice(services, newServiceResponse))
}

func (s *Server) listMasters(ctx *gin.Context) {
	masters, err := s.masters.ListActive(ctx)
	if err != nil {
		fail(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, mapSlice(masters, newMasterResponse))
}
