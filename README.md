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

## HackClub Notes

I misunderstood and recorded my time on Lapse instead of the portal itself, so only 4 hours out of the total are on the platform, and the rest is on my Lapse here are their links in chronological order and they are 15+ hrs.

- https://lapse.hackclub.com/timelapse/vMhB_gCa0H_C
- https://lapse.hackclub.com/timelapse/5MZ-aJE2QcGN
- https://lapse.hackclub.com/timelapse/4pyGBmL1Vaum
- https://lapse.hackclub.com/timelapse/jVXUsxyz4roP
- https://lapse.hackclub.com/timelapse/_fCt4B6k0Mmd
- https://lapse.hackclub.com/timelapse/1QyA4bFt3ImD
- https://lapse.hackclub.com/timelapse/z-metI2HMxZn
- https://lapse.hackclub.com/timelapse/lL2aZqbTiwub
- https://lapse.hackclub.com/timelapse/2yWYigNh53ZX

Secondly, I didn't use a single AI while coding, but Hackatime accidentally marked 47 minutes of AI usage from another one of my projects for some reason. That project is personal and unrelated to this one. I made sure my time was still more than 15 hours even after removing that accidentally added AI time.
