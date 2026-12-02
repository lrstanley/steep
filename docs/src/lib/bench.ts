/** What docs/scripts/bench-vhs.py writes to bench-vhs.json: VHS and reel, timed on the same tapes. */
export type BenchResult = {
    /** Mean wall time of a run, in seconds. */
    wall: number;
    wallStddev: number;
    /** Mean user and system time, of the command and the processes it waited for. */
    cpu: number;
    /** Peak PSS of the whole process tree. */
    memoryMiB: number;
    processes: number;
    /** Size of the file written. */
    bytes: number;
};

export type BenchTool = "vhs" | "reel";

export type BenchTape = {
    name: string;
    about: string;
    /** How long the tape plays, in seconds. */
    length: number;
    formats: Record<string, Record<BenchTool, BenchResult>>;
};

export type Bench = { env: Record<string, string>; runs: number; tapes: BenchTape[] };

/** reel first: it's the one the page is about. */
export const TOOLS: { id: BenchTool; label: string }[] = [
    { id: "reel", label: "reel" },
    { id: "vhs", label: "VHS" },
];

export function seconds(s: number) {
    if (s > 0 && s < 0.01) return "<0.01s";
    return `${s < 1 ? s.toFixed(2) : s.toFixed(1)}s`;
}

export function mebibytes(mib: number) {
    return mib >= 1024 ? `${(mib / 1024).toFixed(1)} GiB` : `${Math.round(mib)} MiB`;
}

export function bytes(n: number) {
    const kib = n / 1024;
    return kib >= 1024 ? `${(kib / 1024).toFixed(1)} MiB` : `${Math.round(kib)} KiB`;
}

export function capitalize(s: string) {
    return s.charAt(0).toUpperCase() + s.slice(1);
}

/** The time past the tape's own length: what each tool adds. */
export function overhead(tape: BenchTape, r: BenchResult) {
    return Math.max(0, r.wall - tape.length);
}

export const TABLE_HEADER = ["Tape", "Output", "Tool", "Time", "After the tape", "CPU", "Memory", "Size"];

/** The rows of a table of every tape, in each of formats, for the page's table and its markdown. */
export function tableRows(bench: Bench, formats: string[]) {
    return bench.tapes.flatMap((t) =>
        formats.flatMap((f) =>
            TOOLS.map(({ id, label }) => {
                const r = t.formats[f]![id];
                return [
                    `${capitalize(t.name)}, ${seconds(t.length)}`,
                    f.toUpperCase(),
                    label,
                    `${seconds(r.wall)} ± ${seconds(r.wallStddev)}`,
                    `+${seconds(overhead(t, r))}`,
                    seconds(r.cpu),
                    `${mebibytes(r.memoryMiB)}, ${r.processes} processes`,
                    bytes(r.bytes),
                ];
            }),
        ),
    );
}
