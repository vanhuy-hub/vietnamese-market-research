package repositories

import (
	"context"
	"encoding/json"
	"errors"

	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (repo *ChatRepository) CreateConversation(ctx context.Context, owner uuid.UUID) (domains.ChatConversation,error) {
	row,err:=repo.querier.CreateOwnedChatConversation(ctx,pgUUID(owner))
	if errors.Is(err,pgx.ErrNoRows) { return domains.ChatConversation{},domains.ErrChatConversationNotFound }
	return domains.ChatConversation{ID:row.ID,Title:row.Title,UpdatedAt:row.UpdatedAt.Time},err
}

// ReserveTurn durably records the user's message in a short transaction.
// The assistant runs after this transaction commits; no SQL lock is held during model I/O.
func (repo *ChatRepository) ReserveTurn(ctx context.Context, owner, conversation, client uuid.UUID, content string) (int64,json.RawMessage,error) {
	tx,err:=repo.pool.Begin(ctx)
	if err!=nil{return 0,nil,err}
	defer func(){_=tx.Rollback(context.WithoutCancel(ctx))}()
	q:=dbgen.New(tx)
	cid,uid,mid:=pgUUID(conversation),pgUUID(owner),pgUUID(client)
	_,err=q.LockOwnedChatConversation(ctx,dbgen.LockOwnedChatConversationParams{ConversationID:cid,UserID:uid})
	if errors.Is(err,pgx.ErrNoRows){return 0,nil,domains.ErrChatConversationNotFound}
	if err!=nil{return 0,nil,err}
	request,err:=q.GetOwnedChatUserTurn(ctx,dbgen.GetOwnedChatUserTurnParams{ConversationID:cid,UserID:uid,ClientMessageID:mid})
	if errors.Is(err,pgx.ErrNoRows){
		if _,err=q.InsertChatUserTurn(ctx,dbgen.InsertChatUserTurnParams{ConversationID:cid,Content:content,ClientMessageID:mid});err!=nil{return 0,nil,err}
		if err=q.TouchChatConversation(ctx,cid);err!=nil{return 0,nil,err}
	} else if err!=nil {
		return 0,nil,err
	} else if request.Content!=content {
		return 0,nil,domains.ErrChatClientIDConflict
	}
	snapshot,err:=q.GetOwnedChatState(ctx,dbgen.GetOwnedChatStateParams{UserID:uid,ConversationID:cid})
	if errors.Is(err,pgx.ErrNoRows){return 0,nil,domains.ErrChatConversationNotFound}
	if err!=nil{return 0,nil,err}
	if err=tx.Commit(ctx);err!=nil{return 0,nil,err}
	return snapshot.Version,snapshot.State,nil
}

func (repo *ChatRepository) RecentQuestions(ctx context.Context,owner,conversation,client uuid.UUID)([]string,error) {
	return repo.querier.ListRecentOwnedChatQuestions(ctx,dbgen.ListRecentOwnedChatQuestionsParams{
		UserID:pgUUID(owner), ConversationID:pgUUID(conversation), ClientMessageID:pgUUID(client),
	})
}

func (repo *ChatRepository) CompletedTurn(ctx context.Context, owner, conversation, client uuid.UUID) (*domains.ChatTurnData,error) {
	return completedTurn(ctx,repo.querier,owner,conversation,client)
}

func completedTurn(ctx context.Context,q dbgen.Querier,owner,conversation,client uuid.UUID)(*domains.ChatTurnData,error){
	row,err:=q.GetCompletedChatTurn(ctx,dbgen.GetCompletedChatTurnParams{
		UserID:pgUUID(owner),ConversationID:pgUUID(conversation),ClientMessageID:pgUUID(client),
	})
	if errors.Is(err,pgx.ErrNoRows){return nil,nil}
	if err!=nil{return nil,err}
	return &domains.ChatTurnData{UserMessageID:row.UserMessageID,AssistantMessageID:row.AssistantMessageID,Content:row.Content,Result:row.Result},nil
}

func (repo *ChatRepository) CommitTurn(ctx context.Context, owner, conversation, client uuid.UUID, version int64,
	content, answerText string, citations, result, state json.RawMessage,
)(domains.ChatTurnData,error){
	tx,err:=repo.pool.Begin(ctx)
	if err!=nil{return domains.ChatTurnData{},err}
	defer func(){ _=tx.Rollback(context.WithoutCancel(ctx)) }()
	q:=dbgen.New(tx)
	cid, uid:=pgUUID(conversation),pgUUID(owner)
	_,err=q.LockOwnedChatConversation(ctx,dbgen.LockOwnedChatConversationParams{ConversationID:cid,UserID:uid})
	if errors.Is(err,pgx.ErrNoRows){return domains.ChatTurnData{},domains.ErrChatConversationNotFound}
	if err!=nil{return domains.ChatTurnData{},err}
	duplicate,err:=completedTurn(ctx,q,owner,conversation,client)
	if err!=nil{return domains.ChatTurnData{},err}
	if duplicate!=nil{
		if duplicate.Content!=content{return domains.ChatTurnData{},domains.ErrChatClientIDConflict}
		return *duplicate,nil
	}
	snapshot,err:=q.GetOwnedChatState(ctx,dbgen.GetOwnedChatStateParams{ConversationID:cid,UserID:uid})
	if errors.Is(err,pgx.ErrNoRows){return domains.ChatTurnData{},domains.ErrChatConversationNotFound}
	if err!=nil{return domains.ChatTurnData{},err}
	if snapshot.Version!=version{return domains.ChatTurnData{},domains.ErrChatTurnConflict}
	reserved,err:=q.GetOwnedChatUserTurn(ctx,dbgen.GetOwnedChatUserTurnParams{
		ConversationID:cid,UserID:uid,ClientMessageID:pgUUID(client),
	})
	if err!=nil{return domains.ChatTurnData{},err}
	if reserved.Content!=content{return domains.ChatTurnData{},domains.ErrChatClientIDConflict}
	userID:=reserved.ID
	assistantID,err:=q.InsertChatAssistantTurn(ctx,dbgen.InsertChatAssistantTurnParams{
		ConversationID:cid,Content:answerText,ReplyToMessageID:userID,Citations:citations,AssistantResult:result,
	})
	if err!=nil{return domains.ChatTurnData{},err}
	if err=saveMCPAdvisory(ctx,q,owner,conversation,assistantID,result,citations);err!=nil{return domains.ChatTurnData{},err}
	if err=q.SaveChatConversationState(ctx,dbgen.SaveChatConversationStateParams{
		ConversationID:cid,StateVersion:version+1,State:state,
	}); err!=nil{return domains.ChatTurnData{},err}
	if err=q.TouchChatConversation(ctx,cid);err!=nil{return domains.ChatTurnData{},err}
	if err=tx.Commit(ctx);err!=nil{return domains.ChatTurnData{},err}
	return domains.ChatTurnData{UserMessageID:userID,AssistantMessageID:assistantID,Content:content,Result:result},nil
}
