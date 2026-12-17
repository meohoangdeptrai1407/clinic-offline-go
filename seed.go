package main

type SeedLocation struct {
	Name     string
	Category string
}

// Exact 104 pre-2025 locations: 63 provinces/municipalities + 11 Dong Nai districts/cities + 30 Bien Hoa wards
var defaultLocations = []SeedLocation{
	// 63 tinh thanh cu truoc 2025
	{"Tỉnh An Giang", "province"},
	{"Tỉnh Bà rịa Vũng Tàu", "province"},
	{"Tỉnh Bạc Liêu", "province"},
	{"Tỉnh Bắc Giang", "province"},
	{"Tỉnh Bắc Kạn", "province"},
	{"Tỉnh Bắc Ninh", "province"},
	{"Tỉnh Bến Tre", "province"},
	{"Tỉnh Bình Dương", "province"},
	{"Tỉnh Bình Định", "province"},
	{"Tỉnh Bình Phước", "province"},
	{"Tỉnh Bình Thuận", "province"},
	{"Tỉnh Cà Mau", "province"},
	{"Tỉnh Cao Bằng", "province"},
	{"TP Cần Thơ", "province"},
	{"TP Đà Nẵng", "province"},
	{"Tỉnh Đắk Lắk", "province"},
	{"Tỉnh Đắk Nông", "province"},
	{"Tỉnh Điện Biên", "province"},
	{"Tỉnh Đồng Nai", "province"},
	{"Tỉnh Đồng Tháp", "province"},
	{"Tỉnh Gia Lai", "province"},
	{"Tỉnh Hà Giang", "province"},
	{"Tỉnh Hà Nam", "province"},
	{"TP Hà Nội", "province"},
	{"Tỉnh Hà Tĩnh", "province"},
	{"Tỉnh Hải Dương", "province"},
	{"TP Hải Phòng", "province"},
	{"Tỉnh Hậu Giang", "province"},
	{"Tỉnh Hòa Bình", "province"},
	{"Tỉnh Hưng Yên", "province"},
	{"Tỉnh Khánh Hòa", "province"},
	{"Tỉnh Kiên Giang", "province"},
	{"Tỉnh Kon Tum", "province"},
	{"Tỉnh Lai Châu", "province"},
	{"Tỉnh Lạng Sơn", "province"},
	{"Tỉnh Lào Cai", "province"},
	{"Tỉnh Lâm Đồng", "province"},
	{"Tỉnh Long An", "province"},
	{"Tỉnh Nam Định", "province"},
	{"Tỉnh Nghệ An", "province"},
	{"Tỉnh Ninh Bình", "province"},
	{"Tỉnh Ninh Thuận", "province"},
	{"Tỉnh Phú Thọ", "province"},
	{"Tỉnh Phú Yên", "province"},
	{"Tỉnh Quảng Bình", "province"},
	{"Tỉnh Quảng Nam", "province"},
	{"Tỉnh Quảng Ngãi", "province"},
	{"Tỉnh Quảng Ninh", "province"},
	{"Tỉnh Quảng Trị", "province"},
	{"Tỉnh Sóc Trăng", "province"},
	{"Tỉnh Sơn La", "province"},
	{"Tỉnh Tây Ninh", "province"},
	{"Tỉnh Thái Bình", "province"},
	{"Tỉnh Thái Nguyên", "province"},
	{"Tỉnh Thanh Hóa", "province"},
	{"Tỉnh Thừa Thiên Huế", "province"},
	{"Tỉnh Tiền Giang", "province"},
	{"TP Hồ Chí Minh", "province"},
	{"Tỉnh Trà Vinh", "province"},
	{"Tỉnh Tuyên Quang", "province"},
	{"Tỉnh Vĩnh Long", "province"},
	{"Tỉnh Vĩnh Phúc", "province"},
	{"Tỉnh Yên Bái", "province"},
	// 11 thanh pho / huyen tinh Dong Nai truoc 2025
	{"thành phố Biên Hòa", "dong_nai_district"},
	{"thành phố Long Khánh", "dong_nai_district"},
	{"huyện Cẩm Mỹ", "dong_nai_district"},
	{"huyện Định Quán", "dong_nai_district"},
	{"huyện Long Thành", "dong_nai_district"},
	{"huyện Nhơn Trạch", "dong_nai_district"},
	{"huyện Tân Phú", "dong_nai_district"},
	{"huyện Thống Nhất", "dong_nai_district"},
	{"huyện Trảng Bom", "dong_nai_district"},
	{"huyện Vĩnh Cửu", "dong_nai_district"},
	{"huyện Xuân Lộc", "dong_nai_district"},
	// 30 phuong cu thanh pho Bien Hoa truoc 2025
	{"phường An Bình", "bien_hoa_ward"},
	{"phường An Hòa", "bien_hoa_ward"},
	{"phường Bình Đa", "bien_hoa_ward"},
	{"phường Bửu Hòa", "bien_hoa_ward"},
	{"phường Bửu Long", "bien_hoa_ward"},
	{"phường Hiệp Hòa", "bien_hoa_ward"},
	{"phường Hóa An", "bien_hoa_ward"},
	{"phường Hòa Bình", "bien_hoa_ward"},
	{"phường Hố Nai", "bien_hoa_ward"},
	{"phường Long Bình Tân", "bien_hoa_ward"},
	{"phường Long Bình", "bien_hoa_ward"},
	{"phường Long Hưng", "bien_hoa_ward"},
	{"phường Phước Tân", "bien_hoa_ward"},
	{"phường Quang Vinh", "bien_hoa_ward"},
	{"phường Quyết Thắng", "bien_hoa_ward"},
	{"phường Tam Hiệp", "bien_hoa_ward"},
	{"phường Tam Hòa", "bien_hoa_ward"},
	{"phường Tam Phước", "bien_hoa_ward"},
	{"phường Tân Biên", "bien_hoa_ward"},
	{"phường Tân Hạnh", "bien_hoa_ward"},
	{"phường Tân Hiệp", "bien_hoa_ward"},
	{"phường Tân Hòa", "bien_hoa_ward"},
	{"phường Tân Mai", "bien_hoa_ward"},
	{"phường Tân Phong", "bien_hoa_ward"},
	{"phường Tân Tiến", "bien_hoa_ward"},
	{"phường Tân Vạn", "bien_hoa_ward"},
	{"phường Thanh Bình", "bien_hoa_ward"},
	{"phường Thống Nhất", "bien_hoa_ward"},
	{"phường Trảng Dài", "bien_hoa_ward"},
	{"phường Trung Dũng", "bien_hoa_ward"},
}

// 43 standardized medicines (deduplicated & double-spaces cleaned)
var defaultMedicines = []string{
	"Thyrozol 5 mg (viên)",
	"Thyrozol 10 mg (viên)",
	"Levothyro 50 mg (viên)",
	"Levothyro 100 mg (viên)",
	"Cefalexin (viên)",
	"Meloxicam (viên)",
	"Prednisolon (viên)",
	"Tavanic (viên)",
	"Methionin (viên)",
	"Nolvadex 10 mg (viên)",
	"Nolvadex 20 mg (viên)",
	"Augmentin 625 mg (viên)",
	"Augmentin 1 g (viên)",
	"Augmentin 250 mg (gói)",
	"Effralgan (viên sủi)",
	"Effralgan Codein (viên sủi)",
	"Nexium (viên)",
	"Zyrtec (viên)",
	"Amlodipine 5 mg (viên)",
	"Felodipine 5 mg (viên)",
	"Mimosa (viên)",
	"Daflon 500 mg (viên)",
	"Magnesi B6 (viên)",
	"Fucodan (viên)",
	"Lacclean gold (gói)",
	"Ultracet (viên)",
	"Neocodein (viên)",
	"Hiruscar (tuýp)",
	"Phospholugel (gói)",
	"Duphalac (gói)",
	"Medrol 4 mg (viên)",
	"Medrol 8 mg (viên)",
	"Medrol 16 mg (viên)",
	"Panadol (viên)",
	"Gạc",
	"Povidine (chai)",
	"Urgo lụa (cuộn)",
	"Urgo derm (cuộn)",
	"Băng cá nhân",
	"Băng thun (2 móc)",
	"Băng thun (3 móc)",
	"Berocca (viên sủi)",
	"UpSac (viên sủi)",
}

type ComboItem struct {
	MedicineName string `json:"medicine_name"`
	Quantity     int64  `json:"quantity"`
}

type SeedCombo struct {
	Name      string
	SortOrder int
	Items     []ComboItem
}

// Top 13 real-world combos mined from 3,546 clinic visits (covering ~84% of all prescriptions)
var defaultDrugCombos = []SeedCombo{
	{
		Name:      "Cefa 15 + Melo 10 + Pred 10",
		SortOrder: 1,
		Items: []ComboItem{
			{"Cefalexin (viên)", 15},
			{"Meloxicam (viên)", 10},
			{"Prednisolon (viên)", 10},
		},
	},
	{
		Name:      "Levo 50 (30) + Methi (30)",
		SortOrder: 2,
		Items: []ComboItem{
			{"Levothyro 50 mg (viên)", 30},
			{"Methionin (viên)", 30},
		},
	},
	{
		Name:      "Levo 100 (60) + Methi (60)",
		SortOrder: 3,
		Items: []ComboItem{
			{"Levothyro 100 mg (viên)", 60},
			{"Methionin (viên)", 60},
		},
	},
	{
		Name:      "Levo 100 (90) + Methi (90)",
		SortOrder: 4,
		Items: []ComboItem{
			{"Levothyro 100 mg (viên)", 90},
			{"Methionin (viên)", 90},
		},
	},
	{
		Name:      "Nolvadex 10 (30) + Methi (30)",
		SortOrder: 5,
		Items: []ComboItem{
			{"Nolvadex 10 mg (viên)", 30},
			{"Methionin (viên)", 30},
		},
	},
	{
		Name:      "Levo 100 (30) + Methi (30)",
		SortOrder: 6,
		Items: []ComboItem{
			{"Levothyro 100 mg (viên)", 30},
			{"Methionin (viên)", 30},
		},
	},
	{
		Name:      "Levo 50 (60) + Methi (60)",
		SortOrder: 7,
		Items: []ComboItem{
			{"Levothyro 50 mg (viên)", 60},
			{"Methionin (viên)", 60},
		},
	},
	{
		Name:      "Nolvadex 20 (90) + Methi (90)",
		SortOrder: 8,
		Items: []ComboItem{
			{"Nolvadex 20 mg (viên)", 90},
			{"Methionin (viên)", 90},
		},
	},
	{
		Name:      "Nolvadex 20 (30) + Methi (30)",
		SortOrder: 9,
		Items: []ComboItem{
			{"Nolvadex 20 mg (viên)", 30},
			{"Methionin (viên)", 30},
		},
	},
	{
		Name:      "Thyrozol 10 (60) + Methi (30)",
		SortOrder: 10,
		Items: []ComboItem{
			{"Thyrozol 10 mg (viên)", 60},
			{"Methionin (viên)", 30},
		},
	},
	{
		Name:      "Cefa 15 + Melo 10 + Pred 10 + Effralgan 6",
		SortOrder: 11,
		Items: []ComboItem{
			{"Cefalexin (viên)", 15},
			{"Meloxicam (viên)", 10},
			{"Prednisolon (viên)", 10},
			{"Effralgan (viên sủi)", 6},
		},
	},
	{
		Name:      "Melo 10 + Pred 10",
		SortOrder: 12,
		Items: []ComboItem{
			{"Meloxicam (viên)", 10},
			{"Prednisolon (viên)", 10},
		},
	},
	{
		Name:      "Men 1 + Tảo 1",
		SortOrder: 13,
		Items: []ComboItem{
			{"Men", 1},
			{"Tảo", 1},
		},
	},
}

type SeedSymptomKeyword struct {
	Kind      string
	Label     string
	Category  string
	SortOrder int
}

var defaultSymptomKeywords = []SeedSymptomKeyword{
	// 13 Phương pháp phổ biến nhất từ 3.546 lượt khám
	{"method", "thay băng", "method", 1},
	{"method", "lấy thuốc", "method", 2},
	{"method", "mổ", "method", 3},
	{"method", "cắt chỉ", "method", 4},
	{"method", "FNA", "method", 5},
	{"method", "lấy KQ FNA", "method", 6},
	{"method", "gởi GPB", "method", 7},
	{"method", "lấy KQ GPB", "method", 8},
	{"method", "lấy KQ HMMD", "method", 9},
	{"method", "hút dịch", "method", 10},
	{"method", "sau mổ", "method", 11},
	{"method", "siêu âm", "method", 12},
	{"method", "tư vấn mổ BV", "method", 13},
	// Nhóm K (Ung thư)
	{"organ", "K vú", "k", 1},
	{"organ", "K phổi", "k", 2},
	{"organ", "K tuyến giáp", "k", 3},
	{"organ", "K tử cung", "k", 4},
	{"organ", "K trực tràng", "k", 5},
	{"organ", "K đại tràng", "k", 6},
	{"organ", "K buồng trứng", "k", 7},
	{"organ", "K gan", "k", 8},
	{"organ", "K dạ dày", "k", 9},
	// Nhóm Tuyến giáp / Cổ / Hạch
	{"organ", "tuyến giáp", "neck", 20},
	{"organ", "bướu cổ", "neck", 21},
	{"organ", "cường giáp", "neck", 22},
	{"organ", "suy giáp", "neck", 23},
	{"organ", "hạch cổ", "neck", 24},
	{"organ", "u hạch nách", "neck", 25},
	{"organ", "u cổ", "neck", 26},
	{"organ", "sau gáy", "neck", 27},
	{"organ", "tuyến mang tai", "neck", 28},
	// Nhóm U / Bộ phận thường gặp
	{"organ", "u vú", "organ", 40},
	{"organ", "vú", "organ", 41},
	{"organ", "u nách", "organ", 42},
	{"organ", "u lưng", "organ", 43},
	{"organ", "u tay", "organ", 44},
	{"organ", "ngón tay", "organ", 45},
	{"organ", "u chân", "organ", 46},
	{"organ", "u mông", "organ", 47},
	{"organ", "u mặt", "organ", 48},
	{"organ", "u đầu", "organ", 49},
	{"organ", "u môi bé", "organ", 50},
	{"organ", "u đùi", "organ", 51},
	{"organ", "ngực", "organ", 52},
	{"organ", "lưỡi", "organ", 53},
	{"organ", "rốn", "organ", 54},
	{"organ", "nhọt", "organ", 55},
}
