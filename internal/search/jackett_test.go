package search

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestNormalizeJackettURL(t *testing.T) {
	cases := []struct {
		name         string
		rawURL       string
		apiKey       string
		wantContains []string
		wantName     string
		wantErr      bool
	}{
		{
			name:         "full torznab url with apikey",
			rawURL:       "http://127.0.0.1:9117/api/v2.0/indexers/rutracker/results/torznab/api?apikey=abc12345&t=caps&q=old",
			wantContains: []string{"/api/v2.0/indexers/rutracker/results/torznab/api", "apikey=abc12345"},
			wantName:     "Jackett · rutracker",
		},
		{
			name:         "base host without scheme plus separate apikey",
			rawURL:       "192.168.1.50:9117",
			apiKey:       "secret99",
			wantContains: []string{"http://192.168.1.50:9117/api/v2.0/indexers/all/results/torznab/api", "apikey=secret99"},
			wantName:     "Jackett",
		},
		{
			name:         "torznab path without /api suffix",
			rawURL:       "https://jackett.example.com/api/v2.0/indexers/all/results/torznab",
			apiKey:       "xyz",
			wantContains: []string{"https://jackett.example.com/api/v2.0/indexers/all/results/torznab/api", "apikey=xyz"},
			wantName:     "Jackett",
		},
		{
			name:    "empty url",
			rawURL:  "   ",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ep, name, err := NormalizeJackettURL(tc.rawURL, tc.apiKey)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (ep=%q)", ep)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			for _, sub := range tc.wantContains {
				if !strings.Contains(ep, sub) {
					t.Errorf("endpoint %q missing %q", ep, sub)
				}
			}
			if strings.Contains(ep, "t=caps") || strings.Contains(ep, "q=old") {
				t.Errorf("ephemeral params were not stripped: %q", ep)
			}
			if name != tc.wantName {
				t.Errorf("inferredName = %q, want %q", name, tc.wantName)
			}
		})
	}
}

func TestMaskJackettURL(t *testing.T) {
	masked := MaskJackettURL("http://127.0.0.1:9117/api/v2.0/indexers/all/results/torznab/api?apikey=supersecret1234")
	if strings.Contains(masked, "supersecret") {
		t.Fatalf("API key leaked in masked URL: %q", masked)
	}
	if !strings.Contains(masked, "••••1234") {
		t.Fatalf("expected masked suffix in %q", masked)
	}
}

func TestParseTorznabRSS(t *testing.T) {
	xmlData := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/nzb">
  <channel>
    <title>Jackett</title>
    <item>
      <title>Pink Floyd - Animals (1977) [FLAC]</title>
      <guid>http://127.0.0.1:9117/dl/rutracker/1</guid>
      <link>http://127.0.0.1:9117/dl/rutracker/1</link>
      <size>524288000</size>
      <category>3000</category>
      <category>3040</category>
      <jackettindexer id="rutracker">RuTracker</jackettindexer>
      <enclosure url="http://127.0.0.1:9117/dl/rutracker/1" length="524288000" type="application/x-bittorrent" />
      <torznab:attr name="seeders" value="42" />
      <torznab:attr name="peers" value="47" />
      <torznab:attr name="infohash" value="ABCDEF0123456789ABCDEF0123456789ABCDEF01" />
    </item>
    <item>
      <title>Daft Punk - Discovery [MP3 320]</title>
      <link>magnet:?xt=urn:btih:1111222233334444555566667777888899990000&amp;dn=Daft+Punk</link>
      <size></size>
      <enclosure url="magnet:?xt=urn:btih:1111222233334444555566667777888899990000" length="" type="application/x-bittorrent" />
      <jackettindexer id="1337x">1337x</jackettindexer>
      <torznab:attr name="magneturl" value="magnet:?xt=urn:btih:1111222233334444555566667777888899990000&amp;dn=Daft+Punk" />
      <torznab:attr name="seeders" value="15" />
      <torznab:attr name="leechers" value="3" />
      <torznab:attr name="size" value="104857600" />
    </item>
  </channel>
</rss>`)

	results, err := parseTorznabRSS(xmlData, "Jackett")
	if err != nil {
		t.Fatalf("parseTorznabRSS error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}

	r0 := results[0]
	if r0.Source != "Jackett · RuTracker" {
		t.Errorf("r0.Source = %q, want %q", r0.Source, "Jackett · RuTracker")
	}
	if r0.TorrentURL != "http://127.0.0.1:9117/dl/rutracker/1" {
		t.Errorf("r0.TorrentURL = %q", r0.TorrentURL)
	}
	if r0.Seeders != 42 || r0.Leechers != 5 {
		t.Errorf("r0 seeds/leech = %d/%d, want 42/5", r0.Seeders, r0.Leechers)
	}
	if r0.Category != "Lossless" {
		t.Errorf("r0.Category = %q, want Lossless", r0.Category)
	}

	r1 := results[1]
	if !strings.HasPrefix(r1.MagnetURI, "magnet:?xt=urn:btih:") {
		t.Errorf("r1.MagnetURI = %q", r1.MagnetURI)
	}
	if r1.Leechers != 3 || r1.Size != "100.00 MB" {
		t.Errorf("r1 = %+v", r1)
	}
}

func TestJackettManagerLifecycleAndSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != "goodkey" {
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><error code="100" description="Invalid API Key"/>`))
			return
		}
		tParam := r.URL.Query().Get("t")
		switch tParam {
		case "caps":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><caps><server title="Home Jackett"/></caps>`))
		case "search":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/nzb">
  <channel>
    <item>
      <title>Radiohead - OK Computer [FLAC]</title>
      <enclosure url="` + "http://" + r.Host + `/dl/ok.torrent" length="400000000" type="application/x-bittorrent" />
      <jackettindexer id="rutracker">RuTracker</jackettindexer>
      <torznab:attr name="seeders" value="19" />
      <torznab:attr name="peers" value="21" />
    </item>
  </channel>
</rss>`))
		}
	}))
	defer srv.Close()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	jm, err := NewJackettManager(db)
	if err != nil {
		t.Fatal(err)
	}

	// Reject bad API key
	if _, err := jm.AddSource(srv.URL+"/api/v2.0/indexers/all/results/torznab/api?apikey=bad", "", ""); err == nil {
		t.Fatal("expected error for invalid API key")
	}

	// Add valid source
	src, err := jm.AddSource(srv.URL, "goodkey", "")
	if err != nil {
		t.Fatalf("AddSource failed: %v", err)
	}
	if src.Name != "Jackett" {
		t.Errorf("src.Name = %q, want Jackett", src.Name)
	}
	if strings.Contains(src.URL, "goodkey") {
		t.Errorf("unmasked apikey returned in src.URL: %q", src.URL)
	}

	list, err := jm.ListSources()
	if err != nil || len(list) != 1 {
		t.Fatalf("ListSources = %v, err=%v", list, err)
	}

	res := jm.SearchAll(context.Background(), "Radiohead", 20)
	if len(res) != 1 || res[0].Title != "Radiohead - OK Computer [FLAC]" {
		t.Fatalf("unexpected SearchAll results: %+v", res)
	}

	if err := jm.DeleteSource(src.ID); err != nil {
		t.Fatal(err)
	}
	listAfter, _ := jm.ListSources()
	if len(listAfter) != 0 {
		t.Fatalf("expected 0 sources after delete, got %d", len(listAfter))
	}
}

func TestResolveTorrentURL_MagnetRedirectAndBytes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&dn=Test", http.StatusFound)
		case "/file":
			_, _ = w.Write([]byte("d8:announce15:http://test.com4:infod4:name4:teste"))
		}
	}))
	defer srv.Close()

	mag, data, err := ResolveTorrentURL(context.Background(), srv.URL+"/redirect")
	if err != nil {
		t.Fatalf("redirect failed: %v", err)
	}
	if !strings.HasPrefix(mag, "magnet:?xt=urn:btih:") || len(data) != 0 {
		t.Fatalf("got mag=%q len(data)=%d", mag, len(data))
	}

	mag, data, err = ResolveTorrentURL(context.Background(), srv.URL+"/file")
	if err != nil {
		t.Fatalf("file download failed: %v", err)
	}
	if mag != "" || len(data) == 0 {
		t.Fatalf("expected torrent bytes, got mag=%q len=%d", mag, len(data))
	}
}

func TestLiveJackettFromEnv(t *testing.T) {
	rawURL := os.Getenv("JACKETT_LIVE_URL")
	apiKey := os.Getenv("JACKETT_LIVE_KEY")
	if rawURL == "" {
		t.Skip("JACKETT_LIVE_URL not set")
	}

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	jm, err := NewJackettManager(db)
	if err != nil {
		t.Fatal(err)
	}

	src, err := jm.AddSource(rawURL, apiKey, "")
	if err != nil {
		t.Fatalf("AddSource failed: %v", err)
	}
	t.Logf("AddSource OK: id=%d name=%q url=%q", src.ID, src.Name, src.URL)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	res := jm.SearchAll(ctx, "Pink Floyd", 10)
	t.Logf("SearchAll count=%d", len(res))
	if len(res) == 0 {
		t.Fatalf("expected at least 1 search result from Jackett")
	}
	for i := 0; i < len(res) && i < 3; i++ {
		r := res[i]
		t.Logf("  [%d] title=%q source=%q size=%q seeds=%d leech=%d cat=%q hasMagnet=%v hasTorrentURL=%v",
			i, r.Title, r.Source, r.Size, r.Seeders, r.Leechers, r.Category, r.MagnetURI != "", r.TorrentURL != "")
	}
	if res[0].MagnetURI == "" && res[0].TorrentURL != "" {
		mag, data, err := ResolveTorrentURL(ctx, res[0].TorrentURL)
		if err != nil {
			t.Fatalf("ResolveTorrentURL failed: %v", err)
		}
		t.Logf("ResolveTorrentURL OK: magnet=%v torrentBytes=%d", mag != "", len(data))
	}
}
