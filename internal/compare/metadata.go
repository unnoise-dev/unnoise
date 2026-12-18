package compare

import (
	"slices"

	"unnoise.dev/schema"
)

// Metadata preserves mixed-run provenance rather than choosing one record.
type Metadata struct {
	Models       []string `json:"models"`
	Commits      []string `json:"commits"`
	ConfigHashes []string `json:"config_hashes"`
}

func metadata(records []schema.Record) Metadata {
	m := Metadata{Models: []string{}, Commits: []string{}, ConfigHashes: []string{}}
	for _, r := range records {
		if r.Model != "" {
			m.Models = append(m.Models, r.Model)
		}
		if r.Commit != "" {
			m.Commits = append(m.Commits, r.Commit)
		}
		if r.ConfigHash != "" {
			m.ConfigHashes = append(m.ConfigHashes, r.ConfigHash)
		}
	}
	for _, values := range []*[]string{&m.Models, &m.Commits, &m.ConfigHashes} {
		slices.Sort(*values)
		*values = slices.Compact(*values)
	}
	return m
}
