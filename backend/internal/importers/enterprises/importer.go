// Package enterprises imports the candidate office locations of Da Nang's
// supporting-industry directory. It keeps unverified coordinates separate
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
	"strings"
	"time"

	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var hashPattern = regexp.MustCompile("^[a-f0-9]{64}$")

type manifest struct {
	SourceFile string `json:"source_file"`
	SourceHash string `json:"source_sha256"`
	Endpoint   string `json:"source_endpoint"`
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

func keyFor(r record) string {
	if tax := strings.TrimSpace(r.TaxCode); tax != "" {
		// Preserve leading zeros and reported branch identifiers.
		return "tax:" + tax
	}
	// For records without a tax code, identity is scoped to this source and
	// the normalized name + office address; do not use a changing Excel row.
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

func load(in string) (manifest, []prepared, error) {
	var m manifest
	b, err := os.ReadFile(filepath.Join(in, "manifest.json"))
	if err != nil {
		return m, nil, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, nil, fmt.Errorf("manifest: %w", err)
	}
	if _, err := time.Parse(time.RFC3339Nano, m.Generated); err != nil ||
		!hashPattern.MatchString(m.SourceHash) || m.SourceFile == "" ||
		filepath.Base(m.SourceFile) != m.SourceFile || m.Total <= 0 || m.Endpoint == "" {
		return m, nil, errors.New("invalid source manifest")
	}
	b, err = os.ReadFile(filepath.Join(in, "enterprises_geocoded.json"))
	if err != nil {
		return m, nil, err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(b, &rows); err != nil {
		return m, nil, fmt.Errorf("enterprise JSON: %w", err)
	}
	if len(rows) != m.Total {
		return m, nil, fmt.Errorf("manifest total %d differs from JSON length %d", m.Total, len(rows))
	}
	seen := make(map[string]bool)
	var selected []prepared
	for _, raw := range rows {
		var r record
		if err := json.Unmarshal(raw, &r); err != nil {
			return m, nil, err
		}
		if r.Status != "needs_review" {
			continue
		}
		if r.Row < 2 || strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.Address) == "" ||
			r.Source != m.Endpoint || len(r.Candidates) == 0 {
			return m, nil, fmt.Errorf("invalid eligible enterprise at row %d", r.Row)
		}
		geocodedAt, err := time.Parse(time.RFC3339Nano, r.GeocodedAt)
		if err != nil {
			return m, nil, fmt.Errorf("row %d invalid geocoded_at", r.Row)
		}
		snapshotAt, _ := time.Parse(time.RFC3339Nano, m.Generated)
		if geocodedAt.After(snapshotAt) {
			return m, nil, fmt.Errorf("row %d geocoded_at is after snapshot", r.Row)
		}
		key := keyFor(r)
		if seen[key] {
			return m, nil, fmt.Errorf("duplicate enterprise identity at row %d; reconcile source first", r.Row)
		}
		seen[key] = true
		point, err := chooseCandidate(r)
		if err != nil {
			return m, nil, fmt.Errorf("row %d: %w", r.Row, err)
		}
		selected = append(selected, prepared{data: r, raw: raw, key: key, point: point})
	}
	return m, selected, nil
}

// Run defaults to a read-only transaction. Apply imports all eligible
// enterprise records and only the unique candidate points covered by one ward.
// A confirmed/verified location is never overwritten by this importer.
func Run(ctx context.Context, pool *pgxpool.Pool, in string, apply bool, out io.Writer) error {
	m, rows, err := load(in)
	if err != nil {
		return err
	}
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
	fmt.Fprintf(out, "source=%s total=%d eligible=%d current_wards=%d apply=%t\n",
		m.SourceFile, m.Total, len(rows), count, apply)

	ambiguous, noWard, multipleWards, mapped, written, protected := 0, 0, 0, 0, int64(0), 0
	for _, item := range rows {
		r := item.data
		var wardID, boundaryID int64
		reason := ""
		if item.point == nil {
			ambiguous++
			reason = "ambiguous_candidate"
		} else {
			wards, err := q.FindDanangEnterpriseWards(ctx, dbgen.FindDanangEnterpriseWardsParams{
				Longitude: *item.point.Longitude, Latitude: *item.point.Latitude,
			})
			if err != nil {
				return fmt.Errorf("resolve ward at row %d: %w", r.Row, err)
			}
			switch len(wards) {
			case 0:
				noWard++
				reason = "outside_or_missing_ward"
			case 1:
				wardID, boundaryID = wards[0].ID, wards[0].BoundarySetID
				mapped++
				fmt.Fprintf(out, "row=%d ward=%s accuracy=%s\n", r.Row, wards[0].Code, r.Accuracy)
			default:
				multipleWards++
				reason = "multiple_wards_cover_point"
			}
		}
		if reason != "" {
			fmt.Fprintf(out, "row=%d location skipped: %s\n", r.Row, reason)
		}
		if !apply {
			continue
		}
		id, err := q.UpsertDanangEnterprise(ctx, dbgen.UpsertDanangEnterpriseParams{
			TaxCode: strings.TrimSpace(r.TaxCode), Name: r.Name,
			IndustryCode: r.IndustryCode, IndustryName: r.IndustryName, IndustryGroup: r.IndustryGroup,
			OfficeAddress: r.Address, SourceKey: item.key, SourceFile: m.SourceFile,
			FileHash: m.SourceHash, SnapshotAt: m.Generated, RawData: []byte(item.raw),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("row %d: stored snapshot is newer; not overwriting", r.Row)
		}
		if err != nil {
			return fmt.Errorf("upsert enterprise row %d: %w", r.Row, err)
		}
		if reason != "" {
			// Keep any earlier point for audit but flag it as requiring recheck.
			// Never touch a manually verified point.
			if _, err := q.MarkDanangEnterpriseOfficeForRecheck(ctx, dbgen.MarkDanangEnterpriseOfficeForRecheckParams{
				EnterpriseID: id, SnapshotAt: m.Generated,
			}); err != nil {
				return fmt.Errorf("mark office row %d: %w", r.Row, err)
			}
			continue
		}
		evidence, err := json.Marshal(item.point)
		if err != nil {
			return err
		}
		n, err := q.UpsertDanangEnterpriseOfficeLocation(ctx, dbgen.UpsertDanangEnterpriseOfficeLocationParams{
			EnterpriseID: id, Address: r.Address,
			Longitude: *item.point.Longitude, Latitude: *item.point.Latitude,
			BoundarySetID: boundaryID, AdminAreaID: wardID,
			LocationSource: r.Source, LocationAccuracy: r.Accuracy,
			LocationEvidence: evidence, GeocodedAt: r.GeocodedAt, SnapshotAt: m.Generated,
		})
		if err != nil {
			return fmt.Errorf("upsert location row %d: %w", r.Row, err)
		}
		written += n
		if n == 0 {
			protected++
		}
	}
	if apply {
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "eligible=%d mapped=%d ambiguous=%d no_ward=%d multiple_wards=%d location_writes=%d protected=%d\n",
		len(rows), mapped, ambiguous, noWard, multipleWards, written, protected)
	if !apply {
		fmt.Fprintln(out, "Dry-run only: no data written. Use --apply after reviewing.")
	}
	return nil
}
