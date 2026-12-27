import { execFileSync } from 'node:child_process'
import { copyFileSync, readdirSync, mkdirSync, readFileSync, writeFileSync, chmodSync } from 'node:fs'
import { join, relative, sep } from 'node:path'

// WebView2 can reject MoveFocus while closing its file chooser. In v1.0.22
// Chromium.Focus treats that transient HRESULT as fatal and calls os.Exit(1).
// Patch only our build copy until upstream handles it. Leave the Go cache intact.
export function webviewModule(scratch) {
  const cwd = import.meta.dirname
  const dep = 'github.com/wailsapp/go-webview2'
  const meta = JSON.parse(execFileSync('go', ['mod', 'download', '-json', dep], { cwd }))
  const dest = join(scratch, 'webview')
  const file = join(dest, 'pkg/edge/chromium.go')
  mkdirSync(dest)
  for (const entry of readdirSync(meta.Dir, { recursive: true, withFileTypes: true })) {
    const source = join(entry.parentPath, entry.name)
    const target = join(dest, relative(meta.Dir, source))
    if (entry.isDirectory()) mkdirSync(target, { recursive: true })
    else if (entry.isFile()) copyFileSync(source, target)
  }
  const code = readFileSync(file, 'utf8')
  const focus = 'err := e.controller.MoveFocus(COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)'
  if (meta.Version !== 'v1.0.22' || code.split(focus).length !== 2)
    throw Error('Review the WebView2 focus workaround before updating the dependency')
  chmodSync(file, 0o644)
  writeFileSync(
    file,
    code.replace(
      focus,
      focus +
        `
	if err == windows.Errno(windows.E_INVALIDARG) || err == windows.ERROR_INVALID_PARAMETER {
		return
	}`,
    ),
  )
  const mod = join(scratch, 'desktop.mod')
  copyFileSync(join(cwd, 'go.mod'), mod)
  copyFileSync(join(cwd, 'go.sum'), join(scratch, 'desktop.sum'))
  const path = './' + relative(cwd, dest).split(sep).join('/')
  execFileSync('go', ['mod', 'edit', '-modfile=' + mod, '-replace=' + dep + '=' + path], { cwd })
  return '-modfile=' + mod
}
