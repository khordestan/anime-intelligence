package curation

import "github.com/khordestan/anime-intelligence/internal/publicref"

// IsPublicReference checks whether an explicitly publishable citation has a
// public URL shape. It does not retrieve the URL.
func IsPublicReference(raw string) bool { return publicref.Valid(raw) }
