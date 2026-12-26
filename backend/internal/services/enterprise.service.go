package services

import (
    "app/internal/domains"
    "app/internal/utils"
    "context"
    "errors"
    "net/http"
    "strings"
)

type EnterpriseService struct {
    repository domains.EnterpriseDirectoryRepository
}

func NewEnterpriseService(repository domains.EnterpriseDirectoryRepository) *EnterpriseService {
    return &EnterpriseService{repository: repository}
}

func (s *EnterpriseService) ListDirectory(ctx context.Context, areaID int64, boundaryCode string, limit int32) (domains.EnterpriseDirectory, error) {
    boundaryCode = strings.TrimSpace(boundaryCode)
    if limit == 0 { limit = 1000 }
    if areaID <= 0 || boundaryCode == "" || len(boundaryCode) > 100 || limit < 1 || limit > 3000 {
        return domains.EnterpriseDirectory{}, utils.NewAppError("VALIDATION_ERROR", "Invalid enterprise directory query", http.StatusUnprocessableEntity, nil)
    }
    if err := s.repository.ValidateArea(ctx, areaID, boundaryCode); err != nil {
        if errors.Is(err, domains.ErrEnterpriseAreaNotFound) {
            return domains.EnterpriseDirectory{}, utils.NewAppError("AREA_NOT_FOUND", "Area not found in the selected boundary set", http.StatusNotFound, nil)
        }
        return domains.EnterpriseDirectory{}, utils.WrapAppError(err, "ENTERPRISE_DIRECTORY_FAILED", "Cannot load enterprise directory", http.StatusInternalServerError, nil)
    }
    items, err := s.repository.ListLocations(ctx, areaID, boundaryCode, limit+1)
    if err != nil {
        return domains.EnterpriseDirectory{}, utils.WrapAppError(err, "ENTERPRISE_DIRECTORY_FAILED", "Cannot load enterprise directory", http.StatusInternalServerError, nil)
    }
    truncated := len(items) > int(limit)
    if truncated { items = items[:int(limit)] }
    return domains.EnterpriseDirectory{Locations: items, Truncated: truncated}, nil
}
