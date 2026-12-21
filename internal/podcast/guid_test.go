package podcast

import (
	"strings"
	"testing"

	"github.com/mmcdole/gofeed"
)

func TestGUID(t *testing.T) {
	// Published example for podnews.net/rss
	const podnews = "9b024349-ccf0-5f69-a609-6b82873eab3c"
	const other = "917393e3-1b1e-5cef-ace4-edaa54e1f810"
	tests := []struct {
		name, tag, url, want string
	}{
		{"from the feed", "<podcast:guid>" + other + "</podcast:guid>", "https://podnews.net/rss", other},
		{"upper case and spaces", "<podcast:guid> " + strings.ToUpper(other) + " </podcast:guid>", "https://podnews.net/rss", other},
		{"computed", "", "https://podnews.net/rss", podnews},
		{"scheme and trailing slash don't matter", "", "http://podnews.net/rss/", podnews},
		{"invalid tag is ignored", "<podcast:guid>episode-1</podcast:guid>", "https://podnews.net/rss", podnews},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			feed, err := gofeed.NewParser().ParseString(`<rss version="2.0" xmlns:podcast="https://podcastindex.org/namespace/1.0"><channel><title>T</title>` + tt.tag + `</channel></rss>`)
			if err != nil {
				t.Fatal(err)
			}
			if got := GUID(feed, tt.url); got != tt.want {
				t.Errorf("GUID() = %s, want %s", got, tt.want)
			}
		})
	}
}
