package engagement

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// NewDBService returns an admin engagement Service backed by PostgreSQL.
// n may be nil — WS broadcasts are skipped if no notifier is provided.
func NewDBService(db *store.DB, n port.Notifier) *Service {
	return &Service{db: db, notifier: n}
}

func (s *Service) dbListEngagements() api.EngagementList {
	ctx := context.Background()
	rows, err := s.db.Q().ListEngagements(ctx)
	if err != nil {
		return api.EngagementList{Data: []api.Engagement{}, NextCursor: nil}
	}
	items := make([]api.Engagement, 0, len(rows))
	for _, r := range rows {
		items = append(items, engagementRowToAPI(r))
	}
	return api.EngagementList{Data: items, NextCursor: nil}
}

func (s *Service) dbCreateEngagement(req api.EngagementCreate) api.Engagement {
	ctx := context.Background()
	active := true
	if req.Active != nil {
		active = *req.Active
	}

	var customerName, physAddr, contactName, contactEmail, contactPhone, description sql.NullString
	if req.CustomerName != nil {
		customerName = sql.NullString{String: *req.CustomerName, Valid: true}
	}
	if req.PhysicalAddress != nil {
		physAddr = sql.NullString{String: *req.PhysicalAddress, Valid: true}
	}
	if req.ContactName != nil {
		contactName = sql.NullString{String: *req.ContactName, Valid: true}
	}
	if req.ContactEmail != nil {
		contactEmail = sql.NullString{String: string(*req.ContactEmail), Valid: true}
	}
	if req.ContactPhone != nil {
		contactPhone = sql.NullString{String: *req.ContactPhone, Valid: true}
	}
	if req.Description != nil {
		description = sql.NullString{String: *req.Description, Valid: true}
	}

	engID, _ := uuid.NewV7()
	engNow := time.Now().UTC()
	row, err := s.db.Q().CreateEngagement(ctx, gen.CreateEngagementParams{
		ID:              engID,
		Name:            req.Name,
		Alias:           req.Alias,
		Active:          stypes.BoolInt(active),
		CustomerName:    customerName,
		PhysicalAddress: physAddr,
		ContactName:     contactName,
		ContactEmail:    contactEmail,
		ContactPhone:    contactPhone,
		Description:     description,
		CreatedAt:       engNow,
		UpdatedAt:       engNow,
	})
	if err != nil {
		return api.Engagement{Id: newUUID(), Name: req.Name, Alias: req.Alias, Active: active}
	}
	eng := createEngagementRowToAPI(row)
	audit.AdminEngagementCreate(ctx, row.ID.String(), row.Name, row.Alias)
	if s.notifier != nil {
		s.notifier.BroadcastRowAppend("engagements", row.ID.String())
	}
	return eng
}

func (s *Service) dbGetEngagement(engagementID openapi_types.UUID) (api.Engagement, error) {
	ctx := context.Background()
	row, err := s.db.Q().GetEngagement(ctx, uuid.UUID(engagementID))
	if err != nil {
		return api.Engagement{}, ErrEngagementNotFound
	}
	return getEngagementRowToAPI(row), nil
}

func (s *Service) dbUpdateEngagement(engagementID openapi_types.UUID, req api.EngagementUpdate) (api.Engagement, error) {
	ctx := context.Background()
	id := uuid.UUID(engagementID)

	// Fetch current to supply COALESCE params for unchanged non-null fields.
	current, err := s.db.Q().GetEngagement(ctx, id)
	if err != nil {
		return api.Engagement{}, ErrEngagementNotFound
	}

	newName := current.Name
	if req.Name != nil {
		newName = *req.Name
	}
	newAlias := current.Alias
	if req.Alias != nil {
		newAlias = *req.Alias
	}
	newActive := current.Active
	if req.Active != nil {
		newActive = stypes.BoolInt(*req.Active)
	}

	var customerName, physAddr, contactName, contactEmail, contactPhone, description sql.NullString
	if req.CustomerName != nil {
		customerName = sql.NullString{String: *req.CustomerName, Valid: true}
	} else {
		customerName = current.CustomerName
	}
	if req.PhysicalAddress != nil {
		physAddr = sql.NullString{String: *req.PhysicalAddress, Valid: true}
	} else {
		physAddr = current.PhysicalAddress
	}
	if req.ContactName != nil {
		contactName = sql.NullString{String: *req.ContactName, Valid: true}
	} else {
		contactName = current.ContactName
	}
	if req.ContactEmail != nil {
		contactEmail = sql.NullString{String: string(*req.ContactEmail), Valid: true}
	} else {
		contactEmail = current.ContactEmail
	}
	if req.ContactPhone != nil {
		contactPhone = sql.NullString{String: *req.ContactPhone, Valid: true}
	} else {
		contactPhone = current.ContactPhone
	}
	if req.Description != nil {
		description = sql.NullString{String: *req.Description, Valid: true}
	} else {
		description = current.Description
	}

	row, err := s.db.Q().UpdateEngagement(ctx, gen.UpdateEngagementParams{
		ID:              id,
		Name:            newName,
		Alias:           newAlias,
		Active:          newActive,
		CustomerName:    customerName,
		PhysicalAddress: physAddr,
		ContactName:     contactName,
		ContactEmail:    contactEmail,
		ContactPhone:    contactPhone,
		Description:     description,
		UpdatedAt:       time.Now().UTC(),
	})
	if err != nil {
		return api.Engagement{}, ErrEngagementNotFound
	}
	audit.AdminEngagementUpdate(ctx, engagementID.String())
	eng := updateEngagementRowToAPI(row)
	if s.notifier != nil {
		s.notifier.BroadcastRecordPatch("engagements", engagementID.String())
	}
	return eng, nil
}

func (s *Service) dbDeleteEngagement(engagementID openapi_types.UUID) error {
	ctx := context.Background()
	var engName string
	if row, err := s.db.Q().GetEngagement(ctx, uuid.UUID(engagementID)); err == nil {
		engName = row.Name
	}
	delNow := time.Now().UTC()
	if err := s.db.Q().SoftDeleteEngagement(ctx, gen.SoftDeleteEngagementParams{
		ID:        uuid.UUID(engagementID),
		DeletedAt: sql.NullTime{Time: delNow, Valid: true},
		UpdatedAt: delNow,
	}); err != nil {
		return err
	}
	audit.AdminEngagementDelete(ctx, engagementID.String(), engName)
	if s.notifier != nil {
		s.notifier.BroadcastRowRemove("engagements", engagementID.String())
	}
	return nil
}

func (s *Service) dbDeleteEngagements(req api.BulkIdRequest) api.BulkDeleteResult {
	ctx := context.Background()
	ids := make([]uuid.UUID, 0, len(req.Ids))
	for _, id := range req.Ids {
		ids = append(ids, uuid.UUID(id))
	}
	bulkNow := time.Now().UTC()
	_ = s.db.Q().SoftDeleteEngagements(ctx, gen.SoftDeleteEngagementsParams{
		IdsJson:   []byte(store.UUIDsToJSON(ids)),
		DeletedAt: sql.NullTime{Time: bulkNow, Valid: true},
		UpdatedAt: bulkNow,
	})
	return api.BulkDeleteResult{DeletedCount: int32(len(ids))}
}

func (s *Service) dbListMembers(engagementID openapi_types.UUID) (api.EngagementMemberList, error) {
	ctx := context.Background()
	if _, err := s.db.Q().GetEngagement(ctx, uuid.UUID(engagementID)); err != nil {
		return api.EngagementMemberList{}, ErrEngagementNotFound
	}
	rows, err := s.db.Q().ListEngagementMembers(ctx, uuid.UUID(engagementID))
	if err != nil {
		return api.EngagementMemberList{Data: []api.EngagementMember{}, NextCursor: nil}, nil
	}
	members := make([]api.EngagementMember, 0, len(rows))
	for _, r := range rows {
		alias := r.Alias
		m := api.EngagementMember{
			UserId:         openapi_types.UUID(r.UserID),
			EngagementRole: api.RoleKey(r.EngagementRole),
			Alias:          &alias,
		}
		members = append(members, m)
	}
	return api.EngagementMemberList{Data: members, NextCursor: nil}, nil
}

func (s *Service) dbAssignMember(engagementID openapi_types.UUID, req api.EngagementMemberAssignRequest) (api.EngagementMember, error) {
	ctx := context.Background()
	if _, err := s.db.Q().GetEngagement(ctx, uuid.UUID(engagementID)); err != nil {
		return api.EngagementMember{}, ErrEngagementNotFound
	}
	_ = s.db.Q().UpsertEngagementMember(ctx, gen.UpsertEngagementMemberParams{
		EngagementID:   uuid.UUID(engagementID),
		UserID:         uuid.UUID(req.UserId),
		EngagementRole: string(req.EngagementRole),
	})
	if s.notifier != nil {
		s.notifier.BroadcastRecordPatch("engagements", engagementID.String())
	}
	audit.AdminEngagementMemberAssign(ctx, engagementID.String(), req.UserId.String(), string(req.EngagementRole))
	alias := fmt.Sprintf("user-%s", req.UserId.String()[:8])
	return api.EngagementMember{
		UserId:         req.UserId,
		EngagementRole: req.EngagementRole,
		Alias:          &alias,
	}, nil
}

func (s *Service) dbRemoveMember(engagementID, userID openapi_types.UUID) error {
	ctx := context.Background()
	if _, err := s.db.Q().GetEngagement(ctx, uuid.UUID(engagementID)); err != nil {
		return ErrEngagementNotFound
	}
	err := s.db.Q().RemoveEngagementMember(ctx, gen.RemoveEngagementMemberParams{
		EngagementID: uuid.UUID(engagementID),
		UserID:       uuid.UUID(userID),
	})
	if err != nil {
		return ErrMemberNotFound
	}
	if s.notifier != nil {
		s.notifier.BroadcastRecordPatch("engagements", engagementID.String())
	}
	audit.AdminEngagementMemberRemove(ctx, engagementID.String(), userID.String())
	return nil
}

// Row converters.

func engagementRowToAPI(row gen.ListEngagementsRow) api.Engagement {
	e := api.Engagement{
		Id:        openapi_types.UUID(row.ID),
		Name:      row.Name,
		Alias:     row.Alias,
		Active:    bool(row.Active),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
	optStr(&e.CustomerName, row.CustomerName)
	optStr(&e.PhysicalAddress, row.PhysicalAddress)
	optStr(&e.ContactName, row.ContactName)
	if row.ContactEmail.Valid {
		em := openapi_types.Email(row.ContactEmail.String)
		e.ContactEmail = &em
	}
	optStr(&e.ContactPhone, row.ContactPhone)
	optStr(&e.Description, row.Description)
	if row.CreatedBy.Valid {
		id := openapi_types.UUID(row.CreatedBy.UUID)
		e.CreatedBy = &id
	}
	return e
}

func createEngagementRowToAPI(row gen.CreateEngagementRow) api.Engagement {
	e := api.Engagement{
		Id:        openapi_types.UUID(row.ID),
		Name:      row.Name,
		Alias:     row.Alias,
		Active:    bool(row.Active),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
	optStr(&e.CustomerName, row.CustomerName)
	optStr(&e.PhysicalAddress, row.PhysicalAddress)
	optStr(&e.ContactName, row.ContactName)
	if row.ContactEmail.Valid {
		em := openapi_types.Email(row.ContactEmail.String)
		e.ContactEmail = &em
	}
	optStr(&e.ContactPhone, row.ContactPhone)
	optStr(&e.Description, row.Description)
	return e
}

func getEngagementRowToAPI(row gen.GetEngagementRow) api.Engagement {
	return engagementDetailRowToAPI(
		row.ID, row.Name, row.Alias, bool(row.Active),
		row.CustomerName, row.PhysicalAddress, row.ContactName, row.ContactEmail, row.ContactPhone, row.Description,
		row.CreatedBy, row.CreatedAt, row.UpdatedAt,
	)
}

func updateEngagementRowToAPI(row gen.UpdateEngagementRow) api.Engagement {
	return engagementDetailRowToAPI(
		row.ID, row.Name, row.Alias, bool(row.Active),
		row.CustomerName, row.PhysicalAddress, row.ContactName, row.ContactEmail, row.ContactPhone, row.Description,
		row.CreatedBy, row.CreatedAt, row.UpdatedAt,
	)
}

func engagementDetailRowToAPI(
	id uuid.UUID,
	name, alias string,
	active bool,
	customerName, physicalAddress, contactName, contactEmail, contactPhone, description sql.NullString,
	createdBy uuid.NullUUID,
	createdAt, updatedAt time.Time,
) api.Engagement {
	e := api.Engagement{
		Id:        openapi_types.UUID(id),
		Name:      name,
		Alias:     alias,
		Active:    active,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
	optStr(&e.CustomerName, customerName)
	optStr(&e.PhysicalAddress, physicalAddress)
	optStr(&e.ContactName, contactName)
	if contactEmail.Valid {
		em := openapi_types.Email(contactEmail.String)
		e.ContactEmail = &em
	}
	optStr(&e.ContactPhone, contactPhone)
	optStr(&e.Description, description)
	if createdBy.Valid {
		cid := openapi_types.UUID(createdBy.UUID)
		e.CreatedBy = &cid
	}
	return e
}

func optStr(dst **string, src sql.NullString) {
	if src.Valid {
		s := src.String
		*dst = &s
	}
}
