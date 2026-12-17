import type { ThemeStyle } from './mygo'

/** 三套配色风格及其推荐强调色；切换风格时同步应用对应强调色 */
export const THEME_STYLES: { value: ThemeStyle; accent: string }[] = [
  { value: 'cool', accent: '#3A66E2' },
  { value: 'warm', accent: '#4F56D8' },
  { value: 'contrast', accent: '#0B63F6' }
]