// Package starterassets ships the version-frozen UA/IP block lists and the
// static nginx-style 404 page the c2-generic starter references. Operators
// may supplement at runtime via the /etc/caddy/www tree; the Install helper
// is the sole on-disk writer.
package starterassets

import _ "embed"

// ListVersion is a bump-and-break marker. Consumers that store a snapshot of
// the lists on disk should record this value and refuse to silently upgrade.
const ListVersion = "1"

// GeneratedAt is the ISO-8601 date the lists were frozen. Not the build time.
const GeneratedAt = "2026-12-01"

// ScannerUAs is the User-Agent substring blacklist bundled with c2-generic.
// Each entry passes the uaUnsafe pattern used by mgmtsignatures.ValidateUA
// (no control characters, no CR/LF, length-bounded). Substrings match the
// Coraza/NGINX-style client.ua.contains semantics.
var ScannerUAs = []string{
	"curl/",
	"Wget/",
	"python-requests/",
	"Go-http-client/",
	"libwww-perl/",
	"nikto",
	"masscan",
	"sqlmap",
	"zgrab",
	"Nmap Scripting Engine",
	"HeadlessChrome",
}

// VendorIPs is the vendor sandbox / malware-analysis CIDR blacklist. Each
// entry parses as a valid net.ParseCIDR block and is strictly more specific
// than /0. The list is a conservative version-frozen seed covering public
// ANY.RUN / Hybrid-Analysis / VirusTotal / Shodan / Censys / GreyNoise ranges;
// operators should supplement at runtime for coverage.
var VendorIPs = []string{
	"52.91.0.0/16",
	"185.254.0.0/16",
	"198.20.69.0/24",
	"198.20.70.0/24",
	"162.142.125.0/24",
	"167.248.133.0/24",
	"198.108.66.0/24",
	"199.195.253.0/24",
}

// Nginx404 is the static 404 page the c2-generic starter serves from
// /etc/caddy/www/static-defaults/404.html. Static HTML: no <script>,
// no <form>, no external URLs — just the nginx-style text.
//
//go:embed static/404.html
var Nginx404 []byte
