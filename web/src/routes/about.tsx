import { AsciiLogo } from "@/components/ascii-logo"
import { Section } from "@/components/section"
import { fetchInfo } from "@/lib/api"
import { formatDuration } from "@/lib/expiry"
import { IconBrandGithub, IconExternalLink } from "@tabler/icons-react"
import { createFileRoute } from "@tanstack/react-router"

export const Route = createFileRoute("/about")({ loader: fetchInfo, component: About })

const GITHUB = "https://github.com/BioHazard786"

const link = "inline-flex items-center gap-1 underline underline-offset-4 hover:text-foreground"

function About() {
  const info = Route.useLoaderData()
  return (
    <>
      <section className="flex flex-col gap-5">
        <AsciiLogo />
        <div className="flex flex-col gap-2">
          <h1 className="font-serif text-2xl tracking-tight text-balance sm:text-3xl">
            Share a file with a link.
          </h1>
          <p className="text-base leading-relaxed text-pretty text-muted-foreground">
            Temporary file hosting with expiry, burn-after-reading and optional passwords.
          </p>
        </div>
      </section>

      <Section title="The Warp family">
        <p className="text-sm leading-relaxed text-muted-foreground">
          Warpstash is part of Warp, a family of small open-source tools. See them all at{" "}
          <a href="https://warplabs.info" target="_blank" rel="noreferrer" className={link}>
            warplabs.info <IconExternalLink className="size-3.5" />
          </a>
          , or read the{" "}
          <a href={`${GITHUB}/warpstash`} target="_blank" rel="noreferrer" className={link}>
            <IconBrandGithub className="size-3.5" /> Warpstash source
          </a>
          .
        </p>
      </Section>

      <Section title="The developer">
        <p className="text-sm leading-relaxed text-muted-foreground">
          Built and maintained by Mohd Zaid (
          <a href={GITHUB} target="_blank" rel="noreferrer" className={link}>
            @BioHazard786
          </a>
          ). Everything here is open source: bug reports, ideas and pull requests are welcome.
        </p>
      </Section>

      <Section title="This server" aside={info.version}>
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1 font-mono text-xs">
          <dt className="text-muted-foreground">max file size</dt>
          <dd>{info.max_file_size_human}</dd>
          <dt className="text-muted-foreground">max lifetime</dt>
          <dd>{info.max_expiry_seconds ? formatDuration(info.max_expiry_seconds) : "unlimited"}</dd>
          <dt className="text-muted-foreground">files per upload</dt>
          <dd>{info.max_files || "unlimited"}</dd>
        </dl>
      </Section>
    </>
  )
}
