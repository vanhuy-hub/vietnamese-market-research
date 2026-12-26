// Package enterprises imports the candidate office locations of Da Nang's
// industrial and supporting-industry directories, keeping source memberships separate.
// It keeps unverified coordinates separate
// from verified data, checks the current ward polygons, and writes atomically.
package enterprises

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var hashPattern = regexp.MustCompile("^[a-f0-9]{64}$")

const mvpAccuracy = "mvp_unverified_candidate"

type manifest struct {
	SourceFile string `json:"source_file"`
	SourceHash string `json:"source_sha256"`
	Endpoint   string `json:"source_endpoint"`
	Provider   string `json:"source_provider"`
	Generated  string `json:"generated_at"`
	Total      int    `json:"total_enterprises"`
}

type candidate struct {
	Latitude  *float64        `json:"latitude"`
	Longitude *float64        `json:"longitude"`
	Rank      int             `json:"precision_rank"`
	Accuracy  string          `json:"location_accuracy"`
	Matched   string          `json:"matched_address"`
	OSMType   string          `json:"osm_type"`
	OSMID     json.RawMessage `json:"osm_id"`
	Stage     string          `json:"query_stage"`
	FetchedAt string          `json:"fetched_at"`
	Raw       json.RawMessage `json:"-"`
}

// Retain the entire provider candidate (including refid/raw_data) for audit.
func (c *candidate) UnmarshalJSON(data []byte) error {
	type decodedCandidate candidate
	var decoded decodedCandidate
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*c = candidate(decoded)
	c.Raw = append(json.RawMessage(nil), data...)
	return nil
}

type record struct {
	Row          int         `json:"source_row"`
	Name         string      `json:"name"`
	TaxCode      string      `json:"tax_code"`
	IndustryCode string      `json:"industry_code"`
	IndustryName string      `json:"industry_description"`
	IndustryGroup string     `json:"industry_group"`
	Address      string      `json:"office_address"`
	Status       string      `json:"geocode_status"`
	Source       string      `json:"geocode_source"`
	GeocodedAt   string      `json:"geocoded_at"`
	Accuracy     string      `json:"location_accuracy"`
	SuggestedLat *float64    `json:"suggested_latitude"`
	SuggestedLon *float64    `json:"suggested_longitude"`
	Candidates   []candidate `json:"candidates"`
}

type prepared struct {
	data record
	raw json.RawMessage
	key string
	point *candidate
}

type loadStats struct {
	invalidRows int
	duplicateRows int
}

func keyFor(r record) string {
	if tax := strings.TrimSpace(r.TaxCode); tax != "" {
		// Preserve leading zeros and reported branch identifiers.
		return "tax:" + tax
	}
	// Without a tax code, reuse only exact normalized name + office address
	// across datasets. No fuzzy joins, no row numbers as identity.
	normalize := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	hash := sha256.Sum256([]byte(normalize(r.Name) + "\x00" + normalize(r.Address)))
	return fmt.Sprintf("name_address:%x", hash)
}

func validCoordinate(lat, lon *float64) bool {
	return lat != nil && lon != nil && !math.IsNaN(*lat) && !math.IsNaN(*lon) &&
		!math.IsInf(*lat, 0) && !math.IsInf(*lon, 0) &&
		*lat >= -90 && *lat <= 90 && *lon >= -180 && *lon <= 180
}

func rankFor(accuracy string) int {
	switch accuracy {
	case "company_match_candidate", "address_match_candidate":
		return 3
	case "street_approximate":
		return 2
	case "industrial_park_approximate":
		return 1
	default:
		return 0
	}
}

// chooseCandidate never guesses between different top-ranked coordinates.
// Even a single matching house or company is still unverified.
func chooseCandidate(r record) (*candidate, error) {
	best := 0
	var top []candidate
	for _, c := range r.Candidates {
		if c.Rank == 0 {
			continue
		}
		if c.Rank != rankFor(c.Accuracy) || !validCoordinate(c.Latitude, c.Longitude) {
			return nil, errors.New("invalid ranked candidate")
		}
		if c.Rank > best {
			best = c.Rank
			top = nil
		}
		if c.Rank == best {
			top = append(top, c)
		}
	}
	if best == 0 {
		return nil, errors.New("needs_review record has no supported candidate")
	}
	first := top[0]
	for _, c := range top[1:] {
		if *c.Latitude != *first.Latitude || *c.Longitude != *first.Longitude {
			if r.SuggestedLat != nil || r.SuggestedLon != nil {
				return nil, errors.New("ambiguous candidate has an unexpected suggestion")
			}
			return nil, nil
		}
	}
	if !validCoordinate(r.SuggestedLat, r.SuggestedLon) ||
		*r.SuggestedLat != *first.Latitude || *r.SuggestedLon != *first.Longitude {
		return nil, errors.New("suggested coordinates do not match unique best candidate")
	}
	for _, c := range top {
		if c.Accuracy == r.Accuracy {
			return &c, nil
		}
	}
	return nil, errors.New("suggested accuracy is inconsistent with ranked candidates")
}

// fallbackCandidates only orders actual provider points; it does not establish a
// match. Keep the original provider order for equally ranked candidates.
func fallbackCandidates(r record) []candidate {
	var out []candidate
	for _, c := range r.Candidates {
		if validCoordinate(c.Latitude, c.Longitude) {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		score := func(c candidate) int {
			if c.Rank == rankFor(c.Accuracy) && c.Rank > 0 { return c.Rank }
			return 0
		}
		return score(out[i]) > score(out[j])
	})
	return out
}

func usableTimestamp(value, snapshot string) bool {
	t, err := time.Parse(time.RFC3339Nano, value)
	s, snapshotErr := time.Parse(time.RFC3339Nano, snapshot)
	return err == nil && snapshotErr == nil && !t.After(s)
}

// Snapshot time is only a last-resort timestamp for the stored evidence, not
// proof of when the provider geocoded it. Persist the basis separately.
func fallbackTimestamp(c candidate, r record, m manifest) (string, string) {
	if usableTimestamp(c.FetchedAt, m.Generated) { return c.FetchedAt, "candidate_fetched_at" }
	if usableTimestamp(r.GeocodedAt, m.Generated) { return r.GeocodedAt, "record_geocoded_at" }
	return m.Generated, "import_snapshot_at_not_geocode_time"
}

func load(in string, catalog CatalogSpec, includeCandidates bool) (manifest, []prepared, loadStats, error) {
	var m manifest
	var stats loadStats
	b, err := os.ReadFile(filepath.Join(in, "manifest.json"))
	if err != nil {
		return m, nil, stats, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, nil, stats, fmt.Errorf("manifest: %w", err)
	}
	if _, err := time.Parse(time.RFC3339Nano, m.Generated); err != nil ||
		!hashPattern.MatchString(m.SourceHash) || m.SourceFile == "" ||
		filepath.Base(m.SourceFile) != m.SourceFile || m.Total <= 0 || m.Endpoint == "" {
		return m, nil, stats, errors.New("invalid source manifest")
	}
	if err := catalog.validateManifest(m.SourceFile); err != nil {
		return m, nil, stats, err
	}
	b, err = os.ReadFile(filepath.Join(in, "enterprises_geocoded.json"))
	if err != nil {
		return m, nil, stats, err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(b, &rows); err != nil {
		return m, nil, stats, fmt.Errorf("enterprise JSON: %w", err)
	}
	if len(rows) != m.Total {
		return m, nil, stats, fmt.Errorf("manifest total %d differs from JSON length %d", m.Total, len(rows))
	}
	seen := make(map[string]int)
	var selected []prepared
	for _, raw := range rows {
		var r record
		if err := json.Unmarshal(raw, &r); err != nil {
			return m, nil, stats, err
		}
		if (!includeCandidates && r.Status != "needs_review") || (includeCandidates && len(r.Candidates) == 0) {
			continue
		}
		if r.Row < 2 || strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.Address) == "" ||
			r.Source != m.Endpoint || len(r.Candidates) == 0 {
			if includeCandidates { stats.invalidRows++; continue }
			return m, nil, stats, fmt.Errorf("invalid eligible enterprise at row %d", r.Row)
		}
		validTime := usableTimestamp(r.GeocodedAt, m.Generated)
		if !includeCandidates && !validTime {
			return m, nil, stats, fmt.Errorf("row %d invalid geocoded_at or after snapshot", r.Row)
		}
		key := keyFor(r)
		if seen[key] > 0 && !includeCandidates {
			return m, nil, stats, fmt.Errorf("duplicate enterprise identity at row %d; reconcile source first", r.Row)
		}
		seen[key]++
		var point *candidate
		if r.Status == "needs_review" && validTime {
			point, err = chooseCandidate(r)
			if err != nil {
				if !includeCandidates { return m, nil, stats, fmt.Errorf("row %d: %w", r.Row, err) }
				point = nil // MVP selection must not claim the strict quality.
			}
		}
		selected = append(selected, prepared{data: r, raw: raw, key: key, point: point})
	}
	if includeCandidates {
		// Whole duplicate identity groups are quarantined rather than arbitrarily
		// resolving different source rows into one legal office.
		unique := selected[:0]
		for _, item := range selected {
			if seen[item.key] > 1 { stats.duplicateRows++; continue }
			unique = append(unique, item)
		}
		selected = unique
	}
	return m, selected, stats, nil
}

// Run defaults to a read-only transaction. Apply imports all eligible
// enterprise records and strict candidate points covered by one ward. Optional MVP
// mode stores lower-confidence provider candidates, never verified coordinates.
// A confirmed/verified location is never overwritten by this importer.
func Run(ctx context.Context, pool *pgxpool.Pool, in string, catalog CatalogSpec, apply, includeCandidates bool, out io.Writer) error {
	if err := catalog.validate(); err != nil {
		return err
	}
	m, rows, stats, err := load(in, catalog, includeCandidates)
	if err != nil {
		return err
	}
	sourceID := catalog.Source
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead}
	if !apply {
		opts.AccessMode = pgx.ReadOnly
	}
	tx, err := pool.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	q := dbgen.New(tx)
	count, err := q.CountDanangEnterpriseImportWards(ctx)
	if err != nil {
		return fmt.Errorf("count Da Nang wards: %w", err)
	}
	if count != 94 {
		return fmt.Errorf("expected 94 current Da Nang wards, got %d; check boundary import first", count)
	}
	if apply {
		if err := q.RegisterEnterpriseCatalog(ctx, dbgen.RegisterEnterpriseCatalogParams{
			Source: catalog.Source, Label: catalog.Label, Description: catalog.Description,
		}); err != nil {
			return fmt.Errorf("register enterprise catalog %s: %w", catalog.Source, err)
		}
	}
	fmt.Fprintf(out, "source=%s workbook=%s total=%d eligible=%d current_wards=%d apply=%t include_candidates=%t skipped_invalid_rows=%d skipped_duplicate_rows=%d\n",
		sourceID, m.SourceFile, m.Total, len(rows), count, apply, includeCandidates, stats.invalidRows, stats.duplicateRows)

	ambiguous, noWard, multipleWards, mapped, written, protected := 0, 0, 0, 0, int64(0), 0
	existingCount, wouldMap, addressConflicts, stale, memberships := 0, 0, 0, 0, int64(0)
	mvpMapped, mvpWritten := 0, int64(0)
	// Repeated provider points (e.g. shared building or park) need one spatial
	// lookup per import transaction, not one SQL call per candidate/enterprise.
	type wardResolution struct { count int; wardID, boundaryID int64 }
	wardCache := make(map[[2]float64]wardResolution)
	for _, item := range rows {
		r := item.data
		existingID, err := q.FindCanonicalDanangEnterpriseID(ctx, item.key)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("find canonical enterprise row %d: %w", r.Row, err)
		}
		hasExisting := err == nil
		officeMatches := true
		if hasExisting {
			existingCount++
			officeMatches, err = q.CanonicalDanangEnterpriseOfficeMatches(ctx, dbgen.CanonicalDanangEnterpriseOfficeMatchesParams{
				EnterpriseID: existingID, Address: r.Address,
			})
			if err != nil {
				return fmt.Errorf("compare canonical office row %d: %w", r.Row, err)
			}
		}
		var wardID, boundaryID int64
		reason := ""
		point := item.point
		accuracy := r.Accuracy
		geocodedAt := r.GeocodedAt
		timestampBasis := "record_geocoded_at"
		selectionMode := "strict"
		resolve := func(c *candidate) (int, error) {
			key := [2]float64{*c.Longitude, *c.Latitude}
			if cached, ok := wardCache[key]; ok {
				if cached.count == 1 {
					wardID, boundaryID = cached.wardID, cached.boundaryID
				}
				return cached.count, nil
			}
			wards, err := q.FindDanangEnterpriseWards(ctx, dbgen.FindDanangEnterpriseWardsParams{
				Longitude: *c.Longitude, Latitude: *c.Latitude,
			})
			if err != nil { return 0, fmt.Errorf("resolve ward at row %d: %w", r.Row, err) }
			result := wardResolution{count: len(wards)}
			if len(wards) == 1 {
				wardID, boundaryID = wards[0].ID, wards[0].BoundarySetID
				result.wardID, result.boundaryID = wardID, boundaryID
			}
			wardCache[key] = result
			return result.count, nil
		}
		lastWardCount := 0
		if point != nil {
			lastWardCount, err = resolve(point)
			if err != nil { return err }
		}
		if includeCandidates && (point == nil || lastWardCount != 1) {
			point = nil
			// Preserve actual provider coordinates; skip out-of-scope/boundary
			// candidates and try the next candidate rather than inventing a point.
			for _, c := range fallbackCandidates(r) {
				candidateCopy := c
				wardCount, err := resolve(&candidateCopy)
				if err != nil { return err }
				if wardCount == 1 {
					point = &candidateCopy
					accuracy = mvpAccuracy
					selectionMode = "mvp_fallback"
					geocodedAt, timestampBasis = fallbackTimestamp(candidateCopy, r, m)
					lastWardCount = 1
					break
				}
				if wardCount > lastWardCount { lastWardCount = wardCount }
			}
		}
		if point == nil && !includeCandidates {
			ambiguous++
			reason = "ambiguous_candidate"
		} else if lastWardCount > 1 {
			multipleWards++
			reason = "multiple_wards_cover_point"
		} else if point == nil || lastWardCount == 0 {
			noWard++
			reason = "outside_missing_or_invalid_ward_candidate"
		} else {
			mapped++
			if selectionMode == "mvp_fallback" { mvpMapped++ }
			fmt.Fprintf(out, "row=%d ward_id=%d accuracy=%s selection_mode=%s\n", r.Row, wardID, accuracy, selectionMode)
		}
		if !officeMatches {
			addressConflicts++
			if reason == "" {
				reason = "canonical_office_address_conflict"
			}
		}
		if reason != "" {
			fmt.Fprintf(out, "row=%d location skipped: %s\n", r.Row, reason)
		} else {
			wouldMap++
		}
		if !apply {
			continue
		}
		id, err := q.UpsertCanonicalDanangEnterprise(ctx, dbgen.UpsertCanonicalDanangEnterpriseParams{
			Source: sourceID,
			TaxCode: strings.TrimSpace(r.TaxCode), Name: r.Name,
			IndustryCode: r.IndustryCode, IndustryName: r.IndustryName, IndustryGroup: r.IndustryGroup,
			OfficeAddress: r.Address, SourceKey: item.key, SourceFile: m.SourceFile,
			FileHash: m.SourceHash, SnapshotAt: m.Generated, RawData: []byte(item.raw),
		})
		if err != nil {
			return fmt.Errorf("upsert enterprise row %d: %w", r.Row, err)
		}
		// All eligible rows gain membership, including ambiguous/no-point records.
		memberRows, err := q.UpsertDanangEnterpriseSource(ctx, dbgen.UpsertDanangEnterpriseSourceParams{
			EnterpriseID: id, Source: sourceID, SourceKey: item.key, SourceFile: m.SourceFile,
			FileHash: m.SourceHash, SnapshotAt: m.Generated, RawData: []byte(item.raw),
			Name: r.Name, TaxCode: strings.TrimSpace(r.TaxCode),
			IndustryCode: r.IndustryCode, IndustryName: r.IndustryName, IndustryGroup: r.IndustryGroup,
			OfficeAddress: r.Address,
		})
		if err != nil {
			return fmt.Errorf("upsert source membership row %d: %w", r.Row, err)
		}
		memberships += memberRows
		if memberRows == 0 {
			stale++
			continue
		}
		if reason != "" {
			// Other-source ambiguity/outside/conflict cannot invalidate an existing point.
			continue
		}
		var evidenceFields map[string]json.RawMessage
		if err := json.Unmarshal(point.Raw, &evidenceFields); err != nil {
			return fmt.Errorf("candidate evidence row %d: %w", r.Row, err)
		}
		evidenceFields["dataset_source"], _ = json.Marshal(sourceID)
		evidenceFields["provider_endpoint"], _ = json.Marshal(m.Endpoint)
		evidenceFields["provider"], _ = json.Marshal(m.Provider)
		evidenceFields["selection_mode"], _ = json.Marshal(selectionMode)
		evidenceFields["geocoded_at_basis"], _ = json.Marshal(timestampBasis)
		evidenceFields["selected_location_accuracy"], _ = json.Marshal(accuracy)
		evidence, err := json.Marshal(evidenceFields)
		if err != nil {
			return err
		}
		n, err := q.UpsertCanonicalDanangOfficeLocation(ctx, dbgen.UpsertCanonicalDanangOfficeLocationParams{
			Source: sourceID,
			EnterpriseID: id, Address: r.Address,
			Longitude: *point.Longitude, Latitude: *point.Latitude,
			BoundarySetID: boundaryID, AdminAreaID: wardID,
			LocationSource: r.Source, LocationAccuracy: accuracy,
			LocationEvidence: evidence, GeocodedAt: geocodedAt, SnapshotAt: m.Generated,
		})
		if err != nil {
			return fmt.Errorf("upsert location row %d: %w", r.Row, err)
		}
		written += n
		if selectionMode == "mvp_fallback" { mvpWritten += n }
		if n == 0 {
			protected++
		}
	}
	if apply {
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "eligible=%d duplicate_existing=%d new=%d unique_ward=%d would_map=%d ambiguous=%d no_ward=%d multiple_wards=%d office_address_conflicts=%d memberships_written=%d stale_memberships=%d location_writes=%d protected=%d mvp_mapped=%d mvp_written=%d\n",
		len(rows), existingCount, len(rows)-existingCount, mapped, wouldMap, ambiguous, noWard, multipleWards, addressConflicts, memberships, stale, written, protected, mvpMapped, mvpWritten)
	if !apply {
		fmt.Fprintln(out, "Dry-run only: no data written. Use --apply after reviewing.")
	}
	return nil
}
