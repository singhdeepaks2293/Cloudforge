import { describe, expect, it } from 'vitest'

import { fidelityTone, formatMegabytes, severityTone, titleCase } from './format'

describe('format helpers', () => {
  it('maps fidelity to a badge tone', () => {
    expect(fidelityTone('REAL')).toBe('ok')
    expect(fidelityTone('PARTIAL')).toBe('warn')
    expect(fidelityTone('SIMULATED')).toBe('warn')
    expect(fidelityTone('UNSUPPORTED')).toBe('bad')
    expect(fidelityTone('SOMETHING_NEW')).toBe('neutral')
  })

  it('maps severity to a badge tone', () => {
    expect(severityTone('info')).toBe('ok')
    expect(severityTone('warning')).toBe('warn')
    expect(severityTone('error')).toBe('bad')
    expect(severityTone('unknown')).toBe('neutral')
  })

  it('title-cases machine identifiers', () => {
    expect(titleCase('API_EMULATED')).toBe('Api Emulated')
    expect(titleCase('active-labs')).toBe('Active Labs')
    expect(titleCase('ready')).toBe('Ready')
  })

  it('formats memory in MiB and GiB', () => {
    expect(formatMegabytes(512)).toBe('512 MiB')
    expect(formatMegabytes(1024)).toBe('1 GiB')
    expect(formatMegabytes(1536)).toBe('1.5 GiB')
  })
})
