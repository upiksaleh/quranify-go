// Package quran holds the fixed metadata of the 114 surahs.
package quran

import "github.com/upiksaleh/quranify-go/internal/i18n"

// Surah is the metadata of one surah.
type Surah struct {
	Number     int
	Name       string // transliterated name, e.g. "Al-Fatihah"
	Arabic     string
	MeaningEN  string
	MeaningID  string
	Revelation string // "meccan" or "medinan"
	Verses     int
}

// Count is the number of surahs.
const Count = 114

// TotalVerses is the number of verses in the Quran.
const TotalVerses = 6236

// Get returns surah n (1-114). ok is false for other numbers.
func Get(n int) (Surah, bool) {
	if n < 1 || n > Count {
		return Surah{}, false
	}
	return surahs[n-1], true
}

// All returns all surahs in order.
func All() []Surah { return surahs[:] }

// Meaning returns the translated meaning of the name in language l.
func (s Surah) Meaning(l i18n.Lang) string {
	if l == i18n.ID && s.MeaningID != "" {
		return s.MeaningID
	}
	return s.MeaningEN
}

// RevelationLabel is the localised place of revelation.
func (s Surah) RevelationLabel() string {
	if s.Revelation == "medinan" {
		return i18n.T("surah.medinan")
	}
	return i18n.T("surah.meccan")
}

var surahs = [Count]Surah{
	{1, "Al-Fatihah", "الفاتحة", "The Opening", "Pembukaan", "meccan", 7},
	{2, "Al-Baqarah", "البقرة", "The Cow", "Sapi Betina", "medinan", 286},
	{3, "Ali 'Imran", "آل عمران", "Family of Imran", "Keluarga Imran", "medinan", 200},
	{4, "An-Nisa", "النساء", "The Women", "Wanita", "medinan", 176},
	{5, "Al-Ma'idah", "المائدة", "The Table Spread", "Hidangan", "medinan", 120},
	{6, "Al-An'am", "الأنعام", "The Cattle", "Binatang Ternak", "meccan", 165},
	{7, "Al-A'raf", "الأعراف", "The Heights", "Tempat Tertinggi", "meccan", 206},
	{8, "Al-Anfal", "الأنفال", "The Spoils of War", "Harta Rampasan Perang", "medinan", 75},
	{9, "At-Tawbah", "التوبة", "The Repentance", "Pengampunan", "medinan", 129},
	{10, "Yunus", "يونس", "Jonah", "Yunus", "meccan", 109},
	{11, "Hud", "هود", "Hud", "Hud", "meccan", 123},
	{12, "Yusuf", "يوسف", "Joseph", "Yusuf", "meccan", 111},
	{13, "Ar-Ra'd", "الرعد", "The Thunder", "Guruh", "medinan", 43},
	{14, "Ibrahim", "ابراهيم", "Abraham", "Ibrahim", "meccan", 52},
	{15, "Al-Hijr", "الحجر", "The Rocky Tract", "Gunung Al Hijr", "meccan", 99},
	{16, "An-Nahl", "النحل", "The Bee", "Lebah", "meccan", 128},
	{17, "Al-Isra", "الإسراء", "The Night Journey", "Perjalanan Malam", "meccan", 111},
	{18, "Al-Kahf", "الكهف", "The Cave", "Gua", "meccan", 110},
	{19, "Maryam", "مريم", "Mary", "Maryam", "meccan", 98},
	{20, "Taha", "طه", "Ta-Ha", "Taha", "meccan", 135},
	{21, "Al-Anbya", "الأنبياء", "The Prophets", "Para Nabi", "meccan", 112},
	{22, "Al-Hajj", "الحج", "The Pilgrimage", "Haji", "medinan", 78},
	{23, "Al-Mu'minun", "المؤمنون", "The Believers", "Orang-Orang Beriman", "meccan", 118},
	{24, "An-Nur", "النور", "The Light", "Cahaya", "medinan", 64},
	{25, "Al-Furqan", "الفرقان", "The Criterion", "Pembeda", "meccan", 77},
	{26, "Ash-Shu'ara", "الشعراء", "The Poets", "Para Penyair", "meccan", 227},
	{27, "An-Naml", "النمل", "The Ant", "Semut", "meccan", 93},
	{28, "Al-Qasas", "القصص", "The Stories", "Kisah-Kisah", "meccan", 88},
	{29, "Al-'Ankabut", "العنكبوت", "The Spider", "Laba-Laba", "meccan", 69},
	{30, "Ar-Rum", "الروم", "The Romans", "Bangsa Romawi", "meccan", 60},
	{31, "Luqman", "لقمان", "Luqman", "Luqman", "meccan", 34},
	{32, "As-Sajdah", "السجدة", "The Prostration", "Sujud", "meccan", 30},
	{33, "Al-Ahzab", "الأحزاب", "The Combined Forces", "Golongan Yang Bersekutu", "medinan", 73},
	{34, "Saba", "سبإ", "Sheba", "Kaum Saba", "meccan", 54},
	{35, "Fatir", "فاطر", "Originator", "Pencipta", "meccan", 45},
	{36, "Ya-Sin", "يس", "Ya Sin", "Yasin", "meccan", 83},
	{37, "As-Saffat", "الصافات", "Those Who Set The Ranks", "Barisan-Barisan", "meccan", 182},
	{38, "Sad", "ص", "The Letter 'Saad'", "Sad", "meccan", 88},
	{39, "Az-Zumar", "الزمر", "The Troops", "Rombongan-Rombongan", "meccan", 75},
	{40, "Ghafir", "غافر", "The Forgiver", "Maha Pengampun", "meccan", 85},
	{41, "Fussilat", "فصلت", "Explained in Detail", "Yang Dijelaskan", "meccan", 54},
	{42, "Ash-Shuraa", "الشورى", "The Consultation", "Musyawarah", "meccan", 53},
	{43, "Az-Zukhruf", "الزخرف", "The Ornaments of Gold", "Perhiasan", "meccan", 89},
	{44, "Ad-Dukhan", "الدخان", "The Smoke", "Kabut", "meccan", 59},
	{45, "Al-Jathiyah", "الجاثية", "The Crouching", "Yang Berlutut", "meccan", 37},
	{46, "Al-Ahqaf", "الأحقاف", "The Wind-Curved Sandhills", "Bukit Pasir", "meccan", 35},
	{47, "Muhammad", "محمد", "Muhammad", "Muhammad", "medinan", 38},
	{48, "Al-Fath", "الفتح", "The Victory", "Kemenangan", "medinan", 29},
	{49, "Al-Hujurat", "الحجرات", "The Rooms", "Kamar-Kamar", "medinan", 18},
	{50, "Qaf", "ق", "The Letter 'Qaf'", "Qaf", "meccan", 45},
	{51, "Adh-Dhariyat", "الذاريات", "The Winnowing Winds", "Angin Yang Menerbangkan", "meccan", 60},
	{52, "At-Tur", "الطور", "The Mount", "Bukit", "meccan", 49},
	{53, "An-Najm", "النجم", "The Star", "Bintang", "meccan", 62},
	{54, "Al-Qamar", "القمر", "The Moon", "Bulan", "meccan", 55},
	{55, "Ar-Rahman", "الرحمن", "The Beneficent", "Yang Maha Pemurah", "medinan", 78},
	{56, "Al-Waqi'ah", "الواقعة", "The Inevitable", "Hari Kiamat", "meccan", 96},
	{57, "Al-Hadid", "الحديد", "The Iron", "Besi", "medinan", 29},
	{58, "Al-Mujadila", "المجادلة", "The Pleading Woman", "Wanita Yang Menggugat", "medinan", 22},
	{59, "Al-Hashr", "الحشر", "The Exile", "Pengusiran", "medinan", 24},
	{60, "Al-Mumtahanah", "الممتحنة", "She That Is to Be Examined", "Wanita Yang Diuji", "medinan", 13},
	{61, "As-Saf", "الصف", "The Ranks", "Barisan", "medinan", 14},
	{62, "Al-Jumu'ah", "الجمعة", "The Congregation, Friday", "Jumat", "medinan", 11},
	{63, "Al-Munafiqun", "المنافقون", "The Hypocrites", "Orang-Orang Munafik", "medinan", 11},
	{64, "At-Taghabun", "التغابن", "The Mutual Disillusion", "Hari Ditampakkan Kesalahan", "medinan", 18},
	{65, "At-Talaq", "الطلاق", "The Divorce", "Talak", "medinan", 12},
	{66, "At-Tahrim", "التحريم", "The Prohibition", "Pengharaman", "medinan", 12},
	{67, "Al-Mulk", "الملك", "The Sovereignty", "Kerajaan", "meccan", 30},
	{68, "Al-Qalam", "القلم", "The Pen", "Pena", "meccan", 52},
	{69, "Al-Haqqah", "الحاقة", "The Reality", "Hari Kiamat", "meccan", 52},
	{70, "Al-Ma'arij", "المعارج", "The Ascending Stairways", "Tempat-Tempat Naik", "meccan", 44},
	{71, "Nuh", "نوح", "Noah", "Nuh", "meccan", 28},
	{72, "Al-Jinn", "الجن", "The Jinn", "Jin", "meccan", 28},
	{73, "Al-Muzzammil", "المزمل", "The Enshrouded One", "Orang Yang Berselimut", "meccan", 20},
	{74, "Al-Muddaththir", "المدثر", "The Cloaked One", "Orang Yang Berkemul", "meccan", 56},
	{75, "Al-Qiyamah", "القيامة", "The Resurrection", "Hari Kiamat", "meccan", 40},
	{76, "Al-Insan", "الانسان", "The Man", "Manusia", "medinan", 31},
	{77, "Al-Mursalat", "المرسلات", "The Emissaries", "Malaikat Yang Diutus", "meccan", 50},
	{78, "An-Naba", "النبإ", "The Tidings", "Berita Besar", "meccan", 40},
	{79, "An-Nazi'at", "النازعات", "Those Who Drag Forth", "Malaikat Yang Mencabut", "meccan", 46},
	{80, "'Abasa", "عبس", "He Frowned", "Ia Bermuka Masam", "meccan", 42},
	{81, "At-Takwir", "التكوير", "The Overthrowing", "Menggulung", "meccan", 29},
	{82, "Al-Infitar", "الإنفطار", "The Cleaving", "Terbelah", "meccan", 19},
	{83, "Al-Mutaffifin", "المطففين", "The Defrauding", "Orang-Orang Curang", "meccan", 36},
	{84, "Al-Inshiqaq", "الإنشقاق", "The Sundering", "Terbelah", "meccan", 25},
	{85, "Al-Buruj", "البروج", "The Mansions of the Stars", "Gugusan Bintang", "meccan", 22},
	{86, "At-Tariq", "الطارق", "The Morning Star", "Yang Datang Di Malam Hari", "meccan", 17},
	{87, "Al-A'la", "الأعلى", "The Most High", "Yang Paling Tinggi", "meccan", 19},
	{88, "Al-Ghashiyah", "الغاشية", "The Overwhelming", "Hari Pembalasan", "meccan", 26},
	{89, "Al-Fajr", "الفجر", "The Dawn", "Fajar", "meccan", 30},
	{90, "Al-Balad", "البلد", "The City", "Negeri", "meccan", 20},
	{91, "Ash-Shams", "الشمس", "The Sun", "Matahari", "meccan", 15},
	{92, "Al-Layl", "الليل", "The Night", "Malam", "meccan", 21},
	{93, "Ad-Duhaa", "الضحى", "The Morning Hours", "Waktu Duha", "meccan", 11},
	{94, "Ash-Sharh", "الشرح", "The Relief", "Melapangkan", "meccan", 8},
	{95, "At-Tin", "التين", "The Fig", "Buah Tin", "meccan", 8},
	{96, "Al-'Alaq", "العلق", "The Clot", "Segumpal Darah", "meccan", 19},
	{97, "Al-Qadr", "القدر", "The Power", "Kemuliaan", "meccan", 5},
	{98, "Al-Bayyinah", "البينة", "The Clear Proof", "Bukti", "medinan", 8},
	{99, "Az-Zalzalah", "الزلزلة", "The Earthquake", "Kegoncangan", "medinan", 8},
	{100, "Al-'Adiyat", "العاديات", "The Courser", "Kuda Perang", "meccan", 11},
	{101, "Al-Qari'ah", "القارعة", "The Calamity", "Hari Kiamat", "meccan", 11},
	{102, "At-Takathur", "التكاثر", "The Rivalry in World Increase", "Bermegah-Megahan", "meccan", 8},
	{103, "Al-'Asr", "العصر", "The Declining Day", "Masa", "meccan", 3},
	{104, "Al-Humazah", "الهمزة", "The Traducer", "Pengumpat", "meccan", 9},
	{105, "Al-Fil", "الفيل", "The Elephant", "Gajah", "meccan", 5},
	{106, "Quraysh", "قريش", "Quraysh", "Suku Quraisy", "meccan", 4},
	{107, "Al-Ma'un", "الماعون", "The Small Kindnesses", "Barang-Barang Yang Berguna", "meccan", 7},
	{108, "Al-Kawthar", "الكوثر", "The Abundance", "Nikmat Yang Banyak", "meccan", 3},
	{109, "Al-Kafirun", "الكافرون", "The Disbelievers", "Orang-Orang Kafir", "meccan", 6},
	{110, "An-Nasr", "النصر", "The Divine Support", "Pertolongan", "medinan", 3},
	{111, "Al-Masad", "المسد", "The Palm Fiber", "Gejolak Api", "meccan", 5},
	{112, "Al-Ikhlas", "الإخلاص", "The Sincerity", "Ikhlas", "meccan", 4},
	{113, "Al-Falaq", "الفلق", "The Daybreak", "Waktu Subuh", "meccan", 5},
	{114, "An-Nas", "الناس", "The Mankind", "Manusia", "meccan", 6},
}
