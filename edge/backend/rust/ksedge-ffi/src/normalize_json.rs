fn is_go_space(c: char) -> bool {
    matches!(
        c,
        '\t' | '\n'
            | '\u{000b}'
            | '\u{000c}'
            | '\r'
            | ' '
            | '\u{0085}'
            | '\u{00a0}'
            | '\u{1680}'
            | '\u{2000}'
            ..='\u{200a}' | '\u{2028}' | '\u{2029}' | '\u{202f}' | '\u{205f}' | '\u{3000}'
    )
}

#[inline]
fn next_rune(s: &[u8], i: usize) -> (char, usize) {
    let b = s[i];
    let width = if b & 0xe0 == 0xc0 {
        2
    } else if b & 0xf0 == 0xe0 {
        3
    } else if b & 0xf8 == 0xf0 {
        4
    } else {
        return ('\u{fffd}', 1);
    };
    if i + width <= s.len() {
        if let Ok(text) = std::str::from_utf8(&s[i..i + width]) {
            if let Some(c) = text.chars().next() {
                return (c, width);
            }
        }
    }
    ('\u{fffd}', 1)
}

fn trim_space(line: &[u8]) -> &[u8] {
    let mut start = 0usize;
    while start < line.len() {
        let b = line[start];
        if b < 0x80 {
            if !matches!(b, b' ' | b'\t' | b'\n' | 0x0b | 0x0c | b'\r') {
                break;
            }
            start += 1;
        } else {
            let (c, w) = next_rune(line, start);
            if !is_go_space(c) {
                break;
            }
            start += w;
        }
    }
    let mut end = line.len();
    while end > start {
        let b = line[end - 1];
        if b < 0x80 {
            if !matches!(b, b' ' | b'\t' | b'\n' | 0x0b | 0x0c | b'\r') {
                break;
            }
            end -= 1;
            continue;
        }
        let mut st = end - 1;
        while st > start && (line[st] & 0xc0) == 0x80 && end - st < 4 {
            st -= 1;
        }
        if let Ok(text) = std::str::from_utf8(&line[st..end]) {
            if let Some(c) = text.chars().next() {
                if is_go_space(c) {
                    end = st;
                    continue;
                }
            }
        }
        break;
    }
    &line[start..end]
}

#[inline]
fn skip_ws(s: &[u8], mut i: usize) -> usize {
    while i < s.len() && matches!(s[i], b' ' | b'\t' | b'\n' | b'\r') {
        i += 1;
    }
    i
}

fn scan_string(s: &[u8], mut i: usize) -> Option<usize> {
    i += 1;
    while i < s.len() {
        match s[i] {
            b'"' => return Some(i + 1),
            b'\\' => {
                i += 1;
                if i >= s.len() {
                    return None;
                }
                match s[i] {
                    b'"' | b'\\' | b'/' | b'b' | b'f' | b'n' | b'r' | b't' => i += 1,
                    b'u' => {
                        if i + 4 >= s.len() {
                            return None;
                        }
                        for j in 1..=4 {
                            if !s[i + j].is_ascii_hexdigit() {
                                return None;
                            }
                        }
                        i += 5;
                    }
                    _ => return None,
                }
            }
            b if b < 0x20 => return None,
            _ => i += 1,
        }
    }
    None
}

fn scan_number(s: &[u8], mut i: usize) -> Option<usize> {
    if s.get(i) == Some(&b'-') {
        i += 1;
    }
    match s.get(i) {
        Some(b'0') => i += 1,
        Some(b'1'..=b'9') => {
            i += 1;
            while s.get(i).is_some_and(|b| b.is_ascii_digit()) {
                i += 1;
            }
        }
        _ => return None,
    }
    if s.get(i) == Some(&b'.') {
        i += 1;
        if !s.get(i).is_some_and(|b| b.is_ascii_digit()) {
            return None;
        }
        while s.get(i).is_some_and(|b| b.is_ascii_digit()) {
            i += 1;
        }
    }
    if matches!(s.get(i), Some(b'e' | b'E')) {
        i += 1;
        if matches!(s.get(i), Some(b'+' | b'-')) {
            i += 1;
        }
        if !s.get(i).is_some_and(|b| b.is_ascii_digit()) {
            return None;
        }
        while s.get(i).is_some_and(|b| b.is_ascii_digit()) {
            i += 1;
        }
    }
    Some(i)
}

/// Matches Go's `json.Unmarshal` into `json.RawMessage`: syntax only, no UTF-8,
/// surrogate, or number-range checks, with a nesting limit of 10000.
fn valid_json(s: &[u8]) -> bool {
    const MAX_DEPTH: usize = 10000;
    let mut stack: Vec<u8> = Vec::new();
    let mut i = skip_ws(s, 0);

    'value: loop {
        if i >= s.len() {
            return false;
        }
        match s[i] {
            b'[' => {
                if stack.len() >= MAX_DEPTH {
                    return false;
                }
                i += 1;
                stack.push(0);
                i = skip_ws(s, i);
                if s.get(i) == Some(&b']') {
                    i += 1;
                    stack.pop();
                } else {
                    continue 'value;
                }
            }
            b'{' => {
                if stack.len() >= MAX_DEPTH {
                    return false;
                }
                i += 1;
                stack.push(1);
                i = skip_ws(s, i);
                if s.get(i) == Some(&b'}') {
                    i += 1;
                    stack.pop();
                } else {
                    if s.get(i) != Some(&b'"') {
                        return false;
                    }
                    i = match scan_string(s, i) {
                        Some(n) => skip_ws(s, n),
                        None => return false,
                    };
                    if s.get(i) != Some(&b':') {
                        return false;
                    }
                    i = skip_ws(s, i + 1);
                    continue 'value;
                }
            }
            b'"' => {
                i = match scan_string(s, i) {
                    Some(n) => n,
                    None => return false,
                }
            }
            b't' => {
                if !s[i..].starts_with(b"true") {
                    return false;
                }
                i += 4;
            }
            b'f' => {
                if !s[i..].starts_with(b"false") {
                    return false;
                }
                i += 5;
            }
            b'n' => {
                if !s[i..].starts_with(b"null") {
                    return false;
                }
                i += 4;
            }
            b'-' | b'0'..=b'9' => {
                i = match scan_number(s, i) {
                    Some(n) => n,
                    None => return false,
                }
            }
            _ => return false,
        }

        loop {
            i = skip_ws(s, i);
            let Some(&top) = stack.last() else {
                return i == s.len();
            };
            if top == 0 {
                if s.get(i) == Some(&b',') {
                    i = skip_ws(s, i + 1);
                    continue 'value;
                }
                if s.get(i) == Some(&b']') {
                    i += 1;
                    stack.pop();
                    continue;
                }
                return false;
            }
            if s.get(i) == Some(&b',') {
                i = skip_ws(s, i + 1);
                if s.get(i) != Some(&b'"') {
                    return false;
                }
                i = match scan_string(s, i) {
                    Some(n) => skip_ws(s, n),
                    None => return false,
                };
                if s.get(i) != Some(&b':') {
                    return false;
                }
                i = skip_ws(s, i + 1);
                continue 'value;
            }
            if s.get(i) == Some(&b'}') {
                i += 1;
                stack.pop();
                continue;
            }
            return false;
        }
    }
}

/// Returns the byte range of the trimmed JSON value, or None for empty/invalid.
pub fn normalize_json_bounds(s: &[u8]) -> Option<(usize, usize)> {
    let trimmed = trim_space(s);
    if trimmed.is_empty() || !valid_json(trimmed) {
        return None;
    }
    let offset = trimmed.as_ptr() as usize - s.as_ptr() as usize;
    Some((offset, trimmed.len()))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn norm(s: &str) -> String {
        match normalize_json_bounds(s.as_bytes()) {
            Some((start, len)) => s[start..start + len].to_string(),
            None => String::new(),
        }
    }

    #[test]
    fn accepts_like_go() {
        assert_eq!(norm(" {\"a\":1} \n"), "{\"a\":1}");
        assert_eq!(norm(""), "");
        assert_eq!(norm("  "), "");
        assert_eq!(norm("{\"a\":}"), "");
        assert_eq!(norm("01"), "");
        assert_eq!(norm("1e999"), "1e999");
        assert_eq!(norm("\"\\ud800\""), "\"\\ud800\"");
        assert_eq!(norm("[1,2,{\"a\":[]}]"), "[1,2,{\"a\":[]}]");
        assert_eq!(norm("{} x"), "");
        assert_eq!(norm("\u{00a0}{}"), "{}");
        assert_eq!(norm("{\"a\":\"\u{00a0}\"}"), "{\"a\":\"\u{00a0}\"}");
        assert_eq!(norm("[1,]"), "");
        assert_eq!(norm("{\"a\":1,}"), "");
        assert_eq!(norm("[1 2]"), "");
        assert_eq!(norm("true"), "true");
        assert_eq!(norm("false"), "false");
        assert_eq!(norm("null"), "null");
    }

    #[test]
    fn depth_limit() {
        let mut s = "[".repeat(10000);
        s.push_str(&"]".repeat(10000));
        assert_eq!(norm(&s), s);
        let mut s = "[".repeat(10001);
        s.push_str(&"]".repeat(10001));
        assert_eq!(norm(&s), "");
    }
}
