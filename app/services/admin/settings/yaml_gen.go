package settings

import (
	"context"
	"fmt"
	"os"

	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"gopkg.in/yaml.v3"
)

// writeDiskFromContent writes raw YAML content to the configured path.
// Called after Monaco edit saves to DB.
func (s *Service) writeDiskFromContent(content string) error {
	if s.configPath == "" {
		return nil
	}
	return os.WriteFile(s.configPath, []byte(content), 0o644)
}

// generateAndPersist rebuilds kcaddy.yaml by replacing server+security nodes
// in the on-disk file (preserving database/log/observability), writes to disk,
// and updates settings_config content + pending_reload in one call.
func (s *Service) generateAndPersist(ctx context.Context) error {
	if s.configPath == "" {
		return nil
	}

	diskData, err := os.ReadFile(s.configPath)
	if err != nil {
		return fmt.Errorf("read config file: %w", err)
	}

	updated, err := mergeServerSecurityNodes(diskData, s.db.Q())
	if err != nil {
		return fmt.Errorf("generate yaml: %w", err)
	}

	if err := os.WriteFile(s.configPath, updated, 0o644); err != nil {
		return fmt.Errorf("write config file: %w", err)
	}

	version := randomID("cfg")
	_, err = s.db.Q().UpdateSettingsConfig(ctx, gen.UpdateSettingsConfigParams{
		Content: string(updated),
		Version: version,
		Path:    s.configPath,
	})
	return err
}

// mergeServerSecurityNodes rebuilds YAML bytes by overwriting the server and
// security mapping nodes from the DB, leaving all other top-level nodes intact.
func mergeServerSecurityNodes(diskData []byte, q interface {
	GetServerSettings(ctx context.Context) (gen.SettingsServer, error)
	GetSecurityPolicy(ctx context.Context) (gen.SettingsSecurity, error)
}) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(diskData, &root); err != nil {
		return nil, err
	}
	if root.Kind == 0 {
		root.Kind = yaml.DocumentNode
		root.Content = []*yaml.Node{{Kind: yaml.MappingNode}}
	}

	doc := &root
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		doc = doc.Content[0]
	}

	ctx := context.Background()
	srvRow, err := q.GetServerSettings(ctx)
	if err != nil {
		return nil, err
	}
	secRow, err := q.GetSecurityPolicy(ctx)
	if err != nil {
		return nil, err
	}

	srvNode, err := buildServerNode(srvRow)
	if err != nil {
		return nil, err
	}
	secNode, err := buildSecurityNode(secRow)
	if err != nil {
		return nil, err
	}

	replaceOrAddNode(doc, "server", srvNode)
	replaceOrAddNode(doc, "security", secNode)

	return yaml.Marshal(&root)
}

func replaceOrAddNode(mapping *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1] = value
			return
		}
	}
	keyNode := &yaml.Node{Kind: yaml.ScalarNode, Value: key}
	mapping.Content = append(mapping.Content, keyNode, value)
}

func buildServerNode(row gen.SettingsServer) (*yaml.Node, error) {
	type serverYAML struct {
		Host      string `yaml:"host"`
		Port      int32  `yaml:"port"`
		Transport string `yaml:"transport"`
		SSLMode   string `yaml:"ssl_mode"`
		GlobalRPS int32  `yaml:"global_rps"`
	}
	sslMode := "none"
	if row.SslMode.Valid {
		sslMode = row.SslMode.String
	}
	v := serverYAML{
		Port:      row.HttpPort,
		Transport: row.Transport,
		SSLMode:   sslMode,
	}
	return marshalToMappingNode(v)
}

func buildSecurityNode(row gen.SettingsSecurity) (*yaml.Node, error) {
	type ppYAML struct {
		MinLength           int32 `yaml:"min_length"`
		MinCharacterClasses int32 `yaml:"min_character_classes"`
		MinStrengthScore    int32 `yaml:"min_strength_score"`
	}
	type secYAML struct {
		LockoutThreshold int32  `yaml:"lockout_threshold"`
		RateLimitRPS     int32  `yaml:"rate_limit_rps"`
		PasswordPolicy   ppYAML `yaml:"password_policy"`
	}

	var pp ppYAML
	if err := yaml.Unmarshal(row.PasswordPolicy, &pp); err != nil {
		pp = ppYAML{MinLength: 12, MinCharacterClasses: 3, MinStrengthScore: 3}
	}

	v := secYAML{
		LockoutThreshold: row.LockoutThreshold,
		RateLimitRPS:     row.RateLimitRps,
		PasswordPolicy:   pp,
	}
	return marshalToMappingNode(v)
}

// marshalToMappingNode serialises v through yaml.Marshal then parses back to a
// yaml.Node, returning the inner MappingNode (stripping the DocumentNode wrapper).
// Using n.Encode() directly returns a MappingNode with n.Content[0] being the
// first key — not the mapping itself — so we use the roundtrip instead.
func marshalToMappingNode(v any) (*yaml.Node, error) {
	data, err := yaml.Marshal(v)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		return doc.Content[0], nil
	}
	return &doc, nil
}
