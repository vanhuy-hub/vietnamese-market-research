// Chuyển tên không dấu trong GeoJSON thành mã hành chính chuẩn.
// Xác định tên tiếng Việt và loại province/municipality.
// Không nối theo tên gần đúng để tránh mapping sai
package main

type provinceCatalogEntry struct {
	Code      string
	Name      string
	FullName  string
	AdminType string
}

var legacyProvinceCatalog = map[string]provinceCatalogEntry{
	"An Giang": {
		Code: "89", Name: "An Giang",
		FullName: "Tỉnh An Giang", AdminType: "province",
	},
	"Ba Ria - Vung Tau": {
		Code: "77", Name: "Bà Rịa - Vũng Tàu",
		FullName: "Tỉnh Bà Rịa - Vũng Tàu", AdminType: "province",
	},
	"Bac Giang": {
		Code: "24", Name: "Bắc Giang",
		FullName: "Tỉnh Bắc Giang", AdminType: "province",
	},
	"Bac Kan": {
		Code: "06", Name: "Bắc Kạn",
		FullName: "Tỉnh Bắc Kạn", AdminType: "province",
	},
	"Bac Lieu": {
		Code: "95", Name: "Bạc Liêu",
		FullName: "Tỉnh Bạc Liêu", AdminType: "province",
	},
	"Bac Ninh": {
		Code: "27", Name: "Bắc Ninh",
		FullName: "Tỉnh Bắc Ninh", AdminType: "province",
	},
	"Ben Tre": {
		Code: "83", Name: "Bến Tre",
		FullName: "Tỉnh Bến Tre", AdminType: "province",
	},
	"Binh Dinh": {
		Code: "52", Name: "Bình Định",
		FullName: "Tỉnh Bình Định", AdminType: "province",
	},
	"Binh Duong": {
		Code: "74", Name: "Bình Dương",
		FullName: "Tỉnh Bình Dương", AdminType: "province",
	},
	"Binh Phuoc": {
		Code: "70", Name: "Bình Phước",
		FullName: "Tỉnh Bình Phước", AdminType: "province",
	},
	"Binh Thuan": {
		Code: "60", Name: "Bình Thuận",
		FullName: "Tỉnh Bình Thuận", AdminType: "province",
	},
	"Ca Mau": {
		Code: "96", Name: "Cà Mau",
		FullName: "Tỉnh Cà Mau", AdminType: "province",
	},
	"Can Tho city": {
		Code: "92", Name: "Cần Thơ",
		FullName: "Thành phố Cần Thơ", AdminType: "municipality",
	},
	"Cao Bang": {
		Code: "04", Name: "Cao Bằng",
		FullName: "Tỉnh Cao Bằng", AdminType: "province",
	},
	"Da Nang city": {
		Code: "48", Name: "Đà Nẵng",
		FullName: "Thành phố Đà Nẵng", AdminType: "municipality",
	},
	"Dak Lak": {
		Code: "66", Name: "Đắk Lắk",
		FullName: "Tỉnh Đắk Lắk", AdminType: "province",
	},
	"Dak Nong": {
		Code: "67", Name: "Đắk Nông",
		FullName: "Tỉnh Đắk Nông", AdminType: "province",
	},
	"Dien Bien": {
		Code: "11", Name: "Điện Biên",
		FullName: "Tỉnh Điện Biên", AdminType: "province",
	},
	"Dong Nai": {
		Code: "75", Name: "Đồng Nai",
		FullName: "Tỉnh Đồng Nai", AdminType: "province",
	},
	"Dong Thap": {
		Code: "87", Name: "Đồng Tháp",
		FullName: "Tỉnh Đồng Tháp", AdminType: "province",
	},
	"Gia Lai": {
		Code: "64", Name: "Gia Lai",
		FullName: "Tỉnh Gia Lai", AdminType: "province",
	},
	"Ha Giang": {
		Code: "02", Name: "Hà Giang",
		FullName: "Tỉnh Hà Giang", AdminType: "province",
	},
	"Ha Nam": {
		Code: "35", Name: "Hà Nam",
		FullName: "Tỉnh Hà Nam", AdminType: "province",
	},
	"Ha Noi city": {
		Code: "01", Name: "Hà Nội",
		FullName: "Thành phố Hà Nội", AdminType: "municipality",
	},
	"Ha Tinh": {
		Code: "42", Name: "Hà Tĩnh",
		FullName: "Tỉnh Hà Tĩnh", AdminType: "province",
	},
	"Hai Duong": {
		Code: "30", Name: "Hải Dương",
		FullName: "Tỉnh Hải Dương", AdminType: "province",
	},
	"Hai Phong city": {
		Code: "31", Name: "Hải Phòng",
		FullName: "Thành phố Hải Phòng", AdminType: "municipality",
	},
	"Hau Giang": {
		Code: "93", Name: "Hậu Giang",
		FullName: "Tỉnh Hậu Giang", AdminType: "province",
	},
	"Ho Chi Minh city": {
		Code: "79", Name: "Hồ Chí Minh",
		FullName: "Thành phố Hồ Chí Minh", AdminType: "municipality",
	},
	"Hoa Binh": {
		Code: "17", Name: "Hòa Bình",
		FullName: "Tỉnh Hòa Bình", AdminType: "province",
	},
	"Hung Yen": {
		Code: "33", Name: "Hưng Yên",
		FullName: "Tỉnh Hưng Yên", AdminType: "province",
	},
	"Khanh Hoa": {
		Code: "56", Name: "Khánh Hòa",
		FullName: "Tỉnh Khánh Hòa", AdminType: "province",
	},
	"Kien Giang": {
		Code: "91", Name: "Kiên Giang",
		FullName: "Tỉnh Kiên Giang", AdminType: "province",
	},
	"Kon Tum": {
		Code: "62", Name: "Kon Tum",
		FullName: "Tỉnh Kon Tum", AdminType: "province",
	},
	"Lai Chau": {
		Code: "12", Name: "Lai Châu",
		FullName: "Tỉnh Lai Châu", AdminType: "province",
	},
	"Lam Dong": {
		Code: "68", Name: "Lâm Đồng",
		FullName: "Tỉnh Lâm Đồng", AdminType: "province",
	},
	"Lang Son": {
		Code: "20", Name: "Lạng Sơn",
		FullName: "Tỉnh Lạng Sơn", AdminType: "province",
	},
	"Lao Cai": {
		Code: "10", Name: "Lào Cai",
		FullName: "Tỉnh Lào Cai", AdminType: "province",
	},
	"Long An": {
		Code: "80", Name: "Long An",
		FullName: "Tỉnh Long An", AdminType: "province",
	},
	"Nam Dinh": {
		Code: "36", Name: "Nam Định",
		FullName: "Tỉnh Nam Định", AdminType: "province",
	},
	"Nghe An": {
		Code: "40", Name: "Nghệ An",
		FullName: "Tỉnh Nghệ An", AdminType: "province",
	},
	"Ninh Binh": {
		Code: "37", Name: "Ninh Bình",
		FullName: "Tỉnh Ninh Bình", AdminType: "province",
	},
	"Ninh Thuan": {
		Code: "58", Name: "Ninh Thuận",
		FullName: "Tỉnh Ninh Thuận", AdminType: "province",
	},
	"Phu Tho": {
		Code: "25", Name: "Phú Thọ",
		FullName: "Tỉnh Phú Thọ", AdminType: "province",
	},
	"Phu Yen": {
		Code: "54", Name: "Phú Yên",
		FullName: "Tỉnh Phú Yên", AdminType: "province",
	},
	"Quang Binh": {
		Code: "44", Name: "Quảng Bình",
		FullName: "Tỉnh Quảng Bình", AdminType: "province",
	},
	"Quang Nam": {
		Code: "49", Name: "Quảng Nam",
		FullName: "Tỉnh Quảng Nam", AdminType: "province",
	},
	"Quang Ngai": {
		Code: "51", Name: "Quảng Ngãi",
		FullName: "Tỉnh Quảng Ngãi", AdminType: "province",
	},
	"Quang Ninh": {
		Code: "22", Name: "Quảng Ninh",
		FullName: "Tỉnh Quảng Ninh", AdminType: "province",
	},
	"Quang Tri": {
		Code: "45", Name: "Quảng Trị",
		FullName: "Tỉnh Quảng Trị", AdminType: "province",
	},
	"Soc Trang": {
		Code: "94", Name: "Sóc Trăng",
		FullName: "Tỉnh Sóc Trăng", AdminType: "province",
	},
	"Son La": {
		Code: "14", Name: "Sơn La",
		FullName: "Tỉnh Sơn La", AdminType: "province",
	},
	"Tay Ninh": {
		Code: "72", Name: "Tây Ninh",
		FullName: "Tỉnh Tây Ninh", AdminType: "province",
	},
	"Thai Binh": {
		Code: "34", Name: "Thái Bình",
		FullName: "Tỉnh Thái Bình", AdminType: "province",
	},
	"Thai Nguyen": {
		Code: "19", Name: "Thái Nguyên",
		FullName: "Tỉnh Thái Nguyên", AdminType: "province",
	},
	"Thanh Hoa": {
		Code: "38", Name: "Thanh Hóa",
		FullName: "Tỉnh Thanh Hóa", AdminType: "province",
	},
	"Thua Thien - Hue": {
		Code: "46", Name: "Thừa Thiên Huế",
		FullName: "Tỉnh Thừa Thiên Huế", AdminType: "province",
	},
	"Tien Giang": {
		Code: "82", Name: "Tiền Giang",
		FullName: "Tỉnh Tiền Giang", AdminType: "province",
	},
	"Tra Vinh": {
		Code: "84", Name: "Trà Vinh",
		FullName: "Tỉnh Trà Vinh", AdminType: "province",
	},
	"Tuyen Quang": {
		Code: "08", Name: "Tuyên Quang",
		FullName: "Tỉnh Tuyên Quang", AdminType: "province",
	},
	"Vinh Long": {
		Code: "86", Name: "Vĩnh Long",
		FullName: "Tỉnh Vĩnh Long", AdminType: "province",
	},
	"Vinh Phuc": {
		Code: "26", Name: "Vĩnh Phúc",
		FullName: "Tỉnh Vĩnh Phúc", AdminType: "province",
	},
	"Yen Bai": {
		Code: "15", Name: "Yên Bái",
		FullName: "Tỉnh Yên Bái", AdminType: "province",
	},
}
