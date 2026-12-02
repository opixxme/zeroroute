import { test } from 'node:test'
import assert from 'node:assert/strict'
import { buildTTSBody, buildTTSCurl, getTTSAudioExtension } from '../src/lib/ttsPlayground.ts'

test('Gemini language selection changes the submitted speech instruction', () => {
 assert.deepEqual(buildTTSBody('gemini','gemini/gemini-3.1-flash-tts-preview/Zephyr','Halo','Indonesian',''), {
  model:'gemini/gemini-3.1-flash-tts-preview/Zephyr',input:'Speak in Indonesian:\nHalo',language:'Indonesian'
 })
 assert.equal(buildTTSBody('gemini','gemini/model/Zephyr','Halo','','').input,'Halo')
 assert.equal(buildTTSBody('openai','openai/tts-1/alloy','Hello','Indonesian','').input,'Hello')
})

test('Gemini examples use WAV filenames and JSON requests carry response_format', () => {
 assert.equal(getTTSAudioExtension('gemini'),'wav')
 assert.equal(getTTSAudioExtension('openai'),'mp3')
 const binary=buildTTSCurl('http://10.0.0.113:20128','YOUR_KEY',{model:'gemini/model/Zephyr',input:"It's a test"},'mp3','wav')
 assert.ok(binary.includes('http://10.0.0.113:20128/v1/audio/speech'))
 assert.ok(binary.includes('--output speech.wav'))
 assert.ok(!binary.includes('10.0.0.1:20128'))
 assert.ok(binary.includes("'\\''"))
 const json=buildTTSCurl('http://localhost:20128','YOUR_KEY',{model:'gemini/model/Zephyr',input:'Halo'},'json','wav')
 assert.ok(json.includes('"response_format":"json"'))
 assert.ok(!json.includes('--output'))
})

test('Server MIME type determines actual downloaded extension', () => {
 assert.equal(getTTSAudioExtension('gemini','audio/mpeg'),'mp3')
 assert.equal(getTTSAudioExtension('openai','audio/wav'),'wav')
 assert.equal(getTTSAudioExtension('gemini','audio/ogg'),'ogg')
})
