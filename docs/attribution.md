# How the numbers are counted

**Repo sampling** uses a seed list built from `contributionsCollection.commitContributionsByRepository`, unioned across every contribution window that ends within the last year. This catches every repo you've committed in recently — not just your top-starred ones. Each year is queried a quarter at a time: the API caps that field at 100 repos per query and drops the rest without saying so, which a prolific year hits easily. A quarter that still comes back at the cap is re-asked month by month to recover the tail. Commit history is then read only back to one year ago, the window every commit-based card covers: a repo stops paging at the first page of 100 that holds no last-year commit.

**Which repos count where.** The commit-driven cards (most-commit-language, punch card, top repos by commits, recent focus, and everything derived from the contribution calendar) cover repos in *any* namespace you committed to — your own, your orgs', and upstream repos you sent PRs to. The repo-driven cards (stars, repo count, languages by code size, top-starred) look only at repos you own.

**Stats** prints all-time numbers with last-year figures underneath. The all-time PR and issue numbers count the PRs and issues themselves, while their last-year figures are GitHub's contribution counts, so the two can differ slightly. Contributions sums the contribution calendar, which also holds activity the token cannot itemise, so it need not match the other numbers added up.

**Typical** values on the Records card are the median of the days, weeks or months with at least one contribution, leaving out a last week or month that is still running. With fewer than 5 such periods the line is left out.

**Commit totals on the language donut and the punch card** count sampled commits: default branches only, at most 500 per repo, from the last year. That is why they are usually lower than the Stats commit count. The donut also leaves out commits to repos with no detected language.

**Recent Focus** uses the same sample, split into rolling 7-day weeks that end when the run starts, whatever the timezone or `start_of_week`. A total with a `+` hit the 500-commit cap before the walk, newest commit date first, had left the 12 weeks, so the real count may be higher. Only public repos are listed.

<a id="outside-prs"></a>**Outside PRs** counts your PRs to public repos owned by neither you nor any org you belong to. It runs three GitHub searches in one request (`type:pr is:public author:<you> -user:<owner>…`), so the totals are exact, while the per-repo list reads at most the newest 1,000 merged PRs; when it stops short, the card says how many it covers (`in newest 1k`). Merged counts PRs by merge date, closed unmerged (withdrawn ones included) by close date, and open is every PR still open, whatever its age. The merge rate is merged ÷ (merged + closed). Only public repos are ever counted, whatever the token can read. The org list includes every membership only with a PAT that has `read:org`; with the default `github.token` it sees public memberships only, so PRs to orgs where your membership is private count as outside.

<a id="notable-contributions"></a>**Notable Contributions** ranks the repos that merged your outside PRs by their stars, not by how much you contributed. It reads the same list as Outside PRs, so at most the newest 1,000 merged PRs, and leaves out repos with no stars. When you have merged PRs but none of their repos can be listed, the card says `No starred projects to show.`

<a id="hidden-orgs"></a>**Hidden org memberships.** A repo owned by an org you belong to without showing it on your profile never appears by name: the top-commit, top-starred, recent-focus and notable-contributions lists leave it out, and the outside-PRs list prints "(hidden repo)", so the cards never reveal a membership GitHub keeps private. The top lists and Recent Focus also leave out private repos. ghglance compares the orgs the token can see with your public memberships (one extra REST call). That needs a PAT with `read:org`: with the default `github.token` only public memberships are visible, so nothing can be told apart and such repos print by name. If either lookup fails, the run warns and masks more, not less, until the next run.

**Commit dates.** The punch card and the commit-language card date each commit by its author date, when the work was written; rebases, amends and squash merges move the commit date but not the author date.

**Commit-to-language** is byte-weighted: each commit credits every language in the repo, proportional to linguist's byte share. A commit to a 60% Go / 40% Python repo adds 0.6 to Go and 0.4 to Python, regardless of which file was touched. Caveats:

- Linguist excludes prose (Markdown, AsciiDoc, reST) from byte counts, so heavily-Markdown repos skew toward whatever small code fraction linguist did detect.

**Cost per run** (current defaults, typical user):
- ~1 profile query + 1 query for every 8 years older than a year + 4 queries per recent year (+3 for any quarter that saturates) + commit history read 10 repos per query, one 100-commit page per repo per round, plus one boundary page for a repo with older history, + 4 for the org lookup, top commit repos and outside PRs. A few years of history and a few dozen active repos come to **about 15-25 GraphQL calls**; a heavy account (9 years, 100+ repos active in the last year) makes about 40 and takes about a minute and a half. Each run prints its real count, time and rate-limit use on one line after the fetch.
- Repos with no commits in the last year cost no commit-history call, and paging stops at the first page with no last-year commit, and at most 500 last-year commits are sampled per repo.
- One REST call (your public org list). Well under the 5000 points/hr budget.
- A 502, 503 or 504 from GitHub, or a dropped connection, is retried up to twice. A repo deleted or renamed since GitHub listed it is skipped with a count in the warnings. Any other failure fails the run and writes no cards, so a partial fetch never replaces the cards of a complete one.
