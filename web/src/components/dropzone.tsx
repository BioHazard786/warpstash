import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty"
import { Kbd } from "@/components/ui/kbd"
import { toast } from "@/components/ui/toast"
import { cn } from "@/lib/utils"
import { readTree, zipFiles } from "@/lib/zip"
import { IconArrowUp } from "@tabler/icons-react"
import { useRef, useState } from "react"

/** Dashed drop target; the whole thing is a <label> so it works with keyboard and screen readers too. */
export function Dropzone({
  onFiles,
  hints,
  maxBytes,
}: {
  onFiles: (files: File[]) => void
  /** chips under the text, e.g. "up to 10 files" */
  hints: string[]
  /** per-upload size limit, used to refuse absurdly large folders before reading them */
  maxBytes: number
}) {
  const [over, setOver] = useState(false)
  const depth = useRef(0)

  const zipFolder = async (dir: FileSystemEntry) => {
    const fail = (description: string) =>
      toast.add({ type: "error", title: `Couldn't zip ${dir.name}`, description })
    try {
      const entries = await readTree(dir)
      if (!entries.length) return fail("The folder is empty.")
      // zipping happens in memory; past 10x the limit no real folder compresses enough to fit
      const raw = entries.reduce((sum, e) => sum + e.file.size, 0)
      if (raw > maxBytes * 10) return fail("The folder is far over the size limit.")
      onFiles([await zipFiles(entries, `${dir.name}.zip`)])
    } catch (e) {
      fail((e as Error).message)
    }
  }

  return (
    <label
      data-over={over || undefined}
      className={cn(
        "group/drop relative flex min-h-64 cursor-pointer rounded-2xl border-2 border-dashed border-input transition-colors",
        "hover:border-ring hover:bg-muted/40 focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50",
        "data-over:border-foreground data-over:bg-muted/60",
      )}
      onDragEnter={(e) => {
        e.preventDefault()
        depth.current++
        setOver(true)
      }}
      onDragLeave={() => {
        if (--depth.current <= 0) setOver(false)
      }}
      onDragOver={(e) => e.preventDefault()}
      onDrop={(e) => {
        e.preventDefault()
        depth.current = 0
        setOver(false)
        // entries must be read now: the browser empties the DataTransfer when this handler returns
        const files: File[] = []
        const folders: FileSystemEntry[] = []
        for (const item of e.dataTransfer.items) {
          const entry = item.webkitGetAsEntry?.()
          if (entry?.isDirectory) folders.push(entry)
          else {
            const file = item.getAsFile()
            if (file) files.push(file)
          }
        }
        if (files.length) onFiles(files)
        folders.forEach((dir) => void zipFolder(dir))
      }}
    >
      <Empty>
        <EmptyHeader>
          <EmptyMedia
            variant="icon"
            className="size-11 rounded-xl transition-transform group-hover/drop:-translate-y-0.5 group-data-over/drop:-translate-y-1 group-data-over/drop:bg-foreground group-data-over/drop:text-background"
          >
            <IconArrowUp className="size-5" />
          </EmptyMedia>
          <EmptyTitle className="text-base">
            {over ? "Release to upload" : "Drop files or folders to upload"}
          </EmptyTitle>
          <EmptyDescription>
            or click to browse. Files are stored until they expire, then deleted. No account, no
            tracking.
          </EmptyDescription>
        </EmptyHeader>
        <EmptyContent className="flex-row justify-center font-mono text-xs text-muted-foreground">
          {hints.map((h) => (
            <Kbd key={h}>{h}</Kbd>
          ))}
        </EmptyContent>
      </Empty>
      <input
        type="file"
        multiple
        className="sr-only"
        onChange={(e) => {
          const files = [...(e.target.files ?? [])]
          e.target.value = "" // allow picking the same file again later
          if (files.length) onFiles(files)
        }}
      />
    </label>
  )
}
