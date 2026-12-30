package renderer

import "testing"

func TestResetLinksShouldClearTheInternTable(t *testing.T) {
	id := internLink("https://example.com")
	if id == 0 || linkText(id) != "https://example.com" {
		t.Fatalf("internLink() = %d, text = %q, want a non-zero id and the link", id, linkText(id))
	}

	ResetLinks()

	if got := linkText(id); got != "" {
		t.Fatalf("linkText(%d) after ResetLinks = %q, want empty", id, got)
	}
	if got := internLink("https://example.com"); got != 1 || linkText(got) != "https://example.com" {
		t.Fatalf("internLink() after ResetLinks = %d, text %q, want id 1 and the link back", got, linkText(got))
	}
}
