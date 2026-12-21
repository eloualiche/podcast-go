package podcast

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"github.com/mmcdole/gofeed"
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// guidNamespace is the UUID namespace that the podcast:guid standard uses
const guidNamespace = "ead4c236bf5858c6a2c6a6b28d128cb6"

// GUID returns the podcast's UUID: the feed's podcast:guid or, without one,
// the UUIDv5 of its URL as that standard defines it. Unlike directory IDs, it
// is the same whether a podcast was found through Apple or Podcast Index.
// See https://podcasting2.org/docs/podcast-namespace/tags/guid
func GUID(feed *gofeed.Feed, feedURL string) string {
	for _, ext := range feed.Extensions["podcast"]["guid"] {
		if guid := strings.ToLower(strings.TrimSpace(ext.Value)); uuidRe.MatchString(guid) {
			return guid
		}
	}

	if _, rest, ok := strings.Cut(feedURL, "://"); ok {
		feedURL = rest
	}
	namespace, _ := hex.DecodeString(guidNamespace)
	hash := sha1.Sum(append(namespace, strings.TrimRight(feedURL, "/")...))
	u := hash[:16]
	u[6] = u[6]&0x0f | 0x50 // version 5
	u[8] = u[8]&0x3f | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[:4], u[4:6], u[6:8], u[8:10], u[10:])
}
