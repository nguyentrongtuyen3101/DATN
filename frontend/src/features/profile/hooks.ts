import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { getProfile, updateProfile } from './api'
import type { ProfileUpdate } from './types'

export const profileKeys = {
  profile: ['profile'] as const,
}

/** Hồ sơ trên Entra; enabled = người dùng đã đăng nhập (role user). */
export function useProfile(enabled: boolean) {
  return useQuery({
    queryKey: profileKeys.profile,
    queryFn: getProfile,
    enabled,
    staleTime: 5 * 60_000,
  })
}

export function useUpdateProfile() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (update: ProfileUpdate) => updateProfile(update),
    onSuccess: (profile) => queryClient.setQueryData(profileKeys.profile, profile),
  })
}

/**
 * URL ảnh Gravatar theo email (Entra External ID không lưu được ảnh đại diện). d=404: người chưa có Gravatar thì
 * ảnh lỗi -> Avatar tự hiện chữ cái đầu. Băm SHA-256 email đã chuẩn hoá theo quy định của Gravatar.
 */
export function useGravatar(email: string | undefined, size = 128) {
  const normalized = email?.trim().toLowerCase() ?? ''
  const { data } = useQuery({
    queryKey: ['gravatar', normalized, size],
    queryFn: async () => {
      const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(normalized))
      const hash = Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join(
        '',
      )
      return `https://gravatar.com/avatar/${hash}?s=${size}&d=404`
    },
    enabled: normalized.includes('@'),
    staleTime: Infinity,
  })
  return data ?? null
}
