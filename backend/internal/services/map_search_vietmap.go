package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

var (
	errMapProviderUnavailable = errors.New("map provider unavailable")
	errMapProviderRate = errors.New("map provider limit reached")
)

type vietmapBoundary struct {
	Type int `json:"type"`
	Name string `json:"name"`
	FullName string `json:"full_name"`
}

type vietmapSuggestion struct {
	RefID string `json:"ref_id"`
	Name string `json:"name"`
	Address string `json:"address"`
	Display string `json:"display"`
	Boundaries []vietmapBoundary `json:"boundaries"`
	Categories []json.RawMessage `json:"categories"`
 EntryPoints []json.RawMessage `json:"entry_points"`
}

type vietmapPoint struct {
 HouseNumber json.RawMessage `json:"hs_num"`
 Street string `json:"street"`
 City string `json:"city"`
 District string `json:"district"`
 Ward string `json:"ward"`
	Name string `json:"name"`
	Display string `json:"display"`
	Lat *float64 `json:"lat"`
	Lng *float64 `json:"lng"`
}

type vietmapIPBudget struct {
	limit *rate.Limiter
	last time.Time
}

// In-memory per-instance budget. The provider's account quota remains the
// authoritative limit across replicas and any independent geocoding scripts.
type vietmapClient struct {
	key string
	http *http.Client
	searchRate, placeRate *rate.Limiter
	mu sync.Mutex
	clients map[string]*vietmapIPBudget
	placeDailyLimit, placeDailyCount int
	placeDay string
	cooldown time.Time
}

func newVietmapClient(key string, dailyLimit int) *vietmapClient {
	if strings.TrimSpace(key) == "" { return nil }
	return &vietmapClient{
		key: strings.TrimSpace(key),
		http: &http.Client{Timeout:4*time.Second, CheckRedirect:func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		searchRate: rate.NewLimiter(rate.Limit(2), 3), // 120/min typical steady state
		placeRate: rate.NewLimiter(rate.Limit(1), 2),
		clients: make(map[string]*vietmapIPBudget), placeDailyLimit:dailyLimit,
	}
}

func (v *vietmapClient) available() bool {
	v.mu.Lock(); defer v.mu.Unlock()
	now := time.Now()
	day := now.In(time.FixedZone("ICT", 7*60*60)).Format("2006-01-02")
	return !now.Before(v.cooldown) && (v.placeDay != day || v.placeDailyCount < v.placeDailyLimit)
}

func (v *vietmapClient) allow(isPlace bool, clientIP string) bool {
	now := time.Now()
	v.mu.Lock()
	defer v.mu.Unlock()
	if now.Before(v.cooldown) { return false }
	if len(v.clients) >= 2048 {
		for ip, c := range v.clients {
			if now.Sub(c.last) > 15*time.Minute { delete(v.clients, ip) }
		}
	}
	if clientIP == "" { clientIP = "unknown" }
	c, exists := v.clients[clientIP]
	if !exists {
		if len(v.clients) >= 2048 { return false }
		c = &vietmapIPBudget{limit:rate.NewLimiter(rate.Limit(2), 4)}
		v.clients[clientIP] = c
	}
	c.last = now
	if !c.limit.Allow() { return false }
	if !isPlace { return v.searchRate.Allow() }
	day := now.In(time.FixedZone("ICT", 7*60*60)).Format("2006-01-02")
	if day != v.placeDay { v.placeDay = day; v.placeDailyCount = 0 }
	if v.placeDailyCount >= v.placeDailyLimit || !v.placeRate.Allow() { return false }
	// A failed upstream attempt still consumes this conservative budget.
	v.placeDailyCount++
	return true
}

func (v *vietmapClient) request(ctx context.Context, endpoint string, values url.Values, dst any) error {
	values.Set("apikey", v.key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://maps.vietmap.vn/api/"+endpoint+"?"+values.Encode(), nil)
	if err != nil { return errMapProviderUnavailable }
	req.Header.Set("Accept", "application/json")
	resp, err := v.http.Do(req)
	// Never propagate *url.Error or raw HTTP responses containing the key,
	// request query, reference ID or a private address.
	if err != nil { return errMapProviderUnavailable }
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401, 403, 423, 429:
		v.mu.Lock()
		v.cooldown = time.Now().Add(time.Minute)
		v.mu.Unlock()
		if resp.StatusCode == 423 || resp.StatusCode == 429 { return errMapProviderRate }
		return errMapProviderUnavailable
	}
	if resp.StatusCode != http.StatusOK { return errMapProviderUnavailable }
	const maxBytes = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(raw) > maxBytes || json.Unmarshal(raw,dst) != nil { return errMapProviderUnavailable }
	return nil
}

func (v *vietmapClient) autocomplete(ctx context.Context, q string, displayType int, lat, lon *float64, ip string) ([]vietmapSuggestion,error) {
	if !v.allow(false, ip) { return nil, errMapProviderRate }
	values := url.Values{"text":{q}, "display_type":{strconv.Itoa(displayType)}}
	if lat != nil && lon != nil { values.Set("focus", fmt.Sprintf("%.6f,%.6f", *lat, *lon)) }
	// No verified provider ID crosswalk is assumed. Only the official local
	// names are appended to q, and structured boundaries are checked later.
	var items []vietmapSuggestion
	err := v.request(ctx, "autocomplete/v4", values, &items)
	if len(items) > 10 { return nil, errMapProviderUnavailable }
	return items, err
}

func (v *vietmapClient) place(ctx context.Context, ref, ip string) (vietmapPoint,error) {
	var result vietmapPoint
	if !v.allow(true, ip) { return result, errMapProviderRate }
	err := v.request(ctx, "place/v4", url.Values{"refid":{ref}}, &result)
	return result, err
}
