package service

import "testing"

// BuildSubURIBase is the single source of truth for the scheme://host[:port]
// prefix shown both on the panel's Client Information page and on the
// subscription page. The cases pin scheme selection (panel TLS cert/key),
// Sub Domain preference, standard-port omission, and IPv6 bracketing.
func TestBuildSubURIBase(t *testing.T) {
	setupConflictDB(t)
	s := &SettingService{}
	certPath, keyPath := writeTestCertificate(t)

	set := func(subDomain, port string, tls bool) {
		if err := s.saveSetting("subDomain", subDomain); err != nil {
			t.Fatalf("set subDomain: %v", err)
		}
		if err := s.saveSetting("webPort", port); err != nil {
			t.Fatalf("set webPort: %v", err)
		}
		cert, key := "", ""
		if tls {
			cert, key = certPath, keyPath
		}
		if err := s.saveSetting("webCertFile", cert); err != nil {
			t.Fatalf("set webCertFile: %v", err)
		}
		if err := s.saveSetting("webKeyFile", key); err != nil {
			t.Fatalf("set webKeyFile: %v", err)
		}
	}

	cases := []struct {
		name            string
		subDomain, port string
		tls             bool
		host            string
		want            string
	}{
		{"no domain, plain, non-standard port", "", "2096", false, "panel.example.com", "http://panel.example.com:2096"},
		{"host carries a port — stripped, panel port applied", "", "2096", false, "panel.example.com:9999", "http://panel.example.com:2096"},
		{"sub domain preferred over host", "sub.cdn.com", "2096", false, "panel.example.com", "http://sub.cdn.com:2096"},
		{"tls + 443 omits the port", "sub.cdn.com", "443", true, "panel.example.com", "https://sub.cdn.com"},
		{"plain + 80 omits the port", "", "80", false, "x.com", "http://x.com"},
		{"tls on a non-standard port keeps it", "", "2096", true, "x.com", "https://x.com:2096"},
		{"ipv6 host is bracketed", "", "2096", false, "::1", "http://[::1]:2096"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			set(c.subDomain, c.port, c.tls)
			if got := s.BuildSubURIBase(c.host); got != c.want {
				t.Fatalf("BuildSubURIBase(%q) = %q, want %q", c.host, got, c.want)
			}
		})
	}
}
