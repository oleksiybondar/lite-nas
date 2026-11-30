# LiteNAS theme

`@lite-nas/theme` owns the MUI palette, typography, component defaults, theme
registry, and browser preference format shared by the admin panel and embedded
apps. The admin panel stores user choices under
`lite-nas.admin-panel.theme.settings`. Embedded apps read that key from the same
origin. The default source resolves to the dark theme; the OS source follows
`prefers-color-scheme`; the user source uses the saved mode and template.

Standalone MUI apps use `SharedThemeProvider` to follow saved theme changes.
Apps with their own appearance controls can resolve the same setting with
`loadSharedThemeSettings` and `resolveThemeSettings`. App-specific presentation
belongs in the app, while shared palette and component defaults belong here.
