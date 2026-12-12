import { useEffect, useMemo, useState } from 'react'
import * as api from './api.js'

const fmtTime = (s) => `${Math.floor(s / 60)}:${String(Math.round(s % 60)).padStart(2, '0')}`
const fmtMB = (b) => `${(b / 1048576).toFixed(1).replace('.', ',')} MB`
const fmtSpeed = (bps) => (bps > 0 ? `${(bps / 1048576).toFixed(1).replace('.', ',')} MB/s` : '…')
// Placar da partida soma o TIME vencedor (winnerTeam), não o lado:
// depois do halftime os times trocam de lado e somar CT/T mistura
// os dois times (13:6 virava 9:10). Summaries antigos sem
// winnerTeam caem no lado — reimportar a demo corrige.
const roundTeam = (r) => r.winnerTeam || (r.winner === 'CT' ? 'team1' : r.winner === 'T' ? 'team2' : '')
const score = (rounds) => {
  let a = 0, b = 0
  for (const r of rounds || []) (roundTeam(r) === 'team1' ? a++ : roundTeam(r) === 'team2' ? b++ : null)
  return `${a}–${b}`
}


const Details = ({ children }) => (
  <details className="details"><summary>Detalhes</summary>{children}</details>
)

// Slot visual de skin (arma/faca/luva): busca no catálogo, grade com
// imagem, seed/wear e limpar. Imagens vêm da URL do catálogo em
// runtime — nada redistribuído no app.
function SkinSlotCard({ title, icon, slot, weaponName, value, catalog, onChange }) {
  const [search, setSearch] = useState('')
  const results = catalog
    .filter((o) => o.slot === slot && (!weaponName || o.weaponName === weaponName) && (!search || o.name.toLowerCase().includes(search.toLowerCase())))
    .slice(0, 24)
  return (
    <div className="skin-slot">
      <div className="skin-slot-head"><span>{icon}</span><strong>{title}</strong>
        {value?.paint > 0 && <button className="small" onClick={() => onChange(null)}>Limpar</button>}
      </div>
      {value?.paint > 0 ? (
        <div className="skin-chosen">
          {value.image && <img src={value.image} alt="" />}
          <div>
            <strong>{value.name}</strong>
            <div className="row skin-nums">
              <label>Seed
                <input type="number" min="0" max="1000" value={value.seed || 0}
                  onChange={(e) => onChange({ ...value, seed: Number(e.target.value) })} />
              </label>
              <label>Wear
                <input type="number" min="0" max="1" step="0.01" value={value.wear ?? 0.01}
                  onChange={(e) => onChange({ ...value, wear: Number(e.target.value) })} />
              </label>
            </div>
          </div>
        </div>
      ) : <p className="muted small-text">Nenhuma troca — mantém a da demo.</p>}
      <input className="skin-search" type="text" placeholder={`Buscar ${title.toLowerCase()}…`}
        value={search} onChange={(e) => setSearch(e.target.value)} />
      {catalog.length === 0
        ? <p className="muted small-text">Carregue o catálogo para buscar.</p>
        : (
          <div className="skin-grid">
            {results.map((o) => (
              <button key={`${o.defIndex}|${o.paint}|${o.name}`} className="skin-item"
                title={o.name}
                onClick={() => onChange({ slot, name: o.name, weaponName: o.weaponName,
                  image: o.image, defIndex: o.defIndex, paint: o.paint,
                  seed: value?.seed || 0, wear: value?.wear ?? 0.01 })}>
                {o.image && <img src={o.image} alt="" loading="lazy" />}
                <span>{o.name.replace(/^[^|]+\|\s*/, '')}</span>
              </button>
            ))}
            {results.length === 0 && <p className="muted small-text">Nada encontrado.</p>}
          </div>
        )}
    </div>
  )
}

// Seletor visual de posição do input overlay: miniatura da tela,
// clicar/arrastar posiciona em %; botões rápidos p/ os cantos.
function OverlayPicker({ settings, onChange }) {
  const pos = settings.inputOverlayPos || ''
  const xy = pos === 'personalizada'
    ? [settings.inputOverlayX ?? 85, settings.inputOverlayY ?? 85]
    : { '': [100, 100], esquerda: [0, 100], 'sup-direita': [100, 0], 'sup-esquerda': [0, 0] }[pos] || [100, 100]
  const pick = (e) => {
    const r = e.currentTarget.getBoundingClientRect()
    const x = Math.round(Math.min(100, Math.max(0, (e.clientX - r.left) / r.width * 100)))
    const y = Math.round(Math.min(100, Math.max(0, (e.clientY - r.top) / r.height * 100)))
    onChange({ inputOverlayPos: 'personalizada', inputOverlayX: x, inputOverlayY: y })
  }
  return (
    <div className="overlay-picker-wrap">
      <div className="overlay-screen" title="Clique ou arraste para posicionar"
        onPointerDown={(e) => { e.currentTarget.setPointerCapture(e.pointerId); pick(e) }}
        onPointerMove={(e) => { if (e.buttons) pick(e) }}>
        <div className="overlay-preview" style={{
          left: `${xy[0]}%`, top: `${xy[1]}%`,
          transform: `translate(${-xy[0]}%, ${-xy[1]}%)`,
        }}>
          <span className="key">W</span><span className="key hot">A</span>
          <span className="key">S</span><span className="key">D</span>
        </div>
      </div>
      <div className="row overlay-corners">
        {[['sup-esquerda', '↖'], ['sup-direita', '↗'], ['esquerda', '↙'], ['', '↘']].map(([v, l]) => (
          <button key={l} className={pos === v ? 'small active' : 'small'}
            onClick={() => onChange({ inputOverlayPos: v })}>{l}</button>
        ))}
        <span className="muted small-text">
          {pos === 'personalizada' ? `X ${xy[0]}% · Y ${xy[1]}%` : 'clique na tela p/ personalizar'}
        </span>
      </div>
    </div>
  )
}

// Ícones de arma (catálogo público, runtime). Sem ícone = texto.
let weaponIconsCache = null
function useWeaponIcons() {
  const [icons, setIcons] = useState(weaponIconsCache || {})
  useEffect(() => {
    if (weaponIconsCache) return
    api.listWeaponIcons().then((m) => { weaponIconsCache = m || {}; setIcons(weaponIconsCache) }).catch(() => {})
  }, [])
  return icons
}
const weaponIcon = (icons, weapon) => {
  if (!weapon) return ''
  if (icons[weapon]) return icons[weapon]
  const w = weapon.toLowerCase()
  if (w.includes('knife') || w.includes('bayonet') || w.includes('karambit') || w.includes('daggers')) return icons.__knife__ || ''
  return ''
}
function WeaponIcon({ icons, weapon, size = 34 }) {
  const src = weaponIcon(icons, weapon)
  if (!src) return <span className="weapon-chip" title={weapon}>{weapon}</span>
  return <img className="weapon-icon" src={src} alt={weapon} title={weapon}
    style={{ width: size }} loading="lazy" draggable={false} />
}

// Miniatura do mapa na lista de demos: radar lido da instalação
// do CS2 em runtime (mesma fonte do mapa de kills); sem imagem,
// bloco com o nome do mapa.
const mapThumbCache = {}
function MapThumb({ map, large = false }) {
  const [img, setImg] = useState(mapThumbCache[map] || '')
  useEffect(() => {
    if (!map || mapThumbCache[map] !== undefined) return
    api.getMapRadar(map).then((r) => {
      mapThumbCache[map] = r?.sections?.find((x) => x.image)?.image || ''
      setImg(mapThumbCache[map])
    }).catch(() => { mapThumbCache[map] = '' })
  }, [map])
  if (large) {
    return (
      <span className="match-thumb">
        {img && <img src={img} alt="" draggable={false} />}
        <span className="match-thumb-name">{prettyMap(map)}</span>
      </span>
    )
  }
  return img
    ? <img className="demo-thumb" src={img} alt="" draggable={false} />
    : <span className="demo-thumb demo-thumb-empty" aria-hidden="true" />
}

// de_dust2 -> Dust II, de_ancient -> Ancient (nome de exibição)
const MAP_NAMES = { dust2: 'Dust II' }
function prettyMap(map) {
  if (!map) return 'Mapa'
  const base = map.replace(/^(de|cs|ar)_/, '')
  return MAP_NAMES[base] || base.charAt(0).toUpperCase() + base.slice(1)
}
function relativeDate(unix) {
  if (!unix) return ''
  const diff = Date.now() / 1000 - unix
  const h = Math.floor(diff / 3600)
  if (h < 1) return 'agora há pouco'
  if (h < 24) return `há ${h}h`
  const d = Math.floor(h / 24)
  if (d === 1) return 'ontem'
  if (d < 30) return `há ${d} dias`
  return new Date(unix * 1000).toLocaleDateString('pt-BR')
}

// Mapa de kills estilo HLTV: radar do mapa (lido da instalação do
// CS2 pelo backend; fundo esquemático se indisponível) com X onde a
// vítima morreu, ponto do atacante e linha entre eles. Lista do
// round ao lado, sincronizada por clique.
function KillMap({ entry, playerId, selectedRounds }) {
  const summary = entry.summary
  const [radar, setRadar] = useState(null)
  const [focusRound, setFocusRound] = useState(0)
  const [onlyMine, setOnlyMine] = useState(true)
  const [selected, setSelected] = useState(-1)
  const [level, setLevel] = useState('')
  const icons = useWeaponIcons()

  useEffect(() => {
    let live = true
    setRadar(null)
    api.getMapRadar(summary.map).then((r) => { if (live) setRadar(r) }).catch(() => {})
    return () => { live = false }
  }, [summary.map])

  // Round em foco: o único selecionado, senão o de mais kills do
  // jogador (ou o primeiro).
  const round = useMemo(() => {
    if (focusRound && summary.rounds.some((r) => r.number === focusRound)) return focusRound
    if (selectedRounds.length === 1) return selectedRounds[0]
    let best = summary.rounds[0]?.number || 1, bestK = -1
    for (const r of summary.rounds) {
      const k = summary.kills.filter((x) => x.round === r.number && x.attackerSteamId === playerId).length
      if (k > bestK) { bestK = k; best = r.number }
    }
    return best
  }, [focusRound, selectedRounds, summary, playerId])

  const nameOf = (id) => summary.players.find((p) => p.steamId === id)?.name || '?'
  const roundStart = summary.rounds.find((r) => r.number === round)?.startTick || 0
  const allKills = summary.kills.map((k, i) => ({ ...k, idx: i })).filter((k) => k.hasPos)
  // "Só do jogador": kills e assistências do jogador selecionado.
  // Vale para a lista E para os marcadores do radar.
  const isMine = (k) => k.attackerSteamId === playerId || k.assisterSteamId === playerId
  const kills = allKills.filter((k) => k.round === round && (!onlyMine || isMine(k)))
  const moments = allKills.filter((k) => !onlyMine || isMine(k))
  const momentRounds = summary.rounds
    .map((r) => ({ round: r, kills: moments.filter((k) => k.round === r.number) }))
    .filter((g) => g.kills.length > 0)
  const startOf = (n) => summary.rounds.find((r) => r.number === n)?.startTick || 0
  const pickKill = (k) => {
    if (k.idx === selected) { setSelected(-1); return }
    setFocusRound(k.round); setSelected(k.idx)
  }
  const withPos = summary.kills.some((k) => k.hasPos)

  const sections = radar?.sections?.length ? radar.sections : [{ name: 'default', image: '' }]
  const section = sections.find((s) => s.name === level) || sections[0]
  const inSection = (k) => !section.hasZ || (k.victimZ >= section.minZ && k.victimZ <= section.maxZ)

  // Mundo → % do radar. Sem overview, normaliza pelos limites das
  // kills da demo inteira (esquemático, mas proporcional).
  const bounds = useMemo(() => {
    let minX = 1e9, maxX = -1e9, minY = 1e9, maxY = -1e9
    for (const k of summary.kills) {
      if (!k.hasPos) continue
      minX = Math.min(minX, k.victimX, k.attackerX); maxX = Math.max(maxX, k.victimX, k.attackerX)
      minY = Math.min(minY, k.victimY, k.attackerY); maxY = Math.max(maxY, k.victimY, k.attackerY)
    }
    return { minX, maxX, minY, maxY }
  }, [summary])
  // O "rotate" do overview não rotaciona a projeção: a imagem já
  // vem orientada (ícones de bomb/spawn do de_dust2, rotate=1,
  // batem com a fórmula direta). Rotacionar jogava as kills para
  // a margem preta (bug v0.12.0).
  const projRaw = (x, y) => {
    if (radar?.hasGeo && radar.scale > 0) {
      const rx = (x - radar.posX) / radar.scale / 1024
      const ry = (radar.posY - y) / radar.scale / 1024
      return [rx * 100, ry * 100]
    }
    const pad = 0.06
    const rx = pad + (1 - 2 * pad) * (x - bounds.minX) / Math.max(1, bounds.maxX - bounds.minX)
    const ry = pad + (1 - 2 * pad) * (bounds.maxY - y) / Math.max(1, bounds.maxY - bounds.minY)
    return [rx * 100, ry * 100]
  }
  // Contém o marcador na área do radar: posição fora do overview
  // vira marcador na borda (com seta de direção), nunca ponto
  // perdido fora da imagem nem kill escondida da lista.
  const proj = (x, y) => {
    const [rx, ry] = projRaw(x, y)
    const cx = Math.min(98.5, Math.max(1.5, rx))
    const cy = Math.min(98.5, Math.max(1.5, ry))
    return [cx, cy, cx !== rx || cy !== ry, rx - cx, ry - cy]
  }

  const sel = allKills.find((k) => k.idx === selected)
  const teamColor = (t) => (t === 'CT' ? '#7db4ff' : t === 'T' ? '#ffc46b' : '#98a2b8')

  return (
    <div className="killmap-card">
      <div className="row between killmap-head">
        <h3>Momentos de kill</h3>
        <div className="row killmap-tools">
          <button className="small" disabled={round <= 1}
            onClick={() => { setFocusRound(round - 1); setSelected(-1) }}>‹</button>
          <select value={round} onChange={(e) => { setFocusRound(Number(e.target.value)); setSelected(-1) }}>
            {summary.rounds.map((r) => <option key={r.number} value={r.number}>Round {r.number}</option>)}
          </select>
          <button className="small" disabled={round >= summary.rounds.length}
            onClick={() => { setFocusRound(round + 1); setSelected(-1) }}>›</button>
          {sections.length > 1 && sections.map((s) => (
            <button key={s.name} className={section.name === s.name ? 'small active' : 'small'}
              onClick={() => setLevel(s.name)}>{s.name === 'default' ? 'Superior' : s.name}</button>
          ))}
          <label className="inline-field">
            <input type="checkbox" checked={onlyMine} onChange={(e) => setOnlyMine(e.target.checked)} />
            só do jogador
          </label>
        </div>
      </div>

      {!withPos ? (
        <p className="muted small-text">
          Esta demo foi importada antes do mapa de kills existir. Reimporte o arquivo
          <code> .dem</code> para capturar as posições.
        </p>
      ) : (
        <div className="killmap-wrap moments">
          <div className={section.image ? 'killmap' : 'killmap schematic'}>
            {section.image && <img src={section.image} alt={`Radar ${summary.map}`} draggable={false} />}
            <svg viewBox="0 0 100 100" preserveAspectRatio="none">
              {kills.filter(inSection).map((k) => {
                const [ax, ay] = proj(k.attackerX, k.attackerY)
                const [vx, vy, vFora, vDx, vDy] = proj(k.victimX, k.victimY)
                const mine = k.attackerSteamId === playerId
                const isSel = k.idx === selected
                return (
                  <g key={k.idx} className="kill-mark" onClick={() => pickKill(k)}
                    opacity={selected === -1 || isSel ? 1 : 0.35}>
                    <title>{`${nameOf(k.attackerSteamId)} → ${nameOf(k.victimSteamId)} · ${k.weapon}${k.headshot ? ' · headshot' : ''} · ${fmtTime((k.tick - roundStart) / summary.tickRate)} do round`}</title>
                    <line x1={ax} y1={ay} x2={vx} y2={vy}
                      stroke={teamColor(k.attackerTeam)} strokeWidth={isSel ? 0.45 : 0.22}
                      strokeDasharray="1.2 0.8" opacity={mine || isSel ? 0.9 : 0.45} />
                    <circle cx={ax} cy={ay} r={isSel ? 1.15 : 0.8}
                      fill={teamColor(k.attackerTeam)} stroke="#0d0f14" strokeWidth="0.25" />
                    <g stroke={teamColor(k.victimTeam)} strokeWidth={isSel ? 0.85 : 0.6} strokeLinecap="round">
                      <line x1={vx - 1.15} y1={vy - 1.15} x2={vx + 1.15} y2={vy + 1.15} />
                      <line x1={vx - 1.15} y1={vy + 1.15} x2={vx + 1.15} y2={vy - 1.15} />
                    </g>
                    {vFora && (() => {
                      // Seta na borda apontando para onde a kill
                      // realmente caiu, fora da área do overview.
                      const len = Math.hypot(vDx, vDy) || 1
                      const ux = vDx / len, uy = vDy / len
                      const px = -uy, py = ux
                      const tip = [vx + ux * 2.6, vy + uy * 2.6]
                      const b1 = [vx + px * 1.1, vy + py * 1.1]
                      const b2 = [vx - px * 1.1, vy - py * 1.1]
                      return <polygon points={`${tip[0]},${tip[1]} ${b1[0]},${b1[1]} ${b2[0]},${b2[1]}`}
                        fill={teamColor(k.victimTeam)} stroke="#0d0f14" strokeWidth="0.25" />
                    })()}
                    {k.headshot && <circle cx={vx} cy={vy} r="2.05" fill="none"
                      stroke="#ff5c5c" strokeWidth="0.4" />}
                    {isSel && <circle cx={vx} cy={vy} r="3" fill="none"
                      stroke="#fff" strokeWidth="0.45" />}
                    <circle cx={vx} cy={vy} r="3.2" fill="transparent" />
                  </g>
                )
              })}
            </svg>
            <div className="killmap-legend">
              <span><i className="lg-x ct" /> morte CT</span>
              <span><i className="lg-x t" /> morte T</span>
              <span><i className="lg-dot" /> atacante</span>
              <span><i className="lg-ring" /> headshot</span>
            </div>
          </div>

          <div className="kill-list moments-list">
            {momentRounds.length === 0 && <p className="muted small-text">Nenhuma kill com posição{onlyMine ? ' do jogador' : ''}.</p>}
            {momentRounds.map((g) => (
              <div key={g.round.number} className="moment-group">
                <button className={`moment-round${g.round.number === round ? ' active' : ''}`}
                  onClick={() => { setFocusRound(g.round.number); setSelected(-1) }}>
                  <strong>Round {g.round.number}</strong>
                  <span className={`team ${g.round.winner}`}>{g.round.winner || '—'}</span>
                  <span className="muted small-text">{g.kills.length} kill{g.kills.length > 1 ? 's' : ''}</span>
                </button>
                {g.kills.map((k) => (
                  <button key={k.idx}
                    className={`kill-row${k.idx === selected ? ' active' : ''}${k.attackerSteamId === playerId ? ' mine' : ''}`}
                    onClick={() => pickKill(k)}>
                    <span className="kill-time">{fmtTime((k.tick - startOf(k.round)) / summary.tickRate)}</span>
                    <strong style={{ color: teamColor(k.attackerTeam) }}>{nameOf(k.attackerSteamId)}</strong>
                    {k.assisterSteamId && (
                      <span className="assist" title={k.assistedFlash ? 'Assist de flash' : 'Assist'}>
                        + {nameOf(k.assisterSteamId)}{k.assistedFlash ? ' (flash)' : ''}
                      </span>
                    )}
                    <WeaponIcon icons={icons} weapon={k.weapon} />
                    {k.headshot && <span className="hs-badge" title="Headshot">⌖ HS</span>}
                    <span className="muted">→</span>
                    <strong style={{ color: teamColor(k.victimTeam) }}>{nameOf(k.victimSteamId)}</strong>
                    {sections.length > 1 && k.round === round && !inSection(k) && <span className="muted">(outro nível)</span>}
                  </button>
                ))}
              </div>
            ))}
            {sel && (
              <p className="kill-detail">
                {nameOf(sel.attackerSteamId)} eliminou {nameOf(sel.victimSteamId)} com {sel.weapon}
                {sel.headshot ? ' (headshot)' : ''}
                {sel.assisterSteamId ? `, assist de ${nameOf(sel.assisterSteamId)}` : ''}
                {' '}aos {fmtTime((sel.tick - startOf(sel.round)) / summary.tickRate)} do round {sel.round}.
              </p>
            )}
            {radar?.detail && <p className="muted small-text">{radar.detail}</p>}
          </div>
        </div>
      )}
    </div>
  )
}

// Downloads FACEIT (Fase A): lista partidas pela Data API oficial
// com a chave do próprio usuário; a demo é baixada por ele no
// navegador ("Watch demo") e o app detecta/importa sozinho.
function FaceitPanel({ settings, onSettings, onImported }) {
  const [matches, setMatches] = useState([])
  const [busy, setBusy] = useState('')
  const [msg, setMsg] = useState('')
  const [err, setErr] = useState('')
  const [pasteUrl, setPasteUrl] = useState('')
  const [watching, setWatching] = useState('')
  const [statsOpen, setStatsOpen] = useState('')
  const [statsById, setStatsById] = useState({})
  const [statsBusy, setStatsBusy] = useState('')
  const [statsErr, setStatsErr] = useState({})

  useEffect(() => {
    const off = api.onEvent('faceit:progress', (p) => {
      if (!p) return
      setMsg(p.message || '')
      if (p.status === 'error') { setErr(p.message || ''); setWatching('') }
      if (p.status === 'imported') {
        setWatching('')
        setMatches((ms) => ms.map((m) => (m.matchId === p.matchId ? { ...m, demoState: 'imported' } : m)))
        onImported?.()
      }
    })
    return () => off?.()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const list = async () => {
    setBusy('list'); setErr(''); setMsg('')
    try {
      const r = await api.listFaceitMatches(settings.faceitNickname || '', settings.faceitApiKey || '')
      setMatches(r.matches || [])
      if (!(r.matches || []).length) setMsg('Nenhuma partida de CS2 encontrada para esse nickname.')
    } catch (e) {
      setErr(String(e?.message || e))
    } finally { setBusy('') }
  }

  const download = async (m) => {
    setErr(''); setWatching(m.matchId)
    try {
      await api.startFaceitWatch(m.matchId)
      await api.openFaceitMatch(m.faceitUrl)
    } catch (e) {
      setErr(String(e?.message || e)); setWatching('')
    }
  }

  const toggleStats = async (m) => {
    if (statsOpen === m.matchId) { setStatsOpen(''); return }
    setStatsOpen(m.matchId)
    if (statsById[m.matchId]) return
    setStatsBusy(m.matchId)
    try {
      const st = await api.getFaceitMatchStats(m.matchId, settings.faceitNickname || '', settings.faceitApiKey || '')
      setStatsById((prev) => ({ ...prev, [m.matchId]: st }))
    } catch (e) {
      setStatsErr((prev) => ({ ...prev, [m.matchId]: String(e?.message || e) }))
    } finally { setStatsBusy('') }
  }

  const stateLabel = {
    available: 'Demo pronta', expired: 'Expirada',
    processing: 'Processando', imported: '✓ Importada',
  }

  return (
    <>
      <section className="card">
        <h2>FACEIT</h2>
        <div className="form-grid">
          <label>Nickname (case-sensitive)
            <input type="text" placeholder="SeuNickNaFaceit" value={settings.faceitNickname || ''}
              onChange={(e) => onSettings({ faceitNickname: e.target.value })} />
          </label>
          <label>API key client-side (só fica neste PC)
            <input type="password" data-capture-hide placeholder="Cole sua chave" value={settings.faceitApiKey || ''}
              onChange={(e) => onSettings({ faceitApiKey: e.target.value })} />
          </label>
        </div>
        <div className="row">
          <button className="primary" onClick={list} disabled={busy === 'list'}>
            {busy === 'list' ? 'Buscando partidas…' : 'Listar partidas recentes'}
          </button>
          <button className="ghost" onClick={() => api.openFaceitDevPortal()}>
            Criar chave grátis no Developer Portal
          </button>
          <button className="ghost" onClick={async () => {
            const dir = await api.chooseFaceitDownloadDir()
            if (dir) onSettings({ faceitDownloadDir: dir })
          }}>Pasta de downloads{settings.faceitDownloadDir ? `: ${settings.faceitDownloadDir}` : ' (padrão: Downloads)'}</button>
        </div>
        <Details>
          <p className="muted">Crie um app no Developer Portal da FACEIT, gere uma API key
            <strong> client-side</strong> e cole aqui — ela fica só nas configurações locais.
            Ao clicar em “Baixar demo”, a sala da partida abre no navegador: clique em
            “Watch demo” logado normalmente e o app detecta o arquivo baixado, descompacta
            e importa sozinho. Demos da FACEIT expiram 30 dias após a partida.</p>
        </Details>
        {err && <p className="error-inline">{err}</p>}
        {msg && <p className="muted">{msg}</p>}
        {watching && (
          <button className="ghost" onClick={() => { api.cancelFaceitWatch(); setWatching(''); setMsg('') }}>
            Cancelar espera do download
          </button>
        )}
      </section>

      {matches.length > 0 && (
        <section className="card">
          <h2>Partidas recentes</h2>
          <div className="match-grid">
          {matches.map((m) => {
            const won = m.winner && m.playerFaction && m.winner === m.playerFaction
            const lost = m.winner && m.playerFaction && m.winner !== m.playerFaction
            const mineFirst = m.playerFaction !== 'faction2'
            const myScore = mineFirst ? m.score1 : m.score2
            const theirScore = mineFirst ? m.score2 : m.score1
            return (
            <article key={m.matchId} className={`match-card${won ? ' won' : lost ? ' lost' : ''}`}>
              <MapThumb map={m.map} large />
              <div className="match-body">
                <div className="match-top">
                  {(won || lost) && <span className={`result-badge ${won ? 'win' : 'loss'}`}>{won ? 'Vitória' : 'Derrota'}</span>}
                  <span className="muted">{relativeDate(m.finishedAt)}</span>
                  <span className={`demo-badge ${m.demoState}`}>{stateLabel[m.demoState] || m.demoState}</span>
                </div>
                <div className="match-score">
                  <span className={won ? 'score-win' : ''}>{myScore}</span>
                  <span className="score-sep">:</span>
                  <span className={lost ? 'score-loss' : ''}>{theirScore}</span>
                </div>
                {(m.team1 || m.team2) && (
                  <p className="match-teams">{[m.team1, m.team2].filter(Boolean).join(' × ')}</p>
                )}
                <div className="match-foot">
                  {(m.kills || m.deaths) ? <span className="kd-chip">K/D <strong>{m.kills}/{m.deaths}</strong></span> : <span />}
                  <button className="ghost match-stats-btn" title="Ver mais estatísticas da partida" aria-expanded={statsOpen === m.matchId}
                    onClick={() => toggleStats(m)}>
                    {statsOpen === m.matchId ? 'Ocultar' : 'Stats'}
                  </button>
                  <button className="primary match-download" disabled={m.demoState === 'expired' || m.demoState === 'imported' || watching === m.matchId}
                    onClick={() => download(m)}>
                    {m.demoState === 'imported' ? '✓ Na Biblioteca' : watching === m.matchId ? 'Aguardando…' : 'Baixar demo'}
                  </button>
                </div>
                {statsOpen === m.matchId && (
                  <div className="match-stats">
                    {statsBusy === m.matchId && <p className="muted small-text">Buscando estatísticas…</p>}
                    {statsErr[m.matchId] && <p className="error-inline small-text">{statsErr[m.matchId]}</p>}
                    {statsById[m.matchId] && (() => {
                      const st = statsById[m.matchId]
                      const pl = st.player
                      return (
                        <>
                          {(st.firstHalf || st.secondHalf) && (
                            <p className="match-halves">
                              {st.firstHalf && <span>1º tempo <strong>{st.firstHalf}</strong></span>}
                              {st.secondHalf && <span>2º tempo <strong>{st.secondHalf}</strong></span>}
                            </p>
                          )}
                          {pl && (
                            <div className="stat-chips">
                              <span className="kd-chip">K/D/A <strong>{pl.kills}/{pl.deaths}/{pl.assists}</strong></span>
                              {pl.adr > 0 && <span className="kd-chip">ADR <strong>{pl.adr.toFixed(0)}</strong></span>}
                              {pl.hsPercent > 0 && <span className="kd-chip">HS <strong>{pl.hsPercent.toFixed(0)}%</strong></span>}
                              {pl.mvps > 0 && <span className="kd-chip">MVP <strong>{pl.mvps}</strong></span>}
                            </div>
                          )}
                          {(st.teams || []).map((t, ti) => (
                            <div key={ti} className="stat-team">
                              {t.name && <p className="stat-team-name">{t.name}</p>}
                              <table className="stat-table">
                                <thead><tr><th>Jogador</th><th>K</th><th>D</th><th>A</th><th>ADR</th><th>HS%</th></tr></thead>
                                <tbody>
                                  {(t.players || []).map((pp, pi) => (
                                    <tr key={pi} className={pp.isPlayer ? 'me' : ''}>
                                      <td>{pp.nickname}</td>
                                      <td>{pp.kills}</td><td>{pp.deaths}</td><td>{pp.assists}</td>
                                      <td>{pp.adr > 0 ? pp.adr.toFixed(0) : '—'}</td>
                                      <td>{pp.hsPercent > 0 ? `${pp.hsPercent.toFixed(0)}%` : '—'}</td>
                                    </tr>
                                  ))}
                                </tbody>
                              </table>
                            </div>
                          ))}
                        </>
                      )
                    })()}
                  </div>
                )}
              </div>
            </article>
            )
          })}
          </div>
          <Details>
            <p className="muted">Alternativa: copie a URL assinada do download no navegador e cole aqui —
              o app baixa direto (a URL expira rápido).</p>
            <div className="row">
              <input type="text" placeholder="https://… (URL assinada)" value={pasteUrl}
                onChange={(e) => setPasteUrl(e.target.value)} style={{ flex: 1 }} />
              <button className="ghost" disabled={!pasteUrl}
                onClick={() => api.downloadFaceitURL(pasteUrl, matches[0]?.matchId || '').catch((e) => setErr(String(e?.message || e)))}>
                Baixar pela URL
              </button>
              <button className="ghost" onClick={() => api.cancelFaceitDownload()}>Cancelar</button>
            </div>
          </Details>
        </section>
      )}
    </>
  )
}

// Compilação 16:9 estilo fragmovie: clips de várias partidas,
// ordem escolhida, música contínua e upload oficial ao YouTube.
function CompilationPanel({ settings, onSettings, jobs, run }) {
  const [clips, setClips] = useState([])
  const [selected, setSelected] = useState([]) // caminhos, na ordem
  const [extra, setExtra] = useState({}) // path -> clip (arquivos avulsos)
  const [loading, setLoading] = useState(false)
  const [dragIdx, setDragIdx] = useState(-1)
  const [yt, setYt] = useState(null)
  const [beatInfo, setBeatInfo] = useState(null)
  const [upload, setUpload] = useState({ path: '', title: '', description: '', tags: 'cs2, fragmovie', privacy: 'private' })

  const byPath = useMemo(() => {
    const m = { ...extra }
    for (const c of clips) m[c.path] = c
    return m
  }, [clips, extra])
  const totalSec = selected.reduce((a, p) => a + (byPath[p]?.duration || 0), 0)
  const compJob = jobs.find((j) => j.title?.startsWith('Compilação 16:9'))
  const uploadJob = jobs.find((j) => j.title?.startsWith('YouTube ·'))

  const reload = async () => {
    setLoading(true)
    try { setClips(await api.listRenderedClips()) } finally { setLoading(false) }
  }
  useEffect(() => { reload().catch(() => {}) }, [])
  useEffect(() => {
    api.youtubeStatus().then(setYt).catch(() => {})
    const off = api.onEvent('youtube:changed', (st) => setYt(st))
    const offUp = api.onEvent('youtube:uploaded', (url) =>
      setUpload((u) => ({ ...u, url })))
    return () => { off?.(); offUp?.() }
  }, [])
  useEffect(() => {
    if (compJob?.status === 'done' && compJob.output && !upload.path) {
      setUpload((u) => ({ ...u, path: compJob.output,
        title: u.title || settings.compTitle || 'Fragmovie CS2' }))
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [compJob?.status, compJob?.output])

  const toggle = (path) => setSelected((s) =>
    s.includes(path) ? s.filter((p) => p !== path) : [...s, path])
  const move = (i, d) => setSelected((s) => {
    const n = [...s]; const j = i + d
    if (j < 0 || j >= n.length) return s
    ;[n[i], n[j]] = [n[j], n[i]]
    return n
  })
  const drop = (i) => {
    if (dragIdx < 0 || dragIdx === i) return
    setSelected((s) => {
      const n = [...s]; const [item] = n.splice(dragIdx, 1)
      n.splice(i, 0, item); return n
    })
    setDragIdx(-1)
  }

  const build = () => run('compilacao', async () => {
    await api.saveSettings(settings)
    await api.startCompilation({
      clips: selected,
      title: settings.compTitle || '',
      transition: settings.compTransition || 'fade',
      transitionSec: settings.compTransitionSec ?? 0.4,
      musicPath: settings.editMusicPath || '',
      musicVolume: settings.editMusicVolume ?? 18,
      musicDucking: !!settings.editMusicDucking,
      textPosition: settings.compTextPosition || 'inicio',
      intro: !!settings.compIntro,
      outro: !!settings.compOutro,
      preset: settings.compPreset || '',
      beatBpm: settings.compBeatBpm || 0,
      beatOffsetMs: settings.compBeatOffsetMs || 0,
    })
  })

  return (
    <>
      <section className="card">
        <div className="row between">
          <h2>Clips renderizados</h2>
          <div className="row">
            <button className="ghost" onClick={() => run('clips', reload)} disabled={loading}>
              {loading ? 'Lendo…' : 'Atualizar lista'}
            </button>
            <button className="ghost" onClick={() => run('clips', async () => {
              const added = await api.chooseClipFiles()
              if (added?.length) {
                setExtra((e) => ({ ...e, ...Object.fromEntries(added.map((c) => [c.path, c])) }))
                setSelected((s) => [...s, ...added.map((c) => c.path).filter((p) => !s.includes(p))])
              }
            })}>+ Adicionar arquivos…</button>
          </div>
        </div>
        <p className="muted">Escolha clips de qualquer partida. A ordem da compilação é a ordem da lista abaixo.</p>
        {clips.length === 0 && !loading ? (
          <p className="muted">Nenhum clip na pasta de saída ainda — renderize na Biblioteca ou adicione arquivos.</p>
        ) : (
          <div className="clip-grid">
            {clips.map((c) => (
              <button key={c.path} type="button"
                className={`clip-card${selected.includes(c.path) ? ' active' : ''}`}
                onClick={() => toggle(c.path)}>
                {c.thumbnail
                  ? <img className="clip-thumb" src={c.thumbnail} alt="" />
                  : <span className="clip-thumb clip-thumb-fallback">{prettyMap(c.map) || 'CS2'}</span>}
                <span className="clip-meta">
                  <strong>{prettyMap(c.map) || c.name}</strong>
                  <span>{[c.player, c.duration ? fmtTime(c.duration) : '', c.hasMeta ? `${c.kills} kills · sincronizável` : ''].filter(Boolean).join(' · ')}</span>
                </span>
                {selected.includes(c.path) && (
                  <span className="clip-order">{selected.indexOf(c.path) + 1}</span>
                )}
              </button>
            ))}
          </div>
        )}
      </section>

      <section className="card">
        <div className="row between">
          <h2>Ordem da compilação</h2>
          <span className="score-big">{fmtTime(totalSec)}</span>
        </div>
        {selected.length === 0 ? (
          <p className="muted">Nenhum clip selecionado.</p>
        ) : selected.map((p, i) => (
          <div key={p} className="comp-row" draggable
            onDragStart={() => setDragIdx(i)}
            onDragOver={(e) => e.preventDefault()}
            onDrop={() => drop(i)}>
            <span className="comp-num">{i + 1}</span>
            {byPath[p]?.thumbnail && <img className="comp-thumb" src={byPath[p].thumbnail} alt="" />}
            <span className="comp-name">{byPath[p]?.name || p}</span>
            <span className="muted">{byPath[p]?.duration ? fmtTime(byPath[p].duration) : ''}</span>
            <button className="small" onClick={() => move(i, -1)} disabled={i === 0}>↑</button>
            <button className="small" onClick={() => move(i, 1)} disabled={i === selected.length - 1}>↓</button>
            <button className="small" onClick={() => toggle(p)}>Remover</button>
          </div>
        ))}

        <div className="nums">
          <label className="field">Título / nome do canal (texto no vídeo)
            <input type="text" maxLength={80} placeholder="Ex.: MEU CANAL"
              value={settings.compTitle || ''}
              onChange={(e) => onSettings({ compTitle: e.target.value })} />
          </label>
          <label className="field">Transição entre clips
            <select value={settings.compTransition || 'fade'}
              onChange={(e) => onSettings({ compTransition: e.target.value })}>
              <option value="corte">Corte seco</option>
              <option value="fade">Fade curto</option>
              <option value="blur">Blur curto</option>
            </select>
          </label>
          <label className="field">Texto estilizado
            <select value={settings.compTextPosition || 'inicio'}
              onChange={(e) => onSettings({ compTextPosition: e.target.value })}>
              <option value="inicio">No início (~3s)</option>
              <option value="meio">No meio (~3s)</option>
              <option value="nenhum">Sem texto</option>
            </select>
          </label>
          <label className="field">Intro / outro curtos
            <select value={settings.compIntro && settings.compOutro ? 'ambos' : settings.compIntro ? 'intro' : settings.compOutro ? 'outro' : 'nenhum'}
              onChange={(e) => onSettings({
                compIntro: e.target.value === 'intro' || e.target.value === 'ambos',
                compOutro: e.target.value === 'outro' || e.target.value === 'ambos',
              })}>
              <option value="nenhum">Sem cartões — entra direto no gameplay</option>
              <option value="intro">Só intro</option>
              <option value="outro">Só outro</option>
              <option value="ambos">Intro e outro</option>
            </select>
          </label>
        </div>
        <label className="field">Música contínua (sobre todos os clips)
          <div className="row">
            <input readOnly placeholder="Nenhuma (clique em Escolher…)"
              value={settings.editMusicPath || ''} />
            <button className="ghost" onClick={() => run('music', async () => {
              const path = await api.chooseMusicFile()
              if (path) onSettings({ editMusicPath: path })
            })}>Escolher…</button>
            {settings.editMusicPath && (
              <button className="ghost" onClick={() => onSettings({ editMusicPath: '' })}>Remover</button>
            )}
          </div>
        </label>
        <div className="nums">
          <label className="field">Volume da música ({settings.editMusicVolume ?? 18}%)
            <input type="range" min="1" max="100" value={settings.editMusicVolume ?? 18}
              onChange={(e) => onSettings({ editMusicVolume: Number(e.target.value) })} />
          </label>
          <label className="field">Ducking (abaixar sob o som do jogo)
            <select value={settings.editMusicDucking ? '1' : '0'}
              onChange={(e) => onSettings({ editMusicDucking: e.target.value === '1' })}>
              <option value="0">Desligado — volume fixo</option>
              <option value="1">Ligado — música abaixa nos tiros/voz</option>
            </select>
          </label>
        </div>
        <div className="nums">
          <label className="field">Edição automática
            <select value={settings.compPreset || ''}
              onChange={(e) => onSettings({ compPreset: e.target.value })}>
              <option value="">Desligada — só juntar os clips</option>
              <option value="limpo">Limpo — intro animada sobre o gameplay + cortes</option>
              <option value="fragmovie">Fragmovie — intro + kill e corte na batida da música</option>
            </select>
          </label>
          {(settings.compPreset === 'fragmovie') && (
            <label className="field">Batida da música
              <div className="row">
                <button className="ghost" disabled={!settings.editMusicPath}
                  onClick={() => run('beat', async () => {
                    setBeatInfo(await api.analyzeMusic(settings.editMusicPath))
                  })}>Analisar batida</button>
                <span className="muted">{beatInfo
                  ? (beatInfo.bpm > 0
                    ? `${Math.round(beatInfo.bpm)} BPM · ${beatInfo.beats} batidas${beatInfo.dropAt >= 0 ? ` · drop em ${fmtTime(beatInfo.dropAt)}` : ''}`
                    : 'nenhuma batida confiável')
                  : 'detecta BPM e drop da música escolhida'}</span>
              </div>
            </label>
          )}
        </div>
        {settings.compPreset === 'fragmovie' && (
          <div className="nums">
            <label className="field">BPM manual (0 = detectar)
              <input type="number" min="0" max="300" step="1"
                value={settings.compBeatBpm || 0}
                onChange={(e) => onSettings({ compBeatBpm: Number(e.target.value) })} />
            </label>
            <label className="field">Ajuste da grade (ms)
              <input type="number" min="-2000" max="2000" step="10"
                value={settings.compBeatOffsetMs || 0}
                onChange={(e) => onSettings({ compBeatOffsetMs: Number(e.target.value) })} />
            </label>
          </div>
        )}
        {settings.compPreset && (
          <p className="muted">Com a edição ligada, a intro animada (logo + título) entra sobre os primeiros segundos do primeiro clip, substituindo texto e cartões. No Fragmovie, a kill principal de cada clip é alinhada a uma batida forte da música, os cortes caem na batida e o drop da música é posicionado na melhor jogada — usando os tempos exatos das kills da demo. Clips renderizados a partir desta versão trazem o selo “sincronizável”; clips antigos usam o pico de áudio como aproximação.</p>
        )}
        <Details>
          <p className="muted">Saída 16:9 (1920×1080 ou sua resolução de saída 16:9 configurada), fps normalizado, loudness em -14 LUFS (alvo do YouTube), arquivo novo na pasta de saída — os clips originais não são tocados. A música repete se for mais curta que o vídeo e tem fade in/out; use só arquivos seus e confira os direitos antes de postar. Acompanhe o progresso na Fila.</p>
        </Details>
        <button className="primary" onClick={build} disabled={selected.length === 0}>
          Gerar compilação 16:9 ({selected.length} clips · {fmtTime(totalSec)})
        </button>
        {compJob && (
          <p className="muted">Última compilação: {compJob.title} — {compJob.status === 'done' ? compJob.output : `${compJob.progress}%`}
            {compJob.error ? ` · ${compJob.error}` : ''}</p>
        )}
      </section>

      <section className="card">
        <h2>YouTube</h2>
        <p className="muted">{yt?.connected
          ? `Conectado${yt.channelTitle ? `: ${yt.channelTitle}` : ''}.`
          : yt?.detail || 'Conecte sua conta para enviar direto do app.'}</p>
        <div className="nums">
          <label className="field">Client ID (seu projeto no Google Cloud)
            <input type="text" autoComplete="off" data-capture-hide value={settings.youtubeClientId || ''}
              onChange={(e) => onSettings({ youtubeClientId: e.target.value.trim() })} />
          </label>
          <label className="field">Client secret
            <input type="password" autoComplete="off" data-capture-hide value={settings.youtubeClientSecret || ''}
              onChange={(e) => onSettings({ youtubeClientSecret: e.target.value.trim() })} />
          </label>
        </div>
        <div className="row">
          <button className="ghost" onClick={() => run('ytsave', async () => {
            await api.saveSettings(settings)
            setYt(await api.youtubeStatus())
          })}>Salvar credenciais</button>
          {!yt?.connected ? (
            <button className="primary" onClick={() => run('ytauth', async () => {
              await api.saveSettings(settings)
              await api.startYoutubeAuth()
            })}>Conectar conta do YouTube</button>
          ) : (
            <button className="ghost" onClick={() => run('ytdisc', async () =>
              setYt(await api.disconnectYoutube()))}>Desconectar</button>
          )}
        </div>
        <Details>
          <p className="muted">Passo a passo (uma vez só): 1) console.cloud.google.com → crie um projeto. 2) APIs e serviços → Biblioteca → ative “YouTube Data API v3”. 3) Tela de consentimento OAuth → Externo → adicione seu e-mail como usuário de teste. 4) Credenciais → Criar credenciais → ID do cliente OAuth → tipo “App para computador” (Desktop). 5) Cole o client ID e o secret aqui, salve e clique em Conectar — a autorização acontece no seu navegador, na sua conta; o app nunca vê sua senha. Credenciais e token ficam só neste PC. Projeto ainda não verificado/auditado pelo Google pode ter uploads mantidos privados pelo YouTube até a verificação — por isso o padrão abaixo é privado. Cota gratuita da API: ~6 uploads/dia.</p>
        </Details>

        <div className="nums">
          <label className="field">Vídeo para enviar
            <input readOnly placeholder="Gere a compilação acima primeiro" value={upload.path} />
          </label>
          <label className="field">Título do vídeo
            <input type="text" maxLength={100} value={upload.title}
              onChange={(e) => setUpload({ ...upload, title: e.target.value })} />
          </label>
          <label className="field">Visibilidade
            <select value={upload.privacy}
              onChange={(e) => setUpload({ ...upload, privacy: e.target.value })}>
              <option value="private">Privado (padrão)</option>
              <option value="unlisted">Não listado</option>
              <option value="public">Público</option>
            </select>
          </label>
          <label className="field">Tags (separadas por vírgula)
            <input type="text" value={upload.tags}
              onChange={(e) => setUpload({ ...upload, tags: e.target.value })} />
          </label>
        </div>
        <label className="field">Descrição
          <textarea rows={3} maxLength={5000} value={upload.description}
            onChange={(e) => setUpload({ ...upload, description: e.target.value })} />
        </label>
        <button className="primary" disabled={!yt?.connected || !upload.path}
          onClick={() => run('ytupload', async () => {
            await api.startYoutubeUpload(upload)
          })}>
          Enviar para o YouTube
        </button>
        {uploadJob && (
          <p className="muted">Upload: {uploadJob.status === 'done' ? uploadJob.output : `${uploadJob.progress}%`}
            {uploadJob.error ? ` · ${uploadJob.error}` : ''}</p>
        )}
        {upload.url && <p className="muted">Vídeo: {upload.url}</p>}
      </section>
    </>
  )
}

export default function App() {
  const [view, setView] = useState('biblioteca')
  const [state, setState] = useState(null)
  const [selectedId, setSelectedId] = useState(null)
  const [playerId, setPlayerId] = useState('')
  const [seqs, setSeqs] = useState([])
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [setupLogs, setSetupLogs] = useState([])
  const [setupProgress, setSetupProgress] = useState(null)
  const [setupError, setSetupError] = useState('')
  const [selectedRounds, setSelectedRounds] = useState([])
  const [minRoundKills, setMinRoundKills] = useState(0)
  const [minClipKills, setMinClipKills] = useState(0)
  const [skinCatalog, setSkinCatalog] = useState([])
  const [configTab, setConfigTab] = useState('setup')
  const [extraWeapons, setExtraWeapons] = useState([]) // slots de arma vazios adicionados
  const [killMapOpen, setKillMapOpen] = useState(false)
  const [roundFocus, setRoundFocus] = useState(0)
  const [captureBusy, setCaptureBusy] = useState('')
  const [captureResult, setCaptureResult] = useState(null)

  const refresh = async () => {
    const s = await api.getState()
    setState(s)
    if (!selectedId && s.library.length) setSelectedId(s.library[0].id)
    return s
  }

  useEffect(() => {
    refresh().catch((e) => setError(String(e)))
    const offJob = api.onEvent('job:changed', (job) => {
      setState((prev) => {
        if (!prev) return prev
        const jobs = prev.jobs.some((j) => j.id === job.id)
          ? prev.jobs.map((j) => (j.id === job.id ? job : j))
          : [job, ...prev.jobs]
        return { ...prev, jobs }
      })
    })
    const offSetup = api.onEvent('setup:log', (line) => setSetupLogs((l) => [...l, line]))
    const offProgress = api.onEvent('setup:progress', (p) => setSetupProgress(p))
    const offChanged = api.onEvent('setup:changed', (setup) =>
      setState((prev) => (prev ? { ...prev, setup } : prev)))
    return () => { offJob?.(); offSetup?.(); offProgress?.(); offChanged?.() }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const entry = useMemo(
    () => state?.library.find((e) => e.id === selectedId) || null,
    [state, selectedId],
  )

  useEffect(() => {
    if (entry && !entry.summary.players.some((p) => p.steamId === playerId)) {
      setPlayerId(entry.summary.players[0]?.steamId || '')
      setSeqs([])
    }
  }, [entry, playerId])

  const run = async (label, fn) => {
    setBusy(label); setError('')
    try { return await fn() } catch (e) {
      const msg = String(e?.message || e)
      if (!msg.includes('cancelado')) setError(msg)
    } finally { setBusy('') }
  }

  const doImport = () => run('import', async () => {
    const e = await api.importDemo()
    await refresh()
    setSelectedId(e.id); setSeqs([]); setSelectedRounds([])
  })

  const doGenerate = () => run('seq', async () => {
    const r = await api.generateSequences(entry.id, playerId, {
      rounds: selectedRounds, minKillsPerRound: minRoundKills, minKillsPerClip: minClipKills,
    })
    setSeqs(r.sequences || [])
  })

  const player = entry?.summary.players.find((p) => p.steamId === playerId)
  const killsInRound = (n) => entry ? entry.summary.kills.filter(
    (k) => k.round === n && k.attackerSteamId === playerId && k.attackerSteamId !== k.victimSteamId).length : 0
  const toggleRound = (n) => setSelectedRounds((r) =>
    r.includes(n) ? r.filter((x) => x !== n) : [...r, n].sort((a, b) => a - b))
  const weaponIcons = useWeaponIcons()
  // Placar acumulado até cada round (para os cards visuais).
  const scoreAt = (n) => {
    let a = 0, b = 0
    for (const r of entry?.summary.rounds || []) {
      if (r.number > n) break
      if (roundTeam(r) === 'team1') a++; else if (roundTeam(r) === 'team2') b++
    }
    return `${a}–${b}`
  }
  const playerKillsInRound = (n) => entry ? entry.summary.kills.filter(
    (k) => k.round === n && k.attackerSteamId === playerId && k.attackerSteamId !== k.victimSteamId) : []

  const doRenderBatch = () => run('render', async () => {
    // Salva as settings atuais antes: mudança não salva (ex.: fog)
    // era descartada no refresh pós-render e parecia "mudar sozinha".
    await api.saveSettings(state.settings)
    await api.startRenderBatch({
      demoId: entry.id, playerSteamId: playerId, playerName: player?.name || '',
      playerEntityId: player?.entityId || 0,
      sequences: enabled, concat: !!state.settings.concat,
    })
    setView('fila')
    await refresh()
  })

  const doRender = (seq) => run('render', async () => {
    const player = entry.summary.players.find((p) => p.steamId === playerId)
    await api.saveSettings(state.settings)
    await api.startRender({
      demoId: entry.id, playerSteamId: playerId,
      playerName: player?.name || '', playerEntityId: player?.entityId || 0, sequence: seq,
    })
    setView('fila')
    await refresh()
  })

  const doInstall = async () => {
    setBusy('setup'); setError(''); setSetupError(''); setSetupLogs([]); setSetupProgress(null)
    try {
      const setup = await api.installTools()
      setState((prev) => ({ ...prev, setup }))
    } catch (e) {
      setSetupError(String(e?.message || e))
    } finally {
      setBusy(''); setSetupProgress(null)
    }
  }

  // Modo captura: fotografa as telas com os dados reais já
  // carregados, para o vídeo de apresentação. Navega sozinho,
  // pula tela vazia (avisando no manifesto), esconde credenciais
  // e restaura aba/tamanho da janela ao final. Nada é enviado —
  // só gera a pasta local.
  const doPromoCapture = async () => {
    const wait = (ms) => new Promise((r) => setTimeout(r, ms))
    const scrollMain = (top) => document.querySelector('.main')?.scrollTo({ top })
    const scrollToEl = (sel) => document.querySelector(sel)
      ?.scrollIntoView({ block: 'start' })
    const prev = { view, configTab, killMapOpen }
    const shots = []
    const skipped = []
    setCaptureResult(null)
    setError('')
    let prevSize = null
    try {
      await api.startPromoCapture()
      document.body.classList.add('capture-mode')
      prevSize = await api.windowSize().catch(() => null)
      api.setWindowSize(1920, 1080)
      await wait(700)

      const shoot = async (screen, label, prepare, ready, skipReason) => {
        setCaptureBusy(label)
        await prepare()
        await wait(900)
        if (ready && !ready()) {
          skipped.push({ screen, reason: skipReason })
          return
        }
        shots.push(await api.capturePromoScreen(screen))
      }

      await shoot('biblioteca', 'Capturando Biblioteca…', async () => {
        setView('biblioteca'); setKillMapOpen(false); await wait(150); scrollMain(0)
      }, () => !!entry, 'nenhuma demo selecionada na Biblioteca')

      await shoot('momentos', 'Capturando Momentos de kill…', async () => {
        setView('biblioteca'); setKillMapOpen(true); await wait(1400)
        scrollToEl('.killmap-card'); await wait(300)
      }, () => !!entry && !!document.querySelector('.killmap'),
      'sem demo com posições de kill para o radar')

      await shoot('downloads', 'Capturando Downloads…', async () => {
        setView('downloads'); await wait(300); scrollToEl('.match-grid')
      }, () => !!document.querySelector('.match-card'),
      'partidas da FACEIT não listadas (liste antes de capturar)')

      await shoot('skins', 'Capturando Skins…', async () => {
        setView('config'); setConfigTab('skins'); await wait(300); scrollMain(0)
      }, () => (state.settings.skinSlots || []).length > 0,
      'nenhum slot de skin preenchido')

      await shoot('efeitos', 'Capturando Efeitos visuais…', async () => {
        setView('config'); setConfigTab('efeitos'); await wait(300); scrollMain(0)
      })

      await shoot('compilacao', 'Capturando Compilação…', async () => {
        setView('compilacao'); await wait(300); scrollMain(0)
      }, () => !!document.querySelector('.clip-card.active'),
      'nenhum clip selecionado na Compilação')

      const result = await api.finishPromoCapture(shots, skipped)
      setCaptureResult(result)
    } catch (e) {
      setError(String(e?.message || e))
    } finally {
      document.body.classList.remove('capture-mode')
      setView(prev.view); setConfigTab(prev.configTab); setKillMapOpen(prev.killMapOpen)
      if (prevSize?.w && prevSize?.h) api.setWindowSize(prevSize.w, prevSize.h)
      setCaptureBusy('')
    }
  }

  if (!state) return <div className="loading">Carregando cs2-clipei…</div>

  const enabled = seqs.filter((s) => s.enabled)
  const totalSec = entry ? enabled.reduce((a, s) => a + (s.endTick - s.startTick) / entry.summary.tickRate, 0) : 0
  const setupReady = state.setup.cs2.installed && state.setup.hlae.installed && state.setup.ffmpeg.installed
  const setSettings = (patch) => setState((prev) => ({ ...prev, settings: { ...prev.settings, ...patch } }))
  const skinSlot = (slot) => (state.settings.skinSlots || []).find((x) => x.slot === slot) || null
  const setSkinSlot = (slot, val) => {
    const rest = (state.settings.skinSlots || []).filter((x) => x.slot !== slot)
    setSettings({ skinSlots: val ? [...rest, val] : rest })
  }
  // Várias armas ao mesmo tempo: um slot por arma (defindex).
  const weaponSlots = (state.settings.skinSlots || []).filter((x) => x.slot === 'arma')
  const setWeaponSlot = (weaponName, val) => {
    const rest = (state.settings.skinSlots || []).filter(
      (x) => !(x.slot === 'arma' && x.weaponName === weaponName))
    setSettings({ skinSlots: val ? [...rest, val] : rest })
    if (!val) setExtraWeapons((w) => w.filter((n) => n !== weaponName))
  }
  const catalogWeapons = [...new Set(skinCatalog.filter((o) => o.slot === 'arma').map((o) => o.weaponName))]
  const knownWeapons = catalogWeapons.length ? catalogWeapons
    : ['AK-47', 'M4A4', 'M4A1-S', 'AWP', 'Desert Eagle', 'USP-S', 'Glock-18', 'SSG 08']
  const shownWeapons = [...new Set([...weaponSlots.map((x) => x.weaponName).filter(Boolean), ...extraWeapons])]
  const addableWeapons = knownWeapons.filter((n) => !shownWeapons.includes(n))
  const saveSettings = () => run('save', async () => {
    const s = await api.saveSettings(state.settings)
    setState((prev) => ({ ...prev, settings: s }))
  })

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand">cs2<span className="brand-mark">-</span>clipei</div>
        <nav>
          {[['biblioteca', 'Biblioteca'], ['downloads', 'Downloads'], ['compilacao', 'Compilação'], ['fila', 'Fila'], ['config', 'Configurações']].map(([id, label]) => (
            <button key={id} className={view === id ? 'nav active' : 'nav'} onClick={() => setView(id)}>
              {label}
              {id === 'fila' && state.jobs.some((j) => ['recording', 'encoding', 'preparing'].includes(j.status)) && <span className="dot" />}
            </button>
          ))}
        </nav>
        <div className="side-foot">
          <div className={setupReady ? 'setup-ok' : 'setup-warn'}>
            {setupReady ? '✓ Pronto para renderizar' : '⚠ Setup incompleto'}
          </div>
          <p>Local, sem conta.<br />Só reprodução de demos.</p>
        </div>
      </aside>

      <main className="main">
        {error && <div className="error">{error}</div>}

        {view === 'biblioteca' && (
          <>
            <header className="head">
              <div>
                <h1>Biblioteca</h1>
                <p>Importe uma demo, escolha o jogador e gere os clips das kills.</p>
              </div>
              <button className="primary" onClick={doImport} disabled={busy === 'import'}>
                {busy === 'import' ? 'Lendo demo…' : '+ Importar demo (.dem)'}
              </button>
            </header>

            {state.library.length === 0 ? (
              <div className="empty">
                <h2>Nenhuma demo ainda</h2>
                <p>Clique em “Importar demo” e selecione um arquivo <code>.dem</code> do CS2.</p>
              </div>
            ) : (
              <div className="grid">
                <section className="card list">
                  {state.library.map((e) => (
                    <button key={e.id} className={e.id === selectedId ? 'demo active' : 'demo'} title={e.name}
                      onClick={() => { setSelectedId(e.id); setSeqs([]); setSelectedRounds([]); setRoundFocus(0) }}>
                      <MapThumb map={e.summary.map} />
                      <span className="demo-meta">
                        <strong>{prettyMap(e.summary.map)}</strong>
                        <span>{score(e.summary.rounds)} · {e.summary.rounds.length} rounds</span>
                      </span>
                    </button>
                  ))}
                </section>

                {entry && (
                  <section className="card detail">
                    <div className="detail-head">
                      <div className="detail-title">
                        <h2>{prettyMap(entry.summary.map)}</h2>
                        <span className="detail-score"><span className="score-ct">{entry.summary.rounds.filter((r) => roundTeam(r) === 'team1').length}</span><span className="score-dash">–</span><span className="score-t">{entry.summary.rounds.filter((r) => roundTeam(r) === 'team2').length}</span></span>
                        <span className="muted">{entry.summary.rounds.length} rounds · {entry.summary.kills.length} kills</span>
                      </div>
                      <button className="ghost small" onClick={() => run('remove', async () => { await api.removeDemo(entry.id); setSelectedId(null); await refresh() })}>
                        Remover
                      </button>
                    </div>

                    <h3>Jogador <span className="muted small-text">clique para escolher · K/D/A</span></h3>
                    <div className="teams-grid">
                      {[['CT', 'Contraterroristas'], ['T', 'Terroristas']].map(([team, label]) => {
                        const members = entry.summary.players.filter((p) => p.team === team)
                        if (!members.length) return null
                        return (
                          <div key={team} className={`team-group ${team.toLowerCase()}`}>
                            <p className="team-group-head">
                              <span className={`team ${team}`}>{team}</span> {label}
                            </p>
                            {members.map((p) => (
                              <button key={p.steamId} className={p.steamId === playerId ? 'player-row active' : 'player-row'}
                                onClick={() => { setPlayerId(p.steamId); setSeqs([]); setSelectedRounds([]); setRoundFocus(0) }}>
                                <strong>{p.name}</strong>
                                <span className="kda" title="Kills / Mortes / Assists">{p.kills}/{p.deaths}/{p.assists || 0}</span>
                              </button>
                            ))}
                          </div>
                        )
                      })}
                      {entry.summary.players.some((p) => p.team !== 'CT' && p.team !== 'T') && (
                        <div className="team-group">
                          <p className="team-group-head">Sem time</p>
                          {entry.summary.players.filter((p) => p.team !== 'CT' && p.team !== 'T').map((p) => (
                            <button key={p.steamId} className={p.steamId === playerId ? 'player-row active' : 'player-row'}
                              onClick={() => { setPlayerId(p.steamId); setSeqs([]); setSelectedRounds([]); setRoundFocus(0) }}>
                              <strong>{p.name}</strong>
                              <span className="kda" title="Kills / Mortes / Assists">{p.kills}/{p.deaths}/{p.assists || 0}</span>
                            </button>
                          ))}
                        </div>
                      )}
                    </div>

                    <div className="rounds-head">
                      <h3>Rounds</h3>
                      <span className="rounds-summary">
                        {selectedRounds.length === 0
                          ? 'todos os rounds'
                          : `${selectedRounds.length} selecionado${selectedRounds.length > 1 ? 's' : ''}`}
                      </span>
                      <span className="rounds-filters">
                        <label className="inline-field">Mín. kills/round
                          <select value={minRoundKills} onChange={(e) => setMinRoundKills(Number(e.target.value))}>
                            {[0, 1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>{n === 0 ? 'qualquer' : n}</option>)}
                          </select>
                        </label>
                        <label className="inline-field">Mín. kills/clipe
                          <select value={minClipKills} onChange={(e) => setMinClipKills(Number(e.target.value))}>
                            {[0, 1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>{n === 0 ? 'qualquer' : n}</option>)}
                          </select>
                        </label>
                        {selectedRounds.length > 0 && (
                          <button className="small" onClick={() => setSelectedRounds([])}>Limpar</button>
                        )}
                      </span>
                    </div>
                    <p className="muted small-text rounds-hint">
                      Clique nos rounds para filtrar os clips (nenhum = todos). Pontos = suas kills; vermelho = headshot.
                    </p>
                    <div className="round-timeline" role="group" aria-label="Selecionar rounds">
                      {entry.summary.rounds.map((r) => {
                        const mine = playerKillsInRound(r.number)
                        return (
                          <button key={r.number}
                            title={`Round ${r.number} · placar ${scoreAt(r.number)} · vencedor ${r.winner || '—'} · ${mine.length} kills suas${mine.length ? `: ${mine.map((k) => k.weapon + (k.headshot ? ' (HS)' : '')).join(', ')}` : ''}`}
                            aria-pressed={selectedRounds.includes(r.number)}
                            className={`round-seg winner-${(r.winner || '').toLowerCase()}${selectedRounds.includes(r.number) ? ' active' : ''}${roundFocus === r.number ? ' focus' : ''}`}
                            onMouseEnter={() => setRoundFocus(r.number)}
                            onFocus={() => setRoundFocus(r.number)}
                            onClick={() => { toggleRound(r.number); setRoundFocus(r.number) }}>
                            <span className="round-seg-num">{r.number}</span>
                            <span className="round-seg-pips">
                              {mine.slice(0, 5).map((k, i) => (
                                <i key={i} className={k.headshot ? 'pip hs' : 'pip'} />
                              ))}
                              {mine.length > 5 && <span className="pip-more">+</span>}
                            </span>
                          </button>
                        )
                      })}
                    </div>
                    {(() => {
                      const r = entry.summary.rounds.find((x) => x.number === roundFocus)
                      if (!r) return <p className="round-detail muted">Passe o mouse ou clique num round para ver placar e suas kills.</p>
                      const mine = playerKillsInRound(r.number)
                      return (
                        <p className="round-detail">
                          <strong>Round {r.number}</strong>
                          <span className="round-detail-score">{scoreAt(r.number)}</span>
                          {r.winner && <span className={`team ${r.winner}`}>{r.winner}</span>}
                          {mine.length === 0
                            ? <span className="muted">sem kills suas</span>
                            : mine.map((k, i) => (
                              <span key={i} className="round-detail-kill" title={`${k.weapon}${k.headshot ? ' · headshot' : ''}`}>
                                <WeaponIcon icons={weaponIcons} weapon={k.weapon} size={36} />
                                {k.headshot && <i className="hs-dot" />}
                              </span>
                            ))}
                          <span className="muted">{selectedRounds.includes(r.number) ? '· selecionado' : ''}</span>
                        </p>
                      )
                    })()}

                    <div className="row">
                      <button className="primary" onClick={doGenerate} disabled={busy === 'seq' || !playerId}>
                        {busy === 'seq' ? 'Gerando…' : 'Gerar clips'}
                      </button>
                      {seqs.length > 0 && (
                        <span className="muted">{enabled.length} de {seqs.length} clips · {fmtTime(totalSec)} no total</span>
                      )}
                      {enabled.length > 0 && (
                        <>
                          <button className="primary" onClick={doRenderBatch} disabled={busy === 'render'}>
                            Renderizar selecionados ({enabled.length})
                          </button>
                          <label className="inline-field">
                            <input type="checkbox" checked={!!state.settings.concat}
                              onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, concat: e.target.checked } }))} />
                            vídeo único com todos os clips (com áudio)
                          </label>
                        </>
                      )}
                    </div>

                    {seqs.length > 0 && (
                      <div className="seqs">
                        {seqs.map((s, i) => (
                          <div key={s.id} className={s.enabled ? 'seq' : 'seq off'}>
                            <label>
                              <input type="checkbox" checked={s.enabled}
                                onChange={() => setSeqs(seqs.map((x, j) => j === i ? { ...x, enabled: !x.enabled } : x))} />
                              <strong>{s.type === 'multi-kill' ? `Multi-kill ×${s.events.length}` : 'Kill'}</strong>
                              <span className="muted">round {s.round} · {s.events.length} kill{s.events.length > 1 ? 's' : ''}</span>
                            </label>
                            <span className="muted">
                              {fmtTime(s.startTick / entry.summary.tickRate)} · {((s.endTick - s.startTick) / entry.summary.tickRate).toFixed(1)}s
                            </span>
                            <button className="small" disabled={!s.enabled || busy === 'render'} onClick={() => doRender(s)}>
                              Renderizar
                            </button>
                          </div>
                        ))}
                        <p className="warn">⚠ O render abre o CS2 via HLAE apenas para reproduzir a demo (modo <code>-insecure</code>). Nunca entre em partida assim.</p>
                      </div>
                    )}

                    <button className="ghost killmap-toggle" aria-expanded={killMapOpen}
                      onClick={() => setKillMapOpen((v) => !v)}>
                      Momentos de kill {killMapOpen ? '▴' : '▾'}
                      <span className="muted"> radar com onde cada kill aconteceu</span>
                    </button>
                    {killMapOpen && (
                      <KillMap key={entry.id} entry={entry} playerId={playerId} selectedRounds={selectedRounds} />
                    )}
                  </section>
                )}
              </div>
            )}
          </>
        )}

        {/* Downloads fica montado (só escondido) para a lista de
            partidas e o estado da aba persistirem ao trocar de aba,
            sem nova chamada à API ao voltar. */}
        <div style={{ display: view === 'downloads' ? 'block' : 'none' }}>
          <header className="head"><div><h1>Downloads</h1><p>Suas partidas da FACEIT, direto para a Biblioteca.</p></div></header>
          <FaceitPanel settings={state.settings} onSettings={setSettings}
            onImported={() => refresh()} />
          <div className="empty">
            <h2>Valve (share code)</h2>
            <p>Download por share code da Valve ainda não está implementado. Por enquanto, baixe a demo e importe o arquivo <code>.dem</code> na Biblioteca.</p>
          </div>
        </div>

        {/* Compilação fica montada (só escondida) para seleção,
            ordem e formulário do YouTube persistirem ao trocar
            de aba. */}
        <div style={{ display: view === 'compilacao' ? 'block' : 'none' }}>
          <header className="head"><div><h1>Compilação 16:9</h1><p>Fragmovie longo com clips de várias partidas, música contínua e envio ao YouTube.</p></div></header>
          <CompilationPanel settings={state.settings} onSettings={setSettings}
            jobs={state.jobs} run={run} />
        </div>

        {view === 'fila' && (
          <>
            <header className="head"><div><h1>Fila de render</h1><p>Gravação no CS2 em {state.settings.width}×{state.settings.height}@{state.settings.fps}, vídeo final em {state.settings.outputResolution && state.settings.outputResolution !== 'mesma' ? state.settings.outputResolution.replace('x','×') : `${state.settings.width}×${state.settings.height}`}. Um clipe por vez, em sequência.</p></div></header>
            {state.jobs.length === 0 ? (
              <div className="empty"><h2>Nenhum render ainda</h2><p>Gere os clips na Biblioteca e clique em “Renderizar”.</p></div>
            ) : state.jobs.map((j) => (
              <section key={j.id} className="card job">
                <div className="row between">
                  <strong>{j.title}</strong>
                  <span className={`status ${j.status}`}>{{
                    queued: 'Na fila', preparing: 'Preparando', recording: 'Gravando no CS2',
                    encoding: 'Encodando', done: 'Pronto', error: 'Erro', cancelled: 'Cancelado',
                  }[j.status] || j.status}</span>
                </div>
                <div className="bar"><div style={{ width: `${j.progress}%` }} /></div>
                {j.output && <p className="muted">Saída: {j.output}</p>}
                {j.error && <p className="error-inline">{j.error}</p>}
                {['recording', 'encoding', 'preparing', 'queued'].includes(j.status) && (
                  <button className="ghost" onClick={() => api.cancelRender(j.id)}>Cancelar</button>
                )}
                {j.logs?.length > 0 && <pre className="logs">{j.logs.join('\n')}</pre>}
              </section>
            ))}
          </>
        )}

        {view === 'config' && (
          <>
            <header className="head"><div><h1>Configurações</h1><p>Setup das ferramentas e preferências dos clips.</p></div></header>
            <div className="config-tabs" role="tablist">
              {[['setup', 'Setup'], ['video', 'Vídeo e HUD'], ['efeitos', 'Efeitos visuais'],
                ['skins', 'Skins'], ['edicao', 'Edição automática'], ['saida', 'Clips e saída'],
                ['sobre', 'Sobre']].map(([id, label]) => (
                <button key={id} role="tab" aria-selected={configTab === id}
                  className={configTab === id ? 'config-tab active' : 'config-tab'}
                  onClick={() => setConfigTab(id)}>{label}</button>
              ))}
            </div>

            {configTab === 'setup' && (
            <section className="card">
              <h2>Setup</h2>
              {[state.setup.cs2, state.setup.hlae, state.setup.ffmpeg, state.setup.mirvPov].filter(Boolean).map((t) => (
                <div key={t.name} className="tool">
                  <span className={t.installed ? 'ok' : 'missing'}>{t.installed ? '✓' : '○'}</span>
                  <div>
                    <strong>{t.name}{t.version ? ` ${t.version}` : ''}</strong>
                    <p className="muted">{t.installed ? t.path : t.detail}</p>
                  </div>
                </div>
              ))}
              <div className="row">
                <button className="primary" onClick={doInstall} disabled={busy === 'setup'}>
                  {busy === 'setup' ? 'Instalando…' : setupError ? 'Tentar de novo' : 'Instalar / atualizar HLAE + FFmpeg'}
                </button>
                <button className="ghost" onClick={() => run('cs2', async () => {
                  const setup = await api.chooseCS2Path()
                  setState((prev) => ({ ...prev, setup }))
                })}>Apontar cs2.exe manualmente</button>
              </div>
              <Details><p className="muted">Downloads só acontecem ao clicar no botão, das fontes oficiais, com SHA-256 conferido, numa pasta própria do app (sem administrador). Se a conexão travar, o app tenta de novo sozinho (até 3 vezes).</p></Details>
              {busy === 'setup' && setupProgress && (
                <div className="dl-progress">
                  <div className="row between">
                    <strong>Baixando {setupProgress.tool}…</strong>
                    <span className="muted">
                      {fmtMB(setupProgress.downloaded)}{setupProgress.total > 0 ? ` de ${fmtMB(setupProgress.total)}` : ''}
                      {setupProgress.total > 0 ? ` · ${setupProgress.percent.toFixed(0)}%` : ''}
                      {` · ${fmtSpeed(setupProgress.bytesPerSecond)}`}
                      {setupProgress.attempt > 1 ? ` · tentativa ${setupProgress.attempt}/${setupProgress.maxAttempts}` : ''}
                    </span>
                  </div>
                  <div className="bar"><div style={{ width: `${setupProgress.total > 0 ? Math.min(100, setupProgress.percent) : 0}%` }} /></div>
                </div>
              )}
              {setupError && <p className="error-inline">Não consegui concluir o setup: {setupError} Confira sua conexão e clique em “Tentar de novo” — o que já foi instalado é mantido.</p>}
              {setupLogs.length > 0 && <pre className="logs">{setupLogs.join('\n')}</pre>}
            </section>)}
            {configTab === 'video' && (
            <section className="card">
              <h2>Vídeo e HUD</h2>
              <p className="muted">São duas resoluções diferentes: a de <strong>gravação</strong> é como o CS2 abre para gravar (pode ser a que você joga, ex. 1280×960); a de <strong>saída</strong> é o tamanho do vídeo final. O YouTube classifica o vídeo pela altura: gravando em 960 e saindo igual, ele entrega no máximo 720p — com saída 1920×1080, libera 1080p mesmo jogando em 1280×960.</p>
              <div className="nums">
                <label className="field">Resolução de gravação (CS2)
                  <select value={['1280x960','1280x720','1920x1080','2560x1440','3840x2160'].includes(`${state.settings.width}x${state.settings.height}`) ? `${state.settings.width}x${state.settings.height}` : 'custom'}
                    onChange={(e) => { if (e.target.value === 'custom') return
                      const [w, h] = e.target.value.split('x').map(Number)
                      setState((prev) => ({ ...prev, settings: { ...prev.settings, width: w, height: h } })) }}>
                    <option value="1280x960">1280×960 (4:3, comum no CS2)</option>
                    <option value="1280x720">720p (1280×720)</option>
                    <option value="1920x1080">1080p (1920×1080)</option>
                    <option value="2560x1440">1440p (2560×1440)</option>
                    <option value="3840x2160">4K (3840×2160)</option>
                    <option value="custom">Personalizada…</option>
                  </select>
                </label>
                <label className="field">Largura de gravação personalizada
                  <input type="number" min="320" max="7680" step="2" value={state.settings.width}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, width: Number(e.target.value) } }))} />
                </label>
                <label className="field">Altura de gravação personalizada
                  <input type="number" min="240" max="4320" step="2" value={state.settings.height}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, height: Number(e.target.value) } }))} />
                </label>
                <label className="field">Resolução de saída (vídeo final)
                  <select value={state.settings.outputResolution || 'mesma'}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, outputResolution: e.target.value } }))}>
                    <option value="mesma">Mesma da gravação</option>
                    <option value="1920x1080">1080p (1920×1080) — libera 1080p no YouTube</option>
                    <option value="2560x1440">1440p (2560×1440)</option>
                    <option value="3840x2160">4K (3840×2160)</option>
                  </select>
                </label>
                <label className="field">Enquadramento (gravação 4:3 → saída 16:9)
                  <select value={state.settings.outputFit || 'barras'}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, outputFit: e.target.value } }))}>
                    <option value="barras">Barras laterais (sem distorcer nem cortar)</option>
                    <option value="esticar">Esticar para 16:9 (estilo stretched)</option>
                    <option value="crop">Preencher cortando topo e base</option>
                  </select>
                </label>
                <label className="field">Modo de exibição do CS2
                  <select value={state.settings.displayMode || 'fullscreen'}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, displayMode: e.target.value } }))}>
                    <option value="fullscreen">Tela cheia</option>
                    <option value="windowed">Janela</option>
                    <option value="borderless">Janela sem bordas</option>
                  </select>
                </label>
                <label className="field">FPS de gravação
                  <select value={state.settings.fps}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, fps: Number(e.target.value) } }))}>
                    {[30, 60, 120, 240].map((n) => <option key={n} value={n}>{n} fps</option>)}
                  </select>
                </label>
                <label className="field">Qualidade
                  <select value={state.settings.quality}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, quality: e.target.value } }))}>
                    <option value="leve">Leve (arquivo menor)</option>
                    <option value="equilibrada">Equilibrada</option>
                    <option value="alta">Alta</option>
                    <option value="maxima">Máxima</option>
                  </select>
                </label>
                <label className="field">Encoder
                  <select value={state.settings.encoder}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, encoder: e.target.value } }))}>
                    <option value="x264">x264 (CPU, sempre funciona)</option>
                    <option value="nvenc">NVENC (NVIDIA)</option>
                    <option value="amf">AMF (AMD)</option>
                    <option value="qsv">Quick Sync (Intel)</option>
                  </select>
                </label>
                <label className="field">HUD do clipe
                  <select value={state.settings.hudPreset}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, hudPreset: e.target.value } }))}>
                    <option value="pov">POV — igual ao jogo</option>
                    <option value="clean">Limpa — só killfeed e mira</option>
                    <option value="none">Sem HUD</option>
                  </select>
                </label>
                <label className="field">X-ray dos jogadores
                  <select value={state.settings.xray ? '1' : '0'}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, xray: e.target.value === '1' } }))}>
                    <option value="0">Desligado (igual ao POV)</option>
                    <option value="1">Ligado</option>
                  </select>
                </label>
                <label className="field">Killfeed
                  <select value={state.settings.killfeed ? '1' : '0'}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, killfeed: e.target.value === '1' } }))}>
                    <option value="1">Mostrar (igual ao POV)</option>
                    <option value="0">Ocultar</option>
                  </select>
                </label>
                <label className="field">HUD POV (mirv_pov experimental)
                  <select value={state.settings.mirvPov ? '1' : '0'}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, mirvPov: e.target.value === '1' } }))}>
                    <option value="0">Desligado (padrão — preset POV do app)</option>
                    <option value="1">Ligado — HUD/radar/voz de POV de verdade</option>
                  </select>
                </label>
                <label className="field">Voz no mirv_pov
                  <select value={state.settings.mirvPovVoiceOff ? 'off' : 'team'}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, mirvPovVoiceOff: e.target.value === 'off' } }))}>
                    <option value="team">Só o time do jogador (padrão do mirv_pov)</option>
                    <option value="off">Original da demo (sem roteamento)</option>
                  </select>
                </label>
                <label className="field">Plugin POV (experimental)
                  <select value={state.settings.povPlugin ? '1' : '0'}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, povPlugin: e.target.value === '1' } }))}>
                    <option value="0">Desligado (padrão)</option>
                    <option value="1">Ligado — etapa 2: comando cs2clipei_pov no console</option>
                  </select>
                </label>
              </div>
              <Details>
              <p className="muted">HUD POV (mirv_pov experimental): usa o mirv_pov do fork aberto WangChuDi/advancedfx (baseado em MulNX_CS2), que troca a HUD de demo pela HUD/radar/voz de POV de verdade. É código de terceiros sob licença AGPL-3.0-only: ao ligar e salvar, rode o setup para o app baixar a DLL direto do GitHub do fork (hash SHA-256 conferido, pasta separada, sem tocar no HLAE oficial) — a fonte correspondente fica em github.com/WangChuDi/advancedfx/releases. Só reprodução de demo com -insecure, nunca em partida; pode quebrar com atualizações do CS2. Se algo falhar, desligue e renderize de novo pelo caminho padrão.</p>
              <p className="muted">Plugin POV experimental: injeta a DLL própria do cs2-clipei no CS2 (junto do HLAE) para, nas próximas etapas, trocar a HUD de demo pela do POV. Nesta etapa ela registra o comando cs2clipei_pov {'<0|1|status>'} no console do CS2 e guarda o estado — ainda não muda a HUD. Só funciona em reprodução de demo com -insecure, nunca em partida; pode quebrar com atualizações do CS2 e antivírus pode implicar com a DLL. Se algo falhar, desligue e renderize de novo.</p>
              <p className="muted">Gravação x saída: a resolução de gravação abre o CS2 daquele tamanho para gravar; a de saída é o tamanho do MP4 final, obtido com upscale de qualidade (lanczos) no encode — gravar em 1280×960 e sair em 1920×1080 não inventa detalhe, mas libera o 1080p (e o bitrate maior) no YouTube, que classifica pela altura do vídeo. Enquadramento só importa quando os formatos diferem (ex. gravação 4:3 para saída 16:9): barras laterais preservam a imagem inteira, esticar preenche a tela distorcendo (como o stretched no monitor) e crop preenche cortando topo/base (pode cortar HUD). Resolução de gravação personalizada: largura/altura livres (ajustadas para números pares ao salvar). Modo janela grava na resolução escolhida sem tomar a tela toda. FPS/resoluções maiores = arquivo e tempo de render maiores. Encoder de GPU só funciona se sua placa suportar; na dúvida, x264. Salve para aplicar.</p>
              </Details>
              <button className="primary" onClick={() => run('save', async () => {
                const s = await api.saveSettings(state.settings)
                setState((prev) => ({ ...prev, settings: s }))
              })}>Salvar vídeo/HUD</button>
            </section>)}
            {configTab === 'efeitos' && (
            <section className="card">
              <h2>Efeitos visuais</h2>
              <div className="nums">
                <label className="field">FOV da câmera
                  <select value={state.settings.fov || 0}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, fov: Number(e.target.value) } }))}>
                    <option value={0}>Padrão do jogo (90)</option>
                    {[80, 90, 100, 103, 110, 120].map((n) => <option key={n} value={n}>{n}</option>)}
                  </select>
                </label>
                <label className="field">Viewmodel (arma na tela)
                  <select value={state.settings.viewmodel || ''}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, viewmodel: e.target.value } }))}>
                    <option value="">Padrão (o do jogador)</option>
                    <option value="compacto">Compacto — menor, no canto</option>
                    <option value="classico">Clássico — maior, central</option>
                    <option value="oculto">Oculto — sem arma na tela</option>
                  </select>
                </label>
                <label className="field">Cor do killfeed — Terrorista
                  <select value={state.settings.killfeedColorT || ''}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, killfeedColorT: e.target.value } }))}>
                    <option value="">Padrão do jogo</option>
                    {[['red','Vermelho'],['yellow','Amarelo'],['magenta','Magenta'],['white','Branco'],['green','Verde'],['cyan','Ciano'],['blue','Azul'],['black','Preto']].map(([v,l]) => <option key={v} value={v}>{l}</option>)}
                  </select>
                </label>
                <label className="field">Cor do killfeed — CT
                  <select value={state.settings.killfeedColorCT || ''}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, killfeedColorCT: e.target.value } }))}>
                    <option value="">Padrão do jogo</option>
                    {[['blue','Azul'],['cyan','Ciano'],['white','Branco'],['green','Verde'],['red','Vermelho'],['yellow','Amarelo'],['magenta','Magenta'],['black','Preto']].map(([v,l]) => <option key={v} value={v}>{l}</option>)}
                  </select>
                </label>
                <label className="field">Cores de smoke / trails / x-ray
                  <select value={state.settings.elementColors || ''}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, elementColors: e.target.value } }))}>
                    <option value="">Padrão do jogo</option>
                    <option value="vermelho-azul">T vermelho × CT azul</option>
                    <option value="laranja-ciano">T amarelo × CT ciano</option>
                    <option value="magenta-verde">T magenta × CT verde</option>
                    <option value="branco-branco">Tudo branco</option>
                  </select>
                </label>
                <label className="field">Profundidade de campo (DOF)
                  <select value={state.settings.dof || ''}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, dof: e.target.value } }))}>
                    <option value="">Desligado</option>
                    <option value="suave">Suave — fundo longe desfocado</option>
                    <option value="forte">Forte — desfoque mais perto</option>
                  </select>
                </label>
                <label className="field">Fog / clima do mapa
                  <select value={state.settings.fog || ''}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, fog: e.target.value } }))}>
                    <option value="">Padrão do mapa</option>
                    <option value="claro">Névoa clara</option>
                    <option value="escuro">Névoa escura</option>
                    <option value="azul">Tint azul</option>
                    <option value="quente">Tint quente</option>
                  </select>
                </label>
                <label className="field">Limpeza de câmera
                  <select value={state.settings.cameraCleanup ? '1' : '0'}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, cameraCleanup: e.target.value === '1' } }))}>
                    <option value="0">Desligado (igual ao jogo)</option>
                    <option value="1">Ligado — sem soco da câmera/balanço da arma</option>
                  </select>
                </label>
                <label className="field">Input overlay (WASD + mouse)
                  <select value={state.settings.inputOverlay ? '1' : '0'}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, inputOverlay: e.target.value === '1' } }))}>
                    <option value="0">Desligado</option>
                    <option value="1">Ligado — teclas do jogador no vídeo</option>
                  </select>
                </label>
                <div className="field">Input overlay — posição na tela
                  <OverlayPicker settings={state.settings} onChange={setSettings} />
                </div>
                <label className="field">Input overlay — tamanho
                  <select value={state.settings.inputOverlaySize || ''}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, inputOverlaySize: e.target.value } }))}>
                    <option value="p">P</option>
                    <option value="">M</option>
                    <option value="g">G</option>
                  </select>
                </label>
                <label className="field">Input overlay — offset de sincronia (ms)
                  <input type="number" step="10" min="-500" max="500" value={state.settings.inputOverlayOffsetMs || 0}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, inputOverlayOffsetMs: Number(e.target.value) } }))} />
                </label>
                <label className="field">Motion blur (sampler HLAE)
                  <select value={state.settings.motionBlur || 0}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, motionBlur: Number(e.target.value) } }))}>
                    <option value={0}>Desligado</option>
                    <option value={300}>300 FPS — leve (~5× o render a 60)</option>
                    <option value={600}>600 FPS — recomendado (~10×)</option>
                    <option value={900}>900 FPS — máximo (~15×)</option>
                  </select>
                </label>
                <label className="field">Correção de cor do vídeo
                  <select value={state.settings.colorGrade || ''}
                    onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, colorGrade: e.target.value } }))}>
                    <option value="">Sem correção</option>
                    <option value="vivido">Vívido</option>
                    <option value="cinema">Cinema</option>
                    <option value="frio">Frio</option>
                    <option value="quente">Quente</option>
                    <option value="pb">Preto e branco</option>
                  </select>
                </label>
              </div>
              <Details>
                <p className="muted">Tudo desligado por padrão — com tudo no padrão, a gravação é idêntica à de antes. Os efeitos valem com ou sem o mirv_pov. Cores de smoke/trails só pegam em granadas lançadas depois que o clip começa. A correção de cor é aplicada no vídeo inteiro, incluindo a HUD. O input overlay lê as teclas dos usercmds da demo (WASD, mouse, Shift, Ctrl, Space — pulo no scroll acende com um flash) e é queimado no vídeo na pós-produção: cada clip é re-encodado (um pouco mais lento, barato no NVENC) e o vídeo único continua rápido. Se as teclas parecerem adiantadas/atrasadas, ajuste o offset em ms. Motion blur usa o sampler do HLAE: o CS2 renderiza a 300/600/900 FPS e mistura os frames gerando o clip no seu FPS — visual cinematográfico, mas o render fica ~5×/10×/15× mais lento (a 60 FPS) e a HUD também borra em movimentos rápidos. Comece com 300 num clip curto.</p>
              </Details>
              <button className="primary" onClick={saveSettings}>Salvar efeitos</button>
            </section>)}
            {configTab === 'edicao' && (
            <section className="card">
              <h2>Edição automática</h2>
              <div className="row between">
                <span className="muted small-text">Opção secundária por clip. Para vídeo longo 16:9 estilo fragmovie, use a aba Compilação.</span>
                <button className="small" onClick={() => setSettings({ editVertical: 'blur', editKillTexts: true })}>Pronto para postar</button>
              </div>
              <div className="field">Formato vertical 9:16 (TikTok / Reels / Shorts)
                <div className="edit-vertical-picker">
                  {[['', 'Desligado', 'edit-thumb-off'], ['crop', 'Crop central', 'edit-thumb-crop'], ['blur', 'Fundo desfocado', 'edit-thumb-blur']].map(([v, label, cls]) => (
                    <button key={v || 'off'} type="button"
                      className={`edit-thumb ${cls}${(state.settings.editVertical || '') === v ? ' active' : ''}`}
                      onClick={() => setSettings({ editVertical: v })}>
                      <span className="edit-thumb-frame"><span className="edit-thumb-inner" /></span>
                      {label}
                    </button>
                  ))}
                </div>
              </div>
              <div className="nums">
                <label className="field">Textos de kill no vídeo
                  <select value={state.settings.editKillTexts ? '1' : '0'}
                    onChange={(e) => setSettings({ editKillTexts: e.target.value === '1' })}>
                    <option value="0">Desligado</option>
                    <option value="1">Ligado — quem eliminou quem, no momento da kill</option>
                  </select>
                </label>
                <label className="field">Intro
                  <select value={state.settings.editIntro ? '1' : '0'}
                    onChange={(e) => setSettings({ editIntro: e.target.value === '1' })}>
                    <option value="0">Desligada</option>
                    <option value="1">Ligada — cartão inicial com seu nome/canal</option>
                  </select>
                </label>
                <label className="field">Outro
                  <select value={state.settings.editOutro ? '1' : '0'}
                    onChange={(e) => setSettings({ editOutro: e.target.value === '1' })}>
                    <option value="0">Desligada</option>
                    <option value="1">Ligada — cartão final com seu nome/canal</option>
                  </select>
                </label>
                <label className="field">Nome do jogador / canal (intro e outro)
                  <input type="text" maxLength={80} placeholder="Vazio = nome do jogador da demo"
                    value={state.settings.editTitle || ''}
                    onChange={(e) => setSettings({ editTitle: e.target.value })} />
                </label>
                <label className="field">Barra de progresso do clip
                  <select value={state.settings.editProgressBar ? '1' : '0'}
                    onChange={(e) => setSettings({ editProgressBar: e.target.value === '1' })}>
                    <option value="0">Desligada</option>
                    <option value="1">Ligada — barrinha laranja na base</option>
                  </select>
                </label>
              </div>
              <label className="field">Música de fundo
                <div className="row">
                  <input readOnly placeholder="Nenhuma (clique em Escolher…)"
                    value={state.settings.editMusicPath || ''} />
                  <button className="ghost" onClick={() => run('music', async () => {
                    const path = await api.chooseMusicFile()
                    if (path) setSettings({ editMusicPath: path })
                  })}>Escolher…</button>
                  {state.settings.editMusicPath && (
                    <button className="ghost" onClick={() => setSettings({ editMusicPath: '' })}>Remover</button>
                  )}
                </div>
              </label>
              <div className="nums">
                <label className="field">Volume da música ({state.settings.editMusicVolume ?? 18}%)
                  <input type="range" min="1" max="100" value={state.settings.editMusicVolume ?? 18}
                    onChange={(e) => setSettings({ editMusicVolume: Number(e.target.value) })} />
                </label>
                <label className="field">Ducking (abaixar sob o som do jogo)
                  <select value={state.settings.editMusicDucking ? '1' : '0'}
                    onChange={(e) => setSettings({ editMusicDucking: e.target.value === '1' })}>
                    <option value="0">Desligado — volume fixo</option>
                    <option value="1">Ligado — música abaixa nos tiros/voz</option>
                  </select>
                </label>
              </div>
              <Details>
                <p className="muted">Tudo desligado por padrão. Ligado, cada clip renderizado ganha um arquivo adicional ao lado do original — <code>-vertical.mp4</code> (1080×1920) ou <code>-editado.mp4</code> — com o que você ligou aqui; o clip original e o vídeo único continuam iguais. “Pronto para postar” liga vertical com fundo desfocado + textos de kill de uma vez. A música toca só sob o clip (intro/outro em silêncio), repete se for curta e usa só arquivos seus — confira os direitos antes de postar. Se a edição falhar, o clip original é entregue igual e o aviso fica no log do job. Salve para aplicar.</p>
              </Details>
              <button className="primary" onClick={saveSettings}>Salvar edição</button>
            </section>)}
            {configTab === 'skins' && (
            <section className="card">
              <h2>Skins na demo</h2>
              <div className="row between">
                <label className="inline-field">
                  <input type="checkbox" checked={!!state.settings.skinSwap}
                    onChange={(e) => setSettings({ skinSwap: e.target.checked })} />
                  Trocar skins (experimental)
                </label>
                <button className="ghost" onClick={() => run('skins', async () => setSkinCatalog(await api.listSkinCatalog()))}>
                  {skinCatalog.length ? `Catálogo carregado (${skinCatalog.length})` : 'Carregar catálogo'}
                </button>
              </div>
              <div className="skin-slots">
                {shownWeapons.map((name) => (
                  <SkinSlotCard key={name} title={name} icon="" slot="arma" weaponName={name}
                    catalog={skinCatalog}
                    value={weaponSlots.find((x) => x.weaponName === name) || null}
                    onChange={(v) => setWeaponSlot(name, v)} />
                ))}
                <SkinSlotCard title="Faca" icon="" slot="faca" catalog={skinCatalog}
                  value={skinSlot('faca')} onChange={(v) => setSkinSlot('faca', v)} />
                <SkinSlotCard title="Luva" icon="" slot="luva" catalog={skinCatalog}
                  value={skinSlot('luva')} onChange={(v) => setSkinSlot('luva', v)} />
              </div>
              {addableWeapons.length > 0 && (
                <div className="row">
                  <select className="skin-add" defaultValue=""
                    onChange={(e) => { if (e.target.value) setExtraWeapons((w) => [...w, e.target.value]); e.target.value = '' }}>
                    <option value="">+ Adicionar arma (M4, AWP, Desert Eagle…)</option>
                    {addableWeapons.map((n) => <option key={n} value={n}>{n}</option>)}
                  </select>
                </div>
              )}
              <Details>
                <p className="muted">Reescreve uma cópia temporária da demo com os finishes novos (a original nunca é tocada; a cópia é apagada depois). Várias trocas de uma vez; se uma falhar, as outras seguem e o log avisa. A faca troca até de modelo (ex.: Classic → Butterfly Doppler). Arma e luva: só finish de item que já tinha skin na demo, mesmo modelo; sem agentes nesta versão. Catálogo e imagens: ByMykel/CSGO-API (MIT), baixados em runtime com cache local.</p>
              </Details>
              <button className="primary" onClick={saveSettings}>Salvar skins</button>
            </section>)}
            {configTab === 'saida' && (
            <section className="card">
              <h2>Clips e saída</h2>
              <label className="field">Pasta de saída
                <div className="row">
                  <input readOnly value={state.settings.outputDir} />
                  <button className="ghost" onClick={() => run('out', async () => {
                    const dir = await api.chooseOutputDir()
                    setState((prev) => ({ ...prev, settings: { ...prev.settings, outputDir: dir } }))
                  })}>Escolher…</button>
                </div>
              </label>
              <div className="nums">
                {[['pre', 'Segundos antes da kill'], ['post', 'Segundos depois'], ['multiGap', 'Multi-kill até (s)'], ['mergeGap', 'Fundir clips a menos de (s)']].map(([key, label]) => (
                  <label key={key} className="field">{label}
                    <input type="number" step="0.5" min="0" value={state.settings[key]}
                      onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, [key]: Number(e.target.value) } }))} />
                  </label>
                ))}
              </div>
              <button className="primary" onClick={() => run('save', async () => {
                const s = await api.saveSettings(state.settings)
                setState((prev) => ({ ...prev, settings: s }))
              })}>Salvar</button>
              <p className="muted">Dados do app: {state.setup.dataDir || '—'}<br />Ferramentas: {state.setup.toolsDir || '—'}</p>
            </section>)}
            {configTab === 'sobre' && (
            <section className="card">
              <h2>Sobre</h2>
              <p className="muted">cs2-clipei — da demo do CS2 ao fragmovie, tudo local, sem conta.</p>
              <h3>Vídeo de apresentação</h3>
              <p className="muted">Gera capturas em alta resolução das telas com os seus dados
                reais (Biblioteca, Momentos de kill, Downloads, Skins, Efeitos e Compilação),
                numa pasta pronta para enviar a quem vai montar o vídeo. O app navega sozinho
                pelas telas e volta para onde estava. Tela vazia é pulada e anotada no
                manifesto da pasta. Nada é enviado automaticamente, e campos de credencial
                (chave da FACEIT, segredo do YouTube) são escondidos durante a captura.</p>
              <p className="muted">Para sair completo, antes de capturar: selecione uma demo na
                Biblioteca, liste as partidas nos Downloads, preencha os slots de Skins e
                selecione clips na Compilação.</p>
              <div className="row">
                <button className="primary" onClick={doPromoCapture} disabled={!!captureBusy}>
                  {captureBusy || 'Gerar capturas para vídeo'}
                </button>
                {captureBusy && <span className="muted capture-status">Não feche o app…</span>}
              </div>
              <h3>Gravação automática dos clips</h3>
              <p className="muted">Com a opção ligada, a próxima renderização grava a sua tela
                enquanto o CS2 abre e grava os clips sozinho. Ao final, uma pasta de capturas
                na pasta de saída recebe o vídeo acelerado (timelapse) e uma cópia do clip
                pronto — a cena principal do vídeo de apresentação. A gravação é só local,
                nada é enviado, e se a captura falhar a renderização continua normalmente.
                Custo: captura a 15 fps com largura máxima de 1280px, para não atrapalhar
                a gravação do HLAE.</p>
              <label className="inline-field">
                <input type="checkbox" checked={!!state.settings.recordScreenCapture}
                  onChange={async (e) => {
                    const next = { ...state.settings, recordScreenCapture: e.target.checked }
                    setState((prev) => ({ ...prev, settings: next }))
                    const s = await api.saveSettings(next)
                    setState((prev) => ({ ...prev, settings: s }))
                  }} />
                Gravar tela durante a renderização (para vídeo)
              </label>
              {!!state.settings.recordScreenCapture && (
                <p className="warn">A tela inteira será gravada durante a próxima renderização,
                  do lançamento do CS2 até o fim da sessão. Feche o que não quer mostrar no vídeo.</p>
              )}
              {captureResult && (
                <div>
                  <p className="muted">
                    Pronto: {captureResult.manifest.shots.length} captura(s) em
                    <br /><code>{captureResult.folder}</code>
                  </p>
                  {captureResult.manifest.skipped.length > 0 && (
                    <p className="muted">Faltaram: {captureResult.manifest.skipped
                      .map((s) => `${s.screen} (${s.reason})`).join('; ')}.
                      Prepare a tela e gere de novo para completar.</p>
                  )}
                  <p className="muted">Confira as imagens e envie a pasta zipada para montar o vídeo.</p>
                </div>
              )}
            </section>)}
          </>
        )}
      </main>
    </div>
  )
}
