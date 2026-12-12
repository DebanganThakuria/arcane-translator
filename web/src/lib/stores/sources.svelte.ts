import { getSources } from '$api/novels';
import type { Language, SourceSite } from '$lib/types';

/**
 * Short Latin codes rather than flag emoji: they render identically on every
 * platform, stay legible at 11px, and keep the interface in one script.
 */
const MARKS: Record<string, string> = {
	chinese: 'CN',
	korean: 'KR',
	japanese: 'JP'
};

/**
 * The site a link points at: its host without a www. or m. prefix, so a
 * desktop link and a mobile link to the same site compare equal.
 */
function siteHost(link: string): string | undefined {
	try {
		return new URL(link).hostname.toLowerCase().replace(/^(www|m)\./, '');
	} catch {
		return undefined;
	}
}

let sites = $state<SourceSite[]>([]);
let byId = $state<Record<string, Language>>({});
let loaded = $state(false);
let inflight: Promise<void> | null = null;

export const sources = {
	get all() {
		return sites;
	},

	get loaded() {
		return loaded;
	},

	/** Idempotent: concurrent callers share one request. */
	load(): Promise<void> {
		if (loaded) return Promise.resolve();
		inflight ??= getSources()
			.then((fetched) => {
				sites = fetched;
				byId = Object.fromEntries(fetched.map((site) => [site.id, site.language]));
			})
			.catch(() => {
				// The sources list is decoration on most screens. Fail quiet and let
				// the language fallback below handle labelling.
				sites = [];
				byId = {};
			})
			.finally(() => {
				loaded = true;
				inflight = null;
			});
		return inflight;
	},

	byId(id: string): SourceSite | undefined {
		return sites.find((site) => site.id === id);
	},

	/**
	 * The source a novel link belongs to, matched on the host of the site or
	 * one of its mirrors. A subdomain counts as its site, so
	 * ncode.syosetu.com is syosetu.com. Undefined when no source matches, or
	 * more than one does.
	 */
	forUrl(link: string): SourceSite | undefined {
		const host = siteHost(link);
		if (!host) return undefined;
		const matches = sites.filter((site) =>
			[site.url, ...(site.mirrors ?? [])].some((address) => {
				const key = siteHost(address);
				return key !== undefined && (host === key || host.endsWith(`.${key}`));
			})
		);
		return matches.length === 1 ? matches[0] : undefined;
	},

	/** Source id first, then a substring guess for ids we have not fetched. */
	language(sourceId: string): Language {
		const known = byId[sourceId];
		if (known) return known;
		const haystack = sourceId.toLowerCase();
		if (/chinese|china|\bcn\b/.test(haystack)) return 'Chinese';
		if (/korean|korea|\bkr\b/.test(haystack)) return 'Korean';
		if (/japanese|japan|\bjp\b/.test(haystack)) return 'Japanese';
		return 'Other';
	},

	mark(sourceId: string): string {
		return MARKS[this.language(sourceId).toLowerCase()] ?? 'WEB';
	}
};
