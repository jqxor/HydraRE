package platform

import "testing"

func TestCapturePassthroughMatchesExactAndWildcardHosts(t *testing.T) {
	clean, err := normalizeCapturePassthrough([]string{"EAPI.MSXF.COM", "*.msxf.test", "eapi.msxf.com"})
	if err != nil {
		t.Fatal(err)
	}
	if len(clean) != 2 || clean[0] != "eapi.msxf.com" || clean[1] != "*.msxf.test" {
		t.Fatalf("normalized hosts mismatch: %v", clean)
	}
	for _, host := range []string{"eapi.msxf.com", "EAPI.msxf.com.", "api.msxf.test", "deep.vayh.msxf.test"} {
		if !capturePassthroughMatches(host, clean) {
			t.Fatalf("expected passthrough for %s", host)
		}
	}
	for _, host := range []string{"msxf.com", "vayh.msxf.com", "msxf.test", "evileapi.msxf.com"} {
		if capturePassthroughMatches(host, clean) {
			t.Fatalf("unexpected passthrough for %s", host)
		}
	}
	for _, invalid := range [][]string{{"https://eapi.msxf.com"}, {"eapi.msxf.com/api"}, {"*.*.msxf.com"}, {"-bad.msxf.com"}} {
		if _, err := normalizeCapturePassthrough(invalid); err == nil {
			t.Fatalf("invalid host accepted: %v", invalid)
		}
	}
}
