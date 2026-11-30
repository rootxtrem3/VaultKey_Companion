package ui

import "strings"

// themeCSS is intentionally small: colors, spacing, typography, borders, and
// focus states. There are no gradients, shadows, glows, or decorative motion.
const themeCSS = `
window,
window.background {
  background-color: #0d1117;
  color: #e6edf3;
}

headerbar {
  background-color: #111820;
  background-image: none;
  border-bottom: 1px solid #202932;
  min-height: 46px;
  padding: 0 10px;
}

headerbar .title {
  font-weight: 600;
  font-size: 13px;
}

.product-name {
  font-weight: 600;
  font-size: 13px;
  color: #e6edf3;
}

.product-sub {
  font-size: 11px;
  color: #687582;
}

.simulation-banner {
  background-color: #1d1a13;
  border-bottom: 1px solid #5b4b2c;
  padding: 7px 14px;
  color: #d5b575;
}

.simulation-text {
  color: #d5b575;
  font-size: 12px;
}

.nav-rail {
  background-color: transparent;
  border: none;
  padding: 2px 0;
}

.reference-sidebar {
  background-color: #1d1b20;
  border-right: 1px solid #49454f;
  padding: 16px 12px 12px;
}

paned > separator.wide {
  background-color: #49454f;
  min-width: 5px;
}

paned > separator.wide:hover {
  background-color: #d0bcff;
}

.sidebar-brand {
  min-height: 48px;
  padding: 2px 4px;
}

.brand-mark {
  min-width: 42px;
  min-height: 42px;
  border-radius: 14px;
  background-color: #4f378b;
  color: #eaddff;
  font-weight: 800;
  font-size: 14px;
}

.brand-title {
  color: #e6e0e9;
  font-size: 15px;
  font-weight: 700;
}

.brand-subtitle {
  color: #cac4d0;
  font-size: 9px;
  letter-spacing: 0.07em;
}

.sidebar-device-card {
  background-color: #211f26;
  border: 1px solid #49454f;
  border-radius: 22px;
  padding: 12px;
  color: #d0bcff;
}

.sidebar-device-title {
  color: #e6e0e9;
  font-size: 12px;
  font-weight: 650;
}

.sidebar-device-status {
  color: #cac4d0;
  font-size: 11px;
}

.reference-sidebar.collapsed .sidebar-brand,
.reference-sidebar.collapsed .sidebar-device-card {
  padding-left: 0;
  padding-right: 0;
  justify-content: center;
}

.reference-sidebar.collapsed .sidebar-brand {
  justify-content: center;
}

.reference-sidebar.collapsed .sidebar-brand button {
  min-width: 40px;
  min-height: 40px;
  padding: 0;
}

.reference-sidebar.collapsed .nav-item {
  justify-content: center;
  padding: 10px 0;
}

.reference-sidebar.collapsed row.nav-row:selected {
  border-left-color: transparent;
  border-radius: 18px;
}

.nav-section {
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.09em;
  color: #687582;
  margin: 8px 10px 4px 10px;
}

row.nav-row {
  border-radius: 18px;
  border-left: 0 solid transparent;
  padding: 0;
  margin: 1px 0;
}

row.nav-row:hover {
  background-color: #2b2930;
}

row.nav-row:selected {
  background-color: #4a4458;
}

.nav-item {
  padding: 9px 12px;
  border-radius: 18px;
  font-size: 13px;
  color: #cac4d0;
}

row.nav-row:selected .nav-item {
  color: #e6edf3;
}

.nav-icon {
  color: #cac4d0;
}

row.nav-row:selected .nav-icon {
  color: #eaddff;
}

row.nav-row:selected .nav-label {
  color: #eaddff;
  font-weight: 600;
}

.page {
  background-color: #0d1117;
}

.page-title {
  font-size: 18px;
  font-weight: 600;
  color: #e6edf3;
}

.page-subtitle {
  font-size: 12px;
  color: #9aa6b2;
}

.overview-hero {
  background-color: #151e25;
  border: 1px solid #2a3943;
  border-radius: 10px;
  padding: 18px;
}

.overview-hero-icon {
  color: #8bcbb8;
  margin: 2px 4px 0 0;
}

.overview-hero-title {
  color: #e6edf3;
  font-size: 19px;
  font-weight: 650;
}

.overview-hero-copy,
.overview-device-copy {
  color: #9aa6b2;
  font-size: 13px;
}

.overview-stats {
  margin-top: 2px;
  margin-bottom: 2px;
}

.overview-card,
.overview-device,
.overview-next {
  background-color: #111820;
  border: 1px solid #202932;
  border-radius: 8px;
  padding: 14px;
}

.overview-stat-label {
  color: #788692;
  font-size: 10px;
  font-weight: 650;
  letter-spacing: 0.08em;
}

.overview-stat-value {
  color: #e6edf3;
  font-size: 15px;
  font-weight: 600;
}

.overview-device-title {
  color: #e6edf3;
  font-size: 14px;
  font-weight: 600;
}

.overview-next {
  background-color: #14211f;
  border-color: #29433d;
}

.overview-next-copy {
  color: #d6e6e1;
  font-size: 13px;
}

.overview-details {
  color: #9aa6b2;
  font-size: 12px;
}

.section-title {
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.09em;
  color: #687582;
  margin-top: 18px;
  margin-bottom: 2px;
}

.field-label {
  font-size: 12px;
  color: #9aa6b2;
}

.field-value {
  font-size: 12px;
  color: #e6edf3;
}

.field-muted {
  color: #687582;
}

.mono {
  font-family: "DejaVu Sans Mono", "Liberation Mono", monospace;
  font-size: 12px;
}

.muted {
  color: #687582;
}

.secondary {
  color: #9aa6b2;
}

.accent {
  color: #8bcbb8;
}

.success {
  color: #82b99a;
}

.warning {
  color: #d5b575;
}

.error-text {
  color: #d98282;
}

.status-label {
  font-size: 12px;
  color: #9aa6b2;
}

.status-icon-disconnected {
  color: #687582;
}

.status-icon-active {
  color: #8bcbb8;
}

.status-icon-warning {
  color: #d5b575;
}

.status-icon-error {
  color: #d98282;
}

.inline-error {
  background-color: #1a1214;
  border: 1px solid #4a2f33;
  border-radius: 4px;
  padding: 8px 10px;
}

.notice {
  background-color: #111820;
  border: 1px solid #28323c;
  border-radius: 4px;
  padding: 8px 10px;
}

.activity-row {
  border-bottom: 1px solid #49454f;
  padding: 12px 8px;
}

.activity-ok { color: #9cd698; }
.activity-error { color: #ffb4ab; }

.separator {
  background-color: #202932;
  min-height: 1px;
}

button {
  background-color: #161d25;
  background-image: none;
  border: 1px solid #28323c;
  border-radius: 5px;
  color: #e6edf3;
  min-height: 28px;
  padding: 3px 10px;
  box-shadow: none;
}

button:hover {
  background-color: #1b242e;
}

button:active {
  background-color: #202932;
}

button:disabled {
  color: #687582;
  background-color: #111820;
  border-color: #202932;
}

button.primary {
  background-color: #8bcbb8;
  border-color: #8bcbb8;
  color: #0d1117;
  font-weight: 600;
}

button.primary:hover {
  background-color: #9ad6c4;
}

button.primary:disabled {
  background-color: #28323c;
  border-color: #28323c;
  color: #9aa6b2;
}

button.danger {
  color: #d98282;
  border-color: #4a2f33;
}

button.danger:hover {
  background-color: #24191b;
}

entry,
searchentry {
  background-color: #0d1117;
  background-image: none;
  border: 1px solid #28323c;
  border-radius: 4px;
  color: #e6edf3;
  min-height: 30px;
  padding: 2px 8px;
}

entry:focus,
searchentry:focus {
  border-color: #8bcbb8;
}

entry selection {
  background-color: #2f4f47;
  color: #e6edf3;
}

list {
  background-color: transparent;
}

list > row {
  background-color: transparent;
  border-radius: 4px;
}

list > row:hover {
  background-color: #161d25;
}

list > row:selected {
  background-color: #1b242e;
}

.detail-pane {
  background-color: #111820;
  border-left: 1px solid #202932;
  padding: 16px 18px;
}

.list-pane {
  background-color: #0d1117;
}

.empty-title {
  font-size: 13px;
  color: #9aa6b2;
}

.empty-detail {
  font-size: 12px;
  color: #687582;
}

switch {
  background-color: #161d25;
  border: 1px solid #28323c;
  border-radius: 10px;
  min-width: 38px;
  min-height: 20px;
}

switch:checked {
  background-color: #8bcbb8;
  border-color: #8bcbb8;
}

switch > slider {
  background-color: #9aa6b2;
  border-radius: 8px;
  min-width: 16px;
  min-height: 16px;
}

switch:checked > slider {
  background-color: #0d1117;
}

spinbutton {
  background-color: #0d1117;
  border: 1px solid #28323c;
  border-radius: 4px;
  color: #e6edf3;
}

dropdown {
  background-color: #0d1117;
  border: 1px solid #28323c;
  border-radius: 4px;
  color: #e6edf3;
}

progressbar trough {
  background-color: #161d25;
  border: 1px solid #202932;
  border-radius: 3px;
  min-height: 5px;
}

progressbar progress {
  background-color: #8bcbb8;
  border-radius: 3px;
  min-height: 5px;
}

scrolledwindow {
  border: none;
}

scrollbar {
  background-color: transparent;
}

scrollbar slider {
  background-color: #28323c;
  border-radius: 3px;
  min-width: 6px;
  min-height: 6px;
}

tooltip {
  background-color: #161d25;
  color: #e6edf3;
  border: 1px solid #28323c;
  border-radius: 4px;
  padding: 5px 7px;
}

.dialog-body {
  padding: 16px;
}

.dialog-title {
  font-size: 15px;
  font-weight: 600;
}

.expander-title {
  font-size: 11px;
  color: #9aa6b2;
}

textview {
  background-color: #0d1117;
  color: #9aa6b2;
  border: 1px solid #202932;
  border-radius: 4px;
}

*:focus-visible {
  outline: 1px solid #8bcbb8;
  outline-offset: -1px;
}

label.dim {
  color: #687582;
}

`

// material3GTKCSS maps the existing GTK stylesheet to the reference's default
// dark amethyst tokens while retaining native GTK widgets and accessibility.
func material3GTKCSS() string {
	return strings.NewReplacer(
		"#0d1117", "#141218",
		"#0b0f14", "#141218",
		"#111820", "#211f26",
		"#151e25", "#211f26",
		"#161d25", "#2b2930",
		"#1b242e", "#4a4458",
		"#202932", "#49454f",
		"#28323c", "#49454f",
		"#2a3943", "#49454f",
		"#314251", "#49454f",
		"#e6edf3", "#e6e0e9",
		"#9aa6b2", "#cac4d0",
		"#687582", "#938f99",
		"#8bcbb8", "#d0bcff",
		"#9ad6c4", "#eaddff",
		"#82b99a", "#9cd698",
		"#d5b575", "#f4c37d",
		"#d98282", "#ffb4ab",
		"#1d1a13", "#211f26",
		"#5b4b2c", "#633b48",
		"#4a2f33", "#633b48",
		"border-radius: 4px", "border-radius: 6px",
		"border-radius: 5px", "border-radius: 10px",
		"border-radius: 8px", "border-radius: 16px",
		"border-radius: 10px", "border-radius: 22px",
		"border-radius: 12px", "border-radius: 22px",
		"border-radius: 18px", "border-radius: 28px",
	).Replace(themeCSS)
}
