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

func saveMCPAdvisory(ctx context.Context,q *dbgen.Queries, owner, conversation uuid.UUID, messageID int64,
	raw, evidence json.RawMessage,
) error {
	var result struct {
		RunID string `json:"mcp_run_id"`
		AsOf string `json:"as_of"`
		Report *struct {
			Mode string `json:"mode"`
			Sector string `json:"sector"`
			Year int16 `json:"year"`
			ProfileCode string `json:"profile_code"`
			ProfileVersion string `json:"profile_version"`
			BoundaryCode string `json:"boundary_code"`
			Focus []string `json:"focus"`
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"investment"`
	}
	if err:=json.Unmarshal(raw,&result);err!=nil { return err }
	if result.RunID=="" { return nil }
	run,err:=uuid.Parse(result.RunID)
	r:=result.Report
	if err!=nil || run==uuid.Nil || r==nil || len(r.Candidates)<1 || len(r.Candidates)>4 {
		return errors.New("invalid archived MCP advisory result")
	}
	scores,err:=json.Marshal(r.Candidates)
	if err!=nil { return err }
	brief,err:=json.Marshal(map[string]any{"mode":r.Mode,"sector":r.Sector,"focus":r.Focus})
	if err!=nil { return err }
	n,err:=q.SaveOwnedAdvisoryRun(ctx,dbgen.SaveOwnedAdvisoryRunParams{
		RunID:pgUUID(run),ConversationID:pgUUID(conversation),UserID:pgUUID(owner),MessageID:messageID,
		BriefJson:brief,ProfileCode:r.ProfileCode,ProfileVersion:r.ProfileVersion,
		BoundaryCode:r.BoundaryCode,DataYear:r.Year,LegalAsOf:result.AsOf,EvidenceJson:evidence,ScoresJson:scores,
	})
	if err!=nil { return err }
	if n!=1 { return errors.New("could not archive exactly one owned MCP advisory run") }
	return q.SaveAdvisoryCandidateResults(ctx,dbgen.SaveAdvisoryCandidateResultsParams{RunID:pgUUID(run),Candidates:scores})
}

func (repo *ChatRepository) OwnedAdvisoryScope(ctx context.Context,owner,conversation,run uuid.UUID) (*domains.AdvisoryRunScope,error) {
	row,err:=repo.querier.GetOwnedAdvisoryRun(ctx,dbgen.GetOwnedAdvisoryRunParams{
		RunID:pgUUID(run),ConversationID:pgUUID(conversation),UserID:pgUUID(owner),
	})
	if errors.Is(err,pgx.ErrNoRows) { return nil,nil }
	if err!=nil { return nil,err }
	var candidates []struct { Name string `json:"name"` }
	var brief struct { Sector string `json:"sector"` }
	if err=json.Unmarshal(row.ScoresJson,&candidates);err!=nil { return nil,err }
	if err=json.Unmarshal(row.BriefJson,&brief);err!=nil { return nil,err }
	out:=&domains.AdvisoryRunScope{Sector:brief.Sector,BoundaryCode:row.BoundaryCode,ProfileCode:row.ProfileCode}
	if row.ProfileCode!="" && row.ProfileVersion!="" { out.ProfileCode += "-"+row.ProfileVersion }
	if row.DataYear!=nil { out.Year=*row.DataYear }
	if row.LegalAsOf.Valid { out.LegalAsOf=row.LegalAsOf.Time.Format("2006-01-02") }
	for _, c:=range candidates { out.Areas=append(out.Areas,c.Name) }
	return out,nil
}
