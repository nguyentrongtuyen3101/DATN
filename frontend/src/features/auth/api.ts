import { apiGet } from '@/lib/http'

import type { CurrentUser } from './types'

export const getMe = () => apiGet<CurrentUser>('/me')
