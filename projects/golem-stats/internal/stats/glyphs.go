package stats

// glyph is how an achievement is drawn.
type glyph struct {
	// icon is the name of the Lucide icon that shapes is a copy of.
	icon string
	// shapes are SVG elements in a square of glyphBox, drawn as lines.
	shapes string
	// symbol stands for the badge in a terminal. It is one column wide and not
	// an emoji, which a terminal would draw in colours of its own.
	symbol string
}

// glyphs has one glyph for each id of an achievement. The shapes come from
// Lucide 1.51.0; ATTRIBUTIONS.md has the licence, and has to name every icon.
var glyphs = map[string]glyph{
	IDTenInARow: {
		icon:   "flame",
		symbol: "≡",
		shapes: `<path d="M12 3q1 4 4 6.5t3 5.5a1 1 0 0 1-14 0 5 5 0 0 1 1-3 1 1 0 0 0 5 0c0-2-1.5-3-1.5-5q0-2 2.5-4"/>`,
	},
	IDQuickFix: {
		icon:   "wrench",
		symbol: "↯",
		shapes: `<path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.106-3.105c.32-.322.863-.22.983.218a6 6 0 0 1-8.259 7.057l-7.91 7.91a1 1 0 0 1-2.999-3l7.91-7.91a6 6 0 0 1 7.057-8.259c.438.12.54.662.219.984z"/>`,
	},
	IDSpringCleaning: {
		icon:   "brush-cleaning",
		symbol: "❀",
		shapes: `<path d="m16 22-1-4"/>` +
			`<path d="M19 14a1 1 0 0 0 1-1v-1a2 2 0 0 0-2-2h-3a1 1 0 0 1-1-1V4a2 2 0 0 0-4 0v5a1 1 0 0 1-1 1H6a2 2 0 0 0-2 2v1a1 1 0 0 0 1 1"/>` +
			`<path d="M19 14H5l-1.973 6.767A1 1 0 0 0 4 22h16a1 1 0 0 0 .973-1.233z"/>` +
			`<path d="m8 22 1-4"/>`,
	},
	IDGolemKeeper: {
		icon:   "bot",
		symbol: "♜",
		shapes: `<path d="M12 8V4H8"/>` +
			`<rect width="16" height="12" x="4" y="8" rx="2" ry="2"/>` +
			`<path d="M2 14h2"/>` +
			`<path d="M20 14h2"/>` +
			`<path d="M15 13v2"/>` +
			`<path d="M9 13v2"/>`,
	},
	IDFirstTry: {
		icon:   "target",
		symbol: "◎",
		shapes: `<circle cx="12" cy="12" r="10"/>` +
			`<circle cx="12" cy="12" r="6"/>` +
			`<circle cx="12" cy="12" r="2"/>`,
	},
	IDUnderAMinute: {
		icon:   "timer",
		symbol: "◔",
		shapes: `<line x1="10" x2="14" y1="2" y2="2"/>` +
			`<line x1="12" x2="15" y1="14" y2="11"/>` +
			`<circle cx="12" cy="14" r="8"/>`,
	},
	IDFlakeHunter: {
		icon:   "snowflake",
		symbol: "❅",
		shapes: `<path d="m10 20-1.25-2.5L6 18"/>` +
			`<path d="M10 4 8.75 6.5 6 6"/>` +
			`<path d="m14 20 1.25-2.5L18 18"/>` +
			`<path d="m14 4 1.25 2.5L18 6"/>` +
			`<path d="m17 21-3-6h-4"/>` +
			`<path d="m17 3-3 6 1.5 3"/>` +
			`<path d="M2 12h6.5L10 9"/>` +
			`<path d="m20 10-1.5 2 1.5 2"/>` +
			`<path d="M22 12h-6.5L14 15"/>` +
			`<path d="m4 10 1.5 2L4 14"/>` +
			`<path d="m7 21 3-6-1.5-3"/>` +
			`<path d="m7 3 3 6h4"/>`,
	},
	IDNightOwl: {
		icon:   "moon-star",
		symbol: "☾",
		shapes: `<path d="M18 5h4"/>` +
			`<path d="M20 3v4"/>` +
			`<path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401"/>`,
	},
	IDEarlyBird: {
		icon:   "bird",
		symbol: "☼",
		shapes: `<path d="M16 7h.01"/>` +
			`<path d="M3.4 18H12a8 8 0 0 0 8-8V7a4 4 0 0 0-7.28-2.3L2 20"/>` +
			`<path d="m20 7 2 .5-2 .5"/>` +
			`<path d="M10 18v3"/>` +
			`<path d="M14 17.75V21"/>` +
			`<path d="M7 18a6 6 0 0 0 3.84-10.61"/>`,
	},
	IDDailyDriver: {
		icon:   "calendar-check",
		symbol: "▦",
		shapes: `<path d="M8 2v3"/>` +
			`<path d="M16 2v3"/>` +
			`<rect x="3" y="3" width="18" height="18" rx="2" ry="2"/>` +
			`<path d="M3 9h18"/>` +
			`<path d="m9 15 2 2 4-4"/>`,
	},
	IDFullHouse: {
		icon:   "house",
		symbol: "⌂",
		shapes: `<path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8"/>` +
			`<path d="M3 10a2 2 0 0 1 .709-1.528l7-6a2 2 0 0 1 2.582 0l7 6A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`,
	},
	IDComeback: {
		icon:   "undo-2",
		symbol: "↺",
		shapes: `<path d="M9 14 4 9l5-5"/>` +
			`<path d="M4 9h10.5a5.5 5.5 0 0 1 5.5 5.5a5.5 5.5 0 0 1-5.5 5.5H11"/>`,
	},
	IDUpToDate: {
		icon:   "circle-arrow-up",
		symbol: "⇧",
		shapes: `<circle cx="12" cy="12" r="10"/>` +
			`<path d="m16 12-4-4-4 4"/>` +
			`<path d="M12 16V8"/>`,
	},
	IDPolyglot: {
		icon:   "languages",
		symbol: "❝",
		shapes: `<path d="m5 8 6 6"/>` +
			`<path d="m4 14 6-6 2-3"/>` +
			`<path d="M2 5h12"/>` +
			`<path d="M7 2h1"/>` +
			`<path d="m22 22-5-10-5 10"/>` +
			`<path d="M14 18h6"/>`,
	},
	IDCleanSweep: {
		icon:   "shield-check",
		symbol: "◈",
		shapes: `<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/>` +
			`<path d="m9 12 2 2 4-4"/>`,
	},
	IDCleanStreak: {
		icon:   "sparkles",
		symbol: "✧",
		shapes: `<path d="M11.017 2.814a1 1 0 0 1 1.966 0l1.051 5.558a2 2 0 0 0 1.594 1.594l5.558 1.051a1 1 0 0 1 0 1.966l-5.558 1.051a2 2 0 0 0-1.594 1.594l-1.051 5.558a1 1 0 0 1-1.966 0l-1.051-5.558a2 2 0 0 0-1.594-1.594l-5.558-1.051a1 1 0 0 1 0-1.966l5.558-1.051a2 2 0 0 0 1.594-1.594z"/>` +
			`<path d="M20 2v4"/>` +
			`<path d="M22 4h-4"/>` +
			`<circle cx="4" cy="20" r="2"/>`,
	},
	IDPatchTuesday: {
		icon:   "bandage",
		symbol: "✚",
		shapes: `<path d="M10 10.01h.01"/>` +
			`<path d="M10 14.01h.01"/>` +
			`<path d="M14 10.01h.01"/>` +
			`<path d="M14 14.01h.01"/>` +
			`<path d="M18 6v12"/>` +
			`<path d="M6 6v12"/>` +
			`<rect x="2" y="6" width="20" height="12" rx="2" ry="2"/>`,
	},
	IDZeroDayZero: {
		icon:   "hourglass",
		symbol: "∅",
		shapes: `<path d="M5 22h14"/>` +
			`<path d="M5 2h14"/>` +
			`<path d="M17 22v-4.172a2 2 0 0 0-.586-1.414L12 12l-4.414 4.414A2 2 0 0 0 7 17.828V22"/>` +
			`<path d="M7 2v4.172a2 2 0 0 0 .586 1.414L12 12l4.414-4.414A2 2 0 0 0 17 6.172V2"/>`,
	},
	IDExterminator: {
		icon:   "bug-off",
		symbol: "⌖",
		shapes: `<path d="M12 20v-8"/>` +
			`<path d="M12.656 7H14a4 4 0 0 1 4 4v1.344"/>` +
			`<path d="M14.12 3.88 16 2"/>` +
			`<path d="M17.123 17.123A6 6 0 0 1 6 14v-3a4 4 0 0 1 1.72-3.287"/>` +
			`<path d="m2 2 20 20"/>` +
			`<path d="M21 5a4 4 0 0 1-3.55 3.97"/>` +
			`<path d="M22 13h-3.344"/>` +
			`<path d="M3 21a4 4 0 0 1 3.81-4"/>` +
			`<path d="M3 5a4 4 0 0 0 3.55 3.97"/>` +
			`<path d="M6 13H2"/>` +
			`<path d="m8 2 1.88 1.88"/>` +
			`<path d="M9.712 4.06A3 3 0 0 1 15 6v1.13"/>`,
	},
	IDDiet: {
		icon:   "package-minus",
		symbol: "⊖",
		shapes: `<path d="M12 22V12"/>` +
			`<path d="M16 17h6"/>` +
			`<path d="M21 13V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.729l7 4a2 2 0 0 0 2 .001l1.675-.955"/>` +
			`<path d="M3.29 7 12 12l8.71-5"/>` +
			`<path d="m7.5 4.27 8.997 5.148"/>`,
	},
	IDWatchful: {
		icon:   "eye",
		symbol: "◉",
		shapes: `<path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"/>` +
			`<circle cx="12" cy="12" r="3"/>`,
	},
	IDFullyCovered: {
		icon:   "umbrella",
		symbol: "●",
		shapes: `<path d="M12 13v7a2 2 0 0 0 4 0"/>` +
			`<path d="M12 2v2"/>` +
			`<path d="M20.992 13a1 1 0 0 0 .97-1.274 10.284 10.284 0 0 0-19.923 0A1 1 0 0 0 3 13z"/>`,
	},
	IDFreshEyes: {
		icon:   "glasses",
		symbol: "∞",
		shapes: `<circle cx="6" cy="15" r="4"/>` +
			`<circle cx="18" cy="15" r="4"/>` +
			`<path d="M14 15a2 2 0 0 0-2-2 2 2 0 0 0-2 2"/>` +
			`<path d="M2.5 13 5 7c.7-1.3 1.4-2 3-2"/>` +
			`<path d="M21.5 13 19 7c-.7-1.3-1.5-2-3-2"/>`,
	},
}
