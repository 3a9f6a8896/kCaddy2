package mgmtscenario

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/google/uuid"
)

const maxPayloadBytes = 1 << 20 // 1 MiB, same as Y2 maxKcaddyConfigBytes

// SectionValidation is the C7 overlay result (issues already HTTP-mapped).
type SectionValidation struct {
	Issues []api.MgmtIssue
	Clone  *caddyconfig.Document
}

// HasError reports whether any kept issue has severity error.
func (v SectionValidation) HasError() bool {
	for _, iss := range v.Issues {
		if iss.Severity == api.MgmtIssueSeverityError {
			return true
		}
	}
	return false
}

// ValidateSection merges payload onto a clone of the live Document and validates
// in-section. It does not write disk or reload the daemon.
func (s *Service) ValidateSection(ctx context.Context, scenarioID api.MgmtScenarioId, section api.MgmtComponentSection, payload map[string]any) (SectionValidation, error) {
	if !section.Valid() {
		return SectionValidation{}, ErrInvalidSection
	}
	if uuid.UUID(scenarioID) != LiveScenarioID() {
		return SectionValidation{}, ErrNotFound
	}
	if err := checkPayloadSize(payload); err != nil {
		return SectionValidation{}, err
	}
	if s == nil || s.cfg == nil {
		return SectionValidation{}, ErrNotFound
	}
	cfg, err := s.cfg.ReadConfig(ctx)
	if err != nil {
		return SectionValidation{}, err
	}

	missing := cfg.Exists != nil && !*cfg.Exists
	var live *caddyconfig.Document
	if !missing {
		decoded, decIssues := caddyconfig.Decode([]byte(cfg.Content))
		if decoded == nil || decodeFailed(decIssues) {
			return SectionValidation{Issues: toMgmtIssues(parseIssues(decIssues))}, nil
		}
		live = decoded
	}

	clone := cloneDocument(live)
	overlayIssues := overlaySection(clone, section, payload)

	var bag caddyconfig.IssueBag
	caddyconfig.Validate(clone, &bag)
	caddyconfig.ValidateRootJail(clone, allowedRootBase(cfg), &bag)

	kept := append([]caddyconfig.Issue{}, overlayIssues...)
	kept = append(kept, filterSectionIssues(bag.Items(), section)...)
	return SectionValidation{
		Issues: toMgmtIssues(kept),
		Clone:  clone,
	}, nil
}

func parseIssues(items []caddyconfig.Issue) []caddyconfig.Issue {
	out := make([]caddyconfig.Issue, 0, len(items))
	for _, iss := range items {
		if iss.Code == "yaml.parse" || iss.Code == "yaml.root_kind" {
			out = append(out, iss)
		}
	}
	if len(out) == 0 {
		return items
	}
	return out
}

func checkPayloadSize(payload map[string]any) error {
	if payload == nil {
		return nil
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if len(b) > maxPayloadBytes {
		return ErrOversize
	}
	return nil
}

func allowedRootBase(cfg api.KcaddyConfigDocument) string {
	if base := strings.TrimSpace(os.Getenv("KCADDY_ROOT")); base != "" {
		return filepath.Clean(base)
	}
	if strings.TrimSpace(cfg.Path) != "" {
		return filepath.Clean(filepath.Dir(cfg.Path))
	}
	return ""
}
