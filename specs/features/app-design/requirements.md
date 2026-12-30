# App design: requirements

Not a roadmap item. The owner asked for it on 30 December 2026 and approved the [screen designs](https://claude.ai/artifact/VtrgBciMqFx3QzM5AqTrhQ).

## Why

The menu was one row across the top and already took two lines with eight pages. The first release adds about fifteen more areas. Every new page also needs one shared look, so that it is not designed again each time.

## What

1. The menu stands at the side, in groups. It shows only the pages the user may open.
2. On a wide screen the menu can be put away, and the browser remembers it. On a phone it opens over the page.
3. The app has light and dark colours. It follows the device until the user chooses, and the browser remembers the choice.
4. The look is neutral. Colour is used only for a meaning: green for good, amber for waiting, red for a problem. The word is always there too.
5. All existing pages use the shared styles. Pages hold no colours of their own.
6. Fonts and icons come from our own server. The page loads nothing from other sites.
7. Every page works at a phone's width.

The look follows [Studio Admin](https://github.com/arhamkhnz/next-shadcn-admin-dashboard) (MIT licence). None of its code is copied. The font is Geist (SIL Open Font License) and the icons are Lucide (ISC licence).

## Out of scope

- The parts of the design that need features not built yet: figures and tasks on the first page, search, the company and period choices in the menu, and **New entry**. Each comes with its feature
- Finding and filtering accounts
- A client's own logo or colours

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| What is the product called? The pages say "ERP platform" | Keep "ERP platform" |
