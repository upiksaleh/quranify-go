package theme

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
)

const maxDepth = 4

// Catalog is the list of available themes: built-ins followed by custom
// themes from the themes directory.
type Catalog struct {
	Themes   []*Theme
	Warnings []string
	Dir      string
}

// BuiltinCatalog has only the built-in themes.
func BuiltinCatalog() *Catalog { return &Catalog{Themes: Builtins()} }

type rawFile struct {
	id    string
	path  string
	table map[string]any
	err   string
}

func readRaw(path string) rawFile {
	id := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))))
	r := rawFile{id: id, path: path}
	b, err := os.ReadFile(path)
	if err != nil {
		r.err = err.Error()
		return r
	}
	return parseRaw(r, string(b))
}

func parseRaw(r rawFile, text string) rawFile {
	var t map[string]any
	if _, err := toml.Decode(text, &t); err != nil {
		r.err = strings.ReplaceAll(strings.TrimSpace(err.Error()), "\n", " ")
		return r
	}
	r.table = t
	return r
}

func (r rawFile) overrides() bool {
	m, _ := r.table["meta"].(map[string]any)
	b, _ := m["override"].(bool)
	return b
}

func metaStr(t map[string]any, k string) (string, bool) {
	m, _ := t["meta"].(map[string]any)
	s, ok := m[k].(string)
	return s, ok
}

// LoadCatalog reads every *.toml file in dir. Problems become warnings; a
// broken file still yields a theme based on the default.
func LoadCatalog(dir string) *Catalog {
	cat := BuiltinCatalog()
	cat.Dir = dir
	entries, err := os.ReadDir(dir)
	if err != nil {
		return cat
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	raws := make([]rawFile, len(files))
	for i, f := range files {
		raws[i] = readRaw(f)
	}
	for i := range raws {
		var warn []string
		th := build(raws, i, nil, &warn)
		if _, isBuiltin := Builtin(th.ID); isBuiltin {
			if raws[i].overrides() {
				kept := cat.Themes[:0]
				for _, t := range cat.Themes {
					if t.ID != th.ID {
						kept = append(kept, t)
					}
				}
				cat.Themes = kept
			} else {
				warn = append(warn, i18n.T("theme.warnShadow", raws[i].path, th.ID, th.ID+"-custom"))
				th.ID += "-custom"
				th.Name += " " + i18n.T("theme.customSuffix")
			}
		}
		for _, w := range warn {
			if !contains(cat.Warnings, w) {
				cat.Warnings = append(cat.Warnings, w)
			}
		}
		cat.Themes = append(cat.Themes, th)
	}
	return cat
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Find looks a theme up by id or name.
func (c *Catalog) Find(spec string) (*Theme, bool) {
	s := strings.ToLower(strings.TrimSpace(spec))
	for _, t := range c.Themes {
		if t.ID == s {
			return t, true
		}
	}
	for _, t := range c.Themes {
		if strings.ToLower(t.Name) == s {
			return t, true
		}
	}
	return nil, false
}

// Position is the index of id, or -1.
func (c *Catalog) Position(id string) int {
	for i, t := range c.Themes {
		if t.ID == id {
			return i
		}
	}
	return -1
}

// Step returns the theme step places after id, wrapping around.
func (c *Catalog) Step(id string, step int) *Theme {
	n := len(c.Themes)
	i := c.Position(id)
	if i < 0 {
		return c.Themes[0]
	}
	return c.Themes[((i+step)%n+n)%n]
}

// CustomCount counts themes loaded from files.
func (c *Catalog) CustomCount() int {
	n := 0
	for _, t := range c.Themes {
		if t.IsCustom() {
			n++
		}
	}
	return n
}

// WarningsFor returns warnings about one custom theme file.
func (c *Catalog) WarningsFor(t *Theme) []string {
	if t.Path == "" {
		return nil
	}
	var out []string
	for _, w := range c.Warnings {
		if strings.HasPrefix(w, t.Path) {
			out = append(out, w)
		}
	}
	return out
}

func build(raws []rawFile, i int, stack []string, warn *[]string) *Theme {
	r := raws[i]
	def := Default()
	stack = append(append([]string(nil), stack...), r.id)
	if r.table == nil {
		*warn = append(*warn, i18n.T("theme.warnBroken", r.path, r.err, def.Name))
		return customShell(def, r.id, r.id, r.path)
	}
	ext, ok := metaStr(r.table, "extends")
	if !ok {
		ext = DefaultID
	}
	ext = strings.ToLower(strings.TrimSpace(ext))
	_, extBuiltin := Builtin(ext)
	var base *Theme
	switch {
	case ext == r.id && extBuiltin:
		base, _ = Builtin(ext)
	case contains(stack, ext):
		*warn = append(*warn, i18n.T("theme.warnCycle", r.path, ext, def.Name))
		base = def
	case len(stack) > maxDepth:
		*warn = append(*warn, i18n.T("theme.warnDepth", r.path, def.Name))
		base = def
	default:
		j := -1
		for k, o := range raws {
			if o.id == ext && o.path != r.path && (!extBuiltin || o.overrides()) {
				j = k
				break
			}
		}
		switch {
		case j >= 0:
			var inner []string
			base = build(raws, j, stack, &inner)
			for _, m := range inner {
				if strings.Contains(m, "extends") {
					*warn = append(*warn, m)
				}
			}
		case extBuiltin:
			base, _ = Builtin(ext)
		default:
			*warn = append(*warn, i18n.T("theme.warnUnknownBase", r.path, ext, def.Name))
			base = def
		}
	}
	name, ok := metaStr(r.table, "name")
	if !ok {
		name = r.id
	}
	th := customShell(base, r.id, name, r.path)
	th.Extends = ext
	applyTable(th, base, r.table, r.path, warn)
	return th
}

func customShell(base *Theme, id, name, path string) *Theme {
	th := base.Clone()
	th.ID, th.Name, th.Path, th.Extends = id, name, path, base.ID
	th.DescEN = "Custom theme based on " + base.Name + "."
	th.DescID = "Tema kustom berdasarkan " + base.Name + "."
	return th
}

// LoadFile reads one theme file, resolving extends against the catalog.
func LoadFile(path string, cat *Catalog) (*Theme, []string) {
	r := readRaw(path)
	return fromRaw(r, cat)
}

// ParseString parses theme TOML text with the given id.
func ParseString(id, text string, cat *Catalog) (*Theme, []string) {
	r := parseRaw(rawFile{id: id, path: id + ".toml"}, text)
	return fromRaw(r, cat)
}

func fromRaw(r rawFile, cat *Catalog) (*Theme, []string) {
	var warn []string
	def := Default()
	if r.table == nil {
		warn = append(warn, i18n.T("theme.warnBroken", r.path, r.err, def.Name))
		return def, warn
	}
	ext, ok := metaStr(r.table, "extends")
	if !ok {
		ext = DefaultID
	}
	ext = strings.ToLower(strings.TrimSpace(ext))
	base, found := cat.Find(ext)
	if !found {
		warn = append(warn, i18n.T("theme.warnUnknownBase", r.path, ext, def.Name))
		base = def
	}
	name, ok := metaStr(r.table, "name")
	if !ok {
		name = r.id
	}
	th := customShell(base, r.id, name, r.path)
	applyTable(th, base, r.table, r.path, &warn)
	return th, warn
}

type entry struct {
	tok Tok
	val any
	key string
}

func applyTable(th, base *Theme, table map[string]any, at string, warn *[]string) {
	for _, k := range sortedKeys(table) {
		if k != "meta" && k != "colors" && k != "hue" {
			*warn = append(*warn, i18n.T("theme.warnSection", at, k))
		}
	}
	if m, ok := table["meta"].(map[string]any); ok {
		for _, k := range sortedKeys(m) {
			v := m[k]
			switch k {
			case "name", "extends", "override":
			case "kind":
				s, _ := v.(string)
				if kd, ok := ParseKind(s); ok && s != "" {
					th.Kind = kd
				} else {
					*warn = append(*warn, i18n.T("theme.warnKind", at))
				}
			case "description":
				if s, ok := v.(string); ok {
					th.DescEN, th.DescID = s, s
				}
			default:
				*warn = append(*warn, i18n.T("theme.warnMeta", at, k))
			}
		}
	}
	var entries []entry
	if c, ok := table["colors"]; ok {
		if t, ok := c.(map[string]any); ok {
			flatten(t, "", &entries, at, warn)
		} else {
			*warn = append(*warn, i18n.T("theme.warnColorsTable", at))
		}
	}
	if h, ok := table["hue"]; ok {
		hm, _ := h.(map[string]any)
		list, ok := hm["list"].([]any)
		if !ok {
			*warn = append(*warn, i18n.T("theme.warnHue", at))
		}
		for i, v := range list {
			if i >= 5 {
				break
			}
			entries = append(entries, entry{Hue(i), v, fmt.Sprintf("hue.list[%d]", i)})
		}
	}
	kindRef := Default()
	if th.Kind == Light {
		kindRef, _ = Builtin("fajar")
	}
	for pass := 0; pass < 2; pass++ {
		for _, e := range entries {
			s, isStr := e.val.(string)
			alias := isStr && !strings.HasPrefix(strings.TrimSpace(s), "#")
			if (pass == 0) == alias {
				continue
			}
			th.Resolve()
			ansiDefault := kindRef.Get(e.tok).ANSI
			if th.Kind == base.Kind {
				ansiDefault = base.Get(e.tok).ANSI
			}
			sw, err := parseColor(e.val, th, ansiDefault)
			if err != nil {
				*warn = append(*warn, i18n.T("theme.warnColor", at, e.key, err.Error(), base.Name))
				continue
			}
			th.Set(e.tok, sw)
		}
	}
	th.Resolve()
	fixLayers(th, entries)
	for _, f := range []Tok{Text, Text2} {
		for _, b := range []Tok{Bg0, Bg2} {
			if r := Contrast(th.Get(f).RGB, th.Get(b).RGB); r < 4.5 {
				*warn = append(*warn, i18n.T("theme.warnContrast", at, f.Key(), b.Key(), fmt.Sprintf("%.1f", r)))
			}
		}
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func isLeaf(t map[string]any) bool {
	for _, k := range []string{"rgb", "hex", "ansi256", "ansi16"} {
		if _, ok := t[k]; ok {
			return true
		}
	}
	return false
}

func flatten(t map[string]any, prefix string, out *[]entry, at string, warn *[]string) {
	for _, k := range sortedKeys(t) {
		v := t[k]
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		if sub, ok := v.(map[string]any); ok && !isLeaf(sub) {
			flatten(sub, key, out, at, warn)
			continue
		}
		if tok, ok := TokFromKey(key); ok {
			*out = append(*out, entry{tok, v, key})
		} else {
			*warn = append(*warn, i18n.T("theme.warnToken", at, key))
		}
	}
}

// ParseHex parses #rgb or #rrggbb.
func ParseHex(s string) (uint32, bool) {
	h, ok := strings.CutPrefix(strings.TrimSpace(s), "#")
	if !ok || (len(h) != 3 && len(h) != 6) {
		return 0, false
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0, false
	}
	if len(h) == 3 {
		r, g, b := (v>>8)&0xf, (v>>4)&0xf, v&0xf
		v = (r*17)<<16 | (g*17)<<8 | b*17
	}
	return uint32(v), true
}

// ParseANSI16 normalizes a 16-color name; "none" returns "".
func ParseANSI16(s string) (string, error) {
	n := strings.NewReplacer("_", "-", " ", "-").Replace(strings.ToLower(strings.TrimSpace(s)))
	switch n {
	case "none", "-":
		return "", nil
	case "reset", "default":
		return "reset", nil
	case "grey":
		return "gray", nil
	case "darkgray", "dark-grey", "bright-black":
		return "dark-gray", nil
	}
	n = strings.Replace(n, "bright-", "light-", 1)
	if _, ok := ansi16[n]; ok {
		return n, nil
	}
	return "", fmt.Errorf("ansi16 %q", s)
}

func toInt(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	}
	return 0, false
}

func parseColor(v any, th *Theme, ansiDefault string) (Swatch, error) {
	fromString := func(s string) (Swatch, error) {
		if strings.HasPrefix(strings.TrimSpace(s), "#") {
			rgb, ok := ParseHex(s)
			if !ok {
				return Swatch{}, fmt.Errorf("%q", s)
			}
			return Swatch{rgb, Nearest256(rgb), ansiDefault}, nil
		}
		tok, ok := TokFromKey(s)
		if !ok {
			return Swatch{}, fmt.Errorf("token %q", s)
		}
		return th.Get(tok), nil
	}
	switch x := v.(type) {
	case string:
		return fromString(x)
	case map[string]any:
		rv, ok := x["rgb"]
		if !ok {
			rv, ok = x["hex"]
		}
		if !ok {
			return Swatch{}, fmt.Errorf("%s", i18n.T("theme.needRGB"))
		}
		rs, ok := rv.(string)
		if !ok {
			return Swatch{}, fmt.Errorf("rgb %v", rv)
		}
		s, err := fromString(rs)
		if err != nil {
			return s, err
		}
		if a, ok := x["ansi256"]; ok {
			n, ok := toInt(a)
			if !ok || n < 0 || n > 255 {
				return Swatch{}, fmt.Errorf("ansi256 %v", a)
			}
			s.Idx = uint8(n)
		}
		if a, ok := x["ansi16"]; ok {
			name, ok := a.(string)
			if !ok {
				return Swatch{}, fmt.Errorf("ansi16 %v", a)
			}
			if s.ANSI, err = ParseANSI16(name); err != nil {
				return Swatch{}, err
			}
		}
		return s, nil
	}
	return Swatch{}, fmt.Errorf("%v", v)
}

// Nearest256 maps a color to the closest xterm-256 index.
func Nearest256(rgb uint32) uint8 {
	r, g, b := int((rgb>>16)&0xff), int((rgb>>8)&0xff), int(rgb&0xff)
	lv := []int{0, 95, 135, 175, 215, 255}
	d := func(a, b int) int { return (a - b) * (a - b) }
	best, idx := math.MaxInt, 16
	for ri, rv := range lv {
		for gi, gv := range lv {
			for bi, bv := range lv {
				if dist := d(r, rv) + d(g, gv) + d(b, bv); dist < best {
					best, idx = dist, 16+ri*36+gi*6+bi
				}
			}
		}
	}
	for i := 0; i < 24; i++ {
		v := 8 + 10*i
		if dist := d(r, v) + d(g, v) + d(b, v); dist < best {
			best, idx = dist, 232+i
		}
	}
	return uint8(idx)
}

// fixLayers keeps background layers distinguishable in 256-color mode when
// two custom layers map to the same grey.
func fixLayers(th *Theme, entries []entry) {
	has := func(t Tok) (bool, bool) {
		set, pinned := false, false
		for _, e := range entries {
			if e.tok == t {
				set = true
				if m, ok := e.val.(map[string]any); ok {
					if _, ok := m["ansi256"]; ok {
						pinned = true
					}
				}
			}
		}
		return set, pinned
	}
	layers := []Tok{Bg0, Bg1, Bg2, Bg3}
	step := 1
	if th.Kind == Light {
		step = -1
	}
	for w := 1; w < len(layers); w++ {
		t := layers[w]
		if set, pinned := has(t); !set || pinned {
			continue
		}
		prev := th.Get(layers[w-1]).Idx
		s := th.Get(t)
		if s.Idx == prev && s.Idx >= 232 {
			n := int(s.Idx) + step
			s.Idx = uint8(min(max(n, 232), 255))
			th.Set(t, s)
			th.Resolve()
		}
	}
}

// Contrast is the WCAG contrast ratio of two colors.
func Contrast(a, b uint32) float64 {
	lum := func(v uint32) float64 {
		f := func(c uint32) float64 {
			x := float64(c) / 255
			if x <= 0.03928 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*f((v>>16)&0xff) + 0.7152*f((v>>8)&0xff) + 0.0722*f(v&0xff)
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// Source tells where the active theme came from.
type Source int

// Sources.
const (
	FromDefault Source = iota
	FromFlag
	FromEnv
	FromSettings
	FromAuto
)

// Resolved is the result of picking the active theme.
type Resolved struct {
	Theme    *Theme
	Source   Source
	Warnings []string
}

func looksLikePath(s string) bool {
	return strings.HasSuffix(s, ".toml") || strings.ContainsAny(s, "/\\")
}

func lookup(spec string, cat *Catalog, warn *[]string) (*Theme, bool) {
	if looksLikePath(spec) {
		p := config.ExpandTilde(spec)
		if _, err := os.Stat(p); err != nil {
			return nil, false
		}
		t, w := LoadFile(p, cat)
		*warn = append(*warn, w...)
		return t, true
	}
	return cat.Find(spec)
}

// Resolve picks the theme: flag, then QURANIFY_THEME, then settings (following
// the terminal's light/dark when theme_auto is on or theme is "auto"), then
// the default.
func Resolve(flag, env string, s config.Settings, detected *Kind, cat *Catalog) Resolved {
	warnings := append([]string(nil), cat.Warnings...)
	notFound := func(spec string) Resolved {
		return Resolved{Default(), FromDefault, append(warnings, i18n.T("theme.notFound", spec, Default().Name))}
	}
	for _, x := range []struct {
		spec string
		src  Source
	}{{flag, FromFlag}, {env, FromEnv}} {
		spec := strings.TrimSpace(x.spec)
		if spec == "" {
			continue
		}
		if t, ok := lookup(spec, cat, &warnings); ok {
			return Resolved{t, x.src, warnings}
		}
		return notFound(spec)
	}
	autoWord := strings.EqualFold(strings.TrimSpace(s.Theme), "auto")
	spec, src := s.Theme, FromSettings
	switch {
	case (s.ThemeAuto || autoWord) && detected != nil && *detected == Light:
		spec, src = s.ThemeLight, FromAuto
	case (s.ThemeAuto || autoWord) && detected != nil:
		spec, src = s.ThemeDark, FromAuto
	case autoWord:
		spec, src = s.ThemeDark, FromAuto
	}
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return Resolved{Default(), FromDefault, warnings}
	}
	if t, ok := lookup(spec, cat, &warnings); ok {
		return Resolved{t, src, warnings}
	}
	return notFound(spec)
}

// KindFromCOLORFGBG reads the background from a COLORFGBG value.
func KindFromCOLORFGBG(v string) (Kind, bool) {
	parts := strings.Split(v, ";")
	n, err := strconv.Atoi(strings.TrimSpace(parts[len(parts)-1]))
	if err != nil {
		return Dark, false
	}
	if n == 7 || n == 15 {
		return Light, true
	}
	return Dark, true
}

// KindFromOSC11 reads the background from an OSC 11 reply
// ("rgb:RRRR/GGGG/BBBB"): light when the relative luminance is at least 0.5.
func KindFromOSC11(reply string) (Kind, bool) {
	i := strings.Index(reply, "rgb:")
	if i < 0 {
		return Dark, false
	}
	parts := strings.Split(reply[i+4:], "/")
	if len(parts) < 3 {
		return Dark, false
	}
	var c [3]float64
	for j := range 3 {
		h := parts[j]
		end := 0
		for end < len(h) && strings.ContainsRune("0123456789abcdefABCDEF", rune(h[end])) {
			end++
		}
		h = h[:end]
		n, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return Dark, false
		}
		digits := min(max(len(h), 1), 4)
		c[j] = float64(n) / float64(uint32(1)<<(4*digits)-1)
	}
	if 0.2126*c[0]+0.7152*c[1]+0.0722*c[2] >= 0.5 {
		return Light, true
	}
	return Dark, true
}

// DetectTerminalKind asks the terminal for its background colour (OSC 11),
// falling back to COLORFGBG. It returns nil when unknown.
func DetectTerminalKind() *Kind {
	if k, ok := queryOSC11(); ok {
		return &k
	}
	if k, ok := KindFromCOLORFGBG(os.Getenv("COLORFGBG")); ok {
		return &k
	}
	return nil
}
