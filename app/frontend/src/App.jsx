import { useEffect, useId, useMemo, useRef, useState } from 'react'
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

// --- Componentes visuais das Configurações (v0.28.0, preview
// aprovado pelo Yan): presets, segmentados, toggles, miniaturas
// clicáveis e swatches no lugar de selects e parágrafos. A cena é
// desenho vetorial próprio (sem imagem do jogo redistribuída).
const Help = ({ text }) => (
  <span className="cfg-help" title={text} aria-label={text} tabIndex={0}>?</span>
)

const Seg = ({ value, options, onChange, wide = false, label }) => (
  <div className={wide ? 'cfg-seg wide' : 'cfg-seg'} role="group" aria-label={label}>
    {options.map(([v, l]) => (
      <button key={String(v)} type="button"
        className={value === v ? 'sel' : ''} aria-pressed={value === v}
        onClick={() => onChange(v)}>{l}</button>
    ))}
  </div>
)


// Dropdown próprio (v0.41.2): o <select> nativo abria a lista
// branca do Windows, ilegível no tema escuro (print do Yan na aba
// Skins). Este é o único seletor de lista do app: dark/esmeralda,
// busca quando a lista é longa, teclado (setas, Enter, Esc,
// Home/End, digitar para pular) e fecha ao clicar fora.
function Dropdown({ value, options, onChange, label, placeholder,
  className = '', btnClassName = '', searchable }) {
  const [open, setOpen] = useState(false)
  const [up, setUp] = useState(false)
  const [query, setQuery] = useState('')
  const [hi, setHi] = useState(0)
  const rootRef = useRef(null)
  const btnRef = useRef(null)
  const searchRef = useRef(null)
  const listRef = useRef(null)
  const id = useId().replace(/[^a-zA-Z0-9]/g, '')
  const canSearch = searchable ?? options.length > 8
  const selIdx = options.findIndex(([v]) => v === value)
  const shown = canSearch && query
    ? options.filter(([, l]) => String(l).toLowerCase().includes(query.toLowerCase()))
    : options

  const close = (focusBtn = false) => {
    setOpen(false); setQuery('')
    if (focusBtn) btnRef.current?.focus()
  }
  const openPanel = () => {
    const r = rootRef.current?.getBoundingClientRect()
    setUp(!!r && window.innerHeight - r.bottom < 320 && r.top > 320)
    setQuery('')
    setHi(selIdx >= 0 ? selIdx : 0)
    setOpen(true)
  }
  const pick = (v) => { close(true); onChange(v) }

  useEffect(() => {
    if (!open) return
    const onDown = (e) => {
      if (!rootRef.current?.contains(e.target)) close()
    }
    document.addEventListener('pointerdown', onDown)
    if (canSearch) searchRef.current?.focus()
    return () => document.removeEventListener('pointerdown', onDown)
  }, [open, canSearch])

  useEffect(() => {
    listRef.current?.querySelector(`[data-idx="${hi}"]`)
      ?.scrollIntoView({ block: 'nearest' })
  }, [hi, open])

  const onKey = (e) => {
    if (!open) {
      if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) {
        e.preventDefault(); openPanel()
      }
      return
    }
    if (e.key === 'Escape') { e.preventDefault(); close(true) }
    else if (e.key === 'ArrowDown') {
      e.preventDefault(); setHi((h) => Math.min(shown.length - 1, h + 1))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault(); setHi((h) => Math.max(0, h - 1))
    } else if (e.key === 'Home') { e.preventDefault(); setHi(0) }
    else if (e.key === 'End') { e.preventDefault(); setHi(shown.length - 1) }
    else if (e.key === 'Enter' && shown[hi]) {
      e.preventDefault(); pick(shown[hi][0])
    } else if (!canSearch && e.key.length === 1) {
      const i = options.findIndex(([, l]) =>
        String(l).toLowerCase().startsWith(e.key.toLowerCase()))
      if (i >= 0) setHi(i)
    }
  }

  return (
    <span ref={rootRef} className={`dd ${className}${up ? ' up' : ''}`}
      onKeyDown={onKey}>
      <button ref={btnRef} type="button" aria-label={label}
        className={`dd-btn ${btnClassName}${open ? ' open' : ''}`}
        aria-haspopup="listbox" aria-expanded={open}
        aria-controls={`${id}-list`}
        onClick={() => (open ? close() : openPanel())}>
        <span className="dd-btn-lab">
          {selIdx >= 0 ? options[selIdx][1] : placeholder}
        </span>
        <span className="dd-chev" aria-hidden="true">▾</span>
      </button>
      {open && (
        <span className="dd-panel">
          {canSearch && (
            <input ref={searchRef} className="dd-search" type="text"
              placeholder="Buscar…" aria-label={`Buscar em ${label || 'opções'}`}
              value={query}
              onChange={(e) => { setQuery(e.target.value); setHi(0) }} />
          )}
          <span ref={listRef} id={`${id}-list`} role="listbox"
            aria-label={label} className="dd-list">
            {shown.length === 0 && (
              <span className="dd-empty">Nada encontrado</span>
            )}
            {shown.map(([v, l], i) => (
              <button key={String(v)} type="button" role="option"
                data-idx={i} aria-selected={v === value}
                className={`dd-opt${i === hi ? ' hi' : ''}${v === value ? ' sel' : ''}`}
                onMouseEnter={() => setHi(i)}
                onClick={() => pick(v)}>
                <span className="dd-opt-lab">{l}</span>
                {v === value && <span aria-hidden="true">✓</span>}
              </button>
            ))}
          </span>
        </span>
      )}
    </span>
  )
}

const Toggle = ({ on, onChange, label }) => (
  <button type="button" role="switch" aria-checked={!!on} aria-label={label}
    className={on ? 'cfg-toggle on' : 'cfg-toggle'}
    onClick={() => onChange(!on)} />
)

const ToggleRow = ({ on, onChange, children }) => (
  <span className="cfg-trow">
    <Toggle on={on} onChange={onChange} label={typeof children === 'string' ? children : undefined} />
    {children}
  </span>
)

const Presets = ({ options, selected, onPick }) => (
  <div className="cfg-presets">
    <span className="cfg-plabel">Preset</span>
    {options.map(([id, label]) => (
      <button key={id} type="button"
        className={selected === id ? 'cfg-pchip sel' : 'cfg-pchip'}
        aria-pressed={selected === id} onClick={() => onPick(id)}>
        {selected === id && <span className="cfg-ck">✓</span>}{label}
      </button>
    ))}
    <span className="cfg-pnote">Tudo continua editável abaixo</span>
  </div>
)

// Cena vetorial de miniatura (céu, prédios, rua, mira). `gun`
// desenha a arma no canto (viewmodel); `children` sobrepõe HUD.
function Scene({ gun = 0, filter, overlay, viewBox = '0 0 160 90', children }) {
  return (
    <span className="cfg-scene" style={filter ? { filter } : undefined}>
      <svg viewBox={viewBox} preserveAspectRatio="xMidYMid slice" aria-hidden="true">
        <defs>
          <linearGradient id="cfg-sky" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0" stopColor="#8fa5b5" />
            <stop offset=".62" stopColor="#c9c3ab" />
            <stop offset="1" stopColor="#a89f83" />
          </linearGradient>
        </defs>
        <rect width="160" height="90" fill="url(#cfg-sky)" />
        <rect y="58" width="160" height="32" fill="#5c5a4e" />
        <rect y="58" width="160" height="3" fill="#6e6a58" />
        <rect x="6" y="26" width="34" height="34" fill="#7a7263" />
        <rect x="12" y="32" width="8" height="10" fill="#4c463c" />
        <rect x="26" y="32" width="8" height="10" fill="#4c463c" />
        <rect x="118" y="20" width="38" height="40" fill="#6b6455" />
        <rect x="126" y="28" width="9" height="12" fill="#45403a" />
        <rect x="141" y="28" width="9" height="12" fill="#45403a" />
        <rect x="58" y="44" width="20" height="16" fill="#8a7a5c" />
        <rect x="88" y="50" width="14" height="10" fill="#77684e" />
        <polygon points="62,90 76,60 88,60 104,90" fill="#4e4c42" />
        <g stroke="#ffffff" strokeWidth="1.4" opacity=".92">
          <line x1="80" y1="40" x2="80" y2="43" /><line x1="80" y1="47" x2="80" y2="50" />
          <line x1="75" y1="45" x2="78" y2="45" /><line x1="82" y1="45" x2="85" y2="45" />
        </g>
        {gun > 0 && (
          <g transform={`translate(${160 - gun} ${90 - gun * 0.44}) scale(${gun / 90})`}>
            <polygon points="88,6 60,10 44,12 30,20 8,26 4,34 26,32 40,26 46,38 56,38 54,24 72,18 88,16" fill="#232326" />
            <polygon points="88,6 60,10 58,14 88,12" fill="#333338" />
            <rect x="30" y="14" width="16" height="4" rx="2" fill="#2c2c30" />
          </g>
        )}
      </svg>
      {overlay && <span className="cfg-scene-overlay" style={{ background: overlay }} />}
      {children}
    </span>
  )
}

const Tile = ({ sel, label, onClick, children, height }) => (
  <button type="button" className={sel ? 'cfg-tile sel' : 'cfg-tile'}
    aria-pressed={!!sel} onClick={onClick}>
    <span className="cfg-tile-frame" style={height ? { height } : undefined}>{children}</span>
    <span className="cfg-tile-lab">{label}</span>
  </button>
)

const CfgCard = ({ title, help, right, children }) => (
  <section className="cfg-card">
    <h2>{title}{help && <Help text={help} />}{right}</h2>
    {children}
  </section>
)

const CfgRow = ({ label, children }) => (
  <div className="cfg-row">
    {label && <span className="cfg-lab">{label}</span>}
    {children}
  </div>
)

// Skins — direção C "Foco na arma" (preview aprovado pelo Yan):
// lista de slots à esquerda, skin grande à direita, wear em slider
// com as faixas Factory New → Battle-Scarred e seed com Sortear.
// Stickers (5 slots visuais + wear) e charm (pattern) entraram na
// v0.41.0 no mesmo painel: clicar no slot troca o picker p/ o
// catálogo correspondente. Imagens vêm da URL do catálogo em
// runtime — nada redistribuído no app; sem imagem, fallback é o nome.
// O catálogo não traz raridade, então nenhum selo de raridade é
// inventado: o ponto da lista só marca slot preenchido/vazio.
const WEAR_BANDS = [
  [0, 0.07, 'Factory New', 'fn'], [0.07, 0.15, 'Minimal Wear', 'mw'],
  [0.15, 0.38, 'Field-Tested', 'ft'], [0.38, 0.45, 'Well-Worn', 'ww'],
  [0.45, 1, 'Battle-Scarred', 'bs'],
]
const wearLabel = (w) =>
  (WEAR_BANDS.find(([lo, hi]) => w >= lo && (w < hi || hi === 1)) || WEAR_BANDS[0])[2]
const finishOf = (name) => (name || '').replace(/^[^|]+\|\s*/, '')
const clamp = (v, lo, hi) => Math.min(hi, Math.max(lo, Number.isFinite(v) ? v : lo))

function SkinImg({ src, alt, className, fallback }) {
  const [broken, setBroken] = useState(false)
  useEffect(() => { setBroken(false) }, [src])
  if (!src || broken) return <span className={`${className} skin-img-fallback`}>{fallback}</span>
  return <img className={className} src={src} alt={alt} loading="lazy"
    draggable={false} onError={() => setBroken(true)} />
}

const EMPTY_CHARM = { id: 0, name: '', image: '', pattern: 0 }
// defindex por arma (espelho do mapa do backend): permite criar o
// slot só de stickers/charm antes de carregar o catálogo.
const WEAPON_DEF = {
  'Desert Eagle': 1, 'Dual Berettas': 2, 'Five-SeveN': 3, 'Glock-18': 4,
  'AK-47': 7, AUG: 8, AWP: 9, FAMAS: 10, G3SG1: 11, 'Galil AR': 13,
  M249: 14, M4A4: 16, 'MAC-10': 17, P90: 19, 'MP5-SD': 23, 'UMP-45': 24,
  XM1014: 25, 'PP-Bizon': 26, 'MAG-7': 27, Negev: 28, 'Sawed-Off': 29,
  'Tec-9': 30, P2000: 32, 'MP7': 33, 'MP9': 34, Nova: 35, P250: 36,
  'SCAR-20': 38, 'SG 553': 39, 'SSG 08': 40, 'M4A1-S': 60, 'USP-S': 61,
  'CZ75-Auto': 63, 'R8 Revolver': 64,
}
const stickersOf = (value) => Array.from({ length: 5 },
  (_, i) => (value?.stickers || [])[i] || { id: 0, name: '', image: '', wear: 0 })
const charmOf = (value) => value?.charm?.id > 0 ? value.charm : EMPTY_CHARM
const decoCount = (value) => stickersOf(value).filter((s) => s.id > 0).length
  + (charmOf(value).id > 0 ? 1 : 0)

// Wear com estado local durante o arraste: cada tick do slider
// atualiza só número/condição aqui dentro; o valor sobe para as
// settings ao soltar (pointerup/keyup/blur) ou após 300 ms parado.
// Sem isso, cada tick re-renderizava o app inteiro — e como o slot
// editado mudava de posição na lista, a tela pulava de skin.
function WearControl({ value, resetKey, onCommit }) {
  const [local, setLocal] = useState(() => clamp(value ?? 0.01, 0, 1))
  const timer = useRef(null)
  const dragging = useRef(false)
  useEffect(() => { if (!dragging.current) setLocal(clamp(value ?? 0.01, 0, 1)) },
    [value, resetKey])
  useEffect(() => () => clearTimeout(timer.current), [])
  const commit = (v) => { clearTimeout(timer.current); onCommit(clamp(v, 0, 1)) }
  const change = (v) => {
    const next = clamp(v, 0, 1)
    setLocal(next)
    clearTimeout(timer.current)
    timer.current = setTimeout(() => onCommit(next), 300)
  }
  return (
    <>
      <div className="skin-wear-head">
        <span className="skin-ctl-label">Wear</span>
        <span className="skin-wear-value">{local.toFixed(3)}</span>
        <span className="muted">{wearLabel(local)}</span>
        <input className="skin-wear-num" type="number" min="0" max="1" step="0.001"
          aria-label="Wear exato" value={local}
          onChange={(e) => change(Number(e.target.value))}
          onBlur={() => commit(local)} />
      </div>
      <div className="skin-wear-track">
        <div className="skin-wear-bands" aria-hidden="true">
          {WEAR_BANDS.map(([lo, hi, label, id]) => (
            <span key={id} className={`skin-band ${id}`} title={label}
              style={{ width: `${(hi - lo) * 100}%` }} />
          ))}
        </div>
        <input className="skin-wear-slider" type="range" min="0" max="1" step="0.001"
          aria-label={`Wear: ${local.toFixed(3)}, ${wearLabel(local)}`} value={local}
          onPointerDown={() => { dragging.current = true }}
          onChange={(e) => change(Number(e.target.value))}
          onPointerUp={(e) => { dragging.current = false; commit(Number(e.target.value)) }}
          onKeyUp={(e) => commit(Number(e.target.value))}
          onBlur={(e) => { dragging.current = false; commit(Number(e.target.value)) }} />
      </div>
      <div className="skin-wear-ticks" aria-hidden="true">
        {[0, 0.07, 0.15, 0.38, 0.45, 1].map((t) => (
          <span key={t} style={{ left: `${t * 100}%` }}>{t.toFixed(2)}</span>
        ))}
      </div>
    </>
  )
}

function SkinsFocus({ slots, catalog, stickerCatalog, charmCatalog, catalogBusy,
  onLoadCatalog, addableWeapons, onAddWeapon, skinSwap, onSkinSwap, onSave }) {
  const [selectedKey, setSelectedKey] = useState(null)
  const [search, setSearch] = useState('')
  const [pickerMode, setPickerMode] = useState('skin') // skin|sticker|charm
  const [stickerIdx, setStickerIdx] = useState(0)
  const current = slots.find((s) => s.key === selectedKey)
    || slots.find((s) => s.value?.paint > 0 || decoCount(s.value) > 0) || slots[0]
  const { title, slot, weaponName, value, onChange } = current
  const isWeapon = slot === 'arma'
  const filled = value?.paint > 0
  const stickers = stickersOf(value)
  const charm = charmOf(value)
  const hasDeco = isWeapon && decoCount(value) > 0
  const wear = clamp(value?.wear ?? 0.01, 0, 1)
  const mode = isWeapon ? pickerMode : 'skin'
  const results = catalog
    .filter((o) => o.slot === slot && (!weaponName || o.weaponName === weaponName)
      && (!search || o.name.toLowerCase().includes(search.toLowerCase())))
    .slice(0, 24)
  const decorResults = (mode === 'charm' ? charmCatalog : stickerCatalog)
    .filter((o) => !search || o.name.toLowerCase().includes(search.toLowerCase()))
    .slice(0, 24)
  const pickSlot = (key) => { setSelectedKey(key); setSearch(''); setPickerMode('skin') }
  const pickMode = (m, idx) => {
    setPickerMode(m); setSearch('')
    if (idx !== undefined) setStickerIdx(idx)
  }
  // Slot só de decoração (sem paint) também existe: cria o valor
  // com paint 0 e o defindex da arma.
  const baseValue = () => value || {
    slot, name: '', weaponName: weaponName || title, image: '',
    defIndex: WEAPON_DEF[weaponName] || catalog.find((o) => o.weaponName === weaponName)?.defIndex || 0,
    paint: 0, seed: 0, wear: 0.01, stickers: [], charm: EMPTY_CHARM,
  }
  const setSticker = (i, choice) => {
    const next = stickersOf(value)
    next[i] = choice || { id: 0, name: '', image: '', wear: 0 }
    onChange({ ...baseValue(), stickers: next, charm })
  }
  const setCharm = (choice) => onChange({
    ...baseValue(), stickers, charm: choice || EMPTY_CHARM,
  })
  const selSticker = stickers[stickerIdx]
  return (
    <>
      <div className="skins-head">
        <h2>Skins</h2>
        <ToggleRow on={!!skinSwap} onChange={onSkinSwap}>Trocar skins na demo</ToggleRow>
        <span className="cfg-expchip">experimental</span>
        <span className="muted small-text">só entra a arma que aparece no clipe</span>
        <div className="skins-head-actions">
          <button type="button" className="ghost" onClick={onLoadCatalog} disabled={catalogBusy}>
            {catalogBusy ? 'Carregando…'
              : catalog.length ? `Catálogo carregado (${catalog.length})` : 'Carregar catálogo'}
          </button>
          <button type="button" className="primary" onClick={onSave}>Salvar skins</button>
        </div>
      </div>
      <div className="skins-layout">
        <div className="skin-list" role="group" aria-label="Slots de skin">
          {slots.map((s) => {
            const hasPaint = s.value?.paint > 0
            const nDeco = s.slot === 'arma' ? decoCount(s.value) : 0
            const has = hasPaint || nDeco > 0
            const nStickers = stickersOf(s.value).filter((x) => x.id > 0).length
            const label = hasPaint ? finishOf(s.value.name)
              : nDeco > 0
                ? [nStickers ? `${nStickers} sticker${nStickers > 1 ? 's' : ''}` : '',
                  charmOf(s.value).id > 0 ? 'Charm' : ''].filter(Boolean).join(' + ')
                : 'Sem troca'
            return (
              <button key={s.key} type="button" aria-pressed={s.key === current.key}
                className={s.key === current.key ? 'skin-row sel' : 'skin-row'}
                onClick={() => pickSlot(s.key)}>
                <SkinImg className="skin-row-thumb" src={hasPaint ? s.value.image : ''}
                  alt="" fallback={s.value?.weaponName || s.title} />
                <span className="skin-row-meta">
                  <span className="skin-row-weapon">{s.value?.weaponName || s.title}</span>
                  <strong className={has ? '' : 'skin-row-empty'}>{label}</strong>
                </span>
                <span className={has ? 'skin-dot on' : 'skin-dot'}
                  title={has ? 'Troca escolhida' : 'Mantém a da demo'} />
              </button>
            )
          })}
          {addableWeapons.length > 0 && (
            <Dropdown className="dd-block" btnClassName="skin-add"
              label="Adicionar arma" placeholder="+ Adicionar arma" searchable
              value={null}
              options={addableWeapons.map((n) => [n, n])}
              onChange={(n) => { onAddWeapon(n); pickSlot(`arma:${n}`) }} />
          )}
        </div>
        <div className="skin-detail">
          <div className="skin-detail-head">
            <div className="skin-detail-titles">
              <span className="skin-detail-weapon">{value?.weaponName || title}</span>
              <h3>{filled ? value.name : title}</h3>
            </div>
            {filled && (
              <button type="button" className="small"
                onClick={() => onChange(hasDeco
                  ? { ...value, name: '', image: '', paint: 0 } : null)}>
                Limpar skin
              </button>
            )}
            {!filled && value && !hasDeco && (
              <button type="button" className="small" onClick={() => onChange(null)}>
                Remover
              </button>
            )}
          </div>
          <div className="skin-stage">
            {filled
              ? <SkinImg className="skin-stage-img" src={value.image} alt={value.name}
                  fallback={value.name} />
              : <span className="skin-stage-empty">Mantém a skin da demo.<br />
                  Escolha uma skin, stickers ou charm abaixo.</span>}
          </div>
          {filled && (
            <>
              <WearControl value={value.wear ?? 0.01}
                resetKey={`${current.key}:${value.paint}`}
                onCommit={(w) => onChange({ ...value, wear: w })} />
              <div className="skin-seed-row">
                <label className="skin-ctl-label" htmlFor="skin-seed">Seed</label>
                <input id="skin-seed" className="skin-seed-num" type="number"
                  min="0" max="1000" value={value.seed || 0}
                  onChange={(e) => onChange({
                    ...value, seed: Math.round(clamp(Number(e.target.value), 0, 1000)),
                  })} />
                <button type="button" className="small skin-roll"
                  onClick={() => onChange({ ...value, seed: Math.floor(Math.random() * 1001) })}>
                  Sortear
                </button>
                <span className="muted">padrão da pintura na arma</span>
              </div>
            </>
          )}
          {isWeapon && (
            <div className="deco">
              <div className="deco-groups">
                <div className="deco-group">
                  <span className="skin-ctl-label">Stickers</span>
                  <div className="deco-slots" role="group" aria-label="Slots de sticker">
                    {stickers.map((st, i) => (
                      <button key={i} type="button"
                        aria-pressed={mode === 'sticker' && stickerIdx === i}
                        aria-label={st.id > 0 ? `Sticker ${i + 1}: ${st.name}` : `Sticker ${i + 1}: vazio`}
                        title={st.id > 0 ? st.name : `Slot ${i + 1} vazio`}
                        className={'deco-slot'
                          + (st.id > 0 ? ' filled' : '')
                          + (mode === 'sticker' && stickerIdx === i ? ' sel' : '')}
                        onClick={() => pickMode('sticker', i)}>
                        {st.id > 0
                          ? <SkinImg className="deco-slot-img" src={st.image} alt=""
                              fallback={finishOf(st.name)} />
                          : <span className="deco-slot-num">{i + 1}</span>}
                      </button>
                    ))}
                  </div>
                </div>
                <div className="deco-group">
                  <span className="skin-ctl-label">Charm</span>
                  <div className="deco-slots">
                    <button type="button" aria-pressed={mode === 'charm'}
                      aria-label={charm.id > 0 ? `Charm: ${charm.name}` : 'Charm: vazio'}
                      title={charm.id > 0 ? charm.name : 'Sem charm'}
                      className={'deco-slot'
                        + (charm.id > 0 ? ' filled' : '')
                        + (mode === 'charm' ? ' sel' : '')}
                      onClick={() => pickMode('charm')}>
                      {charm.id > 0
                        ? <SkinImg className="deco-slot-img" src={charm.image} alt=""
                            fallback={finishOf(charm.name)} />
                        : <span className="deco-slot-num">+</span>}
                    </button>
                  </div>
                </div>
              </div>
              {mode === 'sticker' && selSticker.id > 0 && (
                <div className="deco-ctl">
                  <span className="deco-name" title={selSticker.name}>
                    {finishOf(selSticker.name)}
                  </span>
                  <label className="skin-ctl-label" htmlFor="sticker-wear">Wear</label>
                  <input id="sticker-wear" className="deco-wear" type="range"
                    min="0" max="1" step="0.01" value={clamp(selSticker.wear || 0, 0, 1)}
                    aria-label={`Wear do sticker: ${clamp(selSticker.wear || 0, 0, 1).toFixed(2)}`}
                    onChange={(e) => setSticker(stickerIdx,
                      { ...selSticker, wear: clamp(Number(e.target.value), 0, 1) })} />
                  <span className="deco-wear-value">
                    {clamp(selSticker.wear || 0, 0, 1).toFixed(2)}
                  </span>
                  <button type="button" className="small"
                    onClick={() => setSticker(stickerIdx, null)}>
                    Limpar slot
                  </button>
                </div>
              )}
              {mode === 'charm' && charm.id > 0 && (
                <div className="deco-ctl">
                  <span className="deco-name" title={charm.name}>{finishOf(charm.name)}</span>
                  <label className="skin-ctl-label" htmlFor="charm-pattern">Pattern</label>
                  <input id="charm-pattern" className="skin-seed-num" type="number"
                    min="0" max="10000000" value={charm.pattern || 0}
                    onChange={(e) => setCharm({
                      ...charm,
                      pattern: Math.round(clamp(Number(e.target.value), 0, 10000000)),
                    })} />
                  <button type="button" className="small skin-roll"
                    onClick={() => setCharm(
                      { ...charm, pattern: Math.floor(Math.random() * 1000000) })}>
                    Sortear
                  </button>
                  <button type="button" className="small" onClick={() => setCharm(null)}>
                    Limpar charm
                  </button>
                </div>
              )}
            </div>
          )}
          <div className="skin-picker">
            {isWeapon && (
              <div className="skin-mode" role="group" aria-label="O que escolher">
                {[['skin', 'Skin'], ['sticker', 'Stickers'], ['charm', 'Charm']].map(([m, label]) => (
                  <button key={m} type="button" aria-pressed={mode === m}
                    className={mode === m ? 'skin-mode-btn sel' : 'skin-mode-btn'}
                    onClick={() => pickMode(m)}>
                    {label}
                  </button>
                ))}
              </div>
            )}
            <input className="skin-search" type="text"
              placeholder={mode === 'skin' ? `Buscar ${title}…`
                : mode === 'sticker' ? `Buscar sticker p/ o slot ${stickerIdx + 1}…`
                  : 'Buscar charm…'}
              aria-label={mode === 'skin' ? `Buscar skin de ${title}`
                : mode === 'sticker' ? 'Buscar sticker' : 'Buscar charm'}
              value={search} onChange={(e) => setSearch(e.target.value)} />
            {(mode === 'skin' ? catalog : mode === 'sticker' ? stickerCatalog : charmCatalog).length === 0
              ? (
                <p className="muted small-text">
                  Carregue o catálogo para buscar.{' '}
                  <button type="button" className="small" onClick={onLoadCatalog}
                    disabled={catalogBusy}>
                    {catalogBusy ? 'Carregando…' : 'Carregar catálogo'}
                  </button>
                </p>
              ) : mode === 'skin' ? (
                <div className="skin-grid">
                  {results.map((o) => {
                    const sel = filled && o.defIndex === value.defIndex && o.paint === value.paint
                    return (
                      <button key={`${o.defIndex}|${o.paint}|${o.name}`} type="button"
                        className={sel ? 'skin-item sel' : 'skin-item'} title={o.name}
                        aria-pressed={sel}
                        onClick={() => onChange({ ...baseValue(), slot, name: o.name,
                          weaponName: o.weaponName, image: o.image,
                          defIndex: o.defIndex, paint: o.paint,
                          seed: value?.seed || 0, wear: value?.wear ?? 0.01,
                          stickers, charm })}>
                        <SkinImg className="skin-item-img" src={o.image} alt=""
                          fallback={finishOf(o.name)} />
                        <span>{finishOf(o.name)}</span>
                      </button>
                    )
                  })}
                  {results.length === 0 && <p className="muted small-text">Nada encontrado.</p>}
                </div>
              ) : (
                <div className="skin-grid">
                  {decorResults.map((o) => {
                    const sel = mode === 'sticker'
                      ? selSticker.id === o.id : charm.id === o.id
                    return (
                      <button key={o.id} type="button"
                        className={sel ? 'skin-item sel' : 'skin-item'} title={o.name}
                        aria-pressed={sel}
                        onClick={() => (mode === 'sticker'
                          ? setSticker(stickerIdx, {
                            id: o.id, name: o.name, image: o.image,
                            wear: selSticker.id === o.id ? selSticker.wear || 0 : 0,
                          })
                          : setCharm({
                            id: o.id, name: o.name, image: o.image,
                            pattern: charm.id === o.id ? charm.pattern || 0 : 0,
                          }))}>
                        <SkinImg className="skin-item-img" src={o.image} alt=""
                          fallback={finishOf(o.name)} />
                        <span>{finishOf(o.name)}</span>
                      </button>
                    )
                  })}
                  {decorResults.length === 0 && <p className="muted small-text">Nada encontrado.</p>}
                </div>
              )}
          </div>
        </div>
      </div>
    </>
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

// Selos discretos do kill feed, estilo CS2: ícone pequeno + rótulo
// curto, só quando a demo registrou. "no ar*" é inferido do estado
// do atacante no tick (sem flag oficial no evento) — o asterisco e
// o title dizem isso.
const KILL_BADGES = [
  ['headshot', 'HS', 'Headshot', 'M12 3v3M12 18v3M3 12h3M18 12h3'],
  ['penetratedObjects', 'varado', 'Varado — penetrou objeto', 'M4 5v14M9 5v14M14 5v14M3 12h18'],
  ['noScope', 'no scope', 'No scope — sem mira telescópica', 'M5 19L19 5M5 5l4 4M19 19l-4-4'],
  ['throughSmoke', 'smoke', 'Através da smoke', 'M7 18a4 4 0 1 1 .6-7.96A5.5 5.5 0 0 1 18.3 12 3.5 3.5 0 0 1 17.5 18z'],
  ['attackerBlind', 'blind', 'Atacante cego (flash)', 'M3 12s3.5-6 9-6 9 6 9 6-3.5 6-9 6-9-6-9-6zM4 4l16 16'],
  ['airborne', 'no ar*', 'No ar — inferido do estado no tick da kill', 'M5 15l7-7 7 7M5 20l7-7 7 7'],
]
function KillBadges({ k }) {
  const on = KILL_BADGES.filter(([f]) => k[f])
  if (!on.length && !k.assistedFlash) return null
  return (
    <span className="kill-badges">
      {on.map(([f, label, title, d]) => (
        <span key={f} className={`kill-badge${f === 'headshot' ? ' hs' : ''}`}
          title={`${label} — ${title}`} aria-label={label} role="img">
          <svg viewBox="0 0 24 24" aria-hidden="true">
            {f === 'headshot' && <circle cx="12" cy="12" r="5" />}
            <path d={d} />
          </svg>
        </span>
      ))}
      {k.assistedFlash && (
        <span className="kill-badge flash" title="flash — assist de flash"
          aria-label="assist de flash" role="img">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M13 2L4 14h6l-1 8 9-12h-6z" /></svg>
        </span>
      )}
    </span>
  )
}
const killFlagsText = (k) => [
  k.headshot && 'headshot',
  k.penetratedObjects > 0 && 'varado',
  k.noScope && 'no scope',
  k.throughSmoke && 'pela smoke',
  k.attackerBlind && 'cego',
  k.airborne && 'no ar (inferido)',
  k.assistedFlash && 'assist de flash',
].filter(Boolean).join(', ')

// Momentos de kill (v0.46.0, preview aprovado): kill feed compacto
// estilo CS2 — tempo, atacante + assist colados, ícone da arma,
// selos, vítima logo depois, faixa inteira com borda vermelha na
// kill do jogador selecionado. Só rounds selecionados; radar
// alinhado à lista (tops na mesma linha, sem vão). Lista e radar
// usam o mesmo filtro "só do jogador" (kills + assistências dele,
// assist com selo claro para não parecer kill de outro).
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

  const selRounds = [...selectedRounds].sort((a, b) => a - b)
  // Round em foco no radar: sempre um dos selecionados.
  const round = selRounds.includes(focusRound) ? focusRound : (selRounds[0] || 0)
  const roundIdx = selRounds.indexOf(round)

  const nameOf = (id) => summary.players.find((p) => p.steamId === id)?.name || '—'
  const roundStart = summary.rounds.find((r) => r.number === round)?.startTick || 0
  const allKills = summary.kills.map((k, i) => ({ ...k, idx: i })).filter((k) => k.hasPos)
  const isMine = (k) => k.attackerSteamId === playerId || k.assisterSteamId === playerId
  const inSel = (k) => selRounds.includes(k.round)
  const kills = allKills.filter((k) => k.round === round && (!onlyMine || isMine(k)))
  const moments = allKills.filter((k) => inSel(k) && (!onlyMine || isMine(k)))
  const momentRounds = summary.rounds
    .filter((r) => selRounds.includes(r.number))
    .map((r) => ({ round: r, kills: moments.filter((k) => k.round === r.number) }))
  const startOf = (n) => summary.rounds.find((r) => r.number === n)?.startTick || 0
  const pickKill = (k) => {
    if (k.idx === selected) { setSelected(-1); return }
    setFocusRound(k.round); setSelected(k.idx)
  }
  const withPos = summary.kills.some((k) => k.hasPos)
  // Lado do jogador no round (badge do grupo): da primeira kill em
  // que ele aparece; sem kill dele, o vencedor do round.
  const sideOf = (g) => {
    for (const k of g.kills) {
      if (k.attackerSteamId === playerId || k.assisterSteamId === playerId) return k.attackerTeam
      if (k.victimSteamId === playerId) return k.victimTeam
    }
    return g.round.winner
  }

  const sections = radar?.sections?.length ? radar.sections : [{ name: 'default', image: '' }]
  const section = sections.find((s) => s.name === level) || sections[0]
  const inSection = (k) => !section.hasZ || (k.victimZ >= section.minZ && k.victimZ <= section.maxZ)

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
  // vem orientada (bug v0.12.0 se rotacionar).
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
  const proj = (x, y) => {
    const [rx, ry] = projRaw(x, y)
    const cx = Math.min(98.5, Math.max(1.5, rx))
    const cy = Math.min(98.5, Math.max(1.5, ry))
    return [cx, cy, cx !== rx || cy !== ry, rx - cx, ry - cy]
  }

  const sel = allKills.find((k) => k.idx === selected && inSel(k))
  const teamColor = (t) => (t === 'CT' ? 'var(--ct)' : t === 'T' ? 'var(--t)' : 'var(--muted)')
  const teamHex = (t) => (t === 'CT' ? '#7db4ff' : t === 'T' ? '#ffc46b' : '#93aa9c')

  return (
    <div className="killmap-card">
      <div className="row between killmap-head">
        <div>
          <h3>Momentos de kill</h3>
          <p className="killmap-sub">
            {prettyMap(summary.map)} · jogador <strong>{nameOf(playerId)}</strong> · só rounds selecionados
          </p>
        </div>
        <div className="row killmap-tools">
          {selRounds.length > 1 && (
            <>
              <button className="small" disabled={roundIdx <= 0} aria-label="Round anterior no radar"
                onClick={() => { setFocusRound(selRounds[roundIdx - 1]); setSelected(-1) }}>‹</button>
              <Dropdown btnClassName="dd-btn-sm" label="Round do radar"
                value={round}
                options={selRounds.map((n) => [n, `Round ${n}`])}
                onChange={(n) => { setFocusRound(n); setSelected(-1) }} />
              <button className="small" disabled={roundIdx >= selRounds.length - 1} aria-label="Próximo round no radar"
                onClick={() => { setFocusRound(selRounds[roundIdx + 1]); setSelected(-1) }}>›</button>
            </>
          )}
          {sections.length > 1 && sections.map((s) => (
            <button key={s.name} className={section.name === s.name ? 'small active' : 'small'}
              onClick={() => setLevel(s.name)}>{s.name === 'default' ? 'Superior' : s.name}</button>
          ))}
          <button type="button" aria-pressed={onlyMine}
            className={`only-mine${onlyMine ? ' on' : ''}`}
            onClick={() => setOnlyMine((v) => !v)}>
            Só do jogador{onlyMine ? ' ✓' : ''}
          </button>
        </div>
      </div>

      {!withPos ? (
        <p className="muted small-text">
          Esta demo foi importada antes do mapa de kills existir. Reimporte o arquivo
          <code> .dem</code> para capturar as posições.
        </p>
      ) : selRounds.length === 0 ? (
        <p className="muted small-text killmap-empty">
          Selecione um round acima para ver os momentos de kill dele aqui.
        </p>
      ) : (
        <div className="killmap-wrap moments">
          <div className="kill-list moments-list">
            {moments.length === 0 && (
              <p className="muted small-text">
                Nenhuma kill{onlyMine ? ' do jogador' : ''} nos rounds selecionados.
              </p>
            )}
            {momentRounds.map((g) => (
              <div key={g.round.number} className="moment-group">
                <button className={`moment-round${g.round.number === round ? ' active' : ''}`}
                  onClick={() => { setFocusRound(g.round.number); setSelected(-1) }}
                  title="Mostrar este round no radar">
                  <strong>Round {g.round.number}</strong>
                  {sideOf(g) && <span className={`team ${sideOf(g)}`}>{sideOf(g)}</span>}
                  <span className="muted small-text">
                    {g.kills.length} kill{g.kills.length === 1 ? '' : 's'}
                  </span>
                </button>
                {g.kills.length === 0 && (
                  <p className="muted small-text moment-none">
                    sem kills{onlyMine ? ' do jogador' : ''} neste round
                  </p>
                )}
                {g.kills.map((k) => {
                  const mine = k.attackerSteamId === playerId
                  const myAssist = !mine && k.assisterSteamId === playerId
                  return (
                    <button key={k.idx} type="button"
                      className={`kill-row${mine ? ' mine' : ''}${myAssist ? ' my-assist' : ''}${k.idx === selected ? ' active' : ''}`}
                      onClick={() => pickKill(k)}
                      title={`${nameOf(k.attackerSteamId)}${k.assisterSteamId ? ` + ${nameOf(k.assisterSteamId)}` : ''} · ${k.weapon}${killFlagsText(k) ? ` · ${killFlagsText(k)}` : ''} → ${nameOf(k.victimSteamId)}`}>
                      <span className="kill-time">{fmtTime((k.tick - startOf(k.round)) / summary.tickRate)}</span>
                      <span className="kill-who">
                        <strong className="kill-name" style={{ color: teamColor(k.attackerTeam) }}>
                          {nameOf(k.attackerSteamId)}
                        </strong>
                        {k.assisterSteamId && (
                          <span className="kill-assist">
                            <span className="kill-plus">+</span>
                            <span className="kill-name" style={{ color: teamColor(k.attackerTeam) }}>
                              {nameOf(k.assisterSteamId)}
                            </span>
                          </span>
                        )}
                      </span>
                      {myAssist && <span className="assist-seal">assist seu</span>}
                      <WeaponIcon icons={icons} weapon={k.weapon} size={40} />
                      <KillBadges k={k} />
                      <strong className="kill-name kill-victim" style={{ color: teamColor(k.victimTeam) }}>
                        {nameOf(k.victimSteamId)}
                      </strong>
                      {sections.length > 1 && k.round === round && !inSection(k) && (
                        <span className="muted kill-level">(outro nível)</span>
                      )}
                    </button>
                  )
                })}
              </div>
            ))}
            {sel && (
              <p className="kill-detail">
                {nameOf(sel.attackerSteamId)} eliminou {nameOf(sel.victimSteamId)} com {sel.weapon}
                {killFlagsText(sel) ? ` (${killFlagsText(sel)})` : ''}
                {sel.assisterSteamId ? `, assist de ${nameOf(sel.assisterSteamId)}` : ''}
                {' '}aos {fmtTime((sel.tick - startOf(sel.round)) / summary.tickRate)} do round {sel.round}.
              </p>
            )}
            {radar?.detail && <p className="muted small-text">{radar.detail}</p>}
          </div>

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
                    <title>{`${nameOf(k.attackerSteamId)} → ${nameOf(k.victimSteamId)} · ${k.weapon}${killFlagsText(k) ? ` · ${killFlagsText(k)}` : ''} · ${fmtTime((k.tick - roundStart) / summary.tickRate)} do round`}</title>
                    <line x1={ax} y1={ay} x2={vx} y2={vy}
                      stroke={teamHex(k.attackerTeam)} strokeWidth={isSel ? 0.45 : 0.22}
                      strokeDasharray="1.2 0.8" opacity={mine || isSel ? 0.9 : 0.45} />
                    <circle cx={ax} cy={ay} r={isSel ? 1.15 : 0.8}
                      fill={teamHex(k.attackerTeam)} stroke="#0a120e" strokeWidth="0.25" />
                    <g stroke={teamHex(k.victimTeam)} strokeWidth={isSel ? 0.85 : 0.6} strokeLinecap="round">
                      <line x1={vx - 1.15} y1={vy - 1.15} x2={vx + 1.15} y2={vy + 1.15} />
                      <line x1={vx - 1.15} y1={vy + 1.15} x2={vx + 1.15} y2={vy - 1.15} />
                    </g>
                    {vFora && (() => {
                      const len = Math.hypot(vDx, vDy) || 1
                      const ux = vDx / len, uy = vDy / len
                      const px = -uy, py = ux
                      const tip = [vx + ux * 2.6, vy + uy * 2.6]
                      const b1 = [vx + px * 1.1, vy + py * 1.1]
                      const b2 = [vx - px * 1.1, vy - py * 1.1]
                      return <polygon points={`${tip[0]},${tip[1]} ${b1[0]},${b1[1]} ${b2[0]},${b2[1]}`}
                        fill={teamHex(k.victimTeam)} stroke="#0a120e" strokeWidth="0.25" />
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
        </div>
      )}
    </div>
  )
}

// Downloads FACEIT: lista partidas pela Data API oficial com a
// chave do próprio usuário; "Baixar demo" abre o navegador
// dedicado do app (perfil isolado), clica em "Watch demo", baixa,
// descompacta e importa sozinho. Fluxo manual continua como
// alternativa.
function FaceitPanel({ settings, onSettings, onImported }) {
  const [matches, setMatches] = useState([])
  const [busy, setBusy] = useState('')
  const [msg, setMsg] = useState('')
  const [err, setErr] = useState('')
  const [pasteUrl, setPasteUrl] = useState('')
  const [watching, setWatching] = useState('')
  const [watchMatch, setWatchMatch] = useState(null)
  const [watchStatus, setWatchStatus] = useState('')
  const [statsOpen, setStatsOpen] = useState('')
  const [statsById, setStatsById] = useState({})
  const [statsBusy, setStatsBusy] = useState('')
  const [statsErr, setStatsErr] = useState({})

  useEffect(() => {
    const off = api.onEvent('faceit:progress', (p) => {
      if (!p) return
      setMsg(p.message || '')
      setWatchStatus(p.status || '')
      if (p.status === 'error') { setErr(p.message || ''); setWatching(''); setWatchMatch(null) }
      if (p.status === 'imported') {
        setWatching(''); setWatchMatch(null)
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
    setErr(''); setWatching(m.matchId); setWatchMatch(m); setWatchStatus('opening')
    try {
      await api.downloadFaceitDemoAuto(m.faceitUrl, m.matchId)
    } catch (e) {
      setErr(String(e?.message || e)); setWatching(''); setWatchMatch(null)
    }
  }

  const downloadManual = async (m) => {
    setErr(''); setWatching(m.matchId); setWatchMatch(m); setWatchStatus('watching')
    try {
      await api.cancelFaceitAutoDownload()
      await api.startFaceitWatch(m.matchId)
      await api.openFaceitMatch(m.faceitUrl)
    } catch (e) {
      setErr(String(e?.message || e)); setWatching(''); setWatchMatch(null)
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
            Ao clicar em “Baixar demo”, o app abre o Edge/Chrome com um perfil
            dedicado e isolado (seu navegador pessoal não é tocado), entra na sala
            da partida, clica em “Watch demo”, baixa, descompacta e importa sozinho
            para a Biblioteca. Na primeira vez você faz login nessa janela — a
            sessão fica salva só nesse perfil e sua senha nunca passa pelo app; se
            aparecer a verificação “Confirme que é humano”, confirme na janela —
            o app espera e continua sozinho, e a liberação fica salva nesse perfil,
            então nas próximas vezes tende a não pedir de novo. Aviso honesto:
            os Termos da FACEIT proíbem scripts automatizados na letra, embora
            extensões que clicam pelo usuário sejam toleradas na prática há anos —
            o uso é por sua conta. Demos da FACEIT expiram 30 dias após a partida.</p>
        </Details>
        {err && <p className="error-inline">{err}</p>}
        {msg && <p className="muted">{msg}</p>}
        {watching && (
          <div className="faceit-steps" aria-live="polite">
            <span className={watchStatus === 'opening' || watchStatus === 'login' || watchStatus === 'captcha' ? 'now' : 'done'}>
              1. Sala no navegador dedicado{watchStatus === 'login' ? ' (faça login na janela)' : watchStatus === 'captcha' ? ' (resolva a verificação na janela)' : ''}
            </span>
            <span className={watchStatus === 'downloading' || watchStatus === 'importing' ? 'done' : watchStatus === 'countdown' || watchStatus === 'clicking' ? 'now' : ''}>
              2. App clica em “Watch demo”{watchStatus === 'downloading' ? ' ✓' : ''}
            </span>
            <span className={watchStatus === 'downloading' ? 'now' : watchStatus === 'importing' ? 'done' : ''}>3. Baixa a demo</span>
            <span className={watchStatus === 'importing' ? 'now' : ''}>4. Descompacta e entra na Biblioteca</span>
            <span className="row">
              {watchMatch && (
                <button className="ghost" onClick={() => downloadManual(watchMatch)}>
                  Prefiro clicar eu mesmo (fluxo manual)
                </button>
              )}
              <button className="ghost" onClick={() => { api.cancelFaceitAutoDownload(); api.cancelFaceitWatch(); setWatching(''); setWatchMatch(null); setMsg('') }}>
                Cancelar
              </button>
            </span>
          </div>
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
                    {m.demoState === 'imported' ? '✓ Na Biblioteca' : watching === m.matchId ? 'Baixando…' : 'Baixar demo'}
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
// Tela reconstruída visual (v0.34.0, preview aprovado pelo Yan):
// hero com título/total/filmstrip, preset/intro/transição em
// miniaturas, música com forma de onda real (peaks da análise),
// ordem com motivos e ação primária — zero parágrafo explicativo,
// título + "?" com tooltip, como nas Configurações (v0.28.0).
const compSceneClass = (map) => {
  const m = (map || '').toLowerCase()
  if (m.includes('mirage')) return 'comp-sc-mirage'
  if (m.includes('inferno')) return 'comp-sc-inferno'
  if (m.includes('nuke')) return 'comp-sc-nuke'
  if (m.includes('ancient')) return 'comp-sc-ancient'
  return 'comp-sc-dust'
}
const compRoundOf = (name) => {
  const m = /round(\d+)/i.exec(name || '')
  return m ? `R${Number(m[1])}` : ''
}
const compReasonClass = (reason) => ({
  'no drop': 'drop-r', 'energia alta': 'energy', respiro: 'breath',
  abertura: 'edge', fechamento: 'edge',
}[reason] || '')

function CompilationPanel({ settings, onSettings, jobs, run }) {
  const [clips, setClips] = useState([])
  const [selected, setSelected] = useState([]) // caminhos, na ordem
  const [extra, setExtra] = useState({}) // path -> clip (arquivos avulsos)
  const [loading, setLoading] = useState(false)
  const [dragIdx, setDragIdx] = useState(-1)
  const [yt, setYt] = useState(null)
  const [beatInfo, setBeatInfo] = useState(null)
  const [beatFor, setBeatFor] = useState('')
  const [musicOrder, setMusicOrder] = useState(null) // prévia da ordem pela música
  const [upload, setUpload] = useState({ path: '', title: '', description: '', tags: 'cs2, fragmovie', privacy: 'private', thumbnailPath: '', thumbnailPreview: '', useThumbnail: true })

  const byPath = useMemo(() => {
    const m = { ...extra }
    for (const c of clips) m[c.path] = c
    return m
  }, [clips, extra])
  const totalSec = selected.reduce((a, p) => a + (byPath[p]?.duration || 0), 0)
  const compJob = jobs.find((j) => j.title?.startsWith('Compilação 16:9'))
  const uploadJob = jobs.find((j) => j.title?.startsWith('YouTube ·'))
  const preset = settings.compPreset || 'fragmovie'
  const orderMode = settings.compOrderMode || 'minha'
  const musicName = (settings.editMusicPath || '').split(/[\\/]/).pop()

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
  // Forma de onda/BPM/drop da música escolhida: analisa sozinho ao
  // trocar o arquivo (a análise devolve os peaks reais). Falha =
  // sem onda, nunca quebra a tela; o botão Analisar continua no
  // ajuste fino para repetir manualmente.
  useEffect(() => {
    const path = settings.editMusicPath || ''
    if (!path || path === beatFor) return
    let alive = true
    api.analyzeMusic(path).then((info) => {
      if (alive) { setBeatInfo(info); setBeatFor(path) }
    }).catch(() => { if (alive) { setBeatInfo(null); setBeatFor(path) } })
    return () => { alive = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [settings.editMusicPath])
  // Compilação nova pronta: pré-preenche o upload com título,
  // descrição e tags gerados dos dados reais da partida
  // (mapa/placar/K-D dos clips) e a miniatura automática —
  // tudo editável antes de enviar, visibilidade privada.
  useEffect(() => {
    if (compJob?.status === 'done' && compJob.output && upload.path !== compJob.output) {
      const path = compJob.output
      api.youtubeSuggestion(path).then((sug) => {
        setUpload((u) => (u.path === path ? u : {
          ...u, path,
          title: sug?.title || settings.compTitle || 'Fragmovie CS2',
          description: sug?.description || '',
          tags: sug?.tags || u.tags,
          thumbnailPath: sug?.thumbnailPath || '',
          thumbnailPreview: sug?.thumbnailPreview || '',
          useThumbnail: true,
          privacy: 'private',
        }))
      }).catch(() => {
        setUpload((u) => ({ ...u, path,
          title: u.title || settings.compTitle || 'Fragmovie CS2' }))
      })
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
  const pickOrder = (mode) => {
    if (mode === 'minha') { onSettings({ compOrderMode: 'minha' }); return }
    if (!settings.editMusicPath || selected.length < 3) {
      onSettings({ compOrderMode: 'musica' }); return
    }
    run('order', async () => {
      onSettings({ compOrderMode: 'musica' })
      const plan = await api.planMusicOrder(selected, settings.editMusicPath,
        settings.compBeatBpm || 0, settings.compBeatOffsetMs || 0)
      setMusicOrder(plan)
      if (plan?.analysis) { setBeatInfo(plan.analysis); setBeatFor(settings.editMusicPath || '') }
    })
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
      preset,
      beatBpm: settings.compBeatBpm || 0,
      beatOffsetMs: settings.compBeatOffsetMs || 0,
      introStyle: settings.compIntroStyle || 'classica',
      clipCards: settings.compClipCards || 'ligado',
      orderMode,
      killFlash: settings.compKillFlash || 'padrao',
    })
  })

  const introStyle = settings.compIntroStyle || 'classica'
  const transition = settings.compTransition || 'fade'
  const killFlash = settings.compKillFlash || 'padrao'
  const peaks = beatInfo?.peaks || []
  const musicDur = beatInfo?.duration || 0
  const dropFrac = musicDur > 0 && beatInfo?.dropAt >= 0
    ? Math.min(1, beatInfo.dropAt / musicDur) : -1
  const axis = musicDur > 0
    ? [0, .25, .5, .75, 1].map((f) => fmtTime(musicDur * f)) : []
  const summaryTags = [
    { desligado: 'Desligada', limpo: 'Limpo', fragmovie: 'Fragmovie' }[preset],
    preset !== 'desligado' &&
      `Intro ${{ classica: 'clássica', minimalista: 'minimalista', impacto: 'impacto', neon: 'neon', cinematografico: 'cinematográfico', tipografia: 'tipografia' }[introStyle] || introStyle}`,
    { corte: 'Corte seco', fade: 'Fade curto', blur: 'Blur', whip: 'Whip', zoom: 'Zoom' }[transition],
    preset === 'fragmovie' && orderMode === 'musica' && 'Ordem pela música',
    preset === 'fragmovie' && killFlash !== 'desligado' &&
      `Flash ${{ suave: 'suave', padrao: 'padrão', forte: 'forte' }[killFlash]}`,
  ].filter(Boolean)

  const clipScene = (c) => (c?.thumbnail
    ? <img className="comp-scene-img" src={c.thumbnail} alt="" />
    : <span className={`comp-scene ${compSceneClass(c?.map)}`} />)

  return (
    <>
      <section className="card comp-hero">
        <div className="comp-hero-top">
          <label className="comp-title-field">
            <span>Título do vídeo</span>
            <input type="text" maxLength={80} placeholder="Ex.: MEU CANAL"
              value={settings.compTitle || ''}
              onChange={(e) => onSettings({ compTitle: e.target.value })} />
          </label>
          <div className="comp-total">
            <div className="comp-total-big">{fmtTime(totalSec)}</div>
            <div className="comp-total-cap">duração total · {selected.length} clips</div>
          </div>
        </div>
        {selected.length > 0 && (
          <div className="comp-filmstrip"
            style={{ gridTemplateColumns: `repeat(${Math.min(selected.length, 11)}, minmax(0, 1fr))` }}>
            {selected.slice(0, 11).map((p, i) => {
              const c = byPath[p]
              return (
                <div key={p} className="comp-fclip" title={c?.name || p}>
                  {clipScene(c)}
                  <span className="comp-fclip-ord">{i + 1}</span>
                  {c?.hasMeta && c.kills > 0 && (
                    <span className="comp-fclip-pips">
                      {Array.from({ length: Math.min(c.kills, 5) }, (_, k) => <i key={k} />)}
                    </span>
                  )}
                  <span className="comp-fclip-meta">
                    <span>{[c?.player, compRoundOf(c?.name) || prettyMap(c?.map) || 'clip'].filter(Boolean).join(' · ')}</span>
                    <span className="comp-fclip-dur">{c?.duration ? fmtTime(c.duration) : ''}</span>
                  </span>
                </div>
              )
            })}
          </div>
        )}
        <div className="row between comp-clips-head">
          <h2>Clips renderizados <Help text="Escolha clips de qualquer partida. A ordem da compilação é a ordem da lista em Ordem dos clips." /></h2>
          <div className="row comp-clips-actions">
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

      <div className="cfg-grid comp-grid">
        <div className="cfg-col">
          <section className="cfg-card">
            <h2>Preset de edição
              <Help text="Desligada: só junta os clips. Limpo: intro e cortes. Fragmovie: kill, corte e flash sincronizados com a música, drop na melhor jogada." />
            </h2>
            <div className="comp-presets">
              {[
                ['desligado', 'Desligada', ['cortes secos', 'sem edição']],
                ['limpo', 'Limpo', ['intro', 'cortes']],
                ['fragmovie', 'Fragmovie', ['na batida', 'flash na kill', 'drop']],
              ].map(([id, label, tags]) => (
                <button key={id} type="button" aria-pressed={preset === id}
                  className={`comp-pick${preset === id ? ' sel' : ''}`}
                  onClick={() => onSettings({ compPreset: id })}>
                  {preset === id && <span className="comp-ck">✓</span>}
                  <span className={`comp-preset-vis comp-pv-${id}`}>
                    {id === 'desligado' && <>
                      <span className="comp-pv-fr" style={{ left: 0, width: '34%' }}><span className="comp-scene comp-sc-dust" /></span>
                      <span className="comp-pv-fr" style={{ left: '34%', width: '33%' }}><span className="comp-scene comp-sc-mirage" /></span>
                      <span className="comp-pv-fr" style={{ left: '67%', width: '33%' }}><span className="comp-scene comp-sc-inferno" /></span>
                    </>}
                    {id === 'limpo' && <>
                      <span className="comp-scene comp-sc-dust" />
                      <span className="comp-pv-shine" />
                      <span className="comp-pv-intro-txt">{settings.compTitle || 'Título'}</span>
                    </>}
                    {id === 'fragmovie' && <>
                      <span className="comp-pv-beat"><i /><i /><i /></span>
                      <span className="comp-pv-glow" />
                      <span className="comp-pv-wave">
                        {[22, 38, 30, 58, 44, 80, 62, 95, 70, 100, 76, 88, 60, 92, 54, 72]
                          .map((h, i) => <i key={i} style={{ height: `${h}%` }} />)}
                      </span>
                    </>}
                  </span>
                  <span className="comp-pick-name">{label}</span>
                  <span className="comp-tags">{tags.map((t) => <span key={t} className="comp-tag">{t}</span>)}</span>
                </button>
              ))}
            </div>
          </section>

          <section className="cfg-card">
            <h2>Intro
              <Help text="Abertura desenhada com o título, sobre os primeiros segundos do primeiro clip." />
            </h2>
            <div className="comp-tiles comp-tiles-intro">
              {[
                ['classica', 'Clássica', 'comp-sc-mirage'],
                ['minimalista', 'Minimalista', 'comp-sc-dust'],
                ['impacto', 'Impacto', 'comp-sc-inferno'],
                ['neon', 'Neon', 'comp-sc-nuke'],
                ['cinematografico', 'Cinematográfico', 'comp-sc-ancient'],
                ['tipografia', 'Tipografia', 'comp-sc-dust'],
              ].map(([id, label, sc]) => (
                <button key={id} type="button" aria-pressed={introStyle === id}
                  disabled={preset === 'desligado'}
                  className={`comp-tile${introStyle === id ? ' sel' : ''}`}
                  onClick={() => onSettings({ compIntroStyle: id })}>
                  <span className={`comp-tile-frame comp-intro-${id}`}>
                    <span className={`comp-scene ${sc}`} />
                    {id === 'classica' && (
                      <span className="comp-intro-bar">
                        <b>{settings.compTitle || 'Título'}</b>
                        <span>{selected.length} clips · {fmtTime(totalSec)}</span>
                      </span>
                    )}
                    {id === 'minimalista' && (
                      <span className="comp-intro-min-txt"><i /><b>{settings.compTitle || 'Título'}</b></span>
                    )}
                    {id === 'impacto' && <>
                      <span className="comp-intro-slash" />
                      <span className="comp-intro-impact-txt"><b>{settings.compTitle || 'Título'}</b></span>
                    </>}
                    {id === 'neon' && (
                      <span className="comp-intro-neon-txt"><b>{settings.compTitle || 'Título'}</b><i /></span>
                    )}
                    {id === 'cinematografico' && <>
                      <span className="comp-intro-cine-bar top" />
                      <span className="comp-intro-cine-bar bottom" />
                      <span className="comp-intro-cine-txt"><b>{settings.compTitle || 'Título'}</b></span>
                    </>}
                    {id === 'tipografia' && (
                      <span className="comp-intro-tipo-txt"><b>{settings.compTitle || 'Título'}</b></span>
                    )}
                    {introStyle === id && <span className="comp-ck">✓</span>}
                  </span>
                  <span className="comp-tile-lab">{label}</span>
                </button>
              ))}
            </div>
          </section>

          <section className="cfg-card">
            <h2>Transição entre clips
              <Help text="Como um clip entra no lugar do anterior. Whip e zoom caem na batida no preset Fragmovie." />
            </h2>
            <div className="comp-tiles">
              {[
                ['corte', 'Corte'], ['fade', 'Fade curto'], ['blur', 'Blur'],
                ['whip', 'Whip'], ['zoom', 'Zoom'],
              ].map(([id, label]) => (
                <button key={id} type="button" aria-pressed={transition === id}
                  className={`comp-tile${transition === id ? ' sel' : ''}`}
                  onClick={() => onSettings({ compTransition: id })}>
                  <span className={`comp-tile-frame comp-tr-${id}`}>
                    <span className="comp-scene comp-sc-dust" />
                    {id === 'corte' && <><span className="comp-tr-b comp-scene comp-sc-nuke" /><span className="comp-tr-cut" /></>}
                    {id === 'fade' && <span className="comp-tr-fade-b comp-scene comp-sc-ancient" />}
                    {id === 'blur' && <span className="comp-tr-band" />}
                    {id === 'whip' && <span className="comp-tr-streaks" />}
                    {id === 'zoom' && <span className="comp-tr-corners" />}
                    {transition === id && <span className="comp-ck">✓</span>}
                  </span>
                  <span className="comp-tile-lab">{label}</span>
                </button>
              ))}
            </div>
          </section>

          <section className="cfg-card">
            <h2>Flash na kill
              <Help text="Brilho rápido na tela no instante de cada kill sua (preset Fragmovie)." />
            </h2>
            <div className="comp-flash-row">
              <Seg wide label="Flash na kill" value={killFlash}
                options={[['desligado', 'Desligado'], ['suave', 'Suave'], ['padrao', 'Padrão'], ['forte', 'Forte']]}
                onChange={(v) => onSettings({ compKillFlash: v })} />
              <div className={`comp-flash-mini comp-flash-${killFlash}`}>
                <span className="comp-scene comp-sc-dust" />
                <span className="comp-flash-glow" />
                <span className="comp-flash-cross" />
                <span className="comp-flash-kf"><b>você</b>&nbsp; AK-47&nbsp; rival</span>
                <span className="comp-flash-lvl">
                  {{ desligado: 'Desligado', suave: 'Suave', padrao: 'Padrão', forte: 'Forte' }[killFlash]}
                </span>
              </div>
            </div>
          </section>

          <section className="cfg-card">
            <h2>Extras
              <Help text="Ducking abaixa a música sob o som do jogo. O cartão mostra mapa e round no começo de cada clip." />
            </h2>
            <div className="comp-trow">
              <span className="comp-tvis comp-tvis-duck">
                {[55, 80, 65, 30, 22, 30, 70, 90, 60, 75].map((h, i) => (
                  <i key={i} className={i >= 3 && i <= 5 ? 'dip' : ''}
                    style={{ height: `${h}%` }} />
                ))}
              </span>
              <span className="comp-tlab"><b>Ducking</b><span>música abaixa sob o som do jogo</span></span>
              <Toggle on={!!settings.editMusicDucking} label="Ducking"
                onChange={(v) => onSettings({ editMusicDucking: v })} />
            </div>
            <div className="comp-trow">
              <span className="comp-tvis comp-tvis-card">
                <span className="comp-scene comp-sc-dust" />
                <span className="comp-tvis-mini">Dust II<span>Round 15 · 4 kills</span></span>
              </span>
              <span className="comp-tlab"><b>Cartão de mapa/round</b><span>no começo de cada clip</span></span>
              <Toggle on={(settings.compClipCards || 'ligado') === 'ligado'}
                label="Cartão de mapa/round"
                onChange={(v) => onSettings({ compClipCards: v ? 'ligado' : 'desligado' })} />
            </div>
          </section>
        </div>

        <div className="cfg-col">
          <section className="cfg-card">
            <h2>Música
              <Help text="A música é analisada para achar batidas e o drop; kill, cortes e flash seguem esse ritmo. Use só arquivos seus e confira os direitos antes de postar." />
            </h2>
            <div className="comp-music-top">
              <div className="comp-music-file">
                <span className="comp-music-note" aria-hidden="true">♪</span>
                <div className="comp-music-meta">
                  <b>{musicName || 'Nenhuma música'}</b>
                  <span>{settings.editMusicPath
                    ? (beatInfo
                      ? (beatInfo.bpm > 0
                        ? `analisada · ${beatInfo.beats} batidas`
                        : 'nenhuma batida confiável')
                      : 'analisando…')
                    : 'escolha um arquivo'}</span>
                </div>
              </div>
              <button className="ghost" onClick={() => run('music', async () => {
                const path = await api.chooseMusicFile()
                if (path) onSettings({ editMusicPath: path })
              })}>{settings.editMusicPath ? 'Trocar' : 'Escolher…'}</button>
              {settings.editMusicPath && (
                <button className="ghost" onClick={() => onSettings({ editMusicPath: '' })}>Remover</button>
              )}
              {beatInfo?.bpm > 0 && (
                <div className="comp-bpm">
                  <div className="comp-bpm-big">{Math.round(beatInfo.bpm)} <small>BPM</small></div>
                  <div className="comp-bpm-cap">
                    {beatInfo.dropAt >= 0
                      ? <>drop em <b>{fmtTime(beatInfo.dropAt)}</b></>
                      : 'sem drop claro'}
                  </div>
                </div>
              )}
            </div>
            {peaks.length > 0 && (
              <div className="comp-wave-wrap">
                <div className="comp-wave" aria-hidden="true">
                  {peaks.map((p, i) => {
                    const frac = peaks.length > 1 ? i / (peaks.length - 1) : 0
                    const cls = dropFrac >= 0 && frac < dropFrac ? ''
                      : p > 0.55 ? 'hot' : 'mid'
                    return <i key={i} className={cls}
                      style={{ height: `${Math.max(4, Math.min(100, p * 100))}%` }} />
                  })}
                </div>
                {dropFrac >= 0 && (
                  <div className="comp-drop" style={{ left: `calc(16px + (100% - 32px) * ${dropFrac})` }}>
                    <span className="comp-drop-flag">drop · {fmtTime(beatInfo.dropAt)}</span>
                  </div>
                )}
                <div className="comp-wave-axis">
                  {axis.map((t, i) => <span key={i}>{t}</span>)}
                </div>
              </div>
            )}
            <div className="comp-vol-row">
              <span className="comp-vol-lab">Volume</span>
              <input type="range" min="1" max="100" className="comp-vol-slider"
                aria-label="Volume da música"
                value={settings.editMusicVolume ?? 18}
                onChange={(e) => onSettings({ editMusicVolume: Number(e.target.value) })} />
              <div className="comp-vol-num">{settings.editMusicVolume ?? 18}<small>%</small></div>
            </div>
            <Details>
              <p className="muted">Ajuste fino da batida — só se a detecção errar. A música repete se for mais curta que o vídeo e tem fade in/out.</p>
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
              <button className="ghost" disabled={!settings.editMusicPath}
                onClick={() => run('beat', async () => {
                  setBeatInfo(await api.analyzeMusic(settings.editMusicPath))
                  setBeatFor(settings.editMusicPath)
                })}>Analisar batida</button>
              {beatInfo?.detail && <p className="muted">{beatInfo.detail}</p>}
            </Details>
          </section>

          <section className="cfg-card">
            <h2>Sequência do compilado
              <Help text="Arraste ou use as setas para escolher a sequência antes de gerar. Pela música: o melhor clip cai no drop e os respiros vão nos trechos calmos. Sua ordem manual fica guardada." />
            </h2>
            <div className="comp-order-seg">
              <Seg wide label="Ordem dos clips" value={orderMode}
                options={[['minha', 'Minha ordem'], ['musica', 'Pela música']]}
                onChange={pickOrder} />
            </div>
            {orderMode === 'musica' && (
              <span className="comp-order-note">✓ ordem manual guardada</span>
            )}
            {selected.length === 0 ? (
              <p className="muted">Nenhum clip selecionado.</p>
            ) : orderMode === 'musica' && musicOrder?.items?.length > 0 ? (
              <div className="comp-order-list">
                {musicOrder.items.map((it, i) => {
                  const c = byPath[it.path]
                  const start = musicOrder.items.slice(0, i)
                    .reduce((a, x) => a + (byPath[x.path]?.duration || 0), 0)
                  return (
                    <div key={it.path + i}
                      className={`comp-orow${it.reason === 'no drop' ? ' hot' : ''}`}>
                      <span className="comp-orow-n">{i + 1}</span>
                      <span className="comp-orow-thumb">{clipScene(c)}</span>
                      <span className="comp-orow-who">
                        <b>{compRoundOf(c?.name) ? `Round ${compRoundOf(c.name).slice(1)}` : prettyMap(c?.map) || c?.name || it.path}</b>
                        <span>{[c?.player, c?.hasMeta ? `${c.kills} kills` : '', c?.duration ? fmtTime(c.duration) : ''].filter(Boolean).join(' · ')}</span>
                      </span>
                      <span className="comp-orow-tc">{fmtTime(start)}</span>
                      <span className={`comp-reason ${compReasonClass(it.reason)}`}>{it.reason}</span>
                    </div>
                  )
                })}
                {musicOrder.detail && <p className="muted comp-order-detail">{musicOrder.detail}</p>}
              </div>
            ) : (
              <div className="comp-order-list">
                {selected.map((p, i) => {
                  const c = byPath[p]
                  return (
                    <div key={p} className="comp-orow" draggable
                      onDragStart={() => setDragIdx(i)}
                      onDragOver={(e) => e.preventDefault()}
                      onDrop={() => drop(i)}>
                      <span className="comp-orow-n">{i + 1}</span>
                      <span className="comp-orow-thumb">{clipScene(c)}</span>
                      <span className="comp-orow-who">
                        <b>{prettyMap(c?.map) || c?.name || p}</b>
                        <span>{[c?.player, compRoundOf(c?.name), c?.duration ? fmtTime(c.duration) : ''].filter(Boolean).join(' · ')}</span>
                      </span>
                      <button className="small" onClick={() => move(i, -1)} disabled={i === 0}>↑</button>
                      <button className="small" onClick={() => move(i, 1)} disabled={i === selected.length - 1}>↓</button>
                      <button className="small" onClick={() => toggle(p)}>Remover</button>
                    </div>
                  )
                })}
                {orderMode === 'musica' && (
                  <p className="muted comp-order-detail">
                    {!settings.editMusicPath
                      ? 'Escolha a música para reorganizar pela energia dela.'
                      : selected.length < 3
                        ? 'Selecione pelo menos 3 clips para reorganizar pela música.'
                        : 'Toque em Pela música para ver a prévia da nova ordem.'}
                  </p>
                )}
              </div>
            )}
          </section>
        </div>
      </div>

      <div className="comp-action-bar">
        <div className="comp-summary">
          {summaryTags.map((t) => <span key={t} className="comp-tag">{t}</span>)}
        </div>
        <button className="primary comp-primary" onClick={build} disabled={selected.length === 0}>
          Gerar compilação 16:9 <span className="comp-primary-dim">({selected.length} clips · {fmtTime(totalSec)})</span>
        </button>
      </div>
      {compJob && (
        <p className="muted comp-last">Última compilação: {compJob.title} — {compJob.status === 'done' ? compJob.output : `${compJob.progress}%`}
          {compJob.error ? ` · ${compJob.error}` : ''}</p>
      )}
      <Details>
        <p className="muted">Saída 16:9 na sua resolução de saída configurada (preset YouTube = 2560×1440, para o re-encode em VP9), fps normalizado, loudness em -14 LUFS (alvo do YouTube), arquivo novo na pasta de saída — os clips originais não são tocados. Clips com o selo “sincronizável” têm sincronia exata pelos tempos das kills da demo; clips antigos usam o pico de áudio como aproximação. Acompanhe o progresso na Fila.</p>
      </Details>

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
          <div className="field">Visibilidade
            <Dropdown className="dd-block" label="Visibilidade"
              value={upload.privacy}
              options={[['private', 'Privado (padrão)'],
                ['unlisted', 'Não listado'], ['public', 'Público']]}
              onChange={(v) => setUpload({ ...upload, privacy: v })} />
          </div>
          <label className="field">Tags (separadas por vírgula)
            <input type="text" value={upload.tags}
              onChange={(e) => setUpload({ ...upload, tags: e.target.value })} />
          </label>
        </div>
        <label className="field">Descrição (gerada dos dados da partida — edite à vontade)
          <textarea rows={6} maxLength={5000} value={upload.description}
            onChange={(e) => setUpload({ ...upload, description: e.target.value })} />
        </label>
        {upload.thumbnailPreview && (
          <div className="row" style={{ alignItems: 'flex-start', gap: 12 }}>
            <img src={upload.thumbnailPreview} alt="Miniatura automática gerada da melhor jogada"
              style={{ width: 256, maxWidth: '60%', borderRadius: 8, border: '1px solid var(--border, #333)' }} />
            <label className="field" style={{ flex: 1 }}>
              <span>Miniatura automática da melhor jogada (PNG 1280×720 ao lado do vídeo)</span>
              <span className="row">
                <input type="checkbox" checked={!!upload.useThumbnail}
                  onChange={(e) => setUpload({ ...upload, useThumbnail: e.target.checked })} />
                Enviar junto no upload
              </span>
              <span className="muted">Se o YouTube recusar (canal sem verificação para miniatura personalizada), o vídeo sobe mesmo assim e o PNG fica ao lado do MP4 para aplicar manualmente.</span>
            </label>
          </div>
        )}
        <button className="primary" disabled={!yt?.connected || !upload.path}
          onClick={() => run('ytupload', async () => {
            await api.startYoutubeUpload({ ...upload,
              thumbnailPath: upload.useThumbnail ? upload.thumbnailPath : '' })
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

// --- Senha de abertura (v0.36.0): trava local simples pedida pelo
// Yan, senha fixa definida por ele para os amigos do beta (só o
// hash está no backend; sem dica na tela). A tela diz com todas
// as letras que não é segurança forte.
function LockScreen({ onDone }) {
  const [pw, setPw] = useState('')
  const [show, setShow] = useState(false)
  // ?erro=1 só no QA de layout no navegador (dev), p/ fotografar o erro.
  const [error, setError] = useState(() =>
    new URLSearchParams(window.location.search).get('erro') ? 'Senha incorreta. Tente de novo.' : '')
  const [busy, setBusy] = useState(false)
  const [shake, setShake] = useState(0)

  const submit = async (e) => {
    e.preventDefault()
    if (busy || !pw) return
    setBusy(true); setError('')
    try {
      onDone(await api.unlockApp(pw))
    } catch (err) {
      const msg = String(err?.message || err)
      setError(msg.includes('incorreta') ? 'Senha incorreta. Tente de novo.' : msg)
      setShake((n) => n + 1)
      setPw('')
    } finally { setBusy(false) }
  }

  return (
    <div className="lock-shell">
      <form key={shake} className={shake ? 'lock-card shake' : 'lock-card'} onSubmit={submit}>
        <div className="lock-brand" aria-hidden="true">
          <svg viewBox="0 0 48 48" className="lock-mark">
            <circle cx="24" cy="24" r="15" fill="none" stroke="currentColor" strokeWidth="2.5" />
            <g stroke="currentColor" strokeWidth="2.5" strokeLinecap="round">
              <line x1="24" y1="2" x2="24" y2="12" /><line x1="24" y1="36" x2="24" y2="46" />
              <line x1="2" y1="24" x2="12" y2="24" /><line x1="36" y1="24" x2="46" y2="24" />
            </g>
            <circle cx="24" cy="24" r="2.6" fill="currentColor" />
          </svg>
          <span className="lock-name">cs2<span className="brand-mark">-</span>clipei</span>
        </div>
        <h1 className="lock-title">Senha de abertura</h1>
        <p className="lock-sub">Digite a senha para entrar.</p>
        <label className="field lock-field">
          Senha
          <span className="lock-input-row">
            <input type={show ? 'text' : 'password'} value={pw} autoFocus
              autoComplete="current-password" placeholder="••••••••"
              onChange={(e) => { setPw(e.target.value); setError('') }} />
            <button type="button" className="small lock-show" aria-pressed={show}
              onClick={() => setShow(!show)}>{show ? 'Ocultar' : 'Mostrar'}</button>
          </span>
        </label>
        {error && <p className="error-inline lock-error" role="alert">{error}</p>}
        <button className="primary lock-submit" type="submit" disabled={busy || !pw}>
          {busy ? 'Conferindo…' : 'Entrar'}
        </button>
        <p className="lock-note">
          Trava local simples: protege o acesso casual neste PC,
          não é segurança forte. Não sabe a senha? Peça a quem te
          passou o programa.
        </p>
      </form>
    </div>
  )
}

// Configurações → Senha: estado da trava e bloquear na hora. A
// senha é fixa (definida pelo Yan); trocar é lançar versão nova.
function PasswordSettings({ onLockNow }) {
  return (
    <section className="card">
      <h2>Senha de abertura</h2>
      <p className="muted">
        O programa pede a senha toda vez que abre. É uma trava
        local simples contra acesso casual — não é segurança
        forte, e a senha não fica guardada no seu computador
        (só o hash dela vai no programa).
      </p>
      <div className="row">
        <button className="ghost" onClick={onLockNow}>Bloquear agora</button>
      </div>
    </section>
  )
}

export default function App() {
  const [view, setView] = useState('biblioteca')
  const [state, setState] = useState(null)
  const [selectedId, setSelectedId] = useState(null)
  const [playerId, setPlayerId] = useState('')
  // Seleção multi-jogador (v0.45.0): clips e rounds marcados por
  // jogador, preservados ao trocar de jogador na mesma demo.
  const [seqsByPlayer, setSeqsByPlayer] = useState({})
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [setupLogs, setSetupLogs] = useState([])
  const [setupProgress, setSetupProgress] = useState(null)
  const [setupError, setSetupError] = useState('')
  const [roundsByPlayer, setRoundsByPlayer] = useState({})
  const [minRoundKills, setMinRoundKills] = useState(0)
  const [minClipKills, setMinClipKills] = useState(0)
  const [skinCatalog, setSkinCatalog] = useState([])
  const [stickerCatalog, setStickerCatalog] = useState([])
  const [charmCatalog, setCharmCatalog] = useState([])
  const [configTab, setConfigTab] = useState('setup')
  const [showCustomRes, setShowCustomRes] = useState(false)
  const [extraWeapons, setExtraWeapons] = useState([]) // slots de arma vazios adicionados
  const [killMapOpen, setKillMapOpen] = useState(false)
  const [roundFocus, setRoundFocus] = useState(0)
  const [captureBusy, setCaptureBusy] = useState('')
  const [captureResult, setCaptureResult] = useState(null)
  const [lock, setLock] = useState(null) // null = conferindo a trava
  const seqs = seqsByPlayer[playerId] || []
  const selectedRounds = roundsByPlayer[playerId] || []
  const setSeqs = (list) => setSeqsByPlayer((m) => ({ ...m, [playerId]: list }))
  const setSelectedRounds = (v) => setRoundsByPlayer((m) => ({
    ...m, [playerId]: typeof v === 'function' ? v(m[playerId] || []) : v,
  }))
  const clearSelection = () => { setSeqsByPlayer({}); setRoundsByPlayer({}) }

  const refresh = async () => {
    const s = await api.getState()
    setState(s)
    if (!selectedId && s.library.length) setSelectedId(s.library[0].id)
    return s
  }

  useEffect(() => {
    // Senha de abertura primeiro: só carrega biblioteca/settings
    // depois de criar/desbloquear (o backend também segura).
    api.lockStatus()
      .then((st) => { setLock(st); if (st.unlocked) return refresh() })
      .catch((e) => setError(String(e)))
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
    setSelectedId(e.id); clearSelection()
  })

  const doGenerate = () => run('seq', async () => {
    const r = await api.generateSequences(entry.id, playerId, {
      rounds: selectedRounds, minKillsPerRound: minRoundKills, minKillsPerClip: minClipKills,
    })
    setSeqs(r.sequences || [])
  })

  const player = entry?.summary.players.find((p) => p.steamId === playerId)
  // Todos os clips marcados, de todos os jogadores, na ordem em
  // que os jogadores aparecem na demo e os clips foram gerados.
  const allEnabled = (entry?.summary.players || []).flatMap((p) =>
    (seqsByPlayer[p.steamId] || []).filter((x) => x.enabled)
      .map((seq) => ({ player: p, seq })))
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
      demoId: entry.id, concat: !!state.settings.concat,
      clips: allEnabled.map(({ player: p, seq }) => ({
        playerSteamId: p.steamId, playerName: p.name,
        playerEntityId: p.entityId || 0, sequence: seq,
      })),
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

  if (!lock) return <div className="loading">Carregando cs2-clipei…</div>
  if (!lock.unlocked) {
    return <LockScreen onDone={(st) => {
      setLock(st)
      refresh().catch((e) => setError(String(e)))
    }} />
  }
  if (!state) return <div className="loading">Carregando cs2-clipei…</div>

  const enabled = seqs.filter((s) => s.enabled)
  const totalSec = entry ? allEnabled.reduce((a, { seq }) =>
    a + (seq.endTick - seq.startTick) / entry.summary.tickRate, 0) : 0
  const setupReady = state.setup.cs2.installed && state.setup.hlae.installed && state.setup.ffmpeg.installed
  const setSettings = (patch) => setState((prev) => ({ ...prev, settings: { ...prev.settings, ...patch } }))
  const skinSlot = (slot) => (state.settings.skinSlots || []).find((x) => x.slot === slot) || null
  // Editar um slot preserva a posição dele na lista: mover para o
  // fim a cada mudança fazia a tela pular de skin ao arrastar o wear.
  const replaceSlot = (match, val) => {
    const list = state.settings.skinSlots || []
    if (!val) return list.filter((x) => !match(x))
    const i = list.findIndex(match)
    return i < 0 ? [...list, val] : list.map((x, j) => (j === i ? val : x))
  }
  const setSkinSlot = (slot, val) =>
    setSettings({ skinSlots: replaceSlot((x) => x.slot === slot, val) })
  // Várias armas ao mesmo tempo: um slot por arma (defindex).
  const weaponSlots = (state.settings.skinSlots || []).filter((x) => x.slot === 'arma')
  const setWeaponSlot = (weaponName, val) => {
    setSettings({
      skinSlots: replaceSlot(
        (x) => x.slot === 'arma' && x.weaponName === weaponName, val),
    })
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
      <header className="topbar">
        <div className="brand">cs2<span className="brand-mark">-</span>clipei</div>
        <nav className="topnav" aria-label="Abas principais">
          {[['biblioteca', 'Biblioteca'], ['downloads', 'Downloads'], ['compilacao', 'Compilação'], ['fila', 'Fila'], ['config', 'Configurações']].map(([id, label]) => (
            <button key={id} className={view === id ? 'nav active' : 'nav'} onClick={() => setView(id)}
              aria-current={view === id ? 'page' : undefined}>
              {label}
              {id === 'fila' && state.jobs.some((j) => ['recording', 'encoding', 'preparing'].includes(j.status)) && <span className="dot" />}
            </button>
          ))}
        </nav>
        <div className="top-foot">
          <span className={setupReady ? 'setup-ok' : 'setup-warn'}>
            {setupReady ? '✓ Pronto para renderizar' : '⚠ Setup incompleto'}
          </span>
          <span className="top-foot-note">Local, sem conta · só reprodução de demos</span>
        </div>
      </header>

      <main className="main">
        {error && <div className="error">{error}</div>}

        {view === 'biblioteca' && (
          <>
            <header className="head">
              <div>
                <h1>Biblioteca</h1>
                <p>Importe uma demo, marque clips de um ou mais jogadores e renderize tudo de uma vez.</p>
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
                      onClick={() => { setSelectedId(e.id); clearSelection(); setRoundFocus(0) }}>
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

                    <h3>Jogadores <span className="muted small-text">troque e marque clips de vários · K/D/A</span></h3>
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
                                onClick={() => { setPlayerId(p.steamId); setRoundFocus(0) }}>
                                <strong>{p.name}</strong>
                                {(seqsByPlayer[p.steamId] || []).some((x) => x.enabled) && (
                                  <span className="player-picks" title="Clips marcados deste jogador">
                                    {(seqsByPlayer[p.steamId] || []).filter((x) => x.enabled).length} clips
                                  </span>
                                )}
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
                              onClick={() => { setPlayerId(p.steamId); setRoundFocus(0) }}>
                              <strong>{p.name}</strong>
                              {(seqsByPlayer[p.steamId] || []).some((x) => x.enabled) && (
                                <span className="player-picks" title="Clips marcados deste jogador">
                                  {(seqsByPlayer[p.steamId] || []).filter((x) => x.enabled).length} clips
                                </span>
                              )}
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
                        <span className="inline-field">Mín. kills/round
                          <Dropdown btnClassName="dd-btn-sm" label="Mínimo de kills por round"
                            value={minRoundKills}
                            options={[0, 1, 2, 3, 4, 5].map((n) => [n, n === 0 ? 'qualquer' : String(n)])}
                            onChange={setMinRoundKills} />
                        </span>
                        <span className="inline-field">Mín. kills/clipe
                          <Dropdown btnClassName="dd-btn-sm" label="Mínimo de kills por clipe"
                            value={minClipKills}
                            options={[0, 1, 2, 3, 4, 5].map((n) => [n, n === 0 ? 'qualquer' : String(n)])}
                            onChange={setMinClipKills} />
                        </span>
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
                        <span className="muted">{enabled.length} de {seqs.length} clips de {player?.name}</span>
                      )}
                      {allEnabled.length > 0 && (
                        <>
                          <button className="primary" onClick={doRenderBatch} disabled={busy === 'render'}>
                            Renderizar selecionados ({allEnabled.length})
                          </button>
                          <label className="inline-field">
                            <input type="checkbox" checked={!!state.settings.concat}
                              onChange={(e) => setState((prev) => ({ ...prev, settings: { ...prev.settings, concat: e.target.checked } }))} />
                            vídeo único com todos os clips (com áudio)
                          </label>
                        </>
                      )}
                    </div>

                    {allEnabled.length > 0 && (
                      <div className="pick-strip" aria-label="Clips selecionados para renderizar">
                        <span className="pick-strip-lab">Seleção · {fmtTime(totalSec)}</span>
                        {entry.summary.players
                          .map((p) => [p, (seqsByPlayer[p.steamId] || []).filter((x) => x.enabled).length])
                          .filter(([, n]) => n > 0)
                          .map(([p, n]) => (
                            <button key={p.steamId} type="button"
                              className={`pick-chip${p.steamId === playerId ? ' active' : ''}`}
                              onClick={() => setPlayerId(p.steamId)}>
                              {p.name} <b>×{n}</b>
                            </button>
                          ))}
                        <button type="button" className="small" onClick={clearSelection}>Limpar tudo</button>
                      </div>
                    )}
                    {seqs.length > 0 && (
                      <div className="seqs">
                        {seqs.map((s, i) => (
                          <div key={s.id} className={s.enabled ? 'seq' : 'seq off'}>
                            <label>
                              <input type="checkbox" checked={s.enabled}
                                onChange={() => setSeqs(seqs.map((x, j) => j === i ? { ...x, enabled: !x.enabled } : x))} />
                              <strong>{s.type === 'multi-kill' ? `Multi-kill ×${s.events.length}` : 'Kill'}</strong>
                              <span className="seq-who">{player?.name}</span>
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
          <header className="head"><div><h1>Compilação</h1><p>Fragmovie 16:9 com clips de várias partidas, música contínua e envio ao YouTube.</p></div></header>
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
                ['skins', 'Skins'], ['saida', 'Clips e saída'],
                ['senha', 'Senha'], ['sobre', 'Sobre'],
                ['dev', 'Opções do desenvolvedor']].map(([id, label]) => (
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
            {configTab === 'video' && (() => {
              const s = state.settings
              const recKey = `${s.width}x${s.height}`
              const recPresets = [['1280x960', '1280 × 960', '4:3'], ['1280x720', '1280 × 720', '720p'],
                ['1920x1080', '1920 × 1080', '1080p'], ['2560x1440', '2560 × 1440', '1440p'],
                ['3840x2160', '3840 × 2160', '4K']]
              const isCustomRes = showCustomRes || !recPresets.some(([v]) => v === recKey)
              const ratio = (w, h) => {
                const gcd = (a, b) => (b ? gcd(b, a % b) : a)
                const g = gcd(w, h) || 1
                return `${w / g}:${h / g}`
              }
              const outDims = (s.outputResolution && s.outputResolution !== 'mesma')
                ? s.outputResolution.split('x').map(Number) : [s.width, s.height]
              const videoPreset =
                (s.outputResolution === '2560x1440' && s.fps === 60 && (s.quality === 'alta' || s.quality === 'maxima')) ? 'youtube'
                : (s.fps === 120 && s.quality === 'maxima' && (s.graphicsQuality || 'alta') === 'alta') ? 'maxima'
                : (s.fps === 30 && s.quality === 'leve') ? 'leve'
                : (s.fps === 60 && s.quality === 'alta') ? 'padrao' : ''
              const pickVideoPreset = (id) => {
                // YouTube: saída 1440p (upscale lanczos da gravação,
                // sem inventar detalhe) porque upload 1440p costuma
                // ganhar VP9 com bitrate bem maior que o avc1 de
                // 1080p no re-encode; 60 fps é o teto do YouTube.
                if (id === 'youtube') setSettings({ outputResolution: '2560x1440', fps: 60, quality: 'alta', graphicsQuality: 'alta' })
                else if (id === 'maxima') setSettings({ fps: 120, quality: 'maxima', graphicsQuality: 'alta' })
                else if (id === 'leve') setSettings({ fps: 30, quality: 'leve' })
                else setSettings({ fps: 60, quality: 'alta', graphicsQuality: 'alta' })
              }
              const hudTile = (value, label, hud) => (
                <Tile key={value} sel={s.hudPreset === value} label={label} height={66}
                  onClick={() => setSettings({ hudPreset: value })}>
                  <Scene>{hud}</Scene>
                </Tile>
              )
              return (
              <>
              <Presets selected={videoPreset} onPick={pickVideoPreset}
                options={[['padrao', 'Meu padrão'], ['youtube', 'YouTube (1440p)'], ['maxima', 'Qualidade máxima'], ['leve', 'Leve']]} />
              <div className="cfg-grid">
                <div className="cfg-col">
                  <CfgCard title="Resolução"
                    help="Gravação é como o CS2 abre para gravar (pode ser a resolução que você joga). Saída é o tamanho do vídeo final, com upscale de qualidade. O YouTube re-encoda tudo e classifica pela altura: em 1080p ele costuma entregar codec avc1 de bitrate baixo; em 1440p, VP9 com bitrate bem maior — por isso o preset YouTube usa saída 2560×1440 mesmo gravando em 1280×960. O upscale não inventa detalhe; quem melhora é o re-encode. Arquivo e tempo de render sobem.">
                    <CfgRow label="Gravação">
                      <div className="cfg-chips">
                        {recPresets.map(([v, l, r]) => (
                          <button key={v} type="button" aria-pressed={!isCustomRes && recKey === v}
                            className={!isCustomRes && recKey === v ? 'cfg-chip sel' : 'cfg-chip'}
                            onClick={() => {
                              setShowCustomRes(false)
                              const [w, h] = v.split('x').map(Number)
                              setSettings({ width: w, height: h })
                            }}>{l} <span className="cfg-ratio">{r}</span></button>
                        ))}
                        <button type="button" aria-pressed={isCustomRes}
                          className={isCustomRes ? 'cfg-chip sel' : 'cfg-chip'}
                          onClick={() => setShowCustomRes(true)}>Personalizada…</button>
                      </div>
                    </CfgRow>
                    {isCustomRes && (
                      <CfgRow label="">
                        <label className="cfg-num">Largura
                          <input type="number" min="320" max="7680" step="2" value={s.width}
                            onChange={(e) => setSettings({ width: Number(e.target.value) })} />
                        </label>
                        <span className="cfg-times">×</span>
                        <label className="cfg-num">Altura
                          <input type="number" min="240" max="4320" step="2" value={s.height}
                            onChange={(e) => setSettings({ height: Number(e.target.value) })} />
                        </label>
                      </CfgRow>
                    )}
                    <CfgRow label="Saída">
                      <div className="cfg-chips">
                        {[['1920x1080', '1920 × 1080', '16:9'], ['2560x1440', '2560 × 1440', '1440p'],
                          ['3840x2160', '3840 × 2160', '4K'], ['mesma', 'Igual à gravação', '']].map(([v, l, r]) => (
                          <button key={v} type="button" aria-pressed={(s.outputResolution || 'mesma') === v}
                            className={(s.outputResolution || 'mesma') === v ? 'cfg-chip sel' : 'cfg-chip'}
                            onClick={() => setSettings({ outputResolution: v })}>
                            {l}{r && <> <span className="cfg-ratio">{r}</span></>}</button>
                        ))}
                      </div>
                    </CfgRow>
                    <CfgRow label="Exibição">
                      <Seg label="Modo de exibição do CS2" value={s.displayMode || 'fullscreen'}
                        onChange={(v) => setSettings({ displayMode: v })}
                        options={[['fullscreen', 'Tela cheia'], ['borderless', 'Sem bordas'], ['windowed', 'Janela']]} />
                    </CfgRow>
                  </CfgCard>
                  <CfgCard title="Qualidade e desempenho"
                    help="FPS e resoluções maiores geram arquivo maior e render mais lento. Encoder de GPU só funciona se sua placa suportar; na dúvida, CPU (x264). Gráficos em Alta vale só na sessão de gravação isolada — suas configurações do CS2 para jogar não são tocadas.">
                    <CfgRow label="FPS">
                      <Seg wide label="FPS de gravação" value={s.fps}
                        onChange={(v) => setSettings({ fps: v })}
                        options={[[30, '30'], [60, '60'], [120, '120'], [240, '240']]} />
                    </CfgRow>
                    <CfgRow label="Qualidade">
                      <Seg wide label="Qualidade do encode" value={s.quality}
                        onChange={(v) => setSettings({ quality: v })}
                        options={[['leve', 'Baixa'], ['equilibrada', 'Média'], ['alta', 'Alta'], ['maxima', 'Máxima']]} />
                    </CfgRow>
                    <CfgRow label="Encoder">
                      <Seg label="Encoder" value={s.encoder}
                        onChange={(v) => setSettings({ encoder: v })}
                        options={[['nvenc', 'NVENC'], ['amf', 'AMF'], ['qsv', 'QuickSync'], ['x264', 'CPU']]} />
                    </CfgRow>
                    <CfgRow label="Gráficos">
                      <Seg label="Qualidade gráfica da gravação" value={s.graphicsQuality || 'alta'}
                        onChange={(v) => setSettings({ graphicsQuality: v })}
                        options={[['alta', 'Alta ao gravar'], ['como-esta', 'Como está']]} />
                    </CfgRow>
                  </CfgCard>
                </div>
                <div className="cfg-col">
                  <CfgCard title="Enquadramento"
                    help="Só importa quando gravação e saída têm formatos diferentes (ex. 4:3 → 16:9). Barras preservam a imagem inteira, esticar preenche distorcendo (stretched) e cortar preenche cortando topo/base, podendo cortar a HUD.">
                    <div className="cfg-tiles">
                      <Tile sel={(s.outputFit || 'barras') === 'barras'} label="Barras laterais" height={66}
                        onClick={() => setSettings({ outputFit: 'barras' })}>
                        <span className="cfg-fit cfg-fit-barras"><Scene /></span>
                      </Tile>
                      <Tile sel={s.outputFit === 'esticar'} label="Esticar" height={66}
                        onClick={() => setSettings({ outputFit: 'esticar' })}>
                        <span className="cfg-fit cfg-fit-esticar"><Scene /></span>
                      </Tile>
                      <Tile sel={s.outputFit === 'crop'} label="Cortar" height={66}
                        onClick={() => setSettings({ outputFit: 'crop' })}>
                        <span className="cfg-fit cfg-fit-crop"><Scene /></span>
                      </Tile>
                    </div>
                    <p className="cfg-caption">{ratio(s.width, s.height)} → {ratio(outDims[0], outDims[1])}</p>
                  </CfgCard>
                  <CfgCard title="HUD do clipe"
                    help="POV é igual ao jogo, Limpa mantém só killfeed e mira, Sem HUD esconde tudo. POV real (mirv_pov) é experimental: HUD/radar/voz de POV de verdade via fork aberto, baixado no setup com hash conferido. Só demo com -insecure, nunca em partida.">
                    <div className="cfg-tiles">
                      {hudTile('pov', 'POV', <>
                        <span className="cfg-hud-radar"><i className="ct" /><i className="t" /></span>
                        <span className="cfg-hud-killfeed">jogador <b>▸</b> adversário</span>
                        <span className="cfg-hud-hp">100<i><b /></i></span>
                        <span className="cfg-hud-ammo">25 <small>/ 90</small></span>
                      </>)}
                      {hudTile('clean', 'Limpa',
                        <span className="cfg-hud-killfeed">jogador <b>▸</b> adversário</span>)}
                      {hudTile('none', 'Sem HUD', null)}
                    </div>
                    <div className="cfg-row cfg-toggles">
                      <ToggleRow on={s.xray} onChange={(v) => setSettings({ xray: v })}>X-ray</ToggleRow>
                      <ToggleRow on={s.killfeed} onChange={(v) => setSettings({ killfeed: v })}>Killfeed</ToggleRow>
                    </div>
                    <CfgRow>
                      <ToggleRow on={s.mirvPov} onChange={(v) => setSettings({ mirvPov: v })}>
                        POV real (mirv_pov)</ToggleRow>
                      <span className="cfg-expchip">experimental</span>
                    </CfgRow>
                    <CfgRow>
                      <ToggleRow on={s.victimPov} onChange={(v) => setSettings({ victimPov: v })}>
                        POV do inimigo após a kill</ToggleRow>
                    </CfgRow>
                    <p className="cfg-caption">Replay curto de cada vítima no fim do clip, na ordem das kills — gravado na mesma sessão, sem reabrir o jogo.</p>
                  </CfgCard>
                </div>
              </div>
              <details className="cfg-collapsed">
                <summary>
                  <span className="cfg-ct">Avançado e experimental</span>
                  <span className="cfg-citems">Voz no POV · Detalhes técnicos</span>
                  <span className="cfg-chev">▾</span>
                </summary>
                <div className="cfg-collapsed-body">
                  <CfgRow label="Voz no POV">
                    <Seg label="Voz no mirv_pov" value={s.mirvPovVoiceOff ? 'off' : 'team'}
                      onChange={(v) => setSettings({ mirvPovVoiceOff: v === 'off' })}
                      options={[['team', 'Só o time'], ['off', 'Original da demo']]} />
                  </CfgRow>
                  <p className="muted">HUD POV (mirv_pov experimental): usa o mirv_pov do fork aberto WangChuDi/advancedfx (baseado em MulNX_CS2), que troca a HUD de demo pela HUD/radar/voz de POV de verdade. É código de terceiros sob licença AGPL-3.0-only: ao ligar e salvar, rode o setup para o app baixar a DLL direto do GitHub do fork (hash SHA-256 conferido, pasta separada, sem tocar no HLAE oficial) — a fonte correspondente fica em github.com/WangChuDi/advancedfx/releases. Só reprodução de demo com -insecure, nunca em partida; pode quebrar com atualizações do CS2. Se algo falhar, desligue e renderize de novo pelo caminho padrão.</p>
                  <p className="muted">Gravação x saída: a resolução de gravação abre o CS2 daquele tamanho para gravar; a de saída é o tamanho do MP4 final, obtido com upscale de qualidade (lanczos) no encode — gravar em 1280×960 e sair maior não inventa detalhe, mas muda o re-encode do YouTube, que classifica pela altura: 1080p costuma cair no avc1 de bitrate baixo e 1440p ganha VP9 com bitrate bem maior — é o preset YouTube (1440p) acima. Com barras, 25% do quadro é preto (o jogo 4:3 ocupa 1920×1440 dentro de 2560×1440); crop preenche cortando topo/base e esticar distorce. Enquadramento só importa quando os formatos diferem (ex. gravação 4:3 para saída 16:9): barras laterais preservam a imagem inteira, esticar preenche a tela distorcendo (como o stretched no monitor) e crop preenche cortando topo/base (pode cortar HUD). Qualidade gráfica da gravação: em Alta, o app semeia um cs2_video.txt de qualidade máxima (sombras, textura, shader, partículas, AO, MSAA 8x, anisotrópico 16x, HDR qualidade, FSR desligado) só na pasta isolada da sessão de gravação — suas configurações pessoais do CS2 para jogar não são tocadas nem salvas por cima. Resolução de gravação personalizada: largura/altura livres (ajustadas para números pares ao salvar). Modo janela grava na resolução escolhida sem tomar a tela toda. FPS/resoluções maiores = arquivo e tempo de render maiores. Encoder de GPU só funciona se sua placa suportar; na dúvida, x264. Salve para aplicar.</p>
                </div>
              </details>
              <div className="row">
                <button className="primary" onClick={saveSettings}>Salvar vídeo/HUD</button>
              </div>
              </>
              )
            })()}
            {configTab === 'efeitos' && (() => {
              const s = state.settings
              const fovShown = s.fov || 90
              const named = [['', 'Padrão', null], ['blue', 'Azul', '#4d7dd1'], ['cyan', 'Ciano', '#35b6c9'],
                ['white', 'Branco', '#ececea'], ['green', 'Verde', '#4cc38a'], ['red', 'Vermelho', '#e5484d'],
                ['yellow', 'Amarelo', '#e8b34b'], ['magenta', 'Magenta', '#d94fd0'], ['black', 'Preto', '#26262a']]
              const colorOf = (v, fallback) => named.find(([n]) => n === v)?.[2] || fallback
              const elementPairs = [['', 'Padrão', null, null],
                ['vermelho-azul', 'T vermelho × CT azul', '#e5484d', '#4d7dd1'],
                ['laranja-ciano', 'T amarelo × CT ciano', '#e8b34b', '#35b6c9'],
                ['magenta-verde', 'T magenta × CT verde', '#d94fd0', '#4cc38a'],
                ['branco-branco', 'Tudo branco', '#ececea', '#ececea']]
              const pair = elementPairs.find(([v]) => v === (s.elementColors || '')) || elementPairs[0]
              const swatches = (value, onChange, label) => (
                <div className="cfg-swatches" role="group" aria-label={label}>
                  {named.map(([v, l, c]) => (
                    <button key={v || 'padrao'} type="button" title={l} aria-label={`${label}: ${l}`}
                      aria-pressed={(value || '') === v}
                      className={(value || '') === v ? 'cfg-sw sel' : 'cfg-sw'}
                      style={c ? { background: c } : undefined}
                      onClick={() => onChange(v)}>{!c && <span className="cfg-sw-default" />}</button>
                  ))}
                </div>
              )
              const allOff = !s.fov && !s.viewmodel && !s.killfeedColorT && !s.killfeedColorCT &&
                !s.elementColors && !s.dof && !s.fog && !s.skyColor && !s.cameraCleanup && !s.inputOverlay &&
                !s.motionBlur && !s.colorGrade
              const fxPreset = allOff ? 'off'
                : (s.colorGrade === 'cinema' && s.dof) ? 'cinema'
                : (s.cameraCleanup && !s.fog && !s.colorGrade && !s.motionBlur) ? 'limpo'
                : (!s.fov && !s.viewmodel && !s.dof && !s.fog && !s.colorGrade && !s.cameraCleanup) ? 'padrao' : ''
              const pickFxPreset = (id) => {
                if (id === 'off') setSettings({ fov: 0, viewmodel: '', killfeedColorT: '', killfeedColorCT: '',
                  elementColors: '', dof: '', fog: '', skyColor: '', cameraCleanup: false, inputOverlay: false,
                  motionBlur: 0, colorGrade: '' })
                else if (id === 'cinema') setSettings({ fov: 100, viewmodel: 'compacto', dof: 'suave',
                  fog: 'escuro', colorGrade: 'cinema', cameraCleanup: true })
                else if (id === 'padrao') setSettings({ fov: 0, viewmodel: '', dof: '', fog: '',
                  colorGrade: '', cameraCleanup: false })
                else if (id === 'limpo') setSettings({ fov: 0, viewmodel: 'compacto', dof: '', fog: '',
                  colorGrade: '', motionBlur: 0, cameraCleanup: true })
              }
              const climaTile = (value, label, overlay) => (
                <Tile key={value || 'sem'} sel={(s.fog || '') === value} label={label} height={52}
                  onClick={() => setSettings({ fog: value })}>
                  <Scene overlay={overlay} />
                </Tile>
              )
              const corTile = (value, label, filter, overlay) => (
                <Tile key={value || 'original'} sel={(s.colorGrade || '') === value} label={label} height={52}
                  onClick={() => setSettings({ colorGrade: value })}>
                  <Scene filter={filter} overlay={overlay} />
                </Tile>
              )
              const ceuTile = (value, label, overlay) => (
                <Tile key={value || 'mapa'} sel={(s.skyColor || '') === value} label={label} height={52}
                  onClick={() => setSettings({ skyColor: value })}>
                  <Scene overlay={overlay} />
                </Tile>
              )
              return (
              <>
              <Presets selected={fxPreset} onPick={pickFxPreset}
                options={[['padrao', 'Meu padrão'], ['cinema', 'Cinema'],
                  ['limpo', 'Competitivo limpo'], ['off', 'Tudo desligado']]} />
              <div className="cfg-grid">
                <div className="cfg-col">
                  <CfgCard title="Câmera"
                    help="FOV muda o campo de visão da gravação (90 é o padrão do jogo; o zoom da mira telescópica é preservado). Viewmodel é a arma na tela. Desfoque é a profundidade de campo: o fundo longe fica desfocado.">
                    <div className="cfg-fov-preview">
                      <Scene viewBox="0 24 160 44" />
                      <span className="cfg-fov-tag">FOV</span>
                      <svg className="cfg-fov-arc" viewBox="0 0 520 118" preserveAspectRatio="none" aria-hidden="true">
                        <path d={`M ${260 - (fovShown - 60) * 1.55} 46 A 82 82 0 0 1 ${260 + (fovShown - 60) * 1.55} 46`}
                          fill="none" stroke="#0fbf7a" strokeWidth="2" />
                        <line x1="260" y1="104" x2={260 - (fovShown - 60) * 1.55} y2="46" stroke="#0fbf7a" strokeWidth="1.4" opacity=".65" />
                        <line x1="260" y1="104" x2={260 + (fovShown - 60) * 1.55} y2="46" stroke="#0fbf7a" strokeWidth="1.4" opacity=".65" />
                        <circle cx="260" cy="104" r="3" fill="#0fbf7a" />
                      </svg>
                    </div>
                    <div className="cfg-row">
                      <div className="cfg-slider-wrap">
                        <input type="range" min="80" max="120" step="1" value={fovShown}
                          aria-label="FOV da câmera"
                          onChange={(e) => {
                            const v = Number(e.target.value)
                            setSettings({ fov: v === 90 ? 0 : v })
                          }} />
                        <div className="cfg-ticks"><span>80</span><span>90</span><span>100</span><span>110</span><span>120</span></div>
                      </div>
                      <div className="cfg-bignum">{fovShown}<small>°</small></div>
                    </div>
                    <div className="cfg-tiles">
                      <Tile sel={s.viewmodel === 'compacto'} label="Compacto" height={78}
                        onClick={() => setSettings({ viewmodel: 'compacto' })}><Scene gun={74} /></Tile>
                      <Tile sel={!s.viewmodel} label="Padrão" height={78}
                        onClick={() => setSettings({ viewmodel: '' })}><Scene gun={108} /></Tile>
                      <Tile sel={s.viewmodel === 'classico'} label="Clássico" height={78}
                        onClick={() => setSettings({ viewmodel: 'classico' })}><Scene gun={128} /></Tile>
                      <Tile sel={s.viewmodel === 'oculto'} label="Escondido" height={78}
                        onClick={() => setSettings({ viewmodel: 'oculto' })}><Scene /></Tile>
                    </div>
                    <CfgRow label="Desfoque">
                      <Seg wide label="Profundidade de campo" value={s.dof || ''}
                        onChange={(v) => setSettings({ dof: v })}
                        options={[['', 'Desligado'], ['suave', 'Suave'], ['forte', 'Forte']]} />
                    </CfgRow>
                  </CfgCard>
                  <CfgCard title="Clima e cor"
                    help="Clima é o fog/tint do mapa na gravação. Céu tinge o céu e as nuvens do mapa (mirv_sky do HLAE). Correção de cor é aplicada no vídeo inteiro no encode, incluindo a HUD.">
                    <p className="cfg-sublabel">Clima</p>
                    <div className="cfg-tiles">
                      {climaTile('', 'Sem efeito', null)}
                      {climaTile('claro', 'Névoa clara', 'linear-gradient(rgba(220,225,228,.75),rgba(220,225,228,.35))')}
                      {climaTile('escuro', 'Névoa escura', 'linear-gradient(rgba(40,44,52,.72),rgba(40,44,52,.38))')}
                      {climaTile('azul', 'Frio', 'rgba(90,140,200,.34)')}
                      {climaTile('quente', 'Quente', 'rgba(230,140,60,.32)')}
                    </div>
                    <p className="cfg-sublabel">Correção de cor</p>
                    <div className="cfg-tiles">
                      {corTile('', 'Original')}
                      {corTile('vivido', 'Vivo', 'saturate(1.7) contrast(1.08)')}
                      {corTile('cinema', 'Cinema', 'contrast(1.12) saturate(.82)', 'rgba(30,60,70,.22)')}
                      {corTile('frio', 'Frio', null, 'rgba(90,140,200,.30)')}
                      {corTile('quente', 'Quente', null, 'rgba(230,140,60,.30)')}
                      {corTile('pb', 'P&B', 'grayscale(1) contrast(1.06)')}
                    </div>
                    <p className="cfg-sublabel">Céu</p>
                    <div className="cfg-tiles">
                      {ceuTile('', 'Do mapa', null)}
                      {ceuTile('por-do-sol', 'Pôr do sol', 'linear-gradient(rgba(255,120,50,.55),rgba(255,150,80,.12) 62%,transparent)')}
                      {ceuTile('amanhecer', 'Amanhecer', 'linear-gradient(rgba(255,150,180,.5),rgba(255,190,200,.12) 62%,transparent)')}
                      {ceuTile('noite', 'Noite', 'linear-gradient(rgba(25,40,90,.62),rgba(30,50,100,.22) 62%,transparent)')}
                      {ceuTile('tempestade', 'Tempestade', 'linear-gradient(rgba(70,80,95,.58),rgba(80,90,105,.2) 62%,transparent)')}
                      {ceuTile('roxo', 'Roxo', 'linear-gradient(rgba(150,80,255,.5),rgba(170,110,255,.12) 62%,transparent)')}
                      {ceuTile('sem-nuvens', 'Sem nuvens', null)}
                    </div>
                  </CfgCard>
                </div>
                <div className="cfg-col">
                  <CfgCard title="Cores"
                    help="Cores do killfeed por time e preset de cores de smoke, trilhas, glow e x-ray. Cores de smoke/trilha só pegam em granadas lançadas depois que o clip começa. O primeiro círculo é o padrão do jogo.">
                    <div className="cfg-colors">
                      <div className="cfg-colors-main">
                        <CfgRow label="Killfeed CT">
                          {swatches(s.killfeedColorCT, (v) => setSettings({ killfeedColorCT: v }), 'Cor do killfeed CT')}
                        </CfgRow>
                        <CfgRow label="Killfeed T">
                          {swatches(s.killfeedColorT, (v) => setSettings({ killfeedColorT: v }), 'Cor do killfeed T')}
                        </CfgRow>
                        <p className="cfg-sublabel">Smoke · trilha · x-ray</p>
                        <div className="cfg-pair-chips">
                          {elementPairs.map(([v, l, ct, cc]) => (
                            <button key={v || 'padrao'} type="button" title={l} aria-label={l}
                              aria-pressed={(s.elementColors || '') === v}
                              className={(s.elementColors || '') === v ? 'cfg-pair sel' : 'cfg-pair'}
                              onClick={() => setSettings({ elementColors: v })}>
                              {ct
                                ? <><span className="cfg-pair-dot" style={{ background: ct }} />
                                    <span className="cfg-pair-dot" style={{ background: cc }} /></>
                                : <span className="cfg-pair-default" />}
                              <span>{l}</span>
                            </button>
                          ))}
                        </div>
                      </div>
                      <div className="cfg-colors-preview" aria-hidden="true">
                        <div className="cfg-kf-sample">
                          <span style={{ color: colorOf(s.killfeedColorCT, '#7db4ff'), fontWeight: 600 }}>jogador</span>
                          {' '}<span style={{ color: colorOf(s.killfeedColorT, '#e8b34b') }}>▸</span> rival
                        </div>
                        <div className="cfg-sample-row">
                          <span className="cfg-smoke" style={pair[2]
                            ? { background: `radial-gradient(circle at 40% 40%, ${pair[2]}, transparent 72%)` } : undefined} />
                          <span>smoke</span>
                        </div>
                        <svg width="120" height="16" aria-hidden="true">
                          <path d="M2 13 Q 40 2 78 8 T 118 4" fill="none"
                            stroke={pair[3] || '#4cc38a'} strokeWidth="2.4" strokeLinecap="round" />
                        </svg>
                        <div className="cfg-sample-row">
                          <svg width="16" height="30" viewBox="0 0 16 30" aria-hidden="true">
                            <circle cx="8" cy="4" r="3.4" fill="none" stroke={pair[3] || '#7db4ff'} strokeWidth="1.8" />
                            <path d="M8 8v9M3 11l5-2 5 2M8 17l-4 11M8 17l4 11" fill="none"
                              stroke={pair[3] || '#7db4ff'} strokeWidth="1.8" strokeLinecap="round" />
                          </svg>
                          <span>x-ray</span>
                        </div>
                      </div>
                    </div>
                  </CfgCard>
                  <CfgCard title="Overlay de teclas"
                    help="Mostra WASD, mouse, Shift, Ctrl e Space do jogador queimados no vídeo, lidos da demo (pulo no scroll acende com um flash). Cada clip é re-encodado na pós-produção. Clique na tela para posicionar; ajuste o atraso se as teclas parecerem adiantadas ou atrasadas."
                    right={<span className="cfg-card-right">
                      <Toggle on={s.inputOverlay} label="Input overlay"
                        onChange={(v) => setSettings({ inputOverlay: v })} />
                    </span>}>
                    <OverlayPicker settings={s} onChange={setSettings} />
                    <CfgRow label="Tamanho">
                      <Seg label="Tamanho do overlay" value={s.inputOverlaySize || ''}
                        onChange={(v) => setSettings({ inputOverlaySize: v })}
                        options={[['p', 'P'], ['', 'M'], ['g', 'G']]} />
                      <span className="cfg-lab cfg-lab-inline">Atraso</span>
                      <input type="range" min="-500" max="500" step="10"
                        className="cfg-range-inline" aria-label="Offset de sincronia em ms"
                        value={s.inputOverlayOffsetMs || 0}
                        onChange={(e) => setSettings({ inputOverlayOffsetMs: Number(e.target.value) })} />
                      <span className="cfg-ms">{s.inputOverlayOffsetMs || 0} ms</span>
                    </CfgRow>
                  </CfgCard>
                </div>
              </div>
              <div className="cfg-collapsed cfg-mais">
                <span className="cfg-ct">Mais efeitos</span>
                <span className="cfg-mais-lab">Motion blur</span>
                <Seg label="Motion blur" value={s.motionBlur || 0}
                  onChange={(v) => setSettings({ motionBlur: v })}
                  options={[[0, 'Desligado'], [300, '300'], [600, '600'], [900, '900']]} />
                <ToggleRow on={s.cameraCleanup}
                  onChange={(v) => setSettings({ cameraCleanup: v })}>Limpeza de câmera</ToggleRow>
              </div>
              <details className="cfg-collapsed">
                <summary>
                  <span className="cfg-ct">Detalhes</span>
                  <span className="cfg-citems">Como cada efeito funciona · impacto no tempo de render</span>
                  <span className="cfg-chev">▾</span>
                </summary>
                <div className="cfg-collapsed-body">
                  <p className="muted">Tudo desligado por padrão — com tudo no padrão, a gravação é idêntica à de antes. Os efeitos valem com ou sem o mirv_pov. Cores de smoke/trails só pegam em granadas lançadas depois que o clip começa. A correção de cor é aplicada no vídeo inteiro, incluindo a HUD. O input overlay lê as teclas dos usercmds da demo (WASD, mouse, Shift, Ctrl, Space — pulo no scroll acende com um flash) e é queimado no vídeo na pós-produção: cada clip é re-encodado (um pouco mais lento, barato no NVENC) e o vídeo único continua rápido. Se as teclas parecerem adiantadas/atrasadas, ajuste o offset em ms. Motion blur usa o sampler do HLAE: o CS2 renderiza a 300/600/900 FPS e mistura os frames gerando o clip no seu FPS — visual cinematográfico, mas o render fica ~5×/10×/15× mais lento (a 60 FPS) e a HUD também borra em movimentos rápidos. Comece com 300 num clip curto. Limpeza de câmera remove o soco da câmera e o balanço da arma. Céu tinge o céu e as nuvens do mapa com o mirv_sky do HLAE (sem custo de render; “Sem nuvens” só esconde as nuvens).</p>
                </div>
              </details>
              <div className="row">
                <button className="primary" onClick={saveSettings}>Salvar efeitos</button>
              </div>
              </>
              )
            })()}
            {configTab === 'skins' && (
            <section className="skins-section">
              <SkinsFocus
                slots={[
                  ...shownWeapons.map((name) => ({
                    key: `arma:${name}`, title: name, slot: 'arma', weaponName: name,
                    value: weaponSlots.find((x) => x.weaponName === name) || null,
                    onChange: (v) => setWeaponSlot(name, v),
                  })),
                  { key: 'faca', title: 'Faca', slot: 'faca',
                    value: skinSlot('faca'), onChange: (v) => setSkinSlot('faca', v) },
                  { key: 'luva', title: 'Luva', slot: 'luva',
                    value: skinSlot('luva'), onChange: (v) => setSkinSlot('luva', v) },
                ]}
                catalog={skinCatalog} stickerCatalog={stickerCatalog}
                charmCatalog={charmCatalog} catalogBusy={busy === 'skins'}
                onLoadCatalog={() => run('skins', async () => {
                  const [skins, stickers, charms] = await Promise.all([
                    api.listSkinCatalog(), api.listStickerCatalog(), api.listCharmCatalog(),
                  ])
                  setSkinCatalog(skins); setStickerCatalog(stickers); setCharmCatalog(charms)
                })}
                addableWeapons={addableWeapons}
                onAddWeapon={(name) => setExtraWeapons((w) => [...w, name])}
                skinSwap={state.settings.skinSwap}
                onSkinSwap={(on) => setSettings({ skinSwap: on })}
                onSave={saveSettings} />
              <Details>
                <p className="muted">Reescreve uma cópia temporária da demo com os finishes novos (a original nunca é tocada; a cópia é apagada depois). Várias trocas de uma vez; se uma falhar, as outras seguem e o log avisa. A faca troca até de modelo (ex.: Classic → Butterfly Doppler). Arma e luva: só finish de item que já tinha skin na demo, mesmo modelo; sem agentes nesta versão. Stickers (5 slots, com wear) e charm entram na arma mesmo sem troca de skin: charm troca mantendo a posição da demo; adicionar charm novo usa posição padrão conhecida só em Glock-18, AK-47, AWP, M4A4, M4A1-S e USP-S — nas outras armas, sem charm na demo ele é pulado e o log avisa. Provado na leitura da demo reescrita; o visual no CS2 é a confirmação no seu PC. Catálogo e imagens: ByMykel/CSGO-API (MIT), baixados em runtime com cache local.</p>
              </Details>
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
            {configTab === 'senha' && (
              <PasswordSettings
                onLockNow={async () => setLock(await api.lockAppNow())} />
            )}
            {configTab === 'sobre' && (
            <section className="card">
              <h2>Sobre</h2>
              <p><strong>cs2-clipei</strong> <span className="muted">versão {state.version || '—'}</span></p>
              <p className="muted">Da demo do CS2 ao fragmovie, sem editor. Tudo local, sem conta,
                sem telemetria. Feito por Yan Wendling.</p>
              <div className="row">
                <button className="ghost" onClick={() => api.openExternal('github')}>GitHub do projeto</button>
                <button className="ghost" onClick={() => api.openExternal('youtube')}>Vídeo de apresentação</button>
              </div>
              <p className="muted">Para gravar clips, o app usa HLAE + FFmpeg baixados no Setup e
                abre o CS2 só em reprodução de demo (-insecure), nunca em partida.</p>
            </section>)}
            {configTab === 'dev' && (
            <section className="card">
              <h2>Opções do desenvolvedor</h2>
              <h3>Capturas das telas (print)</h3>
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
