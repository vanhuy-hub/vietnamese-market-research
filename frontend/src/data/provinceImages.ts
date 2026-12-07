/**
 * Catalog ảnh trình bày theo tên địa phương, không phải dữ liệu nghiệp vụ.
 * Ảnh boundary 34 dùng bộ bản đồ của VNLawFirm; các tỉnh chỉ có trong boundary
 * 63 dùng thumbnail phong cảnh từ Wikimedia Commons. Ảnh Việt Nam là fallback.
 */
import { slugifyVietnamese } from '../utils/geographyPath'

export interface ProvinceVisual {
  url: string
  sourceLabel: string
  sourceURL: string
}

export const VIETNAM_HERO_IMAGE =
  'https://vnlawfirm.vn/wp-content/uploads/2026/09/viet-nam-cua-toi_vnlawfirm.webp'

const VNLAWFIRM_IMAGE_ROOT =
  'https://vnlawfirm.vn/wp-content/uploads/2026/09'
const VNLAWFIRM_DIRECTORY = 'https://vnlawfirm.vn/tra-cuu-34-tinh-tp/'

const currentProvinceSlugs = new Set([
  'an-giang',
  'bac-ninh',
  'ca-mau',
  'can-tho',
  'cao-bang',
  'da-nang',
  'dak-lak',
  'dien-bien',
  'dong-nai',
  'dong-thap',
  'gia-lai',
  'ha-noi',
  'ha-tinh',
  'hai-phong',
  'ho-chi-minh',
  'hue',
  'hung-yen',
  'khanh-hoa',
  'lai-chau',
  'lam-dong',
  'lang-son',
  'lao-cai',
  'nghe-an',
  'ninh-binh',
  'phu-tho',
  'quang-ngai',
  'quang-ninh',
  'quang-tri',
  'son-la',
  'tay-ninh',
  'thai-nguyen',
  'thanh-hoa',
  'tuyen-quang',
  'vinh-long',
])

const legacyProvinceImages: Record<string, string> = {
  'bac-giang':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/0/04/%C4%90%C6%B0%E1%BB%9Dng_ph%E1%BB%91_th%C3%A0nh_ph%E1%BB%91_B%E1%BA%AFc_Giang.jpg/640px-%C4%90%C6%B0%E1%BB%9Dng_ph%E1%BB%91_th%C3%A0nh_ph%E1%BB%91_B%E1%BA%AFc_Giang.jpg',
  'bac-lieu':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/4/47/B%E1%BA%A1c_Li%C3%AAu_windpower_farm.jpg/640px-B%E1%BA%A1c_Li%C3%AAu_windpower_farm.jpg',
  'ba-ria-vung-tau':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/e/e2/Bi%E1%BB%83n_%E1%BB%9F_H%E1%BB%93_C%C3%B3c.jpg/640px-Bi%E1%BB%83n_%E1%BB%9F_H%E1%BB%93_C%C3%B3c.jpg',
  'ben-tre':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/2/2e/CaiMonVillage.jpg/640px-CaiMonVillage.jpg',
  'binh-dinh':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/6/69/Th%C3%A0nh_ph%E1%BB%91_Quy_Nh%C6%A1n.jpg/640px-Th%C3%A0nh_ph%E1%BB%91_Quy_Nh%C6%A1n.jpg',
  'binh-duong':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/8/8b/Binh_Duong_Collage.jpg/640px-Binh_Duong_Collage.jpg',
  'binh-phuoc':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/1/11/B%C3%ACnh_Ph%C6%B0%E1%BB%9Bc_landscape.jpg/640px-B%C3%ACnh_Ph%C6%B0%E1%BB%9Bc_landscape.jpg',
  'binh-thuan':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/6/6f/L%C3%A0ng_ch%C3%A0i_%E1%BB%9F_M%C5%A9i_N%C3%A9%2C_Phan_Thi%E1%BA%BFt%2C_B%C3%ACnh_Thu%E1%BA%ADn.JPG/640px-L%C3%A0ng_ch%C3%A0i_%E1%BB%9F_M%C5%A9i_N%C3%A9%2C_Phan_Thi%E1%BA%BFt%2C_B%C3%ACnh_Thu%E1%BA%ADn.JPG',
  'dak-nong':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/a/a5/Draysap01.JPG/640px-Draysap01.JPG',
  'ha-nam':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/b/b7/Trung_t%C3%A2m_TP.Ph%E1%BB%A7_L%C3%BD%2C_H%C3%A0_Nam.JPG/640px-Trung_t%C3%A2m_TP.Ph%E1%BB%A7_L%C3%BD%2C_H%C3%A0_Nam.JPG',
  'hai-duong':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/6/6e/V%C6%B0%E1%BB%9Dn_v%E1%BA%A3i_thi%E1%BB%81u_Thanh_H%C3%A0.jpeg/640px-V%C6%B0%E1%BB%9Dn_v%E1%BA%A3i_thi%E1%BB%81u_Thanh_H%C3%A0.jpeg',
  'hau-giang':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/2/24/Th%C3%A1p_%C4%90%E1%BB%93ng_H%E1%BB%93_%E1%BB%9F_V%E1%BB%8B_Thanh.jpg/640px-Th%C3%A1p_%C4%90%E1%BB%93ng_H%E1%BB%93_%E1%BB%9F_V%E1%BB%8B_Thanh.jpg',
  'hoa-binh':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/1/1f/Thac_bac_Long_Cung.jpg/640px-Thac_bac_Long_Cung.jpg',
  'kien-giang':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/0/06/Ca_ba_hon.jpg/640px-Ca_ba_hon.jpg',
  'kon-tum':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/c/c6/Nh%C3%A0_r%C3%B4ng_Kon_Klor_Kon_Tum.png/640px-Nh%C3%A0_r%C3%B4ng_Kon_Klor_Kon_Tum.png',
  'long-an':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/f/fb/Th%C3%A0nh_ph%E1%BB%91_T%C3%A2n_An.jpg/640px-Th%C3%A0nh_ph%E1%BB%91_T%C3%A2n_An.jpg',
  'nam-dinh':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/5/5f/C%E1%BB%95ng_ch%C3%A0o_Nam_%C4%90%E1%BB%8Bnh_%28Nam_Dinh_City_Gate%2C_Vietnam%29.jpg/640px-C%E1%BB%95ng_ch%C3%A0o_Nam_%C4%90%E1%BB%8Bnh_%28Nam_Dinh_City_Gate%2C_Vietnam%29.jpg',
  'ninh-thuan':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/4/4f/Po_Klong_Garai.jpg/640px-Po_Klong_Garai.jpg',
  'phu-yen':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/7/7f/Mui_Dien.jpg/640px-Mui_Dien.jpg',
  'quang-binh':
    'https://upload.wikimedia.org/wikipedia/commons/thumb/a/a4/Phongnhakebang7.jpg/640px-Phongnhakebang7.jpg',
  'quang-nam':
    'https://upload.wikimedia.org/wikipedia/commons/3/31/Hoi_Yen_QNam_Landscape.jpg',
  'soc-trang': `${VNLAWFIRM_IMAGE_ROOT}/can-tho.avif`,
  'thai-binh':
    'https://upload.wikimedia.org/wikipedia/commons/3/3d/Canh_dong_lua_Thai_Binh.jpg',
  'tien-giang': `${VNLAWFIRM_IMAGE_ROOT}/dong-thap.avif`,
  'tra-vinh':
    'https://upload.wikimedia.org/wikipedia/commons/0/0e/Ch%C3%B9a_%C3%82ng.jpg',
  'vinh-phuc':
    'https://cdn1z.reatimes.vn/652356615132086272/2024/2/26/tam-dao-vinh-phuc-1708938603463464851215.jpg',
  'yen-bai':
    'https://upload.wikimedia.org/wikipedia/commons/6/6e/Ch%E1%BA%BF_Cu_Nha%2C_M%C3%B9_Cang_Ch%E1%BA%A3i%2C_Y%C3%AAn_B%C3%A1i%2C_Vietnam_-_panoramio_%281%29.jpg',
}

export const fallbackProvinceVisual: ProvinceVisual = {
  url: VIETNAM_HERO_IMAGE,
  sourceLabel: 'VNLawFirm.vn',
  sourceURL: VNLAWFIRM_DIRECTORY,
}

export function provinceVisual(provinceName: string): ProvinceVisual {
  const slug = slugifyVietnamese(provinceName)
  const legacyImage = legacyProvinceImages[slug]

  if (legacyImage) {
    return {
      url: legacyImage,
      sourceLabel: legacyImage.includes('vnlawfirm.vn')
        ? 'VNLawFirm.vn'
        : 'Wikimedia Commons',
      sourceURL: legacyImage.includes('vnlawfirm.vn')
        ? VNLAWFIRM_DIRECTORY
        : 'https://commons.wikimedia.org/',
    }
  }

  if (currentProvinceSlugs.has(slug)) {
    return {
      url: `${VNLAWFIRM_IMAGE_ROOT}/${slug}.avif`,
      sourceLabel: 'VNLawFirm.vn',
      sourceURL: `${VNLAWFIRM_DIRECTORY}${slug}/`,
    }
  }

  return fallbackProvinceVisual
}
