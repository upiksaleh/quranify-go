package text

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
)

// WriteBundle writes the text bundle to outDir/text:
//
//	sources/   verbatim Tanzil files (with their copyright notices)
//	ayahs.json  all verses with Arabic (Uthmani), id, en and extra translations
//	surahs.json Tanzil surah metadata
//	quran.json  sources, surahs and ayahs in one document
//	by-surah/NNN.json one document per surah
func WriteBundle(ctx context.Context, outDir string, translationIDs []string, log func(string)) (string, error) {
	textDir := filepath.Join(outDir, "text")
	sources := filepath.Join(textDir, "sources")
	bySurah := filepath.Join(textDir, "by-surah")
	for _, d := range []string{sources, bySurah} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", err
		}
	}
	write := func(p string, b []byte) error { return config.WriteFileAtomic(p, b, 0o644) }
	log(i18n.T("text.fetchingUthmani"))
	uthRaw, err := FetchScript(ctx, "uthmani")
	if err != nil {
		return "", err
	}
	if err := write(filepath.Join(sources, SourceFile("uthmani")), uthRaw); err != nil {
		return "", err
	}
	arabic := Parse(uthRaw)
	for _, script := range []string{"simple", "simple-clean"} {
		label := i18n.T("text.scriptSimple")
		if script == "simple-clean" {
			label = i18n.T("text.scriptSimpleClean")
		}
		log(i18n.T("text.fetchingScript", label))
		raw, err := FetchScript(ctx, script)
		if err != nil {
			log(i18n.T("text.scriptFailed", script, err))
			continue
		}
		if err := write(filepath.Join(sources, SourceFile(script)), raw); err != nil {
			return "", err
		}
	}
	type trans struct {
		id     string
		label  string
		corpus Corpus
	}
	var translations []trans
	seen := map[string]bool{}
	for _, id := range translationIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		label, ok := TranslationLabel(id)
		if !ok {
			log(i18n.T("text.skipTranslation", id))
			continue
		}
		log(i18n.T("text.fetchingTranslation", label))
		raw, err := FetchTranslation(ctx, id)
		if err != nil {
			return "", err
		}
		if err := write(filepath.Join(sources, "tanzil-"+id+".txt"), raw); err != nil {
			return "", err
		}
		translations = append(translations, trans{id, label, Parse(raw)})
	}
	log(i18n.T("text.fetchingMeta"))
	metaRaw, err := FetchMetadata(ctx)
	if err != nil {
		return "", err
	}
	if err := write(filepath.Join(sources, "tanzil-quran-data.xml"), metaRaw); err != nil {
		return "", err
	}
	if len(arabic) != 6236 {
		return "", fmt.Errorf("%s", i18n.T("text.incomplete", len(arabic)))
	}
	surahs := ParseMetadata(string(metaRaw))
	if len(surahs) != 114 {
		return "", fmt.Errorf("%s", i18n.T("text.badMeta", len(surahs)))
	}
	find := func(ids ...string) Corpus {
		for _, id := range ids {
			for _, t := range translations {
				if t.id == id {
					return t.corpus
				}
			}
		}
		return Corpus{}
	}
	indonesian := find("id.indonesian")
	english := find("en.sahih", "en.pickthall")
	ayahs := make([]map[string]any, 0, len(arabic))
	for _, k := range arabic.Keys() {
		row := map[string]any{"surah": k.Surah, "ayah": k.Ayah, "arabic": arabic[k], "id": indonesian[k], "en": english[k]}
		for _, t := range translations {
			if t.id != "id.indonesian" && t.id != "en.sahih" {
				row[t.id] = t.corpus[k]
			}
		}
		ayahs = append(ayahs, row)
	}
	pretty := func(v any) []byte { b, _ := json.MarshalIndent(v, "", "  "); return b }
	if err := write(filepath.Join(textDir, "ayahs.json"), pretty(ayahs)); err != nil {
		return "", err
	}
	if err := write(filepath.Join(textDir, "surahs.json"), pretty(surahs)); err != nil {
		return "", err
	}
	labels := map[string]string{}
	for _, t := range translations {
		labels[t.id] = t.label
	}
	combined := map[string]any{
		"source": map[string]any{
			"arabic":       "Tanzil Project (https://tanzil.net) - Uthmani. Verbatim copy; the text must not be changed. Credit the source and link to tanzil.net.",
			"translations": labels,
			"metadata":     "Tanzil quran-data.xml (CC BY)",
		},
		"surahs": surahs,
		"ayahs":  ayahs,
	}
	raw, _ := json.Marshal(combined)
	if err := write(filepath.Join(textDir, "quran.json"), raw); err != nil {
		return "", err
	}
	i := 0
	for _, s := range surahs {
		var rows []map[string]any
		for i < len(ayahs) && ayahs[i]["surah"] == s.ID {
			rows = append(rows, ayahs[i])
			i++
		}
		doc := map[string]any{"id": s.ID, "name_ar": s.NameAr, "name_en": s.NameEn, "name_transliteration": s.NameTransliteration,
			"revelation_type": s.RevelationType, "revelation_order": s.RevelationOrder, "ayah_count": s.AyahCount, "rukus": s.Rukus, "ayahs": rows}
		if err := write(filepath.Join(bySurah, fmt.Sprintf("%03d.json", s.ID)), pretty(doc)); err != nil {
			return "", err
		}
	}
	log(i18n.T("text.ready", len(ayahs), textDir))
	return textDir, nil
}
