package handlers

import (
	"context"
	"time"
	"errors"
	"net/http"

	"app/internal/dto/response"
	"app/internal/legalreader"
	"app/internal/utils"

	"github.com/gin-gonic/gin"
)

type LegalReaderHandler struct { service *legalreader.Service }

func NewLegalReaderHandler(s *legalreader.Service) *LegalReaderHandler {return &LegalReaderHandler{s}}

func (h *LegalReaderHandler) List(c *gin.Context) {
	ctx,cancel:=context.WithTimeout(c.Request.Context(),5*time.Second)
	defer cancel()
	out,err:=h.service.List(ctx,c.Query("province_code"),c.Query("boundary_code"))
	h.respond(c,out,err)
}

func (h *LegalReaderHandler) Detail(c *gin.Context) {
	ctx,cancel:=context.WithTimeout(c.Request.Context(),5*time.Second)
	defer cancel()
	out,err:=h.service.Detail(ctx,c.Param("key"))
	h.respond(c,out,err)
}

func (h *LegalReaderHandler) Section(c *gin.Context) {
	ctx,cancel:=context.WithTimeout(c.Request.Context(),5*time.Second)
	defer cancel()
	out,err:=h.service.Section(ctx,c.Param("key"),c.Param("sectionKey"))
	h.respond(c,out,err)
}

func (h *LegalReaderHandler) respond(c *gin.Context,out any,err error) {
	switch {
	case err==nil:
		c.JSON(http.StatusOK,response.Success(out))
	case errors.Is(err,legalreader.ErrInvalid):
		_ = c.Error(utils.NewAppError("LEGAL_READER_INPUT","Địa bàn, mã văn bản hoặc mục đọc không hợp lệ",http.StatusBadRequest,nil))
	case errors.Is(err,legalreader.ErrNotFound):
		_ = c.Error(utils.NewAppError("LEGAL_SOURCE_NOT_FOUND","Chưa tìm thấy văn bản hoặc mục đọc",http.StatusNotFound,nil))
	default:
		_ = c.Error(utils.NewAppError("LEGAL_READER_FAILED","Không thể mở văn bản lúc này",http.StatusInternalServerError,nil))
	}
}

