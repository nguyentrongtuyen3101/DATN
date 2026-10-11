// Khớp handler.ProfileResponse của backend_core - hồ sơ lưu trên Entra (Microsoft Graph), backend không lưu DB
export type InvestmentMarket = 'stock' | 'crypto' | 'both'
export type InvestmentExperience = 'beginner' | 'intermediate' | 'expert'
export type RiskAppetite = 'low' | 'medium' | 'high'
export type Gender = 'male' | 'female' | 'other' | 'undisclosed'

export type ProfileOptions = {
  markets: InvestmentMarket[]
  experiences: InvestmentExperience[]
  risks: RiskAppetite[]
  genders: Gender[]
  provinces: string[]
  avatars: string[] // mã avatar mặc định, ảnh ở /avatars/<mã>.png
}

export type Profile = {
  displayName: string
  email: string
  signInMethods: string[] // "email", "google"...
  createdAt: string | null
  city: string // '' = chưa điền
  investmentMarket: InvestmentMarket | ''
  investmentExperience: InvestmentExperience | ''
  riskAppetite: RiskAppetite | ''
  gender: Gender | ''
  birthYear: number | null
  emailOptIn: boolean | null
  avatarId: string // '' = chưa chọn (dùng Gravatar / chữ cái đầu)
  options: ProfileOptions
}

/** Trường không gửi = giữ nguyên; '' / birthYear 0 = xoá giá trị. */
export type ProfileUpdate = Partial<{
  displayName: string
  city: string
  investmentMarket: string
  investmentExperience: string
  riskAppetite: string
  gender: string
  birthYear: number
  emailOptIn: boolean
  avatarId: string
}>
