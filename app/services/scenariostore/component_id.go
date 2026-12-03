package scenariostore

import "github.com/google/uuid"

// liveScenarioURI is the namespace prefix of every component id. It is the same
// derivation the legacy mgmtscenario API uses, so a component keeps one stable
// id across both APIs.
const liveScenarioURI = "kcaddy://mgmt/scenarios/live"

// ComponentID is the UUID v5 (URL namespace) of
// kcaddy://mgmt/scenarios/live/{section}/{name}. section is the catalogue
// section id (document, paths, coraza, fingerprints, honeypot, caddyfile,
// headers, filters, matchers, reverse_proxy, sites) and name is the map key,
// the sitename, or "default" for a singleton. A component is never addressed by
// raw name in a URL; handlers resolve an id by listing the section and matching.
func ComponentID(section, name string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(liveScenarioURI+"/"+section+"/"+name))
}
