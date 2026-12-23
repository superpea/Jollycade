package main

// Polycade's own game list: on a Polycade, the AGS app keeps titles, descriptions and
// artwork for every game it knows in "Polycade AGS\games.json", keyed by the ROM's
// full path. It is read in place, never written.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

type pcMeta struct {
	Title, Desc, Dev, Pub string
	Year                  int
	Image, Marquee, Video string
	Logo                  string
	Bezel                 string
}

var (
	pcMetaMu  sync.Mutex
	pcMetaMap map[string]*pcMeta
)

func pcMetaPath() string {
	d := os.Getenv("APPDATA")
	if d == "" {
		return ""
	}
	return filepath.Join(d, "Polycade AGS", "games.json")
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func existingFile(p string) string {
	if p == "" {
		return ""
	}
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	return ""
}

// loadPolycadeMeta reads games.json; called once per scan.
func loadPolycadeMeta() {
	m := map[string]*pcMeta{}
	defer func() {
		pcMetaMu.Lock()
		pcMetaMap = m
		pcMetaMu.Unlock()
	}()
	b, err := os.ReadFile(pcMetaPath())
	if err != nil {
		return
	}
	var doc struct {
		GamesMetadata map[string]struct {
			ScanPath         any            `json:"scanPath"`
			Title            any            `json:"title"`
			ShortDescription any            `json:"shortDescription"`
			LongDescription  any            `json:"longDescription"`
			Developer        any            `json:"developer"`
			Publisher        any            `json:"publisher"`
			ReleaseDate      any            `json:"releaseDate"`
			Images           map[string]any `json:"images"`
			Videos           map[string]any `json:"videos"`
		} `json:"gamesMetadata"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		logf("polycade meta: cannot read %s: %v", pcMetaPath(), err)
		return
	}
	for _, g := range doc.GamesMetadata {
		sp := str(g.ScanPath)
		if sp == "" {
			continue
		}
		pm := &pcMeta{Title: str(g.Title), Desc: firstNonEmpty(str(g.LongDescription), str(g.ShortDescription)), Dev: str(g.Developer), Pub: str(g.Publisher)}
		if d := str(g.ReleaseDate); len(d) >= 4 {
			pm.Year, _ = strconv.Atoi(d[:4])
		}
		pm.Image = firstNonEmpty(existingFile(str(g.Images["header"])), existingFile(str(g.Images["hero"])), existingFile(str(g.Images["logo"])))
		pm.Marquee = existingFile(str(g.Images["marquee"]))
		pm.Logo = existingFile(str(g.Images["logo"]))
		pm.Video = existingFile(str(g.Videos["trailerShort"]))
		pm.Bezel = existingFile(str(g.Images["bezel"]))
		m[polycadeKey(sp)] = pm
	}
	logf("polycade meta: %d games from %s", len(m), pcMetaPath())
}

func polycadeMetaFor(path string) *pcMeta {
	pcMetaMu.Lock()
	defer pcMetaMu.Unlock()
	return pcMetaMap[polycadeKey(path)]
}

func polycadeKey(path string) string { return strings.ToLower(filepath.Clean(path)) }

// mameBezelDir finds the folder with a MAME artwork file for the game, the way Polycade
// does: the bezel its game list names, else <rom>.zip in the folder that holds its
// emulators. "" when there is none.
func (a *App) mameBezelDir(g *Game) string {
	name := stem(g.Path) + ".zip" // MAME looks for the set name, whatever the list says
	var dirs []string
	if z := extraMedia(g, "bezels", ".zip"); z != "" {
		dirs = append(dirs, filepath.Dir(z))
	}
	if pm := polycadeMetaFor(g.Path); pm != nil && pm.Bezel != "" {
		dirs = append(dirs, filepath.Dir(pm.Bezel))
	}
	if a.cfg.ImportFrom != "" {
		dirs = append(dirs, filepath.Dir(filepath.Clean(a.cfg.ImportFrom)))
	}
	for _, d := range dirs {
		if existingFile(filepath.Join(d, name)) != "" {
			return d
		}
	}
	return ""
}

// sharedMediaDir holds downloaded preview clips: <dir>\<system folder>\videos\<rom name>.mp4
// (one parent per system, because Skraper deletes sibling folders of its output folder)
var sharedMediaDir = `C:\ArcadeMedia`

// extraMedia finds hand-placed art: <dir>\extra\<system folder>\<kind>\<rom name><ext>, with kind one of
// images, marquees and bezels. It wins over Polycade's list, for games whose art there is missing or wrong.
// (Kept under "extra" because Skraper clears the folders next to its own output.)
// A Steam game goes by "steam" and its app id: extra\steam\marquees\<app id>.png
func extraMedia(g *Game, kind string, exts ...string) string {
	dir, name := filepath.Base(filepath.Dir(g.Path)), stem(g.Path)
	if id, ok := strings.CutPrefix(g.Path, "steam://rungameid/"); ok {
		dir, name = "steam", id
	}
	for _, x := range exts {
		if p := existingFile(filepath.Join(sharedMediaDir, "extra", dir, kind, name+x)); p != "" {
			return p
		}
	}
	return ""
}

// marqueeMotion finds a moving marquee for one game: a video or an animated picture in the hand-placed
// marquees folder, else one beside its marquee picture with the same name. It is looked up when the
// marquee is shown, so a new file needs no rescan. The still picture stays in use everywhere else.
func marqueeMotion(g *Game) string {
	exts := []string{".mp4", ".webm", ".gif", ".webp"}
	if p := extraMedia(g, "marquees", exts...); p != "" {
		return p
	}
	if g.Marquee == "" || g.Marquee == g.Image { // the tile picture standing in: a video beside it is a preview clip
		return ""
	}
	for _, x := range exts {
		p := strings.TrimSuffix(g.Marquee, filepath.Ext(g.Marquee)) + x
		if p != g.Marquee && existingFile(p) != "" {
			return p
		}
	}
	return ""
}

// fileStamp changes when any of the files is replaced, so the browser cache never hides new art.
func fileStamp(paths ...string) string {
	s := ""
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil {
			s += strconv.FormatInt(st.ModTime().UnixNano(), 36) + "-" + strconv.FormatInt(st.Size(), 36)
		}
		s += "."
	}
	return s
}

func sharedVideo(g *Game) string {
	sysDir := filepath.Base(filepath.Dir(g.Path))
	stem := strings.TrimSuffix(filepath.Base(g.Path), filepath.Ext(g.Path))
	for _, x := range []string{".mp4", ".webm"} {
		if p := existingFile(filepath.Join(sharedMediaDir, sysDir, "videos", stem+x)); p != "" {
			return p
		}
	}
	return ""
}

// applyPolycadeMeta fills in what gamelist.xml and media folders did not give.
func applyPolycadeMeta(g *Game, sys *System, hadName bool) {
	if g.Video == "" {
		g.Video = sharedVideo(g)
	}
	if p := extraMedia(g, "images", ".png", ".jpg", ".jpeg"); p != "" {
		g.Image = p
	}
	if p := extraMedia(g, "marquees", ".png", ".jpg", ".jpeg"); p != "" {
		g.Marquee = p
	}
	pm := polycadeMetaFor(g.Path)
	if pm == nil {
		return
	}
	if sys.Arcade && !hadName && pm.Title != "" {
		g.Title, g.Tags = splitTitle(pm.Title)
		if k := normKey(g.Title); k != "" {
			g.Key = k
		}
	}
	if g.Desc == "" {
		g.Desc = pm.Desc
	}
	if g.Dev == "" {
		g.Dev = pm.Dev
	}
	if g.Pub == "" {
		g.Pub = pm.Pub
	}
	if g.Year == 0 {
		g.Year = pm.Year
	}
	if g.Image == "" {
		g.Image = pm.Image
	}
	if g.Marquee == "" {
		g.Marquee = firstNonEmpty(pm.Marquee, pm.Logo, pm.Image) // no marquee art: the logo, else the tile picture
	}
	if g.Video == "" {
		g.Video = pm.Video
	}
}
