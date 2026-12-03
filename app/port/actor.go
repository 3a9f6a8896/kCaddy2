package port

import openapi_types "github.com/oapi-codegen/runtime/types"

// Actor is the authenticated principal attached to a request context.
// Defined here so port.Auth.ResolveActor can return it without importing services.
type Actor struct {
	UserID       openapi_types.UUID
	Alias        string
	SessionID    openapi_types.UUID
	SessionLabel string
}
