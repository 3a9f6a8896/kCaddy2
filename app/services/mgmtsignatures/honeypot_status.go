package mgmtsignatures

import (
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
)

// HoneypotStatus projects redirector honeypot: plus tailer:null until S5.
func (s *Service) HoneypotStatus() (api.MgmtSignatureHoneypotStatus, error) {
	doc, err := globallogger.LoadRedirectorDocument("")
	if err != nil {
		st := unconfiguredHoneypot()
		st.Tailer = s.tailerPayload()
		return st, nil
	}
	if doc == nil {
		st := unconfiguredHoneypot()
		st.Tailer = s.tailerPayload()
		return st, nil
	}
	hp := doc.Honeypot
	if hp == nil {
		d := caddyconfig.DefaultHoneypotConfig()
		hp = &d
	}
	sites := make([]api.MgmtSignatureHoneypotSite, 0)
	if hp.SitesAll {
		for i := range doc.Sites {
			site := doc.Sites[i]
			sites = append(sites, api.MgmtSignatureHoneypotSite{
				Sitename: site.Sitename,
				UaHeader: hp.UAHeaderFor(&site),
			})
		}
	} else {
		byName := map[string]*caddyconfig.SiteConfig{}
		for i := range doc.Sites {
			byName[doc.Sites[i].Sitename] = &doc.Sites[i]
		}
		for _, name := range hp.Sites {
			ua := hp.UAHeader
			if site, ok := byName[name]; ok {
				ua = hp.UAHeaderFor(site)
			}
			sites = append(sites, api.MgmtSignatureHoneypotSite{Sitename: name, UaHeader: ua})
		}
	}
	trusted := doc.Caddyfile != nil && doc.Caddyfile.TrustedProxies != nil
	ip := api.MgmtSignatureHoneypotStatusIpSource(hp.IPSource)
	if !ip.Valid() {
		ip = api.MgmtSignatureHoneypotStatusIpSourceRemoteIp
	}
	mode := api.MgmtSignatureHoneypotStatusMode(hp.Mode)
	if !mode.Valid() {
		mode = api.MgmtSignatureHoneypotStatusModeObserve
	}
	return api.MgmtSignatureHoneypotStatus{
		Configured:               true,
		IpSource:                 ip,
		Mode:                     mode,
		RetainDays:               int32(hp.RetainDays),
		Sites:                    sites,
		SitesAll:                 hp.SitesAll,
		Tailer:                   s.tailerPayload(),
		TriggerPath:              hp.TriggerPath,
		TrustedProxiesConfigured: trusted,
		UaHeader:                 hp.UAHeader,
	}, nil
}

func unconfiguredHoneypot() api.MgmtSignatureHoneypotStatus {
	d := caddyconfig.DefaultHoneypotConfig()
	return api.MgmtSignatureHoneypotStatus{
		Configured:               false,
		IpSource:                 api.MgmtSignatureHoneypotStatusIpSourceRemoteIp,
		Mode:                     api.MgmtSignatureHoneypotStatusModeObserve,
		RetainDays:               int32(d.RetainDays),
		Sites:                    []api.MgmtSignatureHoneypotSite{},
		SitesAll:                 false,
		Tailer:                   nil,
		TriggerPath:              d.TriggerPath,
		TrustedProxiesConfigured: false,
		UaHeader:                 d.UAHeader,
	}
}

func (s *Service) tailerPayload() *struct {
	Cursors   []api.MgmtSignatureHoneypotTailerCursor `json:"cursors"`
	LastError *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"last_error"`
	LastRunAt *time.Time `json:"last_run_at"`
} {
	if s == nil || s.tailer == nil {
		return nil
	}
	return s.tailer.statusPayload()
}
