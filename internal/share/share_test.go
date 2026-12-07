package share

import "testing"

func TestBuildAndParseRoundTrip(t *testing.T) {
	in := Payload{
		InfoHash: "0123456789ABCDEF0123456789ABCDEF01234567",
		FilePath: "Album/01 - Track One.flac",
		Artist:   "Test Artist",
		Title:    "Track One",
	}

	webURL, err := BuildWebURL(in)
	if err != nil {
		t.Fatalf("BuildWebURL error: %v", err)
	}
	gotWeb, err := ParseLink(webURL)
	if err != nil {
		t.Fatalf("ParseLink(webURL) error: %v", err)
	}
	if gotWeb.InfoHash != "0123456789abcdef0123456789abcdef01234567" || gotWeb.FilePath != in.FilePath || gotWeb.Artist != in.Artist || gotWeb.Title != in.Title {
		t.Fatalf("roundtrip mismatch: %+v", gotWeb)
	}

	deepURL, err := BuildDeepLink(in)
	if err != nil {
		t.Fatalf("BuildDeepLink error: %v", err)
	}
	gotDeep, err := ParseLink(deepURL)
	if err != nil {
		t.Fatalf("ParseLink(deepURL) error: %v", err)
	}
	if gotDeep.InfoHash != gotWeb.InfoHash || gotDeep.FilePath != in.FilePath {
		t.Fatalf("deep link mismatch: %+v", gotDeep)
	}
}

func TestBuildRejectsLocalTrack(t *testing.T) {
	if _, err := BuildWebURL(Payload{InfoHash: "local", FilePath: "song.mp3"}); err == nil {
		t.Fatal("expected error for local track")
	}
	if _, err := BuildWebURL(Payload{InfoHash: "", FilePath: "song.mp3"}); err == nil {
		t.Fatal("expected error for empty infoHash")
	}
}
