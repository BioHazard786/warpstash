import { zip, type AsyncZippableFile } from "fflate"

export type ZipEntry = { path: string; file: File }

// Deflating these again saves nothing, and fflate starts a worker for every file over 160 KB it compresses.
const STORED = /\.(jpe?g|png|gif|webp|avif|heic|mp[34]|m4[av]|mov|mkv|webm|ogg|opus|flac|aac|zip|gz|tgz|bz2|xz|zst|7z|rar|pdf|docx|xlsx|pptx|apk|jar)$/i

/** One .zip holding `entries`. A repeated path gets " (2)" and so on, so nothing is overwritten. */
export async function zipFiles(entries: ZipEntry[], name: string): Promise<File> {
  const files = new Map<string, AsyncZippableFile>()
  for (const { path, file } of entries) {
    let free = path
    for (let n = 2; files.has(free); n++) free = path.replace(/(\.[^./]*)?$/, ` (${n})$1`)
    const bytes = new Uint8Array(await file.arrayBuffer())
    files.set(free, STORED.test(path) ? [bytes, { level: 0 }] : bytes)
  }
  return new Promise((resolve, reject) =>
    zip(Object.fromEntries(files), (err, out) => {
      if (err) return reject(err)
      resolve(new File([out as Uint8Array<ArrayBuffer>], name, { type: "application/zip" }))
    }),
  )
}

/** Every file under a dropped entry, with its path starting at the dropped folder's name. */
export async function readTree(entry: FileSystemEntry): Promise<ZipEntry[]> {
  if (entry.isFile) {
    const file = await new Promise<File>((res, rej) =>
      (entry as FileSystemFileEntry).file(res, rej),
    )
    return [{ path: entry.fullPath.slice(1), file }]
  }
  const reader = (entry as FileSystemDirectoryEntry).createReader()
  const found: ZipEntry[] = []
  // readEntries hands out a directory in batches (about 100); an empty batch means done
  for (;;) {
    const batch = await new Promise<FileSystemEntry[]>((res, rej) => reader.readEntries(res, rej))
    if (!batch.length) return found
    for (const child of batch) found.push(...(await readTree(child)))
  }
}
