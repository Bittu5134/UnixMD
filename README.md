<div align="center">

<img src="./screenshot.png" width="600">

# UnixMD

### A fast, lightweight native Markdown viewer for Linux.

#### Built using Go, Qt6 (miqt), goldmark and its extensions.

</div>

## Motivation

I personally prefer using Markdown to write notes and quick info on my PC, but I don't like opening resource-intensive text editors or minimal code editors without Markdown rendering support for Markdown files.

So I built UnixMD, a native Markdown viewer for Linux (cross-compatibility is a work in progress). The code is written in Go and uses the Qt6 framework for the GUI. Internally it uses a QTextBrowser instead of a Chromium or GTK-based browser engine, to keep resource usage to a minimum.

I chose Go and Qt because they are both well-established, standard tools, and I wanted to learn both.

## Features

- GitHub Flavored Markdown, alerts, footnotes, definition lists, and syntax highlighting.
- Live reload on file change.
- Local and cached remote images.
- Drag and drop, and file picker support.
- Full standard linux and custom keybinds inegrated.
- Basic features like navigation history, zoom, and fullscreen.

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/Bittu5134/UnixMD/main/install.sh | sudo bash
```

## Shortcuts

```text
Ctrl+O           Open file(s)
Ctrl+Z / Y       Back / Forward (also Alt+Left / Right)
Ctrl+H           First document (also Alt+Home)
Ctrl+= / - / 0   Zoom in / out / reset
F11 / Ctrl+F     Fullscreen
Ctrl+W           Close window
Ctrl+Q           Quit
```

## Build from source

Requires Qt6 (`qt6-base-dev` on Debian/Ubuntu, `qt6-base` on Arch).

```bash
go build -o unixmd .
./unixmd                # open homepage
./unixmd README.md      # open file directly
```
