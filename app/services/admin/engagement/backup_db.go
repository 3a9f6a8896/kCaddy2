package engagement

import (
	"context"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
)

func (s *Service) dbExportFullBackup() api.BackupPayload {
	ctx := context.Background()
	q := s.db.Q()
	now := time.Now().UTC()
	users := []map[string]interface{}{}
	engagements := []map[string]interface{}{}

	userRows, _ := q.ListUsersForBackup(ctx)
	for _, u := range userRows {
		row := map[string]interface{}{
			"id": u.ID.String(), "alias": u.Alias, "password_hash": u.PasswordHash,
		}
		if u.FirstName.Valid {
			row["first_name"] = u.FirstName.String
		}
		if u.LastName.Valid {
			row["last_name"] = u.LastName.String
		}
		if u.Email.Valid {
			row["email"] = u.Email.String
		}
		users = append(users, row)
	}
	engRows, _ := q.ListEngagementsForBackup(ctx)
	for _, e := range engRows {
		row := map[string]interface{}{
			"id": e.ID.String(), "name": e.Name, "alias": e.Alias, "active": e.Active,
		}
		if e.CustomerName.Valid {
			row["customer_name"] = e.CustomerName.String
		}
		if e.PhysicalAddress.Valid {
			row["physical_address"] = e.PhysicalAddress.String
		}
		if e.ContactName.Valid {
			row["contact_name"] = e.ContactName.String
		}
		if e.ContactEmail.Valid {
			row["contact_email"] = e.ContactEmail.String
		}
		if e.ContactPhone.Valid {
			row["contact_phone"] = e.ContactPhone.String
		}
		if e.Description.Valid {
			row["description"] = e.Description.String
		}
		if e.CreatedBy.Valid {
			row["created_by"] = e.CreatedBy.UUID.String()
		}
		engagements = append(engagements, row)
	}
	data := &api.BackupPayload_Data{Users: &users, Engagements: &engagements}
	audit.SystemBackupExport(ctx, "full")
	si := false
	return api.BackupPayload{
		Version:         "1.0",
		Scope:           api.BackupPayloadScopeFull,
		ExportedAt:      &now,
		SecretsIncluded: &si,
		Data:            data,
	}
}
