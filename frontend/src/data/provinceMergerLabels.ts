/** Province merger labels for the reviewed 2025 boundary snapshot.
 * Derived from backend/config/admin_area_crosswalks.json, v1.
 * Source: National Assembly Resolution 202/2025/QH15.
 * Keep in sync with that reviewed crosswalk if it is revised.
 */
const sourcesByCode: Readonly<Record<string, readonly string[]>> = {
  "08": ["Hà Giang", "Tuyên Quang (cũ)"],
  "15": ["Lào Cai (cũ)", "Yên Bái"],
  "19": ["Bắc Kạn", "Thái Nguyên (cũ)"],
  "24": ["Bắc Giang", "Bắc Ninh (cũ)"],
  "25": ["Hòa Bình", "Phú Thọ (cũ)", "Vĩnh Phúc"],
  "31": ["Hải Dương", "Hải Phòng (cũ)"],
  "33": ["Hưng Yên (cũ)", "Thái Bình"],
  "37": ["Hà Nam", "Nam Định", "Ninh Bình (cũ)"],
  "44": ["Quảng Bình", "Quảng Trị (cũ)"],
  "48": ["Đà Nẵng (cũ)", "Quảng Nam"],
  "51": ["Quảng Ngãi (cũ)", "Kon Tum"],
  "52": ["Bình Định", "Gia Lai (cũ)"],
  "56": ["Khánh Hòa (cũ)", "Ninh Thuận"],
  "66": ["Phú Yên", "Đắk Lắk (cũ)"],
  "68": ["Bình Thuận", "Đắk Nông", "Lâm Đồng (cũ)"],
  "75": ["Bình Phước", "Đồng Nai (cũ)"],
  "79": ["Bình Dương", "Bà Rịa - Vũng Tàu", "Hồ Chí Minh (cũ)"],
  "80": ["Tây Ninh (cũ)", "Long An"],
  "82": ["Tiền Giang", "Đồng Tháp (cũ)"],
  "86": ["Bến Tre", "Trà Vinh", "Vĩnh Long (cũ)"],
  "91": ["An Giang (cũ)", "Kiên Giang"],
  "92": ["Cần Thơ (cũ)", "Hậu Giang", "Sóc Trăng"],
  "96": ["Bạc Liêu", "Cà Mau (cũ)"],
}

export const PROVINCE_MERGER_SOURCE = "https://vanban.chinhphu.vn/?classid=1&docid=213930&orggroupid=1&pageid=27160"

export function provinceMergerSources(boundaryCode: string, provinceCode: string): readonly string[] {
  if (boundaryCode !== "vn_admin_2025_34") return []
  return sourcesByCode[provinceCode] ?? []
}
