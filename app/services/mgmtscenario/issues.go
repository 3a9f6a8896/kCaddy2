package mgmtscenario

import (
	"strings"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

func toMgmtIssues(items []caddyconfig.Issue) []api.MgmtIssue {
	if items == nil {
		return []api.MgmtIssue{}
	}
	out := make([]api.MgmtIssue, 0, len(items))
	for _, iss := range items {
		out = append(out, toMgmtIssue(iss))
	}
	return out
}

func toMgmtIssue(iss caddyconfig.Issue) api.MgmtIssue {
	sev := api.MgmtIssueSeverity(iss.Severity)
	if sev == "" {
		sev = api.MgmtIssueSeverityError
	}
	out := api.MgmtIssue{
		Code:     iss.Code,
		Message:  iss.Message,
		Severity: sev,
	}
	if iss.Path != "" {
		p := iss.Path
		out.Path = &p
	}
	if iss.Line != 0 {
		line := int32(iss.Line)
		out.Line = &line
	}
	if iss.Column != 0 {
		col := int32(iss.Column)
		out.Column = &col
	}
	return out
}

func filterSectionIssues(items []caddyconfig.Issue, section api.MgmtComponentSection) []caddyconfig.Issue {
	prefixes := sectionPathPrefixes(section)
	out := make([]caddyconfig.Issue, 0, len(items))
	for _, iss := range items {
		if issueBelongs(iss.Path, prefixes) {
			out = append(out, iss)
		}
	}
	return out
}

func sectionPathPrefixes(section api.MgmtComponentSection) []string {
	switch section {
	case api.GlobalSettings:
		return []string{"paths", "coraza", "fingerprints", "honeypot", "force_rebuild"}
	case api.MainSite:
		return []string{"Caddyfile"}
	case api.ResponseHeaders:
		return []string{"helpers.headers"}
	case api.Filters:
		return []string{"helpers.filters"}
	case api.Matchers:
		return []string{"helpers.matchers"}
	case api.ReverseProxy:
		return []string{"helpers.reverse_proxy"}
	case api.Site:
		return []string{"sites"}
	default:
		return nil
	}
}

func issueBelongs(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if path == p || strings.HasPrefix(path, p+".") || strings.HasPrefix(path, p+"[") {
			return true
		}
	}
	return false
}

func overlayIssue(path, code, message string) caddyconfig.Issue {
	return caddyconfig.Issue{
		Path:     path,
		Code:     code,
		Message:  message,
		Severity: caddyconfig.SeverityError,
	}
}
