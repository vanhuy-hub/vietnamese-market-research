package handlers

import (
	"net/http"

	"app/internal/dto/response"
	"app/internal/middlewares"
	"app/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *ChatHandler) CreateConversation(ctx *gin.Context) {
	owner,ok:=middlewares.AccessUserID(ctx)
	if !ok { abortChatError(ctx,utils.NewAppError("UNAUTHORIZED","Cần đăng nhập",http.StatusUnauthorized,nil));return }
	conversation,err:=h.service.CreateConversation(ctx.Request.Context(),owner)
	if err!=nil{abortChatError(ctx,err);return}
	ctx.JSON(http.StatusCreated,response.Success(chatConversationResponse(conversation)))
}

func (h *ChatHandler) SendMessage(ctx *gin.Context) {
	owner,ok:=middlewares.AccessUserID(ctx)
	if !ok { abortChatError(ctx,utils.NewAppError("UNAUTHORIZED","Cần đăng nhập",http.StatusUnauthorized,nil));return }
	conversation,err:=uuid.Parse(ctx.Param("conversationID"))
	if err!=nil || conversation==uuid.Nil {abortChatInput(ctx,"conversation_id");return}
	ctx.Request.Body=http.MaxBytesReader(ctx.Writer,ctx.Request.Body,16<<10)
	var body struct {
		Content string `json:"content" binding:"required,max=2000"`
		ClientMessageID string `json:"client_message_id" binding:"required,uuid"`
	}
	if err:=ctx.ShouldBindJSON(&body);err!=nil{abortChatInput(ctx,"content/client_message_id");return}
	client,err:=uuid.Parse(body.ClientMessageID)
	if err!=nil||client==uuid.Nil{abortChatInput(ctx,"client_message_id");return}
	out,err:=h.service.SendMessage(ctx.Request.Context(),owner,conversation,client,body.Content)
	if err!=nil{abortChatError(ctx,err);return}
	ctx.JSON(http.StatusOK,response.Success(out))
}
