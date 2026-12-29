import { defineConfig } from "fumadocs-mdx/config";
import { createShikiHighlighter } from "fumadocs-core/highlight/shiki";
import { rehypeCodeFromHighlighter } from "fumadocs-core/mdx-plugins/rehype-code.core";
import { remarkMdxMermaid } from "fumadocs-core/mdx-plugins/remark-mdx-mermaid";
import { transformerMetaHighlight, transformerMetaWordHighlight } from "@shikijs/transformers";
import { createHighlighter } from "shiki";
import { steepDark, steepLight } from "./src/lib/code-theme";
import { tapeLanguage } from "./src/lib/tape-language";

// Shiki rather than fumadocs' default highlighter, which can't load TextMate themes or grammars.
const highlighter = createShikiHighlighter(() => createHighlighter({ themes: [steepLight, steepDark], langs: [tapeLanguage] }), {
  themes: { light: steepLight, dark: steepDark },
  defaultColor: false,
});

export default defineConfig({
  mdxOptions: {
    remarkPlugins: (v) => [...v, remarkMdxMermaid],
    rehypeCodeOptions: false,
    rehypePlugins: (v) => [
      () =>
        rehypeCodeFromHighlighter(({ transformers }) =>
          highlighter.override({
            transformers: [
              ...transformers,
              // supports ```go {1,3-5} and ```go /word/ meta strings.
              transformerMetaHighlight(),
              transformerMetaWordHighlight(),
            ],
          }),
        ),
      ...v,
    ],
  },
});
