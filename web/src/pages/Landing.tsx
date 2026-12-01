import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { ApiError } from '../lib/api'
import { signInUrl, useMe } from '../lib/auth'
import { useAlbums } from '../lib/albums'
import { relativeTime, statusLabel } from '../lib/format'
import { useAddSource, useSources, type Source } from '../lib/sources'

export function Landing() {
  const [params, setParams] = useSearchParams()
  const [link, setLink] = useState(() => params.get('open') ?? '')
  const add = useAddSource()
  const navigate = useNavigate()
  const { data: user, isPending: userPending } = useMe()
  const { data: sources, isPending: sourcesPending } = useSources()
  const inputRef = useRef<HTMLInputElement>(null)

  const openFolder = (value: string) => {
    if (!value.trim()) return
    add.mutate(value, { onSuccess: (r) => navigate(`/f/${r.source.id}`) })
  }

  // Coming back from Google sign-in with ?open=<link>: retry automatically, once.
  const retried = useRef(false)
  const pendingOpen = params.get('open')
  const authError = params.get('auth_error')
  useEffect(() => {
    if (!pendingOpen || retried.current || userPending) return
    retried.current = true
    setParams(
      (p) => {
        p.delete('open')
        return p
      },
      { replace: true },
    )
    if (!authError) openFolder(pendingOpen)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pendingOpen, userPending])

  function submit(e: FormEvent) {
    e.preventDefault()
    openFolder(link)
  }

  // Visitors without a session have no folders, so don't wait for that request.
  const loading = userPending || (!!user && sourcesPending)
  // Returning visitors (signed in, or a guest with saved folders) skip the introduction.
  const returning = !!user && (!user.isGuest || (sources?.length ?? 0) > 0)

  const form = (
    <PasteForm
      inputRef={inputRef}
      link={link}
      setLink={(v) => {
        setLink(v)
        add.reset()
      }}
      submit={submit}
      pending={add.isPending}
      error={add.error}
      email={user?.email ?? null}
    />
  )

  if (loading) return <div className="min-h-[60vh]" />

  if (returning) {
    return (
      <ReturningHome
        name={user && !user.isGuest ? user.name.split(' ')[0] : null}
        sources={sources ?? []}
        form={
          <PasteForm
            className="mt-0"
            inputRef={inputRef}
            link={link}
            setLink={(v) => {
              setLink(v)
              add.reset()
            }}
            submit={submit}
            pending={add.isPending}
            error={add.error}
            email={user?.email ?? null}
          />
        }
        focusInput={() => {
          window.scrollTo({ top: 0, behavior: 'smooth' })
          setTimeout(() => inputRef.current?.focus(), 350)
        }}
      />
    )
  }

  const focusInput = () => {
    window.scrollTo({ top: 0, behavior: 'smooth' })
    setTimeout(() => inputRef.current?.focus(), 350)
  }

  return (
    <div>
      {/* Hero */}
      <section className="mx-auto flex max-w-3xl flex-col items-center px-4 pt-12 pb-10 text-center sm:pt-28">
        <h1 className="font-display text-[2.75rem] leading-[1.05] tracking-tight sm:text-7xl">
          Drive is for files.
          <br />
          <span className="italic text-accent">Pixels is for memories.</span>
        </h1>
        <p className="mt-6 max-w-xl text-base text-muted sm:text-lg">
          Paste a Google Drive folder link and get a real photo gallery: sorted by day and moment, without the
          duplicates and screenshots. Make albums, share them with a link. Your Drive stays untouched.
        </p>
        {form}
        <p className="mt-4 max-w-sm text-xs text-muted sm:max-w-none">
          No sign-up for folders shared with “Anyone with the link”.{' '}
          <a href={signInUrl('/')} className="text-text underline-offset-2 hover:underline">
            Sign in
          </a>{' '}
          to keep your folders and albums across devices.
        </p>
      </section>

      {/* Before / after */}
      <section className="mx-auto max-w-5xl px-4 pb-20 sm:px-6">
        <BeforeAfter />
      </section>

      {/* How it works */}
      <section className="border-y border-border/60 bg-surface/60">
        <div className="mx-auto max-w-5xl px-4 py-16 sm:px-6 sm:py-20">
          <SectionTitle eyebrow="How it works" title="Three steps, about ten seconds." />
          <ol className="mt-10 grid gap-6 sm:grid-cols-3">
            <Step n={1} title="Copy the folder link">
              In Google Drive, right-click the shared folder → <b className="font-medium text-text">Share</b> →{' '}
              <b className="font-medium text-text">Copy link</b>.
            </Step>
            <Step n={2} title="Paste it here">
              Photos start appearing right away, subfolders included. Big folders keep loading in the background.
            </Step>
            <Step n={3} title="Enjoy and share">
              Browse by day, favorite the best ones, make an album and send your friends a link.
            </Step>
          </ol>
        </div>
      </section>

      {/* Features */}
      <section className="mx-auto max-w-5xl px-4 py-16 sm:px-6 sm:py-20">
        <SectionTitle eyebrow="What you get" title="Everything Drive’s file list isn’t." />
        <div className="mt-10 grid gap-x-8 gap-y-10 sm:grid-cols-2 lg:grid-cols-3">
          <Feature icon={<IconCalendar />} title="Sorted by day and moment">
            Photos from everyone’s phones merged into one timeline, grouped into moments like “Beach, 5:40 pm”.
          </Feature>
          <Feature icon={<IconLayers />} title="Duplicates tucked away">
            The same photo uploaded by three friends shows once. Screenshots and near-copies are hidden, never
            deleted.
          </Feature>
          <Feature icon={<IconExpand />} title="A proper viewer">
            Fullscreen, swipe, zoom into the details, and play videos. Keyboard shortcuts too.
          </Feature>
          <Feature icon={<IconAlbum />} title="Albums">
            Pick the best shots, even from different folders, and arrange them by date or your own order.
          </Feature>
          <Feature icon={<IconLink />} title="Share with a link">
            Viewers don’t need an account. Set an expiry, turn downloads on or off, revoke any time.
          </Feature>
          <Feature icon={<IconRefresh />} title="Stays up to date">
            Friends added more photos? Refresh and the new ones appear. Downloads as a zip when you need them.
          </Feature>
        </div>
      </section>

      {/* Privacy */}
      <section className="mx-auto max-w-5xl px-4 pb-16 sm:px-6 sm:pb-20">
        <div className="grid gap-8 rounded-2xl border border-border bg-surface p-6 sm:grid-cols-[auto_1fr] sm:p-10">
          <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-surface-2 text-accent">
            <IconShield />
          </div>
          <div>
            <h2 className="font-display text-3xl tracking-tight">Read-only. Your Drive stays yours.</h2>
            <ul className="mt-4 space-y-2 text-sm text-muted sm:text-[15px]">
              <li>• We never upload, move, rename or delete anything in your Google Drive.</li>
              <li>
                • Private folders: sign in with Google and we read only the folders you paste, with view-only
                permission.
              </li>
              <li>• Your originals stay in Drive. We keep small previews so the gallery loads fast.</li>
              <li>• Remove a folder or delete your account any time, and it’s gone from Pixels.</li>
            </ul>
          </div>
        </div>
      </section>

      {/* FAQ */}
      <section className="mx-auto max-w-3xl px-4 pb-16 sm:px-6 sm:pb-20">
        <SectionTitle eyebrow="Questions" title="Good to know" />
        <div className="mt-8 divide-y divide-border border-y border-border">
          <Faq q="Do my friends need an account?">
            No. Anyone with an album link can view it without signing in. If the Drive folder is shared with
            “Anyone with the link”, they can open it here without an account too.
          </Faq>
          <Faq q="The folder is private (shared only with certain emails). Does it work?">
            Yes. Paste the link, then sign in with the Google account the folder was shared with. Pixels asks Google
            for view-only access.
          </Faq>
          <Faq q="What about HEIC photos and videos?">
            They work. Previews come from Google, so iPhone HEIC photos and videos show up like any other photo.
          </Faq>
          <Faq q="Will I lose my gallery if I close the tab?">
            No. Folders and albums are saved. Sign in to see them on any device.
          </Faq>
        </div>
      </section>

      {/* Final call to action */}
      <section className="mx-auto max-w-3xl px-4 pb-24 text-center">
        <h2 className="font-display text-4xl tracking-tight sm:text-5xl">Got a trip folder?</h2>
        <p className="mt-3 text-muted">Paste the link and see it the way it deserves.</p>
        <button
          onClick={focusInput}
          className="mt-6 h-12 rounded-xl bg-accent px-6 font-medium text-accent-contrast shadow-sm transition hover:brightness-110 active:scale-[0.98]"
        >
          Paste a folder link
        </button>
      </section>

      <footer className="border-t border-border/60">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-2 px-4 py-6 text-xs text-muted sm:px-6">
          <span className="font-display text-base text-text">Pixels</span>
          <span>Not affiliated with Google. Google Drive is a trademark of Google LLC.</span>
        </div>
      </footer>
    </div>
  )
}

// ---------- paste form ----------

function PasteForm({
  inputRef,
  link,
  setLink,
  submit,
  pending,
  error,
  email,
  className = 'mt-10',
}: {
  className?: string
  inputRef: React.RefObject<HTMLInputElement | null>
  link: string
  setLink: (v: string) => void
  submit: (e: FormEvent) => void
  pending: boolean
  error: Error | null
  email: string | null
}) {
  const err = error instanceof ApiError ? error : null
  const continueUrl = signInUrl(`/?open=${encodeURIComponent(link.trim())}`, true)
  return (
    <>
      <form onSubmit={submit} className={`${className} w-full max-w-2xl`}>
        <div className="flex items-center gap-1 rounded-2xl border border-border bg-surface p-1.5 shadow-sm transition focus-within:border-accent focus-within:ring-4 focus-within:ring-[var(--ring)]">
          <svg
            viewBox="0 0 24 24"
            className="ml-2 h-5 w-5 shrink-0 text-muted"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.75"
            strokeLinecap="round"
            aria-hidden
          >
            <path d="M10 13a5 5 0 0 0 7.07 0l3-3a5 5 0 0 0-7.07-7.07l-1.5 1.5" />
            <path d="M14 11a5 5 0 0 0-7.07 0l-3 3a5 5 0 0 0 7.07 7.07l1.5-1.5" />
          </svg>
          <input
            ref={inputRef}
            type="text"
            inputMode="url"
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            value={link}
            onChange={(e) => setLink(e.target.value)}
            placeholder="Paste a Google Drive folder link"
            aria-label="Google Drive folder link"
            className="h-11 min-w-0 flex-1 bg-transparent px-2 text-[15px] outline-none placeholder:text-muted/70"
          />
          <button
            type="submit"
            disabled={pending}
            className="h-11 shrink-0 rounded-xl bg-accent px-4 font-medium text-accent-contrast transition hover:brightness-110 active:scale-[0.97] disabled:opacity-60 sm:px-6"
          >
            {pending ? 'Opening…' : (
              <>
                Open<span className="hidden sm:inline"> gallery</span>
              </>
            )}
          </button>
        </div>
      </form>

      <div className="mt-3 w-full max-w-2xl text-sm empty:hidden" role="status">
        {err?.code === 'needs_google_access' ? (
          <Notice title="This folder is private">
            <p>
              Sign in with the Google account the folder was shared with. Google will ask to let Pixels{' '}
              <span className="text-text">view</span> your Drive files. We only read the folders you paste and never
              change anything.
            </p>
            <a
              href={continueUrl}
              className="mt-3 inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2 font-medium text-accent-contrast hover:brightness-110"
            >
              Sign in with Google to open it
            </a>
          </Notice>
        ) : err?.code === 'account_no_access' ? (
          <Notice title="No access with this account">
            <p>
              <span className="text-text">{email}</span> can’t see this folder. Ask the owner to share it with you, or
              switch to the account it was shared with.
            </p>
            <a href={continueUrl} className="mt-2 inline-block text-accent hover:underline">
              Use a different Google account
            </a>
          </Notice>
        ) : error ? (
          <p className="text-muted">{err?.message ?? 'Something went wrong. Please try again.'}</p>
        ) : null}
      </div>
    </>
  )
}

// ---------- home for returning visitors ----------

function greeting() {
  const h = new Date().getHours()
  return h < 5 ? 'Up late' : h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening'
}

function ReturningHome({
  name,
  sources,
  form,
  focusInput,
}: {
  name: string | null
  sources: Source[]
  form: ReactNode
  focusInput: () => void
}) {
  const { data: albums } = useAlbums()
  const totalPhotos = sources.reduce((n, s) => n + s.itemCount, 0)
  const [featured, ...rest] = sources
  const stats = [
    plural(sources.length, 'folder'),
    plural(totalPhotos, 'photo'),
    albums ? plural(albums.length, 'album') : null,
  ].filter(Boolean)

  return (
    <div className="mx-auto max-w-6xl px-4 pt-6 pb-20 sm:px-6 sm:pt-14">
      {/* Greeting + add a folder */}
      <div className="flex flex-col gap-6 lg:flex-row lg:items-end lg:justify-between">
        <div>
          <h1 className="font-display text-3xl tracking-tight sm:text-5xl">
            {greeting()}
            {name ? `, ${name}` : ''}.
          </h1>
          <p className="mt-2 text-muted">{stats.join(' · ')}</p>
        </div>
        <div className="w-full lg:max-w-xl">{form}</div>
      </div>

      {/* Featured: most recent folder */}
      {featured && <FeaturedFolder source={featured} />}

      {/* Other folders */}
      <section className="mt-12">
        <SectionHead title="Your folders" to="/folders" more={sources.length > 1 ? 'All folders' : undefined} />
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4 lg:grid-cols-4">
          {rest.slice(0, 7).map((s) => (
            <CoverCard
              key={s.id}
              to={`/f/${s.id}`}
              cover={s.coverFileId}
              title={s.title}
              meta={
                s.status === 'ready'
                  ? `${plural(s.itemCount, 'photo')}${s.lastSyncedAt ? ` · ${relativeTime(s.lastSyncedAt)}` : ''}`
                  : statusLabel(s.status)
              }
              warn={s.status === 'error' || s.status === 'no_access'}
            />
          ))}
          <button
            onClick={focusInput}
            className="flex aspect-[4/3] flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed border-border text-sm text-muted transition hover:border-accent hover:text-accent"
          >
            <span className="text-2xl leading-none">+</span>
            Add a folder
          </button>
        </div>
      </section>

      {/* Albums */}
      <section className="mt-12">
        <SectionHead title="Albums" to="/albums" more={albums?.length ? 'All albums' : undefined} />
        {albums?.length ? (
          <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4">
            {albums.slice(0, 8).map((a) => (
              <CoverCard
                key={a.id}
                to={`/albums/${a.id}`}
                cover={a.coverFileId}
                title={a.title}
                meta={`${plural(a.itemCount, 'photo')}${a.activeLinks ? ' · shared' : ''}`}
              />
            ))}
          </div>
        ) : (
          <div className="flex flex-col items-start gap-1 rounded-2xl border border-border bg-surface p-6 sm:flex-row sm:items-center sm:gap-6">
            <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-surface-2 text-accent">
              <IconAlbum />
            </div>
            <div className="mt-3 sm:mt-0">
              <p className="font-medium">Make your first album</p>
              <p className="mt-0.5 text-sm text-muted">
                Open a folder, select your favorite shots (click, shift-click or drag), then choose{' '}
                <span className="text-text">Add to album</span>. Share it with a link when it’s ready.
              </p>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}

function FeaturedFolder({ source: s }: { source: Source }) {
  return (
    <Link
      to={`/f/${s.id}`}
      className="group relative mt-6 block h-64 overflow-hidden rounded-2xl bg-surface-2 sm:mt-10 sm:h-96 sm:rounded-3xl"
    >
      {s.coverFileId ? (
        <img
          src={`/api/media/${s.coverFileId}/thumb/preview`}
          alt=""
          className="absolute inset-0 h-full w-full object-cover transition duration-700 group-hover:scale-[1.03]"
        />
      ) : (
        <div className="absolute inset-0" style={{ background: 'linear-gradient(135deg,#fde68a,#f97316 50%,#7c2d12)' }} />
      )}
      <div className="absolute inset-0 bg-gradient-to-t from-black/75 via-black/20 to-transparent" />
      <div className="absolute inset-x-0 bottom-0 flex flex-col gap-4 p-6 text-white sm:flex-row sm:items-end sm:justify-between sm:p-8">
        <div className="min-w-0">
          <p className="text-xs font-medium tracking-wide text-white/70 uppercase">Jump back in</p>
          <h2 className="mt-1 truncate font-display text-3xl tracking-tight sm:text-6xl">{s.title}</h2>
          <p className="mt-1 text-sm text-white/80">
            {s.status === 'ready' ? plural(s.itemCount, 'photo') : statusLabel(s.status)}
            {s.lastSyncedAt ? ` · updated ${relativeTime(s.lastSyncedAt)}` : ''}
          </p>
        </div>
        <span className="inline-flex shrink-0 items-center gap-2 self-start rounded-full bg-white px-5 py-2.5 text-sm font-medium text-black transition group-hover:gap-3 sm:self-auto">
          Open gallery <span aria-hidden>→</span>
        </span>
      </div>
    </Link>
  )
}

function CoverCard({
  to,
  cover,
  title,
  meta,
  warn,
}: {
  to: string
  cover: string | null
  title: string
  meta: string
  warn?: boolean
}) {
  return (
    <Link to={to} className="group text-left">
      <div className="aspect-[4/3] overflow-hidden rounded-xl bg-surface-2">
        {cover && (
          <img
            src={`/api/media/${cover}/thumb/grid`}
            alt=""
            loading="lazy"
            className="h-full w-full object-cover transition duration-500 group-hover:scale-[1.04]"
          />
        )}
      </div>
      <p className="mt-2 truncate text-sm font-medium">{title}</p>
      <p className={`text-xs ${warn ? 'text-accent' : 'text-muted'}`}>{meta}</p>
    </Link>
  )
}

function SectionHead({ title, to, more }: { title: string; to: string; more?: string }) {
  return (
    <div className="mb-4 flex items-baseline justify-between">
      <h2 className="font-display text-2xl tracking-tight sm:text-3xl">{title}</h2>
      {more && (
        <Link to={to} className="text-sm text-muted hover:text-text">
          {more} →
        </Link>
      )}
    </div>
  )
}

const plural = (n: number, word: string) => `${n.toLocaleString()} ${word}${n === 1 ? '' : 's'}`

function Notice({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="rounded-xl border border-border bg-surface px-5 py-4 text-left text-muted">
      <p className="mb-1 font-medium text-text">{title}</p>
      {children}
    </div>
  )
}

// ---------- before / after illustration ----------

const driveRows = [
  ['IMG_20251214_093112.jpg', 'Rahul', '4.1 MB'],
  ['Screenshot_20251214-101544.png', 'Priya', '1.2 MB'],
  ['PXL_20251214_103402.jpg', 'Sam', '5.8 MB'],
  ['IMG_20251214_093112 (1).jpg', 'Priya', '4.1 MB'],
  ['IMG-20251214-WA0031.jpg', 'Aisha', '0.9 MB'],
  ['VID_20251214_174055.mp4', 'Rahul', '84 MB'],
  ['IMG_4471.HEIC', 'Sam', '2.7 MB'],
]

// Warm "photo" swatches; flex-grow approximates each photo's aspect ratio.
const tiles: { g: string; w: number }[][] = [
  [
    { g: 'linear-gradient(160deg,#fde68a,#f97316 55%,#9a3412)', w: 1.5 },
    { g: 'linear-gradient(180deg,#7dd3fc,#0ea5e9 50%,#fcd34d 51%,#f59e0b)', w: 1 },
    { g: 'linear-gradient(200deg,#bbf7d0,#16a34a 70%,#14532d)', w: 0.75 },
  ],
  [
    { g: 'linear-gradient(180deg,#fda4af,#fb7185 40%,#1e3a8a)', w: 0.75 },
    { g: 'linear-gradient(150deg,#fef3c7,#d6b98c 60%,#78716c)', w: 1.33 },
    { g: 'linear-gradient(170deg,#38bdf8,#0369a1 60%,#0c4a6e)', w: 1.5 },
  ],
]

function BeforeAfter() {
  return (
    <div className="grid items-stretch gap-4 md:grid-cols-[1fr_auto_1.2fr]">
      {/* Drive */}
      <div className="flex flex-col rounded-2xl border border-border bg-surface p-4 text-left">
        <p className="mb-3 text-xs font-medium tracking-wide text-muted uppercase">In Google Drive</p>
        <div className="flex-1 overflow-hidden rounded-lg border border-border/70">
          {driveRows.map(([name, who, size], i) => (
            <div
              key={i}
              className="grid grid-cols-[1fr_auto] gap-3 border-b border-border/60 px-3 py-2 text-[12px] last:border-0 sm:grid-cols-[1fr_4rem_3.5rem]"
            >
              <span className="flex min-w-0 items-center gap-2">
                <span className="h-3.5 w-3.5 shrink-0 rounded-sm bg-surface-2" />
                <span className="truncate font-mono text-[11px]">{name}</span>
              </span>
              <span className="hidden text-muted sm:block">{who}</span>
              <span className="text-right text-muted">{size}</span>
            </div>
          ))}
        </div>
        <p className="mt-3 text-xs text-muted">412 files · duplicates, screenshots, random names</p>
      </div>

      <div className="flex items-center justify-center text-muted" aria-hidden>
        <svg viewBox="0 0 24 24" className="h-6 w-6 rotate-90 md:rotate-0" fill="none" stroke="currentColor" strokeWidth="1.5">
          <path d="M5 12h14M13 6l6 6-6 6" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </div>

      {/* Pixels */}
      <div className="flex flex-col rounded-2xl border border-border bg-surface p-4 text-left shadow-sm">
        <p className="mb-3 text-xs font-medium tracking-wide text-accent uppercase">In Pixels</p>
        <div className="mb-2 flex items-baseline justify-between">
          <span className="font-display text-xl">Saturday, 14 December</span>
          <span className="text-xs text-muted">186 photos</span>
        </div>
        <p className="mb-2 text-xs text-muted">Morning at the beach · 9:31 am</p>
        <div className="space-y-1.5">
          {tiles.map((row, r) => (
            <div key={r} className="flex h-20 gap-1.5 sm:h-24">
              {row.map((t, i) => (
                <div key={i} className="relative rounded-md" style={{ background: t.g, flexGrow: t.w, flexBasis: 0 }}>
                  {r === 0 && i === 1 && (
                    <span className="absolute top-1.5 right-1.5 rounded-full bg-black/40 px-1.5 text-[10px] text-white">
                      ♥
                    </span>
                  )}
                  {r === 1 && i === 0 && (
                    <span className="absolute bottom-1.5 left-1.5 rounded bg-black/40 px-1 text-[10px] text-white">
                      0:42
                    </span>
                  )}
                </div>
              ))}
            </div>
          ))}
        </div>
        <p className="mt-3 text-xs text-muted">Sorted by day and moment · 37 duplicates and screenshots hidden</p>
      </div>
    </div>
  )
}

// ---------- small building blocks ----------

function SectionTitle({ eyebrow, title }: { eyebrow: string; title: string }) {
  return (
    <div className="text-center">
      <p className="text-xs font-medium tracking-wide text-accent uppercase">{eyebrow}</p>
      <h2 className="mt-2 font-display text-3xl tracking-tight sm:text-4xl">{title}</h2>
    </div>
  )
}

function Step({ n, title, children }: { n: number; title: string; children: ReactNode }) {
  return (
    <li className="rounded-2xl border border-border bg-bg p-6 text-left">
      <span className="flex h-8 w-8 items-center justify-center rounded-full bg-accent text-sm font-medium text-accent-contrast">
        {n}
      </span>
      <h3 className="mt-4 font-medium">{title}</h3>
      <p className="mt-1.5 text-sm text-muted">{children}</p>
    </li>
  )
}

function Feature({ icon, title, children }: { icon: ReactNode; title: string; children: ReactNode }) {
  return (
    <div className="text-left">
      <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-surface-2 text-accent">{icon}</div>
      <h3 className="mt-4 font-medium">{title}</h3>
      <p className="mt-1.5 text-sm text-muted">{children}</p>
    </div>
  )
}

function Faq({ q, children }: { q: string; children: ReactNode }) {
  return (
    <details className="group py-4 text-left">
      <summary className="flex cursor-pointer list-none items-center justify-between gap-4 font-medium [&::-webkit-details-marker]:hidden">
        {q}
        <span className="text-muted transition group-open:rotate-45">+</span>
      </summary>
      <p className="mt-2 text-sm text-muted">{children}</p>
    </details>
  )
}

// ---------- icons (24px stroke) ----------

function Svg({ children }: { children: ReactNode }) {
  return (
    <svg
      viewBox="0 0 24 24"
      className="h-5 w-5"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.75"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden
    >
      {children}
    </svg>
  )
}
const IconCalendar = () => (
  <Svg>
    <rect x="3" y="5" width="18" height="16" rx="2" />
    <path d="M3 10h18M8 3v4M16 3v4" />
  </Svg>
)
const IconLayers = () => (
  <Svg>
    <path d="M12 3 2 8l10 5 10-5-10-5Z" />
    <path d="m2 16 10 5 10-5M2 12l10 5 10-5" />
  </Svg>
)
const IconExpand = () => (
  <Svg>
    <path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7" />
  </Svg>
)
const IconAlbum = () => (
  <Svg>
    <rect x="3" y="3" width="18" height="18" rx="2" />
    <circle cx="9" cy="9" r="2" />
    <path d="m21 15-5-5L5 21" />
  </Svg>
)
const IconLink = () => (
  <Svg>
    <path d="M10 13a5 5 0 0 0 7.07 0l3-3a5 5 0 0 0-7.07-7.07l-1.5 1.5" />
    <path d="M14 11a5 5 0 0 0-7.07 0l-3 3a5 5 0 0 0 7.07 7.07l1.5-1.5" />
  </Svg>
)
const IconRefresh = () => (
  <Svg>
    <path d="M21 12a9 9 0 0 1-15.5 6.2L3 16M3 12a9 9 0 0 1 15.5-6.2L21 8" />
    <path d="M21 3v5h-5M3 21v-5h5" />
  </Svg>
)
const IconShield = () => (
  <Svg>
    <path d="M12 3 4 6v6c0 4.5 3.4 8.3 8 9 4.6-.7 8-4.5 8-9V6l-8-3Z" />
    <path d="m9 12 2 2 4-4" />
  </Svg>
)
