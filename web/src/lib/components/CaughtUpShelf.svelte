<script lang="ts">
	import { onMount } from 'svelte';
	import Cover from './Cover.svelte';
	import { getCaughtUp } from '$api/novels';
	import { fromUnix } from '$utils/time';
	import type { ShelfNovel } from '$lib/types';

	let novels = $state<ShelfNovel[]>([]);

	onMount(async () => {
		try {
			novels = await getCaughtUp();
		} catch {
			// The library below already says when the server is down.
			novels = [];
		}
	});
</script>

{#if novels.length > 0}
	<section class="shelf" aria-labelledby="caught-up-title">
		<header>
			<h2 id="caught-up-title" class="display">Caught up</h2>
			<p class="meta">
				Read up to the newest chapter on the site. Open one and use Check for updates to look for
				another.
			</p>
		</header>

		<ul class="grid">
			{#each novels as novel (novel.id)}
				<li>
					<a class="card" href="/novel/{novel.id}">
						<div class="art">
							<Cover {novel} />
							{#if novel.new_chapter_at}
								<span class="badge">New chapter</span>
							{/if}
						</div>

						<h3 class="title">{novel.title}</h3>

						<p class="meta">
							Ch. <span class="numeral">{novel.last_chapter_number}</span>
							<span class="sep" aria-hidden="true"></span>
							{novel.last_checked_at ? `checked ${fromUnix(novel.last_checked_at)}` : 'not checked yet'}
						</p>
					</a>
				</li>
			{/each}
		</ul>
	</section>
{/if}

<style>
	.shelf {
		margin-bottom: var(--sp-6);
	}

	header {
		display: grid;
		gap: var(--sp-1);
		padding-block: var(--sp-5) var(--sp-3);
		margin-bottom: var(--sp-5);
		border-bottom: 1px solid var(--line);
	}

	h2 {
		font-size: var(--step-1);
	}

	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(9.5rem, 1fr));
		gap: var(--sp-5) var(--sp-4);
	}

	.card {
		display: grid;
		gap: var(--sp-2);
		align-content: start;
	}

	.art {
		position: relative;
		transition: transform var(--dur-2) var(--ease);
	}

	.card:hover .art,
	.card:focus-visible .art {
		transform: translateY(-3px);
	}

	.badge {
		position: absolute;
		left: var(--sp-2);
		bottom: var(--sp-2);
		padding: 0.15rem 0.4rem;
		font-size: 0.7rem;
		font-weight: 600;
		color: var(--accent-ink);
		background: var(--accent);
		border-radius: var(--r-1);
	}

	.title {
		font-size: var(--step-0);
		font-weight: 500;
		line-height: 1.35;
		display: -webkit-box;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		-webkit-box-orient: vertical;
		overflow: hidden;
		transition: color var(--dur-1) var(--ease);
	}

	.card:hover .title,
	.card:focus-visible .title {
		color: var(--accent);
	}

	.card .meta {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--sp-2);
		font-size: var(--step--1);
		color: var(--ink-3);
	}

	.sep {
		width: 2px;
		height: 2px;
		border-radius: 50%;
		background: currentColor;
		opacity: 0.6;
	}

	@media (max-width: 480px) {
		.grid {
			grid-template-columns: repeat(2, 1fr);
			gap: var(--sp-4) var(--sp-3);
		}
	}
</style>
