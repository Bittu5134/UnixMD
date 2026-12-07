package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/mappu/miqt/qt6"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

// Configuration

const (
	maxContentWidth = 980
	minSidePad      = 32
)

// Regexes, Caches & Markdown Parser

var (
	preBlockRegex      = regexp.MustCompile(`(?s)<pre\b[^>]*>.*?</pre>`)
	fnIDRegex          = regexp.MustCompile(`<(li|sup)\s+id="(fn(?:ref)?:[^"]+)">`)
	trailingPreNewline = regexp.MustCompile(`\n((?:</span>)*</code></pre>)$`)
	imgTagRegex        = regexp.MustCompile(`<img\b[^>]*>`)
	imgSrcRegex        = regexp.MustCompile(`\bsrc="([^"]+)"`)
	imgWidthRegex      = regexp.MustCompile(`\bwidth="([^"]*)"`)

	imgWidthCache = map[string]int{}

	mdParser = goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.Footnote,
			extension.DefinitionList,
			extension.Typographer,
			highlighting.NewHighlighting(
				highlighting.WithStyle("base16-snazzy"),
				highlighting.WithFormatOptions(
					chromahtml.WithClasses(false),
					chromahtml.WithLineNumbers(false),
					chromahtml.PreventSurroundingPre(false),
				),
			),
		),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(html.WithUnsafe()),
	)
)

// HTML & Image Processing

func capImageWidths(body, baseDir string, maxWidth int) string {
	return imgTagRegex.ReplaceAllStringFunc(body, func(tag string) string {
		w := imgWidthRegex.FindStringSubmatch(tag)
		if len(w) == 2 && w[1] != "" {
			if explicit, err := strconv.Atoi(w[1]); err != nil || explicit <= maxWidth {
				return tag
			}
			return imgWidthRegex.ReplaceAllString(tag, fmt.Sprintf(`width="%d"`, maxWidth))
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

		attr := fmt.Sprintf(`width="%d"`, maxWidth)
		if len(w) == 2 {
			return imgWidthRegex.ReplaceAllString(tag, attr)
		}
		if strings.HasSuffix(tag, "/>") {
			return strings.TrimSuffix(tag, "/>") + " " + attr + "/>"
		}
		return strings.TrimSuffix(tag, ">") + " " + attr + ">"
	})
}

func loadHTML(body, baseDir string, maxWidth int) string {
	clean := fnIDRegex.ReplaceAllString(body, `<$1 id="$2"><a name="$2"></a>`)
	clean = strings.ReplaceAll(clean, ` style="display:flex;"`, "")
	clean = capImageWidths(clean, baseDir, maxWidth)
	clean = preBlockRegex.ReplaceAllStringFunc(clean, func(block string) string {
		block = strings.Replace(block, "background-color:#282a36;", "", 1)
		block = trailingPreNewline.ReplaceAllString(block, "$1")
		return `<table class="code-block" width="100%"><tr><td>` + block + `</td></tr></table>`
	})

	if tpl, err := os.ReadFile("./app.html"); err == nil {
		return strings.Replace(string(tpl), "[[DATA]]", clean, 1)
	}
	return clean
}

func openWindow(inputFile string) {
	browser := qt6.NewQTextBrowser2()
	browser.SetWindowTitle("UnixMD")
	browser.Resize(800, 600)
	browser.Document().SetDocumentMargin(0)
	if css, err := os.ReadFile("./style.css"); err == nil {
		browser.Document().SetDefaultStyleSheet(string(css))
	}
	browser.SetAttribute(qt6.WA_DeleteOnClose)
	browser.SetLineWrapMode(qt6.QTextEdit__WidgetWidth)
	browser.SetHorizontalScrollBarPolicy(qt6.ScrollBarAsNeeded)
	browser.SetOpenExternalLinks(false)
	browser.SetOpenLinks(false)

	// Layout & Margins

	lastSidePad := -1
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

	// State & Resize Debouncing

	var currentDir, currentBody string
	lastContentWidth := -1

	contentWidth := func() int {
		w := browser.Viewport().Width() - minSidePad*2
		if w > maxContentWidth {
			return maxContentWidth
		}
		return max(w, 1)
	}

	resizeTimer := qt6.NewQTimer()
	resizeTimer.SetSingleShot(true)
	resizeTimer.SetParent(browser.QObject)
	resizeTimer.OnTimeout(func() {
		cw := contentWidth()
		if currentBody == "" || cw == lastContentWidth {
			return
		}
		lastContentWidth = cw
		pos := browser.VerticalScrollBar().Value()
		browser.SetHtml(loadHTML(currentBody, currentDir, cw))
		updateMargins(true)
		browser.VerticalScrollBar().SetValue(pos)
	})

	// Document Loading & History

	watcher := qt6.NewQFileSystemWatcher()
	watcher.SetParent(browser.QObject)
	history := []string{}
	historyIndex := -1

	openMarkdown := func(path string, addToHistory bool) ([]byte, error) {
		absPath, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		source, err := os.ReadFile(absPath)
		if err != nil {
			return nil, err
		}

		var buf bytes.Buffer
		if err := mdParser.Convert(source, &buf); err != nil {
			return nil, err
		}

		if files := watcher.Files(); len(files) > 0 {
			watcher.RemovePaths(files)
		}
		watcher.AddPath(absPath)

		currentDir = filepath.Dir(absPath)
		currentBody = buf.String()
		lastContentWidth = contentWidth()

		browser.SetSearchPaths([]string{currentDir})
		browser.SetHtml(loadHTML(currentBody, currentDir, lastContentWidth))
		updateMargins(true)

		if addToHistory {
			history = append(history[:historyIndex+1], absPath)
			historyIndex = len(history) - 1
		}
		return buf.Bytes(), nil
	}

	rendered, err := openMarkdown(inputFile, true)
	if err != nil {
		fmt.Println("Error opening file:", err)
		browser.Delete()
		return
	}
	fmt.Println("UnixMD Started. Rendering:", len(rendered), "bytes of", currentDir)

	// Event Handlers

	browser.OnResizeEvent(func(super func(e *qt6.QResizeEvent), e *qt6.QResizeEvent) {
		super(e)
		updateMargins(false)
		resizeTimer.Start(40)
	})

	browser.OnAnchorClicked(func(link *qt6.QUrl) {
		fmt.Println("Link clicked:", link.ToString())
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
						fmt.Println("Opening file in external viewer:", target)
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

	// File Watcher

	watcher.OnFileChanged(func(path string) {
		pos := browser.VerticalScrollBar().Value()
		if _, err := openMarkdown(path, false); err != nil {
			fmt.Println("Error reloading file:", err)
			return
		}
		browser.VerticalScrollBar().SetValue(pos)
	})

	// Shortcuts

	quit := qt6.NewQShortcut2(qt6.NewQKeySequence6(qt6.QKeySequence__Quit), browser.QObject)
	quit.OnActivated(func() {
		qt6.QCoreApplication_Quit()
	})

	close := qt6.NewQShortcut2(qt6.NewQKeySequence2("Ctrl+w"), browser.QObject)
	close.OnActivated(func() {
		browser.Close()
	})

	back := qt6.NewQShortcut2(qt6.NewQKeySequence2("Ctrl+z"), browser.QObject)
	back.OnActivated(func() {
		if historyIndex > 0 {
			historyIndex--
			if _, err := openMarkdown(history[historyIndex], false); err == nil {
				fmt.Println("Going back:", len(history), history[historyIndex])
			}
		}
	})

	forward := qt6.NewQShortcut2(qt6.NewQKeySequence2("Ctrl+y"), browser.QObject)
	forward.OnActivated(func() {
		if historyIndex < len(history)-1 {
			historyIndex++
			if _, err := openMarkdown(history[historyIndex], false); err == nil {
				fmt.Println("Going forward:", len(history), history[historyIndex])
			}
		}
	})

	home := qt6.NewQShortcut2(qt6.NewQKeySequence2("Ctrl+h"), browser.QObject)
	home.OnActivated(func() {
		if len(history) > 0 && history[historyIndex] != history[0] {
			if _, err := openMarkdown(history[0], true); err == nil {
				fmt.Println("Going Home:", len(history), history[0])
			}
		}
	})

	// Start App

	browser.Show()
}

func main() {
	// App & Window Setup

	qt6.NewQApplication(os.Args)

	inputFile := "./temp/README.md"
	if len(os.Args) > 1 {
		inputFile = os.Args[1]
	}
	openWindow(inputFile)
	qt6.QApplication_Exec()
}
