package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMameBezelDir(t *testing.T) {
	root, listed := t.TempDir(), t.TempDir()
	a := &App{dir: t.TempDir()}
	a.cfg.ImportFrom = filepath.Join(root, "emulators")
	put := func(p string) string {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	put(filepath.Join(root, "dkong.zip"))
	put(filepath.Join(root, "sf2.zip"))
	g := func(rom string) *Game { return &Game{Path: filepath.Join(root, "games", "arcade", rom+".zip")} }
	pcMetaMu.Lock()
	pcMetaMap = map[string]*pcMeta{}
	pcMetaMu.Unlock()
	setBezel := func(rom, p string) {
		pcMetaMu.Lock()
		pcMetaMap[polycadeKey(g(rom).Path)] = &pcMeta{Bezel: p}
		pcMetaMu.Unlock()
	}
	setBezel("sf2", put(filepath.Join(listed, "sf2.zip")))
	setBezel("pacman", put(filepath.Join(listed, "other.zip"))) // MAME would not find this name
	for rom, want := range map[string]string{"dkong": root, "sf2": listed, "pacman": "", "galaga": ""} {
		if got := a.mameBezelDir(g(rom)); got != want {
			t.Errorf("%s: got %q, want %q", rom, got, want)
		}
	}
}
