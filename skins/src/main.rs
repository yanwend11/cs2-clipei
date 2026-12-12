// Sidecar de skins do cs2-clipei: scan + rewrite de paint kit/seed/wear numa
// cópia da demo, via source2-demo (MIT OR Apache-2.0, Rupas1k/source2-demo).
//
// A abordagem (atributos econ 6=paint, 7=seed, 8=wear em
// m_AttributeManager.m_Item.m_NetworkedDynamicAttributes.m_Attributes.NNNN,
// instâncias identificadas pelo dono/skin, baseline da classe tratada à
// parte, fallback fields em sincronia) segue o FragLight
// (github.com/BeanDx/FragLight, MIT, Copyright (c) 2026 BeanDx), core/src/skins.rs.
// Este código é uma reimplementação mínima só para item que JÁ tem skin (arma ou faca, mesmo modelo):
// não adiciona atributos a item default, não troca faca/luva/modelo — isso
// exige add_entity_fields/insert_string_table_entries, que hoje só existem
// no vendor patchado do FragLight, não no source2-demo upstream.
//
// Uso:
//   spike scan    <demo.dem> <steamid64>
//   spike rewrite <in.dem> <out.dem> <defindex> <account_id> <paint> <seed> <wear>
//   spike rewrite-knife <in.dem> <out.dem> <steamid64> <novo_def> <paint> <seed> <wear>
//   spike verify  <demo.dem> <steamid64> <defindex>   (imprime finishes segurados)
//   spike decorate <in.dem> <out.dem> <defindex> <account_id> <spec>
//     spec = lista "attr=valor" separada por vírgula; valor "i<id>"
//     (int nos bits do float: sticker/charm/pattern) ou "f<float>".
//     Ex.: 113=i75,114=f0,299=i7,306=i12345

use source2_demo::prelude::*;
use source2_demo::writer::*;
use std::collections::{BTreeMap, HashSet};
use std::fs::File;
use std::io::{BufReader, BufWriter};
use std::thread;

const ATTRS: &str = "m_AttributeManager.m_Item.m_NetworkedDynamicAttributes.m_Attributes.";
const ITEM_DEF: &str = "m_AttributeManager.m_Item.m_iItemDefinitionIndex";
const ACCOUNT: &str = "m_AttributeManager.m_Item.m_iAccountID";
// Luvas moram no pawn (m_EconGloves.*), mesma estrutura econ da arma
// — validado na demo real (Hydra def 5035, paint 10058 -> 10057).
const GLOVE_ATTRS: &str = "m_EconGloves.m_NetworkedDynamicAttributes.m_Attributes.";
const GLOVE_DEF: &str = "m_EconGloves.m_iItemDefinitionIndex";
const GLOVE_ACCOUNT: &str = "m_EconGloves.m_iAccountID";
const HANDLE_INDEX: u32 = 0x3FFF;
const STEAM64_BASE: u64 = 76561197960265728;

fn as_u32(v: &FieldValue) -> Option<u32> {
    match v {
        FieldValue::Unsigned8(x) => Some(*x as u32),
        FieldValue::Unsigned16(x) => Some(*x as u32),
        FieldValue::Unsigned32(x) => Some(*x),
        FieldValue::Unsigned64(x) => Some(*x as u32),
        FieldValue::Signed32(x) => Some(*x as u32),
        _ => None,
    }
}
fn prop_u32(e: &Entity, name: &str) -> Option<u32> {
    e.get_property(name).ok().and_then(as_u32)
}
fn prop_f32(e: &Entity, name: &str) -> Option<f32> {
    match e.get_property(name) {
        Ok(FieldValue::Float(x)) => Some(*x),
        _ => None,
    }
}
fn is_weapon(class: &str) -> bool {
    class.starts_with("CWeapon") || matches!(class, "CAK47" | "CDEagle" | "CKnife" | "CKnifeGG")
}

/// (paint, seed, wear) dos atributos econ 6/7/8; None se não tem paint.
fn read_finish(e: &Entity) -> Option<(u32, u32, f32)> { read_finish_at(e, ATTRS) }
fn read_finish_at(e: &Entity, attrs: &str) -> Option<(u32, u32, f32)> {
    let (mut paint, mut seed, mut wear) = (None, 0.0f32, 0.0f32);
    for i in 0..32 {
        let Some(def) = prop_u32(e, &format!("{attrs}{i:04}.m_iAttributeDefinitionIndex")) else { break };
        let raw = prop_f32(e, &format!("{attrs}{i:04}.m_iRawValue32")).unwrap_or(0.0);
        match def {
            6 => paint = Some(raw),
            7 => seed = raw,
            8 => wear = raw,
            _ => {}
        }
    }
    paint.map(|p| (p as u32, seed as u32, wear))
}

fn pawn_of<'a>(ctx: &'a Context, steamid: u64) -> Option<&'a Entity> {
    let ctrl = ctx.entities().iter()
        .filter(|e| e.class().name() == "CCSPlayerController")
        .find(|e| matches!(e.get_property("m_steamID"), Ok(FieldValue::Unsigned64(id)) if *id == steamid))?;
    let h = prop_u32(ctrl, "m_hPlayerPawn")?;
    ctx.entities().get_by_index((h & HANDLE_INDEX) as usize).ok()
}

/// Armas no inventário do pawn (m_hMyWeapons), resolvidas p/ entidade.
fn held_weapons<'a>(ctx: &'a Context, pawn: &Entity) -> Vec<&'a Entity> {
    let mut out = Vec::new();
    for i in 0..16 {
        let Some(h) = prop_u32(pawn, &format!("m_pWeaponServices.m_hMyWeapons.{i:04}")) else { break };
        if h & HANDLE_INDEX == 0 { continue; }
        if let Ok(w) = ctx.entities().get_by_index((h & HANDLE_INDEX) as usize) {
            if is_weapon(w.class().name()) { out.push(w); }
        }
    }
    out
}

#[derive(Default)]
struct Scanner {
    steamid: u64,
    // (def, class, paint, seed, wear_bits, account) -> amostras (a cada 64 ticks)
    held: BTreeMap<(u16, String, Option<u32>, u32, u32, u32), u64>,
    // (def, paint) de qualquer arma com skin na demo (contexto)
    all_skinned: BTreeMap<(u16, String, u32, u32), u64>,
    samples: u64,
}

impl Observer for Scanner {
    fn interests(&self) -> Interests {
        Interests::TICK_END | Interests::ENTITY_STATE
    }
    fn on_tick_end(&mut self, ctx: &Context) -> ObserverResult {
        if ctx.tick() % 64 != 0 { return Ok(()); }
        self.samples += 1;
        for e in ctx.entities().iter() {
            if !is_weapon(e.class().name()) { continue; }
            if let (Some(def), Some((paint, _, _))) = (prop_u32(e, ITEM_DEF), read_finish(e)) {
                let account = prop_u32(e, ACCOUNT).unwrap_or(0);
                *self.all_skinned.entry((def as u16, e.class().name().into(), paint, account)).or_default() += 1;
            }
        }
        if let Some(pawn) = pawn_of(ctx, self.steamid) {
            for w in held_weapons(ctx, pawn) {
                let Some(def) = prop_u32(w, ITEM_DEF) else { continue };
                let account = prop_u32(w, ACCOUNT).unwrap_or(0);
                let key = match read_finish(w) {
                    Some((p, s, wear)) => (def as u16, w.class().name().into(), Some(p), s, wear.to_bits(), account),
                    None => (def as u16, w.class().name().into(), None, 0, 0, account),
                };
                *self.held.entry(key).or_default() += 1;
            }
        }
        Ok(())
    }
}

fn big_stack<T: Send + 'static>(f: impl FnOnce() -> Result<T, String> + Send + 'static) -> Result<T, String> {
    thread::Builder::new().stack_size(512 << 20).spawn(f).map_err(|e| e.to_string())?
        .join().map_err(|_| "demo parsing crashed".to_string())?
}

fn scan(path: String, steamid: u64) -> Result<Scanner, String> {
    big_stack(move || {
        let file = File::open(&path).map_err(|e| e.to_string())?;
        let mut parser = Parser::from_reader(BufReader::new(file)).map_err(|e| e.to_string())?;
        let s = parser.register_observer::<Scanner>();
        s.borrow_mut().steamid = steamid;
        parser.run_to_end().map_err(|e| e.to_string())?;
        let out = std::mem::take(&mut *s.borrow_mut());
        Ok(out)
    })
}

// --- rewrite ---

#[derive(Default)]
struct Painter {
    def: u16,
    account: u32,
    paint: u32,
    seed: u32,
    wear: f32,
    /// paint antigo visto nas instâncias do dono (p/ reconhecer a baseline)
    old_paints: HashSet<u32>,
    gloves: bool,
    changed: u64,
    baseline_changed: u64,
    added_updates: u64,
}


/// Campos de atributo p/ o item passar a ter este finish (mesma
/// lógica da faca): troca slots 6/7/8 que diferem e acrescenta os
/// que faltam. Necessário porque campo igual à baseline da classe
/// NÃO vem nos updates da instância — só substituir (replace) não
/// alcança nada e a troca falhava com changed_fields=0 (demo de
/// Cache do Yan, AK paint 801 = baseline).
fn finish_fields_at(e: &Entity, attrs: &str, paint: u32, seed: u32, wear: f32) -> Vec<(String, FieldValue)> {
    attr_fields_at(e, attrs, &[(6, paint as f32), (7, seed as f32), (8, wear)])
}

/// Campos p/ a lista de atributos econ passar a ter os valores
/// pedidos: troca os slots existentes que diferem e acrescenta os
/// que faltam (com o tamanho do vetor). O valor já vem codificado
/// como f32 final: paint/seed/wear são valor float; ids de
/// sticker/charm e pattern são INT NOS BITS do float
/// (f32::from_bits(id)) — provado na demo de referência.
fn attr_fields_at(e: &Entity, attrs: &str, want: &[(u16, f32)]) -> Vec<(String, FieldValue)> {
    let vector = attrs.trim_end_matches('.');
    let count = prop_u32(e, vector).unwrap_or(0);
    let (mut out, mut have) = (Vec::new(), HashSet::new());
    for i in 0..count {
        let Some(def) = prop_u32(e, &format!("{attrs}{i:04}.m_iAttributeDefinitionIndex"))
        else { continue };
        let Some(&(_, v)) = want.iter().find(|(d, _)| *d as u32 == def) else { continue };
        have.insert(def as u16);
        if prop_f32(e, &format!("{attrs}{i:04}.m_iRawValue32")) != Some(v) {
            out.push((format!("{attrs}{i:04}.m_iRawValue32"), FieldValue::Float(v)));
            out.push((format!("{attrs}{i:04}.m_flInitialValue"), FieldValue::Float(v)));
        }
    }
    let mut n = count;
    for &(def, v) in want {
        if have.contains(&def) { continue; }
        let values = [
            FieldValue::Unsigned16(def),
            FieldValue::Float(v),
            FieldValue::Float(v),
            FieldValue::Signed32(0),
            FieldValue::Boolean(false),
        ];
        for (field, value) in ["m_iAttributeDefinitionIndex", "m_iRawValue32", "m_flInitialValue", "m_nRefundableCurrency", "m_bSetBonus"].iter().zip(values) {
            out.push((format!("{attrs}{n:04}.{field}"), value));
        }
        n += 1;
    }
    if n != count {
        out.push((vector.to_string(), FieldValue::Unsigned32(n)));
    }
    out
}

impl Painter {
    fn attrs(&self) -> &'static str { if self.gloves { GLOVE_ATTRS } else { ATTRS } }
    fn item_def(&self) -> &'static str { if self.gloves { GLOVE_DEF } else { ITEM_DEF } }
    fn account_field(&self) -> &'static str { if self.gloves { GLOVE_ACCOUNT } else { ACCOUNT } }
    fn mine(&self, e: &Entity) -> bool {
        prop_u32(e, self.item_def()) == Some(self.def as u32)
            && prop_u32(e, self.account_field()) == Some(self.account)
    }
    fn attr_value(&self, e: &Entity, rest: &str) -> Option<FieldValue> {
        let (slot, field) = rest.split_once('.')?;
        if field != "m_iRawValue32" && field != "m_flInitialValue" { return None; }
        let def = prop_u32(e, &format!("{}{slot}.m_iAttributeDefinitionIndex", self.attrs()))?;
        let v = match def {
            6 => self.paint as f32,
            7 => self.seed as f32,
            8 => self.wear,
            _ => return None,
        };
        Some(FieldValue::Float(v))
    }
}

impl DemoRewriter for Painter {
    fn interests(&self) -> RewriteInterests {
        RewriteInterests::ENTITY_FIELDS
    }
    fn should_rewrite_entity(&mut self, _: &Context, _: EntityEvents, e: &Entity) -> bool {
        if self.gloves { e.class().name() == "CCSPlayerPawn" } else { is_weapon(e.class().name()) }
    }
    fn replace_entity_field(&mut self, _: &Context, _: EntityEvents, e: &Entity, name: &str, _v: &FieldValue) -> Option<FieldValue> {
        // Baseline da classe (index/handle 0): valores iguais a ela não são
        // enviados nas instâncias; se a baseline carrega o paint antigo do
        // dono, ela também precisa trocar (mesma regra do FragLight).
        let baseline = e.index() == 0 && e.handle() == 0;
        let out = if baseline {
            if prop_u32(e, self.item_def()) != Some(self.def as u32) { return None; }
            let cur = read_finish_at(e, self.attrs())?.0;
            if cur != self.paint && !self.old_paints.contains(&cur) { return None; }
            let rest = name.strip_prefix(self.attrs())?;
            self.attr_value(e, rest)
        } else {
            if !self.mine(e) { return None; }
            if let Some((p, _, _)) = read_finish_at(e, self.attrs()) {
                if p != self.paint { self.old_paints.insert(p); }
            }
            match name {
                "m_nFallbackPaintKit" => Some(FieldValue::Signed32(self.paint as i32)),
                "m_nFallbackSeed" => Some(FieldValue::Signed32(self.seed as i32)),
                "m_flFallbackWear" => Some(FieldValue::Float(self.wear)),
                _ => self.attr_value(e, name.strip_prefix(self.attrs())?),
            }
        };
        if out.is_some() {
            self.changed += 1;
            if baseline { self.baseline_changed += 1; }
        }
        out
    }
    fn add_entity_fields(&mut self, _: &Context, _: EntityEvents, e: &Entity) -> Vec<(String, FieldValue)> {
        if e.index() == 0 && e.handle() == 0 { return Vec::new(); }
        if !self.mine(e) { return Vec::new(); }
        if let Some((p, _, _)) = read_finish_at(e, self.attrs()) {
            if p != self.paint { self.old_paints.insert(p); }
        }
        let mut out = finish_fields_at(e, self.attrs(), self.paint, self.seed, self.wear);
        if !self.gloves {
            for (name, v) in [
                ("m_nFallbackPaintKit", FieldValue::Signed32(self.paint as i32)),
                ("m_nFallbackSeed", FieldValue::Signed32(self.seed as i32)),
                ("m_flFallbackWear", FieldValue::Float(self.wear)),
            ] {
                if e.get_property(name).is_ok_and(|cur| *cur != v) {
                    out.push((name.to_string(), v));
                }
            }
        }
        if !out.is_empty() {
            self.added_updates += 1;
            self.changed += out.len() as u64;
        }
        out
    }
}

/// Pré-scan do item alvo: confirma que ele existe na demo (def +
/// dono), coleta os paints antigos p/ a baseline (que é processada
/// antes das instâncias) e, p/ luva, qual modelo o jogador usa de
/// verdade — p/ o erro dizer a limitação em vez de "nenhum campo".
#[derive(Default)]
struct TargetScan {
    def: u16,
    account: u32,
    gloves: bool,
    found: bool,
    old_paints: HashSet<u32>,
    current_glove_defs: HashSet<u32>,
}
impl Observer for TargetScan {
    fn interests(&self) -> Interests { Interests::TICK_END | Interests::ENTITY_STATE }
    fn on_tick_end(&mut self, ctx: &Context) -> ObserverResult {
        if ctx.tick() % 16 != 0 { return Ok(()); }
        for e in ctx.entities().iter() {
            if self.gloves {
                if e.class().name() != "CCSPlayerPawn" { continue; }
                if prop_u32(e, GLOVE_ACCOUNT) != Some(self.account) { continue; }
                if let Some(d) = prop_u32(e, GLOVE_DEF) {
                    if d != 0 { self.current_glove_defs.insert(d); }
                    if d == self.def as u32 {
                        self.found = true;
                        if let Some((p, _, _)) = read_finish_at(e, GLOVE_ATTRS) {
                            self.old_paints.insert(p);
                        }
                    }
                }
            } else {
                if !is_weapon(e.class().name()) { continue; }
                if prop_u32(e, ITEM_DEF) != Some(self.def as u32) { continue; }
                if prop_u32(e, ACCOUNT) != Some(self.account) { continue; }
                self.found = true;
                if let Some((p, _, _)) = read_finish(e) {
                    self.old_paints.insert(p);
                }
            }
        }
        Ok(())
    }
}

fn rewrite(input: String, output: String, def: u16, account: u32, paint: u32, seed: u32, wear: f32) -> Result<String, String> {
    big_stack(move || {
        let gloves = def >= 4000;
        // passo 1: pré-scan (existência + paints antigos p/ baseline)
        let scan = {
            let file = File::open(&input).map_err(|e| e.to_string())?;
            let mut parser = Parser::from_reader(BufReader::new(file)).map_err(|e| e.to_string())?;
            let t = parser.register_observer::<TargetScan>();
            { let mut t = t.borrow_mut(); t.def = def; t.account = account; t.gloves = gloves; }
            parser.run_to_end().map_err(|e| e.to_string())?;
            let x = std::mem::take(&mut *t.borrow_mut()); x
        };
        if !scan.found {
            if gloves {
                let atual = if scan.current_glove_defs.is_empty() {
                    "o jogador não usa luva nesta demo".to_string()
                } else {
                    format!("a luva dele nesta demo é def {:?}", scan.current_glove_defs)
                };
                return Err(format!(
                    "luva def {def} não encontrada nesta demo ({atual}); a troca de luva só muda o finish do mesmo modelo — escolha esse modelo no slot de luva"));
            }
            return Err(format!(
                "arma def {def} do jogador não encontrada nesta demo; a troca só muda o finish de arma que ele usa na partida"));
        }
        let inp = BufReader::new(File::open(&input).map_err(|e| e.to_string())?);
        let out = BufWriter::new(File::create(&output).map_err(|e| e.to_string())?);
        let mut writer = DemoWriter::from_reader(inp, out).map_err(|e| e.to_string())?;
        let p = writer.register_rewriter::<Painter>();
        {
            let mut p = p.borrow_mut();
            p.def = def; p.account = account; p.paint = paint; p.seed = seed; p.wear = wear;
            p.gloves = gloves;
            p.old_paints = scan.old_paints;
        }
        writer.run().map_err(|e| e.to_string())?;
        let p = p.borrow();
        if p.changed == 0 {
            return Err(format!(
                "item def {def} existe na demo, mas nenhum campo de finish pôde ser trocado (old_paints={:?})", p.old_paints));
        }
        Ok(format!(
            "changed_fields={} baseline_fields={} added_updates={} old_paints={:?} -> paint={paint} seed={seed} wear={wear}",
            p.changed, p.baseline_changed, p.added_updates, p.old_paints))
    })
}

// --- decorate: stickers + charm (v0.41.0) ---
//
// Stickers e charm são atributos econ na MESMA lista dinâmica do
// paint (m_NetworkedDynamicAttributes). Mapa provado em parse na
// demo de referência (trocar/adicionar sticker, trocar charm,
// adicionar charm, com isolamento dos outros jogadores):
//   sticker slot 0-4: id 113/117/121/125/129 (bits-int),
//     wear 114/118/122/126/130, rotação 116/120/124/128/132,
//     offset x/y 278/279 .. 286/287 (floats)
//   charm: id 299 (bits-int), posição 300/301/302 (float
//     absoluto por arma), pattern 306 (bits-int)
// Atributos desconhecidos (290-294, 314, 317 etc.) NUNCA são
// tocados: a whitelist abaixo é a única porta de escrita.
// Baseline da classe fica intacta (como na prova): o add força
// os campos nas instâncias do dono.

/// Codificação esperada do atributo: Some(true) = bits-int,
/// Some(false) = float, None = fora da whitelist (recusar).
fn decor_attr_kind(attr: u16) -> Option<bool> {
    match attr {
        113 | 117 | 121 | 125 | 129 | 299 | 306 => Some(true),
        114 | 118 | 122 | 126 | 130 | 116 | 120 | 124 | 128 | 132 => Some(false),
        278..=287 | 300 | 301 | 302 => Some(false),
        _ => None,
    }
}

/// "113=i75,114=f0.12,299=i7" -> [(113, bits(75)), (114, 0.12), ...]
fn parse_decor_spec(spec: &str) -> Result<Vec<(u16, f32)>, String> {
    let mut out: Vec<(u16, f32)> = Vec::new();
    for part in spec.split(',').filter(|p| !p.trim().is_empty()) {
        let (attr_s, val_s) = part.split_once('=')
            .ok_or_else(|| format!("spec inválida: {part:?} (esperado attr=i<id> ou attr=f<float>)"))?;
        let attr: u16 = attr_s.trim().parse()
            .map_err(|_| format!("atributo inválido na spec: {attr_s:?}"))?;
        let bits_int = decor_attr_kind(attr)
            .ok_or_else(|| format!("atributo {attr} fora da whitelist de stickers/charm; recusando"))?;
        if out.iter().any(|(a, _)| *a == attr) {
            return Err(format!("atributo {attr} duplicado na spec"));
        }
        let v = if let Some(id_s) = val_s.strip_prefix('i') {
            if !bits_int {
                return Err(format!("atributo {attr} é float; use f<valor>, não i<id>"));
            }
            let id: u32 = id_s.trim().parse()
                .map_err(|_| format!("id inválido na spec: {val_s:?}"))?;
            f32::from_bits(id)
        } else if let Some(f_s) = val_s.strip_prefix('f') {
            if bits_int {
                return Err(format!("atributo {attr} é id (bits-int); use i<id>, não f<valor>"));
            }
            f_s.trim().parse::<f32>()
                .map_err(|_| format!("float inválido na spec: {val_s:?}"))?
        } else {
            return Err(format!("valor sem prefixo i/f na spec: {val_s:?}"));
        };
        out.push((attr, v));
    }
    if out.is_empty() {
        return Err("spec vazia: nenhum atributo de sticker/charm".into());
    }
    Ok(out)
}

#[derive(Default)]
struct Decorator {
    def: u16,
    account: u32,
    plan: Vec<(u16, f32)>,
    changed: u64,
    added_updates: u64,
    charm_applied_updates: u64,
    charm_skipped_updates: u64,
}

impl Decorator {
    fn mine(&self, e: &Entity) -> bool {
        prop_u32(e, ITEM_DEF) == Some(self.def as u32)
            && prop_u32(e, ACCOUNT) == Some(self.account)
    }
    fn has_attr(e: &Entity, attr: u32) -> bool {
        let count = prop_u32(e, ATTRS.trim_end_matches('.')).unwrap_or(0);
        (0..count).any(|i| {
            prop_u32(e, &format!("{ATTRS}{i:04}.m_iAttributeDefinitionIndex")) == Some(attr)
        })
    }
    /// Plano efetivo p/ esta instância. Charm sem posição no plano
    /// (300/301/302 ausentes) só entra se a arma JÁ tem charm na
    /// demo (troca mantendo a posição dela); sem charm e sem
    /// posição conhecida, 299/306 são pulados — nunca inventar
    /// posição. Stickers seguem normalmente.
    fn effective_plan(&self, e: &Entity) -> Vec<(u16, f32)> {
        let wants_charm = self.plan.iter().any(|(a, _)| *a == 299);
        if !wants_charm {
            return self.plan.clone();
        }
        if Self::has_attr(e, 299) {
            // Troca: mantém a posição que já está na demo.
            return self.plan.iter().copied()
                .filter(|(a, _)| !matches!(a, 300 | 301 | 302)).collect();
        }
        let has_position = self.plan.iter().any(|(a, _)| matches!(a, 300 | 301 | 302));
        if !has_position {
            return self.plan.iter().copied()
                .filter(|(a, _)| !matches!(a, 299 | 306)).collect();
        }
        self.plan.clone()
    }
}

impl DemoRewriter for Decorator {
    fn interests(&self) -> RewriteInterests {
        RewriteInterests::ENTITY_FIELDS
    }
    fn should_rewrite_entity(&mut self, _: &Context, _: EntityEvents, e: &Entity) -> bool {
        is_weapon(e.class().name())
    }
    fn replace_entity_field(&mut self, _: &Context, _: EntityEvents, e: &Entity, name: &str, _v: &FieldValue) -> Option<FieldValue> {
        if e.index() == 0 && e.handle() == 0 { return None; } // baseline intacta
        if !self.mine(e) { return None; }
        let rest = name.strip_prefix(ATTRS)?;
        let (slot, field) = rest.split_once('.')?;
        if field != "m_iRawValue32" && field != "m_flInitialValue" { return None; }
        let adef = prop_u32(e, &format!("{ATTRS}{slot}.m_iAttributeDefinitionIndex"))?;
        let plan = self.effective_plan(e);
        let v = plan.iter().find(|(a, _)| *a as u32 == adef).map(|(_, v)| *v)?;
        self.changed += 1;
        Some(FieldValue::Float(v))
    }
    fn add_entity_fields(&mut self, _: &Context, _: EntityEvents, e: &Entity) -> Vec<(String, FieldValue)> {
        if e.index() == 0 && e.handle() == 0 { return Vec::new(); }
        if !self.mine(e) { return Vec::new(); }
        let plan = self.effective_plan(e);
        if self.plan.iter().any(|(a, _)| *a == 299) {
            if plan.iter().any(|(a, _)| *a == 299) {
                self.charm_applied_updates += 1;
            } else {
                self.charm_skipped_updates += 1;
            }
        }
        let out = attr_fields_at(e, ATTRS, &plan);
        if !out.is_empty() {
            self.added_updates += 1;
            self.changed += out.len() as u64;
        }
        out
    }
}

fn decorate(input: String, output: String, def: u16, account: u32, spec: String) -> Result<String, String> {
    let plan = parse_decor_spec(&spec)?;
    big_stack(move || {
        // pré-scan: a arma do jogador existe nesta demo?
        let scan = {
            let file = File::open(&input).map_err(|e| e.to_string())?;
            let mut parser = Parser::from_reader(BufReader::new(file)).map_err(|e| e.to_string())?;
            let t = parser.register_observer::<TargetScan>();
            { let mut t = t.borrow_mut(); t.def = def; t.account = account; t.gloves = false; }
            parser.run_to_end().map_err(|e| e.to_string())?;
            let x = std::mem::take(&mut *t.borrow_mut()); x
        };
        if !scan.found {
            return Err(format!(
                "arma def {def} do jogador não encontrada nesta demo; stickers/charm só entram em arma que ele usa na partida"));
        }
        let inp = BufReader::new(File::open(&input).map_err(|e| e.to_string())?);
        let out = BufWriter::new(File::create(&output).map_err(|e| e.to_string())?);
        let mut writer = DemoWriter::from_reader(inp, out).map_err(|e| e.to_string())?;
        let p = writer.register_rewriter::<Decorator>();
        {
            let mut p = p.borrow_mut();
            p.def = def; p.account = account; p.plan = plan.clone();
        }
        writer.run().map_err(|e| e.to_string())?;
        let p = p.borrow();
        if p.changed == 0 && p.charm_skipped_updates > 0 {
            return Err(format!(
                "charm não aplicado: a arma def {def} não tem charm nesta demo e nenhuma posição padrão conhecida foi informada (stickers, se havia, já estavam como pedidos)"));
        }
        let attrs: Vec<String> = plan.iter().map(|(a, _)| a.to_string()).collect();
        Ok(format!(
            "changed_fields={} added_updates={} charm_applied_updates={} charm_skipped_updates={} attrs={}",
            p.changed, p.added_updates, p.charm_applied_updates, p.charm_skipped_updates,
            attrs.join(",")))
    })
}

#[cfg(test)]
mod decor_tests {
    use super::*;

    #[test]
    fn spec_bits_int_vs_float() {
        let plan = parse_decor_spec("113=i75,114=f0.12,299=i7,306=i12345,300=f24.5").unwrap();
        assert_eq!(plan[0], (113, f32::from_bits(75)));
        assert_eq!(plan[1], (114, 0.12));
        assert_eq!(plan[2], (299, f32::from_bits(7)));
        assert_eq!(plan[3], (306, f32::from_bits(12345)));
        assert_eq!(plan[4], (300, 24.5));
    }

    #[test]
    fn spec_recusa_fora_da_whitelist_e_codificacao_errada() {
        // attrs desconhecidos e do paint nunca entram por aqui
        for bad in ["290=i1", "291=i1", "314=i1", "317=i1", "6=f801", "113=f75",
                    "114=i3", "299=f7", "113=i75,113=i76", "", "113=75"] {
            assert!(parse_decor_spec(bad).is_err(), "devia recusar: {bad}");
        }
    }
}

#[derive(Default)]
struct Dumper {
    steamid: u64,
    def: u16,
    done: HashSet<u32>,
}
impl Observer for Dumper {
    fn interests(&self) -> Interests { Interests::TICK_END | Interests::ENTITY_STATE }
    fn on_tick_end(&mut self, ctx: &Context) -> ObserverResult {
        if ctx.tick() % 64 != 0 || self.done.len() >= 4 { return Ok(()); }
        // armas do jogador + qualquer arma do def com skin (comparação)
        let mut targets: Vec<&Entity> = Vec::new();
        if let Some(pawn) = pawn_of(ctx, self.steamid) {
            targets.extend(held_weapons(ctx, pawn).into_iter()
                .filter(|w| prop_u32(w, ITEM_DEF) == Some(self.def as u32)));
        }
        targets.extend(ctx.entities().iter().filter(|e| {
            is_weapon(e.class().name())
                && prop_u32(e, ITEM_DEF) == Some(self.def as u32)
                && read_finish(e).is_some()
        }));
        for w in targets {
            if !self.done.insert(w.handle()) { continue; }
            println!("== tick={} handle={} index={} class={} def={:?} account={:?} finish={:?}",
                ctx.tick(), w.handle(), w.index(), w.class().name(),
                prop_u32(w, ITEM_DEF), prop_u32(w, ACCOUNT), read_finish(w));
            for f in w.fields() {
                if f.name.contains("Attribute") || f.name.contains("Fallback")
                    || f.name.contains("ItemID") || f.name.contains("EntityQuality") {
                    println!("   {} = {:?}", f.name, f.value);
                }
            }
        }
        Ok(())
    }
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let die = |msg: &str| -> ! { eprintln!("{msg}"); std::process::exit(2) };
    match args.get(1).map(String::as_str) {
        Some("scan") => {
            let (path, steamid) = (args[2].clone(), args[3].parse::<u64>().unwrap_or_else(|_| die("steamid inválido")));
            let s = scan(path, steamid).unwrap_or_else(|e| die(&e));
            println!("samples={} (a cada 64 ticks)", s.samples);
            println!("-- armas seguradas pelo jogador (def class paint seed wear account amostras)");
            for ((def, class, paint, seed, wear_bits, account), n) in &s.held {
                println!("def={def} class={class} paint={} seed={seed} wear={} account={account} amostras={n}",
                    paint.map(|p| p.to_string()).unwrap_or_else(|| "none".into()),
                    f32::from_bits(*wear_bits));
            }
            println!("-- todas as armas com skin na demo (def class paint account amostras)");
            for ((def, class, paint, account), n) in &s.all_skinned {
                println!("def={def} class={class} paint={paint} account={account} amostras={n}");
            }
        }
        Some("rewrite") => {
            let (input, output) = (args[2].clone(), args[3].clone());
            let def: u16 = args[4].parse().unwrap_or_else(|_| die("def inválido"));
            let account: u32 = args[5].parse().unwrap_or_else(|_| die("account inválido"));
            let paint: u32 = args[6].parse().unwrap_or_else(|_| die("paint inválido"));
            let seed: u32 = args[7].parse().unwrap_or_else(|_| die("seed inválido"));
            let wear: f32 = args[8].parse().unwrap_or_else(|_| die("wear inválido"));
            if input == output { die("in == out: recusando sobrescrever a original"); }
            let msg = rewrite(input, output, def, account, paint, seed, wear)
                .unwrap_or_else(|e| die(&e));
            println!("{msg}");
        }
        Some("rewrite-knife") => {
            let (input, output) = (args[2].clone(), args[3].clone());
            if input == output { die("in == out: recusando sobrescrever a original"); }
            if let (Ok(a), Ok(b)) = (std::fs::canonicalize(&input), std::fs::canonicalize(&output)) {
                if a == b { die("in == out (mesmo arquivo): recusando sobrescrever a original"); }
            }
            let steamid: u64 = args[4].parse().unwrap_or_else(|_| die("steamid inválido"));
            let new_def: u16 = args[5].parse().unwrap_or_else(|_| die("def inválido"));
            let paint: u32 = args[6].parse().unwrap_or_else(|_| die("paint inválido"));
            let seed: u32 = args[7].parse().unwrap_or_else(|_| die("seed inválido"));
            let wear: f32 = args[8].parse().unwrap_or_else(|_| die("wear inválido"));
            let msg = knife::rewrite_knife(input, output, steamid, new_def,
                knife::Finish { paint, seed, wear }).unwrap_or_else(|e| die(&e));
            println!("{msg} -> def={new_def} paint={paint} seed={seed} wear={wear}");
        }
        Some("decorate") => {
            let (input, output) = (args[2].clone(), args[3].clone());
            let def: u16 = args[4].parse().unwrap_or_else(|_| die("def inválido"));
            let account: u32 = args[5].parse().unwrap_or_else(|_| die("account inválido"));
            let spec = args[6].clone();
            if input == output { die("in == out: recusando sobrescrever a original"); }
            let msg = decorate(input, output, def, account, spec)
                .unwrap_or_else(|e| die(&e));
            println!("{msg}");
        }
        Some("verify") => {
            let (path, steamid) = (args[2].clone(), args[3].parse::<u64>().unwrap_or_else(|_| die("steamid inválido")));
            let def: u16 = args[4].parse().unwrap_or_else(|_| die("def inválido"));
            let s = scan(path, steamid).unwrap_or_else(|e| die(&e));
            let account = (steamid - STEAM64_BASE) as u32;
            let mut found = false;
            for ((d, class, paint, seed, wear_bits, acc), n) in &s.held {
                if *d == def {
                    found = true;
                    println!("def={d} class={class} paint={} seed={seed} wear={} account={acc} (esperado {account}) amostras={n}",
                        paint.map(|p| p.to_string()).unwrap_or_else(|| "none".into()),
                        f32::from_bits(*wear_bits));
                }
            }
            if !found { die("def não encontrado nas armas do jogador"); }
        }
        Some("dump") => {
            let (path, steamid) = (args[2].clone(), args[3].parse::<u64>().unwrap_or_else(|_| die("steamid inválido")));
            let def: u16 = args[4].parse().unwrap_or_else(|_| die("def inválido"));
            big_stack(move || {
                let file = File::open(&path).map_err(|e| e.to_string())?;
                let mut parser = Parser::from_reader(BufReader::new(file)).map_err(|e| e.to_string())?;
                let d = parser.register_observer::<Dumper>();
                { let mut d = d.borrow_mut(); d.steamid = steamid; d.def = def; }
                parser.run_to_end().map_err(|e| e.to_string())?;
                Ok(())
            }).unwrap_or_else(|e: String| die(&e));
        }
        _ => die("uso: spike scan|rewrite|rewrite-knife|decorate|verify|dump ..."),
    }
}

// Troca de MODELO+finish de faca (v0.8.0): reescreve uma cópia da
// demo trocando defindex + modelo 3D (m_hModel) + subclass
// (m_nSubclassID) + finish da faca do jogador, inserindo o
// esqueleto da nova faca na string table AnimAssetData.
// Abordagem FragLight (github.com/BeanDx/FragLight, MIT,
// Copyright (c) 2026 BeanDx), lido como referência e reimplementado
// aqui; hooks do vendor patchado em vendor/source2-demo
// (ver vendor/PATCH.md). Spike validado na demo real:
// Classic 503/1478 -> Butterfly 515 Doppler 415, parse íntegro nos
// dois parsers, original intacta.

mod knife {
use source2_demo::prelude::*;
use source2_demo::proto::{c_demo_string_tables::ItemsT, CDemoStringTables};
use source2_demo::writer::*;
use std::collections::{BTreeMap, HashMap, HashSet};
use std::fs::File;
use std::io::{BufReader, BufWriter};
use std::thread;

const ATTRS: &str = "m_AttributeManager.m_Item.m_NetworkedDynamicAttributes.m_Attributes.";
const ITEM: &str = "m_AttributeManager.m_Item.";
const ITEM_DEF: &str = "m_AttributeManager.m_Item.m_iItemDefinitionIndex";
const ACCOUNT: &str = "m_AttributeManager.m_Item.m_iAccountID";
const MODEL_FIELD: &str = "CBodyComponent.m_skeletonInstance.m_modelState.m_hModel";
const SUBCLASS_FIELD: &str = "m_nSubclassID";
const ANIM_TABLE: &str = "AnimAssetData";
const HANDLE_INDEX: u32 = 0x3FFF;
const STEAM64_BASE: u64 = 76561197960265728;
const FAKE_ITEM_ID: u32 = 16384;
const ATTR_FIELDS: [&str; 5] = [
    "m_iAttributeDefinitionIndex",
    "m_iRawValue32",
    "m_flInitialValue",
    "m_nRefundableCurrency",
    "m_bSetBonus",
];
// Valor da linha de esqueleto de faca na AnimAssetData (ossos weapon,
// weapon_offset, econ) — mesmo p/ todas as facas; usado só se a tabela
// original não tiver nenhuma linha de faca p/ copiar o valor.
const KNIFE_SKELETON_VALUE: &[u8] =
    b"\x01\x00\x00\x00\x03\x00\x00\x00weapon\0weapon_offset\0econ\0\0\0\0\0\0";

// defindex -> (pasta do modelo, nome vdata). Modelo:
// weapons/models/knife/<pasta>/weapon_<pasta>.vmdl; esqueleto:
// animation/skeletons/weapons/<pasta>.vnmskel; m_nSubclassID é o
// CUtlStringToken do nome vdata. Conferido contra a demo real: hash do
// modelo bate p/ os 9 defs presentes e o subclass bate com o nome vdata
// (NÃO com o defindex como texto). Nomes vdata fora da demo são os
// codenames conhecidos do items_game (não verificados aqui).
const KNIFE_MODELS: &[(u16, &str, &str)] = &[
    (42, "knife_default_ct", "weapon_knife"),
    (59, "knife_default_t", "weapon_knife_t"),
    (500, "knife_bayonet", "weapon_bayonet"),
    (503, "knife_css", "weapon_knife_css"),
    (505, "knife_flip", "weapon_knife_flip"),
    (506, "knife_gut", "weapon_knife_gut"),
    (507, "knife_karambit", "weapon_knife_karambit"),
    (508, "knife_m9", "weapon_knife_m9_bayonet"),
    (509, "knife_tactical", "weapon_knife_tactical"),
    (512, "knife_falchion", "weapon_knife_falchion"),
    (514, "knife_bowie", "weapon_knife_survival_bowie"),
    (515, "knife_butterfly", "weapon_knife_butterfly"),
    (516, "knife_push", "weapon_knife_push"),
    (517, "knife_cord", "weapon_knife_cord"),
    (518, "knife_canis", "weapon_knife_canis"),
    (519, "knife_ursus", "weapon_knife_ursus"),
    (520, "knife_navaja", "weapon_knife_gypsy_jackknife"),
    (521, "knife_outdoor", "weapon_knife_outdoor"),
    (522, "knife_stiletto", "weapon_knife_stiletto"),
    (523, "knife_talon", "weapon_knife_widowmaker"),
    (525, "knife_skeleton", "weapon_knife_skeleton"),
    (526, "knife_kukri", "weapon_knife_kukri"),
];

fn knife_dir(def: u16) -> Option<&'static str> {
    KNIFE_MODELS.iter().find(|(d, _, _)| *d == def).map(|(_, dir, _)| *dir)
}
fn knife_model_hash(def: u16) -> Option<u64> {
    let dir = knife_dir(def)?;
    Some(murmur64b(
        format!("weapons/models/knife/{dir}/weapon_{dir}.vmdl").as_bytes(),
        0xEDABCDEF,
    ))
}
fn knife_skeleton_key(def: u16) -> Option<String> {
    Some(format!("animation/skeletons/weapons/{}.vnmskel", knife_dir(def)?))
}
/// m_nSubclassID: CUtlStringToken do nome vdata da faca (MurmurHash2).
fn subclass_token(def: u16) -> u32 {
    let vdata = KNIFE_MODELS
        .iter()
        .find(|(d, _, _)| *d == def)
        .map(|(_, _, v)| *v)
        .unwrap_or("");
    murmur2(vdata.as_bytes(), 0x31415926)
}

fn murmur2(data: &[u8], seed: u32) -> u32 {
    const M: u32 = 0x5bd1e995;
    let mut h = seed ^ data.len() as u32;
    let (chunks, tail) = data.as_chunks::<4>();
    for c in chunks {
        let mut k = u32::from_le_bytes(*c);
        k = k.wrapping_mul(M);
        k ^= k >> 24;
        h = h.wrapping_mul(M) ^ k.wrapping_mul(M);
    }
    if tail.len() >= 3 { h ^= (tail[2] as u32) << 16; }
    if tail.len() >= 2 { h ^= (tail[1] as u32) << 8; }
    if !tail.is_empty() { h ^= tail[0] as u32; h = h.wrapping_mul(M); }
    h ^= h >> 13;
    h = h.wrapping_mul(M);
    h ^ (h >> 15)
}

/// MurmurHash64B (variante 32-bit), como o Source 2 hasheia paths de recurso.
fn murmur64b(data: &[u8], seed: u64) -> u64 {
    const M: u32 = 0x5bd1e995;
    let mix = |k: u32| {
        let k = k.wrapping_mul(M);
        (k ^ (k >> 24)).wrapping_mul(M)
    };
    let rd = |i: usize| u32::from_le_bytes(data[i..i + 4].try_into().unwrap());
    let (mut h1, mut h2) = ((seed as u32) ^ (data.len() as u32), (seed >> 32) as u32);
    let (mut i, mut len) = (0, data.len());
    while len >= 8 {
        h1 = h1.wrapping_mul(M) ^ mix(rd(i));
        h2 = h2.wrapping_mul(M) ^ mix(rd(i + 4));
        i += 8;
        len -= 8;
    }
    if len >= 4 {
        h1 = h1.wrapping_mul(M) ^ mix(rd(i));
        i += 4;
        len -= 4;
    }
    if len >= 3 { h2 ^= (data[i + 2] as u32) << 16; }
    if len >= 2 { h2 ^= (data[i + 1] as u32) << 8; }
    if len >= 1 { h2 ^= data[i] as u32; h2 = h2.wrapping_mul(M); }
    h1 ^= h2 >> 18; h1 = h1.wrapping_mul(M);
    h2 ^= h1 >> 22; h2 = h2.wrapping_mul(M);
    h1 ^= h2 >> 17; h1 = h1.wrapping_mul(M);
    h2 ^= h1 >> 19; h2 = h2.wrapping_mul(M);
    ((h1 as u64) << 32) | h2 as u64
}

fn as_u32(v: &FieldValue) -> Option<u32> {
    match v {
        FieldValue::Unsigned8(x) => Some(*x as u32),
        FieldValue::Unsigned16(x) => Some(*x as u32),
        FieldValue::Unsigned32(x) => Some(*x),
        FieldValue::Unsigned64(x) => Some(*x as u32),
        FieldValue::Signed32(x) => Some(*x as u32),
        _ => None,
    }
}
fn prop_u32(e: &Entity, name: &str) -> Option<u32> {
    e.get_property(name).ok().and_then(as_u32)
}
fn prop_f32(e: &Entity, name: &str) -> Option<f32> {
    match e.get_property(name) {
        Ok(FieldValue::Float(x)) => Some(*x),
        _ => None,
    }
}
fn is_knife(class: &str) -> bool {
    class.starts_with("CKnife")
}

#[derive(Clone, Copy, Debug)]
pub struct Finish {
    pub paint: u32,
    pub seed: u32,
    pub wear: f32,
}

fn read_finish(e: &Entity) -> Option<Finish> {
    let (mut paint, mut seed, mut wear) = (None, 0.0f32, 0.0f32);
    for i in 0..32 {
        let Some(def) = prop_u32(e, &format!("{ATTRS}{i:04}.m_iAttributeDefinitionIndex"))
        else { break };
        let raw = prop_f32(e, &format!("{ATTRS}{i:04}.m_iRawValue32")).unwrap_or(0.0);
        match def {
            6 => paint = Some(raw),
            7 => seed = raw,
            8 => wear = raw,
            _ => {}
        }
    }
    paint.map(|p| Finish { paint: p as u32, seed: seed as u32, wear })
}

/// Campos de atributo p/ o item passar a ter este finish: troca os slots
/// 6/7/8 existentes que diferem e acrescenta slots novos (com o tamanho do
/// vetor) p/ os que faltam. Vazio se já está certo.
fn finish_fields(e: &Entity, f: &Finish) -> Vec<(String, FieldValue)> {
    let vector = ATTRS.trim_end_matches('.');
    let count = prop_u32(e, vector).unwrap_or(0);
    let want = [(6u16, f.paint as f32), (7, f.seed as f32), (8, f.wear)];
    let (mut out, mut have) = (Vec::new(), HashSet::new());
    for i in 0..count {
        let Some(def) = prop_u32(e, &format!("{ATTRS}{i:04}.m_iAttributeDefinitionIndex"))
        else { continue };
        let Some(&(_, v)) = want.iter().find(|(d, _)| *d as u32 == def) else { continue };
        have.insert(def as u16);
        if prop_f32(e, &format!("{ATTRS}{i:04}.m_iRawValue32")) != Some(v) {
            out.push((format!("{ATTRS}{i:04}.m_iRawValue32"), FieldValue::Float(v)));
            out.push((format!("{ATTRS}{i:04}.m_flInitialValue"), FieldValue::Float(v)));
        }
    }
    let mut n = count;
    for (def, v) in want {
        if have.contains(&def) { continue; }
        let values = [
            FieldValue::Unsigned16(def),
            FieldValue::Float(v),
            FieldValue::Float(v),
            FieldValue::Signed32(0),
            FieldValue::Boolean(false),
        ];
        for (field, value) in ATTR_FIELDS.iter().zip(values) {
            out.push((format!("{ATTRS}{n:04}.{field}"), value));
        }
        n += 1;
    }
    if n != count {
        out.push((vector.to_string(), FieldValue::Unsigned32(n)));
    }
    out
}

fn big_stack<T: Send + 'static>(
    f: impl FnOnce() -> Result<T, String> + Send + 'static,
) -> Result<T, String> {
    thread::Builder::new()
        .stack_size(512 << 20)
        .spawn(f)
        .map_err(|e| e.to_string())?
        .join()
        .map_err(|_| "demo parsing crashed".to_string())?
}

// --- scan: instâncias de faca do jogador na demo inteira ---

#[derive(Hash, PartialEq, Eq, Clone, Copy, Debug)]
enum ItemId {
    Handle(u32),
    Econ(u32, u32),
}
fn item_ids(e: &Entity) -> Vec<ItemId> {
    let mut ids = vec![ItemId::Handle(e.handle())];
    let econ = (
        prop_u32(e, &format!("{ITEM}m_iItemIDHigh")),
        prop_u32(e, &format!("{ITEM}m_iItemIDLow")),
    );
    if let (Some(h), Some(l)) = econ {
        if (h, l) != (0, 0) {
            ids.push(ItemId::Econ(h, l));
        }
    }
    ids
}

#[derive(Default)]
struct Scanner {
    steamid: u64,
    knife_ids: HashSet<ItemId>,
    held_paints: HashSet<(u16, u32)>,
    // (def, paint, seed, wear_bits, account, model, subclass) -> amostras
    held: BTreeMap<(u16, Option<u32>, u32, u32, u32, u64, u32), u64>,
    // facas de todo mundo (contexto/isolation): (def, paint, account) -> amostras
    all_knives: BTreeMap<(u16, Option<u32>, u32, u64, u32), u64>,
    anim_knife_keys: Vec<String>,
    samples: u64,
}

impl Observer for Scanner {
    fn interests(&self) -> Interests {
        Interests::TICK_END | Interests::ENTITY_STATE
    }
    fn on_tick_end(&mut self, ctx: &Context) -> ObserverResult {
        if ctx.tick() % 64 != 0 {
            return Ok(());
        }
        self.samples += 1;
        for e in ctx.entities().iter() {
            if !is_knife(e.class().name()) {
                continue;
            }
            if let Some(def) = prop_u32(e, ITEM_DEF) {
                let paint = read_finish(e).map(|f| f.paint);
                let account = prop_u32(e, ACCOUNT).unwrap_or(0);
                let model = match e.get_property(MODEL_FIELD) {
                    Ok(FieldValue::Unsigned64(m)) => *m,
                    _ => 0,
                };
                let subclass = prop_u32(e, SUBCLASS_FIELD).unwrap_or(0);
                *self.all_knives.entry((def as u16, paint, account, model, subclass)).or_default() += 1;
            }
        }
        let pawn = ctx
            .entities()
            .iter()
            .filter(|e| e.class().name() == "CCSPlayerController")
            .find(|e| {
                matches!(e.get_property("m_steamID"), Ok(FieldValue::Unsigned64(id)) if *id == self.steamid)
            })
            .and_then(|c| prop_u32(c, "m_hPlayerPawn"))
            .and_then(|h| ctx.entities().get_by_index((h & HANDLE_INDEX) as usize).ok());
        if let Some(pawn) = pawn {
            for i in 0..16 {
                let Some(h) = prop_u32(pawn, &format!("m_pWeaponServices.m_hMyWeapons.{i:04}"))
                else { break };
                let Ok(w) = ctx.entities().get_by_index((h & HANDLE_INDEX) as usize) else {
                    continue;
                };
                if !is_knife(w.class().name()) {
                    continue;
                }
                let Some(def) = prop_u32(w, ITEM_DEF) else { continue };
                for id in item_ids(w) {
                    self.knife_ids.insert(id);
                }
                let finish = read_finish(w);
                if let Some(f) = finish {
                    self.held_paints.insert((def as u16, f.paint));
                }
                let model = match w.get_property(MODEL_FIELD) {
                    Ok(FieldValue::Unsigned64(m)) => *m,
                    _ => 0,
                };
                let key = (
                    def as u16,
                    finish.map(|f| f.paint),
                    finish.map_or(0, |f| f.seed),
                    finish.map_or(0, |f| f.wear.to_bits()),
                    prop_u32(w, ACCOUNT).unwrap_or(0),
                    model,
                    prop_u32(w, SUBCLASS_FIELD).unwrap_or(0),
                );
                *self.held.entry(key).or_default() += 1;
            }
        }
        // chaves de faca da AnimAssetData (estado atual da tabela)
        if let Ok(table) = ctx.string_tables().get_by_name(ANIM_TABLE) {
            let keys: Vec<String> = table
                .iter()
                .map(|r| r.key().to_string())
                .filter(|k| k.contains("/weapons/knife_"))
                .collect();
            if keys.len() >= self.anim_knife_keys.len() {
                self.anim_knife_keys = keys;
            }
        }
        Ok(())
    }
}

fn run_scan(path: &str, steamid: u64) -> Result<Scanner, String> {
    let file = File::open(path).map_err(|e| e.to_string())?;
    let mut parser = Parser::from_reader(BufReader::new(file)).map_err(|e| e.to_string())?;
    let s = parser.register_observer::<Scanner>();
    s.borrow_mut().steamid = steamid;
    parser.run_to_end().map_err(|e| e.to_string())?;
    let out = std::mem::take(&mut *s.borrow_mut());
    Ok(out)
}

// --- rewrite ---

#[derive(Default)]
struct Painter {
    steamid: u64,
    new_def: u16,
    finish: Option<Finish>,
    knife_ids: HashSet<ItemId>,
    held_paints: HashSet<(u16, u32)>,
    /// defindex original por handle (depois da troca o estado já tem o novo)
    orig_def: HashMap<u32, u16>,
    anim_keys: HashSet<String>,
    anim_knife_value: Option<Vec<u8>>,
    anim_base: Option<i32>,
    anim_inserted: Vec<(String, Vec<u8>)>,
    changed: u64,
    added_updates: u64,
    baseline_changed: u64,
}

impl Painter {
    fn is_mine(&self, e: &Entity) -> bool {
        item_ids(e).iter().any(|id| self.knife_ids.contains(id))
            || prop_u32(e, ACCOUNT)
                .is_some_and(|a| a as u64 + STEAM64_BASE == self.steamid)
    }
    fn orig(&self, e: &Entity) -> Option<u16> {
        let cur = prop_u32(e, ITEM_DEF)? as u16;
        Some(self.orig_def.get(&e.handle()).copied().unwrap_or(cur))
    }
    fn finish_field(e: &Entity, rest: &str, f: &Finish) -> Option<FieldValue> {
        let (slot, field) = rest.split_once('.')?;
        if field != "m_iRawValue32" && field != "m_flInitialValue" {
            return None;
        }
        let def = prop_u32(e, &format!("{ATTRS}{slot}.m_iAttributeDefinitionIndex"))?;
        let v = match def {
            6 => f.paint as f32,
            7 => f.seed as f32,
            8 => f.wear,
            _ => return None,
        };
        Some(FieldValue::Float(v))
    }
}

impl DemoRewriter for Painter {
    fn interests(&self) -> RewriteInterests {
        RewriteInterests::ENTITY_FIELDS
            | RewriteInterests::STRING_TABLE_ENTRIES
            | RewriteInterests::DEMO_STRING_TABLES
    }

    fn should_rewrite_entity(&mut self, _: &Context, _: EntityEvents, e: &Entity) -> bool {
        is_knife(e.class().name())
    }

    fn rewrite_string_table_entry(
        &mut self,
        _: &Context,
        _: u32,
        table: &str,
        entry: &mut StringTableEntryUpdate,
    ) -> Result<(), ParserError> {
        if table != ANIM_TABLE {
            return Ok(());
        }
        match self.anim_base {
            None => {
                if let Some(k) = entry.key() {
                    if k.contains("/weapons/knife_") && self.anim_knife_value.is_none() {
                        self.anim_knife_value = entry.value().map(<[u8]>::to_vec);
                    }
                    self.anim_keys.insert(k.to_string());
                }
            }
            Some(base) => {
                let shift = self.anim_inserted.len() as i32;
                if shift > 0 && entry.index() >= base {
                    entry.set_index(entry.index() + shift);
                }
            }
        }
        Ok(())
    }

    fn insert_string_table_entries(
        &mut self,
        _: &Context,
        table: &str,
        next: i32,
    ) -> Vec<StringTableEntryUpdate> {
        if table != ANIM_TABLE || self.anim_base.is_some() {
            return Vec::new();
        }
        self.anim_base = Some(next);
        let value = self
            .anim_knife_value
            .clone()
            .unwrap_or_else(|| KNIFE_SKELETON_VALUE.to_vec());
        if let Some(key) = knife_skeleton_key(self.new_def) {
            if self.anim_keys.insert(key.clone()) {
                self.anim_inserted.push((key, value));
            }
        }
        self.anim_inserted
            .iter()
            .enumerate()
            .map(|(i, (k, v))| {
                StringTableEntryUpdate::new_inserted(next + i as i32, k.clone(), v.clone())
            })
            .collect()
    }

    fn rewrite_demo_string_tables(
        &mut self,
        _: &Context,
        _: u32,
        msg: &mut CDemoStringTables,
    ) -> Result<MessageRewrite, ParserError> {
        let Some(base) = self.anim_base else {
            return Ok(MessageRewrite::Keep);
        };
        if self.anim_inserted.is_empty() {
            return Ok(MessageRewrite::Keep);
        }
        let mut changed = false;
        for t in msg.tables.iter_mut().filter(|t| t.table_name() == ANIM_TABLE) {
            let have: HashSet<String> =
                t.items.iter().filter_map(|i| i.str.clone()).collect();
            let at = (base as usize).min(t.items.len());
            let rows: Vec<_> = self
                .anim_inserted
                .iter()
                .filter(|(k, _)| !have.contains(k))
                .map(|(k, v)| ItemsT { str: Some(k.clone()), data: Some(v.clone()) })
                .collect();
            if rows.is_empty() {
                continue;
            }
            t.items.splice(at..at, rows);
            changed = true;
        }
        Ok(if changed { MessageRewrite::Rewrite } else { MessageRewrite::Keep })
    }

    fn replace_entity_field(
        &mut self,
        _: &Context,
        _: EntityEvents,
        e: &Entity,
        name: &str,
        _v: &FieldValue,
    ) -> Option<FieldValue> {
        let orig = self.orig(e)?;
        let swap = (self.new_def != orig).then_some(self.new_def);
        let f = self.finish;
        if swap.is_none() && f.is_none() {
            return None;
        }
        let baseline = e.index() == 0 && e.handle() == 0;
        let mine = if baseline {
            read_finish(e).is_some_and(|c| {
                self.held_paints.contains(&(orig, c.paint))
                    || f.is_some_and(|f| f.paint == c.paint)
            })
        } else {
            self.is_mine(e)
        };
        if !mine {
            return None;
        }
        let out = if name == ITEM_DEF {
            if swap.is_some() && !baseline {
                self.orig_def.insert(e.handle(), orig);
            }
            swap.map(FieldValue::Unsigned16)
        } else if name == MODEL_FIELD {
            swap.and_then(knife_model_hash).map(FieldValue::Unsigned64)
        } else if name == SUBCLASS_FIELD {
            swap.map(|d| FieldValue::Unsigned32(subclass_token(d)))
        } else {
            Self::finish_field(e, name.strip_prefix(ATTRS)?, f.as_ref()?)
        };
        if out.is_some() {
            self.changed += 1;
            if baseline {
                self.baseline_changed += 1;
            }
        }
        out
    }

    fn add_entity_fields(
        &mut self,
        _: &Context,
        _: EntityEvents,
        e: &Entity,
    ) -> Vec<(String, FieldValue)> {
        if e.index() == 0 && e.handle() == 0 {
            return Vec::new(); // baseline: só replace
        }
        let Some(orig) = self.orig(e) else { return Vec::new() };
        if !self.is_mine(e) {
            return Vec::new();
        }
        let mut out = Vec::new();
        if self.new_def != orig {
            let mut want = vec![
                (ITEM_DEF, FieldValue::Unsigned16(self.new_def)),
                (SUBCLASS_FIELD, FieldValue::Unsigned32(subclass_token(self.new_def))),
            ];
            if let Some(h) = knife_model_hash(self.new_def) {
                want.push((MODEL_FIELD, FieldValue::Unsigned64(h)));
            }
            for (name, v) in want {
                if e.get_property(name).ok() != Some(&v) {
                    out.push((name.to_string(), v));
                }
            }
            if !out.is_empty() {
                self.orig_def.insert(e.handle(), orig);
            }
        }
        if let Some(f) = self.finish {
            let attrs = finish_fields(e, &f);
            if !attrs.is_empty() {
                // item com ID 0 é "base" p/ o cliente: ignora o paint.
                // Dá ID fake, dono e qualidade ★ (3), como plugins de skin.
                let id = (
                    prop_u32(e, &format!("{ITEM}m_iItemIDHigh")),
                    prop_u32(e, &format!("{ITEM}m_iItemIDLow")),
                );
                if matches!(id, (Some(0) | None, Some(0) | None)) {
                    out.push((format!("{ITEM}m_iItemIDHigh"), FieldValue::Unsigned32(0)));
                    out.push((
                        format!("{ITEM}m_iItemIDLow"),
                        FieldValue::Unsigned32(FAKE_ITEM_ID),
                    ));
                    out.push((
                        format!("{ITEM}m_iAccountID"),
                        FieldValue::Unsigned32((self.steamid - STEAM64_BASE) as u32),
                    ));
                }
                if prop_u32(e, &format!("{ITEM}m_iEntityQuality")) != Some(3) {
                    out.push((
                        format!("{ITEM}m_iEntityQuality"),
                        FieldValue::Signed32(3),
                    ));
                }
            }
            out.extend(attrs);
            for (name, v) in [
                ("m_nFallbackPaintKit", FieldValue::Signed32(f.paint as i32)),
                ("m_nFallbackSeed", FieldValue::Signed32(f.seed as i32)),
                ("m_flFallbackWear", FieldValue::Float(f.wear)),
            ] {
                if e.get_property(name).is_ok_and(|cur| *cur != v) {
                    out.push((name.to_string(), v));
                }
            }
        }
        if !out.is_empty() {
            self.added_updates += 1;
            self.changed += out.len() as u64;
        }
        out
    }
}

pub fn rewrite_knife(
    input: String,
    output: String,
    steamid: u64,
    new_def: u16,
    finish: Finish,
) -> Result<String, String> {
    big_stack(move || {
        // passo 1: instâncias de faca do jogador na demo inteira (a primeira,
        // criada no load, é quem faz o jogo carregar o modelo novo)
        let scan = run_scan(&input, steamid)?;
        if scan.knife_ids.is_empty() {
            return Err("nenhuma faca do jogador encontrada no scan".into());
        }
        let inp = BufReader::new(File::open(&input).map_err(|e| e.to_string())?);
        let out = BufWriter::new(File::create(&output).map_err(|e| e.to_string())?);
        let mut writer = DemoWriter::from_reader(inp, out).map_err(|e| e.to_string())?;
        let p = writer.register_rewriter::<Painter>();
        {
            let mut p = p.borrow_mut();
            p.steamid = steamid;
            p.new_def = new_def;
            p.finish = Some(finish);
            p.knife_ids = scan.knife_ids;
            p.held_paints = scan.held_paints;
        }
        writer.run().map_err(|e| e.to_string())?;
        let p = p.borrow();
        Ok(format!(
            "changed_fields={} baseline_fields={} added_updates={} anim_inserted={:?} anim_base={:?}",
            p.changed,
            p.baseline_changed,
            p.added_updates,
            p.anim_inserted.iter().map(|(k, _)| k.clone()).collect::<Vec<_>>(),
            p.anim_base
        ))
    })
}

}
