package mgmtsignatures

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

const (
	allowModules = "signatures/modules"
	allowE2E     = "testing/e2e/signatures"
)

type moduleFile struct {
	ID     string `yaml:"id"`
	Kind   string `yaml:"kind"`
	Target string `yaml:"target"`
	Role   string `yaml:"role"`
	Source struct {
		Type          string `yaml:"type"`
		URL           string `yaml:"url"`
		Path          string `yaml:"path"`
		Format        string `yaml:"format"`
		CommentPrefix string `yaml:"comment_prefix"`
		Separator     string `yaml:"separator"`
	} `yaml:"source"`
	Refresh struct {
		Interval        string `yaml:"interval"`
		IfModifiedSince bool   `yaml:"if_modified_since"`
	} `yaml:"refresh"`
	License string `yaml:"license"`
}

// ListSources returns live YAML-backed list/enrichment source rows.
func (s *Service) ListSources(ctx context.Context) (api.MgmtSignatureSourceList, error) {
	out := api.MgmtSignatureSourceList{Data: []api.MgmtSignatureSource{}}
	cat := s.catalog()
	if cat == nil {
		return out, nil
	}
	rows, err := cat.ListSignatureListSources(ctx)
	if err != nil {
		return api.MgmtSignatureSourceList{}, err
	}
	out.Data = make([]api.MgmtSignatureSource, 0, len(rows))
	for _, row := range rows {
		out.Data = append(out.Data, toSource(row))
	}
	return out, nil
}

// Apply upserts git-tracked YAML modules and overlay memberships. Never writes verdict.
func (s *Service) Apply(ctx context.Context, req api.MgmtSignatureApplyRequest) (api.MgmtSignatureApplyResult, error) {
	empty := api.MgmtSignatureApplyResult{}
	cat := s.catalog()
	if cat == nil {
		return empty, ErrDatabaseRequired
	}
	mods, err := s.loadModules()
	if err != nil {
		return empty, err
	}
	wanted := map[string]struct{}{}
	if req.ModuleIds != nil {
		for _, id := range *req.ModuleIds {
			id = strings.TrimSpace(id)
			if id != "" {
				wanted[id] = struct{}{}
			}
		}
	}
	ja4Map := loadJA4Mapping(s.root)
	var applied, skipped int32
	for _, mod := range mods {
		if len(wanted) > 0 {
			if _, ok := wanted[mod.ID]; !ok {
				continue
			}
		}
		ok, err := s.applyModule(ctx, cat, mod, ja4Map)
		if err != nil {
			return empty, err
		}
		if ok {
			applied++
		} else {
			skipped++
		}
	}
	s.requestAsync("apply")
	return api.MgmtSignatureApplyResult{AppliedCount: applied, SkippedCount: skipped}, nil
}

// Refresh re-reads a file source or records http_refresh_deferred for http sources.
func (s *Service) Refresh(ctx context.Context, id uuid.UUID) (api.MgmtSignatureSource, error) {
	cat := s.catalog()
	if cat == nil {
		return api.MgmtSignatureSource{}, ErrDatabaseRequired
	}
	row, err := cat.GetSignatureListSource(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.MgmtSignatureSource{}, ErrNotFound
		}
		return api.MgmtSignatureSource{}, err
	}
	now := s.clock()
	switch row.SourceType {
	case "http":
		touched, err := cat.TouchSignatureListSourceRefresh(ctx, gen.TouchSignatureListSourceRefreshParams{
			LastRefreshAt: sql.NullTime{Time: now, Valid: true},
			LastError:     sql.NullString{String: httpRefreshDeferred, Valid: true},
			UpdatedAt:     now,
			ID:            row.ID,
		})
		if err != nil {
			return api.MgmtSignatureSource{}, err
		}
		s.requestAsync("refresh")
		return toSource(touched), nil
	case "file":
		if !row.Path.Valid {
			return api.MgmtSignatureSource{}, ErrPathEscape
		}
		abs, err := jailFilePath(s.root, row.Path.String)
		if err != nil {
			return api.MgmtSignatureSource{}, err
		}
		body, err := os.ReadFile(abs)
		if err != nil {
			return api.MgmtSignatureSource{}, ErrPathEscape
		}
		mod := moduleFromSource(row)
		if err := s.applyValues(ctx, cat, row, mod, body, loadJA4Mapping(s.root)); err != nil {
			return api.MgmtSignatureSource{}, err
		}
		touched, err := cat.TouchSignatureListSourceRefresh(ctx, gen.TouchSignatureListSourceRefreshParams{
			LastRefreshAt: sql.NullTime{Time: now, Valid: true},
			LastError:     sql.NullString{},
			UpdatedAt:     now,
			ID:            row.ID,
		})
		if err != nil {
			return api.MgmtSignatureSource{}, err
		}
		s.requestAsync("refresh")
		return toSource(touched), nil
	default:
		return api.MgmtSignatureSource{}, ErrBadRequest
	}
}

func (s *Service) loadModules() ([]moduleFile, error) {
	dir := filepath.Join(s.root, filepath.FromSlash(allowModules))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []moduleFile
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml") {
			continue
		}
		rel := filepath.ToSlash(filepath.Join(allowModules, name))
		abs, err := jailFilePath(s.root, rel)
		if err != nil {
			continue
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		var mod moduleFile
		if err := yaml.Unmarshal(raw, &mod); err != nil {
			continue
		}
		mod.ID = strings.TrimSpace(mod.ID)
		if mod.ID == "" {
			continue
		}
		out = append(out, mod)
	}
	return out, nil
}

func (s *Service) applyModule(ctx context.Context, cat Catalog, mod moduleFile, ja4Map map[string][2]string) (bool, error) {
	if !validModule(mod) {
		return false, nil
	}
	now := s.clock()
	storedURL := ""
	storedPath := strings.TrimSpace(mod.Source.Path)
	if mod.Source.Type == "http" {
		storedURL = sanitizeHTTPURL(mod.Source.URL)
		storedPath = ""
	} else {
		if _, err := jailFilePath(s.root, storedPath); err != nil {
			return false, nil
		}
	}
	src, err := s.upsertSource(ctx, cat, mod, storedURL, storedPath)
	if err != nil {
		return false, err
	}
	if mod.Source.Type == "http" {
		return true, nil
	}
	abs, err := jailFilePath(s.root, storedPath)
	if err != nil {
		return false, nil
	}
	body, err := os.ReadFile(abs)
	if err != nil {
		return false, nil
	}
	if err := s.applyValues(ctx, cat, src, mod, body, ja4Map); err != nil {
		return false, err
	}
	_, err = cat.TouchSignatureListSourceRefresh(ctx, gen.TouchSignatureListSourceRefreshParams{
		LastRefreshAt: sql.NullTime{Time: now, Valid: true},
		LastError:     sql.NullString{},
		UpdatedAt:     now,
		ID:            src.ID,
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

func validModule(mod moduleFile) bool {
	switch mod.Kind {
	case "list", "enrichment", "local_catalog":
	default:
		return false
	}
	switch mod.Target {
	case "ip", "ua", "ja4":
	default:
		return false
	}
	switch mod.Role {
	case "blacklist", "whitelist", "enrich":
	default:
		return false
	}
	switch mod.Source.Type {
	case "file", "http":
	default:
		return false
	}
	format := strings.TrimSpace(mod.Source.Format)
	switch format {
	case "", "ip_lines", "ua_lines", "ja4_csv", "line_list":
	default:
		return false
	}
	if mod.Source.Type == "file" && strings.TrimSpace(mod.Source.Path) == "" {
		return false
	}
	return true
}

func (s *Service) upsertSource(ctx context.Context, cat Catalog, mod moduleFile, storedURL, storedPath string) (gen.SignatureListSource, error) {
	t := s.clock()
	_, err := cat.GetSignatureListSourceByModuleID(ctx, mod.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return gen.SignatureListSource{}, err
	}
	sep := normalizeSeparator(mod.Source.Separator)
	argUp := gen.UpdateSignatureListSourceParams{
		Kind:            mod.Kind,
		Target:          mod.Target,
		Role:            mod.Role,
		SourceType:      mod.Source.Type,
		Url:             nullString(storedURL),
		Path:            nullString(storedPath),
		Format:          nullString(mod.Source.Format),
		CommentPrefix:   nullString(mod.Source.CommentPrefix),
		Separator:       nullString(sep),
		RefreshInterval: nullString(mod.Refresh.Interval),
		IfModifiedSince: mod.Refresh.IfModifiedSince,
		License:         nullString(mod.License),
		UpdatedAt:       t,
		ModuleID:        mod.ID,
	}
	if errors.Is(err, sql.ErrNoRows) {
		id, err := uuid.NewV7()
		if err != nil {
			return gen.SignatureListSource{}, err
		}
		return cat.InsertSignatureListSource(ctx, gen.InsertSignatureListSourceParams{
			ID:              id,
			ModuleID:        mod.ID,
			Kind:            mod.Kind,
			Target:          mod.Target,
			Role:            mod.Role,
			SourceType:      mod.Source.Type,
			Url:             argUp.Url,
			Path:            argUp.Path,
			Format:          argUp.Format,
			CommentPrefix:   argUp.CommentPrefix,
			Separator:       argUp.Separator,
			RefreshInterval: argUp.RefreshInterval,
			IfModifiedSince: argUp.IfModifiedSince,
			License:         argUp.License,
			CreatedAt:       t,
			UpdatedAt:       t,
		})
	}
	return cat.UpdateSignatureListSource(ctx, argUp)
}

func (s *Service) applyValues(ctx context.Context, cat Catalog, src gen.SignatureListSource, mod moduleFile, body []byte, ja4Map map[string][2]string) error {
	sep := normalizeSeparator(mod.Source.Separator)
	if src.Separator.Valid {
		sep = normalizeSeparator(src.Separator.String)
	}
	comment := mod.Source.CommentPrefix
	if src.CommentPrefix.Valid {
		comment = src.CommentPrefix.String
	}
	kind := src.Target
	role := src.Role
	for _, value := range splitList(string(body), sep, comment, kind) {
		if err := s.applyListedValue(ctx, cat, src.ID, kind, role, value, ja4Map); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) applyListedValue(ctx context.Context, cat Catalog, sourceID uuid.UUID, kind, role, value string, ja4Map map[string][2]string) error {
	now := s.clock()
	existing, err := cat.GetSignatureByKindValue(ctx, gen.GetSignatureByKindValueParams{Kind: kind, Value: value})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var sigID uuid.UUID
	if errors.Is(err, sql.ErrNoRows) {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		ja4a, ja4b, ja4c := splitJA4IfKind(kind, value)
		app, lib := ja4Known(ja4Map, value)
		_, err = cat.InsertSignature(ctx, gen.InsertSignatureParams{
			ID:                  id,
			Kind:                kind,
			Value:               value,
			ClientValue:         sql.NullString{String: value, Valid: true},
			Verdict:             verdictGood,
			Mode:                modeNotDetect,
			Origin:              originImport,
			FirstSeenAt:         now,
			LastSeenAt:          now,
			SeenCount:           1,
			Ja4A:                nullString(ja4a),
			Ja4B:                nullString(ja4b),
			Ja4C:                nullString(ja4c),
			Ja4KnownApplication: nullString(app),
			Ja4KnownLibrary:     nullString(lib),
			CreatedAt:           now,
			UpdatedAt:           now,
		})
		if err != nil {
			return err
		}
		sigID = id
	} else {
		sigID = existing.ID
		if existing.DeletedAt.Valid {
			_, err := cat.RestoreSignature(ctx, gen.RestoreSignatureParams{
				LastSeenAt: now,
				UpdatedAt:  now,
				ID:         existing.ID,
			})
			if err != nil {
				return err
			}
		}
		// Live or restored: never flip labels (including origin=manual).
	}
	return cat.UpsertSignatureMembership(ctx, gen.UpsertSignatureMembershipParams{
		SignatureID: sigID,
		SourceID:    sourceID,
		Role:        role,
		CreatedAt:   now,
	})
}

func jailFilePath(root, declared string) (string, error) {
	declared = strings.TrimSpace(declared)
	if declared == "" {
		return "", ErrPathEscape
	}
	if filepath.IsAbs(declared) {
		return "", ErrPathEscape
	}
	cleaned := filepath.Clean(declared)
	sep := string(filepath.Separator)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+sep) {
		return "", ErrPathEscape
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", ErrPathEscape
	}
	candidate := filepath.Join(rootAbs, cleaned)
	info, err := os.Lstat(candidate)
	if err != nil {
		return "", ErrPathEscape
	}
	resolved := candidate
	if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeDir == 0 {
		eval, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			return "", ErrPathEscape
		}
		resolved = eval
	} else {
		if eval, err := filepath.EvalSymlinks(candidate); err == nil {
			resolved = eval
		}
	}
	for _, allow := range []string{allowModules, allowE2E} {
		base := filepath.Join(rootAbs, filepath.FromSlash(allow))
		baseResolved := base
		if eval, err := filepath.EvalSymlinks(base); err == nil {
			baseResolved = eval
		}
		rel, err := filepath.Rel(baseResolved, resolved)
		if err != nil {
			continue
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+sep) {
			continue
		}
		return resolved, nil
	}
	return "", ErrPathEscape
}

func sanitizeHTTPURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User = nil
	q := u.Query()
	q.Del("token")
	u.RawQuery = q.Encode()
	return u.String()
}

func normalizeSeparator(sep string) string {
	switch sep {
	case "", `\n`:
		return "\n"
	default:
		return sep
	}
}

func splitList(body, sep, comment, kind string) []string {
	if sep == "" {
		sep = "\n"
	}
	parts := strings.Split(body, sep)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		line := strings.TrimSpace(part)
		if line == "" {
			continue
		}
		if comment != "" && strings.HasPrefix(line, comment) {
			continue
		}
		if kind == "ip" && strings.Contains(line, "/") {
			continue
		}
		if kind == "ja4" && strings.Contains(line, ",") {
			line = strings.TrimSpace(strings.Split(line, ",")[0])
		}
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}

func loadJA4Mapping(root string) map[string][2]string {
	path := filepath.Join(root, "signatures", "fixtures", "ja4plus-mapping.csv")
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	out := map[string][2]string{}
	first := true
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || len(rec) == 0 {
			continue
		}
		if first {
			first = false
			key := strings.ToLower(strings.TrimSpace(rec[0]))
			if key == "ja4" || key == "fingerprint" {
				continue
			}
		}
		ja4 := strings.TrimSpace(rec[0])
		if ja4 == "" {
			continue
		}
		app, lib := "", ""
		if len(rec) > 1 {
			app = strings.TrimSpace(rec[1])
		}
		if len(rec) > 2 {
			lib = strings.TrimSpace(rec[2])
		}
		out[ja4] = [2]string{app, lib}
	}
	return out
}

func ja4Known(m map[string][2]string, value string) (app, lib string) {
	if m == nil {
		return "", ""
	}
	pair, ok := m[value]
	if !ok {
		return "", ""
	}
	return pair[0], pair[1]
}

func moduleFromSource(row gen.SignatureListSource) moduleFile {
	mod := moduleFile{
		ID:     row.ModuleID,
		Kind:   row.Kind,
		Target: row.Target,
		Role:   row.Role,
	}
	mod.Source.Type = row.SourceType
	if row.Path.Valid {
		mod.Source.Path = row.Path.String
	}
	if row.Format.Valid {
		mod.Source.Format = row.Format.String
	}
	if row.CommentPrefix.Valid {
		mod.Source.CommentPrefix = row.CommentPrefix.String
	}
	if row.Separator.Valid {
		mod.Source.Separator = row.Separator.String
	}
	return mod
}
