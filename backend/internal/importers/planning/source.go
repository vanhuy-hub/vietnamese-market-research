package planning

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const sourceURL = "https://thongtinquyhoachxaydung.danang.gov.vn/arcgis/rest/services/SoXayDung/QuyHoachDoThi/MapServer"

type manifest struct {
	Version         int              `json:"version"`
	Status          string           `json:"status"`
	SourceURL       string           `json:"source_url"`
	RequestedLayers []int            `json:"requested_layers"`
	Layers          map[string]layer `json:"layers"`
	ServiceHash     string           `json:"service_metadata_sha256"`
}

type layer struct {
	ID                 int              `json:"id"`
	Status             string           `json:"status"`
	SourceURL          string           `json:"source_url"`
	OIDField           string           `json:"oid_field"`
	GeometryType       string           `json:"geometry_type"`
	SRID               int              `json:"out_srid"`
	Metadata           string           `json:"metadata"`
	MetadataSHA        string           `json:"metadata_sha256"`
	IDsFile            string           `json:"ids_file"`
	IDsSHA             string           `json:"ids_sha256"`
	ExpectedCount      int              `json:"expected_count"`
	DownloadedCount    int              `json:"downloaded_count"`
	GeometryIssueCount int              `json:"geometry_issue_count"`
	BatchSize          int              `json:"batch_size"`
	CompletedAt        time.Time        `json:"completed_at"`
	Batches            map[string]batch `json:"batches"`
}

type batch struct {
	Path           string `json:"path"`
	Count          int    `json:"count"`
	SHA256         string `json:"sha256"`
	GeometryIssues []struct {
		ObjectID int64  `json:"object_id"`
		Reason   string `json:"reason"`
	} `json:"geometry_issues"`
}

type featureCollection struct {
	Type     string `json:"type"`
	Features []struct {
		Type       string          `json:"type"`
		Properties json.RawMessage `json:"properties"`
		Geometry   json.RawMessage `json:"geometry"`
	} `json:"features"`
}

type featureRow struct {
	ObjectID      int64           `json:"object_id"`
	Properties    json.RawMessage `json:"properties"`
	RawGeometry   json.RawMessage `json:"raw_geometry"`
	GeometryIssue string          `json:"geometry_issue"`
	SourceFile    string          `json:"source_file"`
}

func checksum(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func readVerified(root *os.Root, path, expected string) ([]byte, error) {
	if !fs.ValidPath(path) || path == "." {
		return nil, fmt.Errorf("invalid path: %s", path)
	}
	raw, err := root.ReadFile(filepath.FromSlash(path))
	if err != nil {
		return nil, err
	}
	if checksum(raw) != expected {
		return nil, fmt.Errorf("SHA256 mismatch: %s", path)
	}
	return raw, nil
}

func loadManifest(root *os.Root) (manifest, string, error) {
	var m manifest
	raw, err := root.ReadFile("manifest.json")
	if err != nil {
		return m, "", err
	}
	if err = json.Unmarshal(raw, &m); err != nil {
		return m, "", err
	}
	if m.Version != 1 || m.Status != "complete" ||
		m.SourceURL != sourceURL || len(m.RequestedLayers) == 0 ||
		len(m.RequestedLayers) != len(m.Layers) {
		return m, "", fmt.Errorf("snapshot incomplete or unsupported")
	}
	if _, err = readVerified(root, "metadata/service.json", m.ServiceHash); err != nil {
		return m, "", err
	}
	seen := map[int]bool{}
	for _, id := range m.RequestedLayers {
		l, ok := m.Layers[strconv.Itoa(id)]
		if id < 0 || id > 8 || seen[id] || !ok || l.ID != id ||
			l.Status != "complete" || l.SRID != 4326 ||
			l.SourceURL != fmt.Sprintf("%s/%d", sourceURL, id) ||
			l.ExpectedCount < 0 || l.ExpectedCount != l.DownloadedCount ||
			l.BatchSize < 1 || l.BatchSize > 250 || l.CompletedAt.IsZero() {
			return m, "", fmt.Errorf("invalid layer %d", id)
		}
		seen[id] = true
	}
	sort.Ints(m.RequestedLayers)
	return m, checksum(raw), nil
}

func orderedIDs(root *os.Root, l layer) ([]int64, error) {
	raw, err := readVerified(root, l.IDsFile, l.IDsSHA)
	if err != nil {
		return nil, err
	}
	var source struct {
		ObjectIDs []int64 `json:"objectIds"`
		OIDField  string  `json:"objectIdFieldName"`
	}
	if err = json.Unmarshal(raw, &source); err != nil {
		return nil, err
	}
	if len(source.ObjectIDs) != l.ExpectedCount ||
		!strings.EqualFold(source.OIDField, l.OIDField) {
		return nil, fmt.Errorf("ID count or field mismatch for layer %d", l.ID)
	}
	sort.Slice(source.ObjectIDs, func(i, j int) bool {
		return source.ObjectIDs[i] < source.ObjectIDs[j]
	})
	for i, id := range source.ObjectIDs {
		if id < 0 || (i > 0 && source.ObjectIDs[i-1] == id) {
			return nil, fmt.Errorf("invalid or duplicate OBJECTID %d", id)
		}
	}
	return source.ObjectIDs, nil
}

func extractOID(raw json.RawMessage, oidField string) (int64, error) {
	var props map[string]json.RawMessage
	if err := json.Unmarshal(raw, &props); err != nil {
		return 0, err
	}
	var result int64
	matches := 0
	for k, v := range props {
		if !strings.EqualFold(k, oidField) {
			continue
		}
		matches++
		value := string(v)
		if strings.HasPrefix(value, "\"") {
			if err := json.Unmarshal(v, &value); err != nil {
				return 0, err
			}
		}
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 0 {
			return 0, fmt.Errorf("invalid OBJECTID")
		}
		result = id
	}
	if matches != 1 {
		return 0, fmt.Errorf("missing or ambiguous %s", oidField)
	}
	return result, nil
}

func loadBatch(root *os.Root, l layer, b batch, expected []int64) ([]featureRow, error) {
	raw, err := readVerified(root, b.Path, b.SHA256)
	if err != nil {
		return nil, err
	}
	var fc featureCollection
	if err = json.Unmarshal(raw, &fc); err != nil {
		return nil, err
	}
	if fc.Type != "FeatureCollection" || len(fc.Features) != len(expected) || b.Count != len(expected) {
		return nil, fmt.Errorf("batch count mismatch: %s", b.Path)
	}
	wanted := map[int64]bool{}
	for _, id := range expected {
		wanted[id] = true
	}
	issues := map[int64]string{}
	for _, issue := range b.GeometryIssues {
		if !wanted[issue.ObjectID] || issue.Reason == "" || issues[issue.ObjectID] != "" {
			return nil, fmt.Errorf("invalid geometry issue: %s", b.Path)
		}
		issues[issue.ObjectID] = issue.Reason
	}
	rows := make([]featureRow, 0, len(expected))
	for _, f := range fc.Features {
		if f.Type != "Feature" {
			return nil, fmt.Errorf("invalid feature")
		}
		id, err := extractOID(f.Properties, l.OIDField)
		if err != nil {
			return nil, err
		}
		if !wanted[id] {
			return nil, fmt.Errorf("duplicate or unexpected OBJECTID %d", id)
		}
		delete(wanted, id)
		if (len(f.Geometry) == 0 || string(f.Geometry) == "null") && issues[id] == "" {
			return nil, fmt.Errorf("unflagged missing geometry %d", id)
		}
		rows = append(rows, featureRow{
			ObjectID: id, Properties: f.Properties, RawGeometry: f.Geometry,
			GeometryIssue: issues[id], SourceFile: b.Path,
		})
	}
	if len(wanted) != 0 {
		return nil, fmt.Errorf("missing features in %s", b.Path)
	}
	return rows, nil
}

func walkBatches(root *os.Root, l layer, visit func([]featureRow) error) error {
	ids, err := orderedIDs(root, l)
	if err != nil {
		return err
	}
	batchCount := (len(ids) + l.BatchSize - 1) / l.BatchSize
	if len(l.Batches) != batchCount {
		return fmt.Errorf("batch count mismatch")
	}
	issueCount := 0
	for start := 0; start < len(ids); start += l.BatchSize {
		end := min(start+l.BatchSize, len(ids))
		index := strconv.Itoa(start/l.BatchSize + 1)
		b, ok := l.Batches[index]
		if !ok {
			return fmt.Errorf("missing batch %s", index)
		}
		rows, err := loadBatch(root, l, b, ids[start:end])
		if err != nil {
			return fmt.Errorf("layer %d batch %s: %w", l.ID, index, err)
		}
		issueCount += len(b.GeometryIssues)
		if err = visit(rows); err != nil {
			return err
		}
	}
	if issueCount != l.GeometryIssueCount {
		return fmt.Errorf("geometry issue count mismatch")
	}
	return nil
}
