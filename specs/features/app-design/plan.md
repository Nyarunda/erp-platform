# App design: plan

## Changes

| Part | Change |
| --- | --- |
| `web/src/style.css` | Named colours for light and dark, and the shared classes |
| `web/src/theme.ts` | The user's choice of colours |
| `web/src/App.vue`, `components/MainMenu.vue` | Side menu and top bar |
| `web/src/router.ts` | A menu group and icon for each page |
| `web/src/pages` | All pages use the shared classes |
| `web/vite.config.ts` | Fonts stay separate files, because the security policy refuses fonts inside the style sheet |

New packages: `@lucide/vue`, `@fontsource-variable/geist` and `@fontsource-variable/geist-mono`.

## Slices

1. Colours and shared classes
2. Menu and top bar, with tests
3. Pages, then a look at each one in a real browser: light, dark and phone

## Risks

- **Pages built at the same time in other branches use the old colours.** The class names stay the same, so such a page works, and its last colours are changed when it is merged.
- **Old browsers.** The build translates the light and dark colours for browsers that do not know them.
