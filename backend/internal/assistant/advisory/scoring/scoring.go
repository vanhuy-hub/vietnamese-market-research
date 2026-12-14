// Package scoring evaluates comparable, evidence-backed advisory observations.
package scoring

import "math"

const (
 Available = "available"
 Unavailable = "unavailable"
 Incompatible = "incompatible"
 Pass = "pass"
 Fail = "fail"
 Unknown = "unknown"
 Rankable = "rankable"
 InsufficientData = "insufficient_data"
 Excluded = "excluded"
 HigherBetter = "higher_better"
 LowerBetter = "lower_better"
)

// Comparability (boundary, year, unit, dimension, distinct peer IDs and cohort
// definition) must be checked by the caller before marking an observation available.
type Observation struct {
 Code string
 Value *float64
 Peer []float64 // Include this candidate exactly once; equal values for other peers are allowed.
 Status string
 EvidenceIDs []string
}

type Criterion struct {
 Code, Direction string
 Weight float64
 Required bool
}

type Profile struct {
 Code, Version string
 Criteria []Criterion
 MinSample int
 RequiredConstraints []string
}

type Constraint struct {
 Code string `json:"code"`
 Status string `json:"status"`
 Reason string `json:"reason,omitempty"`
 EvidenceIDs []string `json:"evidence_ids,omitempty"`
}

type CriterionResult struct {
 Code string `json:"code"`
 Status string `json:"status"`
 Weight float64 `json:"weight"`
 RawValue *float64 `json:"raw_value,omitempty"`
 Percentile *float64 `json:"percentile,omitempty"`
 Contribution *float64 `json:"contribution,omitempty"`
 SampleSize int `json:"sample_size,omitempty"`
 EvidenceIDs []string `json:"evidence_ids,omitempty"`
}

type Candidate struct {
 Score *float64 `json:"score,omitempty"` // 0–100, normalized by the weight with usable data.
 ProvisionalScore *float64 `json:"provisional_score,omitempty"`
 Coverage float64 `json:"coverage"` // 0–1, relative to all criterion weights.
 Status string `json:"status"`
 Criteria []CriterionResult `json:"criteria"`
 Constraints []Constraint `json:"constraints"`
}

func LogisticsV1() Profile {
 return Profile{
  Code: "logistics", Version: "v1", MinSample: 3,
  RequiredConstraints: []string{"site_planning","environmental_permits","site_land_and_utilities"},
  Criteria: []Criterion{
   {Code:"freight_volume", Direction:HigherBetter, Weight:0.40},
   {Code:"active_enterprises", Direction:HigherBetter, Weight:0.20},
   {Code:"locality_population", Direction:HigherBetter, Weight:0.10},
   {Code:"major_road_presence", Direction:HigherBetter, Weight:0.10},
   {Code:"port_presence", Direction:HigherBetter, Weight:0.10},
   {Code:"land_cost", Direction:LowerBetter, Weight:0.10},
  },
 }
}

// Evaluate never reports a score for candidates with failed or unknown hard
// constraints, missing required criteria, or less than 60% weighted coverage.
func Evaluate(profile Profile, observations []Observation, constraints []Constraint) Candidate {
 cand := Candidate{Status:InsufficientData, Criteria:make([]CriterionResult,0,len(profile.Criteria)), Constraints:make([]Constraint,0,len(constraints))}
 hardPass, hardFail := checkConstraints(&cand, profile.RequiredConstraints, constraints)
 if hardFail { cand.Status = Excluded }
 minN := profile.MinSample
 if minN < 3 { minN = 3 }
 byCode := make(map[string]Observation)
 duplicates := make(map[string]bool)
 for _, o := range observations {
  if _, ok := byCode[o.Code]; ok { duplicates[o.Code] = true }
  byCode[o.Code] = o
 }
 requiredPass, profileOK := true, true
 seen := make(map[string]bool)
 var total, usable, weighted float64
 for _, c := range profile.Criteria {
  if c.Code == "" || seen[c.Code] || !finite(c.Weight) || c.Weight <= 0 || (c.Direction != HigherBetter && c.Direction != LowerBetter) {
   profileOK = false
   continue
  }
  seen[c.Code] = true
  o := byCode[c.Code]
  item := CriterionResult{Code:c.Code, Weight:c.Weight, Status:Unavailable}
  total += c.Weight
  if duplicates[c.Code] || o.Status == Incompatible {
   item.Status = Incompatible
  } else {
   item.EvidenceIDs = append([]string(nil), o.EvidenceIDs...)
   if o.Status == Available && o.Value != nil {
    item.SampleSize = len(o.Peer)
    if score, ok := percentile(*o.Value, o.Peer, minN, c.Direction); ok {
     item.Status, item.Percentile = Available, &score
     raw:=*o.Value
     item.RawValue=&raw
     usable += c.Weight
     weighted += c.Weight * score
    }
   }
  }
  if c.Required && item.Percentile == nil { requiredPass = false }
  cand.Criteria = append(cand.Criteria,item)
 }
 if !profileOK || !finite(total) || total <= 0 || !finite(weighted) { return cand }
 cand.Coverage = usable / total
 if hardFail || !requiredPass || usable <= 0 || cand.Coverage < 0.60-1e-12 { return cand }
 score := weighted / usable
 for i:=range cand.Criteria {
  item:=&cand.Criteria[i]
  if item.Percentile!=nil {
   part:=*item.Percentile*item.Weight/usable
   item.Contribution=&part
  }
 }
 if !hardPass { cand.ProvisionalScore = &score; return cand }
 cand.Score, cand.Status = &score, Rankable
 return cand
}

func checkConstraints(cand *Candidate, required []string, supplied []Constraint) (bool,bool) {
 pass, fail := true, false
 seen := make(map[string]int)
 for _, c := range supplied {
  if c.Code == "" { pass = false; continue }
  c.EvidenceIDs = append([]string(nil),c.EvidenceIDs...)
  if c.Status != Pass && c.Status != Fail { c.Status = Unknown }
  if c.Status == Fail { fail = true }
  if i, exists := seen[c.Code]; exists {
   pass = false
   old := &cand.Constraints[i]
   if old.Status != Fail && c.Status == Fail { *old = c } else if old.Status != Fail { old.Status = Unknown }
   continue
  }
  if c.Status != Pass { pass = false }
  seen[c.Code] = len(cand.Constraints)
  cand.Constraints = append(cand.Constraints,c)
 }
 for _, code := range required {
  if _, exists := seen[code]; exists { continue }
  pass = false
  seen[code] = len(cand.Constraints)
  cand.Constraints = append(cand.Constraints,Constraint{Code:code,Status:Unknown,Reason:"missing assessment"})
 }
 return pass,fail
}

// Percentile is a stable midrank in [0,100]; a completely tied cohort scores 50.
func percentile(value float64, peer []float64, minN int, direction string) (float64,bool) {
 if !finite(value) || len(peer) < minN { return 0,false }
 var less,equal int
 for _, v := range peer {
  if !finite(v) { return 0,false }
  if v < value { less++ }
  if v == value { equal++ }
 }
 if equal == 0 { return 0,false }
 mid := (float64(less) + float64(equal-1)/2) * 100 / float64(len(peer)-1)
 if direction == LowerBetter { mid = 100 - mid }
 return mid,true
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v,0) }

