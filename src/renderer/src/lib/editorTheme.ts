import { createTheme } from '@uiw/codemirror-themes'
import { tags as t } from '@lezer/highlight'

/**
 * 用设计 token 生成 CodeMirror 主题：颜色全部引用 CSS 变量，
 * 切换配色风格 / 光暗模式时无需重建编辑器即可即时生效。
 */
export function editorTheme(dark: boolean): ReturnType<typeof createTheme> {
  return createTheme({
    theme: dark ? 'dark' : 'light',
    settings: {
      background: 'var(--code-bg)',
      foreground: 'var(--code-text)',
      caret: 'var(--accent)',
      selection: 'var(--code-selection)',
      selectionMatch: 'var(--code-selection)',
      lineHighlight: 'var(--code-line)',
      gutterBackground: 'var(--code-gutter-bg)',
      gutterForeground: 'var(--code-gutter-fg)',
      gutterActiveForeground: 'var(--accent)',
      gutterBorder: 'transparent',
      fontFamily: "'JetBrains Mono', 'Cascadia Code', Consolas, monospace"
    },
    styles: [
      { tag: [t.keyword, t.operatorKeyword, t.moduleKeyword, t.controlKeyword, t.modifier], color: 'var(--code-keyword)' },
      { tag: [t.string, t.special(t.string), t.inserted], color: 'var(--code-string)' },
      { tag: [t.number, t.bool, t.null, t.atom], color: 'var(--code-number)' },
      { tag: [t.function(t.variableName), t.function(t.propertyName)], color: 'var(--code-function)' },
      { tag: [t.typeName, t.className, t.namespace], color: 'var(--code-type)' },
      { tag: [t.variableName, t.propertyName, t.labelName, t.name], color: 'var(--code-variable)' },
      { tag: [t.operator, t.punctuation, t.separator, t.bracket], color: 'var(--code-punct)' },
      { tag: [t.comment, t.lineComment, t.blockComment, t.docComment], color: 'var(--code-comment)', fontStyle: 'italic' },
      { tag: t.invalid, color: 'var(--danger)' }
    ]
  })
}