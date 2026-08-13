// Package list renders the dcontext environment list view (D-07/D-09).
//
// The package is a pure library: it has no dependency on the plugin SDK or on
// the registry, and it only writes to writers passed by the caller, so output
// routing (stdout purity) is decided at the command layer.
package list

// Row is the stable list row shape locked by decision D-09:
// name/status/active/version/image/size/created.
type Row struct {
	Name    string
	Status  string
	Active  bool
	Version string
	Image   string
	Size    string
	Created string
}
