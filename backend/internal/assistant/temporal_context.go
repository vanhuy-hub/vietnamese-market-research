package assistant

import (
	"regexp"
)

var legalTemporalDatePattern = regexp.MustCompile("\\b(?:co hieu luc|con hieu luc|ap dung|xet hieu luc|hieu luc)(?: tai| vao| den| tu)? ngay (" + foldedDateToken + ")\\b")

func explicitLegalQuestionDate(text string) (string, error) {
	value := slot(legalTemporalDatePattern, text)
	if value == "" {
		return "", nil
	}
	return dateFromFolded(value)
}

func profileHasOSM(sections []ProfileSection) bool {
	for _, section := range sections {
		switch section {
		case profileNatural, profileLand, profileWater, profileUtilities, profileEnvironment, profileInfrastructure:
			return true
		}
	}
	return false
}

func inheritTemporalContext(req Request, state ConversationState) Request {
	prior := state.TemporalScope
	if prior == nil || state.LastIntent == IntentLegalLookup {
		return req
	}
	text := foldQuestion(req.Question)
	contextual := CanUseMarketHistory(req.Question) || osmRadiusFollowPattern.MatchString(req.Question) ||
		hasPhrase(text, "chi tiet so", "phuong nay", "xa nay", "dia ban nay", "tai do", "anh chup do")
	if !contextual {
		return req
	}
	scope, problem := inputTemporalScope(req)
	if problem != "" {
		return req
	}
	supplied := req.TemporalScope
	if supplied == nil || supplied.BoundaryAsOf == "" {
		if prior.BoundaryCode != "" {
			scope.BoundaryCode = prior.BoundaryCode
		}
		if prior.BoundaryAsOf != "" {
			scope.BoundaryAsOf = prior.BoundaryAsOf
			req.boundaryDateFromContext = true
		}
	}
	if supplied == nil || supplied.DataAsOf == "" && supplied.SnapshotID == 0 {
		scope.DataAsOf, scope.SnapshotID = prior.DataAsOf, prior.SnapshotID
	}
	if hasPhrase(text, "hien nay", "hien tai", "bay gio", "du lieu moi nhat") {
		scope.DataAsOf, scope.SnapshotID = "", 0
	}
	req.BoundaryCode, req.TemporalScope = scope.BoundaryCode, nonemptyTemporalScope(scope)
	return req
}

func currentTemporalRequest(req Request, state ConversationState) (Request, bool) {
	req.BoundaryCode, req.TemporalScope = "", nil
	req.Year, req.FromYear, req.ToYear = 0, 0, 0
	req.FeatureID, req.OSMAnchorFeatureID = 0, 0
	m := state.Market
	if m == nil || len(m.Areas) != 1 {
		return req, false
	}
	area := m.Areas[0]
	previousCode := area.BoundaryCode
	if previousCode == "" && state.TemporalScope != nil {
		previousCode = state.TemporalScope.BoundaryCode
	}
	// An old ward name may designate a different locality after merger.
	if area.AdminLevel == 3 && previousCode != "" && previousCode != boundaryAfter2025 {
		return req, false
	}
	if req.AreaName == "" && len(req.AreaNames) == 0 {
		req.AreaName = areaQuery(area)
	}
	switch state.LastIntent {
	case IntentAreaSnapshot:
		req.IndicatorCode, req.IndicatorCodes = m.IndicatorCode, append([]string(nil), m.IndicatorCodes...)
		if req.IndicatorCode == "" && len(req.IndicatorCodes) == 0 {
			return req, false
		}
		req.MarketHint = IntentAreaSnapshot
	case IntentAreaProfile:
		req.MarketHint, req.ProfileSections = IntentAreaProfile, m.ProfileSections
	case IntentLocalityOverview, IntentLocalityNeighbors, IntentGeographyLookup:
		req.MarketHint = state.LastIntent
	case IntentOSMFact, IntentOSMFeatureList, IntentOSMFeatureDetail:
		req.MarketHint = state.LastIntent
		if req.MarketHint == IntentOSMFeatureDetail {
			req.MarketHint = IntentOSMFeatureList
		}
		req.OSMFeatureTypes = append([]string(nil), m.OSMFeatureTypes...)
		if len(req.OSMFeatureTypes) == 0 {
			return req, false
		}
	default:
		return req, false
	}
	return req, true
}

func advanceTemporalState(state *ConversationState, answer Result) {
	scope := answer.TemporalScope
	if scope != nil {
		selected := *scope
		if state.TemporalScope != nil && state.TemporalScope.BoundaryCode != "" && selected.BoundaryCode != "" &&
			state.TemporalScope.BoundaryCode != selected.BoundaryCode {
			state.Area, state.Market = nil, nil
		}
		state.TemporalScope = &selected
	} else if answer.Status == "answered" || answer.Status == "insufficient_evidence" {
		state.TemporalScope = nil
	}
}
