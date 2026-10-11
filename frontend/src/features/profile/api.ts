import { apiGet, apiPatch } from '@/lib/http'

import type { Profile, ProfileUpdate } from './types'

export const getProfile = () => apiGet<Profile>('/me/profile')
export const updateProfile = (update: ProfileUpdate) => apiPatch<Profile>('/me/profile', update)
