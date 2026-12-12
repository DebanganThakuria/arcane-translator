# Changelog

Notable changes to Arcane Translator. Format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- A `litellm` provider for any model behind a LiteLLM gateway. Set
  `ARCANE_LLM_PROVIDER=litellm`, `LITELLM_API_KEY` and `ARCANE_LITELLM_BASE_URL`;
  `ARCANE_LITELLM_MODEL` defaults to `claude-sonnet-5-5`.
- 85novel (85novel.com) as a Chinese source. Its chapter pages shuffle their
  paragraphs and leave the title and next-chapter link to the site's script;
  the app restores the order and asks the site for the title and next link,
  as the page itself does.
- xsw (m.xsw.tw, 台灣小說網) as a Chinese source.
- canghaishuge (www.canghaishuge.com, 沧海书阁) as a Chinese source.
- 69shuba.tw (69書吧) as a Chinese source, separate from 69shuba.com: it lays
  out books and chapters differently and is not behind Cloudflare.
- xszj (xszj.org, 小说之家) as a Chinese source. It splits long chapters across
  pages; the app fetches every page and translates them as one chapter.
- changjin (www.changjin.org, 长锦小说网) as a Chinese source.
- The add page picks the source from the pasted link's site, mobile and
  mirror addresses included (`mirrors` in `/sources`, such as ixdzs8.com for
  ixdzs). A source chosen by hand stays until the link moves to another site.
- Reading lists, as on MyAnimeList: Caught up, Reading, Plan to read, On hold,
  Dropped and Completed, each a Library tab with its count. Every novel is on
  one list. The app places it from your reading (not started, more chapters
  out, at the site's newest chapter, or a completed novel read to its end);
  On hold and Dropped are yours to pick. A list picked on the novel page stays
  until you translate a new chapter of it. Every start places the novels you
  have not picked a list for, so the first start sorts the whole library.
  Lists live in a new `novel_lists` table, created on start.
- Caught up novels show when "Check for updates" last looked for a newer
  chapter, and a novel whose check found one shows a "New chapter" badge until
  that chapter is translated. Check times live in a new `novel_checks` table.

### Changed

- The paste dialog links the page it asks for, in case the browser blocks the
  new tab.
- Every provider now uses the same chapter and novel-details prompts. The
  novel-details prompt follows the chapter prompt's naming rules: only
  character names stay in pinyin, and titles, places, sects and other terms are
  translated into English.
- `ARCANE_TRANSLATION_TEMPERATURE` also applies to the `litellm` provider. A
  model that accepts only its default temperature, such as gpt-5, is retried
  without one. The `claude` provider still sends none, since current Claude
  models reject it.

### Removed

- The `gemini` and `openai` providers. Use `litellm` for models outside AWS
  Bedrock.

### Fixed

- novel543 chapters that the site splits across pages (8096_1.html,
  8096_1_2.html) are fetched in full and translated as one chapter, titled
  without the "(1/2)" marker. Each part used to be stored as its own chapter.
- "Check for updates" finds a chapter released after the last translated one.
  When the last chapter has no next link, the app reads its page again and
  saves the link, asking for the page source if the site blocks the server.
  The check used to fail silently on such sites, and it also refetched the
  last chapter on every refresh, even when its link was already known.
- twkan and 69shuba no longer record their "no more chapters" placeholder
  (twkan's end.html, 69shuba's book page) as the latest chapter's next link.
  "Translate next" used to open that placeholder, and "Check for updates" took
  it for a real link and never looked again; a stored placeholder is now
  checked again, and cleared if no new chapter is out yet.
- Covers no longer disappear when a list reloads with the same novels: a cover
  resets only when its image changes.

## [1.1.0] - 2026-10-16

### Added

- A `bedrock` provider that reaches any chat model on AWS Bedrock through the
  Converse API, using the same translation prompts as the `claude` provider.
  Set `ARCANE_LLM_PROVIDER=bedrock` and a model id such as `zai.glm-4.7`.

### Changed

- `.env.example` and the README default to the `bedrock` provider. The
  `claude` provider is unchanged.

## [1.0.0]

### Added

- SvelteKit frontend replacing the previous React app. Ships under 25 KB of
  JavaScript on first load.
- Two-page book view in the reader, alongside the scrolling view.
- Fullscreen reading, with the title bar hidden until the top edge is hovered.
- Background translation of the next chapter, started from the reader while the
  current chapter is still being read.
- Server-side filtering, sorting and paging for the novel list, so counts
  reflect the filters and views are linkable.
- Paginated chapter listing. A novel page now loads about 50 rows instead of
  every chapter.
- Configuration through the environment, covering AWS Bedrock, Gemini and
  OpenAI-compatible providers.
- The binary serves the built frontend, so a packaged install is one process.
- novel543 (novel543.com) as a Chinese source. The site splits each chapter
  across pages, and each page is stored as its own chapter.

### Fixed

- ixdzs pages fetched by the server came back with the wrong details while
  still looking like a normal page, so nothing flagged them. The server no
  longer scrapes ixdzs; the reader is always asked to paste the page source.
- A failed novel extraction appended a stray `null` to its error message.
- The scraper registered a new response callback on a shared collector for every
  request. Handlers accumulated for the lifetime of the process, which leaked
  memory, made each request slower than the last, and let a later response
  overwrite an earlier caller's buffer.
- SQLite ran without WAL, without a busy timeout and without foreign key
  enforcement, so concurrent writes could fail and deleting a novel could orphan
  its chapters.
- The keyed mutex grew without bound and busy-waited.
- `date_added` was populated from `last_updated`, so sorting by it was wrong.
- Missing novels returned 500 rather than 404.
- Chapter list, novel metadata and control heights failed WCAG AA contrast or
  alignment in one or both themes.

### Security

- Model identifiers and API keys are no longer compiled into the binary. The
  Bedrock inference profile ARN, which embeds an AWS account id, now comes from
  the environment.
