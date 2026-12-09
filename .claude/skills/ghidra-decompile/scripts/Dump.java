// Dump the whole analysed program to plain text so agents can grep instead of launching Ghidra.
// Args: <outdir> [timeoutSecPerFunc=30]
// Writes: <outdir>/funcs/FUN_xxxxxxxx.c (decompile, resumable), functions.tsv (addr size name thunk),
//         xrefs.tsv (to_addr from_addr from_func type), strings.tsv (addr xrefFuncs text), callgraph.tsv (caller callee),
//         consts.tsv (addr u32hex f32 i32 -- every _DAT_/DAT_ address seen in decompiles)
// @category JoanQ
import ghidra.app.script.GhidraScript;
import ghidra.app.decompiler.*;
import ghidra.program.model.address.*;
import ghidra.program.model.listing.*;
import ghidra.program.model.symbol.*;
import ghidra.program.model.mem.*;
import java.io.*;
import java.nio.file.*;
import java.util.*;
import java.util.regex.*;

public class Dump extends GhidraScript {
    @Override
    public void run() throws Exception {
        String[] a = getScriptArgs();
        File out = new File(a[0]); int to = a.length > 1 ? Integer.parseInt(a[1]) : 30;
        File fd = new File(out, "funcs"); fd.mkdirs();
        FunctionManager fm = currentProgram.getFunctionManager();
        Memory mem = currentProgram.getMemory();

        try (PrintWriter w = new PrintWriter(new BufferedWriter(new FileWriter(new File(out, "functions.tsv"))));
             PrintWriter cg = new PrintWriter(new BufferedWriter(new FileWriter(new File(out, "callgraph.tsv"))))) {
            for (Function f : fm.getFunctions(true)) {
                w.println(f.getEntryPoint() + "\t" + f.getBody().getNumAddresses() + "\t" + f.getName() + "\t" + f.isThunk());
                for (Function c : f.getCalledFunctions(monitor)) cg.println(f.getEntryPoint() + "\t" + c.getEntryPoint());
            }
        }
        println("functions.tsv + callgraph.tsv done");

        try (PrintWriter w = new PrintWriter(new BufferedWriter(new FileWriter(new File(out, "xrefs.tsv"))))) {
            ReferenceManager rm = currentProgram.getReferenceManager();
            for (Address to2 : iter(rm.getReferenceDestinationIterator(currentProgram.getMemory(), true))) {
                for (Reference r : rm.getReferencesTo(to2)) {
                    Function f = fm.getFunctionContaining(r.getFromAddress());
                    w.println(to2 + "\t" + r.getFromAddress() + "\t" + (f == null ? "-" : f.getEntryPoint()) + "\t" + r.getReferenceType());
                }
            }
        }
        println("xrefs.tsv done");

        try (PrintWriter w = new PrintWriter(new BufferedWriter(new FileWriter(new File(out, "strings.tsv"))))) {
            for (Data d : currentProgram.getListing().getDefinedData(true)) {
                if (!d.hasStringValue()) continue;
                Set<String> fs = new TreeSet<>();
                for (Reference r : getReferencesTo(d.getAddress())) {
                    Function f = fm.getFunctionContaining(r.getFromAddress());
                    if (f != null) fs.add(f.getEntryPoint().toString());
                }
                String s = String.valueOf(d.getValue()).replace("\t", "\\t").replace("\n", "\\n").replace("\r", "\\r");
                w.println(d.getAddress() + "\t" + String.join(",", fs) + "\t" + s);
            }
        }
        println("strings.tsv done");

        DecompInterface di = new DecompInterface();
        di.openProgram(currentProgram);
        Pattern dat = Pattern.compile("\\b_?DAT_([0-9a-fA-F]{8})\\b");
        Set<String> consts = new TreeSet<>();
        int n = 0, fail = 0;
        for (Function f : fm.getFunctions(true)) {
            if (monitor.isCancelled()) break;
            File of = new File(fd, "FUN_" + f.getEntryPoint() + ".c");
            String c;
            if (of.exists()) { c = new String(Files.readAllBytes(of.toPath())); }
            else {
                if (f.isThunk()) { c = "// thunk " + f.getName() + " -> " + (f.getThunkedFunction(true) == null ? "?" : f.getThunkedFunction(true).getEntryPoint()) + "\n"; }
                else {
                    DecompileResults r = di.decompileFunction(f, to, monitor);
                    if (r.decompileCompleted()) c = "// " + f.getName() + " @ " + f.getEntryPoint() + "\n" + r.getDecompiledFunction().getC();
                    else { c = "// decompile failed: " + r.getErrorMessage() + "\n"; fail++; }
                }
                Files.write(of.toPath(), c.getBytes());
            }
            Matcher m = dat.matcher(c);
            while (m.find()) consts.add(m.group(1).toLowerCase());
            if (++n % 500 == 0) println("decompiled " + n + " (fail " + fail + ")");
        }
        try (PrintWriter w = new PrintWriter(new BufferedWriter(new FileWriter(new File(out, "consts.tsv"))))) {
            for (String h : consts) {
                try {
                    Address ad = currentProgram.getAddressFactory().getDefaultAddressSpace().getAddress(Long.parseLong(h, 16));
                    int v = mem.getInt(ad);
                    w.println(h + "\t" + String.format("%08x", v) + "\t" + Float.intBitsToFloat(v) + "\t" + v);
                } catch (Exception e) { /* unmapped */ }
            }
        }
        println("DUMP COMPLETE funcs=" + n + " fail=" + fail + " consts=" + consts.size());
    }
    static <T> Iterable<T> iter(Iterator<T> it) { return () -> it; }
}
