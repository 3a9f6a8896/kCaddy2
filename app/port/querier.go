package port

import gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"

// Querier is the engine-agnostic query interface. Both the PostgreSQL and
// SQLite adapters satisfy it; services depend on it, not on concrete engine types.
type Querier = gen.Querier
