export const SHOP_KIND_ICON: Partial<Record<ShopKind, string>> = {
  profile_about: 'lucide:notebook-pen',
  redeem_code: 'lucide:ticket-percent'
}

export const SHOP_STAGE_TINT: Record<ShopKind, string> = {
  avatar_frame: 'bg-secondary-50',
  profile_background: 'bg-default-100',
  profile_about: 'bg-primary-50',
  redeem_code: 'bg-warning-50'
}

export interface ShopShelf {
  key: string
  icon: string
  tint: string
}

export const SHOP_SHELVES: ShopShelf[] = [
  {
    key: 'codes',
    icon: 'lucide:ticket-percent',
    tint: 'bg-warning-100 text-warning-600'
  },
  {
    key: 'perks',
    icon: 'lucide:sparkles',
    tint: 'bg-primary-100 text-primary-600'
  },
  {
    key: 'cosmetics',
    icon: 'lucide:shirt',
    tint: 'bg-secondary-100 text-secondary-600'
  }
]

export const SHOP_KIND_SHELF: Record<ShopKind, string> = {
  redeem_code: 'codes',
  profile_about: 'perks',
  avatar_frame: 'cosmetics',
  profile_background: 'cosmetics'
}

export const SHOP_SITE_SHELF_TINT = 'bg-info-100 text-info-600'

export const SHOP_SLOTS: readonly ShopSlot[] = [
  'avatar_frame',
  'profile_background'
]

export const PROFILE_ABOUT_MAX = 500
