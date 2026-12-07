package main

import (
	"embed"
	"fmt"
	"github.com/mappu/miqt/qt6"
	_ "github.com/toshi-kuji/fasthighlight/lang/all"
	fhlmd "github.com/toshi-kuji/fasthighlight/markdown/v2"
	"github.com/yuin/goldmark-alert"
	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/renderer/html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Embedded Assets

//go:embed app.html style.css
var embeddedAssets embed.FS

// Configuration

const (
	maxContentWidth = 980
	minSidePad      = 32
	watchDebounceMs = 150
	resizeDebounce  = 40
)

// Regexes, Caches & Markdown Parser

var (
	preBlockRegex      = regexp.MustCompile(`(?s)<pre\b[^>]*>.*?</pre>`)
	fnIDRegex          = regexp.MustCompile(`<(li|sup)\s+id="(fn(?:ref)?:[^"]+)">`)
	trailingPreNewline = regexp.MustCompile(`\n((?:</span>)*</code></pre>)$`)
	imgTagRegex        = regexp.MustCompile(`<img\b[^>]*>`)
	imgBlockRegex      = regexp.MustCompile(`(?m)^(?:<p>)?(<img\b[^>]*>)(?:</p>)?$`)
	imgSrcRegex        = regexp.MustCompile(`\bsrc="([^"]+)"`)
	imgWidthRegex      = regexp.MustCompile(`\bwidth="([^"]*)"`)
	alertRegex         = regexp.MustCompile(`(?s)<div class="markdown-alert markdown-alert-(\w+)">(.*?)</div>`)
	alertSVGRegex      = regexp.MustCompile(`(?s)<svg.*?</svg>`)

	imgWidthCache        = map[string]int{}
	appPrefix, appSuffix string
	defaultStyleSheet    string

	fhlExt = &fhlmd.Extension{}

	mdParser = parser.New(
		parser.WithAutoHeadingID(),
		parser.WithExtensions(
			alert.NewParser(),
			extension.NewGFMParser(),
			extension.NewFootnoteParser(),
			extension.NewDefinitionListParser(),
			extension.NewTypographerParser(),
			fhlExt,
		),
	)

	mdRenderer = html.New(
		html.WithUnsafe(),
		html.WithExtensions(
			alert.NewHTMLRenderer(),
			extension.NewGFMHTMLRenderer(),
			extension.NewFootnoteHTMLRenderer(),
			extension.NewDefinitionListHTMLRenderer(),
			fhlExt,
		),
	)
)

func init() {
	if css, err := embeddedAssets.ReadFile("style.css"); err == nil {
		defaultStyleSheet = string(css)
	}
	if tpl, err := embeddedAssets.ReadFile("app.html"); err == nil {
		if before, after, ok := strings.Cut(string(tpl), "[[DATA]]"); ok {
			appPrefix, appSuffix = before, after
		}
	}
}

// HTML & Image Processing

func capImageWidths(body, baseDir string, maxWidth int) string {
	if !strings.Contains(body, "<img") {
		return body
	}
	return imgTagRegex.ReplaceAllStringFunc(body, func(tag string) string {
		wIdx := imgWidthRegex.FindStringSubmatchIndex(tag)
		if wIdx != nil && wIdx[2] != wIdx[3] {
			if explicit, err := strconv.Atoi(tag[wIdx[2]:wIdx[3]]); err != nil || explicit <= maxWidth {
				return tag
			}
			return tag[:wIdx[2]] + strconv.Itoa(maxWidth) + tag[wIdx[3]:]
		}

		src := imgSrcRegex.FindStringSubmatch(tag)
		if len(src) < 2 || strings.Contains(src[1], "://") {
			return tag
		}

		imgPath := filepath.Join(baseDir, src[1])
		width, ok := imgWidthCache[imgPath]
		if !ok {
			r := qt6.NewQImageReader3(imgPath)
			width = r.Size().Width()
			r.Delete()
			imgWidthCache[imgPath] = width
		}
		if width <= maxWidth {
			return tag
		}

		wStr := strconv.Itoa(maxWidth)
		if wIdx != nil {
			return tag[:wIdx[2]] + wStr + tag[wIdx[3]:]
		}
		if strings.HasSuffix(tag, "/>") {
			return tag[:len(tag)-2] + ` width="` + wStr + `"/>`
		}
		return tag[:len(tag)-1] + ` width="` + wStr + `">`
	})
}

func loadHTML(body string) string {
	clean := body
	if strings.Contains(clean, `id="fn`) {
		clean = fnIDRegex.ReplaceAllString(clean, `<$1 id="$2"><a name="$2"></a>`)
	}
	if strings.Contains(clean, "markdown-alert") {
		clean = alertRegex.ReplaceAllStringFunc(clean, func(m string) string {
			sub := alertRegex.FindStringSubmatch(m)
			inner := alertSVGRegex.ReplaceAllString(sub[2], "")
			return `<table class="alert alert-` + sub[1] + `" width="100%"><tr><td>` + inner + `</td></tr></table>`
		})
	}
	if strings.Contains(clean, "<blockquote>") {
		clean = strings.ReplaceAll(clean, "<blockquote>", `<table class="quote" width="100%"><tr><td>`)
		clean = strings.ReplaceAll(clean, "</blockquote>", `</td></tr></table>`)
	}
	if strings.Contains(clean, "<img") {
		clean = imgBlockRegex.ReplaceAllString(clean, `<p class="img-block">$1</p>`)
	}
	if strings.Contains(clean, "<pre") {
		clean = preBlockRegex.ReplaceAllStringFunc(clean, func(block string) string {
			block = trailingPreNewline.ReplaceAllString(block, "$1")
			return `<table class="code-block" width="100%"><tr><td>` + block + `</td></tr></table>`
		})
	}
	os.WriteFile("temp/README.html", []byte(appPrefix+clean+appSuffix), 0644)
	return appPrefix + clean + appSuffix
}

func openWindow(inputFile string) {
	// Window & Widget Setup

	browser := qt6.NewQTextBrowser2()
	browser.SetWindowTitle(filepath.Base(inputFile) + " — UnixMD")
	browser.Resize(800, 600)
	browser.Document().SetDocumentMargin(0)
	browser.Document().SetDefaultStyleSheet(defaultStyleSheet)
	browser.SetAttribute(qt6.WA_DeleteOnClose)
	browser.SetLineWrapMode(qt6.QTextEdit__WidgetWidth)
	browser.SetHorizontalScrollBarPolicy(qt6.ScrollBarAsNeeded)
	browser.SetOpenExternalLinks(false)
	browser.SetOpenLinks(false)

	resizeTimer := qt6.NewQTimer()
	resizeTimer.SetSingleShot(true)
	resizeTimer.SetParent(browser.QObject)

	reloadTimer := qt6.NewQTimer()
	reloadTimer.SetSingleShot(true)
	reloadTimer.SetParent(browser.QObject)

	watcher := qt6.NewQFileSystemWatcher()
	watcher.SetParent(browser.QObject)

	// State

	var (
		currentDir       string
		currentBody      string
		watchedFile      string
		pendingReload    string
		lastSidePad      = -1
		lastContentWidth = -1
		history          = []string{}
		historyIndex     = -1
	)

	// Layout & Document Helpers

	contentWidth := func() int {
		w := browser.Viewport().Width() - minSidePad*2
		if w > maxContentWidth {
			return maxContentWidth
		}
		return max(w, 1)
	}

	updateMargins := func(force bool) {
		sidePad := minSidePad
		if pad := (browser.Viewport().Width() - maxContentWidth) / 2; pad > sidePad {
			sidePad = pad
		}
		if !force && sidePad == lastSidePad {
			return
		}
		lastSidePad = sidePad
		root := browser.Document().RootFrame()
		f := root.FrameFormat()
		f.SetTopMargin(24)
		f.SetBottomMargin(24)
		f.SetLeftMargin(float64(sidePad))
		f.SetRightMargin(float64(sidePad))
		root.SetFrameFormat(f)
	}

	openMarkdown := func(path string, addToHistory bool) (int, error) {
		absPath, err := filepath.Abs(path)
		if err != nil {
			return 0, err
		}
		source, err := os.ReadFile(absPath)
		if err != nil {
			return 0, err
		}

		doc := mdParser.Parse(source)
		var buf strings.Builder
		buf.Grow(len(source) * 2)
		if err := mdRenderer.Render(&buf, source, doc); err != nil {
			return 0, err
		}

		if absPath != watchedFile {
			if watchedFile != "" {
				watcher.RemovePath(watchedFile)
			}
			watcher.AddPath(absPath)
			watchedFile = absPath
		}

		// Drop cached image sizes for this directory so edited images are re-measured.
		if absPath == watchedFile {
			for k := range imgWidthCache {
				if filepath.Dir(k) == filepath.Dir(absPath) {
					delete(imgWidthCache, k)
				}
			}
		}

		currentDir = filepath.Dir(absPath)
		lastContentWidth = contentWidth()
		staticHTML := loadHTML(buf.String())

		browser.SetSearchPaths([]string{currentDir})
		if strings.Contains(staticHTML, "<img") {
			currentBody = staticHTML
			browser.SetHtml(capImageWidths(currentBody, currentDir, lastContentWidth))
		} else {
			currentBody = ""
			browser.SetHtml(staticHTML)
		}
		updateMargins(true)

		if addToHistory {
			history = append(history[:historyIndex+1], absPath)
			historyIndex = len(history) - 1
		}
		return len(source), nil
	}

	// Event Handlers

	resizeTimer.OnTimeout(func() {
		cw := contentWidth()
		if currentBody == "" || cw == lastContentWidth {
			return
		}
		lastContentWidth = cw
		pos := browser.VerticalScrollBar().Value()
		browser.SetHtml(capImageWidths(currentBody, currentDir, cw))
		updateMargins(true)
		browser.VerticalScrollBar().SetValue(pos)
	})

	browser.OnResizeEvent(func(super func(e *qt6.QResizeEvent), e *qt6.QResizeEvent) {
		super(e)
		updateMargins(false)
		if currentBody != "" {
			resizeTimer.Start(resizeDebounce)
		}
	})

	// Editors often write a file in several steps; coalesce them into one reload.
	reloadTimer.OnTimeout(func() {
		if pendingReload == "" {
			return
		}
		pos := browser.VerticalScrollBar().Value()
		if _, err := openMarkdown(pendingReload, false); err != nil {
			fmt.Fprintf(os.Stderr, "Error reloading %s: %v\n", pendingReload, err)
			return
		}
		browser.VerticalScrollBar().SetValue(pos)
	})

	watcher.OnFileChanged(func(path string) {
		pendingReload = path
		// Some editors replace the file, which drops it from the watcher. Re-add it.
		if len(watcher.Files()) == 0 {
			watcher.AddPath(path)
		}
		reloadTimer.Start(watchDebounceMs)
	})

	browser.OnAnchorClicked(func(link *qt6.QUrl) {
		if link.Scheme() == "" && link.Path() == "" && link.HasFragment() {
			browser.ScrollToAnchor(link.Fragment())
			return
		}
		if link.Scheme() == "" && link.Path() != "" {
			target := link.Path()
			if !filepath.IsAbs(target) {
				target = filepath.Join(currentDir, target)
			}
			if info, err := os.Stat(target); err == nil && !info.IsDir() {
				if strings.EqualFold(filepath.Ext(target), ".md") {
					ctrlDown := qt6.QGuiApplication_KeyboardModifiers()&qt6.ControlModifier != 0
					if ctrlDown {
						openWindow(target)
						return
					}
					if _, err := openMarkdown(target, true); err == nil {
						if link.HasFragment() {
							browser.ScrollToAnchor(link.Fragment())
						}
						return
					}
				} else {
					_ = exec.Command("xdg-open", target).Start()
					return
				}
			}
		}
		qt6.QDesktopServices_OpenUrl(link)
	})

	// Shortcuts

	bind := func(fn func(), keys ...string) {
		for _, k := range keys {
			seq := qt6.NewQKeySequence2(k)
			sc := qt6.NewQShortcut2(seq, browser.QObject)
			seq.Delete()
			sc.OnActivated(fn)
		}
	}

	quitSeq := qt6.NewQKeySequence6(qt6.QKeySequence__Quit)
	quit := qt6.NewQShortcut2(quitSeq, browser.QObject)
	quitSeq.Delete()
	quit.OnActivated(func() {
		qt6.QCoreApplication_Quit()
	})

	bind(func() {
		browser.Close()
	}, "Ctrl+W")

	bind(func() {
		if browser.IsFullScreen() {
			browser.ShowNormal()
		} else {
			browser.ShowFullScreen()
		}
	}, "Ctrl+Shift+F", "F11")

	bind(func() {
		if historyIndex > 0 {
			historyIndex--
			_, _ = openMarkdown(history[historyIndex], false)
		}
	}, "Ctrl+Z", "Alt+Left", "Backspace")

	bind(func() {
		if historyIndex < len(history)-1 {
			historyIndex++
			_, _ = openMarkdown(history[historyIndex], false)
		}
	}, "Ctrl+Y", "Alt+Right")

	bind(func() {
		if len(history) > 0 && history[historyIndex] != history[0] {
			_, _ = openMarkdown(history[0], true)
		}
	}, "Ctrl+H", "Alt+Home")

	// Initial Load & Show

	size, err := openMarkdown(inputFile, true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening %s: %v\n", inputFile, err)
		browser.Delete()
		return
	}
	fmt.Printf("UnixMD: %s (%d bytes)\n", inputFile, size)

	browser.Show()
}

func main() {
	qt6.NewQApplication(os.Args)

	inputFile := "./temp/README.md"
	if len(os.Args) > 1 {
		inputFile = os.Args[1]
	}

	openWindow(inputFile)
	qt6.QApplication_Exec()
}
