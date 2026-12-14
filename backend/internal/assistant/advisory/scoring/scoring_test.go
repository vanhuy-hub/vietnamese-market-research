package scoring

import("math";"testing")

func TestLogisticsHardConstraintsAndCoverage(t *testing.T) {
 profile := LogisticsV1()
 v := 10.0
 obs := []Observation{
  {Code:"freight_volume", Status:Available, Value:&v, Peer:[]float64{6,10,10,15}},
  {Code:"active_enterprises", Status:Available, Value:&v, Peer:[]float64{9,10,11}},
 }
 result := Evaluate(profile,obs,nil)
 if result.Status != InsufficientData || result.Score != nil || result.ProvisionalScore == nil || math.Abs(*result.ProvisionalScore-50)>1e-9 || math.Abs(result.Coverage-.6)>1e-9 || len(result.Constraints)!=3 { t.Fatalf("unexpected unknown constraints: %+v",result) }
 constraints := []Constraint{{Code:"site_planning",Status:Pass},{Code:"environmental_permits",Status:Pass},{Code:"site_land_and_utilities",Status:Pass}}
 result = Evaluate(profile,obs,constraints)
 if result.Status != Rankable || result.Score==nil || math.Abs(*result.Score-50)>1e-9 || result.ProvisionalScore!=nil { t.Fatalf("unexpected passing result: %+v",result) }
 result = Evaluate(profile,obs[:1],constraints)
 if result.Status != InsufficientData || result.Score!=nil { t.Fatalf("ranked low coverage: %+v",result) }
 constraints[0].Status=Fail
 result = Evaluate(profile,obs,constraints)
 if result.Status!=Excluded || result.Score!=nil || result.ProvisionalScore!=nil { t.Fatalf("scored a failed constraint: %+v",result) }
}

func TestComparableCohortAndTies(t *testing.T) {
 for _, tc := range []struct { peer []float64; direction string; want float64; ok bool }{
  {[]float64{3,5},HigherBetter,0,false},
  {[]float64{1,2,3},HigherBetter,0,false},
  {[]float64{1,5,math.NaN()},HigherBetter,0,false},
  {[]float64{5,5,5},HigherBetter,50,true},
  {[]float64{5,5,7,8,10},HigherBetter,12.5,true},
  {[]float64{5,5,7,8,10},LowerBetter,87.5,true},
 } {
  got,ok := percentile(5,tc.peer,3,tc.direction)
  if ok!=tc.ok || got!=tc.want { t.Fatalf("peer %v %s got %v,%v want %v,%v",tc.peer,tc.direction,got,ok,tc.want,tc.ok) }
 }
}

func TestIncompatibleAndDistinctWeights(t *testing.T) {
 value := 5.0
 profile:=Profile{Criteria:[]Criterion{{Code:"required",Direction:HigherBetter,Weight:.1,Required:true},{Code:"other",Direction:HigherBetter,Weight:.9}}}
 obs:=[]Observation{
  {Code:"required",Status:Incompatible,Value:&value,Peer:[]float64{1,5,6}},
  {Code:"other",Status:Available,Value:&value,Peer:[]float64{1,5,6}},
 }
 got:=Evaluate(profile,obs,nil)
 if got.Coverage!=.9 || got.Score!=nil || got.Criteria[0].Percentile!=nil { t.Fatalf("unexpected %+v",got) }
 obs=append(obs,obs[1])
 got=Evaluate(profile,obs,nil)
 if got.Coverage!=0 || got.Criteria[1].Status!=Incompatible { t.Fatalf("duplicate data: %+v",got) }
}

