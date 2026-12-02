import { asMarkdown, md } from "fumapress/markdown";
import { type Bench, TABLE_HEADER, tableRows } from "../lib/bench";
import { BenchChartsClient } from "./bench-charts.client";

/** VHS and reel, timed on the same tapes by task docs:bench: tiles, a chart of time, and charts of CPU, memory, and size. */
export function BenchCharts({ bench }: { bench: Bench }) {
    if (asMarkdown()) {
        const rows = [TABLE_HEADER, TABLE_HEADER.map(() => "---"), ...tableRows(bench, Object.keys(bench.tapes[0]!.formats))];
        return md`${rows.map((r) => `| ${r.join(" | ")} |`).join("\n")}\n\n`;
    }
    return <BenchChartsClient bench={bench} />;
}
