export const MIN_PASSWORD_LENGTH = 8

export type Strength = { score: 1 | 2 | 3 | 4; label: string }

export function passwordStrength(password: string): Strength {
  const length = password.length
  const classes = [/[a-z]/, /[A-Z]/, /[0-9]/, /[^a-zA-Z0-9]/].filter((re) => re.test(password)).length
  if (length < MIN_PASSWORD_LENGTH) return { score: 1, label: 'Too short' }
  if (length >= 16 || (length >= 12 && classes >= 3)) return { score: 4, label: 'Strong' }
  if (length >= 12 || (length >= 10 && classes >= 3)) return { score: 3, label: 'Good' }
  if (classes >= 2) return { score: 2, label: 'Fair' }
  return { score: 1, label: 'Weak' }
}
