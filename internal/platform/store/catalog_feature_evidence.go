package store

import "time"

// CuratedCatalogFeature describes one current non-spoiler observation.
type CuratedCatalogFeature struct {
	Key             string    `json:"key"`
	Name            string    `json:"name"`
	Confidence      float64   `json:"confidence"`
	ObservedAt      time.Time `json:"observedAt"`
	PublicReference string    `json:"publicReference,omitempty"`
}
