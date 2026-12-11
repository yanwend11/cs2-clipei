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
//   spike verify  <demo.dem> <steamid64> <defindex>   (imprime finishes segurados)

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
}

fn rewrite(input: String, output: String, def: u16, account: u32, paint: u32, seed: u32, wear: f32) -> Result<(u64, u64, HashSet<u32>), String> {
    big_stack(move || {
        let inp = BufReader::new(File::open(&input).map_err(|e| e.to_string())?);
        let out = BufWriter::new(File::create(&output).map_err(|e| e.to_string())?);
        let mut writer = DemoWriter::from_reader(inp, out).map_err(|e| e.to_string())?;
        let p = writer.register_rewriter::<Painter>();
        {
            let mut p = p.borrow_mut();
            p.def = def; p.account = account; p.paint = paint; p.seed = seed; p.wear = wear;
            p.gloves = def >= 4000; // defindex de luva (5027+) mora no pawn
        }
        writer.run().map_err(|e| e.to_string())?;
        let p = p.borrow();
        Ok((p.changed, p.baseline_changed, p.old_paints.clone()))
    })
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
            let (changed, baseline, old) = rewrite(input, output, def, account, paint, seed, wear)
                .unwrap_or_else(|e| die(&e));
            println!("changed_fields={changed} baseline_fields={baseline} old_paints={old:?} -> paint={paint} seed={seed} wear={wear}");
            if changed == 0 { die("nenhum campo trocado"); }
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
        _ => die("uso: spike scan|rewrite|verify|dump ..."),
    }
}
