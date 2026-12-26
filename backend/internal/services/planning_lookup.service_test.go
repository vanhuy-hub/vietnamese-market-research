package services

import (
	"context"
	"errors"
	"math"
	"testing"

	"app/internal/domains"
)

type fakePlanningLookupRepository struct {
	inside bool
	pointChecked bool
	calls []int64
	failRun int64
	layers []domains.PlanningLookupLayer
	matches []domains.PlanningLookupFeature
}

func (r *fakePlanningLookupRepository) PointInDanang(context.Context, float64, float64) (bool,error) {
	r.pointChecked = true
	return r.inside,nil
}
func (r *fakePlanningLookupRepository) Layers(context.Context) ([]domains.PlanningLookupLayer,error) {
	return r.layers,nil
}
func (r *fakePlanningLookupRepository) PointFeatures(_ context.Context, run int64, _,_ float64, limit int32) ([]domains.PlanningLookupFeature,error) {
	r.calls=append(r.calls,run)
	if run == r.failRun { return nil, errors.New("internal test error") }
	return r.matches,nil
}

func TestPlanningLookupRejectsInvalidPoint(t *testing.T) {
	r:= &fakePlanningLookupRepository{}
	s:=NewPlanningLookupService(r)
	for _, p:=range [][2]float64{{math.NaN(),16},{181,16},{108,91},{108,math.Inf(1)}} {
		if _,err:=s.LookupPoint(context.Background(),p[0],p[1]);err==nil {
			t.Fatalf("accepted invalid point %v",p)
		}
	}
	if r.pointChecked {t.Fatal("invalid point called repository")}
}

func TestPlanningLookupOutOfScope(t *testing.T) {
	r:= &fakePlanningLookupRepository{}
	if _,err:=NewPlanningLookupService(r).LookupPoint(context.Background(),108.2,16.0);err==nil {
		t.Fatal("outside scope should fail")
	}
	if !r.pointChecked || len(r.calls)!=0 {
		t.Fatal("scope must be verified before planning lookup")
	}
}

func TestPlanningLookupStatusAndTruncation(t *testing.T) {
	run:=int64(9)
	r:= &fakePlanningLookupRepository{
		inside:true,
		layers:[]domains.PlanningLookupLayer{{LayerID:3},{LayerID:4,RunID:&run}},
		matches:make([]domains.PlanningLookupFeature,planningPointFeatureLimit+1),
	}
	result,err:=NewPlanningLookupService(r).LookupPoint(context.Background(),108.2,16.0)
	if err!=nil {t.Fatal(err)}
	if len(result.Layers)!=2 || result.Layers[0].Status!="not_imported" || result.Layers[1].Status!="matched" ||
		!result.Layers[1].Truncated || len(result.Layers[1].Features)!=planningPointFeatureLimit {
		t.Fatalf("unexpected result %#v",result)
	}
	if len(r.calls)!=1 || r.calls[0]!=run {t.Fatal("wrong run queried")}
	r.matches=nil
	result,err=NewPlanningLookupService(r).LookupPoint(context.Background(),108.2,16.0)
	if err!=nil || result.Layers[1].Status!="no_match" {t.Fatalf("empty match: %#v %v",result,err)}
}

func TestPlanningLookupPreservesSuccessfulLayers(t *testing.T) {
	first,second:=int64(9),int64(10)
	r:= &fakePlanningLookupRepository{
		inside:true,
		failRun:second,
		layers:[]domains.PlanningLookupLayer{{LayerID:3,RunID:&first},{LayerID:4,RunID:&second}},
		matches:[]domains.PlanningLookupFeature{{FeatureID:1}},
	}
	result,err:=NewPlanningLookupService(r).LookupPoint(context.Background(),108.2,16.0)
	if err!=nil {t.Fatal(err)}
	if len(result.Layers)!=2 || result.Layers[0].Status!="matched" || result.Layers[1].Status!="query_error" ||
		len(result.Layers[1].Features)!=0 {
		t.Fatalf("unexpected partial result %#v",result)
	}
}
