package sources

import (
	"testing"

	"golang.org/x/text/encoding/charmap"
)

// Feeds with a byte order mark or a Turkish charset could not be read at all.
func TestBughuntR10DFeedCharset(t *testing.T) {
	const feed = `<rss><channel><item><title>Satış Danışmanı</title></item></channel></rss>`
	old, err := charmap.ISO8859_9.NewEncoder().String(feed)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"bom":        "\ufeff<?xml version=\"1.0\" encoding=\"utf-8\"?>" + feed,
		"iso-8859-9": `<?xml version="1.0" encoding="ISO-8859-9"?>` + old,
	} {
		items, err := rssItems([]byte(body))
		if err != nil || len(items) != 1 || items[0].text(Paths{"title"}) != "Satış Danışmanı" {
			t.Errorf("%s: %d items, err %v", name, len(items), err)
		}
	}
}
