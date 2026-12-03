package mgmtscenario

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/google/uuid"
)

// Service projects on-disk kcaddy.yaml as the single live GUI scenario.
type Service struct {
	cfg ConfigReader
}

// New constructs a live-scenario projector. cfg may be nil (List/Get then error).
func New(cfg ConfigReader) *Service {
	return &Service{cfg: cfg}
}

// List returns exactly one live row named kcaddy.yaml.
func (s *Service) List(ctx context.Context) (api.MgmtScenarioList, error) {
	detail, err := s.project(ctx)
	if err != nil {
		return api.MgmtScenarioList{}, err
	}
	return api.MgmtScenarioList{
		Data:       []api.MgmtScenario{toListRow(detail)},
		NextCursor: nil,
	}, nil
}

// Get returns the live scenario with components grouped by GUI section.
func (s *Service) Get(ctx context.Context, scenarioID api.MgmtScenarioId) (api.MgmtScenarioDetail, error) {
	if uuid.UUID(scenarioID) != LiveScenarioID() {
		return api.MgmtScenarioDetail{}, ErrNotFound
	}
	return s.project(ctx)
}

// ListComponents returns one GUI section of the live scenario.
func (s *Service) ListComponents(ctx context.Context, scenarioID api.MgmtScenarioId, section api.MgmtComponentSection) (api.MgmtComponentList, error) {
	if !section.Valid() {
		return api.MgmtComponentList{}, ErrInvalidSection
	}
	detail, err := s.Get(ctx, scenarioID)
	if err != nil {
		return api.MgmtComponentList{}, err
	}
	return api.MgmtComponentList{
		Data:       sectionSlice(detail, section),
		NextCursor: nil,
	}, nil
}

// GetComponent returns one component in a GUI section.
func (s *Service) GetComponent(ctx context.Context, scenarioID api.MgmtScenarioId, section api.MgmtComponentSection, componentID api.MgmtComponentId) (api.MgmtComponent, error) {
	if !section.Valid() {
		return api.MgmtComponent{}, ErrInvalidSection
	}
	list, err := s.ListComponents(ctx, scenarioID, section)
	if err != nil {
		return api.MgmtComponent{}, err
	}
	for _, c := range list.Data {
		if uuid.UUID(c.Id) == uuid.UUID(componentID) {
			return c, nil
		}
	}
	return api.MgmtComponent{}, ErrNotFound
}

func (s *Service) project(ctx context.Context) (api.MgmtScenarioDetail, error) {
	if s == nil || s.cfg == nil {
		return api.MgmtScenarioDetail{}, ErrNotFound
	}
	doc, err := s.cfg.ReadConfig(ctx)
	if err != nil {
		return api.MgmtScenarioDetail{}, err
	}
	return projectDocument(doc), nil
}

func projectDocument(cfg api.KcaddyConfigDocument) api.MgmtScenarioDetail {
	out := emptyDetail()
	missing := cfg.Exists != nil && !*cfg.Exists
	if missing {
		out.Exists = false
		out.DecodeOk = true
		out.UpdatedAt = nil
		out.Version = nil
		return out
	}

	out.Exists = true
	out.UpdatedAt = cfg.Mtime
	version := versionOf(cfg)
	out.Version = version

	decoded, issues := caddyconfig.Decode([]byte(cfg.Content))
	if decoded == nil || decodeFailed(issues) {
		out.DecodeOk = false
		return out
	}

	out.DecodeOk = true
	fillComponents(&out, decoded)
	out.ObjectCount = countComponents(out)
	return out
}

func emptyDetail() api.MgmtScenarioDetail {
	d := api.MgmtScenarioDetail{
		Id:      LiveScenarioID(),
		Name:    "kcaddy.yaml",
		Builtin: false,
		Live:    true,
	}
	d.Components.GlobalSettings = []api.MgmtComponent{}
	d.Components.MainSite = []api.MgmtComponent{}
	d.Components.ReverseProxy = []api.MgmtComponent{}
	d.Components.ResponseHeaders = []api.MgmtComponent{}
	d.Components.Filters = []api.MgmtComponent{}
	d.Components.Matchers = []api.MgmtComponent{}
	d.Components.Site = []api.MgmtComponent{}
	return d
}

func toListRow(d api.MgmtScenarioDetail) api.MgmtScenario {
	return api.MgmtScenario{
		Id:          d.Id,
		Name:        d.Name,
		Builtin:     d.Builtin,
		Live:        d.Live,
		ObjectCount: d.ObjectCount,
		Exists:      d.Exists,
		DecodeOk:    d.DecodeOk,
		UpdatedAt:   d.UpdatedAt,
		Version:     d.Version,
	}
}

func versionOf(cfg api.KcaddyConfigDocument) *string {
	if cfg.Sha256 != nil && *cfg.Sha256 != "" {
		sha := *cfg.Sha256
		return &sha
	}
	sum := sha256.Sum256([]byte(cfg.Content))
	hexed := hex.EncodeToString(sum[:])
	return &hexed
}

func decodeFailed(issues []caddyconfig.Issue) bool {
	for _, iss := range issues {
		if iss.Severity == caddyconfig.SeverityError && (iss.Code == "yaml.parse" || iss.Code == "yaml.root_kind") {
			return true
		}
	}
	return false
}

func sectionSlice(d api.MgmtScenarioDetail, section api.MgmtComponentSection) []api.MgmtComponent {
	switch section {
	case api.GlobalSettings:
		return d.Components.GlobalSettings
	case api.MainSite:
		return d.Components.MainSite
	case api.ReverseProxy:
		return d.Components.ReverseProxy
	case api.ResponseHeaders:
		return d.Components.ResponseHeaders
	case api.Filters:
		return d.Components.Filters
	case api.Matchers:
		return d.Components.Matchers
	case api.Site:
		return d.Components.Site
	default:
		return []api.MgmtComponent{}
	}
}

func countComponents(d api.MgmtScenarioDetail) int32 {
	return int32(
		len(d.Components.GlobalSettings) +
			len(d.Components.MainSite) +
			len(d.Components.ReverseProxy) +
			len(d.Components.ResponseHeaders) +
			len(d.Components.Filters) +
			len(d.Components.Matchers) +
			len(d.Components.Site),
	)
}
