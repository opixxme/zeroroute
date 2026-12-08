// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// projectCSS is the stylesheet shared with the project page. The tests read it
// to keep a wiki-only rule from leaking into a page that has no sidebar.
var projectCSS = func() string {
	b, err := os.ReadFile(filepath.Join("..", "..", "site", "style.css"))
	if err != nil {
		return ""
	}
	return string(b)
}()

// teamMarkdown is the contributors page, read by the test that checks the roster
// is complete and real.
var teamMarkdown = func() string {
	b, err := os.ReadFile(filepath.Join("..", "..", "wiki", "team.md"))
	if err != nil {
		return ""
	}
	return string(b)
}()

// The wiki pages are the published documentation, so a broken one is a bug a
// reader hits, not a build warning. These cases pin the three things the
// generator does to them: frontmatter parsing, inter-page links, and the search
// index that makes a section reachable by URL.
func TestSplitFrontmatter(t *testing.T) {
	tests := []struct {
		name      string
		src       string
		wantTitle string
		wantOrder int
		wantBody  string
	}{
		{
			name:      "title and order are read",
			src:       "---\ntitle: Installation\norder: 2\n---\n\n# Body\n",
			wantTitle: "Installation",
			wantOrder: 2,
			wantBody:  "\n# Body\n",
		},
		{
			name:      "no frontmatter leaves the body untouched",
			src:       "# Heading\n\nBody\n",
			wantTitle: "",
			wantOrder: 0,
			wantBody:  "# Heading\n\nBody\n",
		},
		{
			name:      "unterminated frontmatter is treated as body",
			src:       "---\ntitle: Rusak\n",
			wantTitle: "",
			wantBody:  "---\ntitle: Rusak\n",
		},
		{
			name:      "unknown keys are ignored",
			src:       "---\ntitle: API\nlayout: page\n---\n\nBody\n",
			wantTitle: "API",
			wantBody:  "\nBody\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm, body := splitFrontmatter(tt.src)
			if fm.Title != tt.wantTitle {
				t.Errorf("title = %q, want %q", fm.Title, tt.wantTitle)
			}
			if fm.Order != tt.wantOrder {
				t.Errorf("order = %d, want %d", fm.Order, tt.wantOrder)
			}
			if body != tt.wantBody {
				t.Errorf("body = %q, want %q", body, tt.wantBody)
			}
		})
	}
}

// A wiki page links to another wiki page by file name. The published link must
// point at the .html that is actually written, keeping any fragment, or the
// navigation is a 404 the reader clicks.
func TestRenderWikiPageLinks(t *testing.T) {
	root := t.TempDir()
	page := filepath.Join(root, "wiki", "index.md")
	if err := os.MkdirAll(filepath.Dir(page), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	writeFixture(t, page, strings.Join([]string{
		"---",
		"title: Home",
		"order: 1",
		"---",
		"",
		"# Home",
		"",
		"Lihat [instalasi](installation.md) dan [API](api.md#api-surface).",
		"",
	}, "\n"))

	out := filepath.Join(root, "_site")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatalf("MkdirAll(out): %v", err)
	}

	p, err := renderWikiPage(page, out)
	if err != nil {
		t.Fatalf("renderWikiPage: %v", err)
	}
	if p.Title != "Home" {
		t.Errorf("title = %q, want Home", p.Title)
	}
	if p.Order != 1 {
		t.Errorf("order = %d, want 1", p.Order)
	}

	body := string(p.Body)
	for _, want := range []string{
		`href="installation.html"`,
		`href="api.html#api-surface"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body is missing %q", want)
		}
	}
}

// An image a wiki page references must exist, or the published page shows a
// broken picture. The README path already fails the build for this; the wiki
// path must not be the exception.
func TestRenderWikiPageFailsOnMissingImage(t *testing.T) {
	root := t.TempDir()
	page := filepath.Join(root, "wiki", "galeri.md")
	if err := os.MkdirAll(filepath.Dir(page), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	writeFixture(t, page, "![hilang](../docs/gone.png)\n")

	out := filepath.Join(root, "_site")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatalf("MkdirAll(out): %v", err)
	}

	_, err := renderWikiPage(page, out)
	if err == nil {
		t.Fatal("renderWikiPage() succeeded with a missing image, want an error")
	}
	if !strings.Contains(err.Error(), "gone.png") {
		t.Errorf("error does not name the missing file: %v", err)
	}
}

// The search index drives ?q= navigation, and the anchor it emits must be the
// id goldmark actually published. A mismatch sends the reader to the top of the
// page instead of the section they searched for.
func TestHeadingsAnchorMatchesGoldmark(t *testing.T) {
	got := headings("# RTK Token Saver\n\nBody text.\n\n## A section\n")
	if len(got) != 2 {
		t.Fatalf("headings() returned %d entries, want 2", len(got))
	}
	if got[0].text != "RTK Token Saver" || got[0].anchor != "rtk-token-saver" {
		t.Errorf("first heading = %+v, want {RTK Token Saver rtk-token-saver}", got[0])
	}
	if got[1].text != "A section" || got[1].anchor != "a-section" {
		t.Errorf("second heading = %+v, want {A section a-section}", got[1])
	}
}

// generateWiki renders every page into the output directory and writes the
// index the client-side search reads. Both are part of the published contract.
// wiki/index.md is the one exception: it is not published, because its slug
// would render as index.html — the name the README homepage owns — and a
// second home would either 404 or silently replace the README.
func TestGenerateWiki(t *testing.T) {
	root := t.TempDir()
	wiki := filepath.Join(root, "wiki")
	if err := os.MkdirAll(wiki, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	writeFixture(t, filepath.Join(wiki, "index.md"), "---\ntitle: Home\norder: 1\n---\n\n# Home\n")
	writeFixture(t, filepath.Join(wiki, "api.md"), "---\ntitle: API\norder: 4\n---\n\n# API\n\n## API surface\n")

	out := filepath.Join(root, "_site")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatalf("MkdirAll(out): %v", err)
	}

	if err := generateWiki(wiki, out, "opixxme/zeroroute"); err != nil {
		t.Fatalf("generateWiki: %v", err)
	}

	for _, rel := range []string{"api.html", "search-index.json"} {
		if _, err := os.Stat(filepath.Join(out, rel)); err != nil {
			t.Errorf("expected %s in the output: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); !os.IsNotExist(err) {
		t.Errorf("index.html was written by the wiki; the README homepage owns that name")
	}

	page := readFile(t, filepath.Join(out, "api.html"))
	// The sidebar is built from every published page, ordered by the
	// frontmatter value; the wordmark points home.
	for _, want := range []string{`href="index.html"`, `aria-current="page"`} {
		if !strings.Contains(page, want) {
			t.Errorf("api.html is missing %q", want)
		}
	}

	index := readFile(t, filepath.Join(out, "search-index.json"))
	for _, want := range []string{`"slug":"api"`, `"anchor":"api-surface"`} {
		if !strings.Contains(index, want) {
			t.Errorf("search index is missing %q", want)
		}
	}
	if strings.Contains(index, `"title":"Home"`) {
		t.Errorf("search index contains the unpublished wiki home page")
	}
}

// groupBySection decides what the sidebar looks like, so a page that forgets its
// section must not vanish from navigation — it joins the first group, the one
// that renders without a heading.
func TestGroupBySectionKeepsEveryPage(t *testing.T) {
	pages := []*page{
		{Slug: "home", Section: "Getting Started"},
		{Slug: "api", Section: "Getting Started"},
		{Slug: "arch", Section: "Under the Hood"},
		{Slug: "orphan", Section: ""}, // forgot the field
	}
	groups := groupBySection(pages)

	// Every page must appear exactly once across all groups.
	seen := map[string]int{}
	for _, g := range groups {
		for _, p := range g.Pages {
			seen[p.Slug]++
		}
	}
	for _, p := range pages {
		if seen[p.Slug] != 1 {
			t.Errorf("page %q appears %d times, want exactly 1", p.Slug, seen[p.Slug])
		}
	}
	// The orphan joins the first group (empty label), not a group of its own at
	// the end — a trailing "unnamed" section would show up as a stray heading.
	if len(groups) != 2 {
		t.Fatalf("got %d groups, want 2: %+v", len(groups), groups)
	}
	if groups[0].Label != "Getting Started" {
		t.Errorf("first group label = %q", groups[0].Label)
	}
	if groups[1].Label != "Under the Hood" {
		t.Errorf("second group label = %q", groups[1].Label)
	}
	orphanIn := false
	for _, p := range groups[0].Pages {
		if p.Slug == "orphan" {
			orphanIn = true
		}
	}
	if !orphanIn {
		t.Error("a page with no section did not join the first group")
	}
}

// A page with no section at all must still render, and must not gain a heading
// it did not ask for.
func TestGroupBySectionAllUnsectioned(t *testing.T) {
	groups := groupBySection([]*page{{Slug: "a"}, {Slug: "b"}})
	if len(groups) != 1 {
		t.Fatalf("got %d groups, want 1", len(groups))
	}
	if groups[0].Label != "" {
		t.Errorf("label = %q, want empty", groups[0].Label)
	}
	if len(groups[0].Pages) != 2 {
		t.Errorf("got %d pages, want 2", len(groups[0].Pages))
	}
}

// The sidebar must render one list per group, with a heading only where the
// group has a label. A template that always emits the heading would print an
// empty "undefined" or a bare box above the first group.
func TestWikiTemplateRendersGroupedSidebar(t *testing.T) {
	if !strings.Contains(wikiTemplate, "{{ range .Groups }}") {
		t.Fatal("template does not iterate the sidebar groups")
	}
	if !strings.Contains(wikiTemplate, "{{ if .Label }}") {
		t.Error("group heading is unconditional: the first group would render an empty heading")
	}
	if !strings.Contains(wikiTemplate, `class="wiki-group-title"`) {
		t.Error("group heading has no class for the stylesheet to target")
	}
	if !strings.Contains(wikiTemplate, `class="wiki-group"`) {
		t.Error("group has no class: the separation rule cannot apply")
	}
}

// The contributors page distinguishes the current maintainer from inherited
// authors, while keeping every original contributor acknowledged. Every card
// carries a clickable GitHub username and a lazy, sized profile image.
func TestTeamPageCreditsEveryContributor(t *testing.T) {
	if teamMarkdown == "" {
		t.Skip("team.md not readable from this checkout")
	}
	body := teamMarkdown

	// Current maintainer, predecessor maintainer, and 25 inherited contributors.
	if got := strings.Count(body, `class="contrib-card`); got != 27 {
		t.Errorf("got %d contributor cards, want 27", got)
	}
	if got := strings.Count(body, "contrib-card owner"); got != 1 {
		t.Errorf("got %d owner cards, want exactly 1", got)
	}
	// Each card must link to the person's own profile, not a generic repo link.
	if got := strings.Count(body, `href="https://github.com/`); got != 27 {
		t.Errorf("got %d GitHub profile links, want 27", got)
	}
	// Every avatar must be lazy and sized to avoid blocking the article.
	if got := strings.Count(body, `loading="lazy"`); got != 27 {
		t.Errorf("got %d lazy avatars, want 27", got)
	}
	if got := strings.Count(body, `decoding="async"`); got != 27 {
		t.Errorf("got %d async avatars, want 27", got)
	}
	if got := strings.Count(body, `width="64" height="64"`); got != 26 {
		t.Errorf("got %d sized contributor avatars, want 26", got)
	}
	// The owner's avatar is larger, and must be sized too.
	if !strings.Contains(body, `width="88" height="88"`) {
		t.Error("owner avatar is not sized")
	}
	ownerStart := strings.Index(body, `class="contrib-card owner"`)
	if ownerStart < 0 {
		t.Fatal("the team page has no distinguished current maintainer")
	}
	ownerEnd := strings.Index(body[ownerStart:], `</div>`)
	if ownerEnd < 0 {
		t.Fatal("the current maintainer card is not closed")
	}
	if !strings.Contains(body[ownerStart:ownerStart+ownerEnd], `href="https://github.com/opixxme"`) {
		t.Error("the distinguished owner must be the current ZeroRoute maintainer")
	}
	for _, credit := range []string{"Original 9RouterX Go port", "predecessor ZRouterX fork"} {
		if !strings.Contains(body, credit) {
			t.Errorf("missing inherited author credit %q", credit)
		}
	}
	// No fake people: every card must carry a real username, never a placeholder.
	if strings.Contains(body, "XXX") || strings.Contains(body, "[REAL DATA]") {
		t.Error("team page contains placeholder copy")
	}
	// The bot must be excluded and the exclusion must be explained, so a reader
	// does not think it was forgotten.
	if !strings.Contains(body, "imgbot[bot]") {
		t.Error("the excluded bot account is not mentioned: its absence looks like an oversight")
	}
	if !strings.Contains(body, "not a person") {
		t.Error("the reason for excluding the bot is not stated")
	}
}

// The theme switcher is the wiki's first hand-written control that persists a
// choice, so its contract is the same one the dashboard's toggle already keeps:
// a light/dark class on <html>, and the "9router-theme" key in localStorage.
// A second key or a second class name would mean a reader's choice applies in
// one surface and is silently ignored in the other.
func TestThemeSwitcherUsesTheDashboardContract(t *testing.T) {
	// The class rules must exist in the shared stylesheet, since the wiki pages
	// define no variables of their own — without these the toggle would change
	// classes and nothing on screen.
	if !strings.Contains(projectCSS, ".light {") {
		t.Error("the stylesheet has no .light rule: the toggle would change classes without changing colours")
	}
	if !strings.Contains(projectCSS, ".dark {") {
		t.Error("the stylesheet has no .dark rule")
	}
	for _, token := range []string{"--bg:", "--surface:", "--text:", "--link:"} {
		if !strings.Contains(projectCSS[strings.Index(projectCSS, ".dark {"):], token) {
			t.Errorf(".dark does not set %s, so the dark theme is incomplete", token)
		}
	}
	// The automatic preference must stay the default; the class rules override
	// it, not replace it. Since the dashboard-consistent redesign, dark is the
	// stylesheet's :root identity (the dashboard ships dark-first), so the
	// automatic query is the LIGHT one: a reader whose OS prefers light gets
	// the glyph light palette without clicking anything.
	if !strings.Contains(projectCSS, "prefers-color-scheme: light") {
		t.Error("the OS-preference media query is gone: readers who never click get no automatic theme")
	}

	// The stored value must be applied before the first paint, in <head>.
	headScript := wikiTemplate[:strings.Index(wikiTemplate, "<body")]
	if !strings.Contains(headScript, `localStorage.getItem("9router-theme")`) {
		t.Error("the head does not read the stored theme, so a dark reader gets a light flash on load")
	}
	if !strings.Contains(headScript, `classList.toggle("dark"`) {
		t.Error("the head does not apply the dark class")
	}
	// The click handler must use the same key, or the choice never comes back.
	body := wikiTemplate[strings.Index(wikiTemplate, "<body"):]
	if !strings.Contains(body, `localStorage.setItem("9router-theme", next)`) {
		t.Error("the toggle does not store its choice under the dashboard's key")
	}
	if !strings.Contains(body, `id="theme-toggle"`) {
		t.Error("the template has no theme toggle button inside the links sheet")
	}
	if !strings.Contains(body, `id="theme-toggle-bar"`) {
		t.Error("the template has no theme toggle button in the bar")
	}
	// Each copy must be visible only where a reader can reach it. The bar copy is
	// hidden below 60rem (where the links sheet is the only way in) and the sheet
	// copy is hidden above it (where the sheet itself never opens). If both were
	// always visible, a phone bar would carry two theme controls.
	if !strings.Contains(wikiTemplate, "@media (max-width: 60rem) {\n        .wiki-theme-btn-bar {\n          display: none;") {
		t.Error("the bar copy is not hidden on a phone")
	}
	if !strings.Contains(wikiTemplate, ".wiki-theme-btn-bar {\n          display: none;") {
		t.Error("the bar copy is not hidden on a phone")
	}
	if !strings.Contains(wikiTemplate, "@media (min-width: 60.0625rem) {\n        #project-links .wiki-theme-btn {\n          display: none;") {
		t.Error("the sheet copy is not hidden on a desktop")
	}
	// Both copies must be painted together: switching in the sheet and then
	// rotating to landscape must show the bar button already on the new theme.
	if !strings.Contains(body, "[barBtn, sheetBtn].forEach") {
		t.Error("the two buttons are not painted as one control")
	}
	// Both classes are set on every switch; a stale one would leave the two rules
	// disagreeing about which theme applies.
	if !strings.Contains(body, `classList.toggle("dark", next === "dark")`) ||
		!strings.Contains(body, `classList.toggle("light", next === "light")`) {
		t.Error("the toggle does not set both classes, so a stale class can survive a switch")
	}
	// The icon must be re-painted, or it keeps pointing at the wrong theme.
	if !strings.Contains(body, "paint();") {
		t.Error("the toggle never repaints its own icon")
	}
	// With no stored choice the toggle must read the stylesheet's effective
	// theme — dark :root default, OS-light media query override — so the first
	// click always switches away from what the reader sees. current() that
	// assumes "no class = light" would make the first click a no-op on a
	// dark-default site.
	if !strings.Contains(body, `matchMedia("(prefers-color-scheme: light)")`) {
		t.Error("the toggle does not resolve the unclassed theme through the OS-preference query")
	}
}

// The masthead wordmark already links to the project page, on every screen. A
// second link to the same destination inside the article is a duplicate action:
// a reader sees two ways to go somewhere and has to check whether they differ.
// The rule is pinned here because the link is easy to add back while styling the
// top of an article.
func TestNoDuplicateProjectLinkInTheArticle(t *testing.T) {
	if strings.Contains(wikiTemplate, "wiki-back") {
		t.Error("the article carries its own back-to-project link; the wordmark already does this")
	}
	if strings.Contains(wikiTemplate, "zrouterx project") {
		t.Error("the article still names the project page in a link label")
	}
	// The wordmark must remain the way back, or removing the article link leaves
	// the wiki with no route to the project page at all.
	if !strings.Contains(wikiTemplate, `class="wordmark" href="index.html"`) {
		t.Error("the wordmark no longer links to the project page")
	}
}

// The nav disclosure is the whole responsive contract: above the breakpoint the
// sidebar is always open and the Menu button is not rendered; below it the
// sidebar is a hidden sheet and the button is the only way in. A template edit
// that drops either half produces a wiki with no navigation at all on a phone,
// which no other test would catch — every page would still render.
func TestWikiTemplateCarriesTheNavDisclosure(t *testing.T) {
	if !strings.Contains(wikiTemplate, `id="nav-open"`) {
		t.Error("template has no Menu button: a phone reader cannot open the nav")
	}
	// The sheet's close control is icon-only, so it needs its own accessible
	// name — the label "Close" used to supply it, and removing the label without
	// this would leave a screen reader announcing a bare button.
	if !strings.Contains(wikiTemplate, `aria-label="Close wiki navigation"`) {
		t.Error("sheet close button has no accessible name: it is icon-only")
	}
	if !strings.Contains(wikiTemplate, `class="wiki-sheet-close-icon" aria-hidden="true"`) {
		t.Error("the close glyph is not hidden: its name is announced twice")
	}
	if strings.Contains(wikiTemplate, `id="nav-close">Close</button>`) {
		t.Error("sheet close still shows a text label")
	}
	// The close control must come before the sheet title in the markup, since
	// flex row order puts it at the left edge where the reader looks first.
	head := wikiTemplate[strings.Index(wikiTemplate, `<div class="wiki-sheet-head">`):]
	head = head[:strings.Index(head, "</div>")]
	if strings.Index(head, `id="nav-close"`) > strings.Index(head, "<strong>") {
		t.Error("close button is not before the sheet title: it is not at the left edge")
	}
	if !strings.Contains(wikiTemplate, `id="wiki-side"`) {
		t.Error("template has no sidebar id: the button cannot reference it")
	}
	// aria-controls is what ties the two together for assistive tech; without it
	// the button announces nothing about what it opens.
	if !strings.Contains(wikiTemplate, `aria-controls="wiki-side"`) {
		t.Error("Menu button does not name the sheet it controls")
	}
	if !strings.Contains(wikiTemplate, `aria-expanded="false"`) {
		t.Error("Menu button has no aria-expanded: its state is unreadable")
	}
	// The sheet is hidden by transform, not display:none, so it can animate. The
	// visibility property is what actually removes it from the a11y tree and
	// from hit-testing while closed.
	if !strings.Contains(wikiTemplate, "visibility: hidden") {
		t.Error("closed sheet is not removed from the a11y tree")
	}
	// Escape must close it. A full-screen sheet with no keyboard exit traps a
	// keyboard user on every phone-width page.
	if !strings.Contains(wikiTemplate, `e.key === "Escape"`) {
		t.Error("Escape does not close the sheet")
	}
}

// The nav trigger lives in the header bar, not the article: a reader on a phone
// reaches for the bar first, and a trigger buried at the top of the content is
// found only after scrolling. The three project links are the secondary job, so
// they fold behind their own control once the bar is too narrow to hold both.
func TestNavTriggerLivesInTheHeaderBar(t *testing.T) {
	// The trigger must be inside the masthead, and it must be its first child —
	// before the wordmark — so it is the leftmost control on the bar.
	inner := wikiTemplate[strings.Index(wikiTemplate, `<div class="masthead-inner">`):]
	inner = inner[:strings.Index(inner, "</div>")]
	btnAt := strings.Index(inner, `id="nav-open"`)
	wordmarkAt := strings.Index(inner, `class="wordmark"`)
	if btnAt < 0 {
		t.Fatal("no Menu button in the masthead: a phone reader cannot open the nav")
	}
	if btnAt > wordmarkAt {
		t.Error("Menu button is not before the wordmark: it is not the leftmost control")
	}
	// The article must not carry a second copy. Two triggers for one sheet is
	// the duplicate-component failure, and the old one is easy to leave behind.
	if strings.Count(wikiTemplate, `id="nav-open"`) != 1 {
		t.Errorf("found %d Menu buttons, want exactly 1", strings.Count(wikiTemplate, `id="nav-open"`))
	}
	// The project links need an id, so the toggle can name what it controls.
	if !strings.Contains(wikiTemplate, `id="project-links"`) {
		t.Error("project links have no id: the toggle cannot reference them")
	}
	if !strings.Contains(wikiTemplate, `id="links-open"`) {
		t.Error("no toggle for the project links")
	}
	if !strings.Contains(wikiTemplate, `aria-controls="project-links"`) {
		t.Error("the links toggle does not name the list it controls")
	}
	// Both controls are icon-only, so each must carry an accessible name. Without
	// aria-label a screen reader announces "button" and nothing else, and the
	// whole navigation becomes unreachable for a blind reader on a phone.
	if !strings.Contains(wikiTemplate, `aria-label="Open wiki navigation"`) {
		t.Error("Menu button has no accessible name: it is icon-only")
	}
	if !strings.Contains(wikiTemplate, `aria-label="Show project links"`) {
		t.Error("links toggle has no accessible name: it is icon-only")
	}
	// The glyph itself must be hidden from assistive tech, or the name is read
	// twice — once as the aria-label and once as the character.
	if !strings.Contains(wikiTemplate, `class="wiki-menu-icon" aria-hidden="true"`) {
		t.Error("the menu glyph is not hidden: its name is announced twice")
	}
	if !strings.Contains(wikiTemplate, `class="wiki-links-icon" aria-hidden="true"`) {
		t.Error("the links glyph is not hidden: its name is announced twice")
	}
	// Neither button may show a text label any more.
	for _, label := range []string{"> Menu</span>", "> Links</span>"} {
		if strings.Contains(wikiTemplate, label) {
			t.Errorf("header button still shows a text label %q", label)
		}
	}
	// Both controls must be hidden above the breakpoint, where the sidebar is
	// already open and the links already have their row.
	if !strings.Contains(wikiTemplate, ".wiki-menu-btn,\n        .wiki-links-toggle {\n          display: inline-flex;") {
		t.Error("the two header controls are not revealed together at the breakpoint")
	}
	// The links must actually hide below it, or the toggle opens nothing.
	if !strings.Contains(wikiTemplate, ".masthead nav {\n          display: none;\n        }") {
		t.Error("the project links do not hide below the breakpoint: the toggle has nothing to show")
	}
	// Escape must close the links too, and focus must come back to the control.
	if !strings.Contains(wikiTemplate, "if (e.key === \"Escape\" && links.classList.contains(\"is-open\"))") {
		t.Error("Escape does not close the project links")
	}
}

// The search index must be reachable from every keystroke, which means the
// variable holding it has to outlive the fetch that fills it. It previously
// lived only as a parameter of render(), so the input handler threw a
// ReferenceError and search silently returned nothing on every page — a defect
// no render or CSS check can see, because the box still looks correct.
func TestSearchIndexIsInScopeForEveryKeystroke(t *testing.T) {
	// The closure variable that survives the fetch.
	if !strings.Contains(wikiTemplate, "var index = [];") {
		t.Error("no closure holds the search index: each keystroke has nothing to read")
	}
	// The fetch must fill that variable, not shadow it with a parameter of the
	// same name — a shadowed parameter is what broke it.
	if strings.Contains(wikiTemplate, ".then(function (index) {") {
		t.Error("fetch still shadows the index with a parameter of the same name")
	}
	if !strings.Contains(wikiTemplate, "index = data || [];") {
		t.Error("fetch does not assign the parsed index to the closure variable")
	}
	// render() takes the query only; a second argument is the old two-parameter
	// signature, and calling it that way passes the array where the string goes.
	if strings.Contains(wikiTemplate, "function render(index, q)") {
		t.Error("render() still declares the index as a parameter")
	}
	if strings.Contains(wikiTemplate, "render(index || [], q)") {
		t.Error("a caller still passes the index as render()'s first argument")
	}
	// Every call site must pass exactly one argument.
	for _, call := range []string{"render(query)", "render(q)"} {
		if !strings.Contains(wikiTemplate, call) {
			t.Errorf("no call site %q; search never renders", call)
		}
	}
}

// The wiki-main rule is the one that decides the article column's width, so the
// test looks for its declarations rather than a formatted block — a comment
// between the selector and min-width would otherwise read as a missing rule.
func wikiMainRule(t *testing.T) string {
	t.Helper()
	start := strings.Index(wikiTemplate, ".wiki-main {")
	if start < 0 {
		t.Fatal(".wiki-main has no CSS rule at all")
	}
	end := strings.Index(wikiTemplate[start:], "}")
	if end < 0 {
		t.Fatal(".wiki-main rule is never closed")
	}
	return wikiTemplate[start : start+end]
}

// The 68-character measure is a reading-comfort rule, so it applies wherever the
// column is wide enough to need it — including a tablet in portrait, which has no
// sidebar and therefore a column as wide as a desktop's (measured 696px, about 87
// characters per line, past the 45-75 range).
//
// Two properties of the rule are load-bearing and both were learned by breaking
// it:
//
//  1. It caps .wiki-main, the grid child — NOT .prose, its inner child. Capping
//     the inner child leaves the grid column sized to its content, so the cap
//     moves where the text wraps without ever changing how wide the page is.
//  2. It starts at 40rem, not at the top. Applied at every width it fought the
//     column on a phone and produced 272px of sideways overflow at 430px.
func TestReadingMeasureCannotWidenThePage(t *testing.T) {
	rule := wikiMainRule(t)
	if !strings.Contains(rule, "min-width: 0") {
		t.Error(".wiki-main has no min-width: 0, so a wide table pushes the shell open")
	}
	if !strings.Contains(rule, "max-width: 100%") {
		t.Error(".wiki-main has no width clamp")
	}
	if !strings.Contains(rule, "overflow-wrap: break-word") {
		t.Error(".wiki-main cannot break a long word, so it widens instead of wrapping")
	}
	// The cap must sit on the grid child, inside a min-width 40rem block.
	if !strings.Contains(wikiTemplate, "@media (min-width: 40rem) {\n        .wiki-main {\n          max-width: 68ch;\n        }") {
		t.Error("the 68ch measure is not capping .wiki-main inside a min-width 40rem block")
	}
	// A cap on .prose is the shape that leaves the column sized to its content.
	if strings.Contains(wikiTemplate, ".prose {\n        max-width: 68ch;\n      }") {
		t.Error("the measure caps .prose, so the grid column stays sized to its content")
	}
	// The project stylesheet must not carry the same cap: it has no sidebar and
	// would be narrowed for no reason.
	if strings.Contains(projectCSS, "max-width: 68ch") {
		t.Error("the project stylesheet also caps .prose at 68ch; it has no sidebar")
	}
}

// The sidebar hover is copied from the dashboard's own nav, so the wiki and the
// product read as one tool. This pins the parts that make it work: the label
// lifts to the main text colour (a background-only hover leaves it looking
// disabled), and the rail marker is what says the whole row is a target.
func TestWikiSidebarHoverMatchesDashboard(t *testing.T) {
	if !strings.Contains(wikiTemplate, ".wiki-side a:hover") {
		t.Fatal("sidebar rows have no hover rule")
	}
	// The lift must change the text colour, not only the background.
	block := wikiTemplate[strings.Index(wikiTemplate, ".wiki-side a:hover"):]
	block = block[:strings.Index(block, "}")]
	if !strings.Contains(block, "color: var(--text)") {
		t.Errorf("hover does not lift the label colour; the row reads as disabled:\n%s", block)
	}
	if !strings.Contains(block, "background: var(--bg-alt)") {
		t.Errorf("hover does not set the flat tint background:\n%s", block)
	}
	// The rail is the row affordance. Without it a reader aims at the words.
	if !strings.Contains(wikiTemplate, ".wiki-side a:hover::before") {
		t.Error("hover does not light the row rail")
	}
	// The rail must be declared with a transparent default, or it shows on every
	// row and marks nothing.
	if !strings.Contains(wikiTemplate, "background: transparent") {
		t.Error("rail has no transparent default, so it marks every row")
	}
	// Focus must be visible: keyboard users get no hover.
	if !strings.Contains(wikiTemplate, ".wiki-side a:focus-visible") {
		t.Error("sidebar rows have no focus ring")
	}
}

// wrapTables is what keeps a wide table from widening the page. It runs on the
// rendered HTML, so it must be idempotent — a table already inside the wrapper
// must not gain a second one, or the box grows on every build.
func TestWrapTablesIsIdempotentAndComplete(t *testing.T) {
	in := `<p>a</p><table><tr><td>x</td></tr></table><p>b</p><table><tr><td>y</td></tr></table>`
	once := wrapTables(in)
	twice := wrapTables(once)

	if !strings.Contains(once, `<div data-table-scroll><table>`) {
		t.Errorf("table was not wrapped: %q", once)
	}
	if strings.Count(once, "data-table-scroll") != 2 {
		t.Errorf("got %d wrappers for 2 tables, want 2", strings.Count(once, "data-table-scroll"))
	}
	if once != twice {
		t.Errorf("second pass changed the output, so wrappers nest:\n once: %q\ntwice: %q", once, twice)
	}
	// Content outside the tables must survive untouched.
	if !strings.Contains(once, "<p>a</p>") || !strings.Contains(once, "<p>b</p>") {
		t.Errorf("surrounding content was lost: %q", once)
	}
	// A page with no table must come back identical, not gain an empty wrapper.
	plain := "<p>no tables here</p>"
	if got := wrapTables(plain); got != plain {
		t.Errorf("plain page changed: %q", got)
	}
}

// An unclosed <table> must not panic or drop the rest of the page. The walk
// looks for the closing tag and stops when it cannot find one; the tail still
// has to be written out.
func TestWrapTablesSurvivesUnclosedTable(t *testing.T) {
	in := `<table><tr><td>x</td></tr><p>tail</p>`
	got := wrapTables(in)
	if !strings.Contains(got, "tail") {
		t.Errorf("tail was dropped: %q", got)
	}
	if !strings.Contains(got, "data-table-scroll") {
		t.Errorf("unclosed table was not wrapped: %q", got)
	}
}

// imageSize decides whether the browser can reserve the box before a lazy image
// arrives. A wrong width makes the page jump; a missing one silently drops the
// reservation. Both are checked against real bytes written to disk, not a mock,
// because the whole point is reading a real file header.
func TestImageSizeReadsRealHeaders(t *testing.T) {
	dir := t.TempDir()
	// A 1x1 PNG is the smallest valid IHDR the wiki can ship.
	png := filepath.Join(dir, "dot.png")
	if err := os.WriteFile(png, []byte{
		0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, // signature
		0, 0, 0, 13, 'I', 'H', 'D', 'R', // chunk length + type
		0, 0, 0x03, 0x20, // width 800
		0, 0, 0x02, 0x58, // height 600
		8, 6, 0, 0, 0, // bit depth, colour type, compression, filter, interlace
	}, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	w, h, ok := imageSize(png)
	if !ok || w != 800 || h != 600 {
		t.Errorf("imageSize(png) = %d, %d, %v; want 800, 600, true", w, h, ok)
	}
	// A WebP in the VP8X form the wiki's .webp screenshots use.
	webp := filepath.Join(dir, "shot.webp")
	if err := os.WriteFile(webp, make([]byte, 32), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	buf, err := os.ReadFile(webp)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	copy(buf[0:4], "RIFF")
	copy(buf[8:12], "WEBP")
	copy(buf[12:16], "VP8X")
	// Stamp a 1024x768 canvas: each dimension is 24-bit little-endian, stored as
	// value minus 1, at the offsets the reader above expects.
	for i, v := range []int{1023, 1023 >> 8, 1023 >> 16, 767, 767 >> 8, 767 >> 16} {
		buf[20+i] = byte(v)
	}
	if err := os.WriteFile(webp, buf, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if w, h, ok := imageSize(webp); !ok || w != 1024 || h != 768 {
		t.Errorf("imageSize(webp) = %d, %d, %v; want 1024, 768, true", w, h, ok)
	}
	// A missing file must not fail the build: the image renders without a
	// reserved box, which is a smaller defect than a page that never builds.
	if _, _, ok := imageSize(filepath.Join(dir, "absent.png")); ok {
		t.Error("imageSize() read a file that does not exist")
	}
	// A JPEG is not decoded; returning false is correct, not a failure.
	jpg := filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(jpg, []byte{0xFF, 0xD8, 0xFF, 0xE0}, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, _, ok := imageSize(jpg); ok {
		t.Error("imageSize() decoded a JPEG, which it does not support")
	}
}

// A wiki directory with no pages is a configuration error, not an empty site:
// publishing nothing would silently drop the documentation.
func TestGenerateWikiFailsWithoutPages(t *testing.T) {
	root := t.TempDir()
	wiki := filepath.Join(root, "wiki")
	if err := os.MkdirAll(wiki, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	err := generateWiki(wiki, filepath.Join(root, "_site"), "opixxme/zeroroute")
	if err == nil {
		t.Fatal("generateWiki() succeeded with no pages, want an error")
	}
}

// The index has to carry the page body, not only its headings. A term that lives
// in a paragraph and never gets a heading of its own must still find the page —
// otherwise searching for a documented feature returns nothing and the reader
// concludes the feature does not exist.
func TestSearchIndexCarriesBodyText(t *testing.T) {
	body := "The auto-ping scheduler keeps quota current without traffic.\n"
	got := searchableText(body)
	for _, want := range []string{"auto-ping", "scheduler", "quota"} {
		if !strings.Contains(got, want) {
			t.Errorf("searchableText() dropped %q: %q", want, got)
		}
	}
	// A heading line is not body text; it is indexed separately with its anchor.
	if strings.Contains(searchableText("# A heading\n\nBody.\n"), "a heading") {
		t.Error("searchableText() included a heading line")
	}
}

// A `#` line inside a fenced code block is content, not a heading: goldmark
// publishes no id for it, so indexing it yields an anchor no page carries and a
// search result that lands nowhere. Every wiki page carries shell and config
// samples, so this is the common case, not an edge case.
func TestHeadingsIgnoresFencedCode(t *testing.T) {
	got := headings(strings.Join([]string{
		"# Real Heading",
		"",
		"```bash",
		"# a comment inside a sample script",
		"PORT=20129 ./zrouterx",
		"```",
		"",
		"## Another Real Heading",
		"",
		"~~~",
		"# tilde-fenced comment",
		"~~~",
	}, "\n"))

	if len(got) != 2 {
		t.Fatalf("headings() returned %d entries, want 2: %+v", len(got), got)
	}
	if got[0].text != "Real Heading" || got[0].anchor != "real-heading" {
		t.Errorf("first = %+v, want {Real Heading real-heading}", got[0])
	}
	if got[1].text != "Another Real Heading" || got[1].anchor != "another-real-heading" {
		t.Errorf("second = %+v, want {Another Real Heading another-real-heading}", got[1])
	}
}

// Anchors in the index must be the ids goldmark publishes, or a search result
// links to the top of the page instead of the section it matched.
func TestAnchorIDMatchesGoldmarkOutput(t *testing.T) {
	root := t.TempDir()
	wiki := filepath.Join(root, "wiki")
	if err := os.MkdirAll(wiki, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	// A heading whose published id drops punctuation and lowercases.
	writeFixture(t, filepath.Join(wiki, "pg.md"), "---\ntitle: PG\n---\n\n# Usage & Analytics\n")
	out := filepath.Join(root, "_site")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := generateWiki(wiki, out, "opixxme/zeroroute"); err != nil {
		t.Fatalf("generateWiki: %v", err)
	}

	page := readFile(t, filepath.Join(out, "pg.html"))
	index := readFile(t, filepath.Join(out, "search-index.json"))

	// The id the renderer emitted for the <h1>. The search box also carries an
	// id, so the first id=" in the document is not the heading's.
	h1Start := strings.Index(page, "<h1")
	if h1Start < 0 {
		t.Fatal("rendered page has no <h1>")
	}
	rest := page[h1Start:]
	idStart := strings.Index(rest, `id="`)
	if idStart < 0 {
		t.Fatal("rendered <h1> has no id")
	}
	rest = rest[idStart+4:]
	idEnd := strings.Index(rest, `"`)
	publishedID := rest[:idEnd]

	if !strings.Contains(index, `"anchor":"`+publishedID+`"`) {
		t.Errorf("index anchor does not match published id %q", publishedID)
	}
}

// The wiki chrome carries the same brand as the project page: real icon files
// (the inline SVG data URI was never picked up by crawlers), the absolute
// og:image, and a nav link to the homepage that says "Home" — the wordmark
// points there too, but carries no name a reader or a screen reader can grab.
func TestWikiTemplateChrome(t *testing.T) {
	if strings.Contains(wikiTemplate, "data:image/svg") {
		t.Error("the wiki still carries the hardcoded SVG data-URI favicon")
	}
	for _, want := range []string{
		`<link rel="icon" href="favicon.ico" sizes="32x32" />`,
		`<link rel="icon" type="image/png" href="favicon-32x32.png" />`,
		`<link rel="apple-touch-icon" href="apple-touch-icon.png" />`,
	} {
		if !strings.Contains(wikiTemplate, want) {
			t.Errorf("wiki head is missing the favicon link %q", want)
		}
	}
	if !strings.Contains(wikiTemplate, `og:image" content="`+ogImageURL+`"`) {
		t.Errorf("wiki head is missing og:image with the absolute logo URL %s", ogImageURL)
	}
	if !strings.Contains(wikiTemplate, `href="index.html">Home</a>`) {
		t.Error("the wiki nav has no labeled Home link to the project page")
	}
	// Same brand as the project page: the shared ZeroRoute logo in the masthead and
	// the capitalized wordmark — no colored-letter plate, no lowercase name.
	if !strings.Contains(wikiTemplate, `src="logo-zeroroute-192.png"`) {
		t.Error("the wiki masthead does not use the shared ZeroRoute logo asset")
	}
	if !strings.Contains(wikiTemplate, `<span>ZeroRoute</span>`) {
		t.Error("the wiki wordmark text is not the capitalized brand spelling ZeroRoute")
	}
	if strings.Contains(wikiTemplate, `wordmark-mark" style="background:`) {
		t.Error("the wiki masthead still carries the colored-letter plate instead of the logo")
	}
	// The lazy+sized contract pages.yml enforces on every <img> applies to the
	// masthead logo on all 20 wiki pages too.
	logoAt := strings.Index(wikiTemplate, `src="logo-zeroroute-192.png"`)
	if logoAt < 0 {
		t.Fatal("the wiki masthead has no logo")
	}
	logoEnd := strings.Index(wikiTemplate[logoAt:], ">")
	logoTag := wikiTemplate[logoAt : logoAt+logoEnd]
	if !strings.Contains(logoTag, `loading="lazy"`) || !strings.Contains(logoTag, `width="192"`) || !strings.Contains(logoTag, `height="192"`) {
		t.Errorf("the wiki masthead logo is not lazy and sized: %s", logoTag)
	}
}
