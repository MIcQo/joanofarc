// Generic query script. Args: one or more commands:
//   d:<addr>        decompile function containing addr
//   x:<addr>        list xrefs to addr (callers/readers/writers) with containing function
//   s:<regex>       search defined strings matching regex, print addr + xref functions
//   a:<addr>:<n>    disassemble n instructions from addr
//   m:<addr>:<n>    dump n bytes at addr as hex
//   c:<addr>        decompile callees summary: list functions called by function at addr
// @category JoanQ
import ghidra.app.script.GhidraScript;
import ghidra.app.decompiler.*;
import ghidra.program.model.address.*;
import ghidra.program.model.listing.*;
import ghidra.program.model.symbol.*;
import ghidra.program.model.data.*;
import ghidra.program.model.mem.*;
import java.util.*;
import java.util.regex.*;

public class Q extends GhidraScript {
    DecompInterface di;
    Address A(String s) { return currentProgram.getAddressFactory().getDefaultAddressSpace().getAddress(Long.decode(s.startsWith("0x")||s.startsWith("0X")? s : "0x"+s)); }

    @Override
    public void run() throws Exception {
        di = new DecompInterface();
        di.openProgram(currentProgram);
        for (String arg : getScriptArgs()) {
            println("\n===== " + arg + " =====");
            try {
                String[] p = arg.split(":", 3);
                switch (p[0]) {
                    case "d": decomp(A(p[1])); break;
                    case "x": xrefs(A(p[1])); break;
                    case "s": strings(p[1]); break;
                    case "a": dis(A(p[1]), Integer.parseInt(p[2])); break;
                    case "m": mem(A(p[1]), Integer.parseInt(p[2])); break;
                    case "c": callees(A(p[1])); break;
                    default: println("unknown cmd");
                }
            } catch (Exception e) { println("ERR " + e); }
        }
    }

    void decomp(Address a) {
        Function f = getFunctionContaining(a);
        if (f == null) { f = createFunction(a, null); }
        if (f == null) { println("no function at " + a); return; }
        DecompileResults r = di.decompileFunction(f, 120, monitor);
        println("// " + f.getName() + " @ " + f.getEntryPoint());
        if (r.decompileCompleted()) println(r.getDecompiledFunction().getC());
        else println("decompile failed: " + r.getErrorMessage());
    }

    // follows thunk stubs (incremental-link jump table at 0x401000+) transparently
    void xrefs(Address a) { xrefs(a, 0); }
    void xrefs(Address a, int depth) {
        for (Reference r : getReferencesTo(a)) {
            Function f = getFunctionContaining(r.getFromAddress());
            boolean thunk = f != null && f.isThunk();
            println("  ".repeat(depth) + r.getFromAddress() + " " + r.getReferenceType() + " in " + (f == null ? "?" : f.getName() + "@" + f.getEntryPoint()));
            if (thunk && depth < 2) xrefs(f.getEntryPoint(), depth + 1);
        }
    }

    void strings(String rx) throws Exception {
        Pattern pat = Pattern.compile(rx, Pattern.CASE_INSENSITIVE);
        Listing l = currentProgram.getListing();
        DataIterator it = l.getDefinedData(true);
        while (it.hasNext()) {
            Data d = it.next();
            if (!(d.getValue() instanceof String)) continue;
            String v = (String) d.getValue();
            if (!pat.matcher(v).find()) continue;
            println(d.getAddress() + " \"" + v + "\"");
            for (Reference r : getReferencesTo(d.getAddress())) {
                Function f = getFunctionContaining(r.getFromAddress());
                println("    xref " + r.getFromAddress() + " in " + (f == null ? "?" : f.getName() + "@" + f.getEntryPoint()));
            }
        }
    }

    void dis(Address a, int n) {
        Listing l = currentProgram.getListing();
        Instruction i = l.getInstructionAt(a);
        for (int k = 0; k < n && i != null; k++) { println(i.getAddress() + "  " + i); i = i.getNext(); }
    }

    void mem(Address a, int n) throws Exception {
        byte[] b = new byte[n];
        currentProgram.getMemory().getBytes(a, b);
        StringBuilder sb = new StringBuilder();
        for (int k = 0; k < n; k++) { if (k % 16 == 0) sb.append(String.format("\n%s: ", a.add(k))); sb.append(String.format("%02x ", b[k] & 0xff)); }
        println(sb.toString());
    }

    void callees(Address a) {
        Function f = getFunctionContaining(a);
        if (f == null) return;
        for (Function c : f.getCalledFunctions(monitor)) println(c.getName() + " @ " + c.getEntryPoint());
    }
}
