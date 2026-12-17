import { useT } from '../lib/i18n'
import { Button, Modal, Spinner } from './ui/primitives'

/** 提交前 SQL 预览。 */
export function SqlPreviewModal({
  statements,
  busy,
  onClose,
  onConfirm
}: {
  statements: string[]
  busy?: boolean
  onClose: () => void
  onConfirm: () => Promise<void>
}): React.JSX.Element {
  const t = useT()
  return (
    <Modal
      title={t.data.previewTitle}
      onClose={() => {
        if (!busy) onClose()
      }}
      width={720}
      footer={
        <>
          <Button onClick={onClose} disabled={busy}>
            {t.common.cancel}
          </Button>
          <Button variant="primary" onClick={() => void onConfirm()} disabled={busy} icon={busy ? <Spinner /> : undefined}>
            {t.data.submit}
          </Button>
        </>
      }
    >
      <p className="mb-3 text-[13px] text-fg-muted">{t.data.previewDesc}</p>
      <pre className="max-h-[55vh] overflow-auto rounded-md border border-line bg-code-bg p-3 font-code text-xs text-code-fg">
        {statements.join('\n')}
      </pre>
    </Modal>
  )
}