# Изображения в этом каталоге

[**Русский**](CREDITS.md) | [English](CREDITS.en.md)

`bonk.png` и `hug.png` — сторонние интернет-мемы. Они **не** распространяются под лицензией
MIT из корня репозитория: MIT покрывает исходники бота, а права на эти картинки никто не
передаёт.

| Файл | Что это | Размер |
| --- | --- | --- |
| `bonk.png` | мем «Bonk» — сиба-ину бьёт сиба-ину битой (производный от Doge) | 512×314, RGBA |
| `hug.png` | мем-«обнимашки» из того же семейства reaction-шаблонов | 512×392, RGBA |

Точных авторов и источников установить не удалось: оба гуляют по интернету годами, в репозиторий
они попали уже уменьшенными до ширины 512 px — под формат стикеров Telegram.

Как используются: вкомпилированы в бинарник через `go:embed` (`utils_files.go`), поверх них
`/bonk` и `/hug` рисуют имя пользователя и отправляют результат стикером.

При публичной публикации проекта их стоит удалить или заменить своими: `go:embed` в
`utils_files.go` требует, чтобы оба файла лежали на месте, поэтому удаление само по себе ломает
сборку `/bonk` и `/hug`.

## Шрифты карточек /quote

`NotoEmoji.ttf` — Noto Emoji, Copyright 2013 Google LLC, SIL Open Font License 1.1.
Исходник: https://github.com/google/fonts/tree/main/ofl/notoemoji
Полный текст лицензии: `NotoEmoji-OFL.txt`. Шрифт встраивается в бинарник для
монохромных эмодзи. Шрифты Go Bold и Go Regular входят в `golang.org/x/image`.
Дополнительные шрифты и тексты лицензий SIL Open Font License 1.1 находятся в `quote-fonts/`.

- [PT Serif Bold](https://github.com/google/fonts/tree/97b86ff6f36da243cc5de16185f9e82eebec2970/ofl/ptserif) · [ptserif-OFL.txt](quote-fonts/ptserif-OFL.txt)
- [Pangolin](https://github.com/google/fonts/tree/97b86ff6f36da243cc5de16185f9e82eebec2970/ofl/pangolin) · [pangolin-OFL.txt](quote-fonts/pangolin-OFL.txt)
- [Russo One](https://github.com/google/fonts/tree/97b86ff6f36da243cc5de16185f9e82eebec2970/ofl/russoone) · [russoone-OFL.txt](quote-fonts/russoone-OFL.txt)

## Шрифты и узоры /sweet

Дополнительные шрифты встроены вместе с лицензиями SIL Open Font License 1.1.
Go Bold, PT Serif Bold, Pangolin и Russo One используются совместно с /quote.
20 новых пастельных узоров нарисованы кодом в `sweet_patterns.go`.

- [Neucha](https://github.com/google/fonts/tree/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/neucha) · [neucha-OFL.txt](sweet-fonts/neucha-OFL.txt)
- [Marmelad](https://github.com/google/fonts/tree/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/marmelad) · [marmelad-OFL.txt](sweet-fonts/marmelad-OFL.txt)
- [Lobster](https://github.com/google/fonts/tree/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/lobster) · [lobster-OFL.txt](sweet-fonts/lobster-OFL.txt)
- [Pacifico](https://github.com/google/fonts/tree/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/pacifico) · [pacifico-OFL.txt](sweet-fonts/pacifico-OFL.txt)
