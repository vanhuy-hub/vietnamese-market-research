package services

import (
    "app/internal/domains"
    "context"
    "errors"
    "testing"
)

type enterpriseDirectoryFake struct {
    areaID int64
    boundary string
    limit int32
    err error
    items []domains.EnterpriseLocation
}

func (f *enterpriseDirectoryFake) ValidateArea(_ context.Context, id int64, boundary string) error {
    f.areaID, f.boundary = id, boundary
    return f.err
}
func (f *enterpriseDirectoryFake) ListLocations(_ context.Context, id int64, boundary string, limit int32) ([]domains.EnterpriseLocation, error) {
    f.areaID, f.boundary, f.limit = id, boundary, limit
    return f.items, nil
}

func TestEnterpriseDirectoryScopeAndTruncation(t *testing.T) {
    fake := &enterpriseDirectoryFake{items: []domains.EnterpriseLocation{{LocationID: 1}, {LocationID: 2}}}
    result, err := NewEnterpriseService(fake).ListDirectory(context.Background(), 48, "vn_admin_2025_34", 1)
    if err != nil || !result.Truncated || len(result.Locations) != 1 {
        t.Fatalf("unexpected result: %+v, error: %v", result, err)
    }
    if fake.areaID != 48 || fake.boundary != "vn_admin_2025_34" || fake.limit != 2 {
        t.Fatalf("unexpected repository scope: %+v", fake)
    }
}

func TestEnterpriseDirectoryRejectsWrongBoundary(t *testing.T) {
    fake := &enterpriseDirectoryFake{err: domains.ErrEnterpriseAreaNotFound}
    _, err := NewEnterpriseService(fake).ListDirectory(context.Background(), 48, "historic", 10)
    if err == nil || fake.limit != 0 {
        t.Fatalf("invalid scope should not list locations: %v", err)
    }
    fake.err = nil
    _, err = NewEnterpriseService(fake).ListDirectory(context.Background(), -1, "current", 10)
    if err == nil || fake.limit != 0 {
        t.Fatalf("invalid area should not list: %v", err)
    }
    fake.err = errors.New("db unavailable")
    _, err = NewEnterpriseService(fake).ListDirectory(context.Background(), 48, "current", 10)
    if err == nil {
        t.Fatal("expected database error")
    }
}
