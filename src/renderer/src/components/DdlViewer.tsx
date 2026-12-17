import { Copy } from 'lucide-react'
import { useT } from '../lib/i18n'
import { useApp } from '../store/useApp'
import { Button, Modal, Spinner } from './ui/primitives'

/** DDL 查看弹窗。 */
export function DdlViewer({
  title,
  ddl,
  loading,
  onClose
}: {
  title: string
  ddl: string
  loading?: boolean
  onClose: () => void
}): React.JSX.Element {
  const t = useT()
  const app = useApp()
  return (
    <Modal
      title={`${t.ddl.title} · ${title}`}
      onClose={onClose}
      width={760}
      footer={
        <>
          <Button
            icon={<Copy size={13} />}
            onClick={() => {
              void navigator.clipboard
                .writeText(ddl)
                .then(() => app.toast('success', t.common.copied))
                .catch((e) => app.toast('error', (e as Error).message))
            }}
            disabled={!ddl}
          >
            {t.common.copy}
          </Button>
          <Button variant="primary" onClick={onClose}>
            {t.common.close}
          </Button>
        </>
      }
    >
      {loading ? (
        <div className="flex items-center gap-2 text-xs text-fg-muted">
          <Spinner /> {t.ddl.loading}
        </div>
      ) : ddl ? (
        <pre className="max-h-[60vh] overflow-auto rounded-md border border-line bg-code-bg p-3 font-code text-xs text-code-fg">
          {ddl}
        </pre>
      ) : (
        <div className="text-xs text-fg-faint">{t.ddl.empty}</div>
      )}
    </Modal>
  )
}