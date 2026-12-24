package links

import "testing"

func TestValidate(t *testing.T) {
	cases := []struct {
		link Link
		ok   bool
	}{
		{Link{Name: "Forgejo", URL: "https://git.example.org"}, true},
		{Link{Name: " OpenCloud ", URL: " http://cloud.local:9200/ ", Color: "teal"}, true},
		{Link{Name: "", URL: "https://x.org"}, false},
		{Link{Name: "Bad", URL: "javascript:alert(1)"}, false},
		{Link{Name: "Bad", URL: "https://"}, false},
		{Link{Name: "Bad", URL: "ftp://x.org"}, false},
		{Link{Name: "Bad", URL: "https://x.org", Color: "neon"}, false},
	}

	for _, c := range cases {
		link := c.link
		err := Validate(&link)
		if (err == nil) != c.ok {
			t.Errorf("Validate(%+v) = %v, want ok=%v", c.link, err, c.ok)
		}
		if err == nil && (link.Name != "Forgejo" && link.Name != "OpenCloud") {
			t.Errorf("name not trimmed: %q", link.Name)
		}
		if err == nil && link.Color == "" {
			t.Error("colour not defaulted")
		}
	}
}
