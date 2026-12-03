package mgmtscenario

import "github.com/google/uuid"

const liveScenarioURI = "kcaddy://mgmt/scenarios/live"

// LiveScenarioID is UUID v5 (URL namespace) of kcaddy://mgmt/scenarios/live.
func LiveScenarioID() uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(liveScenarioURI))
}

// ComponentID is UUID v5 (URL namespace) of kcaddy://mgmt/scenarios/live/{section}/{identity}.
func ComponentID(section, identity string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(liveScenarioURI+"/"+section+"/"+identity))
}
