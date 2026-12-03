package engagement

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

var (
	ErrEngagementNotFound = errors.New("engagement not found")
	ErrMemberNotFound     = errors.New("engagement member not found")
	ErrBackupDataRequired = errors.New("backup import requires confirm_overwrite in data")
)

type Service struct {
	db       *store.DB     // nil = memory mode
	notifier port.Notifier // nil = no WS broadcasts

	// memory-mode fields
	mu          sync.RWMutex
	engagements map[openapi_types.UUID]*engagementRecord
}

type engagementRecord struct {
	item    api.Engagement
	members map[openapi_types.UUID]api.EngagementMember
	deleted bool
}

func NewService() *Service {
	svc := &Service{
		engagements: map[openapi_types.UUID]*engagementRecord{},
	}

	for i := 0; i < 3; i++ {
		created := svc.CreateEngagement(api.EngagementCreate{
			Name:  fmt.Sprintf("Engagement %d", i+1),
			Alias: fmt.Sprintf("eng-%d", i+1),
		})
		role := api.RoleKey("user")
		createdBy := newUUID()
		_, _ = svc.AssignMember(created.Id, api.EngagementMemberAssignRequest{
			UserId:         createdBy,
			EngagementRole: role,
		})
	}

	return svc
}

func (s *Service) ListEngagements() api.EngagementList {
	if s.db != nil {
		return s.dbListEngagements()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]api.Engagement, 0, len(s.engagements))
	for _, rec := range s.engagements {
		if rec.deleted {
			continue
		}
		items = append(items, rec.item)
	}
	return api.EngagementList{Data: items, NextCursor: nil}
}

func (s *Service) CreateEngagement(req api.EngagementCreate) api.Engagement {
	if s.db != nil {
		return s.dbCreateEngagement(req)
	}
	now := time.Now().UTC()
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	eng := api.Engagement{
		Id:              newUUID(),
		Name:            req.Name,
		Alias:           req.Alias,
		Active:          active,
		CreatedAt:       now,
		UpdatedAt:       now,
		CustomerName:    req.CustomerName,
		PhysicalAddress: req.PhysicalAddress,
		ContactName:     req.ContactName,
		ContactEmail:    req.ContactEmail,
		ContactPhone:    req.ContactPhone,
		Description:     req.Description,
		CreatedBy:       nil,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.engagements[eng.Id] = &engagementRecord{
		item:    eng,
		members: map[openapi_types.UUID]api.EngagementMember{},
	}
	return eng
}

func (s *Service) GetEngagement(engagementID openapi_types.UUID) (api.Engagement, error) {
	if s.db != nil {
		return s.dbGetEngagement(engagementID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.engagements[engagementID]
	if !ok || rec.deleted {
		return api.Engagement{}, ErrEngagementNotFound
	}
	return rec.item, nil
}

func (s *Service) UpdateEngagement(engagementID openapi_types.UUID, req api.EngagementUpdate) (api.Engagement, error) {
	if s.db != nil {
		return s.dbUpdateEngagement(engagementID, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.engagements[engagementID]
	if !ok || rec.deleted {
		return api.Engagement{}, ErrEngagementNotFound
	}
	if req.Name != nil {
		rec.item.Name = *req.Name
	}
	if req.Alias != nil {
		rec.item.Alias = *req.Alias
	}
	if req.Active != nil {
		rec.item.Active = *req.Active
	}
	if req.CustomerName != nil {
		rec.item.CustomerName = req.CustomerName
	}
	if req.PhysicalAddress != nil {
		rec.item.PhysicalAddress = req.PhysicalAddress
	}
	if req.ContactName != nil {
		rec.item.ContactName = req.ContactName
	}
	if req.ContactEmail != nil {
		rec.item.ContactEmail = req.ContactEmail
	}
	if req.ContactPhone != nil {
		rec.item.ContactPhone = req.ContactPhone
	}
	if req.Description != nil {
		rec.item.Description = req.Description
	}
	rec.item.UpdatedAt = time.Now().UTC()
	return rec.item, nil
}

func (s *Service) DeleteEngagement(engagementID openapi_types.UUID) error {
	if s.db != nil {
		return s.dbDeleteEngagement(engagementID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.engagements[engagementID]
	if !ok || rec.deleted {
		return ErrEngagementNotFound
	}
	rec.deleted = true
	rec.item.UpdatedAt = time.Now().UTC()
	return nil
}

func (s *Service) DeleteEngagements(req api.BulkIdRequest) api.BulkDeleteResult {
	if s.db != nil {
		return s.dbDeleteEngagements(req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var deleted int32
	for _, id := range req.Ids {
		rec, ok := s.engagements[id]
		if !ok || rec.deleted {
			continue
		}
		rec.deleted = true
		rec.item.UpdatedAt = time.Now().UTC()
		deleted++
	}
	return api.BulkDeleteResult{DeletedCount: deleted}
}

func (s *Service) ListMembers(engagementID openapi_types.UUID) (api.EngagementMemberList, error) {
	if s.db != nil {
		return s.dbListMembers(engagementID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.engagements[engagementID]
	if !ok || rec.deleted {
		return api.EngagementMemberList{}, ErrEngagementNotFound
	}
	members := make([]api.EngagementMember, 0, len(rec.members))
	for _, member := range rec.members {
		members = append(members, member)
	}
	return api.EngagementMemberList{Data: members, NextCursor: nil}, nil
}

func (s *Service) AssignMember(engagementID openapi_types.UUID, req api.EngagementMemberAssignRequest) (api.EngagementMember, error) {
	if s.db != nil {
		return s.dbAssignMember(engagementID, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.engagements[engagementID]
	if !ok || rec.deleted {
		return api.EngagementMember{}, ErrEngagementNotFound
	}
	member := api.EngagementMember{
		UserId:         req.UserId,
		EngagementRole: req.EngagementRole,
		Alias:          strPtr(fmt.Sprintf("user-%s", req.UserId.String()[:8])),
	}
	rec.members[req.UserId] = member
	rec.item.UpdatedAt = time.Now().UTC()
	return member, nil
}

func (s *Service) RemoveMember(engagementID, userID openapi_types.UUID) error {
	if s.db != nil {
		return s.dbRemoveMember(engagementID, userID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.engagements[engagementID]
	if !ok || rec.deleted {
		return ErrEngagementNotFound
	}
	if _, ok := rec.members[userID]; !ok {
		return ErrMemberNotFound
	}
	delete(rec.members, userID)
	rec.item.UpdatedAt = time.Now().UTC()
	return nil
}

func (s *Service) ExportFullBackup() api.BackupPayload {
	if s.db != nil {
		return s.dbExportFullBackup()
	}
	return api.BackupPayload{
		Version:         "1.0",
		Scope:           api.BackupPayloadScopeFull,
		ExportedAt:      timePtr(time.Now().UTC()),
		SecretsIncluded: boolPtr(false),
		Data:            &api.BackupPayload_Data{},
	}
}

func (s *Service) ImportFullBackup(payload api.BackupPayload) (api.BackupImportResult, error) {
	if s.db != nil {
		return s.dbImportFullBackup(payload)
	}
	overwritten := int32(0)
	return api.BackupImportResult{
		Scope:            api.BackupImportResultScopeFull,
		ImportedCount:    1,
		OverwrittenCount: &overwritten,
		ForcedLogout:     true,
	}, nil
}

func (s *Service) ExportEntityBackup(entity api.BackupEntity) api.BackupPayload {
	scope := api.BackupPayloadScope(entity)
	return api.BackupPayload{
		Version:         "1.0",
		Scope:           scope,
		ExportedAt:      timePtr(time.Now().UTC()),
		SecretsIncluded: boolPtr(false),
		Data:            &api.BackupPayload_Data{},
	}
}

func (s *Service) ImportEntityBackup(entity api.BackupEntity) api.BackupImportResult {
	scope := api.BackupImportResultScope(entity)
	overwritten := int32(0)
	return api.BackupImportResult{
		Scope:            scope,
		ImportedCount:    1,
		OverwrittenCount: &overwritten,
		ForcedLogout:     false,
	}
}

func boolPtr(v bool) *bool           { return &v }
func strPtr(v string) *string        { return &v }
func timePtr(v time.Time) *time.Time { return &v }

func newUUID() openapi_types.UUID {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("engagement random uuid: %v", err))
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return openapi_types.UUID(buf)
}
