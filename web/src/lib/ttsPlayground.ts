export type TTSAudioExtension = 'wav' | 'mp3' | 'ogg'

export function getTTSAudioExtension(providerId: string, mime = ''): TTSAudioExtension {
  if (/audio\/(x-)?wav/i.test(mime)) return 'wav'
  if (/audio\/(mpeg|mp3)/i.test(mime)) return 'mp3'
  if (/audio\/ogg/i.test(mime)) return 'ogg'
  return providerId === 'gemini' ? 'wav' : 'mp3'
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

export function buildTTSCurl(endpoint: string, key: string, body: Record<string, unknown>, format: 'mp3' | 'json', extension: TTSAudioExtension): string {
  const payload = format === 'json' ? { ...body, response_format: 'json' } : body
  const quoted = JSON.stringify(payload).replaceAll("'", "'\\''")
  const lines = [
    `curl -X POST ${endpoint.replace(/\/$/, '')}/v1/audio/speech`,
    '  -H "Content-Type: application/json"',
    `  -H "Authorization: Bearer ${key}"`,
    `  -d '${quoted}'`,
  ]
  if (format !== 'json') lines.push(`  --output speech.${extension}`)
  return lines.join(' \\\n')
}

// Language names match the reference UI; Gemini is instructed through its text input.
export const GEMINI_TTS_LANGUAGES = [
  'Afrikaans','Arabic','Bulgarian','Bengali','Bosnian','Catalan','Czech','Welsh','Danish','German','Greek','English','Esperanto','Spanish','Estonian','Finnish','French','Gujarati','Hindi','Croatian','Hungarian','Armenian','Indonesian','Icelandic','Italian','Japanese','Javanese','Khmer','Kannada','Korean','Latin','Latvian','Macedonian','Malayalam','Marathi','Myanmar (Burmese)','Nepali','Dutch','Norwegian','Polish','Portuguese','Romanian','Russian','Sinhala','Slovak','Albanian','Serbian','Sundanese','Swedish','Swahili','Tamil','Telugu','Thai','Filipino','Turkish','Ukrainian','Urdu','Vietnamese','Chinese (Simplified)','Chinese (Traditional)',
]
