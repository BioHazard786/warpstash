import { AsciiLogo } from "@/components/ascii-logo"
import { CliBox } from "@/components/cli-box"
import { Dropzone } from "@/components/dropzone"
import { PasswordInput } from "@/components/password-input"
import { Section } from "@/components/section"
import { UploadList } from "@/components/upload-list"
import { Button } from "@/components/ui/button"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group"
import { Switch } from "@/components/ui/switch"
import { toast } from "@/components/ui/toast"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { fetchInfo } from "@/lib/api"
import { expiryError, formatDuration } from "@/lib/expiry"
import { useUpload } from "@/store/upload"
import {
  IconCloudUpload,
  IconDownload,
  IconFileZip,
  IconFlame,
  IconLock,
} from "@tabler/icons-react"
import { createFileRoute } from "@tanstack/react-router"
import { useEffect, useState } from "react"

export const Route = createFileRoute("/")({ loader: fetchInfo, component: UploadPage })

const TOKEN_KEY = "warpstash_token"

const cli = (o: string) => ({
  curl: {
    cmd: `curl -F file=@document.pdf ${o}/`,
    hint: "Returns a direct link. Add -F time=5d (or 90m, 2w), -F burn=true, -F downloads=3 or -F password=… to control it.",
  },
  wget: {
    cmd: `wget --post-file=document.pdf --header='X-Filename: document.pdf' ${o}/ -qO -`,
    hint: "Uploads the raw file body. Add --header='X-Expiry: 5d' or --header='X-Password: …' to control it.",
  },
})

function UploadPage() {
  const info = Route.useLoaderData()
  const { items, add, bundle, remove, clear, uploadAll, retry } = useUpload()
  const expiries = info.allowed_expiries
  const [preset, setPreset] = useState(
    expiries.includes(info.default_expiry) ? info.default_expiry : (expiries[0] ?? "custom"),
  )
  const [customExpiry, setCustomExpiry] = useState("")
  const [password, setPassword] = useState("")
  const isCustom = preset === "custom"
  const expiry = isCustom ? customExpiry.trim() : preset
  const expiryErr = isCustom ? expiryError(customExpiry, info.max_expiry_seconds) : ""
  const [token, setToken] = useState(() => localStorage.getItem(TOKEN_KEY) ?? "")

  const [downloads, setDownloads] = useState("")
  const [passOn, setPassOn] = useState(false)
  const [limitOn, setLimitOn] = useState(false)
  const [zipping, setZipping] = useState(false)
  const burn = preset === "burn"
  // the Burn preset already means one download
  const limit = limitOn && !burn ? downloads.trim() : ""
  const downloadsErr = limit !== "" && !(/^[1-9]\d*$/.test(limit) && Number(limit) <= 1000)
  const opts = { expiry, token, password: passOn ? password : "", downloads: limit }

  const maxFiles = info.max_files || Infinity
  const limits = {
    maxFiles,
    maxBytes: info.max_file_size_mb * 1024 * 1024,
    maxHuman: info.max_file_size_human,
  }
  const onFiles = (files: File[]) => {
    const err = add(files, limits)
    if (err) toast.add({ type: "error", title: "Some files weren't added", description: err })
  }
  const onBundle = async () => {
    setZipping(true)
    const err = await bundle(limits).catch((e: Error) => e.message)
    setZipping(false)
    if (err) toast.add({ type: "error", title: "Couldn't zip the files", description: err })
  }

  // Paste a screenshot, copied files or plain text anywhere on the page to queue it.
  useEffect(() => {
    const onPaste = (e: ClipboardEvent) => {
      const files = [...(e.clipboardData?.files ?? [])]
      if (!files.length) {
        // text pasted into a field (password, token…) stays in the field, and an open sheet or popover hides the queue
        const skip = "input:not([type=file]), textarea, [contenteditable], [role=dialog]"
        if (e.target instanceof Element && e.target.closest(skip)) return
        const text = e.clipboardData?.getData("text/plain") ?? ""
        if (!text.trim()) return
        files.push(new File([text], "paste.txt", { type: "text/plain" }))
      }
      e.preventDefault()
      onFiles(files)
    }
    addEventListener("paste", onPaste)
    return () => removeEventListener("paste", onPaste)
  })

  const busy = items.some((i) => i.status === "uploading")
  const pending = items.filter((i) => i.status === "queued" || i.status === "error").length
  const allDone = items.length > 0 && pending === 0 && !busy

  return (
    <>
      <section className="flex flex-col gap-5">
        <AsciiLogo />
        <div className="flex flex-col gap-2">
          <h1 className="font-serif text-2xl tracking-tight text-balance sm:text-3xl">
            Share a file. Let it disappear.
          </h1>
          <p className="text-base leading-relaxed text-pretty text-muted-foreground">
            Fast, minimalist temporary file hosting. Automatic expiry or single-use
            burn-after-reading, direct URLs, zero tracking.
          </p>
        </div>
      </section>

      <Section
        title="Upload"
        aside={
          <ToggleGroup
            variant="outline"
            size="sm"
            spacing={0}
            value={[preset]}
            onValueChange={(v) => v[0] && setPreset(v[0])}
            aria-label="Expiry"
          >
            {expiries.map((e) =>
              e === "burn" ? (
                <ToggleGroupItem
                  key={e}
                  value={e}
                  title="Burn after reading (destroyed on first download)"
                  className="font-mono text-xs text-destructive/80 hover:text-destructive data-pressed:border-destructive/40 data-pressed:bg-destructive/15 data-pressed:text-destructive"
                >
                  <IconFlame /> Burn
                </ToggleGroupItem>
              ) : (
                <ToggleGroupItem key={e} value={e} className="font-mono text-xs">
                  {e}
                </ToggleGroupItem>
              ),
            )}
            <ToggleGroupItem value="custom" className="font-mono text-xs">
              Custom
            </ToggleGroupItem>
          </ToggleGroup>
        }
      >
        <Dropzone
          onFiles={onFiles}
          maxBytes={limits.maxBytes}
          hints={[
            Number.isFinite(maxFiles) ? `up to ${maxFiles} files` : "many at once",
            `${info.max_file_size_human} each`,
            "or paste files or text",
          ]}
        />

        {isCustom && (
          <div className="flex flex-col gap-1">
            <Input
              autoFocus
              placeholder="Expires after… e.g. 90m, 5d, 2w"
              aria-label="Custom expiry"
              aria-invalid={customExpiry !== "" && !!expiryErr}
              value={customExpiry}
              onChange={(e) => setCustomExpiry(e.target.value)}
            />
            <p className="text-xs text-muted-foreground">
              {(customExpiry && expiryErr) ||
                (info.max_expiry_seconds
                  ? `Minutes, hours, days or weeks, up to ${formatDuration(info.max_expiry_seconds)}.`
                  : "Minutes, hours, days or weeks.")}
            </p>
          </div>
        )}

        {info.auth_required && (
          <PasswordInput
            placeholder="Upload token (this server requires one)"
            aria-label="Upload token"
            value={token}
            onChange={(e) => {
              setToken(e.target.value)
              localStorage.setItem(TOKEN_KEY, e.target.value)
            }}
          />
        )}
      </Section>

      <Section title="Protection" aside="optional">
        <FieldGroup>
          <Field>
            <Field orientation="horizontal">
              <FieldContent>
                <FieldLabel htmlFor="pass">Password</FieldLabel>
                <FieldDescription>
                  Asked for before every download. Send it over a different channel than the link.
                </FieldDescription>
              </FieldContent>
              <Switch id="pass" checked={passOn} onCheckedChange={setPassOn} />
            </Field>
            {passOn && (
              <PasswordInput
                autoFocus
                icon={<IconLock />}
                placeholder="The recipient must enter it too"
                aria-label="Download password"
                autoComplete="new-password"
                maxLength={72}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            )}
          </Field>
          <Field data-disabled={burn || undefined}>
            <Field orientation="horizontal">
              <FieldContent>
                <FieldLabel htmlFor="limit">Download limit</FieldLabel>
                <FieldDescription>
                  {burn
                    ? "Burn already deletes it after the first download."
                    : "Deleted after this many downloads, or when it expires, whichever comes first."}
                </FieldDescription>
              </FieldContent>
              <Switch
                id="limit"
                disabled={burn}
                checked={limitOn && !burn}
                onCheckedChange={setLimitOn}
              />
            </Field>
            {limitOn && !burn && (
              <InputGroup>
                <InputGroupAddon>
                  <IconDownload />
                </InputGroupAddon>
                <InputGroupInput
                  autoFocus
                  inputMode="numeric"
                  placeholder="From 1 to 1000"
                  aria-label="Maximum downloads"
                  aria-invalid={downloadsErr}
                  className="font-mono"
                  value={downloads}
                  onChange={(e) => setDownloads(e.target.value)}
                />
              </InputGroup>
            )}
          </Field>
        </FieldGroup>
      </Section>

      {items.length > 0 && (
        <section className="flex flex-col gap-3">
          <UploadList items={items} onRemove={remove} onRetry={(id) => void retry(id, opts)} />
          <div className="flex items-center justify-between gap-2">
            <Button variant="outline" size="sm" onClick={clear}>
              {allDone ? "Clear completed" : "Remove all"}
            </Button>
            {!allDone && (
              <div className="flex gap-2">
                {pending > 1 && (
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={busy || zipping}
                    onClick={() => void onBundle()}
                  >
                    <IconFileZip data-icon="inline-start" />
                    {zipping ? "Zipping…" : "Zip into one link"}
                  </Button>
                )}
                <Button
                  size="sm"
                  disabled={busy || zipping || pending === 0 || !!expiryErr || downloadsErr}
                  onClick={() => void uploadAll(opts)}
                >
                  <IconCloudUpload data-icon="inline-start" />
                  {busy ? "Uploading…" : pending > 1 ? `Upload ${pending} files` : "Upload"}
                </Button>
              </div>
            )}
          </div>
        </section>
      )}

      <Terminal />
    </>
  )
}

function Terminal() {
  const CLI = cli(location.origin)
  const [tab, setTab] = useState<keyof typeof CLI>("curl")
  return (
    <Section
      title="Terminal"
      aside={
        <ToggleGroup
          variant="outline"
          size="sm"
          spacing={0}
          value={[tab]}
          onValueChange={(v) => v[0] && setTab(v[0] as keyof typeof CLI)}
          aria-label="Command"
        >
          {Object.keys(CLI).map((k) => (
            <ToggleGroupItem key={k} value={k} className="font-mono text-xs">
              {k}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
      }
    >
      <CliBox command={CLI[tab].cmd} />
      <p className="text-xs text-muted-foreground">{CLI[tab].hint}</p>
    </Section>
  )
}
