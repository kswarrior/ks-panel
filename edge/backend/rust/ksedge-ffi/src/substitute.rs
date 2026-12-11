use std::collections::HashMap;

fn find_sub(hay: &[u8], needle: &[u8]) -> Option<usize> {
    if needle.is_empty() {
        return Some(0);
    }
    if needle.len() > hay.len() {
        return None;
    }
    let last = hay.len() - needle.len();
    let first = needle[0];
    let mut i = 0;
    while i <= last {
        if hay[i] == first && &hay[i..i + needle.len()] == needle {
            return Some(i);
        }
        i += 1;
    }
    None
}

fn replace_all(hay: &[u8], needle: &[u8], val: &[u8]) -> Vec<u8> {
    let Some(mut at) = find_sub(hay, needle) else {
        return hay.to_vec();
    };
    let mut out = Vec::with_capacity(hay.len() + val.len());
    let mut from = 0;
    loop {
        out.extend_from_slice(&hay[from..at]);
        out.extend_from_slice(val);
        from = at + needle.len();
        let Some(rel) = find_sub(&hay[from..], needle) else {
            out.extend_from_slice(&hay[from..]);
            return out;
        };
        at = from + rel;
    }
}

fn simple_key(k: &[u8]) -> bool {
    !k.iter()
        .any(|b| matches!(b, b'{' | b'}' | b'$' | b'(' | b')'))
}

fn safe_value(v: &[u8]) -> bool {
    !v.iter().any(|b| matches!(b, b'{' | b'$' | b'('))
}

fn fast<'a>(v: &[u8], entries: &[(&'a [u8], &'a [u8])]) -> Option<Vec<u8>> {
    if entries.is_empty()
        || !entries
            .iter()
            .all(|(k, val)| simple_key(k) && safe_value(val))
    {
        return None;
    }
    let mut map: HashMap<&[u8], &[u8]> = HashMap::with_capacity(entries.len());
    for &(k, val) in entries {
        map.insert(k, val);
    }
    let mut out = Vec::with_capacity(v.len());
    let mut i = 0usize;
    while i < v.len() {
        if v[i] == b'{' && v.get(i + 1) == Some(&b'{') {
            if let Some(rel) = v[i + 2..].iter().position(|&b| b == b'}') {
                let close = i + 2 + rel;
                if v.get(close + 1) == Some(&b'}') {
                    if let Some(val) = map.get(&v[i + 2..close]) {
                        out.extend_from_slice(val);
                        i = close + 2;
                        continue;
                    }
                }
            }
        } else if v[i] == b'$' && v.get(i + 1) == Some(&b'{') {
            if let Some(rel) = v[i + 2..].iter().position(|&b| b == b'}') {
                let close = i + 2 + rel;
                if let Some(val) = map.get(&v[i + 2..close]) {
                    out.extend_from_slice(val);
                    i = close + 1;
                    continue;
                }
            }
        } else if v[i] == b'$' && v.get(i + 1) == Some(&b'(') {
            if let Some(rel) = v[i + 2..].iter().position(|&b| b == b')') {
                let close = i + 2 + rel;
                if let Some(val) = map.get(&v[i + 2..close]) {
                    out.extend_from_slice(val);
                    i = close + 1;
                    continue;
                }
            }
        }
        out.push(v[i]);
        i += 1;
    }
    Some(out)
}

fn sequential(v: &[u8], entries: &[(&[u8], &[u8])]) -> Vec<u8> {
    let mut cur = v.to_vec();
    for &(k, val) in entries {
        for (open, close) in [
            (&b"{{"[..], &b"}}"[..]),
            (&b"${"[..], &b"}"[..]),
            (&b"$("[..], &b")"[..]),
        ] {
            if find_sub(&cur, open).is_none() {
                continue;
            }
            let mut needle = Vec::with_capacity(open.len() + k.len() + close.len());
            needle.extend_from_slice(open);
            needle.extend_from_slice(k);
            needle.extend_from_slice(close);
            if find_sub(&cur, &needle).is_some() {
                cur = replace_all(&cur, &needle, val);
            }
        }
    }
    cur
}

pub enum ResultParts {
    Unchanged,
    Changed(Vec<u8>),
}

pub fn substitute_parts<'a>(v: &[u8], entries: &[(&'a [u8], &'a [u8])]) -> ResultParts {
    if entries.is_empty() {
        return ResultParts::Unchanged;
    }
    let out = match fast(v, entries) {
        Some(out) => out,
        None => sequential(v, entries),
    };
    if out == v {
        ResultParts::Unchanged
    } else {
        ResultParts::Changed(out)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn run(v: &str, env: &[(&str, &str)]) -> String {
        let entries: Vec<(&[u8], &[u8])> = env
            .iter()
            .map(|(k, val)| (k.as_bytes(), val.as_bytes()))
            .collect();
        match substitute_parts(v.as_bytes(), &entries) {
            ResultParts::Unchanged => v.to_string(),
            ResultParts::Changed(out) => String::from_utf8(out).unwrap(),
        }
    }

    #[test]
    fn basic() {
        let env = [("TAG", "v2"), ("IMAGE", "nginx:alpine")];
        assert_eq!(
            run("deploy {{TAG}} ${IMAGE} {{MISSING}}", &env),
            "deploy v2 nginx:alpine {{MISSING}}"
        );
        assert_eq!(run("plain", &env), "plain");
        assert_eq!(run("x", &[]), "x");
        assert_eq!(run("{{TAG}}|${TAG}|$(TAG)", &[("TAG", "v")]), "v|v|v");
    }

    #[test]
    fn fallback_is_sequential() {
        assert_eq!(run("{{{A}}}", &[("A", "x")]), "{x}");
        assert_eq!(run("{{A}}", &[("A", "{{B}}"), ("B", "done")]), "done");
    }
}
