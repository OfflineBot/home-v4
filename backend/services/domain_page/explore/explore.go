// Package explore answers the one question a visitor without an account can
// ask: what on this server is open to everyone?
package explore

import (
	"home-v4/backend/services/domain_page/appversion"
	"home-v4/backend/services/domain_page/releases"
)

type Listing struct {
	Files []releases.File     `json:"files"`
	App   *appversion.Release `json:"app"`
}

func Load() (*Listing, error) {
	files, err := releases.List()
	if err != nil {
		return nil, err
	}

	release, err := appversion.Latest()
	if err != nil {
		return nil, err
	}

	return &Listing{Files: files, App: release}, nil
}
