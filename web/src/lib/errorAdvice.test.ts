import { expect, it } from 'bun:test'
import { errorAdvice } from './errorAdvice'

it('suggests a next step without assuming a cause for unknown failures', () => {
  expect(errorAdvice(401)).toContain('reconnect')
  expect(errorAdvice(403)).toContain('permissions')
  expect(errorAdvice(429)).toContain('quota')
  expect(errorAdvice(504)).toContain('timeout')
  expect(errorAdvice(502)).toContain('service status')
  expect(errorAdvice()).toBe(errorAdvice(0))
  expect(errorAdvice()).toContain('request details')
})
