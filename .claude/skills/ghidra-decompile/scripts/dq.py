#!/usr/bin/env python3
"""Query the text dump made by dump.sh (no Ghidra launch). Dump dir: $JOA_DUMP or ~/ghidra-dump/joan.
  dq.py f <addr>        decompile; every _DAT_xxxx annotated with its value (u32/f32/i32)
  dq.py x <addr>        who references addr (callers/readers/writers); thunk stubs are followed
  dq.py callers <addr>  functions calling function addr (thunk-aware)   | dq.py callees <addr>
  dq.py s <regex>       strings matching regex with the functions using them
  dq.py g <regex>       grep decompiled code (file:line:text), capped by -n (default 60)
  dq.py c <addr>...     resolve data constants
Addresses: hex, with or without 0x. Function lookup accepts any address inside the function."""
import os, re, sys, bisect, functools
D = os.environ.get("JOA_DUMP", os.path.expanduser("~/ghidra-dump/joan"))
def a8(s): return "%08x" % (s if isinstance(s, int) else int(s, 16))
@functools.lru_cache(None)
def funcs():
    r = []
    for l in open(f"{D}/functions.tsv"):
        p = l.rstrip("\n").split("\t"); r.append((int(p[0], 16), int(p[1]), p[2], p[3] == "true"))
    r.sort(); return r
@functools.lru_cache(None)
def starts(): return [f[0] for f in funcs()]
def func_of(addr):
    i = bisect.bisect_right(starts(), addr) - 1
    return funcs()[i] if i >= 0 else None   # size is instruction count, not bytes: nearest preceding entry
@functools.lru_cache(None)
def consts():
    d = {}
    try:
        for l in open(f"{D}/consts.tsv"):
            p = l.rstrip("\n").split("\t"); d[p[0]] = (p[1], p[2], p[3])
    except FileNotFoundError: pass
    return d
@functools.lru_cache(None)
def thunks(): return {"%08x" % f[0] for f in funcs() if f[3]}
@functools.lru_cache(None)
def xrefs():
    d = {}
    for l in open(f"{D}/xrefs.tsv"):
        t, fr, fn, ty = l.rstrip("\n").split("\t"); d.setdefault(t, []).append((fr, fn, ty))
    return d
def show_f(addr):
    f = func_of(int(addr, 16))
    if not f: print("no function"); return
    path = f"{D}/funcs/FUN_{f[0]:08x}.c"
    c = open(path).read()
    cs = consts()
    def ann(m):
        h = m.group(1).lower(); v = cs.get(h)
        return m.group(0) + (f"/*={v[0]} f={v[1]} i={v[2]}*/" if v else "")
    print(re.sub(r"\b_?DAT_([0-9a-fA-F]{8})\b", ann, c))
def xr(addr, depth=0, seen=None):
    seen = seen or set()
    for fr, fn, ty in xrefs().get(a8(addr), []):
        f = func_of(int(fr, 16)); nm = f[2] if f else "?"
        th = fn in thunks()
        print("  " * depth + f"{fr} {ty} in {nm}@{fn}" + ("  [thunk]" if th else ""))
        if th and fn not in seen and depth < 3:
            seen.add(fn); xr(fn, depth + 1, seen)
def callers(addr):
    xr(addr)
def callees(addr):
    f = func_of(int(addr, 16)); e = "%08x" % f[0]
    for l in open(f"{D}/callgraph.tsv"):
        a, b = l.split()
        if a == e:
            g = func_of(int(b, 16)); print(b, g[2] if g else "?", "[thunk]" if b in thunks() else "")
def strs(rx):
    r = re.compile(rx, re.I)
    for l in open(f"{D}/strings.tsv"):
        p = l.rstrip("\n").split("\t", 2)
        if len(p) == 3 and r.search(p[2]): print(f"{p[0]} [{p[1]}] {p[2][:140]}")
def grep(rx, n):
    import subprocess
    out = subprocess.run(["grep", "-rnE", rx, f"{D}/funcs"], capture_output=True, text=True).stdout.splitlines()
    for l in out[:n]: print(l.replace(f"{D}/funcs/FUN_", "").replace(".c:", ":", 1)[:200])
    if len(out) > n: print(f"... {len(out)-n} more (-n N)")
def main():
    a = sys.argv[1:]
    n = 60
    if "-n" in a: i = a.index("-n"); n = int(a[i+1]); del a[i:i+2]
    if len(a) < 2: print(__doc__); return
    c, rest = a[0], a[1:]
    if c == "f": [show_f(x.replace("0x", "")) for x in rest]
    elif c == "x": [xr(int(x, 16)) for x in rest]
    elif c == "callers": [callers(int(x, 16)) for x in rest]
    elif c == "callees": [callees(x) for x in rest]
    elif c == "s": strs(" ".join(rest))
    elif c == "g": grep(" ".join(rest), n)
    elif c == "c":
        for x in rest:
            v = consts().get(a8(x)); print(a8(x), v if v else "not in consts.tsv (use ghidra m:)")
    else: print(__doc__)
main()
