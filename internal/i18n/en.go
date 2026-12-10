package i18n

var en = map[string]string{
	"mp3quran.ambiguous":     "%q matches %d reciters; be more specific or use an id:",
	"mp3quran.complete":      "complete",
	"mp3quran.loadFailed":    "could not load the MP3Quran catalog",
	"mp3quran.moshafAuto":    "%s: using moshaf %d (%s, %d surahs). %d other moshaf(s) exist; use --moshaf ID or --all-moshafs.",
	"mp3quran.moshafChoose":  "%s has %d moshafs. Pick one with --moshaf ID or use --all-moshafs:",
	"mp3quran.moshafMissing": "%s: moshaf %s not found. Available: %s.",
	"mp3quran.noMatch":       "no MP3Quran reciter matches %q",
	"mp3quran.partial":       "partial",
	"origin.local":           "local",
	"origin.quranify":        "Quranify stream",
	"origin.stream":          "MP3Quran stream",
	"policy.noDownload":      "Refused: Quranify media (media.quranify.pro) may not be downloaded, stored or mirrored. Use the Quranify views or \"saleh play-quranify\" to stream it.",
	"policy.streamOnly":      "Refused: Quranify media may only be streamed from the Quranify views or \"saleh play-quranify\" (nothing is saved).",
	"style.other":            "other",
	"surah.badNumber":        "invalid surah number: %q",
	"surah.badRange":         "invalid surah range: %q",
	"surah.empty":            "the surah list is empty",
	"surah.meccan":           "Meccan",
	"surah.medinan":          "Medinan",
	"surah.outOfRange":       "surah numbers outside 1-114: %v",
}
