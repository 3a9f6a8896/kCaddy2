package workers

import "context"

var (
	configReloadFn     func(context.Context) error
	secretRotateFn     func(context.Context, string) error
	signaturesTailFn   func(context.Context) error
	signaturesRetainFn func(context.Context) error
)

// SetJobHandlers wires River workers to domain services (called from serve with DB).
func SetJobHandlers(reload func(context.Context) error, rotate func(context.Context, string) error) {
	configReloadFn = reload
	secretRotateFn = rotate
}

// SetSignatureHandlers wires signatures.tail / signatures.retain (DB path only).
func SetSignatureHandlers(tail, retain func(context.Context) error) {
	signaturesTailFn = tail
	signaturesRetainFn = retain
}
