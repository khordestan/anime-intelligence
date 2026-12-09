package curation

import "testing"

func TestPublishReferenceRequiresExplicitPositivePublicCitation(t *testing.T) {
	s := fixture()
	record := &s.Records[0]
	record.Reference = "https://publisher.example.com/season/episode/"
	if !IsPublicReference(record.Reference) {
		t.Fatal("valid citation did not pass validation")
	}
	record.PublishReference = true
	if err := s.Validate(s.ObservedAt); err != nil {
		t.Fatalf("valid published reference: %v", err)
	}
	zero := 0.0
	positive := record.Value
	record.Value = &zero
	if err := s.Validate(s.ObservedAt); err == nil {
		t.Fatal("withdrawal could mark a link as published")
	}
	record.Value = positive
	for _, ref := range []string{
		"https://publisher.example.com:443/episode", "https://publisher.example.com/path?",
		"https://publisher.example.com/path#section", "https://publisher.example.com/?draft=1",
		"https://name@publisher.example.com/episode", "https://localhost/watch", "https://docs.local/source",
		"https://site.internal/source", "https://127.0.0.1/source", "https://127.1/source",
		"https://[::1]/source", "https://draft.home.arpa/source", "https://publisher.example.com/path\\note",
		" http://publisher.example.com/source", "https://publisher.example.com/source ",
	} {
		record.Reference = ref
		if IsPublicReference(ref) || s.Validate(s.ObservedAt) == nil {
			t.Errorf("accepted a nonpublic citation: %q", ref)
		}
	}
	record.PublishReference = false
	record.Reference = "https://docs.local/source"
	if err := s.Validate(s.ObservedAt); err != nil {
		t.Fatalf("unpublished legacy reference was not preserved: %v", err)
	}
}
