package users_test

import (
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/admin/users"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Characterization tests — lock current memory-mode behaviour before structural moves.

func newSvc() *users.Service { return users.NewService() }

func TestListUsers_HasSeedUsers(t *testing.T) {
	svc := newSvc()
	list := svc.ListUsers()
	assert.GreaterOrEqual(t, len(list.Data), 3, "expect seeded users: admin, analyst, reader-one, …")
}

func TestCreateUser_AppearsInList(t *testing.T) {
	svc := newSvc()
	before := len(svc.ListUsers().Data)
	email := openapi_types.Email("new@example.com")
	u, err := svc.CreateUser(api.UserCreate{Alias: "newuser", Email: &email, Password: "pass"})
	require.NoError(t, err)
	assert.Equal(t, "newuser", u.Alias)
	after := svc.ListUsers()
	assert.Equal(t, before+1, len(after.Data))
}

func TestGetUser_Found(t *testing.T) {
	svc := newSvc()
	list := svc.ListUsers()
	require.NotEmpty(t, list.Data)
	got, err := svc.GetUser(list.Data[0].Id)
	require.NoError(t, err)
	assert.Equal(t, list.Data[0].Id, got.Id)
}

func TestGetUser_NotFound(t *testing.T) {
	svc := newSvc()
	_, err := svc.GetUser([16]byte{})
	assert.ErrorIs(t, err, users.ErrUserNotFound)
}

func TestUpdateUser_ChangesAlias(t *testing.T) {
	svc := newSvc()
	list := svc.ListUsers()
	require.NotEmpty(t, list.Data)
	alias := "renamed"
	updated, err := svc.UpdateUser(list.Data[0].Id, api.UserUpdate{Alias: &alias})
	require.NoError(t, err)
	assert.Equal(t, "renamed", updated.Alias)
}

func TestDeleteUser_HidesFromList(t *testing.T) {
	svc := newSvc()
	list := svc.ListUsers()
	require.NotEmpty(t, list.Data)
	id := list.Data[0].Id
	require.NoError(t, svc.DeleteUser(id))
	_, err := svc.GetUser(id)
	assert.ErrorIs(t, err, users.ErrUserNotFound)
}

func TestDeleteUsers_BulkCount(t *testing.T) {
	svc := newSvc()
	list := svc.ListUsers()
	require.GreaterOrEqual(t, len(list.Data), 2)
	ids := []openapi_types.UUID{list.Data[0].Id, list.Data[1].Id}
	result := svc.DeleteUsers(api.BulkIdRequest{Ids: ids})
	assert.Equal(t, int32(2), result.DeletedCount)
}

func TestListRoles_HasDefaults(t *testing.T) {
	svc := newSvc()
	roles := svc.ListRoles()
	assert.GreaterOrEqual(t, len(roles.Data), 3)
}

func TestListRoleUsers_AdminRole(t *testing.T) {
	svc := newSvc()
	list, err := svc.ListRoleUsers("admin")
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(list.Data), 1)
}

func TestListRoleUsers_UnknownRole_Error(t *testing.T) {
	svc := newSvc()
	_, err := svc.ListRoleUsers("nosuchrole")
	assert.ErrorIs(t, err, users.ErrRoleNotFound)
}

func TestAssignUsersToRole(t *testing.T) {
	svc := newSvc()
	list := svc.ListUsers()
	require.NotEmpty(t, list.Data)
	result, err := svc.AssignUsersToRole("reader", api.RoleAssignmentRequest{
		UserIds: []openapi_types.UUID{list.Data[0].Id},
	})
	require.NoError(t, err)
	assert.Equal(t, api.RoleKey("reader"), result.RoleKey)
	assert.Equal(t, int32(1), result.AssignedCount)
}

func TestListUserSessions_HasSeedSessions(t *testing.T) {
	svc := newSvc()
	list := svc.ListUsers()
	require.NotEmpty(t, list.Data)
	sessions, err := svc.ListUserSessions(list.Data[0].Id)
	require.NoError(t, err)
	assert.Equal(t, 2, len(sessions.Data), "seed creates 2 sessions per user")
}

func TestRevokeUserSessions_ClearsAll(t *testing.T) {
	svc := newSvc()
	list := svc.ListUsers()
	require.NotEmpty(t, list.Data)
	id := list.Data[0].Id
	result, err := svc.RevokeUserSessions(id)
	require.NoError(t, err)
	assert.Equal(t, int32(2), result.RevokedCount)
	sessions, _ := svc.ListUserSessions(id)
	assert.Empty(t, sessions.Data)
}

func TestSetUserPassword_NotFound(t *testing.T) {
	svc := newSvc()
	_, err := svc.SetUserPassword([16]byte{}, api.AdminSetPasswordRequest{NewPassword: "x"})
	assert.ErrorIs(t, err, users.ErrUserNotFound)
}
