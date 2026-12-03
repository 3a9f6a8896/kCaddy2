package mgmtsignatures

import (
	"context"

	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
)

// Catalog is the sqlc subset used by the signatures service.
type Catalog interface {
	GetSignatureByKindValue(ctx context.Context, arg gen.GetSignatureByKindValueParams) (gen.Signature, error)
	GetSignatureByID(ctx context.Context, id uuid.UUID) (gen.Signature, error)
	GetLiveSignature(ctx context.Context, id uuid.UUID) (gen.GetLiveSignatureRow, error)
	ListLiveSignatures(ctx context.Context, arg gen.ListLiveSignaturesParams) ([]gen.ListLiveSignaturesRow, error)
	InsertSignature(ctx context.Context, arg gen.InsertSignatureParams) (gen.Signature, error)
	PatchSignatureLabels(ctx context.Context, arg gen.PatchSignatureLabelsParams) (gen.Signature, error)
	SoftDeleteSignature(ctx context.Context, arg gen.SoftDeleteSignatureParams) error
	RestoreSignature(ctx context.Context, arg gen.RestoreSignatureParams) (gen.Signature, error)
	TouchSignatureSeen(ctx context.Context, arg gen.TouchSignatureSeenParams) (gen.Signature, error)
	ListSignatureMemberships(ctx context.Context, signatureID uuid.UUID) ([]gen.SignatureListMembership, error)
	ListSignatureListSources(ctx context.Context) ([]gen.SignatureListSource, error)
	GetSignatureListSource(ctx context.Context, id uuid.UUID) (gen.SignatureListSource, error)
	GetSignatureListSourceByModuleID(ctx context.Context, moduleID string) (gen.SignatureListSource, error)
	InsertSignatureListSource(ctx context.Context, arg gen.InsertSignatureListSourceParams) (gen.SignatureListSource, error)
	UpdateSignatureListSource(ctx context.Context, arg gen.UpdateSignatureListSourceParams) (gen.SignatureListSource, error)
	TouchSignatureListSourceRefresh(ctx context.Context, arg gen.TouchSignatureListSourceRefreshParams) (gen.SignatureListSource, error)
	UpsertSignatureMembership(ctx context.Context, arg gen.UpsertSignatureMembershipParams) error
	ListBlockSetCandidates(ctx context.Context) ([]gen.ListBlockSetCandidatesRow, error)
	InsertSignatureEvent(ctx context.Context, arg gen.InsertSignatureEventParams) (gen.SignatureEvent, error)
	ListSignatureEvents(ctx context.Context, arg gen.ListSignatureEventsParams) ([]gen.SignatureEvent, error)
	StampSignatureOrigin(ctx context.Context, arg gen.StampSignatureOriginParams) error
	SetSignatureVerdictBad(ctx context.Context, arg gen.SetSignatureVerdictBadParams) (gen.Signature, error)
	GetSignatureTailCursor(ctx context.Context, site string) (gen.SignatureTailCursor, error)
	ListSignatureTailCursors(ctx context.Context) ([]gen.SignatureTailCursor, error)
	UpsertSignatureTailCursor(ctx context.Context, arg gen.UpsertSignatureTailCursorParams) (gen.SignatureTailCursor, error)
	SoftDeleteAgedGoodSignatures(ctx context.Context, arg gen.SoftDeleteAgedGoodSignaturesParams) (int64, error)
	SoftDeleteAgedHoneypotOverflow(ctx context.Context, arg gen.SoftDeleteAgedHoneypotOverflowParams) (int64, error)
	SoftDeleteAgedSignatureEvents(ctx context.Context, arg gen.SoftDeleteAgedSignatureEventsParams) (int64, error)
}

// TxCatalog optionally wraps Catalog writes in a rollback-able transaction.
type TxCatalog interface {
	Catalog
	InTx(ctx context.Context, fn func(Catalog) error) error
}

var _ Catalog = (*gen.Queries)(nil)
var _ TxCatalog = (*MemCatalog)(nil)
