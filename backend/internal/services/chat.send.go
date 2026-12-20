package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"app/internal/assistant"
	"app/internal/domains"
	"app/internal/utils"

	"github.com/google/uuid"
)

type ChatConversationWriter interface {
	CreateConversation(context.Context,uuid.UUID)(domains.ChatConversation,error)
	ReserveTurn(context.Context,uuid.UUID,uuid.UUID,uuid.UUID,string)(int64,json.RawMessage,error)
	CompletedTurn(context.Context,uuid.UUID,uuid.UUID,uuid.UUID)(*domains.ChatTurnData,error)
	CommitTurn(context.Context,uuid.UUID,uuid.UUID,uuid.UUID,int64,string,string,json.RawMessage,json.RawMessage,json.RawMessage)(domains.ChatTurnData,error)
}

type ownedAdvisoryScopeReader interface {
	OwnedAdvisoryScope(context.Context,uuid.UUID,uuid.UUID,uuid.UUID)(*domains.AdvisoryRunScope,error)
}

type recentChatQuestionsReader interface {
	RecentQuestions(context.Context,uuid.UUID,uuid.UUID,uuid.UUID)([]string,error)
}

type ConversationAnswerer interface {
	AnswerTurn(context.Context,assistant.Request,assistant.ConversationState)(assistant.Result,assistant.ConversationState,error)
}

type SentChatTurn struct {
	ConversationID string `json:"conversation_id"`
	UserMessageID string `json:"user_message_id"`
	AssistantMessageID string `json:"assistant_message_id"`
	assistant.Result
}

func (s *ChatService) EnableSend(writer ChatConversationWriter, answerer ConversationAnswerer) {
	s.writer, s.answerer = writer, answerer
}

func newChatTurnError(err error) error{
	switch{
	case errors.Is(err,domains.ErrChatConversationNotFound):
		return utils.NewAppError("CHAT_CONVERSATION_NOT_FOUND","Không tìm thấy cuộc trò chuyện",http.StatusNotFound,nil)
	case errors.Is(err,domains.ErrChatTurnConflict):
		return utils.NewAppError("CHAT_STATE_CHANGED","Có lượt chat khác vừa hoàn tất. Hãy thử gửi lại.",http.StatusConflict,nil)
	case errors.Is(err,domains.ErrChatClientIDConflict):
		return utils.NewAppError("CHAT_CLIENT_ID_REUSED","ID tin nhắn đã được dùng cho nội dung khác.",http.StatusConflict,nil)
	default:
		return err
	}
}

func (s *ChatService) CreateConversation(ctx context.Context,owner uuid.UUID)(domains.ChatConversation,error){
	if s.writer==nil{return domains.ChatConversation{}, utils.NewAppError("CHAT_SEND_DISABLED","Gửi tin nhắn chưa được bật",http.StatusServiceUnavailable,nil)}
	c,err:=s.writer.CreateConversation(ctx,owner)
	return c,newChatTurnError(err)
}

func (s *ChatService) SendMessage(ctx context.Context, owner, conversation, client uuid.UUID, content string)(SentChatTurn,error){
	content=strings.TrimSpace(content)
	if n:=utf8.RuneCountInString(content);n==0||n>2000||client==uuid.Nil{
		return SentChatTurn{},utils.NewAppError("VALIDATION_ERROR","Câu hỏi phải dài 1 đến 2.000 ký tự và có client_message_id hợp lệ",http.StatusBadRequest,nil)
	}
	if s.writer==nil||s.answerer==nil{return SentChatTurn{},utils.NewAppError("CHAT_SEND_DISABLED","Gửi tin nhắn chưa được bật",http.StatusServiceUnavailable,nil)}
	prior,err:=s.writer.CompletedTurn(ctx,owner,conversation,client)
	if err!=nil{return SentChatTurn{},newChatTurnError(err)}
	if prior!=nil{
		if prior.Content!=content{return SentChatTurn{},newChatTurnError(domains.ErrChatClientIDConflict)}
		return sentTurn(conversation,*prior)
	}
	version,raw,err:=s.writer.ReserveTurn(ctx,owner,conversation,client,content)
	if err!=nil{return SentChatTurn{},newChatTurnError(err)}
	var state assistant.ConversationState
	if err=json.Unmarshal(raw,&state);err!=nil{return SentChatTurn{},err}
	if state.MCP!=nil && state.MCP.Scope!=nil && state.MCP.Scope.LastRunID!="" {
		id,parseErr:=uuid.Parse(state.MCP.Scope.LastRunID)
		if reader,ok:=s.writer.(ownedAdvisoryScopeReader);ok && parseErr==nil {
			prior,loadErr:=reader.OwnedAdvisoryScope(ctx,owner,conversation,id)
			if loadErr!=nil { return SentChatTurn{},newChatTurnError(loadErr) }
			if prior!=nil {
				scope:=state.MCP.Scope
				scope.Areas,scope.Sector,scope.Year=prior.Areas,prior.Sector,prior.Year
				scope.ProfileCode,scope.BoundaryCode,scope.LegalAsOf=prior.ProfileCode,prior.BoundaryCode,prior.LegalAsOf
			}
		}
	}
	request:=assistant.Request{Question:content}
	if state.Market==nil && state.Pending==nil && assistant.CanUseMarketHistory(content) {
		if reader,ok:=s.writer.(recentChatQuestionsReader);ok {
			request.RecentQuestions,err=reader.RecentQuestions(ctx,owner,conversation,client)
			if err!=nil{return SentChatTurn{},newChatTurnError(err)}
		}
	}
	result,next,err:=s.answerer.AnswerTurn(ctx,request,state)
	if err!=nil{return SentChatTurn{},err}
	resultBytes,err:=json.Marshal(result)
	if err!=nil{return SentChatTurn{},err}
	stateBytes,err:=json.Marshal(next)
	if err!=nil{return SentChatTurn{},err}
	citations:=json.RawMessage("[]")
	if len(result.Evidence)>0{
		citations,err=json.Marshal(result.Evidence)
		if err!=nil{return SentChatTurn{},err}
	}
	var lines []string
	if result.Message!=""{lines=append(lines,result.Message)}
	for _,claim:=range result.Claims{lines=append(lines,claim.Text)}
	if len(lines)==0{lines=append(lines,"Trợ lý đã hoàn tất lượt tra cứu.")}
	saved,err:=s.writer.CommitTurn(ctx,owner,conversation,client,version,content,
		strings.Join(lines,"\n\n"),citations,resultBytes,stateBytes)
	if err!=nil{return SentChatTurn{},newChatTurnError(err)}
	return sentTurn(conversation,saved)
}

func sentTurn(conversation uuid.UUID,row domains.ChatTurnData)(SentChatTurn,error){
	var result assistant.Result
	if err:=json.Unmarshal(row.Result,&result);err!=nil{return SentChatTurn{},err}
	return SentChatTurn{
		ConversationID:conversation.String(),UserMessageID:strconv.FormatInt(row.UserMessageID,10),
		AssistantMessageID:strconv.FormatInt(row.AssistantMessageID,10),Result:result,
	},nil
}
