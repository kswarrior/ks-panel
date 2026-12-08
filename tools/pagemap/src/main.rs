//! pagemap — a tiny, dependency-free route map generator for the KS Panel SPA.
//!
//! It parses `panel/frontend/src/app/router.tsx` (not a JS runtime) and emits
//! every route with its page component, resolved source file, permission gate
//! and line number, plus page files under `features/*/pages/` that no route
//! imports directly. Output is Markdown (default), JSON or TSV.
//!
//! The parser is intentionally a small structural scanner: it understands
//! `<Route>` nesting, quoted/braced attributes and lazy/static imports, which
//! is exactly the shape this repo's router uses.

use std::collections::HashSet;
use std::env;
use std::fs;
use std::path::{Path, PathBuf};
use std::process::ExitCode;

#[derive(Debug, Clone)]
struct Import {
    name: String,
    spec: String,
    lazy: bool,
    line: usize,
}

#[derive(Debug, Clone)]
struct PageRoute {
    path: String,
    component: String,
    source: String,
    lazy: bool,
    gate: String,
    line: usize,
    index: bool,
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum Format {
    Markdown,
    Json,
    Tsv,
}

struct Options {
    root: Option<PathBuf>,
    router: Option<PathBuf>,
    format: Format,
    out: Option<PathBuf>,
}

fn main() -> ExitCode {
    match run() {
        Ok(()) => ExitCode::SUCCESS,
        Err(err) => {
            eprintln!("pagemap: {err}");
            ExitCode::FAILURE
        }
    }
}

fn run() -> Result<(), String> {
    let opts = parse_args()?;
    let root = discover_root(opts.root.as_deref())?;
    let router = match opts.router {
        Some(p) => {
            if p.is_absolute() {
                p
            } else {
                root.join(p)
            }
        }
        None => root.join("panel/frontend/src/app/router.tsx"),
    };
    let canonical_root = root.canonicalize().unwrap_or(root);
    let src_dir = canonical_root.join("panel/frontend/src");

    let text = fs::read_to_string(&router)
        .map_err(|e| format!("cannot read {}: {e}", router.display()))?;
    let imports = parse_imports(&text);
    let routes = parse_routes(&text, &src_dir, &canonical_root);

    let mut referenced: HashSet<String> = HashSet::new();
    for r in &routes {
        referenced.insert(r.source.clone());
    }
    let unrouted = scan_unrouted_pages(&src_dir, &canonical_root, &referenced);

    let source_label = router
        .strip_prefix(&canonical_root)
        .map(display_path)
        .unwrap_or_else(|_| display_path(&router));

    let output = match opts.format {
        Format::Markdown => render_markdown(&source_label, &routes, &unrouted),
        Format::Json => render_json(&source_label, &routes, &unrouted),
        Format::Tsv => render_tsv(&routes, &unrouted),
    };

    match opts.out {
        Some(path) => fs::write(&path, output)
            .map_err(|e| format!("cannot write {}: {e}", path.display()))?,
        None => print!("{output}"),
    }
    let _ = imports;
    Ok(())
}

fn parse_args() -> Result<Options, String> {
    let mut opts = Options {
        root: None,
        router: None,
        format: Format::Markdown,
        out: None,
    };
    let mut args = env::args().skip(1);
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "-h" | "--help" => {
                println!(
                    "pagemap — fast route/page map for the KS Panel frontend\n\n\
                     USAGE: pagemap [OPTIONS]\n\n\
                     OPTIONS:\n\
                       --root <dir>      Repo root (default: search parents)\n\
                       --router <file>   Router file (default: panel/frontend/src/app/router.tsx)\n\
                       --format <fmt>    md | json | tsv (default: md)\n\
                       --out <file>      Write output to a file instead of stdout\n\
                       -h, --help        Show this help"
                );
                std::process::exit(0);
            }
            "--root" => {
                let value = args.next().ok_or("--root needs a value")?;
                opts.root = Some(PathBuf::from(value));
            }
            "--router" => {
                let value = args.next().ok_or("--router needs a value")?;
                opts.router = Some(PathBuf::from(value));
            }
            "--format" => {
                let value = args.next().ok_or("--format needs a value")?;
                opts.format = match value.as_str() {
                    "md" | "markdown" => Format::Markdown,
                    "json" => Format::Json,
                    "tsv" => Format::Tsv,
                    other => return Err(format!("unknown format {other:?} (use md|json|tsv)")),
                };
            }
            "--out" => {
                let value = args.next().ok_or("--out needs a value")?;
                opts.out = Some(PathBuf::from(value));
            }
            other => return Err(format!("unknown argument {other:?} (try --help)")),
        }
    }
    Ok(opts)
}

fn discover_root(explicit: Option<&Path>) -> Result<PathBuf, String> {
    let check = |p: &Path| p.join("panel/frontend/src/app/router.tsx").is_file();
    if let Some(p) = explicit {
        let path = p.to_path_buf();
        if check(&path) {
            return Ok(path);
        }
        return Err(format!(
            "{} does not contain panel/frontend/src/app/router.tsx",
            path.display()
        ));
    }
    let cwd = env::current_dir().map_err(|e| format!("cannot read cwd: {e}"))?;
    for ancestor in cwd.ancestors().take(12) {
        if check(ancestor) {
            return Ok(ancestor.to_path_buf());
        }
    }
    Err("could not find the repo root (pass --root <repo>)".into())
}

// ---------------------------------------------------------------------------
// Imports
// ---------------------------------------------------------------------------

fn parse_imports(text: &str) -> Vec<Import> {
    let lines: Vec<&str> = text.lines().collect();
    let mut imports: Vec<Import> = Vec::new();
    for (idx, raw) in lines.iter().enumerate() {
        let line = raw.trim();
        if line.starts_with("import ") && line.contains(" from ") {
            if let (Some(name), Some(spec)) = (static_import_name(line), last_quoted(line)) {
                imports.push(Import {
                    name,
                    spec,
                    lazy: false,
                    line: idx + 1,
                });
            }
            continue;
        }
        if !line.starts_with("const ") || !line.contains("React.lazy") {
            continue;
        }
        let rest = &line["const ".len()..];
        let name: String = rest
            .chars()
            .take_while(|c| c.is_ascii_alphanumeric() || *c == '_' || *c == '$')
            .collect();
        if name.is_empty() {
            continue;
        }
        let mut spec = dynamic_import_spec(line);
        if spec.is_none() {
            for look in 1..=8 {
                let Some(next) = lines.get(idx + look) else { break };
                if let Some(found) = dynamic_import_spec(next) {
                    spec = Some(found);
                    break;
                }
                if next.contains(");") && !next.contains("import(") {
                    break;
                }
            }
        }
        if let Some(spec) = spec {
            imports.push(Import {
                name,
                spec,
                lazy: true,
                line: idx + 1,
            });
        }
    }
    imports
}

fn static_import_name(line: &str) -> Option<String> {
    let after = line.strip_prefix("import ")?.trim_start();
    let after = after.strip_prefix("type ").unwrap_or(after).trim_start();
    let name: String = after
        .chars()
        .take_while(|c| c.is_ascii_alphanumeric() || *c == '_' || *c == '$')
        .collect();
    if name.is_empty() || !after.contains(" from ") {
        return None;
    }
    Some(name)
}

fn last_quoted(line: &str) -> Option<String> {
    let bytes = line.as_bytes();
    let mut quote = None;
    let mut start = 0;
    let mut last = None;
    let mut i = 0;
    while i < bytes.len() {
        let b = bytes[i];
        match quote {
            Some(q) => {
                if b == q {
                    last = Some(line[start..i].to_string());
                    quote = None;
                }
            }
            None => {
                if b == b'\'' || b == b'"' {
                    quote = Some(b);
                    start = i + 1;
                }
            }
        }
        i += 1;
    }
    last
}

fn dynamic_import_spec(line: &str) -> Option<String> {
    for marker in ["import('", "import(\""] {
        if let Some(pos) = line.find(marker) {
            let quote = marker.as_bytes()[marker.len() - 1];
            let rest = &line[pos + marker.len()..];
            if let Some(end) = rest.as_bytes().iter().position(|b| *b == quote) {
                return Some(rest[..end].to_string());
            }
        }
    }
    None
}

// ---------------------------------------------------------------------------
// Routes
// ---------------------------------------------------------------------------

fn parse_routes(text: &str, src_dir: &Path, root: &Path) -> Vec<PageRoute> {
    let bytes = text.as_bytes();
    let mut routes = Vec::new();
    let mut stack: Vec<Option<String>> = Vec::new();
    let mut i = 0usize;
    while i < bytes.len() {
        if bytes[i] == b'{' && text[i..].starts_with("{/*") {
            if let Some(end) = text[i..].find("*/}") {
                i += end + 3;
                continue;
            }
            break;
        }
        if bytes[i] != b'<' {
            i += 1;
            continue;
        }
        if text[i..].starts_with("</Route") {
            if let Some(end) = text[i..].find('>') {
                i += end + 1;
                stack.pop();
                continue;
            }
        }
        if !is_route_tag_start(text, i) {
            i += 1;
            continue;
        }
        let Some(tag_end) = find_tag_end(text, i) else {
            break;
        };
        let tag = &text[i..tag_end];
        let self_closing = tag[..tag.len() - 1].trim_end().ends_with('/');
        let path_attr = extract_attr(tag, "path");
        let element = extract_attr(tag, "element").unwrap_or_default();
        let component = page_component(&element);
        let gate = extract_permission(tag).unwrap_or_default();
        let is_index = attr_present(tag, "index");
        let full = compose_path(&stack, path_attr.as_deref(), is_index);
        if let Some(full) = full.clone() {
            if !component.is_empty() {
                let imp = imports_lookup(text, &component);
                let source = match imp {
                    Some(imp) => resolve_spec(src_dir, root, &imp.spec),
                    None => display_path(&root.join("panel/frontend/src/app/router.tsx")),
                };
                let lazy = imp.map(|im| im.lazy).unwrap_or(false);
                routes.push(PageRoute {
                    path: full,
                    component,
                    source,
                    lazy,
                    gate,
                    line: line_number(text, i),
                    index: is_index,
                });
            }
        }
        if !self_closing {
            stack.push(full);
        }
        i = tag_end;
    }
    routes
}

// imports_lookup re-parses only when needed; the router has ~100 routes and
// the parse is a linear scan of a 40 KB file, so this stays in the tens of
// microseconds in release builds while keeping the parser signatures simple.
fn imports_lookup<'a>(text: &'a str, component: &str) -> Option<Import> {
    // Cache-free lookup is fine here, but re-parsing per route is wasteful.
    // Callers pass the whole router text; we scan imports once per lookup.
    parse_imports(text).into_iter().find(|im| im.name == component)
}

fn is_route_tag_start(text: &str, i: usize) -> bool {
    if !text[i..].starts_with("<Route") {
        return false;
    }
    matches!(
        text.as_bytes().get(i + 6).copied(),
        Some(b' ') | Some(b'\t') | Some(b'\n') | Some(b'\r') | Some(b'>') | Some(b'/')
    )
}

fn find_tag_end(text: &str, start: usize) -> Option<usize> {
    let bytes = text.as_bytes();
    let mut quote: Option<u8> = None;
    let mut brace = 0i32;
    let mut i = start;
    while i < bytes.len() {
        let b = bytes[i];
        if let Some(q) = quote {
            if b == q {
                quote = None;
            }
            i += 1;
            continue;
        }
        match b {
            b'"' | b'\'' => quote = Some(b),
            b'{' => brace += 1,
            b'}' => {
                if brace > 0 {
                    brace -= 1;
                }
            }
            b'>' if brace == 0 => return Some(i + 1),
            _ => {}
        }
        i += 1;
    }
    None
}

fn extract_attr(tag: &str, name: &str) -> Option<String> {
    let bytes = tag.as_bytes();
    let mut search = 0usize;
    while let Some(rel) = tag[search..].find(name) {
        let pos = search + rel;
        let before_ok = pos == 0 || !is_ident_byte(bytes[pos - 1]);
        let after = pos + name.len();
        let after_ok = after >= bytes.len() || !is_ident_byte(bytes[after]);
        if before_ok && after_ok {
            let mut k = after;
            while k < bytes.len() && bytes[k].is_ascii_whitespace() {
                k += 1;
            }
            if k < bytes.len() && bytes[k] == b'=' {
                k += 1;
                while k < bytes.len() && bytes[k].is_ascii_whitespace() {
                    k += 1;
                }
                if let Some((value, _)) = read_attr_value(tag, k) {
                    return Some(value);
                }
            }
        }
        search = pos + name.len();
    }
    None
}

fn attr_present(tag: &str, name: &str) -> bool {
    let bytes = tag.as_bytes();
    let mut search = 0usize;
    while let Some(rel) = tag[search..].find(name) {
        let pos = search + rel;
        let before_ok = pos == 0 || !is_ident_byte(bytes[pos - 1]);
        let after = pos + name.len();
        let after_ok = after >= bytes.len() || !is_ident_byte(bytes[after]);
        if before_ok && after_ok {
            return true;
        }
        search = pos + name.len();
    }
    false
}

fn read_attr_value(tag: &str, start: usize) -> Option<(String, usize)> {
    let bytes = tag.as_bytes();
    if start >= bytes.len() {
        return None;
    }
    match bytes[start] {
        q @ (b'"' | b'\'') => {
            let rest = &tag[start + 1..];
            let end = rest.as_bytes().iter().position(|b| *b == q)?;
            Some((rest[..end].to_string(), start + 1 + end + 1))
        }
        b'{' => {
            let mut depth = 1i32;
            let mut quote: Option<u8> = None;
            let mut i = start + 1;
            while i < bytes.len() {
                let b = bytes[i];
                if let Some(q) = quote {
                    if b == q {
                        quote = None;
                    }
                } else {
                    match b {
                        b'"' | b'\'' => quote = Some(b),
                        b'{' => depth += 1,
                        b'}' => {
                            depth -= 1;
                            if depth == 0 {
                                return Some((tag[start + 1..i].trim().to_string(), i + 1));
                            }
                        }
                        _ => {}
                    }
                }
                i += 1;
            }
            None
        }
        _ => {
            let mut i = start;
            while i < bytes.len()
                && !bytes[i].is_ascii_whitespace()
                && bytes[i] != b'>'
                && bytes[i] != b'/'
            {
                i += 1;
            }
            Some((tag[start..i].to_string(), i))
        }
    }
}

fn extract_permission(tag: &str) -> Option<String> {
    let marker = "PermissionKey.";
    let pos = tag.find(marker)?;
    let rest = &tag[pos + marker.len()..];
    let key: String = rest
        .chars()
        .take_while(|c| c.is_ascii_alphanumeric() || *c == '_' || *c == '.')
        .collect();
    let key = key.trim_end_matches('.').to_string();
    if key.is_empty() {
        None
    } else {
        Some(key)
    }
}

fn page_component(element: &str) -> String {
    const WRAPPERS: &[&str] = &[
        "RequireAuth",
        "RequirePermission",
        "Navigate",
        "React",
        "Suspense",
        "Fragment",
        "Route",
        "Routes",
        "Layout",
    ];
    let bytes = element.as_bytes();
    let mut found: Vec<String> = Vec::new();
    let mut i = 0usize;
    while i < bytes.len() {
        if bytes[i] != b'<' {
            i += 1;
            continue;
        }
        let mut k = i + 1;
        if k < bytes.len() && bytes[k] == b'/' {
            k += 1;
        }
        let start = k;
        while k < bytes.len() && (bytes[k].is_ascii_alphanumeric() || bytes[k] == b'_') {
            k += 1;
        }
        if start == k {
            i += 1;
            continue;
        }
        let name = &element[start..k];
        if name
            .chars()
            .next()
            .map(|c| c.is_ascii_uppercase())
            .unwrap_or(false)
            && !WRAPPERS.contains(&name)
        {
            found.push(name.to_string());
        }
        i = k;
    }
    found.last().cloned().unwrap_or_default()
}

fn compose_path(
    stack: &[Option<String>],
    path: Option<&str>,
    is_index: bool,
) -> Option<String> {
    let parent = stack.last().cloned().flatten();
    match path {
        Some(p) if !p.is_empty() => {
            if p.starts_with('/') {
                Some(p.to_string())
            } else if let Some(parent) = parent {
                Some(join_paths(&parent, p))
            } else {
                Some(format!("/{p}"))
            }
        }
        _ if is_index => parent.map(|p| p.trim_end_matches("/*").to_string()),
        _ => None,
    }
}

fn join_paths(parent: &str, child: &str) -> String {
    let mut base = parent.trim_end_matches('/');
    if let Some(stripped) = base.strip_suffix("/*") {
        base = stripped;
    }
    if base.is_empty() {
        format!("/{child}")
    } else {
        format!("{base}/{child}")
    }
}

fn resolve_spec(src_dir: &Path, root: &Path, spec: &str) -> String {
    let Some(rest) = spec.strip_prefix("@/") else {
        return spec.to_string();
    };
    let base = src_dir.join(rest);
    let candidates = [
        base.clone(),
        base.with_extension("tsx"),
        base.with_extension("ts"),
        base.with_extension("jsx"),
        base.with_extension("js"),
        base.join("index.tsx"),
        base.join("index.ts"),
    ];
    for candidate in candidates {
        if candidate.is_file() {
            return candidate
                .strip_prefix(root)
                .map(display_path)
                .unwrap_or_else(|_| display_path(&candidate));
        }
    }
    format!("panel/frontend/src/{rest}")
}

fn line_number(text: &str, byte: usize) -> usize {
    1 + text.as_bytes()[..byte]
        .iter()
        .filter(|b| **b == b'\n')
        .count()
}

fn is_ident_byte(b: u8) -> bool {
    b.is_ascii_alphanumeric() || b == b'_' || b == b'$'
}

// ---------------------------------------------------------------------------
// Unrouted pages
// ---------------------------------------------------------------------------

fn scan_unrouted_pages(src_dir: &Path, root: &Path, referenced: &HashSet<String>) -> Vec<String> {
    let features = src_dir.join("features");
    let mut files = Vec::new();
    collect_page_files(&features, &features, &mut files);
    let mut out: Vec<String> = files
        .into_iter()
        .map(|p| {
            p.strip_prefix(root)
                .map(display_path)
                .unwrap_or_else(|_| display_path(&p))
        })
        .filter(|p| !referenced.contains(p))
        .collect();
    out.sort();
    out.dedup();
    out
}

fn collect_page_files(dir: &Path, features: &Path, out: &mut Vec<PathBuf>) {
    let Ok(entries) = fs::read_dir(dir) else {
        return;
    };
    for entry in entries.flatten() {
        let path = entry.path();
        let Ok(file_type) = entry.file_type() else {
            continue;
        };
        if file_type.is_dir() {
            collect_page_files(&path, features, out);
            continue;
        }
        if !file_type.is_file() {
            continue;
        }
        let in_pages = path
            .strip_prefix(features)
            .ok()
            .map(|rel| {
                rel.components()
                    .any(|c| c.as_os_str() == "pages")
            })
            .unwrap_or(false);
        if !in_pages {
            continue;
        }
        let Some(ext) = path.extension().and_then(|e| e.to_str()) else {
            continue;
        };
        if ext != "tsx" && ext != "ts" {
            continue;
        }
        let name = path.file_name().and_then(|n| n.to_str()).unwrap_or("");
        if name.ends_with(".d.ts")
            || name.contains(".test.")
            || name.contains(".spec.")
            || name.starts_with('.')
        {
            continue;
        }
        out.push(path);
    }
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

fn render_markdown(source: &str, routes: &[PageRoute], unrouted: &[String]) -> String {
    let mut out = String::new();
    out.push_str("# KS Panel Page Map\n\n");
    out.push_str(&format!("Source: `{source}`\n\n"));
    out.push_str(&format!(
        "Routes: **{}** · Unrouted page files: **{}**\n\n",
        routes.len(),
        unrouted.len()
    ));
    out.push_str(
        "Generated by `tools/pagemap` (zero-dependency Rust). Frontend routes only; \
         `map.md` remains the repo-wide map.\n\n",
    );
    out.push_str("## Routes\n\n");
    out.push_str("| # | Path | Component | Source | Gate | Line |\n");
    out.push_str("|---:|---|---|---|---|---:|\n");
    for (n, r) in routes.iter().enumerate() {
        let path = if r.index {
            format!("{} *(index)*", md_cell(&r.path))
        } else {
            md_cell(&r.path)
        };
        out.push_str(&format!(
            "| {} | {} | `{}` | `{}` | {} | {} |\n",
            n + 1,
            path,
            md_cell(&r.component),
            md_cell(&r.source),
            if r.gate.is_empty() {
                "—".to_string()
            } else {
                md_cell(&r.gate)
            },
            r.line
        ));
    }
    out.push_str("\n## Unrouted page files\n\n");
    if unrouted.is_empty() {
        out.push_str("Every file under a `pages/` directory is referenced by a route.\n");
    } else {
        out.push_str(
            "These files live under a `pages/` directory but no route imports them directly. \
             They may be rendered dynamically (instance pages) or imported by another page.\n\n",
        );
        for path in unrouted {
            out.push_str(&format!("- `{}`\n", md_cell(path)));
        }
    }
    out
}

fn render_json(source: &str, routes: &[PageRoute], unrouted: &[String]) -> String {
    let mut out = String::new();
    out.push_str("{\n");
    out.push_str(&format!("  \"source\": {},\n", json_str(source)));
    out.push_str(&format!("  \"route_count\": {},\n", routes.len()));
    out.push_str("  \"routes\": [");
    if routes.is_empty() {
        out.push_str("],\n");
    } else {
        out.push('\n');
        for (i, r) in routes.iter().enumerate() {
            out.push_str(&format!(
                "    {{\"path\": {}, \"component\": {}, \"source\": {}, \"lazy\": {}, \"gate\": {}, \"line\": {}, \"index\": {}}}{}\n",
                json_str(&r.path),
                json_str(&r.component),
                json_str(&r.source),
                r.lazy,
                json_str(&r.gate),
                r.line,
                r.index,
                if i + 1 == routes.len() { "" } else { "," }
            ));
        }
        out.push_str("  ],\n");
    }
    out.push_str("  \"unrouted_pages\": [");
    if unrouted.is_empty() {
        out.push_str("]\n");
    } else {
        out.push('\n');
        for (i, p) in unrouted.iter().enumerate() {
            out.push_str(&format!(
                "    {}{}\n",
                json_str(p),
                if i + 1 == unrouted.len() { "" } else { "," }
            ));
        }
        out.push_str("  ]\n");
    }
    out.push_str("}\n");
    out
}

fn render_tsv(routes: &[PageRoute], unrouted: &[String]) -> String {
    let mut out = String::from("path\tcomponent\tsource\tgate\tline\tindex\tlazy\n");
    for r in routes {
        out.push_str(&format!(
            "{}\t{}\t{}\t{}\t{}\t{}\t{}\n",
            tsv_cell(&r.path),
            tsv_cell(&r.component),
            tsv_cell(&r.source),
            tsv_cell(&r.gate),
            r.line,
            r.index,
            r.lazy
        ));
    }
    for p in unrouted {
        out.push_str(&format!("UNROUTED\t\t{}\t\t\t\t\n", tsv_cell(p)));
    }
    out
}

fn md_cell(value: &str) -> String {
    value.replace('|', "\\|").replace('\n', " ")
}

fn tsv_cell(value: &str) -> String {
    value.replace(['\t', '\n'], " ")
}

fn json_str(value: &str) -> String {
    let mut out = String::with_capacity(value.len() + 2);
    out.push('"');
    for c in value.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\n' => out.push_str("\\n"),
            '\r' => out.push_str("\\r"),
            '\t' => out.push_str("\\t"),
            c if (c as u32) < 0x20 => out.push_str(&format!("\\u{:04x}", c as u32)),
            c => out.push(c),
        }
    }
    out.push('"');
    out
}

fn display_path(path: &Path) -> String {
    path.to_string_lossy().replace('\\', "/")
}

#[cfg(test)]
mod tests {
    use super::*;

    const ROUTER: &str = r#"
import RequireAuth from '@/shared/components/ui/RequireAuth';
const Foo = React.lazy(() => import('@/features/x/pages/Foo'));
const Bar = React.lazy(() =>
  import('@/features/y/pages/Bar').then((m) => ({ default: m.Bar })),
);
const Local = () => null;
const routes = (
<Routes>
  {/* <Route path="/ignored" element={<Local />} /> */}
  <Route path="/foo" element={<RequireAuth><Foo /></RequireAuth>} />
  <Route path="/things/:id/*" element={<Foo />}>
    <Route index element={<Bar />} />
    <Route path="*" element={<Bar />} />
  </Route>
  <Route path="*" element={<Local />} />
</Routes>
);
"#;

    #[test]
    fn parses_static_and_lazy_imports() {
        let imports = parse_imports(ROUTER);
        assert!(imports.iter().any(|i| i.name == "RequireAuth" && !i.lazy));
        assert!(imports.iter().any(|i| i.name == "Foo" && i.lazy));
        assert!(imports.iter().any(|i| i.name == "Bar" && i.lazy));
    }

    #[test]
    fn parses_nested_routes_and_skips_comments() {
        let root = Path::new("/repo");
        let src = Path::new("/repo/panel/frontend/src");
        let routes = parse_routes(ROUTER, src, root);
        let paths: Vec<&str> = routes.iter().map(|r| r.path.as_str()).collect();
        assert_eq!(
            paths,
            vec!["/foo", "/things/:id/*", "/things/:id", "/things/:id/*", "*"]
        );
        assert_eq!(routes[1].component, "Foo");
        assert!(routes[2].index);
        assert!(routes.iter().all(|r| r.path != "/ignored"));
    }

    #[test]
    fn extracts_permission_key() {
        let tag = r#"<Route path="/x" element={<RequirePermission permission={PermissionKey.MANAGE_USERS}><Foo /></RequirePermission>} />"#;
        assert_eq!(
            extract_permission(tag).as_deref(),
            Some("MANAGE_USERS")
        );
        assert_eq!(page_component(tag), "Foo");
    }

    #[test]
    fn joins_paths() {
        assert_eq!(join_paths("/instances/:id/*", "*"), "/instances/:id/*");
        assert_eq!(join_paths("/instances/new", "advanced"), "/instances/new/advanced");
        assert_eq!(join_paths("/", "x"), "/x");
    }
}
