// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, it } from 'bun:test'
import { getTTSAudioExtension, pcmToWavBlob } from './ttsPlayground'

describe('pcmToWavBlob', () => {
  it('wraps raw 16-bit PCM in a playable WAV header', async () => {
    const pcm = new Uint8Array([0x01, 0x00, 0xff, 0x7f]).buffer
    const blob = pcmToWavBlob(pcm)
    expect(blob.type).toBe('audio/wav')
    expect(blob.size).toBe(44 + 4)

    const bytes = new Uint8Array(await blob.arrayBuffer())
    const text = (off: number, len: number) => new TextDecoder().decode(bytes.slice(off, off + len))
    const u32 = (off: number) => new DataView(bytes.buffer).getUint32(off, true)
    const u16 = (off: number) => new DataView(bytes.buffer).getUint16(off, true)

    expect(text(0, 4)).toBe('RIFF')
    expect(u32(4)).toBe(36 + 4)
    expect(text(8, 4)).toBe('WAVE')
    expect(text(12, 4)).toBe('fmt ')
    expect(u32(16)).toBe(16)
    expect(u16(20)).toBe(1) // PCM
    expect(u16(22)).toBe(1) // mono
    expect(u32(24)).toBe(24000) // Phonon sample rate
    expect(u32(28)).toBe(24000 * 2) // byte rate
    expect(u16(32)).toBe(2) // block align
    expect(u16(34)).toBe(16) // bits per sample
    expect(text(36, 4)).toBe('data')
    expect(u32(40)).toBe(4)
    expect(bytes.slice(44)).toEqual(new Uint8Array([0x01, 0x00, 0xff, 0x7f]))
  })

  it('honours an explicit sample rate and channel count', async () => {
    const blob = pcmToWavBlob(new ArrayBuffer(0), 16000, 2)
    const view = new DataView(await blob.arrayBuffer())
    expect(view.getUint32(24, true)).toBe(16000)
    expect(view.getUint16(22, true)).toBe(2)
    expect(view.getUint32(28, true)).toBe(16000 * 2 * 2)
  })
})

describe('getTTSAudioExtension', () => {
  it('maps pcm-adjacent providers to wav, not mp3', () => {
    expect(getTTSAudioExtension('ollama-local')).toBe('wav')
    expect(getTTSAudioExtension('gemini')).toBe('wav')
    expect(getTTSAudioExtension('openai')).toBe('mp3')
    expect(getTTSAudioExtension('openai', 'audio/pcm')).toBe('mp3')
  })
})
