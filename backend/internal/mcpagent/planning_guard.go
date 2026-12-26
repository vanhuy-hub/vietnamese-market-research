package mcpagent

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Coordinate data must come from the user, or from a point token returned by
// the trusted MCP resolver. The model must never guess a point from an address.
var planningNumber = regexp.MustCompile(`[-+]?[0-9]+(?:\.[0-9]+)?`)

func planningCallAllowed(question string, call *functionCall) bool {
	if call == nil || call.Name != "get_planning_at_point" {
		return true
	}
	var in struct {
		PointToken string `json:"point_token"`
		Longitude *float64 `json:"longitude"`
		Latitude *float64 `json:"latitude"`
		Origin string `json:"origin"`
	}
	if json.Unmarshal(call.Args,&in)!=nil { return false }
	if strings.TrimSpace(in.PointToken)!="" {
		// Server validates token signature, scope and expiry.
		return in.Longitude==nil && in.Latitude==nil
	}
	if in.Origin!="user_coordinates" || in.Longitude==nil || in.Latitude==nil { return false }
	lon,lat:=*in.Longitude,*in.Latitude
	if math.IsNaN(lon)||math.IsNaN(lat)||math.IsInf(lon,0)||math.IsInf(lat,0) { return false }
	// Match exact numeric literals from the current user question; never use
	// the model's prose or digits from past tool results.
	foundLon,foundLat:=false,false
	for _, token:=range planningNumber.FindAllString(question,-1) {
		value,err:=strconv.ParseFloat(token,64)
		if err!=nil { continue }
		if value==lon { foundLon=true }
		if value==lat { foundLat=true }
	}
	return foundLon && foundLat
}
