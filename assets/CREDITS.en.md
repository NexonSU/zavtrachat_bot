# Images in this directory

[Русский](CREDITS.md) | **English**

`bonk.png` and `hug.png` are third-party internet memes. They are **not** covered by the MIT license in
the root of the repository: the MIT license covers the bot's source code, and nobody grants rights to
these images.

| File | What it is | Size |
| --- | --- | --- |
| `bonk.png` | the "Bonk" meme — a shiba inu hitting another shiba inu with a bat (derived from Doge) | 512×314, RGBA |
| `hug.png` | the "hug" meme from the same family of reaction templates | 512×392, RGBA |

The original authors and sources could not be established: both have been circulating for years, and
they reached the repository already scaled down to a 512 px width — the Telegram sticker format.

How they are used: embedded into the binary with `go:embed` (`utils_files.go`); `/bonk` and `/hug` draw
the username over them and send the result as a sticker.

When publishing the project publicly, remove them or replace them with your own. Note that `go:embed` in
`utils_files.go` requires both files to be in place, so simply deleting them breaks the build of `/bonk`
and `/hug`.

## /quote card fonts

`NotoEmoji.ttf` is Noto Emoji, Copyright 2013 Google LLC, under SIL Open Font License 1.1.
Source: https://github.com/google/fonts/tree/main/ofl/notoemoji
Full license: `NotoEmoji-OFL.txt`. The font is embedded for monochrome emoji.
Go Bold and Go Regular come from `golang.org/x/image`. The additional typefaces
are bundled with their SIL Open Font License 1.1 notices in `quote-fonts/`.

- [PT Serif Bold](https://github.com/google/fonts/tree/97b86ff6f36da243cc5de16185f9e82eebec2970/ofl/ptserif) · [ptserif-OFL.txt](quote-fonts/ptserif-OFL.txt)
- [Pangolin](https://github.com/google/fonts/tree/97b86ff6f36da243cc5de16185f9e82eebec2970/ofl/pangolin) · [pangolin-OFL.txt](quote-fonts/pangolin-OFL.txt)
- [Russo One](https://github.com/google/fonts/tree/97b86ff6f36da243cc5de16185f9e82eebec2970/ofl/russoone) · [russoone-OFL.txt](quote-fonts/russoone-OFL.txt)

## /sweet card fonts and patterns

Additional embedded fonts include their SIL Open Font License 1.1 notices.
Go Bold, PT Serif Bold, Pangolin and Russo One are shared with /quote.
The 20 new pastel patterns are original vector drawings in `sweet_patterns.go`.

- [Neucha](https://github.com/google/fonts/tree/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/neucha) · [neucha-OFL.txt](sweet-fonts/neucha-OFL.txt)
- [Marmelad](https://github.com/google/fonts/tree/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/marmelad) · [marmelad-OFL.txt](sweet-fonts/marmelad-OFL.txt)
- [Lobster](https://github.com/google/fonts/tree/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/lobster) · [lobster-OFL.txt](sweet-fonts/lobster-OFL.txt)
- [Pacifico](https://github.com/google/fonts/tree/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/pacifico) · [pacifico-OFL.txt](sweet-fonts/pacifico-OFL.txt)
