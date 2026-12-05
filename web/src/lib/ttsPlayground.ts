export type TTSAudioExtension = 'wav' | 'mp3' | 'ogg'
export type TTSResponseFormat = 'mp3' | 'json' | 'wav' | 'pcm'

export function getTTSAudioExtension(providerId: string, mime = ''): TTSAudioExtension {
  if (/audio\/(x-)?wav/i.test(mime)) return 'wav'
  if (/audio\/(mpeg|mp3)/i.test(mime)) return 'mp3'
  if (/audio\/ogg/i.test(mime)) return 'ogg'
  return providerId === 'gemini' || providerId === 'ollama-local' ? 'wav' : 'mp3'
}

// pcmToWavBlob wraps raw 16-bit PCM samples in a WAV header so the browser
// <audio> tag can play them. Port of the MIBP TtsExampleCard helper: Ollama's
// Phonon TTS answers pcm at 24000 Hz, mono, 16-bit, and the dashboard previews
// it by wrapping the bytes instead of asking the gateway to transcode.
export function pcmToWavBlob(pcmArrayBuffer: ArrayBuffer, sampleRate = 24000, numChannels = 1): Blob {
  const bytesPerSample = 2 // 16-bit
  const blockAlign = numChannels * bytesPerSample
  const byteRate = sampleRate * blockAlign
  const dataSize = pcmArrayBuffer.byteLength
  const buffer = new ArrayBuffer(44 + dataSize)
  const view = new DataView(buffer)

  function writeString(offset: number, text: string) {
    for (let i = 0; i < text.length; i++) view.setUint8(offset + i, text.charCodeAt(i))
  }

  writeString(0, 'RIFF')
  view.setUint32(4, 36 + dataSize, true)
  writeString(8, 'WAVE')
  writeString(12, 'fmt ')
  view.setUint32(16, 16, true)
  view.setUint16(20, 1, true) // PCM format
  view.setUint16(22, numChannels, true)
  view.setUint32(24, sampleRate, true)
  view.setUint32(28, byteRate, true)
  view.setUint16(32, blockAlign, true)
  view.setUint16(34, 16, true) // 16-bit
  writeString(36, 'data')
  view.setUint32(40, dataSize, true)

  new Uint8Array(buffer, 44).set(new Uint8Array(pcmArrayBuffer))
  return new Blob([buffer], { type: 'audio/wav' })
}

export function buildTTSBody(providerId: string, model: string, input: string, language: string, style: string): Record<string, string> {
  const body: Record<string, string> = { model, input }
  if (language) {
    body.language = language
    if (providerId === 'gemini') body.input = `Speak in ${language}:\n${input}`
  }
  if (style.trim()) body.style = style.trim()
  return body
}

export function buildTTSCurl(endpoint: string, key: string, body: Record<string, unknown>, format: TTSResponseFormat, extension: TTSAudioExtension): string {
  const payload = format === 'mp3' ? body : { ...body, response_format: format }
  const quoted = JSON.stringify(payload).replaceAll("'", "'\\''")
  const lines = [
    `curl -X POST ${endpoint.replace(/\/$/, '')}/v1/audio/speech`,
    '  -H "Content-Type: application/json"',
    `  -H "Authorization: Bearer ${key}"`,
    `  -d '${quoted}'`,
  ]
  if (format !== 'json') lines.push(`  --output speech.${format === 'pcm' ? 'pcm' : extension}`)
  return lines.join(' \\\n')
}

// Language names match the reference UI; Gemini is instructed through its text input.
export const GEMINI_TTS_LANGUAGES = [
  'Afrikaans','Arabic','Bulgarian','Bengali','Bosnian','Catalan','Czech','Welsh','Danish','German','Greek','English','Esperanto','Spanish','Estonian','Finnish','French','Gujarati','Hindi','Croatian','Hungarian','Armenian','Indonesian','Icelandic','Italian','Japanese','Javanese','Khmer','Kannada','Korean','Latin','Latvian','Macedonian','Malayalam','Marathi','Myanmar (Burmese)','Nepali','Dutch','Norwegian','Polish','Portuguese','Romanian','Russian','Sinhala','Slovak','Albanian','Serbian','Sundanese','Swedish','Swahili','Tamil','Telugu','Thai','Filipino','Turkish','Ukrainian','Urdu','Vietnamese','Chinese (Simplified)','Chinese (Traditional)',
]
