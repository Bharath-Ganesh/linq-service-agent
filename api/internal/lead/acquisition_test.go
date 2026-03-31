package lead

import "testing"

func TestExtractAcquisitionSource(t *testing.T) {
	if g := ExtractAcquisitionSource("[NFC-Chicago] Hi"); g != "NFC-Chicago" {
		t.Fatalf("got %q", g)
	}
	if g := ExtractAcquisitionSource("  [QR-Event] "); g != "QR-Event" {
		t.Fatalf("got %q", g)
	}
	if g := ExtractAcquisitionSource("no tag"); g != "" {
		t.Fatalf("got %q", g)
	}
}
