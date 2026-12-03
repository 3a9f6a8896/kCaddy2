package stypes

import (
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"fmt"
)

// BoolInt stores a boolean as INTEGER 0/1 (portable PG+SQLite type-map).
// Plain Go bool cannot be encoded into Postgres int4 by pgx — use this for
// every sqlc override on INTEGER boolean columns (users.is_admin, etc.).
type BoolInt bool

func (b BoolInt) Value() (driver.Value, error) {
	if b {
		return int64(1), nil
	}
	return int64(0), nil
}

func (b *BoolInt) Scan(src any) error {
	if b == nil {
		return fmt.Errorf("BoolInt: Scan on nil pointer")
	}
	switch v := src.(type) {
	case int64:
		*b = v != 0
	case int32:
		*b = v != 0
	case int:
		*b = v != 0
	case bool:
		*b = BoolInt(v)
	case []byte:
		if len(v) == 0 {
			*b = false
			return nil
		}
		*b = v[0] != '0' && v[0] != 0
	case string:
		*b = v != "" && v != "0" && v != "false"
	case nil:
		*b = false
	default:
		return fmt.Errorf("BoolInt: unsupported source type %T", src)
	}
	return nil
}

// NullBoolInt is the nullable counterpart of BoolInt (INTEGER NULL columns).
type NullBoolInt struct {
	Bool  bool
	Valid bool
}

func (n NullBoolInt) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	if n.Bool {
		return int64(1), nil
	}
	return int64(0), nil
}

func (n *NullBoolInt) Scan(src any) error {
	if n == nil {
		return fmt.Errorf("NullBoolInt: Scan on nil pointer")
	}
	if src == nil {
		n.Bool, n.Valid = false, false
		return nil
	}
	var b BoolInt
	if err := b.Scan(src); err != nil {
		return err
	}
	n.Bool, n.Valid = bool(b), true
	return nil
}

// JSONStringSlice stores []string as a JSON TEXT array in the database.
// Used for auth_challenges.methods (was TEXT[]).
type JSONStringSlice []string

func (j *JSONStringSlice) Scan(src any) error {
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	case nil:
		*j = nil
		return nil
	default:
		return fmt.Errorf("JSONStringSlice: unsupported source type %T", src)
	}
	return json.Unmarshal([]byte(s), j)
}

func (j JSONStringSlice) Value() (driver.Value, error) {
	if j == nil {
		return "[]", nil
	}
	b, err := json.Marshal([]string(j))
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Base64Bytes stores []byte as a base64-encoded TEXT string in the database.
// Used for webauthn_credentials binary fields (credential_id, public_key, aaguid).
type Base64Bytes []byte

func (b *Base64Bytes) Scan(src any) error {
	switch v := src.(type) {
	case string:
		decoded, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			return fmt.Errorf("Base64Bytes: decode %q: %w", v, err)
		}
		*b = decoded
		return nil
	case []byte:
		decoded, err := base64.StdEncoding.DecodeString(string(v))
		if err != nil {
			return fmt.Errorf("Base64Bytes: decode: %w", err)
		}
		*b = decoded
		return nil
	case nil:
		*b = nil
		return nil
	default:
		return fmt.Errorf("Base64Bytes: unsupported source type %T", src)
	}
}

func (b Base64Bytes) Value() (driver.Value, error) {
	if b == nil {
		return nil, nil
	}
	return base64.StdEncoding.EncodeToString([]byte(b)), nil
}

// NullRawJSON is nullable JSON stored as TEXT (portable PG + SQLite).
// pqtype.NullRawMessage only Scans []byte; Postgres TEXT returns string →
// "unsupported Scan, storing driver.Value type string into type []uint8".
// Shape matches pqtype.NullRawMessage so call sites stay RawMessage/Valid.
type NullRawJSON struct {
	RawMessage json.RawMessage
	Valid      bool
}

func (n *NullRawJSON) Scan(src any) error {
	if n == nil {
		return fmt.Errorf("NullRawJSON: Scan on nil pointer")
	}
	if src == nil {
		n.RawMessage, n.Valid = nil, false
		return nil
	}
	switch v := src.(type) {
	case string:
		if v == "" {
			n.RawMessage, n.Valid = nil, false
			return nil
		}
		n.RawMessage, n.Valid = json.RawMessage(v), true
		return nil
	case []byte:
		if len(v) == 0 {
			n.RawMessage, n.Valid = nil, false
			return nil
		}
		b := make([]byte, len(v))
		copy(b, v)
		n.RawMessage, n.Valid = json.RawMessage(b), true
		return nil
	default:
		return fmt.Errorf("NullRawJSON: unsupported source type %T", src)
	}
}

func (n NullRawJSON) Value() (driver.Value, error) {
	if !n.Valid || n.RawMessage == nil {
		return nil, nil
	}
	// string keeps PG TEXT round-trips scanning as string, not []byte.
	return string(n.RawMessage), nil
}
