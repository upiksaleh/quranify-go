package text

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	c := Parse([]byte("\ufeff1|1|bismi\r\n# comment\n1|2|alhamdu|x\nbad\n"))
	if len(c) != 2 || c[Key{1, 1}] != "bismi" || c[Key{1, 2}] != "alhamdu|x" {
		t.Fatalf("%v", c)
	}
	if !strings.Contains(ScriptURL("uthmani"), "marks=true") || strings.Contains(ScriptURL("simple"), "marks") {
		t.Fatal("ScriptURL")
	}
	if _, ok := TranslationLabel("ms.basmeih"); !ok {
		t.Fatal("generic id")
	}
	if _, ok := TranslationLabel("../x"); ok {
		t.Fatal("invalid id accepted")
	}
	xml := `<quran><suras alias="chapters"><sura index="1" ayas="7" start="0" name="الفاتحة" tname="Al-Faatiha" ename="The Opening" type="Meccan" order="5" rukus="1" /></suras></quran>`
	m := ParseMetadata(xml)
	if len(m) != 1 || m[0].AyahCount != 7 || m[0].RevelationOrder != 5 {
		t.Fatalf("%+v", m)
	}
}

func TestStoreUsesLocalBundle(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QURANIFY_CONFIG_DIR", t.TempDir())
	var b strings.Builder
	for s := 1; s <= 114; s++ {
		for a := 1; a <= 60; a++ {
			fmt.Fprintf(&b, "%d|%d|v%d.%d\n", s, a, s, a)
		}
	}
	srcDir := dir + "/text/sources"
	mustWrite(t, srcDir+"/"+SourceFile("simple"), b.String())
	mustWrite(t, srcDir+"/tanzil-id.indonesian.txt", b.String())
	st := &Store{}
	st.AddRoot(dir)
	t.Setenv("QURANIFY_OFFLINE", "1")
	t.Setenv("QURANIFY_CACHE_DIR", t.TempDir())
	v, err := st.Surah(context.Background(), 2, "simple")
	if err != nil || len(v) != 60 || v[0].Arabic != "v2.1" || v[0].ID != "v2.1" || v[0].EN != "" {
		t.Fatalf("%v %v", len(v), err)
	}
}

func mustWrite(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSplitBasmala(t *testing.T) {
	c := Corpus{
		{1, 1}:   "بِسْمِ اللَّهِ الرَّحْمَٰنِ الرَّحِيمِ",
		{112, 1}: "بِسْمِ اللَّهِ الرَّحْمَٰنِ الرَّحِيمِ قُلْ هُوَ اللَّهُ أَحَدٌ",
		{9, 1}:   "بَرَاءَةٌ مِّنَ اللَّهِ",
	}
	b, rest := c.SplitBasmala(Key{112, 1})
	if b != c[Key{1, 1}] || rest != "قُلْ هُوَ اللَّهُ أَحَدٌ" {
		t.Fatalf("%q / %q", b, rest)
	}
	if b, rest := c.SplitBasmala(Key{1, 1}); b != "" || rest != c[Key{1, 1}] {
		t.Fatal("al-Fatihah keeps its first verse")
	}
	if b, _ := c.SplitBasmala(Key{9, 1}); b != "" {
		t.Fatal("at-Tawbah has no basmala")
	}
}
