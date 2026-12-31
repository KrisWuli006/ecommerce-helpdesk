// Package product contains the shared visual identity for the two web clients.
// The operator client imports the same JSON and SVG through Vite.
package product

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed identity.json
var profile []byte

//go:embed mark.svg
var Mark string

//go:embed coast.svg
var Coast string

//go:embed OPEN-SOURCE-NOTICES.txt
var Notices string

type Identity struct {
	Name    string `json:"name"`
	Latin   string `json:"latin"`
	Edition string `json:"edition"`
}

func Brand() Identity {
	var i Identity
	if err := json.Unmarshal(profile, &i); err != nil || strings.TrimSpace(i.Name) == "" || strings.TrimSpace(i.Latin) == "" {
		panic("invalid embedded product identity")
	}
	return i
}
