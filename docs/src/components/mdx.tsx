import { Children, isValidElement, type ComponentProps, type ReactNode } from "react";
import defaultMdxComponents, { createRelativeLink } from "fumadocs-ui/mdx";
import { Callout as FDCallout } from "fumadocs-ui/components/callout";
import { Card as FDCard, Cards as FDCards } from "fumadocs-ui/components/card";
import { Step as FDStep, Steps as FDSteps } from "fumadocs-ui/components/steps";
import { Tab as FDTab, Tabs as FDTabs } from "fumadocs-ui/components/tabs";
import type { AppContext, AppShape } from "fumapress";
import { asMarkdown, md } from "fumapress/markdown";
import { PeleError, render } from "pele";
import { BenchCharts } from "./bench-charts";
import { Cells } from "./cells";
import { Configurator } from "./configurator";
import { Demo, DemoGrid, ThemeGrid } from "./demo";
import { FlagPreview } from "./flag-preview";
import { FormatTable } from "./format-table";
import { SettleDiagram } from "./settle-diagram";

// Each component has a markdown form (asMarkdown), so the generated /<page>.md files, llms.txt and
// llms-full.txt hold plain markdown rather than JSX.

const calloutLabels: Record<string, string> = {
    info: "Note",
    idea: "Tip",
    warn: "Warning",
    warning: "Warning",
    error: "Danger",
};

function Callout({ title, children, type = "info", ...props }: ComponentProps<typeof FDCallout>) {
    if (asMarkdown()) return md.linePrefix("> ")`**${title ?? calloutLabels[type] ?? "Note"}**\n${children}`;
    return (
        <FDCallout title={title} type={type} {...props}>
            {children}
        </FDCallout>
    );
}

function Cards({ children, ...props }: ComponentProps<typeof FDCards>) {
    if (asMarkdown()) return md`${children}`;
    return <FDCards {...props}>{children}</FDCards>;
}

function Card({ title, description, href, children, ...props }: ComponentProps<typeof FDCard>) {
    if (asMarkdown()) {
        const label = href ? `[${title}](${href})` : `**${title}**`;
        return md`- ${label}${description ? `: ${description}` : ""}\n`;
    }
    return (
        <FDCard title={title} description={description} href={href} {...props}>
            {children}
        </FDCard>
    );
}

function Steps({ children }: { children: ReactNode }) {
    if (asMarkdown()) {
        return (
            <ol>
                {Children.toArray(children)
                    .filter(isValidElement)
                    .map((child, i) => (
                        <li key={i}>{child}</li>
                    ))}
            </ol>
        );
    }
    return <FDSteps>{children}</FDSteps>;
}

function Step({ children }: { children: ReactNode }) {
    if (asMarkdown()) return <>{children}</>;
    return <FDStep>{children}</FDStep>;
}

function Tabs({ children, ...props }: ComponentProps<typeof FDTabs>) {
    if (asMarkdown()) return md`${children}`;
    return <FDTabs {...props}>{children}</FDTabs>;
}

function Tab({ value, children, ...props }: ComponentProps<typeof FDTab>) {
    if (asMarkdown()) return md`**${value ?? ""}**\n\n${children}\n\n`;
    return (
        <FDTab value={value} {...props}>
            {children}
        </FDTab>
    );
}

/** Rendered to inline SVG at build time with Pele, so no mermaid runtime ships to the browser. */
function Mermaid({ chart }: { chart: string }) {
    if (asMarkdown()) return md`\`\`\`mermaid\n${chart}\n\`\`\`\n`;

    try {
        const { svg } = render(chart, {
            idPrefix: `pele-${hash(chart)}`,
            fontFamily: "Geist, sans-serif",
        });
        return <div className="my-6 flex justify-center overflow-x-auto" dangerouslySetInnerHTML={{ __html: svg }} />;
    } catch (error) {
        if (!(error instanceof PeleError)) throw error;
        // fail the build rather than shipping a broken diagram.
        throw new Error(`invalid mermaid diagram: ${error.message}\n${error.snippet}`, { cause: error });
    }
}

function hash(s: string) {
    let h = 0;
    for (const c of s) h = (Math.imul(31, h) + c.charCodeAt(0)) | 0;
    return (h >>> 0).toString(36);
}

export async function getMdxComponents<C extends AppShape>(this: AppContext<C>, page: C["page"]) {
    return {
        ...defaultMdxComponents,
        a: createRelativeLink(await this.getLoader(), page),
        Callout,
        Card,
        Cards,
        Step,
        Steps,
        Tab,
        Tabs,
        Mermaid,
        BenchCharts,
        Cells,
        Configurator,
        Demo,
        DemoGrid,
        ThemeGrid,
        FlagPreview,
        FormatTable,
        SettleDiagram,
    };
}
