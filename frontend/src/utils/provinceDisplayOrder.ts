const DA_NANG_PROVINCE_CODE = '48'

export function pinDaNangFirst<T extends { code: string }>(
  provinces: readonly T[],
): readonly T[] {
  const index = provinces.findIndex(({ code }) => code === DA_NANG_PROVINCE_CODE)
  if (index <= 0) return provinces

  return [
    ...provinces.slice(index, index + 1),
    ...provinces.slice(0, index),
    ...provinces.slice(index + 1),
  ]
}
