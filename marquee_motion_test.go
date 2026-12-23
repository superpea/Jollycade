package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMarqueeMotion(t *testing.T) {
	d := t.TempDir()
	old := sharedMediaDir
	sharedMediaDir = filepath.Join(d, "media")
	defer func() { sharedMediaDir = old }()
	put := func(body string, p ...string) string {
		f := filepath.Join(append([]string{d}, p...)...)
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	const mp4, gif = "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom", "GIF89a"
	g := &Game{ID: "g", Title: "Galaga", Path: filepath.Join(d, "roms", "arcade", "galaga.zip")}
	g.Marquee = put("still", "art", "galaga.png")
	a := &App{byID: map[string]*Game{"g": g}}
	get := func(k string) string {
		w := httptest.NewRecorder()
		a.hImg(w, httptest.NewRequest("GET", "/img?id=g&k="+k, nil))
		return w.Body.String()
	}
	if st := a.marqueeState("g"); st["motion"] != "" || st["art"] != true {
		t.Fatalf("still picture only: %v", st)
	}
	put(gif, "art", "galaga.gif")
	if st := a.marqueeState("g"); st["motion"] != "image" || get("motion") != gif {
		t.Fatalf("animated picture beside the still: %v", st)
	}
	v := put(mp4, "media", "extra", "arcade", "marquees", "galaga.mp4")
	st := a.marqueeState("g")
	if st["motion"] != "video" || get("motion") != mp4 || get("marquee") != "still" {
		t.Fatalf("hand-placed video wins, the still stays: %v", st)
	}
	os.Chtimes(v, time.Now(), time.Now().Add(-time.Hour))
	if a.marqueeState("g")["v"] == st["v"] {
		t.Fatal("a replaced file must get a new address")
	}
	for v, want := range map[string]string{a.marqueeState("g")["v"].(string): "max-age=86400", "older": "no-store"} {
		w := httptest.NewRecorder()
		a.hImg(w, httptest.NewRequest("GET", "/img?id=g&k=motion&v="+v, nil))
		if c := w.Header().Get("Cache-Control"); c != want {
			t.Fatalf("cache for %q: %q", v, c)
		}
	}
	// the tile picture standing in for a marquee: the clip beside it is a preview, not a marquee
	os.Remove(v)
	g.Image = g.Marquee
	if st := a.marqueeState("g"); st["motion"] != "" {
		t.Fatalf("preview clip taken for a marquee: %v", st)
	}
	s := pcGame("steam", "123", "Pinball FX", "steam://rungameid/123")
	want := put(mp4, "media", "extra", "steam", "marquees", "123.mp4")
	if p := marqueeMotion(s); p != want {
		t.Fatalf("steam game: %q", p)
	}
}
