package jsroutes

import (
	_ "embed"
	"encoding/json"
	"sync"
)

// UpstreamPackage is the upstream PHP package ported by this module.
const UpstreamPackage = "tightenco/ziggy"

// UpstreamJSVersion is the pinned version of the bundled ziggy-js runtime.
const UpstreamJSVersion = "2.7.0"

// UpstreamCommit is the pinned Git commit SHA of tightenco/ziggy v2.7.0.
const UpstreamCommit = "332b33cdffae2a110312a19932f7344374653855"

//go:embed assets/route.umd.js
var embeddedRouteUMD string

//go:embed assets/ziggy-js.json
var embeddedZiggyJSMeta []byte

// JSMetadata describes the provenance of the bundled ziggy-js helper synced by
// scripts/sync-ziggy-js.py.
type JSMetadata struct {
	JSPackage       string `json:"js_package"`
	UpstreamPackage string `json:"upstream_package"`
	UpstreamURL     string `json:"upstream_url"`
	Version         string `json:"version"`
	Tag             string `json:"tag"`
	Commit          string `json:"commit"`
	License         string `json:"license"`
	File            string `json:"file"`
	Bytes           int    `json:"bytes"`
	SHA256          string `json:"sha256"`
}

var (
	metaOnce sync.Once
	metaVal  JSMetadata
)

// RouteFunction returns the unmodified ziggy-js UMD bundle (dist/route.umd.js
// from tightenco/ziggy v2.7.0, MIT) that defines the global route() helper.
func RouteFunction() string {
	return embeddedRouteUMD
}

// UpstreamJSMetadata returns the recorded provenance metadata for the bundled
// ziggy-js runtime.
func UpstreamJSMetadata() JSMetadata {
	metaOnce.Do(func() {
		_ = json.Unmarshal(embeddedZiggyJSMeta, &metaVal)
	})
	return metaVal
}
