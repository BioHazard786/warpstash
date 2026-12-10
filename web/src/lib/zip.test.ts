import { strFromU8, unzipSync } from "fflate"
import { expect, it } from "vitest"
import { readTree, zipFiles } from "./zip"

const unzipped = async (zip: File) =>
  Object.fromEntries(
    Object.entries(unzipSync(new Uint8Array(await zip.arrayBuffer()))).map(([k, v]) => [
      k,
      strFromU8(v),
    ]),
  )

it("keeps nested paths and never overwrites a repeated name", async () => {
  const entry = (path: string, text: string) => ({ path, file: new File([text], "x") })
  const zip = await zipFiles(
    [entry("dir/a.txt", "1"), entry("image.png", "2"), entry("image.png", "3")],
    "files.zip",
  )
  expect(zip.name).toBe("files.zip")
  expect(await unzipped(zip)).toEqual({
    "dir/a.txt": "1",
    "image.png": "2",
    "image (2).png": "3",
  })
})

it("stores already-compressed formats instead of deflating them", async () => {
  const text = "a".repeat(10_000)
  const zip = await zipFiles(
    [{ path: "a.txt", file: new File([text], "a.txt") }, { path: "b.jpg", file: new File([text], "b.jpg") }],
    "files.zip",
  )
  expect(await unzipped(zip)).toEqual({ "a.txt": text, "b.jpg": text })
  expect(zip.size).toBeGreaterThan(10_000) // b.jpg kept at full size
})

it("walks a folder through every readEntries batch", async () => {
  const file = (fullPath: string) => ({
    isFile: true,
    fullPath,
    file: (ok: (f: File) => void) => ok(new File(["x"], "x")),
  })
  const dir = (...batches: unknown[][]) => ({
    isFile: false,
    createReader: () => ({
      readEntries: (ok: (e: unknown[]) => void) => ok(batches.shift() ?? []),
    }),
  })
  const tree = dir([file("/d/a")], [dir([file("/d/sub/b")])])
  const found = await readTree(tree as unknown as FileSystemEntry)
  expect(found.map((f) => f.path)).toEqual(["d/a", "d/sub/b"])
})
