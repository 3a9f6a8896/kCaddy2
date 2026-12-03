package webui

import "embed"

// Dist holds the Vite production build copied from sandbox/web/dist by
// `task build:webui-embed`. A stub index.html is committed so `go test` and
// plain `go build` succeed without a prior web build.
//
//go:embed all:dist
var Dist embed.FS

// DistNext holds the DEV console build, served only on the opt-in
// dev_console.bind listener. A stub index.html is committed for the same
// reason as Dist: plain `go build` and `go test` need no web build.
//
//go:embed all:distnext
var DistNext embed.FS
