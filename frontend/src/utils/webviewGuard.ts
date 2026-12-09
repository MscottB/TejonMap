// Guards against Windows 11 WebView2 native OLE drag-and-drop and middle-click
// autoscroll capture lockups without interfering with text selection or VueFlow pointer panning.
export function installWebViewInputGuards(target: Window = window): () => void {
  const preventDrag = (event: Event): void => {
    event.preventDefault()
  }

  const preventMiddleClickAutoscroll = (event: MouseEvent): void => {
    if (event.button === 1) {
      event.preventDefault()
    }
  }

  target.addEventListener('dragstart', preventDrag, true)
  target.addEventListener('dragover', preventDrag, true)
  target.addEventListener('drop', preventDrag, true)
  target.addEventListener('mousedown', preventMiddleClickAutoscroll, true)

  return () => {
    target.removeEventListener('dragstart', preventDrag, true)
    target.removeEventListener('dragover', preventDrag, true)
    target.removeEventListener('drop', preventDrag, true)
    target.removeEventListener('mousedown', preventMiddleClickAutoscroll, true)
  }
}
