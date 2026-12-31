import { DialogPlugin } from 'tdesign-vue-next'

/** Resolve every close path, including Escape and the cancel button. */
export function confirmDeskAction(
  header: string,
  body: string,
  confirm: string,
  cancel: string,
  destructive = true,
) {
  return new Promise<boolean>((resolve) => {
    let done = false
    function finish(ok: boolean) {
      if (done) return
      done = true
      dialog.destroy()
      resolve(ok)
    }
    const dialog = DialogPlugin.confirm({
      header,
      body,
      width: 'min(410px, calc(100vw - 32px))',
      confirmBtn: { theme: destructive ? 'danger' : 'primary', content: confirm },
      cancelBtn: cancel,
      closeOnOverlayClick: false,
      onConfirm: () => finish(true),
      onCancel: () => finish(false),
      onClose: () => finish(false),
    })
  })
}
