"use client";

import { type FlexsearchStaticOptions, useFlexsearchStatic } from "fumadocs-core/search/client/flexsearch-static";
import {
    SearchDialogClose,
    SearchDialogContent,
    SearchDialogFooter,
    SearchDialogHeader,
    SearchDialogIcon,
    SearchDialogInput,
    SearchDialogList,
    SearchDialogOverlay,
    SearchDialog as Dialog,
    TagsList,
    TagsListItem,
} from "fumadocs-ui/components/dialog/search";
import type { SharedProps } from "fumadocs-ui/contexts/search";
import { useState } from "react";

const ALL = "all";
const TAGS = [
    { value: ALL, label: "All" },
    { value: "steep", label: "Steep" },
    { value: "reel", label: "Reel" },
    { value: "cli", label: "Reel CLI" },
];

/** The site's search, with a filter for the section to look in. */
export function SearchDialog({ from, locale, ...props }: SharedProps & FlexsearchStaticOptions) {
    const [tag, setTag] = useState(ALL);
    const search = useFlexsearchStatic({ from, locale, tag: tag === ALL ? undefined : tag });
    return (
        <Dialog {...search} {...props}>
            <SearchDialogOverlay />
            <SearchDialogContent>
                <SearchDialogHeader>
                    <SearchDialogIcon />
                    <SearchDialogInput />
                    <SearchDialogClose />
                </SearchDialogHeader>
                <SearchDialogList />
                <SearchDialogFooter>
                    <TagsList tag={tag} onTagChange={(v) => setTag(v ?? ALL)}>
                        {TAGS.map(({ value, label }) => (
                            <TagsListItem key={value} value={value}>
                                {label}
                            </TagsListItem>
                        ))}
                    </TagsList>
                </SearchDialogFooter>
            </SearchDialogContent>
        </Dialog>
    );
}
