import { useEffect, useId, useRef, type ReactNode } from 'react'

export interface BaseModalProps { open: boolean; title: string; onClose: () => void; children: ReactNode; busy?: boolean }
export function BaseModal({ open, title, onClose, children, busy = false }: BaseModalProps) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  useEffect(() => {
    const element = dialog.current
    if (!element || !open) return
    const previous = document.activeElement
    if (!element.open) element.showModal()
    return () => { element.close(); if (previous instanceof HTMLElement && previous.isConnected) previous.focus() }
  }, [open])
  return <dialog ref={dialog} aria-labelledby={titleId} aria-busy={busy} onCancel={event => { event.preventDefault(); if (!busy) onClose() }} className="tf-dialog">
    <header className="flex items-start justify-between gap-4"><h2 id={titleId}>{title}</h2><button type="button" aria-label="关闭弹窗" disabled={busy} onClick={onClose}>关闭</button></header>
    {open ? children : null}
  </dialog>
}
