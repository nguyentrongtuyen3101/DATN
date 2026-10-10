import { useSyncExternalStore } from 'react'

export type Theme = 'light' | 'dark'

// Trùng với script chống nháy màu trong index.html
const STORAGE_KEY = 'orcavision-theme'
const darkQuery = window.matchMedia('(prefers-color-scheme: dark)')

function readStored(): Theme | null {
  try {
    const value = localStorage.getItem(STORAGE_KEY)
    return value === 'light' || value === 'dark' ? value : null
  } catch {
    return null // localStorage bị chặn (chế độ riêng tư...)
  }
}

let current: Theme = readStored() ?? (darkQuery.matches ? 'dark' : 'light')
const listeners = new Set<() => void>()

function apply(theme: Theme) {
  current = theme
  document.documentElement.classList.toggle('dark', theme === 'dark')
  document.documentElement.style.colorScheme = theme
  listeners.forEach((notify) => notify())
}

export function setTheme(theme: Theme) {
  try {
    localStorage.setItem(STORAGE_KEY, theme)
  } catch {
    // vẫn đổi giao diện cho phiên hiện tại
  }
  apply(theme)
}

// Người dùng chưa tự chọn -> đi theo cài đặt sáng / tối của hệ điều hành
darkQuery.addEventListener('change', (e) => {
  if (!readStored()) apply(e.matches ? 'dark' : 'light')
})

function subscribe(notify: () => void) {
  listeners.add(notify)
  return () => listeners.delete(notify)
}

export function useTheme() {
  const theme = useSyncExternalStore(subscribe, () => current)
  return {
    theme,
    setTheme,
    toggleTheme: () => setTheme(theme === 'dark' ? 'light' : 'dark'),
  }
}
