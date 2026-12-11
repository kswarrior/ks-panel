#[inline(always)]
fn ascii_space(b: u8) -> bool {
    b == b' ' || (b >= 0x09 && b <= 0x0d)
}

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

/// Decode one Go-style rune: valid UTF-8 becomes its scalar value, an invalid
/// byte becomes U+FFFD and consumes one byte (exactly what `for range` does).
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

/// strings.TrimSpace: Unicode whitespace from both ends.
#[inline]
fn trim_space(line: &[u8]) -> &[u8] {
    let mut start = 0usize;
    while start < line.len() {
        let b = line[start];
        if b < 0x80 {
            if !ascii_space(b) {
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
            if !ascii_space(b) {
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

fn parse_int64(field: &[u8]) -> Option<i64> {
    if field.is_empty() {
        return None;
    }
    let (neg, digits) = match field[0] {
        b'-' => (true, &field[1..]),
        b'+' => (false, &field[1..]),
        _ => (false, field),
    };
    if digits.is_empty() {
        return None;
    }
    let mut n: u64 = 0;
    let limit: u64 = if neg { 1u64 << 63 } else { (1u64 << 63) - 1 };
    for &b in digits {
        if !b.is_ascii_digit() {
            return None;
        }
        n = n.checked_mul(10)?.checked_add((b - b'0') as u64)?;
        if n > limit {
            return None;
        }
    }
    Some(if neg {
        (n as i64).wrapping_neg()
    } else {
        n as i64
    })
}

pub fn parse_tar_list_total(raw: &[u8]) -> i64 {
    let mut total: i64 = 0;
    let mut addr = 0usize;
    while addr <= raw.len() {
        let rest = &raw[addr..];
        let end = rest.iter().position(|&b| b == b'\n').unwrap_or(rest.len());
        let line = trim_space(&rest[..end]);
        addr += end + 1;

        let mut fields = 0usize;
        let mut i = 0usize;
        while i < line.len() {
            let b = line[i];
            if b < 0x80 {
                if !ascii_space(b) {
                    break;
                }
                i += 1;
            } else {
                let (c, w) = next_rune(line, i);
                if !is_go_space(c) {
                    break;
                }
                i += w;
            }
        }
        while i < line.len() {
            let start = i;
            while i < line.len() {
                let b = line[i];
                if b < 0x80 {
                    if ascii_space(b) {
                        break;
                    }
                    i += 1;
                } else {
                    let (c, w) = next_rune(line, i);
                    if is_go_space(c) {
                        break;
                    }
                    i += w;
                }
            }
            fields += 1;
            if fields == 3 {
                if let Some(size) = parse_int64(&line[start..i]) {
                    if size > 0 {
                        total = total.wrapping_add(size);
                    }
                }
                break;
            }
            while i < line.len() {
                let b = line[i];
                if b < 0x80 {
                    if !ascii_space(b) {
                        break;
                    }
                    i += 1;
                } else {
                    let (c, w) = next_rune(line, i);
                    if !is_go_space(c) {
                        break;
                    }
                    i += w;
                }
            }
        }
    }
    total
}

#[cfg(test)]
mod tests {
    use super::*;

    fn go(raw: &str) -> i64 {
        parse_tar_list_total(raw.as_bytes())
    }

    #[test]
    fn sums_third_column() {
        assert_eq!(
            go("-rw-r--r-- u/g 100 2024-01-01 a\n-rw-r--r-- u/g 200 2024-01-01 b\n"),
            300
        );
        assert_eq!(go(""), 0);
        assert_eq!(go("one two\n"), 0);
        assert_eq!(go("a b -5\n"), 0);
        assert_eq!(go("a b 5\n"), 5);
        assert_eq!(go("\u{00a0}a\u{00a0}b\u{00a0}7\u{00a0}x"), 7);
        assert_eq!(go("a b 7\r\n"), 7);
        assert_eq!(go("a b 9223372036854775808\n"), 0);
        assert_eq!(go("a b 9223372036854775807\n"), i64::MAX);
        assert_eq!(go("a b +7\n"), 7);
        assert_eq!(go("a\u{3000}b\u{3000}9\u{3000}"), 9);
    }
}
