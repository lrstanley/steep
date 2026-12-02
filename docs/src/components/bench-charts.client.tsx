"use client";

import { createContext, type CSSProperties, type ReactNode, useContext, useRef, useState } from "react";
import { type Bench, type BenchResult, type BenchTape, bytes, capitalize, mebibytes, overhead, seconds, TABLE_HEADER, tableRows, TOOLS } from "../lib/bench";

/** What a bar's hover and focus show: the value first, then what it is. */
type TipText = { value: string; label: string; detail?: string };

/** Shows a bar's tooltip at a point on the page, or hides it with null. */
const ShowTip = createContext<(tip: TipText | null, x?: number, y?: number) => void>(() => {});

/** The ticks of an axis from 0 past max, at a round step. */
function ticks(max: number) {
    const step = [1, 2, 5, 10, 20, 50, 100].find((s) => max / s <= 4) ?? 100;
    return Array.from({ length: Math.ceil(max / step) + 1 }, (_, i) => i * step);
}

/** How many times larger a is than b, as "28×". */
function times(a: number, b: number) {
    const x = a / b;
    return `${x < 10 ? x.toFixed(1) : Math.round(x)}×`;
}

export function BenchChartsClient({ bench }: { bench: Bench }) {
    const formats = Object.keys(bench.tapes[0]!.formats);
    const [format, setFormat] = useState(formats[0]!);
    const [tip, setTip] = useState<(TipText & { x: number; y: number }) | null>(null);
    const root = useRef<HTMLDivElement>(null);
    const showTip = (text: TipText | null, x = 0, y = 0) => {
        const r = root.current?.getBoundingClientRect();
        // Centered on x, but kept inside the chart, so it can't run off a narrow screen.
        setTip(text && r ? { ...text, x: Math.min(Math.max(x - r.left, 100), r.width - 100), y: y - r.top } : null);
    };

    const longest = bench.tapes.reduce((a, b) => (b.length > a.length ? b : a));
    const reel = longest.formats[format]!.reel;
    const vhs = longest.formats[format]!.vhs;
    const measures = { tapes: bench.tapes, format };

    return (
        <ShowTip.Provider value={showTip}>
            <div ref={root} className="bench not-prose" role="group" aria-label="VHS and reel, timed on the same tapes">
                <div className="steep-toggle" role="group" aria-label="Output format">
                    {formats.map((f) => (
                        <button key={f} type="button" aria-pressed={f === format} onClick={() => setFormat(f)}>
                            {f.toUpperCase()}
                        </button>
                    ))}
                </div>

                <p className="bench-caption">
                    The {longest.name} tape, {seconds(longest.length)} long, as {format.toUpperCase()}:
                </p>
                <div className="bench-tiles">
                    <Stat label="Done after the tape ends" value={seconds(overhead(longest, reel))} vhs={seconds(overhead(longest, vhs))} />
                    <Stat label="CPU time" value={seconds(reel.cpu)} vhs={seconds(vhs.cpu)} ratio={`${times(vhs.cpu, reel.cpu)} less`} />
                    <Stat label="Peak memory" value={mebibytes(reel.memoryMiB)} vhs={mebibytes(vhs.memoryMiB)} ratio={`${times(vhs.memoryMiB, reel.memoryMiB)} less`} />
                    <Stat label="File size" value={bytes(reel.bytes)} vhs={bytes(vhs.bytes)} ratio={`${times(vhs.bytes, reel.bytes)} smaller`} />
                </div>

                <Measure
                    {...measures}
                    title="Time to finish"
                    timeline
                    measure={(r) => r.wall}
                    display={seconds}
                    detail={(r) => `±${seconds(r.wallStddev)} over ${bench.runs} runs`}
                />
                <div className="bench-multiples">
                    <Measure {...measures} title="CPU time" measure={(r) => r.cpu} display={seconds} />
                    <Measure {...measures} title="Peak memory" measure={(r) => r.memoryMiB} display={mebibytes} detail={(r) => `${r.processes} processes`} />
                    <Measure {...measures} title="File size" measure={(r) => r.bytes} display={bytes} />
                </div>

                <details className="bench-table">
                    <summary>The numbers, as a table</summary>
                    <div className="overflow-x-auto">
                        <table>
                            <thead>
                                <tr>
                                    {TABLE_HEADER.map((h) => (
                                        <th key={h}>{h}</th>
                                    ))}
                                </tr>
                            </thead>
                            <tbody>
                                {tableRows(bench, [format]).map((row) => (
                                    <tr key={row.slice(0, 3).join()}>
                                        {row.map((cell, i) => (
                                            <td key={TABLE_HEADER[i]}>{cell}</td>
                                        ))}
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                </details>

                {tip && (
                    <div className="bench-tip" style={{ left: tip.x, top: tip.y }} role="tooltip">
                        <strong>{tip.value}</strong>
                        <span>{tip.label}</span>
                        {tip.detail && <span>{tip.detail}</span>}
                    </div>
                )}
            </div>
        </ShowTip.Provider>
    );
}

function Stat({ label, value, vhs, ratio }: { label: string; value: string; vhs: string; ratio?: string }) {
    return (
        <div className="bench-stat">
            <span className="bench-stat-label">{label}</span>
            <span className="bench-stat-value">
                <i className="bench-swatch" data-tool="reel" aria-hidden /> {value}
            </span>
            <span className="bench-stat-vs">
                <span className="whitespace-nowrap">
                    <i className="bench-swatch" data-tool="vhs" aria-hidden /> VHS {vhs}
                </span>
                {ratio && <b> · {ratio}</b>}
            </span>
        </div>
    );
}

/**
 * One measure of every tape, as a bar per tool on one axis. A timeline draws each bar as the tape playing, then the
 * time past it, on an axis with ticks.
 */
function Measure({
    title,
    tapes,
    format,
    measure,
    display,
    detail,
    timeline,
}: {
    title: string;
    tapes: BenchTape[];
    format: string;
    measure: (r: BenchResult) => number;
    display: (n: number) => string;
    detail?: (r: BenchResult) => string;
    timeline?: boolean;
}) {
    const max = Math.max(...tapes.flatMap((t) => TOOLS.map(({ id }) => measure(t.formats[format]![id]))));
    const marks = timeline ? ticks(max) : [];
    const top = marks.at(-1) ?? max;
    const style = (f: number) => ({ "--f": f }) as CSSProperties;
    return (
        <section className={timeline ? "bench-chart bench-chart-wide" : "bench-chart"}>
            <h4>{title}</h4>
            {timeline && (
                <>
                    <p className="bench-note">Both play the tape in real time. The colored end of each bar is the time after it.</p>
                    <div className="bench-legend">
                        {TOOLS.map(({ id, label }) => (
                            <span key={id}>
                                <i className="bench-swatch" data-tool={id} aria-hidden /> {label}
                            </span>
                        ))}
                        <span>
                            <i className="bench-swatch" data-tool="tape" aria-hidden /> The tape playing
                        </span>
                    </div>
                </>
            )}
            <div className="bench-plot">
                {marks.map((m) => (
                    <i key={m} className="bench-grid" style={style(m / top)} aria-hidden />
                ))}
                {tapes.map((t) => (
                    <div key={t.name} className="bench-group">
                        <div className="bench-group-title">
                            {capitalize(t.name)}
                            {timeline && (
                                <>
                                    , {seconds(t.length)}
                                    <span>: {t.about.charAt(0).toLowerCase() + t.about.slice(1)}</span>
                                </>
                            )}
                        </div>
                        {TOOLS.map(({ id, label }) => {
                            const r = t.formats[format]![id];
                            const value = display(measure(r));
                            const extra = timeline ? `+${seconds(overhead(t, r))}` : "";
                            return (
                                <Row
                                    key={id}
                                    tool={id}
                                    label={label}
                                    fraction={measure(r) / top}
                                    split={timeline ? Math.min(1, t.length / r.wall) : undefined}
                                    value={value}
                                    extra={extra}
                                    aria={[`${title}, the ${t.name} tape, ${label}: ${value}`, extra && `${extra} after the tape`, detail?.(r)].filter(Boolean).join(", ")}
                                    tip={{ value: extra ? `${value}, ${extra}` : value, label: `${label}, the ${t.name} tape`, detail: detail?.(r) }}
                                />
                            );
                        })}
                    </div>
                ))}
                {timeline && (
                    <div className="bench-axis" aria-hidden>
                        {marks.map((m) => (
                            <span key={m} style={style(m / top)}>
                                {m}s
                            </span>
                        ))}
                    </div>
                )}
            </div>
        </section>
    );
}

/** One tool's bar, as a fraction of the axis. With split, the bar's first part is the tape, in the wash. */
function Row({
    tool,
    label,
    fraction,
    split,
    value,
    extra,
    aria,
    tip,
}: {
    tool: string;
    label: string;
    fraction: number;
    split?: number;
    value: string;
    extra: string;
    aria: string;
    tip: TipText;
}) {
    const showTip = useContext(ShowTip);
    return (
        <div
            className="bench-row"
            role="img"
            tabIndex={0}
            aria-label={aria}
            onPointerMove={(e) => showTip(tip, e.clientX, e.clientY)}
            // A bar focused from the keyboard keeps its tooltip.
            onPointerLeave={(e) => document.activeElement !== e.currentTarget && showTip(null)}
            // From the keyboard, the tooltip sits above the bar.
            onFocus={(e) => {
                const b = e.currentTarget.getBoundingClientRect();
                showTip(tip, b.left + b.width / 2, b.top);
            }}
            onBlur={() => showTip(null)}
        >
            <span className="bench-row-label">{label}</span>
            <span className="bench-track">
                <span className="bench-bar" data-tool={tool} style={{ "--f": fraction } as CSSProperties}>
                    {split !== undefined && <span className="bench-tape" style={{ flexBasis: `${split * 100}%` }} />}
                    <span className="bench-fill" />
                </span>
                <span className="bench-value">
                    {value}
                    {extra && <span> {extra}</span>}
                </span>
            </span>
        </div>
    );
}
