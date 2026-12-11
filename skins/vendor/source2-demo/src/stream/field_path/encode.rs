// Field-path encoder (cs2-clipei spike): writes one op that turns `prev`
// into `next`. Common transitions use the compact ops; anything else uses
// the non-topological ops, which can adjust every component (wrapping u16
// arithmetic, exactly as FieldOp::execute applies them) and push/pop.
use crate::entity::field::FieldPath;
use crate::stream::bits::BitsWriter;
use crate::stream::field_path::{FieldOp, FieldPathCodec};
use std::io;

pub(crate) fn write_field_path(
    codec: &FieldPathCodec,
    writer: &mut impl BitsWriter,
    prev: &FieldPath,
    next: &FieldPath,
) -> io::Result<()> {
    // Work in i32: the initial path is [-1] in the engine's signed view
    // (u16::MAX here). Encoding diffs against 65535 would produce huge
    // negative increments that signed decoders (demoinfocs, the game)
    // apply literally instead of wrapping.
    let p: Vec<i32> = prev.path[..=prev.last]
        .iter()
        .map(|v| if *v == u16::MAX { -1 } else { *v as i32 })
        .collect();
    let n: Vec<i32> = next.path[..=next.last].iter().map(|v| *v as i32).collect();
    let (p, n) = (p.as_slice(), n.as_slice());
    let common = p.iter().zip(n).take_while(|(a, b)| a == b).count();

    // same depth, only the last component grows
    if p.len() == n.len() && common == p.len() - 1 && n[p.len() - 1] > p[p.len() - 1] {
        let d = n[p.len() - 1] - p[p.len() - 1];
        return match d {
            1 => codec.write_op(writer, FieldOp::PlusOne),
            2 => codec.write_op(writer, FieldOp::PlusTwo),
            3 => codec.write_op(writer, FieldOp::PlusThree),
            4 => codec.write_op(writer, FieldOp::PlusFour),
            _ => {
                codec.write_op(writer, FieldOp::PlusN)?;
                writer.write_ubit_var_fp_unchecked(d - 5)
            }
        };
    }
    // deeper: last component of prev grows by d (0 if prev is a prefix), then pushes
    if n.len() > p.len() && common >= p.len() - 1 && n[p.len() - 1] >= p[p.len() - 1] {
        codec.write_op(writer, FieldOp::PushN)?;
        writer.write_ubit_var((n.len() - p.len()) as u32)?;
        writer.write_ubit_var((n[p.len() - 1] - p[p.len() - 1]) as u32)?;
        for v in &n[p.len()..] {
            writer.write_ubit_var_fp(*v as i32)?;
        }
        return Ok(());
    }
    // shallower: pop, then last remaining component grows
    if n.len() < p.len() && common == n.len() - 1 && n[n.len() - 1] > p[n.len() - 1] {
        let d = n[n.len() - 1] - p[n.len() - 1];
        if d == 1 {
            codec.write_op(writer, FieldOp::PopNPlusOne)?;
            return writer.write_ubit_var_fp_unchecked((p.len() - n.len()) as i32);
        }
        codec.write_op(writer, FieldOp::PopNPlusN)?;
        writer.write_ubit_var_fp_unchecked((p.len() - n.len()) as i32)?;
        return writer.write_var_i32(d);
    }
    // general case
    if n.len() >= p.len() {
        codec.write_op(writer, FieldOp::PushNAndNonTopological)?;
        for i in 0..p.len() {
            let diff = n[i] - p[i];
            writer.write_bit(diff != 0)?;
            if diff != 0 {
                // execute() adds (value as u16) + 1 with wrapping
                writer.write_var_i32(diff - 1)?;
            }
        }
        writer.write_ubit_var((n.len() - p.len()) as u32)?;
        for v in &n[p.len()..] {
            writer.write_ubit_var_fp(*v as i32)?;
        }
        Ok(())
    } else {
        codec.write_op(writer, FieldOp::PopNAndNonTopographical)?;
        writer.write_ubit_var_fp_unchecked((p.len() - n.len()) as i32)?;
        for i in 0..n.len() {
            let diff = n[i] - p[i];
            writer.write_bit(diff != 0)?;
            if diff != 0 {
                writer.write_var_i32(diff)?;
            }
        }
        Ok(())
    }
}
