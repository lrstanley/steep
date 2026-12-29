import { type AppShape, createPress, type HeadTag, type Plugin, recommendedPreset } from "fumapress";
import { flexsearchPlugin } from "fumapress/plugins/flexsearch";
import { llmsPlugin } from "fumapress/plugins/llms.txt";
import { metaSchema, pageSchema } from "fumapress/schema";
import { getBreadcrumbItems } from "fumadocs-core/breadcrumb";
import { llms } from "fumadocs-core/source/llms";
import { defineDocs } from "fumadocs-mdx/macro";
import type { LinkItemType } from "fumadocs-ui/layouts/shared";
import favicon from "./src/assets/icon.svg";
import { DiscordIcon } from "./src/components/discord-icon";
import { LlmsLinks } from "./src/components/llms-links";
import { Logo } from "./src/components/logo";
import { SearchDialog } from "./src/components/search-dialog.client";
import { mainLlmsTxt, SECTIONS, sectionLlmsTxt } from "./src/lib/sections";
import { GO_IMPORT, GO_SOURCE, INSPECTOR_URL, REPO_URL, SITE_URL } from "./src/lib/site";

const docs = defineDocs({
    dir: "content",
    docs: {
        schema: pageSchema,
        lastModified: true,
        postprocess: {
            includeProcessedMarkdown: { output: "function" },
        },
    },
    meta: {
        schema: metaSchema,
    },
});

/** A plugin, without one of the routes it creates. */
function withoutRoute<C extends AppShape>(plugin: Plugin<C>, path: string): Plugin<C> {
    return {
        ...plugin,
        routes(fns) {
            return plugin.routes?.call(this, {
                ...fns,
                createApi: (route) => {
                    if (route.path !== path) fns.createApi(route);
                },
            });
        },
    };
}

/** Tags of every page. */
const siteHead: HeadTag[] = [
    { tag: "meta", attrs: { name: "go-import", content: GO_IMPORT } },
    { tag: "meta", attrs: { name: "go-source", content: GO_SOURCE } },
    { tag: "meta", attrs: { name: "author", content: "Liam Stanley" } },
    { tag: "meta", attrs: { name: "copyright", content: "© Liam Stanley" } },
    { tag: "meta", attrs: { name: "theme-color", content: "#070c09" } },
    { tag: "meta", attrs: { name: "darkreader-lock" } },
    { tag: "meta", attrs: { property: "og:image", content: `${SITE_URL}og.png` } },
    { tag: "meta", attrs: { property: "og:image:width", content: "1280" } },
    { tag: "meta", attrs: { property: "og:image:height", content: "640" } },
    { tag: "meta", attrs: { name: "twitter:card", content: "summary_large_image" } },
    { tag: "link", attrs: { rel: "icon", href: favicon, type: "image/svg+xml" } },
    { tag: "link", attrs: { rel: "alternate icon", href: "/favicon.ico" } },
    { tag: "link", attrs: { rel: "apple-touch-icon", href: "/apple-touch-icon.png" } },
    { tag: "link", attrs: { rel: "preconnect", href: "https://fonts.googleapis.com" } },
    { tag: "link", attrs: { rel: "preconnect", href: "https://fonts.gstatic.com", crossorigin: "" } },
    {
        tag: "link",
        attrs: {
            href: "https://fonts.googleapis.com/css2?family=Geist+Mono:wght@400;500;700&family=Geist:wght@300..700&family=Tiny5&display=swap",
            rel: "stylesheet",
        },
    },
];

export const app = createPress(docs.toFumadocsSource()).plugins(
    // Its llms.txt lists every page. Ours, below, says which section to read.
    withoutRoute(llmsPlugin({ routes: "all", section: () => false }), "/llms.txt"),
    flexsearchPlugin({
        // As the plugin's default does, but with the section, also as the tag the search dialog filters by.
        async buildIndex(page) {
            const structuredData = await this.getPageStructuredData(page);
            if (structuredData === undefined) throw new Error(`no structured data for ${page.url}`);
            return {
                id: page.url,
                title: page.data.title ?? page.path,
                description: page.data.description,
                url: page.url,
                tag: page.url.split("/")[1],
                // With the section, which the default leaves out.
                breadcrumbs: getBreadcrumbItems(page.url, (await this.getLoader()).getPageTree(), { includeRoot: true, includeSeparator: true })
                    .map((item) => item.name)
                    .filter((name) => typeof name === "string"),
                structuredData,
            };
        },
    }),
    {
        // Each section's own llms.txt.
        name: "steep:sections",
        routes({ createApi }) {
            createApi({ path: "/llms.txt", render: "static", GET: () => new Response(mainLlmsTxt) });
            for (const section of SECTIONS) {
                createApi({
                    path: `/${section.path}/llms.txt`,
                    render: "static",
                    GET: async () => {
                        const loader = await this.getLoader();
                        const { indexNode } = llms(loader);
                        const nodes = loader
                            .getPageTree()
                            .children.flatMap((n) => (n.type === "folder" && n.name === section.title ? [...(n.index ? [n.index] : []), ...n.children] : []));
                        if (!nodes.length) throw new Error(`llms.txt: no pages for section ${section.path}`);
                        return new Response(sectionLlmsTxt(section, nodes.map((n) => indexNode(n)).join("\n")));
                    },
                });
            }
        },
    },
);

export default app.config({
    // The plugins above replace its llms.txt and search, and every page links og.png.
    preset: recommendedPreset({ llms: false, search: false, ogImage: false }),
    site: {
        name: "steep",
        baseUrl: SITE_URL,
        git: {
            user: "lrstanley",
            repo: "steep",
            branch: "master",
            rootDir: "..",
        },
    },
    head: siteHead,
    ui: {
        layoutProps({ page }) {
            // On docs pages, the sidebar's dropdown already switches between the sections.
            const sections: LinkItemType[] = [
                { text: "Steep", url: "/steep", active: "nested-url" },
                { text: "Reel", url: "/reel", active: "nested-url" },
                { text: "CLI", url: "/cli", active: "nested-url" },
            ];
            return {
                nav: {
                    title: <Logo />,
                },
                githubUrl: REPO_URL,
                links: [
                    ...(page ? [] : sections),
                    { text: "Inspector", url: INSPECTOR_URL, external: true },
                    {
                        type: "icon",
                        text: "Discord",
                        label: "Discord",
                        url: "https://liam.sh/chat",
                        icon: <DiscordIcon />,
                        external: true,
                    },
                ],
                sidebar: { footer: page && <LlmsLinks section={page.url.split("/")[1]} className="mt-3 px-1" /> },
            };
        },
        providerProps: { search: { SearchDialog } },
    },
});
