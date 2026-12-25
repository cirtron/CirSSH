export function size(n: number): string {
  if (n < 1024) return `${n} B`
  const u = ['KiB', 'MiB', 'GiB', 'TiB', 'PiB']
  let i = -1
  do {
    n /= 1024
    i++
  } while (n >= 1024 && i < u.length - 1)
  return `${n.toFixed(n < 10 ? 1 : 0)} ${u[i]}`
}

export function date(unix: number): string {
  if (!unix) return ''
  const d = new Date(unix * 1000)
  const p = (x: number) => String(x).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

// "-rwxr-xr-x" → "755"
export function octal(mode: string): string {
  const m = mode.slice(-9)
  if (m.length !== 9) return '644'
  let out = ''
  for (let i = 0; i < 9; i += 3) {
    let v = 0
    if (m[i] !== '-') v += 4
    if (m[i + 1] !== '-') v += 2
    if (m[i + 2] !== '-' && m[i + 2] !== 'S' && m[i + 2] !== 'T') v += 1
    out += v
  }
  return out
}

export function remoteJoin(dir: string, name: string): string {
  return dir.replace(/\/+$/, '') + '/' + name
}

export function b64ToBytes(s: string): Uint8Array {
  const bin = atob(s)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}
