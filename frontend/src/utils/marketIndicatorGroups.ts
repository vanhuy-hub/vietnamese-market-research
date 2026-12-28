/**
 * Phân loại KPI hồ sơ địa phương thành nhóm nội dung phục vụ giao diện.
 *
 * Input: danh sách AreaIndicatorItem từ API overview.
 * Output: nhóm lớn và nhóm con theo thứ tự trình bày cố định.
 * Logic lõi: domain là nguồn phân loại chính; code được dùng để đưa các score
 * decision_support về đúng nghiệp vụ và tách diện tích sang tài nguyên.
 * Không làm thay đổi số liệu, thứ tự trong từng nhóm vẫn theo API trả về.
 */
import type { AreaIndicatorItem } from '../types/market'

export type MarketIndicatorGroupKey =
  | 'population'
  | 'economy'
  | 'climate'
  | 'natural-resources'
  | 'other'

interface MarketIndicatorSubgroupDefinition {
  key: string
  title: string
  description: string
  iconCode: string
  iconDomain: string
}

interface MarketIndicatorGroupDefinition {
  key: MarketIndicatorGroupKey
  title: string
  shortTitle: string
  description: string
  subgroups: MarketIndicatorSubgroupDefinition[]
}

export interface GroupedMarketIndicatorSubgroup
  extends MarketIndicatorSubgroupDefinition {
  indicators: AreaIndicatorItem[]
}

export interface GroupedMarketIndicators {
  key: MarketIndicatorGroupKey
  title: string
  shortTitle: string
  description: string
  indicatorCount: number
  subgroups: GroupedMarketIndicatorSubgroup[]
}

const groupDefinitions: MarketIndicatorGroupDefinition[] = [
  {
    key: 'population',
    title: 'Dân số & nguồn nhân lực',
    shortTitle: 'Dân số',
    description:
      'Quy mô dân số, lao động, việc làm và nền tảng nguồn nhân lực của địa phương.',
    subgroups: [
      {
        key: 'population-labor',
        title: 'Dân số & lao động',
        description: 'Quy mô, mật độ, tăng trưởng dân số và thị trường lao động.',
        iconCode: 'population',
        iconDomain: 'population_labor',
      },
      {
        key: 'education',
        title: 'Giáo dục',
        description: 'Các chỉ tiêu giáo dục và khả năng cung ứng nguồn nhân lực.',
        iconCode: 'education',
        iconDomain: 'education',
      },
    ],
  },
  {
    key: 'economy',
    title: 'Kinh tế & hoạt động thị trường',
    shortTitle: 'Kinh tế',
    description:
      'Tổng hợp sức mua, doanh nghiệp và các ngành tạo động lực tăng trưởng địa phương.',
    subgroups: [
      {
        key: 'resident-income',
        title: 'Thu nhập dân cư',
        description: 'Thu nhập bình quân đầu người theo năm, không phải GRDP bình quân đầu người.',
        iconCode: 'income_per_capita_annual',
        iconDomain: 'economy',
      },
      {
        key: 'economy-overview',
        title: 'Tổng quan kinh tế',
        description: 'GRDP, sức mua và các điểm đánh giá tổng hợp.',
        iconCode: 'economic_growth_score',
        iconDomain: 'economy',
      },
      {
        key: 'enterprise-trade',
        title: 'Doanh nghiệp & thương mại',
        description: 'Quy mô doanh nghiệp, bán lẻ và hạ tầng thương mại.',
        iconCode: 'active_enterprises',
        iconDomain: 'enterprise',
      },
      {
        key: 'industry',
        title: 'Công nghiệp',
        description: 'Mức độ và xu hướng hoạt động sản xuất công nghiệp.',
        iconCode: 'industrial_production_index',
        iconDomain: 'industry',
      },
      {
        key: 'investment',
        title: 'Đầu tư & xây dựng',
        description: 'Dòng vốn FDI, dự án và hoạt động xây dựng nhà ở.',
        iconCode: 'fdi_registered_capital_stock',
        iconDomain: 'investment_construction',
      },
      {
        key: 'logistics',
        title: 'Logistics & vận tải',
        description: 'Quy mô luân chuyển hàng hóa và cường độ hoạt động logistics.',
        iconCode: 'freight_volume',
        iconDomain: 'transport_logistics',
      },
      {
        key: 'tourism',
        title: 'Du lịch',
        description: 'Doanh thu, tốc độ tăng trưởng và tiềm năng thị trường du lịch.',
        iconCode: 'tourism_revenue',
        iconDomain: 'tourism',
      },
    ],
  },
  {
    key: 'climate',
    title: 'Khí hậu',
    shortTitle: 'Khí hậu',
    description:
      'Điều kiện khí hậu và biến động tự nhiên có thể ảnh hưởng đến thị trường.',
    subgroups: [
      {
        key: 'climate',
        title: 'Khí hậu & lượng mưa',
        description: 'Các chỉ tiêu khí hậu được tổng hợp theo phạm vi địa phương.',
        iconCode: 'annual_precipitation',
        iconDomain: 'climate',
      },
    ],
  },
  {
    key: 'natural-resources',
    title: 'Tài nguyên thiên nhiên',
    shortTitle: 'Tài nguyên',
    description:
      'Diện tích, đặc tính đất và các nguồn lực tự nhiên phục vụ lựa chọn địa bàn.',
    subgroups: [
      {
        key: 'natural-resources',
        title: 'Đất đai & tài nguyên',
        description: 'Diện tích và các thuộc tính tài nguyên, thổ nhưỡng của địa phương.',
        iconCode: 'soil_organic_carbon_0_5cm',
        iconDomain: 'soil',
      },
    ],
  },
  {
    key: 'other',
    title: 'Chỉ tiêu khác',
    shortTitle: 'Khác',
    description: 'Các chỉ tiêu chưa thuộc nhóm nghiệp vụ chuẩn của hệ thống.',
    subgroups: [
      {
        key: 'other',
        title: 'Thông tin bổ sung',
        description: 'Các chỉ tiêu bổ sung đang chờ hoàn thiện phân loại.',
        iconCode: 'trend',
        iconDomain: 'other',
      },
    ],
  },
]

function subgroupKey(indicator: AreaIndicatorItem): string {
  const domain = indicator.domain.toLowerCase()
  const code = indicator.code.toLowerCase()

  if (code === 'area' || domain === 'soil' || /natural|resource/.test(domain)) {
    return 'natural-resources'
  }
  if (domain === 'climate' || /rain|precipitation|weather/.test(code)) {
    return 'climate'
  }
  if (code === 'income_per_capita_annual') return 'resident-income'
  if (domain === 'education') return 'education'
  if (domain === 'population_labor' || domain === 'population') {
    return 'population-labor'
  }
  if (domain === 'industry') return 'industry'
  if (domain === 'investment_construction') return 'investment'
  if (domain === 'transport_logistics') return 'logistics'
  if (domain === 'tourism') return 'tourism'
  if (domain === 'enterprise' || domain === 'trade') return 'enterprise-trade'
  if (domain === 'economy') return 'economy-overview'

  if (domain === 'decision_support') {
    if (/tourism/.test(code)) return 'tourism'
    if (/logistics|freight|transport/.test(code)) return 'logistics'
    return 'economy-overview'
  }

  return 'other'
}

export function groupMarketIndicators(
  indicators: AreaIndicatorItem[],
): GroupedMarketIndicators[] {
  const buckets = new Map<string, AreaIndicatorItem[]>()

  for (const indicator of indicators) {
    const key = subgroupKey(indicator)
    const bucket = buckets.get(key) ?? []
    bucket.push(indicator)
    buckets.set(key, bucket)
  }

  return groupDefinitions.flatMap((group) => {
    const subgroups = group.subgroups.flatMap((subgroup) => {
      const subgroupIndicators = buckets.get(subgroup.key) ?? []
      return subgroupIndicators.length > 0
        ? [{ ...subgroup, indicators: subgroupIndicators }]
        : []
    })

    const indicatorCount = subgroups.reduce(
      (total, subgroup) => total + subgroup.indicators.length,
      0,
    )

    return indicatorCount > 0
      ? [{ ...group, subgroups, indicatorCount }]
      : []
  })
}
