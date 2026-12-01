import { create } from 'zustand'

export type ThemeChoice = 'system' | 'light' | 'dark'

const KEY = 'pv-theme'

function read(): ThemeChoice {
  try {
    const v = localStorage.getItem(KEY)
    if (v === 'light' || v === 'dark') return v
  } catch {
    /* storage unavailable */
  }
  return 'system'
}

function apply(choice: ThemeChoice) {
  const root = document.documentElement
  if (choice === 'system') root.removeAttribute('data-theme')
  else root.setAttribute('data-theme', choice)
}

type ThemeState = { theme: ThemeChoice; setTheme: (t: ThemeChoice) => void }

export const useTheme = create<ThemeState>((set) => {
  const initial = read()
  apply(initial)
  return {
    theme: initial,
    setTheme: (theme) => {
      apply(theme)
      try {
        localStorage.setItem(KEY, theme)
      } catch {
        /* ignore */
      }
      set({ theme })
    },
  }
})
