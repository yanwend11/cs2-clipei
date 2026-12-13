// Bridge to the Go backend (Wails bindings). When running in a plain
// browser for development, falls back to synthetic sample data so the
// layout can be checked — that data never ships in the desktop app,
// where window.go is always present.
const backend = () => window.go?.main?.App

export const isDesktop = () => Boolean(backend())

const sampleState = {
  version: '0.32.0',
  library: [],
  settings: { outputDir: '', cs2Path: '', pre: 5, post: 3, multiGap: 8, mergeGap: 2, hudPreset: 'pov', killfeed: true, xray: false, width: 1920, height: 1080, fps: 60, quality: 'equilibrada', encoder: 'x264', displayMode: 'fullscreen', concat: true },
  setup: {
    cs2: { name: 'Counter-Strike 2', installed: false, path: '', version: '', detail: '' },
    hlae: { name: 'HLAE', installed: false, path: '', version: '2.193.2', detail: '' },
    ffmpeg: { name: 'FFmpeg', installed: false, path: '', version: '9.1', detail: '' },
    dataDir: '', toolsDir: '',
  },
  jobs: [],
}

export async function getState() {
  if (!isDesktop()) return structuredClone(sampleState)
  return backend().GetState()
}

export async function importDemo() {
  if (!isDesktop()) throw new Error('Importação disponível no app desktop.')
  return backend().ImportDemoDialog()
}

export async function removeDemo(id) {
  if (isDesktop()) await backend().RemoveDemo(id)
}

export async function generateSequences(demoId, steamId, filter) {
  if (!isDesktop()) return { playerName: '', playerSteamId: steamId, totalSeconds: 0, sequences: [] }
  return backend().GenerateSequencesFiltered(demoId, steamId, filter || { rounds: [], minKillsPerRound: 0, minKillsPerClip: 0 })
}

export async function installTools() {
  if (!isDesktop()) throw new Error('Setup disponível no app desktop.')
  return backend().InstallTools()
}

export async function saveSettings(s) {
  if (isDesktop()) return backend().SaveSettings(s)
  return s
}

export async function chooseOutputDir() {
  if (!isDesktop()) return sampleState.settings.outputDir
  return backend().ChooseOutputDir()
}

export async function chooseCS2Path() {
  if (!isDesktop()) return sampleState.setup
  return backend().ChooseCS2Path()
}

export async function startRender(req) {
  if (!isDesktop()) throw new Error('Render disponível no app desktop.')
  return backend().StartRender(req)
}

export async function startRenderBatch(req) {
  if (!isDesktop()) throw new Error('Render disponível no app desktop.')
  return backend().StartRenderBatch(req)
}

export async function getMapRadar(map) {
  if (!isDesktop()) return { map, hasGeo: false, sections: [], detail: 'Radar disponível no app desktop.' }
  return backend().GetMapRadar(map)
}

export async function listWeaponIcons() {
  if (!isDesktop()) return {}
  return backend().ListWeaponIcons()
}

export async function listSkinCatalog() {
  if (!isDesktop()) return []
  return backend().ListSkinCatalog()
}

export async function listStickerCatalog() {
  if (!isDesktop()) return []
  return backend().ListStickerCatalog()
}

export async function listCharmCatalog() {
  if (!isDesktop()) return []
  return backend().ListCharmCatalog()
}

export async function listFaceitMatches(nickname, apiKey) {
  if (!isDesktop()) throw new Error('FACEIT disponível no app desktop.')
  return backend().ListFaceitMatches(nickname, apiKey)
}

export async function getFaceitMatchStats(matchId, nickname, apiKey) {
  if (!isDesktop()) throw new Error('FACEIT disponível no app desktop.')
  return backend().GetFaceitMatchStats(matchId, nickname, apiKey)
}

export async function openFaceitMatch(url) {
  if (isDesktop()) return backend().OpenFaceitMatch(url)
}

export async function openFaceitDevPortal() {
  if (isDesktop()) return backend().OpenFaceitDevPortal()
}

export async function chooseFaceitDownloadDir() {
  if (!isDesktop()) return ''
  return backend().ChooseFaceitDownloadDir()
}

export async function startFaceitWatch(matchId) {
  if (!isDesktop()) throw new Error('FACEIT disponível no app desktop.')
  return backend().StartFaceitWatch(matchId)
}

export async function downloadFaceitDemoAuto(url, matchId) {
  if (!isDesktop()) throw new Error('FACEIT disponível no app desktop.')
  return backend().DownloadFaceitDemoAuto(url, matchId)
}

export async function cancelFaceitAutoDownload() {
  if (isDesktop()) await backend().CancelFaceitAutoDownload()
}

export async function cancelFaceitWatch() {
  if (isDesktop()) await backend().CancelFaceitWatch()
}

export async function downloadFaceitURL(url, matchId) {
  if (!isDesktop()) throw new Error('FACEIT disponível no app desktop.')
  return backend().DownloadFaceitURL(url, matchId)
}

export async function cancelFaceitDownload() {
  if (isDesktop()) await backend().CancelFaceitDownload()
}

export async function chooseMusicFile() {
  if (!isDesktop()) return ''
  return backend().ChooseMusicFile()
}

export async function listRenderedClips() {
  if (!isDesktop()) return []
  return backend().ListRenderedClips()
}

export async function chooseClipFiles() {
  if (!isDesktop()) return []
  return backend().ChooseClipFiles()
}

export async function analyzeMusic(path) {
  if (!isDesktop()) throw new Error('Análise disponível no app desktop.')
  return backend().AnalyzeMusic(path)
}

export async function planMusicOrder(clips, musicPath, beatBpm, beatOffsetMs) {
  if (!isDesktop()) throw new Error('Ordem pela música disponível no app desktop.')
  return backend().PlanMusicOrder(clips, musicPath, beatBpm || 0, beatOffsetMs || 0)
}
export async function startCompilation(req) {
  if (!isDesktop()) throw new Error('Compilação disponível no app desktop.')
  return backend().StartCompilation(req)
}

export async function youtubeStatus() {
  if (!isDesktop()) return { configured: false, connected: false, channelTitle: '', detail: '' }
  return backend().YoutubeStatus()
}

export async function startYoutubeAuth() {
  if (!isDesktop()) throw new Error('YouTube disponível no app desktop.')
  return backend().StartYoutubeAuth()
}

export async function disconnectYoutube() {
  if (!isDesktop()) return youtubeStatus()
  return backend().DisconnectYoutube()
}

export async function youtubeSuggestion(path) {
  if (!isDesktop()) return { title: '', description: '', tags: '', thumbnailPath: '', thumbnailPreview: '' }
  return backend().YoutubeSuggestion(path)
}

export async function startYoutubeUpload(req) {
  if (!isDesktop()) throw new Error('YouTube disponível no app desktop.')
  return backend().StartYoutubeUpload(req)
}

export async function cancelRender(jobId) {
  if (isDesktop()) await backend().CancelRender(jobId)
}

// Modo captura para o vídeo de apresentação: o backend cria a
// pasta, fotografa a janela real e grava o manifesto. Nada é
// enviado — só gera a pasta local.
export async function startPromoCapture() {
  if (!isDesktop()) throw new Error('Modo captura disponível no app desktop.')
  return backend().StartPromoCapture()
}

export async function capturePromoScreen(screen) {
  if (!isDesktop()) throw new Error('Modo captura disponível no app desktop.')
  return backend().CapturePromoScreen(screen)
}

export async function finishPromoCapture(shots, skipped) {
  if (!isDesktop()) throw new Error('Modo captura disponível no app desktop.')
  return backend().FinishPromoCapture(shots, skipped)
}

export function windowSize() {
  return window.runtime?.WindowGetSize ? window.runtime.WindowGetSize() : Promise.resolve(null)
}

export function setWindowSize(w, h) {
  window.runtime?.WindowSetSize?.(w, h)
}

export function onEvent(name, cb) {
  if (window.runtime?.EventsOn) return window.runtime.EventsOn(name, cb)
  return () => {}
}

export async function openExternal(which) {
  if (isDesktop()) return backend().OpenExternal(which)
}

// Senha de abertura (v0.36.0): trava local simples, senha fixa
// definida pelo Yan (só o hash vai no backend). No navegador
// (dev/QA de layout) ?lock=unlock mostra a tela; qualquer senha
// abre, exceto "errada", que simula o erro.
let devLock = null
function devLockStatus() {
  if (!devLock) {
    const q = new URLSearchParams(window.location.search).get('lock')
    devLock = q === 'unlock'
      ? { hasPassword: true, unlocked: false }
      : { hasPassword: true, unlocked: true }
  }
  return { ...devLock }
}

export async function lockStatus() {
  if (!isDesktop()) return devLockStatus()
  return backend().LockStatus()
}

export async function unlockApp(password) {
  if (!isDesktop()) {
    if (password === 'errada') throw new Error('senha incorreta')
    devLock = { hasPassword: true, unlocked: true }
    return devLockStatus()
  }
  return backend().UnlockApp(password)
}

export async function lockAppNow() {
  if (!isDesktop()) { devLock = { hasPassword: true, unlocked: false }; return devLockStatus() }
  return backend().LockAppNow()
}
