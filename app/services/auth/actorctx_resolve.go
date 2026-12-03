package auth

import (
	"context"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/authctx"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// ResolveActor resolves a bearer access token into an Actor for request context.
func (s *Service) ResolveActor(accessToken string) (authctx.Actor, bool) {
	if s.db != nil {
		return s.dbResolveActor(accessToken)
	}
	username, _, profileID, err := s.ResolveBearer(accessToken)
	if err != nil {
		return authctx.Actor{}, false
	}
	return authctx.Actor{
		UserID:       profileID,
		Alias:        username,
		SessionLabel: "",
	}, true
}

func (s *Service) dbResolveActor(accessToken string) (authctx.Actor, bool) {
	ctx := context.Background()
	q := s.db.Q()

	now := time.Now()
	if uid, sid, err := ParseAccessToken(accessToken); err == nil {
		sess, err := q.GetSessionByID(ctx, gen.GetSessionByIDParams{ID: sid, Now: now})
		if err == nil && sess.UserID == uid {
			user, err := q.GetUserByID(ctx, uid)
			if err != nil {
				return authctx.Actor{}, false
			}
			return authctx.Actor{
				UserID:       openapi_types.UUID(user.ID),
				Alias:        user.Alias,
				SessionID:    openapi_types.UUID(sess.ID),
				SessionLabel: authctx.SessionLabelFor(sess.ID),
			}, true
		}
	}

	sess, err := q.GetSessionByToken(ctx, gen.GetSessionByTokenParams{AccessToken: accessToken, Now: now})
	if err != nil {
		return authctx.Actor{}, false
	}
	user, err := q.GetUserByID(ctx, sess.UserID)
	if err != nil {
		return authctx.Actor{}, false
	}
	return authctx.Actor{
		UserID:       openapi_types.UUID(user.ID),
		Alias:        user.Alias,
		SessionID:    openapi_types.UUID(sess.ID),
		SessionLabel: authctx.SessionLabelFor(sess.ID),
	}, true
}
