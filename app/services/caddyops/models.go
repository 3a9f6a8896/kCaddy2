package caddyops

import (
	"time"

	"gorm.io/gorm"
)

// DaemonInstance is one kcaddyd process generation.
// No secrets — config path and PIDs only.
type DaemonInstance struct {
	ID         string         `gorm:"type:text;primaryKey"`
	StartedAt  time.Time      `gorm:"not null"`
	ConfigPath string         `gorm:"type:text;not null"`
	CaddyPID   int            `gorm:"column:caddy_pid;not null;default:0"`
	Hostname   string         `gorm:"type:text"`
	Version    string         `gorm:"type:text"`
	UpdatedAt  time.Time      `gorm:"not null"`
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}

// BuildRun records one compile/build attempt for a daemon.
type BuildRun struct {
	ID         string         `gorm:"type:text;primaryKey"`
	DaemonID   string         `gorm:"column:daemon_id;type:text;index;not null"`
	StartedAt  time.Time      `gorm:"not null"`
	ConfigHash string         `gorm:"column:config_hash;type:text"`
	OK         bool           `gorm:"not null"`
	Force      bool           `gorm:"not null;default:false"`
	IssueCount int            `gorm:"column:issue_count;not null;default:0"`
	FinishedAt *time.Time     `gorm:"column:finished_at"`
	OutputRoot string         `gorm:"column:output_root;type:text"`
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}

// ReloadEvent records a control-plane reload attempt.
type ReloadEvent struct {
	ID         string         `gorm:"type:text;primaryKey"`
	At         time.Time      `gorm:"not null;index"`
	OK         bool           `gorm:"not null"`
	ErrorText  string         `gorm:"column:error_text;type:text"`
	ConfigHash string         `gorm:"column:config_hash;type:text"`
	DurationMs int64          `gorm:"column:duration_ms;not null;default:0"`
	Trigger    string         `gorm:"type:text"` // ctl|signal|api
	Rebuilt    bool           `gorm:"not null;default:false"`
	Skipped    bool           `gorm:"not null;default:false"`
	RequestID  string         `gorm:"column:request_id;type:text"`
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}

// ControlAudit is an append-friendly control op audit row.
// PeerUID is PII-ish — store only when needed; never secrets.
type ControlAudit struct {
	ID        string         `gorm:"type:text;primaryKey"`
	At        time.Time      `gorm:"not null;index"`
	Op        string         `gorm:"type:text;not null"`
	PeerUID   *int           `gorm:"column:peer_uid"`
	Result    string         `gorm:"type:text"`
	Detail    string         `gorm:"type:text"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

// EffectiveConfigSnapshot stores path+hash only (no YAML body / secrets).
type EffectiveConfigSnapshot struct {
	ID         string         `gorm:"type:text;primaryKey"`
	DaemonID   string         `gorm:"column:daemon_id;type:text;index;not null"`
	TakenAt    time.Time      `gorm:"column:taken_at;not null"`
	Sha256     string         `gorm:"column:sha256;type:text;not null"`
	SizeBytes  int64          `gorm:"column:size_bytes;not null;default:0"`
	StorageRef string         `gorm:"column:storage_ref;type:text"` // path only
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}
