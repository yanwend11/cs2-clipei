# source2-demo vendorizado com patch (spike cs2-clipei)

- Base: `source2-demo` 0.6.2 do crates.io (Rupas1k/source2-demo),
  licença MIT OR Apache-2.0 — `LICENSE-MIT` e `LICENSE-APACHE` mantidos
  dentro de `source2-demo/`. Arquivos normalizados p/ LF (o crate vem CRLF).
- Patch: hooks `add_entity_fields`, `insert_string_table_entries` e
  `StringTableEntryUpdate::new_inserted/set_index`, rebaseados p/ 0.6.2 a
  partir do diff salvo em
  `spike-skins/evidence/fraglight-vendor-patch-vs-0.5.10.patch`, originário
  do vendor do FragLight (github.com/BeanDx/FragLight, MIT,
  Copyright (c) 2026 BeanDx). Nenhum arquivo do clone do FragLight foi
  copiado ou executado; só leitura de texto como referência.
- `src/stream/field_path/encode.rs` não constava do diff salvo ("Only in
  .../encode.rs"): foi reimplementado aqui (ops compactos p/ transições
  comuns + ops não-topológicos p/ o caso geral, em domínio i32 — ver
  RESULT.md §5).
- Diff completo contra o 0.6.2 pristine: `source2-demo-0.6.2-cs2clipei.patch`
  (8 arquivos: 7 alterados + encode.rs novo; ~421 linhas adicionadas).
- Scripts que aplicaram o patch: `../apply_patch.py`, `../apply_entity.py`.
