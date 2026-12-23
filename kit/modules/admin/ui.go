package admin

// lightPalette is the light scheme of the panel. A theme with colours starts from it, so
// that the dark scheme does not leak into a brand palette.
const lightPalette = `  --bg: #f4f6fa; --surface: #fff; --side: #0f1b2d; --side-2: #16263d; --side-text: #c4cfdf; --side-muted: #7f8ea6;
  --text: #14213a; --muted: #6b7890; --line: #e4e8ef; --hover: #f3f5f9; --head: #fafbfd;
  --accent: #1e6fe8; --accent-hover: #1859bd; --on-accent: #fff; --accent-soft: #e8f0fd;
  --bad: #dc2626; --bad-soft: #fdecec; --good: #16a34a; --good-soft: #e7f6ec; --warn: #b45309; --warn-soft: #fdf3e3; --chip: #eef1f6;
  --shadow: 0 1px 2px rgba(16, 24, 40, .04);
`

// The panel is server rendered HTML with no external assets: an admin panel must open
// on a locked down network, and a page that needs a CDN does not.
//
// The sources are kept as text rather than as one parsed set: a template set cannot be
// cloned once it has executed, and each server parses its own pages.
const pageSrc = `
{{define "style"}}<style>
:root {
  color-scheme: light dark;
` + lightPalette + `}
@media (prefers-color-scheme: dark) {
  :root {
    --bg: #0e1014; --surface: #161920; --side: #0b1220; --side-2: #16263d; --side-text: #c4cfdf; --side-muted: #7f8ea6;
    --text: #e6e8ec; --muted: #9aa1ad; --line: #272c35; --hover: #1d2129; --head: #1a1e26;
    --accent: #6ea8ff; --accent-hover: #8dbbff; --on-accent: #0b1220; --accent-soft: #1a2436;
    --bad: #f87171; --bad-soft: #2a1618; --good: #4ade80; --good-soft: #132419; --warn: #fbbf24; --warn-soft: #2b2210; --chip: #222731;
    --shadow: none;
  }
}
* { box-sizing: border-box; }
html { -webkit-text-size-adjust: 100%; }
body { margin: 0; background: var(--bg); color: var(--text); font: 14px/1.5 system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; }
a { color: var(--accent); text-decoration: none; }
a:hover { text-decoration: underline; }
h1 { font-size: 1.5rem; font-weight: 700; letter-spacing: -.01em; margin: 0; }
h2 { font-size: 1.05rem; font-weight: 650; margin: 2rem 0 .75rem; }
p { margin: 0 0 .75rem; }
code { font: .85em/1.4 ui-monospace, SFMono-Regular, Menlo, monospace; background: var(--chip); padding: .1em .35em; border-radius: 4px; }
pre { font: .85em/1.5 ui-monospace, SFMono-Regular, Menlo, monospace; margin: 0 0 1rem; }
pre code, .secret code { background: none; padding: 0; }

.shell { display: grid; grid-template-columns: 248px minmax(0, 1fr); min-height: 100vh; }
.side { position: sticky; top: 0; height: 100vh; display: flex; flex-direction: column; gap: 1.1rem;
  padding: 1.25rem .85rem; background: var(--side); color: var(--side-text); }
.brand { display: flex; align-items: center; gap: .65rem; padding: .1rem .5rem .4rem; font-weight: 700; font-size: 1rem; word-break: break-word; color: var(--text); }
.side .brand { color: #fff; }
.brand .logo { flex: none; min-width: 30px; height: 30px; padding: 0 .3rem; border-radius: 8px; display: grid; place-items: center;
  background: var(--accent); color: #fff; font-size: 13px; font-weight: 800; letter-spacing: 0; }
.brand .caption { display: block; font-weight: 500; font-size: 11px; color: var(--side-muted); }
.side nav { display: flex; flex-direction: column; gap: 2px; flex: 1; overflow-y: auto; min-height: 0; }
.side nav .grp { font-size: 11px; text-transform: uppercase; letter-spacing: .08em; color: var(--side-muted); padding: .7rem .65rem .25rem; }
.side nav { scrollbar-width: thin; scrollbar-color: var(--side-2) transparent; }
.side nav::-webkit-scrollbar { width: 6px; height: 6px; }
.side nav::-webkit-scrollbar-track { background: transparent; }
.side nav::-webkit-scrollbar-thumb { background: var(--side-2); border-radius: 3px; }
.side nav::-webkit-scrollbar-thumb:hover { background: var(--side-muted); }
.side nav a { display: flex; align-items: center; gap: .65rem; padding: .5rem .65rem; border-radius: 8px; color: var(--side-text); font-weight: 500; text-decoration: none; }
.side nav a svg { width: 17px; height: 17px; opacity: .75; flex: none; }
.side nav a:hover { background: var(--side-2); }
.side nav a.on { background: var(--accent); color: var(--on-accent); }
.side nav a.on svg { opacity: 1; }
.side nav a .cnt { margin-left: auto; background: #e5532c; color: #fff; font-size: 11px; border-radius: 10px; padding: 0 7px; font-weight: 700; }
.me { display: flex; align-items: center; gap: .6rem; flex-wrap: wrap; padding: .85rem .5rem 0; border-top: 1px solid var(--side-2); }
.me .av { width: 32px; height: 32px; font-size: 12px; background: #2b3f5e; color: #fff; }
.me .who-me { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.me .email { color: #fff; font-weight: 600; font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.me .role { color: var(--side-muted); font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.me form { margin: 0; }
main { padding: 1.75rem 2.25rem 3rem; max-width: 1240px; min-width: 0; overflow-x: auto; }
.top { display: flex; align-items: center; gap: .75rem; margin-bottom: 1.25rem; }
.top .sp { flex: 1; }
.sub { color: var(--muted); margin-top: 2px; }
.crumbs { color: var(--muted); font-size: 13px; margin-bottom: 6px; }
.crumbs a { color: var(--muted); }

input, select, textarea { font: inherit; padding: .45rem .65rem; border: 1px solid var(--line); border-radius: 8px;
  background: var(--surface); color: inherit; min-width: 0; }
input:focus, select:focus, textarea:focus, button:focus-visible, .btn:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; border-color: var(--accent); }
input[type=checkbox] { width: auto; accent-color: var(--accent); }
button, .btn { display: inline-flex; align-items: center; gap: .4rem; font: inherit; font-weight: 600; padding: .5rem 1rem; border: 1px solid var(--accent);
  border-radius: 9px; background: var(--accent); color: var(--on-accent); cursor: pointer; white-space: nowrap; text-decoration: none; }
button:hover, .btn:hover { background: var(--accent-hover); border-color: var(--accent-hover); text-decoration: none; }
.btn.ghost { background: var(--surface); color: var(--text); border-color: var(--line); }
.btn.ghost:hover { background: var(--hover); border-color: var(--muted); }
.btn.sm { padding: .3rem .7rem; font-size: 13px; font-weight: 500; }
.btn.danger { color: var(--bad); }
/* Buttons inside tables and the sign out are secondary: a row of filled buttons shouts. */
td button, .me button { padding: .3rem .7rem; font-weight: 500; background: var(--surface); color: var(--text); border-color: var(--line); }
td button:hover, .me button:hover { background: var(--hover); border-color: var(--muted); }
.me button { background: transparent; color: var(--side-text); border-color: var(--side-2); }
.me button:hover { background: var(--side-2); border-color: var(--side-muted); }

table { width: 100%; border-collapse: separate; border-spacing: 0; background: var(--surface); border: 1px solid var(--line);
  border-radius: 14px; box-shadow: var(--shadow); margin-bottom: 1rem; }
th, td { text-align: left; padding: .7rem 1.1rem; border-bottom: 1px solid var(--line); vertical-align: middle; }
tr:last-child > td, tr:last-child > th { border-bottom: 0; }
th { font-weight: 600; color: var(--muted); font-size: 12px; background: var(--head); }
tr:first-child > th:first-child { border-top-left-radius: 14px; }
tr:first-child > th:last-child { border-top-right-radius: 14px; }
tbody tr:hover > td { background: var(--head); }
td.muted { white-space: nowrap; }
td > form + form { margin-top: .35rem; }
main > form { margin: 0 0 1rem; }
main > form > .muted { margin-left: .5rem; }

.banner { padding: .7rem 1rem; border: 1px solid transparent; border-left: 3px solid var(--good); border-radius: 8px;
  background: var(--good-soft); margin-bottom: 1.25rem; }
.banner.error { border-left-color: var(--bad); background: var(--bad-soft); }
.muted { color: var(--muted); }
.overridden { font-weight: 600; }
.row { display: flex; gap: .5rem; align-items: center; flex-wrap: wrap; }
.row > form { margin: 0; }
td.row { display: table-cell; }
td.row > form { display: inline-block; margin: 0 .35rem .35rem 0; }
.secret { padding: .85rem 1rem; border: 1px solid var(--line); border-radius: 10px; background: var(--surface);
  word-break: break-all; white-space: pre-wrap; overflow: auto; max-height: 32rem; }
.acts { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; justify-content: flex-end; }

.cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr)); gap: 1rem; margin-bottom: 1.4rem; }
.card { background: var(--surface); border: 1px solid var(--line); border-radius: 14px; padding: 1rem 1.15rem; box-shadow: var(--shadow); }
.card .label, .card .lbl { color: var(--muted); font-size: 13px; display: flex; align-items: center; gap: .5rem; }
.card .ic { width: 30px; height: 30px; border-radius: 8px; display: grid; place-items: center; background: var(--accent-soft); color: var(--accent); flex: none; }
.card .ic svg { width: 16px; height: 16px; }
.card .ic.good { background: var(--good-soft); color: var(--good); }
.card .ic.bad { background: var(--bad-soft); color: var(--bad); }
.card .ic.warn { background: var(--warn-soft); color: var(--warn); }
.card .value, .card .val { font-size: 1.75rem; font-weight: 700; margin-top: .45rem; letter-spacing: -.02em; }
.card .note { color: var(--muted); font-size: 12px; }
.up { color: var(--good); font-weight: 600; }

.panel { background: var(--surface); border: 1px solid var(--line); border-radius: 14px; box-shadow: var(--shadow); margin-bottom: 1.25rem; overflow: hidden; }
.panel-h { display: flex; align-items: center; flex-wrap: wrap; gap: .6rem; padding: .85rem 1.1rem; border-bottom: 1px solid var(--line); }
.panel-h h2 { font-size: 15px; margin: 0; font-weight: 650; }
.panel-h .sp { flex: 1; }
th a.sort { color: inherit; text-decoration: none; white-space: nowrap; }
th a.sort i { font-style: normal; color: var(--accent); }
tr.filters > th { padding: .4rem .6rem; font-weight: 400; background: var(--surface); }
tr.filters input, tr.filters select { width: 100%; padding: .3rem .45rem; font-size: 12px; }
.pager { display: flex; align-items: center; justify-content: center; gap: .9rem; padding: .8rem; color: var(--muted); font-size: 13px; }
.panel table { border: 0; border-radius: 0; box-shadow: none; margin: 0; }
.panel tr:first-child > th:first-child, .panel tr:first-child > th:last-child { border-radius: 0; }
.panel-b { padding: 1rem 1.1rem; }
.tabs { display: flex; gap: 4px; background: var(--chip); padding: 3px; border-radius: 9px; }
.tabs a { padding: 5px 12px; border-radius: 7px; color: var(--muted); font-weight: 500; font-size: 13px; text-decoration: none; }
.tabs a.on { background: var(--surface); color: var(--text); box-shadow: 0 1px 2px rgba(0, 0, 0, .08); }
.tabs a i { font-style: normal; color: var(--muted); margin-left: 4px; font-size: 12px; }
.search { display: flex; align-items: center; gap: .5rem; margin: 0; }
.search input { min-width: 15rem; }
.grid2 { display: grid; grid-template-columns: 1.1fr 1fr; gap: 1.25rem; align-items: start; }
.grid2 > .panel { margin-bottom: 1.25rem; }
.kv { display: grid; grid-template-columns: 150px minmax(0, 1fr); gap: .65rem 1rem; padding: 1rem 1.1rem; margin: 0; }
.kv dt { color: var(--muted); }
.kv dd { margin: 0; font-weight: 500; }
.who { display: flex; align-items: center; gap: .65rem; }
.who b { display: block; font-weight: 600; }
.who span { color: var(--muted); font-size: 12px; }
.av { width: 34px; height: 34px; border-radius: 50%; background: #2b3f5e; color: #fff; display: grid; place-items: center; font-weight: 700; font-size: 12px; flex: none; }
.pill { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; font-weight: 600; padding: 3px 9px; border-radius: 20px; white-space: nowrap; }
.pill::before { content: ""; width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.pill.ok { background: var(--good-soft); color: var(--good); }
.pill.no { background: var(--bad-soft); color: var(--bad); }
.pill.wa { background: var(--warn-soft); color: var(--warn); }
.pill.gr { background: var(--chip); color: var(--muted); }
.tag { display: inline-block; font-size: 12px; font-weight: 600; padding: 2px 8px; border-radius: 6px; background: var(--accent-soft); color: var(--accent); white-space: nowrap; }
.bar { height: 8px; border-radius: 4px; background: var(--chip); overflow: hidden; }
.bar i { display: block; height: 100%; background: var(--accent); }
.mini { display: flex; flex-direction: column; gap: .75rem; padding: 1rem 1.1rem; }
.mini .r { display: flex; justify-content: space-between; font-size: 13px; margin-bottom: 5px; }

.login-page { min-height: 100vh; display: grid; place-items: center; padding: 1.5rem 1rem; }
.login { width: 100%; max-width: 22rem; background: var(--surface); border: 1px solid var(--line); border-radius: 14px;
  padding: 2rem 1.75rem; box-shadow: 0 8px 24px rgba(16, 24, 40, .08); }
.login .brand { padding: 0; margin-bottom: 1.5rem; }
.login .brand .caption { color: var(--muted); }
.login h1 { font-size: 1.25rem; margin-bottom: 1rem; }
.login label { display: block; margin: 1rem 0 .35rem; font-weight: 550; }
.login input { width: 100%; }
.login button { margin-top: 1.5rem; width: 100%; padding: .6rem; justify-content: center; }

/* A phone: the sidebar becomes a bar on top, the menu scrolls sideways. */
@media (max-width: 760px) {
  .shell { grid-template-columns: minmax(0, 1fr); }
  .side { position: static; height: auto; flex-direction: row; flex-wrap: wrap; align-items: center; gap: .5rem .75rem;
    padding: .75rem 1rem; }
  .brand { padding: 0; }
  .side nav { order: 3; flex: 1 0 100%; flex-direction: row; overflow-x: auto; overflow-y: visible; gap: .25rem; margin: 0 -.25rem; }
  .side nav a { white-space: nowrap; }
  .side nav .grp { display: none; }
  .me { margin-left: auto; border-top: 0; padding: 0; flex-wrap: nowrap; min-width: 0; }
  .me .who-me { display: none; }
  main { padding: 1.25rem 1rem 2rem; }
  .top { flex-wrap: wrap; }
  .cards, .grid2 { grid-template-columns: minmax(0, 1fr); }
  .kv { grid-template-columns: minmax(0, 1fr); gap: .15rem; }
  .kv dd { margin-bottom: .5rem; }
  /* A wide table scrolls on its own instead of squeezing every cell into a column. */
  table { display: block; overflow-x: auto; }
  th, td { white-space: nowrap; }
  h1 { font-size: 1.3rem; }
}
{{themeCSS}}</style>{{end}}

{{define "layout"}}<!doctype html>
<html lang="{{lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} — {{.Service}}</title>
{{template "style"}}
</head>
<body class="shell">
<aside class="side">
  <div class="brand"><span class="logo">{{.Logo}}</span><div>{{if .Brand}}<span class="brand-name">{{.Brand}}</span>{{with .Caption}} <span class="caption">{{.}}</span>{{end}}{{else}}{{.Service}}{{end}}</div></div>
  <nav>
    {{- range .Nav}}{{if .Sep}}<span class="sep" role="separator"></span>{{end}}{{with .Group}}<div class="grp">{{.}}</div>{{end}}<a href="{{.Path}}"{{if .Active}} class="on"{{end}}>{{.Icon}}{{.Title}}{{if .Count}}<span class="cnt">{{.Count}}</span>{{end}}</a>{{end}}
  </nav>
  <div class="me">
    <span class="av">{{.Initials}}</span>
    <div class="who-me"><span class="email" title="{{.User.Name}}">{{.User.Name}}</span>{{if .User.Roles}}<span class="role">{{range $i, $r := .User.Roles}}{{if $i}}, {{end}}{{$r}}{{end}}</span>{{end}}</div>
    <form method="post" action="/logout">
      <input type="hidden" name="csrf" value="{{.CSRF}}">
      <button>{{t "Sign out"}}</button>
    </form>
  </div>
</aside>
<main>
{{with .Data.Header}}{{.}}{{else}}<div class="top"><div><h1>{{.Title}}</h1></div></div>{{end}}
{{- with .Message}}<p class="banner">{{.}}</p>{{end}}
{{- with .Error}}<p class="banner error">{{.}}</p>{{end}}
{{template "content" .}}
</main>
</body>
</html>{{end}}

{{define "login"}}<!doctype html>
<html lang="{{lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{t "Sign in"}} — {{.Service}}</title>
{{template "style"}}
</head>
<body class="login-page">
<div class="login">
<div class="brand"><span class="logo">{{.Logo}}</span><div>{{if .Brand}}<span class="brand-name">{{.Brand}}</span>{{with .Caption}} <span class="caption">{{.}}</span>{{end}}{{else}}{{.Service}}{{end}}</div></div>
<h1>{{t "Sign in"}}</h1>
{{- with .Error}}<p class="banner error">{{.}}</p>{{end}}
<form method="post">
  <input type="hidden" name="next" value="{{.Next}}">
  <label for="login">{{t "Login"}}</label>
  <input id="login" name="login" type="text" autocomplete="username" autofocus required>
  <label for="password">{{t "Password"}}</label>
  <input id="password" name="password" type="password" autocomplete="current-password" required>
  <button>{{t "Sign in"}}</button>
</form>
</div>
</body>
</html>{{end}}

`

// Every page is one template that fills the content block of the layout.
var contentTemplates = map[string]string{
	"index": `
<p class="muted">{{t "Signed in as"}} {{.User.Name}}{{if .User.Roles}}, {{t "roles"}}: {{range $i, $r := .User.Roles}}{{if $i}}, {{end}}<code>{{$r}}</code>{{end}}{{end}}.</p>
{{range .Data.Blocks}}{{.}}{{end}}
<div class="cards">
  <div class="card">
    <div class="lbl"><span class="ic">{{icon "gear"}}</span>{{t "Business settings"}}</div>
    {{if .Data.HasSettings}}<div class="val">{{.Data.Settings}}</div><div class="note">{{t "changed"}}: {{.Data.Overrides}}</div>
    {{else}}<div class="note">{{t "the settings module is off"}}</div>{{end}}
  </div>
  <div class="card">
    <div class="lbl"><span class="ic">{{icon "users"}}</span>{{t "Accounts"}}</div>
    <div class="val">{{.Data.Users}}</div>
  </div>
</div>
<h2>{{t "Recent actions"}}</h2>
{{template "audit-table" .Data.Audit}}
`,
	"settings": `
{{if not .Data.Groups}}<p class="muted">{{t "The project has no business settings: describe them in settings.yaml."}}</p>{{end}}
{{range .Data.Groups}}
<h2>{{.Name}}</h2>
{{with .Description}}<p class="muted">{{.}}</p>{{end}}
<table>
  <tr><th>{{t "Setting"}}</th><th>{{t "Value"}}</th><th>{{t "Default"}}</th><th></th></tr>
  {{range .Values}}{{$v := .}}
  <tr>
    <td><code>{{.Name}}</code>{{with .Title}}<div>{{.}}</div>{{end}}{{with .Description}}<div class="muted">{{.}}</div>{{end}}{{if .RequiresRestart}}<div class="muted">{{t "applies after a restart"}}</div>{{end}}</td>
    <td>
      <form method="post" action="/settings/set" class="row">
        <input type="hidden" name="csrf" value="{{$.CSRF}}">
        <input type="hidden" name="key" value="{{.Key}}">
        {{if eq (printf "%s" .Kind) "bool"}}
          <select name="value">
            <option value="true"{{if eq .Value "true"}} selected{{end}}>true</option>
            <option value="false"{{if eq .Value "false"}} selected{{end}}>false</option>
          </select>
        {{else if .Options}}
          <select name="value">{{range .Options}}<option value="{{.}}"{{if eq . $v.Value}} selected{{end}}>{{.}}</option>{{end}}</select>
        {{else}}
          <input name="value" value="{{.Value}}" size="18">
        {{end}}
        <button>{{t "Save"}}</button>
      </form>
    </td>
    <td class="muted"><code>{{.Default}}</code>{{if or .Min .Max}}<div>{{with .Min}}{{t "min"}} {{.}}{{end}} {{with .Max}}{{t "max"}} {{.}}{{end}}</div>{{end}}</td>
    <td>
      {{if .Overridden}}
      <form method="post" action="/settings/reset">
        <input type="hidden" name="csrf" value="{{$.CSRF}}">
        <input type="hidden" name="key" value="{{.Key}}">
        <button>{{t "Reset"}}</button>
      </form>
      {{end}}
    </td>
  </tr>
  {{end}}
</table>
{{end}}
`,
	"users": `
<style>
fieldset.roles { border: 0; padding: 0; margin: 0; display: flex; flex-direction: column; gap: .35rem; flex-basis: 100%; }
label.role { display: flex; flex-wrap: wrap; gap: .1rem .5rem; align-items: baseline; font-size: .9rem; }
details.edit { text-align: left; }
details.edit > summary { cursor: pointer; list-style: none; display: inline-flex; }
details.edit > summary::-webkit-details-marker { display: none; }
details.edit[open] { flex-basis: 100%; }
details.edit .row { margin-top: .6rem; }
.acts form { margin: 0; }
</style>
<div class="panel">
  <div class="panel-h">
    <div class="tabs">{{range .Data.Tabs}}<a href="{{.Href}}"{{if .Active}} class="on"{{end}}>{{.Title}}{{if .Count}}<i>{{.Count}}</i>{{end}}</a>{{end}}</div>
    <div class="sp"></div>
    <form class="search" method="get" action="/users">
      {{icon "search"}}
      {{if .Data.Role}}<input type="hidden" name="role" value="{{.Data.Role}}">{{end}}
      <input type="search" name="q" value="{{.Data.Q}}" placeholder="{{.Data.SearchPlaceholder}}">
    </form>
  </div>
  <table>
    <thead><tr><th>{{t "Account"}}</th><th>{{t "Roles"}}</th><th>{{t "State"}}</th><th>{{t "Last sign in"}}</th><th></th></tr></thead>
    <tbody>
    {{range .Data.Users}}
    <tr>
      <td>{{.Person}}</td>
      <td>{{range .Roles}}<span class="tag">{{.}}</span> {{end}}</td>
      <td>{{if .Disabled}}<span class="pill no">{{t "Disabled"}}</span>{{else}}<span class="pill ok">{{t "Active"}}</span>{{end}}</td>
      <td class="muted">{{.LastSeen}}</td>
      <td>
        {{if .ReadOnly}}<span class="muted">{{t "admin account"}}</span>{{else}}
        <div class="acts">
          <form method="post" action="/users/toggle">
            <input type="hidden" name="csrf" value="{{$.CSRF}}">
            <input type="hidden" name="id" value="{{.ID}}">
            <button class="btn ghost sm">{{if .Disabled}}{{t "Enable"}}{{else}}{{t "Disable"}}{{end}}</button>
          </form>
          <form method="post" action="/users/delete">
            <input type="hidden" name="csrf" value="{{$.CSRF}}">
            <input type="hidden" name="id" value="{{.ID}}">
            <button class="btn ghost sm danger">{{t "Delete"}}</button>
          </form>
        <details class="edit">
          <summary><span class="btn ghost sm">{{t "Edit"}}</span></summary>
          <form method="post" action="/users/update" class="row">
            <input type="hidden" name="csrf" value="{{$.CSRF}}">
            <input type="hidden" name="id" value="{{.ID}}">
            <input name="email" type="text" value="{{.Email}}" placeholder="{{t "email"}}">
            <input name="phone" type="text" value="{{.Phone}}" placeholder="{{t "phone"}}">
            <input name="username" type="text" value="{{.Username}}" placeholder="{{t "username"}}">
            <input type="hidden" name="roles_form" value="1">
            {{template "role-boxes" .Choices}}
            <button>{{t "Save"}}</button>
          </form>
        </details>
        </div>
        {{end}}
      </td>
    </tr>
    {{else}}
    <tr><td class="muted" colspan="5">{{t "No accounts found."}}</td></tr>
    {{end}}
    </tbody>
  </table>
</div>

<h2>{{t "Roles"}}</h2>
<p class="muted">{{t "An account gets access to the pages of the roles it has. Tick the roles when you add or edit an account."}}</p>
<div class="panel">
<table>
  <tr><th>{{t "Role"}}</th><th>{{t "What it is for"}}</th><th>{{t "Pages"}}</th></tr>
  {{range .Data.Catalog}}
  <tr>
    <td><code>{{.Name}}</code></td>
    <td>{{if .Description}}{{.Description}}{{else}}<span class="muted">{{t "no description"}}</span>{{end}}</td>
    <td>{{range $i, $p := .Pages}}{{if $i}}, {{end}}{{$p}}{{end}}</td>
  </tr>
  {{end}}
</table>
</div>

<h2 id="add">{{t "Add an account"}}</h2>
<form method="post" action="/users/create" class="row">
  <input type="hidden" name="csrf" value="{{.CSRF}}">
  <input name="email" type="text" placeholder="{{t "email"}}">
  <input name="phone" type="text" placeholder="{{t "phone"}}">
  <input name="username" type="text" placeholder="{{t "username"}}">
  <input name="password" type="password" placeholder="{{t "password"}}" required>
  {{template "role-boxes" .Data.NewChoices}}
  <button>{{t "Add"}}</button>
</form>
`,
	"audit": `
{{template "audit-table" .Data.Entries}}
{{if .Data.Next}}<p><a href="/audit?before={{.Data.Next}}">{{t "Older"}}</a></p>{{end}}
`,
	"project": `{{.Data.Body}}`,
	"forbidden": `
<p>{{t "The page needs a role this account does not have."}}</p>
`,
}

const roleBoxesTmpl = `
{{define "role-boxes"}}
<fieldset class="roles">
  {{range .}}
  <label class="role">
    <input type="checkbox" name="roles" value="{{.Name}}"{{if .Checked}} checked{{end}}>
    <code>{{.Name}}</code>{{if .Unknown}} <span class="muted">({{t "unknown role"}})</span>{{end}}
    {{if .Description}}<span class="muted">{{.Description}}</span>{{end}}
    {{if .Pages}}<span class="muted">{{t "Pages"}}: {{range $i, $p := .Pages}}{{if $i}}, {{end}}{{$p}}{{end}}</span>{{end}}
  </label>
  {{end}}
</fieldset>
{{end}}
`

const auditTableTmpl = `
{{define "audit-table"}}
{{if not .}}<p class="muted">{{t "No records."}}</p>{{else}}
<table>
  <tr><th>{{t "When"}}</th><th>{{t "Who"}}</th><th>{{t "What"}}</th><th>{{t "Target"}}</th><th>{{t "Details"}}</th><th>{{t "Address"}}</th></tr>
  {{range .}}
  <tr>
    <td class="muted">{{.At.Format "2006-01-02 15:04:05"}}</td>
    <td>{{.Actor}}</td>
    <td><code>{{.Action}}</code></td>
    <td><code>{{.Target}}</code></td>
    <td>{{.Details}}</td>
    <td class="muted">{{.IP}}</td>
  </tr>
  {{end}}
</table>
{{end}}
{{end}}
`
