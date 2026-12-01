import { lazy, Suspense } from 'react'
import { Navigate, Route, Routes } from 'react-router-dom'
import { Layout } from './components/Layout'
import { Landing } from './pages/Landing'

// Each page loads its own code on first visit (keeps the first load small: the viewer
// and drag-and-drop libraries only download when a page needs them).
const Album = lazy(() => import('./pages/Album').then((m) => ({ default: m.Album })))
const Albums = lazy(() => import('./pages/Albums').then((m) => ({ default: m.Albums })))
const Folder = lazy(() => import('./pages/Folder').then((m) => ({ default: m.Folder })))
const Folders = lazy(() => import('./pages/Folders').then((m) => ({ default: m.Folders })))
const Links = lazy(() => import('./pages/Links').then((m) => ({ default: m.Links })))
const Settings = lazy(() => import('./pages/Settings').then((m) => ({ default: m.Settings })))
const SharedAlbum = lazy(() => import('./pages/SharedAlbum').then((m) => ({ default: m.SharedAlbum })))

function PageLoading() {
  return <div className="mx-auto mt-24 h-1 w-24 animate-pulse rounded-full bg-surface-2" aria-label="Loading" />
}

export default function App() {
  return (
    <Suspense fallback={<PageLoading />}>
      <Routes>
        {/* Public share links: minimal page, no app navigation. */}
        <Route path="s/:token" element={<SharedAlbum />} />
        <Route element={<Layout />}>
          <Route index element={<Landing />} />
          <Route path="folders" element={<Folders />} />
          <Route path="library" element={<Navigate to="/folders" replace />} />
          <Route path="f/:id" element={<Folder />} />
          <Route path="albums" element={<Albums />} />
          <Route path="albums/:id" element={<Album />} />
          <Route path="links" element={<Links />} />
          <Route path="settings" element={<Settings />} />
          <Route path="*" element={<p className="px-6 py-24 text-center text-muted">Page not found.</p>} />
        </Route>
      </Routes>
    </Suspense>
  )
}
