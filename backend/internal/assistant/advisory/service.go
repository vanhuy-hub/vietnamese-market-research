// Package advisory handles preliminary, evidence-bound location screening.
// It neither authorizes an investment nor evaluates a specific parcel.
package advisory

import (
 "context"
 "time"

 "app/internal/assistant/advisory/composer"
 "app/internal/assistant/advisory/planner"
 "app/internal/assistant/advisory/scoring"
 turnplanner "app/internal/assistant/planner"
)

type Context struct {
 Mode string `json:"mode,omitempty"`
 Criteria []turnplanner.Criterion `json:"criteria,omitempty"`
 ProjectArea string `json:"project_area,omitempty"`
 Budget string `json:"budget,omitempty"`
 Workers string `json:"workers,omitempty"`
 LegalAsOf string `json:"legal_as_of,omitempty"`
 Sector string `json:"sector"`
 AreaNames []string `json:"area_names,omitempty"`
 BoundaryCode string `json:"boundary_code"`
 Year int16 `json:"year,omitempty"`
}

type Candidate struct {
 Name string `json:"name"`
 Assessment *scoring.Candidate `json:"assessment,omitempty"`
}
type Report struct {
 Mode string `json:"mode"`
 Sector string `json:"sector"`
 ProfileCode string `json:"profile_code,omitempty"`
 ProfileVersion string `json:"profile_version,omitempty"`
 Year int16 `json:"year,omitempty"`
 Focus []string `json:"focus,omitempty"`
 BoundaryCode string `json:"boundary_code"`
 Candidates []Candidate `json:"candidates"`
}

type Service struct {
 Planner planner.Client
 Composer composer.Client
}

func (s Service) Plan(ctx context.Context, question string, areas []string) planner.Output {
 in := planner.Input{Question:question,AreaNames:areas}
 p:=planner.Output{Mode:"area_snapshot",Sector:"unknown",Criteria:[]string{"locality_population","active_enterprises"}}
 if len(areas)>1 { p.Mode="area_comparison" }
 if planner.MentionsLogistics(question) {
  p.Sector="logistics"
  p.Criteria=append(p.Criteria,"freight_volume","major_road_presence","port_presence")
 }
 if s.Planner!=nil {
  call, cancel:=context.WithTimeout(ctx,3*time.Second)
  suggested,err:=s.Planner.Plan(call,in)
  cancel()
  // Provider can focus presentation/direct ancillary evidence, not erase a
  // known sector, change candidate count, or change the scoring profile.
  if err==nil && planner.Validate(suggested,in)==nil && suggested.Sector==p.Sector {
   return suggested
  }
 }
 return p
}

// Order selects presentation order only; unselected and necessary findings
// are always kept, after the selected IDs. No generated text reaches the API.
func (s Service) Order(ctx context.Context,findings []composer.Finding) []string {
 original:=make([]string,0,len(findings))
 for _,f:=range findings{original=append(original,f.ID)}
 if s.Composer==nil || len(findings)==0 || len(findings)>12 {return original}
 in:=composer.Input{Findings:findings}
 call,cancel:=context.WithTimeout(ctx,3*time.Second)
 out,err:=s.Composer.Compose(call,in)
 cancel()
 if err!=nil || composer.Validate(in,out)!=nil {return original}
 seen:=map[string]bool{}
 ordered:=make([]string,0,len(findings))
 for _,id:=range out.FindingIDs {seen[id]=true;ordered=append(ordered,id)}
 for _,id:=range original {if !seen[id] {ordered=append(ordered,id)}}
 return ordered
}

