// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// ZCode bonus-voucher presentation helpers (port of serenhope's
// /api/providers/glm/bonus claim outcomes). Kept as pure functions so they
// are unit testable — the QuotaTrackerView component holds only the state
// machine.

export interface ZCodeBonusClaimView {
  ok?: boolean
  code?: number
  message?: string
  error?: string
  alreadyClaimed?: boolean
  verifyRequired?: boolean
}

export type ZCodeBonusClaimKind =
  | 'success'
  | 'alreadyClaimed'
  | 'exhausted'
  | 'verifyRequired'
  | 'error'

// classifyZCodeBonusClaim sorts a claim response into the one outcome the
// modal renders. The code is the authority, not the ok flag: 1003 answers
// ok:true (the plan is already yours, nothing failed), while 1005 and 3007
// are distinct failures with different next steps.
export function classifyZCodeBonusClaim(result: ZCodeBonusClaimView): {
  kind: ZCodeBonusClaimKind
  message: string
} {
  if (result.verifyRequired || result.code === 3007) {
    return {
      kind: 'verifyRequired',
      message:
        result.error ||
        result.message ||
        'Aliyun verification challenge required.',
    }
  }
  if (result.alreadyClaimed || result.code === 1003) {
    return {
      kind: 'alreadyClaimed',
      message:
        result.message ||
        'This bonus plan has already been claimed for your account.',
    }
  }
  if (result.code === 1005) {
    return {
      kind: 'exhausted',
      message:
        result.error ||
        result.message ||
        'Quota for this campaign has been exhausted.',
    }
  }
  if (result.ok) {
    return {
      kind: 'success',
      message: result.message || 'Bonus plan successfully claimed!',
    }
  }
  return {
    kind: 'error',
    message: result.error || result.message || 'Claim failed.',
  }
}

// formatZCodeBonusGrants renders the grant size a plan carries. A plan
// without a numeric grant shows nothing — the row falls back to the plan
// description instead of printing a misleading zero.
export function formatZCodeBonusGrants(grants: number | undefined | null): string {
  if (typeof grants !== 'number' || !Number.isFinite(grants) || grants <= 0) return ''
  return grants.toLocaleString('en-US')
}

// formatZCodeBonusEndsAt renders a plan's end bound as a short date, or null
// when the plan carries no end — an open-ended plan shows no countdown.
export function formatZCodeBonusEndsAt(
  endsAt: string | undefined | null,
  locale?: string,
): string | null {
  if (!endsAt) return null
  const date = new Date(endsAt)
  if (!Number.isFinite(date.getTime())) return null
  return date.toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' })
}
