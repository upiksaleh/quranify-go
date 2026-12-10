// Package tui is the full-screen terminal interface.
package tui

import "github.com/upiksaleh/quranify-go/internal/i18n"

// isID reports whether the interface is in Indonesian.
func isID() bool { return i18n.Current() == i18n.ID }

// tr picks the Indonesian or English text for the current language.
func tr(id, en string) string {
	if isID() {
		return id
	}
	return en
}

var labelTable = map[string][2]string{
	"home":            {"Beranda", "Home"},
	"reciters":        {"Reciter", "Reciters"},
	"reciter":         {"Reciter", "Reciter"},
	"groups":          {"Grup", "Groups"},
	"collections":     {"Koleksi", "Collections"},
	"stories":         {"Cerita nabi", "Stories"},
	"surahs":          {"Surah", "Surahs"},
	"search":          {"Cari nama, negara, surah…", "Search name, country, surah…"},
	"back":            {"Kembali", "Back"},
	"play":            {"Putar", "Play"},
	"play_all":        {"Putar semua", "Play all"},
	"shuffle":         {"Acak", "Shuffle"},
	"favorite":        {"Favorit", "Favorite"},
	"unfavorite":      {"Hapus favorit", "Unfavorite"},
	"favorites":       {"Favorit", "Favorites"},
	"recent":          {"Baru diputar", "Recently played"},
	"top":             {"Reciter teratas", "Top reciters"},
	"country":         {"Negara", "Country"},
	"group":           {"Grup", "Group"},
	"riwayah":         {"Riwayat", "Riwayah"},
	"all":             {"Semua", "All"},
	"ayahs":           {"Ayat", "Ayahs"},
	"revelation":      {"Turun", "Revelation"},
	"meccan":          {"Makkiyah", "Meccan"},
	"medinan":         {"Madaniyah", "Medinan"},
	"status":          {"Status", "Status"},
	"playable":        {"Dapat diputar", "Playable"},
	"collection_only": {"Koleksi (aliran)", "Collection (stream)"},
	"no_audio":        {"Tidak ada audio publik", "No public audio"},
	"premium":         {"Premium", "Premium"},
	"name":            {"Nama", "Name"},
	"latin":           {"Latin", "Latin"},
	"arabic":          {"Arab", "Arabic"},
	"meaning":         {"Arti", "Meaning"},
	"place":           {"Tempat", "Place"},
	"moshaf":          {"Moshaf / riwayat", "Moshaf / riwayah"},
	"home_blurb": {"Jelajah seperti quranify.pro: reciter, surah, koleksi, dan cerita. Hanya aliran pribadi — audio tidak diunduh. Konten © Quranify.",
		"Browse like quranify.pro: reciters, surahs, collections, and stories. Stream only — audio is never downloaded. Content © Quranify."},
	"mini_idle":     {"Tidak ada tilawah. Pilih reciter atau koleksi, lalu Putar.", "Nothing playing. Pick a reciter or collection, then Play."},
	"open":          {"Buka", "Open"},
	"has_surah":     {"Punya surah ini", "Has this surah"},
	"listed":        {"Qari", "Reciters"},
	"tracks":        {"Track", "Tracks"},
	"free_preview":  {"Cuplikan gratis", "Free preview"},
	"gated":         {"requires quranify login/premium", "requires quranify login/premium"},
	"placeholder":   {"Tanpa profil publik", "No public profile"},
	"language":      {"Bahasa antarmuka", "Interface language"},
	"queue":         {"Antrean", "Queue"},
	"tab_quranify":  {"Quranify", "Quranify"},
	"tab_qari":      {"Qari", "Reciters"},
	"tab_surah":     {"Surah", "Surahs"},
	"tab_player":    {"Pemutar", "Player"},
	"tab_catalog":   {"Katalog", "Catalog"},
	"tab_text":      {"Teks", "Text"},
	"tab_queue":     {"Antrian", "Downloads"},
	"tab_settings":  {"Pengaturan", "Settings"},
	"loading":       {"Memuat…", "Loading…"},
	"complete_only": {"Hanya lengkap (114)", "Complete only (114)"},
	"selected":      {"dipilih", "selected"},
	"mouse":         {"Tetikus", "Mouse"},
	"mouse_off":     {"Tetikus mati (Shift+seret tetap memilih teks)", "Mouse off (Shift+drag still selects text)"},
}

// t is the interface label for key, or "?" when unknown.
func t(key string) string {
	v, ok := labelTable[key]
	if !ok {
		return "?"
	}
	if isID() {
		return v[0]
	}
	return v[1]
}

// setUILang switches the interface language ("en" or "id").
func setUILang(s string) {
	if l, ok := i18n.Parse(s); ok {
		i18n.Set(l)
	}
}
